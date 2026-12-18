package cpa

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/url"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/john5du/cpa-live-monitor"
	"github.com/john5du/cpa-live-monitor/internal/monitor"
	"github.com/router-for-me/CLIProxyAPI/v8/sdk/pluginabi"
	wire "github.com/router-for-me/CLIProxyAPI/v8/sdk/pluginabi/v2"
	"github.com/router-for-me/CLIProxyAPI/v8/sdk/pluginapi"
)

// 通过 SDK 编解码帧，覆盖名称、结构投影及借用内存的生命周期。
func invoke(t testing.TB, h wire.Handler, method string, in, out any) {
	t.Helper()
	key, ok := wire.Lookup(wire.Plugin, method)
	if !ok {
		t.Fatal(method)
	}
	f, err := wire.Encode(key, wire.Request, in)
	if err != nil {
		t.Fatal(err)
	}
	reply, err := wire.Handle(f, nil, h)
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
	h := Handler(monitor.New(time.Now))
	for _, method := range []string{pluginabi.MethodPluginRegister, pluginabi.MethodPluginReconfigure} {
		var reg registration
		invoke(t, h, method, struct{}{}, &reg)
		if reg.Schema != 16 || len(reg.Capabilities) != 6 ||
			reg.Metadata.Name != livemonitor.Name || reg.Metadata.Version != livemonitor.Version() ||
			reg.Metadata.Author != livemonitor.Author || reg.Metadata.GitHubRepository != livemonitor.Repository {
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
		if r.Menu != "" || r.Method != "GET" || !strings.HasPrefix(r.Path, api) {
			t.Fatal(r)
		}
	}
	if len(declared.Resources) != 3 || len(declared.Routes) != 2 || declared.Resources[0].Menu != "实时请求" {
		t.Fatal(declared)
	}
	invoke(t, h, pluginabi.MethodPluginQuiesce, struct{}{}, nil)
}

func TestObservationAndPrivacy(t *testing.T) {
	start := time.Unix(1700000000, 0)
	s := monitor.New(func() time.Time { return start })
	h := Handler(s)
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
	if item.Effort != "high" || item.Metrics == nil || *item.Input != 20 || *item.Output != 5 || *item.Read != 8 || *item.Write != 3 || *item.Reasoning != 1 || *item.TTFT != 77 || *item.Duration != 1000 {
		t.Fatal("用量映射错误")
	}
	query := url.Values{"id": {item.ID}}
	read(api+"detail", query, 200)
	read(api+"detail", nil, 404)
	for _, r := range routes().Resources {
		if body := read(resource+r.Path, query, 200); len(body) == 0 || bytes.Contains(body, []byte(item.ID)) || bytes.Contains(body, []byte(item.Account)) {
			t.Fatal("静态资源包含记录")
		}
	}
	read(resource+"requests", query, 404)
	read(resource+"detail", query, 404)
	read(api+"requests", url.Values{"q": {strings.Repeat("a", 257)}}, 400)
}

func TestInvalidObservationPassesThrough(t *testing.T) {
	s := monitor.New(time.Now)
	h := Handler(s)
	var out pluginapi.RequestInterceptResponse
	invoke(t, h, pluginabi.MethodRequestInterceptBefore, struct{ RequestID int }{42}, &out)
	if !reflect.DeepEqual(out, pluginapi.RequestInterceptResponse{}) || s.List(monitor.Query{}).Total != 0 {
		t.Fatal("解码失败没有原样放行")
	}
}
