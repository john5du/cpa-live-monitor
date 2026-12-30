package monitor

import (
	"fmt"
	"strings"
	"testing"
	"time"
)

func TestSessionTextWhitelist(t *testing.T) {
	hex64 := strings.Repeat("ab", 32)
	valid := []string{
		"550e8400-e29b-41d4-a716-446655440000",
		"claude:550e8400-e29b-41d4-a716-446655440000",
		"claude:550e8400:agent:sub_1",
		"ctx:v1:" + hex64,
		"lcp:v1:" + hex64,
		"codex:sess_01#deadbeef",
	}
	for _, v := range valid {
		if got := sessionText("  " + v + "  "); got != v {
			t.Fatalf("sessionText(%q) = %q", v, got)
		}
	}
	invalid := []string{
		"", "   ", " sk-live-secret", "Bearer token", "ghp_abcdef", "github_pat_xyz",
		"foo/bar", "foo@bar", "a://b", "a?b=c", "a b", "-lead", ":lead", strings.Repeat("a", 257),
		"claude:会话", "line\nbreak",
	}
	for _, v := range invalid {
		if got := sessionText(v); got != "" {
			t.Fatalf("sessionText(%q) = %q, want empty", v, got)
		}
	}
}

func TestSessionAggregationAndFilter(t *testing.T) {
	s, now := fixture()
	price := &Price{Input: 2, Output: 8, Read: 0.5, Write: 2.5}
	sess := "claude:550e8400-e29b-41d4-a716-446655440000"
	parent := "claude:11111111-2222-4333-8444-555555555555"

	r1 := Request{ID: "r1", Requested: "m1"}
	s.Before(r1)
	*now = now.Add(time.Second)
	// Before 未带会话时，After 补上会话与父会话。
	s.After(Request{ID: "r1", Session: sess, ParentSession: parent}, Selection{ID: "sel1", Model: "m1-up", Account: "0123456789abcdef"})
	s.Complete(r1, Completion{Status: "succeeded", Code: 200, Start: *now, End: now.Add(2 * time.Second)})
	s.Use(Usage{ID: "u1", Selection: "sel1", Account: "0123456789abcdef", Model: "m1-up", Provider: "openai",
		Format: OpenAITokens, CustomPrice: price, Input: 100, Read: 50, Output: 20})

	*now = now.Add(10 * time.Second)
	r2 := Request{ID: "r2", Requested: "m2", Session: sess}
	s.Before(r2)
	s.After(r2, Selection{ID: "sel2", Model: "m2-up", Account: "fedcba9876543210"})
	// 已归类会话不被后续回调中的其他值覆盖。
	s.After(Request{ID: "r2", Session: "claude:other-session-should-not-overwrite"}, Selection{ID: "sel2b", Model: "m2-up", Account: "fedcba9876543210"})

	s.Before(Request{ID: "other", Requested: "m1", Session: "codex:other"})
	s.Before(Request{ID: "none", Requested: "m1"})

	r1id := s.key("row", "r1")
	d1, ok := s.Detail(r1id)
	if !ok || d1.Session == nil {
		t.Fatalf("expected session view, got %+v", d1.Session)
	}
	v := d1.Session
	if v.ID != sess || v.Inferred || len(v.Key) != 24 {
		t.Fatalf("unexpected session identity: %+v", v)
	}
	if v.ParentID != parent || len(v.ParentKey) != 24 || v.ParentKey == v.Key {
		t.Fatalf("unexpected parent session: %+v", v)
	}
	if v.Total != 2 || v.Active != 1 || v.Accounts != 2 {
		t.Fatalf("unexpected session counts: %+v", v)
	}
	if v.Input == nil || *v.Input != 100 || v.Output == nil || *v.Output != 20 || v.CacheRead == nil || *v.CacheRead != 50 {
		t.Fatalf("unexpected token sums: %+v", v)
	}
	wantCost := (50*2 + 50*0.5 + 20*8) / 1e6
	if v.Cost == nil || *v.Cost < wantCost*0.999 || *v.Cost > wantCost*1.001 {
		t.Fatalf("unexpected cost sum: %v want %v", v.Cost, wantCost)
	}
	if len(v.Items) != 2 || v.Items[0].Seq != 1 || v.Items[1].Seq != 2 ||
		v.Items[0].ID != r1id || v.Items[1].ID != s.key("row", "r2") || v.Items[1].Status != "active" {
		t.Fatalf("unexpected items order/seq: %+v", v.Items)
	}
	if v.Items[1].Account != "fedcba9876543210" || v.Items[0].Account != "0123456789abcdef" {
		t.Fatalf("unexpected item accounts: %+v", v.Items)
	}

	page := s.List(Query{SessionKey: v.Key})
	if page.Total != 2 {
		t.Fatalf("session filter total = %d, want 2", page.Total)
	}
	if got := s.List(Query{SessionKey: v.Key, Status: "active"}); got.Total != 1 {
		t.Fatalf("session+status filter total = %d, want 1", got.Total)
	}
	if got := s.List(Query{SessionKey: "unknown"}); got.Total != 0 {
		t.Fatalf("unknown session filter total = %d", got.Total)
	}

	otherRowID := s.key("row", "other")
	otherDetail, _ := s.Detail(otherRowID)
	indexes := s.AccountIndexes([]Row{otherDetail.Row}, r1id)
	if !indexes["0123456789abcdef"] || !indexes["fedcba9876543210"] {
		t.Fatalf("AccountIndexes missing session peer account: %+v", indexes)
	}

	if dNone, _ := s.Detail(s.key("row", "none")); dNone.Session != nil {
		t.Fatal("request without session must not expose session view")
	}
	s.Before(Request{ID: "bad", Requested: "m1", Session: "sk-secret-value"})
	if dBad, _ := s.Detail(s.key("row", "bad")); dBad.Session != nil {
		t.Fatal("credential-like session must be dropped")
	}
}

func TestSessionSeqFollowsCreationOrderAndInferredFlag(t *testing.T) {
	s, now := fixture()
	ctxSession := "ctx:v1:" + strings.Repeat("01", 32)

	s.Before(Request{ID: "first-created", Requested: "m"})
	*now = now.Add(time.Second)
	s.Before(Request{ID: "late-session", Requested: "m"})
	s.After(Request{ID: "late-session", Session: ctxSession, SessionInferred: true}, Selection{ID: "p2", Account: "0123456789abcdef"})

	lateID, firstID := s.key("row", "late-session"), s.key("row", "first-created")
	dLate, _ := s.Detail(lateID)
	if dLate.Session == nil || !dLate.Session.Inferred || dLate.Session.Total != 1 || dLate.Session.Items[0].Seq != 1 {
		t.Fatalf("unexpected single-item inferred session: %+v", dLate.Session)
	}

	// 较早建行的请求稍后才拿到同一会话，序号仍按建行顺序排列。
	s.After(Request{ID: "first-created", Session: ctxSession, SessionInferred: true}, Selection{ID: "p1", Account: "0123456789abcdef"})
	dFirst, _ := s.Detail(firstID)
	if dFirst.Session == nil || dFirst.Session.Total != 2 || len(dFirst.Session.Items) != 2 {
		t.Fatalf("expected two session items: %+v", dFirst.Session)
	}
	if dFirst.Session.Items[0].ID != firstID || dFirst.Session.Items[0].Seq != 1 ||
		dFirst.Session.Items[1].ID != lateID || dFirst.Session.Items[1].Seq != 2 {
		t.Fatalf("seq did not follow creation order: %+v", dFirst.Session.Items)
	}
	// 内部键不随回调时序改变。
	if dFirst.Session.Key != dLate.Session.Key {
		t.Fatal("session key changed across requests of the same session")
	}
}

func TestSessionItemsCap(t *testing.T) {
	s, _ := fixture()
	const total = maxSessionItems + 5
	for i := 0; i < total; i++ {
		s.Before(Request{ID: fmt.Sprintf("req-%03d", i), Requested: "m", Session: "codex:cap-session"})
	}
	page := s.List(Query{SessionKey: s.key("session", "codex:cap-session"), Limit: 100})
	if page.Total != total {
		t.Fatalf("session List total = %d, want %d", page.Total, total)
	}
	d, ok := s.Detail(s.key("row", "req-000"))
	if !ok || d.Session == nil {
		t.Fatal("missing capped session detail")
	}
	if d.Session.Total != total || !d.Session.Truncated || len(d.Session.Items) != maxSessionItems {
		t.Fatalf("unexpected capped session: total=%d truncated=%v len=%d", d.Session.Total, d.Session.Truncated, len(d.Session.Items))
	}
	if d.Session.Items[0].Seq != total-maxSessionItems+1 {
		t.Fatalf("first retained seq = %d, want %d", d.Session.Items[0].Seq, total-maxSessionItems+1)
	}
}
