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
		if r.Menu != "" || r.Method != "GET" || !strings.HasPrefix(r.Path, api) {
			t.Fatal(r)
		}
	}
	if len(declared.Resources) != 4 || len(declared.Routes) != 2 || declared.Resources[0].Menu != "实时请求" {
		t.Fatal(declared)
	}
	for _, r := range declared.Resources[1:] {
		if r.Menu != "" {
			t.Fatal(r)
		}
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
		var res pluginapi.ManagementResponse
		invoke(t, h, pluginabi.MethodManagementHandle, pluginapi.ManagementRequest{Method: "GET", Path: resource + r.Path, Headers: headers, Query: query}, &res)
		if res.StatusCode != 200 || res.Headers.Get("Cache-Control") != "no-store" || !strings.Contains(res.Headers.Get("Content-Security-Policy"), "img-src 'self'") {
			t.Fatal(r.Path, res.StatusCode, res.Headers)
		}
		if r.Path == "icon.svg" && res.Headers.Get("Content-Type") != "image/svg+xml; charset=utf-8" {
			t.Fatal("icon.svg Content-Type 错误", res.Headers.Get("Content-Type"))
		}
		for _, bad := range []string{private, email, markup, "onload", "independent", "example.invalid", item.ID, item.Account} {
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
	s := monitor.New(time.Now)
	h := Handler(s)
	var out pluginapi.RequestInterceptResponse
	invoke(t, h, pluginabi.MethodRequestInterceptBefore, struct{ RequestID int }{42}, &out)
	if !reflect.DeepEqual(out, pluginapi.RequestInterceptResponse{}) || s.List(monitor.Query{}).Total != 0 {
		t.Fatal("解码失败没有原样放行")
	}
}

func TestTraceFallbackWithoutSelectionID(t *testing.T) {
	start := time.Unix(1700000000, 0)
	s := monitor.New(func() time.Time { return start })
	h := Handler(s)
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
