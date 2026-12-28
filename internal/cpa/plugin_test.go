package cpa

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/url"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/john5du/cpa-live-monitor"
	"github.com/john5du/cpa-live-monitor/internal/monitor"
	"github.com/john5du/cpa-live-monitor/internal/web"
	"github.com/router-for-me/CLIProxyAPI/v8/sdk/pluginabi"
	wire "github.com/router-for-me/CLIProxyAPI/v8/sdk/pluginabi/v2"
	"github.com/router-for-me/CLIProxyAPI/v8/sdk/pluginapi"
)

// 通过 SDK 编解码帧，覆盖名称、结构投影及借用内存的生命周期。
func invoke(t testing.TB, h wire.Handler, method string, in, out any) {
	t.Helper()
	invokeHost(t, h, nil, method, in, out)
}

func invokeHost(t testing.TB, h wire.Handler, host wire.InvokeFunc, method string, in, out any) {
	t.Helper()
	key, ok := wire.Lookup(wire.Plugin, method)
	if !ok {
		t.Fatal(method)
	}
	f, err := wire.Encode(key, wire.Request, in)
	if err != nil {
		t.Fatal(err)
	}
	reply, err := wire.Handle(f, host, h)
	f.Expire()
	if err != nil {
		t.Fatal(err)
	}
	defer reply.Expire()
	if reply.Kind != wire.Success {
		t.Fatalf("%s 调用未成功", method)
	}
	if out != nil {
		if err = wire.Decode(reply, out); err != nil {
			t.Fatal(err)
		}
	}
}

func TestRegistration(t *testing.T) {
	h := Handler(monitor.NewWatchers(time.Now))
	for _, method := range []string{pluginabi.MethodPluginRegister, pluginabi.MethodPluginReconfigure} {
		var reg registration
		invoke(t, h, method, struct{}{}, &reg)
		if reg.Schema != 16 || len(reg.Capabilities) != 6 ||
			reg.Metadata.Name != livemonitor.Name || reg.Metadata.Version != livemonitor.Version() ||
			reg.Metadata.Author != livemonitor.Author || reg.Metadata.GitHubRepository != livemonitor.Repository ||
			reg.Metadata.Logo != livemonitor.Logo {
			t.Fatal(reg)
		}
		for _, name := range []string{"management_api", "request_interceptor", "request_interceptor_omit_body_before", "request_interceptor_omit_body_after", "request_lifecycle_plugin", "usage_plugin"} {
			if !reg.Capabilities[name] {
				t.Fatal(name)
			}
		}
	}
	var declared registrationRoutes
	invoke(t, h, pluginabi.MethodManagementRegister, struct{}{}, &declared)
	for _, r := range declared.Routes {
		allowed := r.Menu == "" && strings.HasPrefix(r.Path, api) &&
			((r.Method == "GET" && r.Path != api+"watch") ||
				(r.Method == "POST" && (r.Path == api+"watch" || r.Path == api+"prices")) ||
				(r.Method == "PUT" && (r.Path == api+"watch" || r.Path == api+"settings")) ||
				(r.Method == "DELETE" && (r.Path == api+"watch" || r.Path == api+"requests")))
		if !allowed {
			t.Fatal(r)
		}
	}
	if len(declared.Resources) != 1+len(web.ResourcePaths()) || len(declared.Routes) != 9 || declared.Resources[0].Menu != "实时请求" {
		t.Fatal(declared)
	}
	for _, r := range declared.Resources[1:] {
		if r.Menu != "" {
			t.Fatal(r)
		}
	}
	invoke(t, h, pluginabi.MethodPluginQuiesce, struct{}{}, nil)
}

func watching(t *testing.T, now func() time.Time) *monitor.Watchers {
	t.Helper()
	w := monitor.NewWatchers(now)
	t.Cleanup(w.Close)
	w.Watch([16]byte{1}, true)
	return w
}

func TestObservationAndPrivacy(t *testing.T) {
	start := time.Unix(1700000000, 0)
	h := Handler(watching(t, func() time.Time { return start }))
	const private = "sk-synthetic-fixture"
	const email = "test@example.invalid"
	const markup = "<svg onload=alert(1)>"
	headers := http.Header{"Authorization": {private}}
	original := bytes.Repeat([]byte(markup), 65536)
	req := pluginapi.RequestInterceptRequest{RequestID: "life", TraceID: "trace", Model: "alias", RequestedModel: "alias", SourceFormat: "openai", Body: bytes.Clone(original), Headers: headers, Metadata: map[string]any{"selected_auth_index": email, "selection_id": "choice", "reasoning_effort": "high", "raw": private}}
	for _, method := range []string{pluginabi.MethodRequestInterceptBefore, pluginabi.MethodRequestInterceptAfter} {
		var result pluginapi.RequestInterceptResponse
		invoke(t, h, method, req, &result)
		if !reflect.DeepEqual(result, pluginapi.RequestInterceptResponse{}) || !bytes.Equal(req.Body, original) || headers.Get("Authorization") != private {
			t.Fatal("请求被修改")
		}
		req.Model = "upstream"
	}
	invoke(t, h, pluginabi.MethodRequestComplete, pluginapi.RequestCompletion{RequestID: "life", TraceID: "trace", Outcome: pluginapi.RequestCompletionSucceeded, StartedAt: start, CompletedAt: start.Add(time.Second), StatusCode: 200, Error: markup}, nil)
	invoke(t, h, pluginabi.MethodUsageHandle, pluginapi.UsageRecord{RequestID: "independent", TraceID: "trace", SelectionID: "choice", Provider: "demo", ResponseModel: "served", APIKey: private, AuthIndex: email, AuthID: private, BaseURL: "https://example.invalid", Failure: pluginapi.UsageFailure{Body: markup}, ResponseHeaders: headers, Detail: pluginapi.UsageDetail{InputTokens: 20, OutputTokens: 5, CacheReadTokens: 8, CacheCreationTokens: 3, ReasoningTokens: 1}, TTFT: time.Millisecond * 77}, nil)
	read := func(path string, q url.Values, expected int) []byte {
		t.Helper()
		var res pluginapi.ManagementResponse
		invoke(t, h, pluginabi.MethodManagementHandle, pluginapi.ManagementRequest{Method: "GET", Path: path, Headers: headers, Query: q}, &res)
		if res.StatusCode != expected || res.Headers.Get("Cache-Control") != "no-store" {
			t.Fatal(path, res.StatusCode)
		}
		for _, bad := range []string{private, email, markup, "onload", "independent", "example.invalid"} {
			if bytes.Contains(res.Body, []byte(bad)) {
				t.Fatal("响应包含非白名单信息")
			}
		}
		return res.Body
	}
	var page monitor.Page
	if json.Unmarshal(read(api+"requests", url.Values{"status": {"succeeded"}, "q": {"served"}}, 200), &page) != nil || page.Total != 1 {
		t.Fatal("列表或用量未关联")
	}
	item := page.Items[0]
	if item.Account != "" {
		t.Fatal("不能将邮箱当作账号索引显示")
	}
	if item.Effort != "high" || item.Metrics == nil || *item.Input != 20 || *item.Output != 5 || *item.Read != 8 || *item.Write != 3 || *item.Reasoning != 1 || *item.TTFT != 77 || *item.Duration != 1000 {
		t.Fatal("用量映射错误")
	}
	query := url.Values{"id": {item.ID}}
	read(api+"detail", query, 200)
	read(api+"detail", nil, 404)
	for _, r := range routes().Resources {
		var res pluginapi.ManagementResponse
		invoke(t, h, pluginabi.MethodManagementHandle, pluginapi.ManagementRequest{Method: "GET", Path: resource + r.Path, Headers: headers, Query: query}, &res)
		if res.StatusCode != 200 || res.Headers.Get("Cache-Control") != "no-store" || !strings.Contains(res.Headers.Get("Content-Security-Policy"), "img-src 'self'") {
			t.Fatal(r.Path, res.StatusCode, res.Headers)
		}
		if r.Path == "icon.svg" && res.Headers.Get("Content-Type") != "image/svg+xml; charset=utf-8" {
			t.Fatal("icon.svg Content-Type 错误", res.Headers.Get("Content-Type"))
		}
		for _, bad := range []string{private, email, markup, "onload", "independent", "example.invalid", item.ID} {
			if bytes.Contains(res.Body, []byte(bad)) {
				t.Fatal("静态资源包含记录或非白名单信息")
			}
		}
		if len(res.Body) == 0 {
			t.Fatal("静态资源为空", r.Path)
		}
	}
	read(resource+"requests", query, 404)
	read(resource+"detail", query, 404)
	read(api+"requests", url.Values{"q": {strings.Repeat("a", 257)}}, 400)
}

func TestInvalidObservationPassesThrough(t *testing.T) {
	w := watching(t, time.Now)
	h := Handler(w)
	var out pluginapi.RequestInterceptResponse
	invoke(t, h, pluginabi.MethodRequestInterceptBefore, struct{ RequestID int }{42}, &out)
	if !reflect.DeepEqual(out, pluginapi.RequestInterceptResponse{}) || w.Current().List(monitor.Query{}).Total != 0 {
		t.Fatal("解码失败没有原样放行")
	}
}

func TestServiceTierProjection(t *testing.T) {
	w := watching(t, func() time.Time { return time.Unix(1700000000, 0) })
	h := Handler(w)
	req := pluginapi.RequestInterceptRequest{
		RequestID: "life", Metadata: map[string]any{"selection_id": "pick", "service_tier": " Fast "},
	}
	invoke(t, h, pluginabi.MethodRequestInterceptBefore, req, nil)
	row := w.Current().List(monitor.Query{}).Items[0]
	if row.ServiceTier != "priority" || row.Metrics != nil {
		t.Fatal("首次回调未识别客户端 Fast 请求")
	}
	invoke(t, h, pluginabi.MethodRequestInterceptAfter, req, nil)
	invoke(t, h, pluginabi.MethodUsageHandle, pluginapi.UsageRecord{
		RequestID: "usage", SelectionID: "pick", ServiceTier: "fast",
		EffectiveServiceTier: "PRIORITY", ResponseServiceTier: "default",
	}, nil)
	d, ok := w.Current().Detail(row.ID)
	if !ok || d.ServiceTier != "priority" || d.Metrics == nil || d.Metrics.ServiceTier != "priority" ||
		d.EffectiveServiceTier != "priority" || d.ResponseServiceTier != "default" {
		t.Fatal("客户端、转发和响应档位未正确区分")
	}
}

func TestTraceFallbackWithoutSelectionID(t *testing.T) {
	start := time.Unix(1700000000, 0)
	h := Handler(watching(t, func() time.Time { return start }))
	const private = "sk-synthetic-default-scheduler"
	const email = "default@example.invalid"
	req := pluginapi.RequestInterceptRequest{
		RequestID: "life-default", TraceID: "trace-default",
		Model: "alias", RequestedModel: "alias", SourceFormat: "openai-response", Stream: true,
		Metadata: map[string]any{"selected_auth_index": email, "reasoning_effort": "high", "raw": private},
	}
	var out pluginapi.RequestInterceptResponse
	invoke(t, h, pluginabi.MethodRequestInterceptBefore, req, &out)
	req.Model = "upstream-model"
	invoke(t, h, pluginabi.MethodRequestInterceptAfter, req, &out)
	invoke(t, h, pluginabi.MethodRequestComplete, pluginapi.RequestCompletion{
		RequestID: "life-default", TraceID: "trace-default", Outcome: pluginapi.RequestCompletionSucceeded,
		StartedAt: start, CompletedAt: start.Add(2 * time.Second), StatusCode: 200,
	}, nil)
	invoke(t, h, pluginabi.MethodUsageHandle, pluginapi.UsageRecord{
		RequestID: "usage-independent", TraceID: "trace-default",
		Provider: "codex", ResponseModel: "served-model", AuthIndex: email, APIKey: private,
		ReasoningEffort: "xhigh", TTFT: 64 * time.Millisecond,
		Detail: pluginapi.UsageDetail{InputTokens: 30, OutputTokens: 12, CacheReadTokens: 16},
	}, nil)
	read := func(path string, q url.Values) []byte {
		t.Helper()
		var res pluginapi.ManagementResponse
		invoke(t, h, pluginabi.MethodManagementHandle, pluginapi.ManagementRequest{Method: "GET", Path: path, Query: q}, &res)
		if res.StatusCode != 200 {
			t.Fatalf("%s status=%d", path, res.StatusCode)
		}
		for _, bad := range []string{private, email, "usage-independent"} {
			if bytes.Contains(res.Body, []byte(bad)) {
				t.Fatalf("响应泄露 %s", bad)
			}
		}
		return res.Body
	}
	var page monitor.Page
	if json.Unmarshal(read(api+"requests", nil), &page) != nil || page.Total != 1 {
		t.Fatalf("unexpected page: %+v", page)
	}
	item := page.Items[0]
	if item.Provider != "codex" || item.Model != "served-model" || item.Effort != "xhigh" {
		t.Fatalf("unexpected item metadata: %+v", item)
	}
	if item.Metrics == nil || !item.Inferred || *item.TTFT != 64 || *item.Input != 30 || *item.Output != 12 || *item.Read != 16 {
		t.Fatalf("unexpected item metrics: %+v", item.Metrics)
	}
	var d monitor.Detail
	if json.Unmarshal(read(api+"detail", url.Values{"id": {item.ID}}), &d) != nil {
		t.Fatal("failed to decode detail")
	}
	if d.Metrics == nil || !d.Inferred || len(d.Attempts) != 1 || d.Attempts[0].Usage == nil || !d.Attempts[0].Usage.Inferred || d.Attempts[0].Usage.Effort != "xhigh" {
		t.Fatalf("unexpected detail: %+v", d)
	}
}

func TestWatchLifecycle(t *testing.T) {
	now := time.Unix(1700000000, 0)
	w := monitor.NewWatchers(func() time.Time { return now })
	defer w.Close()
	h := Handler(w)
	call := func(method, path string, q url.Values, status int) []byte {
		t.Helper()
		var out pluginapi.ManagementResponse
		invoke(t, h, pluginabi.MethodManagementHandle, pluginapi.ManagementRequest{Method: method, Path: path, Query: q}, &out)
		if out.StatusCode != status || out.Headers.Get("Cache-Control") != "no-store" {
			t.Fatalf("%s %s: got %d, want %d", method, path, out.StatusCode, status)
		}
		return out.Body
	}
	viewer := url.Values{"viewer": {"00112233445566778899aabbccddeeff"}}
	call("GET", resource+"open", nil, 200)
	call("POST", resource+"watch", viewer, 404)
	call("POST", api+"watch", nil, 400)
	call("POST", api+"watch", url.Values{"viewer": {strings.Repeat("z", 32)}}, 400)
	call("GET", api+"requests", nil, 200)
	call("GET", api+"requests", viewer, 410)
	call("DELETE", api+"requests", viewer, 410)
	call("PUT", api+"watch", viewer, 410)
	if w.Current() != nil {
		t.Fatal("未显式加入就开始记录")
	}
	var passthrough pluginapi.RequestInterceptResponse
	req := pluginapi.RequestInterceptRequest{RequestID: "before-open", Model: "demo"}
	invoke(t, h, pluginabi.MethodRequestInterceptBefore, req, &passthrough)
	if !reflect.DeepEqual(passthrough, pluginapi.RequestInterceptResponse{}) {
		t.Fatal("无人监听时改写了请求")
	}
	call("POST", api+"watch", viewer, 204)
	invoke(t, h, pluginabi.MethodRequestInterceptAfter, req, nil)
	invoke(t, h, pluginabi.MethodRequestComplete, pluginapi.RequestCompletion{RequestID: req.RequestID, Outcome: pluginapi.RequestCompletionSucceeded}, nil)
	req.RequestID = "after-open"
	invoke(t, h, pluginabi.MethodRequestInterceptBefore, req, nil)
	now = now.Add(time.Minute)
	var page monitor.Page
	if json.Unmarshal(call("GET", api+"requests", viewer, 200), &page) != nil || page.Total != 1 || page.Active != 1 {
		t.Fatal("补录了打开页面前的请求，或未记录新请求")
	}
	id := url.Values{"id": {page.Items[0].ID}}
	now = now.Add(time.Minute)
	call("GET", api+"detail", id, 200) // 列表轮询已续期。
	call("DELETE", resource+"requests", viewer, 404)
	call("DELETE", api+"requests", nil, 400)
	call("DELETE", api+"requests", url.Values{"viewer": {strings.Repeat("z", 32)}}, 400)
	call("DELETE", api+"requests", url.Values{"viewer": {strings.Repeat("0", 32)}}, 410)
	call("GET", api+"detail", id, 200)
	call("DELETE", api+"requests", viewer, 204)
	call("GET", api+"detail", id, 404)
	if json.Unmarshal(call("GET", api+"requests", viewer, 200), &page) != nil || page.Total != 0 || page.Active != 0 {
		t.Fatal("清空后仍有记录")
	}
	call("DELETE", api+"requests", viewer, 204)
	req.RequestID = "after-clear"
	invoke(t, h, pluginabi.MethodRequestInterceptBefore, req, nil)
	if json.Unmarshal(call("GET", api+"requests", viewer, 200), &page) != nil || page.Total != 1 {
		t.Fatal("清空后未继续记录")
	}
	id = url.Values{"id": {page.Items[0].ID}}
	call("DELETE", api+"watch", viewer, 204)
	call("GET", api+"requests", viewer, 410)
	call("GET", api+"detail", id, 404)
	call("POST", api+"watch", viewer, 204)
	invoke(t, h, pluginabi.MethodPluginQuiesce, struct{}{}, nil)
	if w.Current() != nil {
		t.Fatal("插件静默后仍在记录")
	}
}

func TestClientIPAndHostLookup(t *testing.T) {
	w := monitor.NewWatchers(time.Now)
	defer w.Close()
	lookupCalls := 0
	h := handlerWithLookup(w, nil, func(_ context.Context, ip string) ([]string, error) {
		lookupCalls++
		if ip == "192.168.1.25" {
			return []string{"dev-box.lan."}, nil
		}
		return nil, nil
	})
	viewer := url.Values{"viewer": {"00112233445566778899aabbccddeeff"}}
	var watchRes pluginapi.ManagementResponse
	invoke(t, h, pluginabi.MethodManagementHandle, pluginapi.ManagementRequest{Method: "POST", Path: api + "watch", Query: viewer}, &watchRes)
	if watchRes.StatusCode != 204 {
		t.Fatalf("watch POST status = %d", watchRes.StatusCode)
	}
	const secret = "sk-synthetic-ip-header-test"
	headers := http.Header{
		"Authorization":   {secret},
		"X-Forwarded-For": {"192.168.1.25, 10.0.0.1"},
		"X-Real-IP":       {"10.0.0.2"},
	}
	var out pluginapi.RequestInterceptResponse
	invoke(t, h, pluginabi.MethodRequestInterceptBefore, pluginapi.RequestInterceptRequest{
		RequestID: "req-ip", TraceID: "tr-ip", Model: "demo", SourceFormat: "openai", Headers: headers,
	}, &out)
	if !reflect.DeepEqual(out, pluginapi.RequestInterceptResponse{}) || headers.Get("X-Forwarded-For") != "192.168.1.25, 10.0.0.1" {
		t.Fatal("请求头被修改")
	}

	// 不带 viewer 的只读查询不应触发主机名反查。
	var readOnly pluginapi.ManagementResponse
	invoke(t, h, pluginabi.MethodManagementHandle, pluginapi.ManagementRequest{Method: "GET", Path: api + "requests"}, &readOnly)
	if readOnly.StatusCode != 200 || lookupCalls != 0 || bytes.Contains(readOnly.Body, []byte(secret)) {
		t.Fatalf("unexpected read-only response: status=%d calls=%d", readOnly.StatusCode, lookupCalls)
	}

	var withViewer pluginapi.ManagementResponse
	invoke(t, h, pluginabi.MethodManagementHandle, pluginapi.ManagementRequest{Method: "GET", Path: api + "requests", Query: viewer}, &withViewer)
	if withViewer.StatusCode != 200 || bytes.Contains(withViewer.Body, []byte(secret)) || bytes.Contains(withViewer.Body, []byte("10.0.0.1")) {
		t.Fatalf("unexpected viewer response: status=%d body=%s", withViewer.StatusCode, withViewer.Body)
	}
	var page struct {
		monitor.Page
		Hosts map[string]string `json:"hosts"`
	}
	if err := json.Unmarshal(withViewer.Body, &page); err != nil {
		t.Fatal(err)
	}
	if page.Total != 1 || page.Items[0].ClientIP != "192.168.1.25" || page.Hosts["192.168.1.25"] != "dev-box.lan" || lookupCalls != 1 {
		t.Fatalf("unexpected page or hosts: %+v calls=%d", page, lookupCalls)
	}

	// 最后一个页面离开应清空主机名缓存。
	invoke(t, h, pluginabi.MethodManagementHandle, pluginapi.ManagementRequest{Method: "DELETE", Path: api + "watch", Query: viewer}, &watchRes)
	invoke(t, h, pluginabi.MethodManagementHandle, pluginapi.ManagementRequest{Method: "POST", Path: api + "watch", Query: viewer}, &watchRes)
	invoke(t, h, pluginabi.MethodRequestInterceptBefore, pluginapi.RequestInterceptRequest{
		RequestID: "req-ip-2", TraceID: "tr-ip-2", Model: "demo", SourceFormat: "openai", Headers: headers,
	}, &out)
	invoke(t, h, pluginabi.MethodManagementHandle, pluginapi.ManagementRequest{Method: "GET", Path: api + "requests", Query: viewer}, &withViewer)
	if lookupCalls != 2 {
		t.Fatalf("expected cache cleared when last viewer left, lookupCalls=%d", lookupCalls)
	}
}
