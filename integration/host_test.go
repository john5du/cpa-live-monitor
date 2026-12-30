//go:build integration

// 仅在显式指定本地 CPA 可执行文件和测试动态库时运行。所有写操作都限于临时实例。
package integration

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/json"
	"fmt"
	"io"
	"math"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/gorilla/websocket"
	"github.com/john5du/cpa-live-monitor/internal/monitor"
	"github.com/john5du/cpa-live-monitor/internal/pricefeed"
)

const (
	resource   = "/v0/resource/plugins/live-monitor/"
	management = "/v0/management/plugins/live-monitor/"
	viewerA    = "0123456789abcdef0123456789abcdef"
	viewerB    = "fedcba9876543210fedcba9876543210"
	chat       = "/v1/chat/completions"
	payload    = `{"model":"demo","messages":[{"role":"user","content":"synthetic"}]}`
	reply      = `{"id":"chatcmpl-fixture","object":"chat.completion","created":1700000000,"model":"test-upstream","choices":[{"index":0,"finish_reason":"stop","message":{"role":"assistant","content":"fixture"}}],"usage":{"prompt_tokens":21,"prompt_tokens_details":{"cached_tokens":14},"completion_tokens":4,"total_tokens":25}}`
)

type lab struct {
	url, admin, client string
	http               *http.Client
}

func (l lab) send(ctx context.Context, method, path, key, body string) (int, []byte) {
	req, err := http.NewRequestWithContext(ctx, method, l.url+path, strings.NewReader(body))
	if err != nil {
		panic(err)
	}
	if key != "" {
		req.Header.Set("Authorization", "Bearer "+key)
	}
	if body != "" {
		req.Header.Set("Content-Type", "application/json")
	}
	res, err := l.http.Do(req)
	if err != nil {
		return 0, nil
	}
	defer res.Body.Close()
	b, _ := io.ReadAll(res.Body)
	return res.StatusCode, b
}

func (l lab) get(path, key string) (int, []byte) {
	return l.send(context.Background(), "GET", path, key, "")
}

func eventually(t *testing.T, check func() bool) {
	t.Helper()
	until := time.Now().Add(60 * time.Second)
	for time.Now().Before(until) {
		if check() {
			return
		}
		time.Sleep(150 * time.Millisecond)
	}
	t.Fatal("等待本地 CPA 超时")
}

func (l lab) page(t *testing.T, total, active int) monitor.Page {
	t.Helper()
	var p monitor.Page
	eventually(t, func() bool {
		status, b := l.get(management+"requests", l.admin)
		return status == 200 && json.Unmarshal(b, &p) == nil && p.Total == total && p.Active == active
	})
	return p
}

func (l lab) watch(t *testing.T, method, viewer, key string, expected int) {
	t.Helper()
	status, _ := l.send(context.Background(), method, management+"watch?viewer="+viewer, key, "")
	if status != expected {
		t.Fatalf("%s watch: status=%d, want %d", method, status, expected)
	}
}

func start(t *testing.T, upstream string) lab {
	return startWithPlugins(t, upstream, "")
}

func startWithPlugins(t *testing.T, upstream, volume string) lab {
	dir := t.TempDir()
	host := os.Getenv("CPA_BIN")
	plugin := os.Getenv("CPA_PLUGIN")
	if !filepath.IsAbs(host) || !filepath.IsAbs(plugin) {
		t.Fatal("请指定 CPA_BIN 和 CPA_PLUGIN 绝对路径")
	}
	lib, err := os.ReadFile(plugin)
	if err != nil {
		t.Fatal(err)
	}
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	if volume == "" {
		must(os.Mkdir(filepath.Join(dir, "plugins"), 0700))
	} else {
		must(os.Symlink(volume, filepath.Join(dir, "plugins")))
	}
	must(os.Mkdir(filepath.Join(dir, "auth"), 0700))
	// 文件账号也只请求本地模拟上游，用于验证真实宿主的账号目录投影。
	auth := fmt.Sprintf(`{"type":"kimi","email":"demo+test@example.invalid","access_token":"synthetic-only","base_url":%q,"note":"测试账号","priority":3}`, upstream)
	must(os.WriteFile(filepath.Join(dir, "auth", "demo.json"), []byte(auth), 0600))
	must(os.WriteFile(filepath.Join(dir, "plugins", "live-monitor"+filepath.Ext(plugin)), lib, 0600))
	sock, err := net.Listen("tcp", "127.0.0.1:0")
	must(err)
	port := sock.Addr().(*net.TCPAddr).Port
	must(sock.Close())
	l := lab{
		url: fmt.Sprintf("http://127.0.0.1:%d", port), admin: rand.Text(), client: rand.Text(),
		http: &http.Client{Timeout: 30 * time.Second, Transport: &http.Transport{},
			CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }},
	}
	cfg := fmt.Sprintf(`config-version: 8
server: {host: 127.0.0.1, port: %d}
management: {secret-key: "%s", disable-control-panel: true}
access: {api-keys: ["%s"]}
oauth: {auth-dir: ./auth}
api-keys:
  openai-compatibility:
    - name: mock
      base-url: %s/v1
      keys: [{api-key: synthetic-a}, {api-key: synthetic-b}]
      models: [{name: test-upstream, alias: demo}]
    - name: routed
      prefix: route
      base-url: %s/v1
      keys: [{api-key: synthetic-c}]
      models: [{name: gpt-6.3-astra}]
observability:
  usage: {usage-statistics-enabled: true}
plugins:
  enabled: true
  dir: ./plugins
  configs:
    live-monitor:
      enabled: true
      prices:
        test-upstream: {input: 2, cache_read: 0.5, cache_write: 3, output: 5}
`, port, l.admin, l.client, upstream, upstream)
	must(os.WriteFile(filepath.Join(dir, "config.yaml"), []byte(cfg), 0600))
	cmd := exec.Command(host, "-config", "./config.yaml", "-local-model")
	cmd.Dir = dir
	cmd.Env = []string{"HOME=" + dir, "HTTP_PROXY=http://127.0.0.1:1", "HTTPS_PROXY=http://127.0.0.1:1", "NO_PROXY=127.0.0.1"}
	var log bytes.Buffer
	cmd.Stdout = &log
	cmd.Stderr = &log
	must(cmd.Start())
	t.Cleanup(func() {
		l.http.CloseIdleConnections()
		_ = cmd.Process.Kill()
		_ = cmd.Wait()
		for _, bad := range []string{l.admin, l.client, "synthetic-a", "synthetic-b", "synthetic-c"} {
			if strings.Contains(log.String(), bad) {
				t.Error("日志出现合成密钥")
			}
		}
	})
	eventually(t, func() bool {
		code, b := l.get(resource+"open", "")
		return code == 200 && bytes.Contains(b, []byte("CPA Live Monitor"))
	})
	return l
}

func TestCPAPricePersistence(t *testing.T) {
	mock := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		writeReply(w, strings.Replace(reply, "test-upstream", "demo-alias", 1), false)
	}))
	defer mock.Close()
	volume := t.TempDir()
	// 子测试退出时关闭第一台临时宿主。第二台只有 plugins 卷和它共用。
	if !t.Run("save", func(t *testing.T) {
		l := startWithPlugins(t, mock.URL, volume)
		code, _ := l.send(context.Background(), "PUT", management+"settings", l.admin,
			`{"price_aliases":{"demo-alias":"gpt-demo"}}`)
		if code != 200 {
			t.Fatal("保存计费别名失败", code)
		}
	}) {
		return
	}
	// 隔离宿主不访问 Models.dev，使用与手动更新相同格式的合成价表。
	read := 0.5
	cache, err := pricefeed.EncodeCache(monitor.Catalog{"gpt-demo": {{Input: 2, Read: &read, Output: 5}}})
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(volume, "live-monitor", "settings.prices.json"), cache, 0600); err != nil {
		t.Fatal(err)
	}
	l := startWithPlugins(t, mock.URL, volume)
	if code, _ := l.send(context.Background(), "POST", management+"prices", l.admin, ""); code != 502 {
		t.Fatal("离线更新未返回失败", code)
	}
	l.watch(t, "POST", viewerA, l.admin, 204)
	if code, _ := l.send(context.Background(), "POST", chat, l.client, payload); code != 200 {
		t.Fatal("合成请求失败", code)
	}
	eventually(t, func() bool {
		var p monitor.Page
		code, b := l.get(management+"requests", l.admin)
		if code != 200 || json.Unmarshal(b, &p) != nil || len(p.Items) != 1 || p.Items[0].Metrics == nil {
			return false
		}
		cost := p.Items[0].Cost
		if cost == nil || !cost.Cloud || cost.PricedAs != "gpt-demo" || math.Abs(cost.Total-0.000041) > 1e-12 {
			t.Fatalf("重启后未按保存的别名和价表估算成本：%+v", cost)
		}
		return true
	})
}

func writeReply(w http.ResponseWriter, body string, stream bool) {
	if stream {
		w.Header().Set("Content-Type", "text/event-stream")
		chunk := strings.ReplaceAll(strings.Replace(body, `"message":`, `"delta":`, 1), `"chat.completion"`, `"chat.completion.chunk"`)
		fmt.Fprintf(w, "data: %s\n\ndata: [DONE]\n\n", chunk)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	io.WriteString(w, body)
}

func TestCPAPrefixedModel(t *testing.T) {
	const model = "gpt-6.3-astra"
	const requested = "route/" + model
	mock := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var req struct {
			Model  string
			Stream bool
		}
		if json.NewDecoder(r.Body).Decode(&req) != nil || req.Model != model {
			t.Error("上游未收到去掉路由前缀的模型名")
		}
		served := model
		if req.Stream {
			served = "vendor/" + model
		}
		writeReply(w, strings.Replace(reply, "test-upstream", served, 1), req.Stream)
	}))
	defer mock.Close()
	l := start(t, mock.URL)
	l.watch(t, "POST", viewerA, l.admin, 204)
	for _, tc := range []struct {
		stream           bool
		served, pricedAs string
	}{{false, model, ""}, {true, "vendor/" + model, model}} {
		body := strings.Replace(payload, `"demo"`, fmt.Sprintf(`%q,"stream":%t`, requested, tc.stream), 1)
		code, _ := l.send(context.Background(), "POST", chat, l.client, body)
		if code != 200 {
			t.Fatal("带前缀的请求失败", code)
		}
		var row monitor.Row
		eventually(t, func() bool {
			var p monitor.Page
			code, b := l.get(management+"requests", l.admin)
			if code != 200 || json.Unmarshal(b, &p) != nil {
				return false
			}
			for _, item := range p.Items {
				if item.Stream == tc.stream && item.Status == "succeeded" && item.Metrics != nil {
					row = item
					return true
				}
			}
			return false
		})
		// 7 个普通输入、14 个缓存读取、4 个输出。
		if row.Requested != requested || row.Model != tc.served || row.Cost == nil ||
			row.Cost.PricedAs != tc.pricedAs || math.Abs(row.Cost.Total-.0002216) > 1e-12 {
			t.Fatalf("请求模型 %q，实际模型 %q，预估成本 %+v", row.Requested, row.Model, row.Cost)
		}
	}
}

func TestCPASessionTracking(t *testing.T) {
	mock := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		writeReply(w, reply, false)
	}))
	defer mock.Close()
	l := start(t, mock.URL)
	l.watch(t, "POST", viewerA, l.admin, 204)

	sendWithSession := func(word, sessionHeader string) {
		t.Helper()
		req, err := http.NewRequestWithContext(context.Background(), "POST", l.url+chat,
			strings.NewReader(strings.Replace(payload, "synthetic", word, 1)))
		if err != nil {
			t.Fatal(err)
		}
		req.Header.Set("Authorization", "Bearer "+l.client)
		req.Header.Set("Content-Type", "application/json")
		if sessionHeader != "" {
			req.Header.Set("X-Session-ID", sessionHeader)
		}
		res, err := l.http.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		_, _ = io.ReadAll(res.Body)
		_ = res.Body.Close()
		if res.StatusCode != 200 {
			t.Fatal("会话测试请求失败", res.StatusCode)
		}
	}
	const rawSession = "synthetic-session-header-001"
	sendWithSession("session-first", rawSession)
	sendWithSession("session-second", rawSession)
	sendWithSession("session-solo", "")

	l.page(t, 3, 0)
	code, listBody := l.get(management+"requests", l.admin)
	if code != 200 || bytes.Contains(listBody, []byte(rawSession)) {
		t.Fatal("列表不应包含原始会话 ID", code)
	}
	var p monitor.Page
	if json.Unmarshal(listBody, &p) != nil || p.Total != 3 {
		t.Fatal("列表行数异常")
	}

	byKey := map[string][]monitor.Detail{}
	var solo *monitor.Detail
	for _, row := range p.Items {
		status, body := l.get(management+"detail?id="+row.ID, l.admin)
		var d monitor.Detail
		if status != 200 || json.Unmarshal(body, &d) != nil {
			t.Fatal("读取会话详情失败", status)
		}
		if d.Session == nil {
			continue
		}
		if d.Session.Inferred {
			c := d
			solo = &c
			continue
		}
		byKey[d.Session.Key] = append(byKey[d.Session.Key], d)
	}

	var explicitKey string
	for k, group := range byKey {
		if len(group) != 2 {
			continue
		}
		explicitKey = k
		v := group[0].Session
		if len(k) != 24 || v.Key != k || v.Total != 2 || len(v.Items) != 2 ||
			v.Items[0].Seq != 1 || v.Items[1].Seq != 2 || v.Active != 0 {
			t.Fatalf("显式会话视图异常: %+v", v)
		}
		if group[1].Session.ID != v.ID || group[1].Session.Inferred {
			t.Fatal("同一显式会话的两条请求未归到同一标识")
		}
		var filtered monitor.Page
		code, fb := l.get(management+"requests?session_key="+k, l.admin)
		if code != 200 || json.Unmarshal(fb, &filtered) != nil || filtered.Total != 2 {
			t.Fatalf("session_key 筛选结果异常: status=%d body=%s", code, fb)
		}
	}
	if explicitKey == "" {
		t.Fatal("带 X-Session-ID 的两条请求未形成显式会话分组")
	}
	if solo != nil && (solo.Session.Key == explicitKey || !solo.Session.Inferred) {
		t.Fatalf("无会话头请求的推断标记异常: %+v", solo.Session)
	}
	if code, _ := l.get(management+"requests?session_key=invalid", l.admin); code != 400 {
		t.Fatal("非法 session_key 未返回 400", code)
	}
	t.Log("已验证显式会话分组、推断标记、session_key 筛选与 URL 隐私")
}

func TestCPA(t *testing.T) {

	var retry atomic.Int32
	var large atomic.Int32
	mock := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		b, _ := io.ReadAll(r.Body)
		if bytes.Contains(b, []byte("hang")) {
			select {
			case <-r.Context().Done():
				return
			case <-time.After(5 * time.Second):
			}
		}
		if bytes.Contains(b, []byte("invalid-fixture")) {
			http.Error(w, `{"error":{"message":"fixture-failure"}}`, http.StatusBadRequest)
			return
		}
		if bytes.Contains(b, []byte("retry")) && retry.Add(1) == 1 {
			http.Error(w, `{"error":{"message":"temporary"}}`, 503)
			return
		}
		if len(b) >= 1<<20 && bytes.Contains(b, []byte(strings.Repeat("z", 1<<20))) {
			large.Add(1)
		}
		var data struct{ Stream bool }
		_ = json.Unmarshal(b, &data)
		writeReply(w, reply, data.Stream)
	}))
	defer mock.Close()
	l := start(t, mock.URL)
	for _, suffix := range []string{"requests", "detail"} {
		if code, _ := l.get(management+suffix, ""); code != 401 {
			t.Fatal("匿名访问", code)
		}
		if code, _ := l.get(resource+suffix, ""); code != 404 {
			t.Fatal("公开路由冲突", code)
		}
	}
	if code, _ := l.send(context.Background(), "POST", management+"prices", "", ""); code != 401 {
		t.Fatal("匿名更新价表未被拒绝", code)
	}
	if code, _ := l.send(context.Background(), "DELETE", management+"requests?viewer="+viewerA, "", ""); code != 401 {
		t.Fatal("匿名清空记录未被拒绝", code)
	}
	if code, _ := l.get(resource+"prices", ""); code != 404 {
		t.Fatal("公开路由不应提供价表", code)
	}
	// 隔离宿主的 HTTPS 代理指向不可用的回环端口，不连接价格服务。
	if code, _ := l.send(context.Background(), "POST", management+"prices", l.admin, ""); code != 502 {
		t.Fatal("离线更新未返回失败", code)
	}
	l.page(t, 0, 0)
	t.Log("已验证匿名隔离、静态页、管理鉴权及手动更新价表离线失败")
	body := func(word string) string { return strings.Replace(payload, "synthetic", word, 1) }
	run := func(ctx context.Context, request string) <-chan int {
		ch := make(chan int, 1)
		go func() {
			code, _ := l.send(ctx, "POST", chat, l.client, request)
			ch <- code
		}()
		return ch
	}
	for _, method := range []string{"POST", "PUT", "DELETE"} {
		l.watch(t, method, viewerA, "", 401)
	}
	if code, _ := l.get(resource+"watch", ""); code != 404 {
		t.Fatal("公开路由不应注册监听", code)
	}
	if <-run(context.Background(), body("unwatched")) != 200 {
		t.Fatal("未监听时请求失败")
	}
	l.watch(t, "POST", viewerA, l.admin, 204)
	l.page(t, 0, 0)
	slow := run(context.Background(), strings.Replace(body("hang"), `"model":`, `"service_tier":"priority","model":`, 1))
	p := l.page(t, 1, 1)
	if p.Items[0].ServiceTier != "priority" {
		t.Fatal("进行中请求缺少 Fast 档位")
	}
	id := p.Items[0].ID
	l.watch(t, "POST", viewerB, l.admin, 204)
	l.watch(t, "DELETE", viewerA, l.admin, 204)
	l.watch(t, "PUT", viewerA, l.admin, 410)
	l.watch(t, "PUT", viewerB, l.admin, 204)
	if p := l.page(t, 1, 1); p.Items[0].ID != id {
		t.Fatal("关闭一个页面后未共享原请求")
	}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	other := run(ctx, body("hang"))
	l.page(t, 2, 2)
	cancel()
	<-other
	if <-slow != 200 {
		t.Fatal("慢请求失败")
	}
	p = l.page(t, 2, 0)
	for _, r := range p.Items {
		if r.ID == id {
			if r.Status != "succeeded" || r.Duration == nil || *r.Duration < 4900 || len(r.Account) != 16 || r.Model != "test-upstream" {
				t.Fatal("慢请求终态错误")
			}
		} else if r.Status != "canceled" || r.Code != nil {
			t.Fatal("取消终态错误")
		}
	}
	t.Log("已验证并发、5 秒挂起、同行结束及取消")
	var slowDetail monitor.Detail
	eventually(t, func() bool {
		code, b := l.get(management+"detail?id="+id, l.admin)
		return code == 200 && json.Unmarshal(b, &slowDetail) == nil && slowDetail.Metrics != nil
	})
	if slowDetail.ServiceTier != "priority" || slowDetail.EffectiveServiceTier != "priority" {
		t.Fatal("结束后未保留客户端和出站请求的 Fast 档位")
	}
	t.Log("已验证 Fast 档位在进行中和用量关联后的展示数据")
	if slowDetail.CacheRate == nil || *slowDetail.CacheRate != 14.0/21 || slowDetail.Cost == nil ||
		!slowDetail.Cost.Custom || math.Abs(slowDetail.Cost.Total-0.000041) > 1e-12 {
		t.Fatal("未按上游模型、缓存用量和自定义价表估算费用")
	}
	t.Log("已验证缓存命中率、模型别名和自定义费用")
	stream := func() {
		code, b := l.send(context.Background(), "POST", "/v1/responses", l.client, `{"model":"demo","stream":true,"input":"hello"}`)
		if code != 200 || !bytes.Contains(b, []byte("response.completed")) || !bytes.Contains(b, []byte("fixture")) {
			t.Fatal("Responses SSE 不完整", code)
		}
	}
	stream()
	p = l.page(t, 3, 0)
	if !p.Items[0].Stream {
		t.Fatal("流式标记缺失")
	}
	conn, _, err := websocket.DefaultDialer.Dial("ws"+strings.TrimPrefix(l.url, "http")+"/v1/responses", http.Header{"Authorization": {"Bearer " + l.client}})
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	for range 2 {
		_ = conn.SetReadDeadline(time.Now().Add(30 * time.Second))
		if err := conn.WriteMessage(websocket.TextMessage, []byte(`{"type":"response.create","model":"demo","input":[{"role":"user","content":"hello"}]}`)); err != nil {
			t.Fatal(err)
		}
		for {
			var ev struct {
				Type string `json:"type"`
			}
			if err := conn.ReadJSON(&ev); err != nil {
				t.Fatal(err)
			}
			if ev.Type == "response.completed" {
				break
			}
		}
	}
	_ = conn.Close()
	l.page(t, 5, 0)
	t.Log("已验证 Responses SSE、同一 WebSocket 两轮执行")
	if <-run(context.Background(), body("retry")) != 200 || retry.Load() != 2 {
		t.Fatal("重试失败")
	}
	p = l.page(t, 6, 0)
	_, b := l.get(management+"detail?id="+p.Items[0].ID, l.admin)
	var d monitor.Detail
	if json.Unmarshal(b, &d) != nil || len(d.Attempts) != 2 || d.Status != "succeeded" {
		t.Fatal("重试选择与终态不符", len(d.Attempts))
	}
	if d.Attempts[0].Account == d.Attempts[1].Account || d.Account != d.Attempts[1].Account {
		t.Fatal("未按选择保留不同的 CPA 账号索引")
	}
	t.Log("已验证一次失败后切换账号成功")
	if code := <-run(context.Background(), body("invalid-fixture")); code != 400 {
		t.Fatal("上游错误状态变化", code)
	}
	p = l.page(t, 7, 0)
	if p.Items[0].Status != "failed" || p.Items[0].Code == nil || *p.Items[0].Code != 400 {
		t.Fatal("失败终态错误")
	}
	_, b = l.get(management+"detail?id="+p.Items[0].ID, l.admin)
	if bytes.Contains(b, []byte("fixture-failure")) {
		t.Fatal("错误正文泄露")
	}
	t.Log("已验证上游失败及错误正文隔离")
	big := strings.Replace(payload, "synthetic", strings.Repeat("z", 1<<20), 1)
	code, before := l.send(context.Background(), "POST", chat, l.client, big)
	if code != 200 {
		t.Fatal(code)
	}
	l.page(t, 8, 0)
	l.watch(t, "POST", viewerA, l.admin, 204)
	pending := run(context.Background(), body("hang"))
	activeID := l.page(t, 9, 1).Items[0].ID
	if code, _ := l.send(context.Background(), "DELETE", management+"requests?viewer="+viewerA, l.admin, ""); code != 204 {
		t.Fatal("手动清空失败", code)
	}
	l.page(t, 0, 0)
	for _, oldID := range []string{id, activeID} {
		if code, _ := l.get(management+"detail?id="+oldID, l.admin); code != 404 {
			t.Fatal("清空后仍可查询旧详情", code)
		}
	}
	l.watch(t, "PUT", viewerA, l.admin, 204)
	l.watch(t, "PUT", viewerB, l.admin, 204)
	if <-pending != 200 {
		t.Fatal("清空影响了进行中的请求")
	}
	l.page(t, 0, 0)
	l.watch(t, "DELETE", viewerA, l.admin, 204)
	if <-run(context.Background(), body("after-clear")) != 200 {
		t.Fatal("清空后新请求失败")
	}
	id = l.page(t, 1, 0).Items[0].ID
	t.Log("已验证手动清空共享记录、进行中请求透传与继续监听")
	l.watch(t, "DELETE", viewerB, l.admin, 204)
	l.page(t, 0, 0)
	l.watch(t, "POST", viewerA, l.admin, 204)
	l.page(t, 0, 0)
	if code, _ := l.get(management+"detail?id="+id, l.admin); code != 404 {
		t.Fatal("重新打开后仍可查询旧详情", code)
	}
	t.Log("已验证按需监听、多页面共享、最后一页离开清空")
	code, _ = l.send(context.Background(), "POST", chat, l.client, strings.Replace(payload, `"demo"`, `"kimi-k2.5"`, 1))
	if code != 200 {
		t.Fatal("本地文件账号请求失败", code)
	}
	p = l.page(t, 1, 0)
	code, b = l.get(management+"requests?viewer="+viewerA+"&accounts=1", l.admin)
	var result struct {
		Accounts map[string]struct {
			Email, Note, Provider string
			Priority              int
		}
	}
	if code != 200 || json.Unmarshal(b, &result) != nil || len(result.Accounts) != 1 || bytes.Contains(b, []byte("synthetic-only")) || bytes.Contains(b, []byte(mock.URL)) {
		t.Fatal("账号目录范围或字段异常")
	}
	info := result.Accounts[p.Items[0].Account]
	if info.Email != "demo+test@example.invalid" || info.Note != "测试账号" || info.Provider != "kimi" || info.Priority != 3 {
		t.Fatal("未能按原始索引解析完整账号信息")
	}
	_, b = l.get(management+"detail?id="+p.Items[0].ID, l.admin)
	if bytes.Contains(b, []byte("example.invalid")) {
		t.Fatal("账号邮箱不应写入请求详情")
	}
	t.Log("已验证按 CPA 账号索引查询完整邮箱、备注和优先级")
	// 验证带 X-Forwarded-For 的请求会提取首个有效客户端 IP，无转发头时为空。
	xffReq, err := http.NewRequestWithContext(context.Background(), "POST", l.url+chat, strings.NewReader(payload))
	if err != nil {
		t.Fatal(err)
	}
	xffReq.Header.Set("Authorization", "Bearer "+l.client)
	xffReq.Header.Set("Content-Type", "application/json")
	xffReq.Header.Set("X-Forwarded-For", "192.0.2.10, 198.51.100.1")
	xffRes, err := l.http.Do(xffReq)
	if err != nil {
		t.Fatal(err)
	}
	_, _ = io.ReadAll(xffRes.Body)
	_ = xffRes.Body.Close()
	if xffRes.StatusCode != 200 {
		t.Fatal("带 X-Forwarded-For 请求失败", xffRes.StatusCode)
	}
	p = l.page(t, 2, 0)
	if p.Items[0].ClientIP != "192.0.2.10" || p.Items[1].ClientIP != "" {
		t.Fatalf("客户端 IP 提取异常: %+v", p.Items)
	}
	t.Log("已验证 X-Forwarded-For 客户端 IP 提取与直连空值")
	for _, enabled := range []bool{false, true, false} {
		code, _ := l.send(context.Background(), "PATCH", management+"enabled", l.admin, fmt.Sprintf(`{"enabled":%t}`, enabled))
		if code != 200 {
			t.Fatal("切换临时插件失败", code)
		}
		eventually(t, func() bool {
			status, _ := l.get(resource+"open", "")
			return enabled && status == 200 || !enabled && status == 404
		})
		if enabled {
			code, _ := l.get(management+"requests", l.admin)
			if code != 200 {
				t.Fatal("重新启用失败")
			}
			continue
		}
		code, after := l.send(context.Background(), "POST", chat, l.client, big)
		if code != 200 || !bytes.Equal(before, after) {
			t.Fatal("关闭插件前后响应变化")
		}
		stream()
	}
	if large.Load() != 3 {
		t.Fatal("大正文未透传")
	}
	t.Log("已验证禁用、重新启用、再次禁用和 1 MiB 正文透传")
	// 只删除临时目录中的测试副本，不接收外部管理地址或密钥。
	code, _ = l.send(context.Background(), "DELETE", strings.TrimSuffix(management, "/"), l.admin, "")
	if code != 200 {
		t.Fatal("卸载临时插件失败", code)
	}
	eventually(t, func() bool { code, _ := l.get(management+"requests", l.admin); return code == 404 })
	t.Log("已验证临时实例卸载")
}
