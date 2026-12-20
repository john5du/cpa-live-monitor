package cpa

import (
	"bytes"
	"encoding/json"
	"net/url"
	"testing"
	"time"

	"github.com/john5du/cpa-live-monitor/internal/monitor"
	"github.com/router-for-me/CLIProxyAPI/v8/sdk/pluginabi"
	wire "github.com/router-for-me/CLIProxyAPI/v8/sdk/pluginabi/v2"
	"github.com/router-for-me/CLIProxyAPI/v8/sdk/pluginapi"
)

func TestAccountLookup(t *testing.T) {
	const first, last = "abcdef0123456789", "9876543210fedcba"
	const email, secret = "alice+demo@example.invalid", "sk-synthetic-only"
	w := watching(t, time.Now)
	h := Handler(w)
	calls := 0
	duplicate := false
	host := func(f *wire.Frame, consume func(*wire.Frame) error) error {
		calls++
		if f.Key.Name() != pluginabi.MethodHostAuthList {
			t.Fatal("不应访问其他宿主接口")
		}
		files := []pluginapi.HostAuthFileEntry{
			{AuthIndex: first, Provider: "codex", AccountType: "oauth", Email: email, Label: email, Note: "主力 01", Status: "active", Priority: 3, Path: secret, Account: secret, StatusMessage: secret},
			{AuthIndex: last, AccountType: "api_key", Name: "api.json", Label: "备用", Disabled: true, Note: secret, Account: secret, ID: secret, BaseURL: secret},
			{AuthIndex: "1122334455667788", Email: "other@example.invalid"},
		}
		if duplicate {
			files = append(files, files[0], files[0])
		}
		reply, err := wire.Encode(f.Key, wire.Success, struct {
			Files []pluginapi.HostAuthFileEntry `json:"files"`
		}{files})
		if err != nil {
			return err
		}
		defer reply.Expire()
		return consume(reply)
	}
	viewer := "01000000000000000000000000000000"
	read := func(q url.Values, host wire.InvokeFunc) []byte {
		t.Helper()
		var res pluginapi.ManagementResponse
		invokeHost(t, h, host, pluginabi.MethodManagementHandle, pluginapi.ManagementRequest{Method: "GET", Path: api + "requests", Query: q}, &res)
		if res.StatusCode != 200 || bytes.Contains(res.Body, []byte(secret)) || bytes.Contains(res.Body, []byte("other@example.invalid")) {
			t.Fatal("响应状态或账号范围错误")
		}
		return res.Body
	}
	q := url.Values{"viewer": {viewer}, "accounts": {"1"}}
	read(q, host)
	req := pluginapi.RequestInterceptRequest{RequestID: "r", TraceID: "tr"}
	invokeHost(t, h, host, pluginabi.MethodRequestInterceptBefore, req, nil)
	for _, index := range []string{first, last} {
		req.Metadata = map[string]any{"selected_auth_index": index, "selection_id": index}
		invokeHost(t, h, host, pluginabi.MethodRequestInterceptAfter, req, nil)
	}
	invokeHost(t, h, host, pluginabi.MethodUsageHandle, pluginapi.UsageRecord{RequestID: "u", SelectionID: last, AuthIndex: last, AuthType: "apikey", APIKey: secret}, nil)
	read(url.Values{"accounts": {"1"}}, host)
	read(url.Values{"accounts": {"1"}, "viewer": {viewer}, "q": {"unmatched"}}, host)
	read(url.Values{"viewer": {viewer}}, host)
	if calls != 0 {
		t.Fatal("空列表、请求回调或普通查询读取了账号目录")
	}
	var page struct {
		monitor.Page
		Accounts map[string]*accountInfo `json:"accounts"`
	}
	if err := json.Unmarshal(read(q, host), &page); err != nil {
		t.Fatal(err)
	}
	if calls != 1 || len(page.Items) != 1 || page.Items[0].Account != last || page.Items[0].Metrics == nil || page.Items[0].AuthType != "api_key" {
		t.Fatal("账号索引或认证类型映射错误")
	}
	a, b := page.Accounts[first], page.Accounts[last]
	if len(page.Accounts) != 2 || a == nil || a.Email != email || a.Note != "主力 01" || a.Provider != "codex" || a.AuthType != "oauth" || a.Status != "active" || a.Priority != 3 || b == nil || b.Label != "备用" || b.Status != "disabled" {
		t.Fatal("切换前后的账号信息不完整")
	}
	d, ok := w.Current().Detail(page.Items[0].ID)
	if !ok || len(d.Attempts) != 2 || d.Attempts[0].Account != first || d.Attempts[1].Account != last {
		t.Fatal("尝试索引错误")
	}
	q.Set("q", "unmatched")
	q.Set("detail", page.Items[0].ID)
	if !bytes.Contains(read(q, host), []byte(email)) {
		t.Fatal("列表变化后，打开的详情缺少之前尝试的账号")
	}
	q.Del("q")
	q.Del("detail")
	duplicate = true
	for _, body := range [][]byte{read(nil, host), read(q, nil), read(q, host)} {
		if bytes.Contains(body, []byte(email)) || !bytes.Contains(body, []byte(last)) {
			t.Fatal("账号信息写回了日志或账号不明确时未回退到原索引")
		}
	}
}

func TestAccountFields(t *testing.T) {
	file := authEntry{Name: "fixture-01.json", Provider: "demo", Label: "demo", Unavailable: true}
	if info := file.info(); info.Label != "fixture-01.json" || info.Status != "unavailable" {
		t.Fatal("未显示可用文件名或不可用状态")
	}
	if info := (authEntry{Label: "demo@example.invalid"}).info(); info.Email != "demo@example.invalid" {
		t.Fatal("标签中的合法邮箱未完整显示")
	}
	unsafe := authEntry{Name: "/tmp/fixture.json", Provider: "http://localhost", Note: "sk-synthetic", Email: "Example <a@example.invalid>", Label: "<b>demo</b>", Status: "untrusted", AccountType: "untrusted"}
	if *unsafe.info() != (accountInfo{}) {
		t.Fatal("账号信息包含未允许的字段值")
	}
}
