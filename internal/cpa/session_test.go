package cpa

import (
	"bytes"
	"encoding/json"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/john5du/cpa-live-monitor/internal/monitor"
	"github.com/router-for-me/CLIProxyAPI/v8/sdk/pluginabi"
	"github.com/router-for-me/CLIProxyAPI/v8/sdk/pluginapi"
)

func TestInferredSessionPrefixes(t *testing.T) {
	cases := []struct {
		id, lcp string
		want    bool
	}{
		{"lcp:v1:abcdef", "", true},
		{"lcp:xyz", "", true},
		{"ctx:v1:0123", "", true},
		{"derived:ctx:v1:0123", "", true},
		{"msg:0123456789abcdef", "", true},
		{"custom-shared-id", "custom-shared-id", true},
		{"claude:550e8400-e29b-41d4-a716-446655440000", "lcp:v1:other", false},
		{"codex:550e8400", "", false},
		{"pck:cache-key", "", false},
		{"", "", false},
	}
	for _, tc := range cases {
		if got := inferredSession(tc.id, tc.lcp); got != tc.want {
			t.Errorf("inferredSession(%q, %q) = %v, want %v", tc.id, tc.lcp, got, tc.want)
		}
	}
}

func TestSessionLifecycleOverManagementAPI(t *testing.T) {
	now := time.Unix(1700000000, 0)
	w := watching(t, func() time.Time { return now })
	h := Handler(w)
	canon := "ctx:v1:aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"
	parent := "claude:550e8400-e29b-41d4-a716-446655440000"
	explicit := "claude:explicit-session-id"

	for _, id := range []string{"req-1", "req-2", "req-3", "req-plain"} {
		invoke(t, h, pluginabi.MethodRequestInterceptBefore, pluginapi.RequestInterceptRequest{
			RequestID: id, RequestedModel: "demo", Model: "demo", SourceFormat: "openai",
		}, nil)
	}
	invoke(t, h, pluginabi.MethodRequestInterceptAfter, pluginapi.RequestInterceptRequest{
		RequestID: "req-1", RequestedModel: "demo", Model: "demo", SourceFormat: "openai",
		Metadata: map[string]any{
			"selection_id": "sel-1", "selected_auth_index": "0123456789abcdef",
			"canonical_session_id": canon, "parent_session_id": parent, "lcp_affinity_session_id": "lcp:v1:bbbb",
			"raw": "sk-should-not-leak",
		},
	}, nil)
	invoke(t, h, pluginabi.MethodRequestInterceptAfter, pluginapi.RequestInterceptRequest{
		RequestID: "req-3", RequestedModel: "demo", Model: "demo", SourceFormat: "openai",
		Metadata: map[string]any{
			"selection_id": "sel-3", "canonical_session_id": explicit,
		},
	}, nil)

	get := func(path string, q url.Values, status int) []byte {
		t.Helper()
		var res pluginapi.ManagementResponse
		invoke(t, h, pluginabi.MethodManagementHandle, pluginapi.ManagementRequest{Method: "GET", Path: path, Query: q}, &res)
		if res.StatusCode != status {
			t.Fatalf("GET %s status = %d, want %d", path, res.StatusCode, status)
		}
		for _, secret := range []string{"sk-should-not-leak"} {
			if bytes.Contains(res.Body, []byte(secret)) {
				t.Fatalf("response leaked %s", secret)
			}
		}
		return res.Body
	}

	// 按内部行键找到 req-1 的行 ID（Store.Detail 对外使用同样的行 ID）。
	s := w.Current()
	var row1ID string
	for _, r := range s.List(monitor.Query{}).Items {
		var d monitor.Detail
		if err := json.Unmarshal(get(api+"detail", url.Values{"id": {r.ID}}, 200), &d); err != nil {
			t.Fatal(err)
		}
		if d.Session != nil && d.Session.ID == canon {
			row1ID = r.ID
		}
	}
	if row1ID == "" {
		t.Fatal("did not find req-1 detail with session")
	}

	rawList := get(api+"requests", nil, 200)
	if bytes.Contains(rawList, []byte(canon)) || bytes.Contains(rawList, []byte(explicit)) || bytes.Contains(rawList, []byte(parent)) {
		t.Fatal("原始会话 ID 不应出现在列表响应中")
	}

	var d1 monitor.Detail
	if err := json.Unmarshal(get(api+"detail", url.Values{"id": {row1ID}}, 200), &d1); err != nil {
		t.Fatal(err)
	}
	if d1.Session == nil || !d1.Session.Inferred || d1.Session.ID != canon || d1.Session.Total != 1 {
		t.Fatalf("unexpected session detail: %+v", d1.Session)
	}
	if d1.Session.ParentID != parent || len(d1.Session.ParentKey) != 24 || d1.Session.ParentKey == d1.Session.Key {
		t.Fatalf("unexpected parent session fields: %+v", d1.Session)
	}

	// 非法 session_key 参数返回 400。
	for _, bad := range []string{"abc", strings.ToUpper(d1.Session.Key), "../../etc", "0x" + d1.Session.Key} {
		get(api+"requests", url.Values{"session_key": {bad}}, 400)
	}

	// 按内部键筛选：初始只命中 req-1；req-2 迟到的 After 归到同会话后命中 2 条。
	pageOf := func(sk string) monitor.Page {
		t.Helper()
		var p monitor.Page
		body := get(api+"requests", url.Values{"session_key": {sk}}, 200)
		if bytes.Contains(body, []byte(canon)) || bytes.Contains(body, []byte(explicit)) {
			t.Fatal("筛选响应不应包含原始会话 ID")
		}
		if err := json.Unmarshal(body, &p); err != nil {
			t.Fatal(err)
		}
		return p
	}
	if p := pageOf(d1.Session.Key); p.Total != 1 {
		t.Fatalf("initial filtered total = %d, want 1", p.Total)
	}

	invoke(t, h, pluginabi.MethodRequestInterceptAfter, pluginapi.RequestInterceptRequest{
		RequestID: "req-2", RequestedModel: "demo", Model: "demo",
		Metadata: map[string]any{"selection_id": "sel-2", "canonical_session_id": canon},
	}, nil)
	if p := pageOf(d1.Session.Key); p.Total != 2 {
		t.Fatalf("updated filtered total = %d, want 2", p.Total)
	}
	// 显式会话的键互不混淆。
	var otherDetail monitor.Detail
	for _, r := range s.List(monitor.Query{}).Items {
		if r.ID == row1ID {
			continue
		}
		var d monitor.Detail
		json.Unmarshal(get(api+"detail", url.Values{"id": {r.ID}}, 200), &d)
		if d.Session != nil && d.Session.ID == explicit {
			otherDetail = d
		}
	}
	if otherDetail.Session == nil || otherDetail.Session.Inferred || pageOf(otherDetail.Session.Key).Total != 1 {
		t.Fatalf("explicit session isolation failed: %+v", otherDetail.Session)
	}
}
