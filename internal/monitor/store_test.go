package monitor

import (
	"encoding/json"
	"fmt"
	"strings"
	"sync"
	"testing"
	"time"
)

func fixture() (*Store, *time.Time) {
	now := time.Unix(1700000000, 0)
	return New(func() time.Time { return now }), &now
}

func req(id string) Request {
	return Request{ID: id, Trace: "shared", Requested: "demo", Protocol: "openai", Stream: true}
}

func pick(id string) Selection {
	return Selection{ID: id, Model: "demo-upstream", Account: "0123456789abcdef"}
}

func usage(id string) Usage {
	return Usage{ID: "usage-" + id, Selection: id, Trace: "shared", Provider: "test", Input: 21, Output: 4, TTFT: time.Millisecond * 30}
}

func only(t *testing.T, s *Store) Row {
	t.Helper()
	p := s.List(Query{})
	if p.Total != 1 {
		t.Fatalf("expected one row, got %d", p.Total)
	}
	return p.Items[0]
}

func TestLifecycle(t *testing.T) {
	s, now := fixture()
	r := req("one")
	start := *now
	s.Before(r)
	s.Before(r)
	s.After(r, pick("a"))
	s.After(r, pick("a"))
	first := only(t, s)
	if first.Status != "active" || first.Metrics != nil || first.Account != "0123456789abcdef" {
		t.Fatal(first)
	}
	*now = now.Add(5 * time.Second)
	s.Complete(r, Completion{"succeeded", 200, start, *now})
	s.Before(r)
	s.Complete(r, Completion{Status: "failed"})
	s.Use(usage("a"))
	s.Use(usage("a"))
	p := s.List(Query{Search: "TEST", Status: "succeeded"})
	if p.Active != 0 || p.Total != 1 {
		t.Fatal(p)
	}
	d, ok := s.Detail(first.ID)
	if !ok || d.Status != "succeeded" || *d.Duration != 5000 || len(d.Attempts) != 1 || d.Metrics == nil || *d.Input != 21 || *d.Read != 0 || *d.TTFT != 30 {
		t.Fatalf("%+v", d)
	}
	d.Attempts[0].Model = "overwrite"
	*d.Input = 100
	again, _ := s.Detail(first.ID)
	if again.Attempts[0].Model == "overwrite" || *again.Input != 21 {
		t.Fatal("mutable snapshot")
	}
}

func TestRetryAndReordering(t *testing.T) {
	s, now := fixture()
	r := req("one")
	u := usage("a")
	u.Failed = true
	u.EffectiveServiceTier = "priority"
	s.Use(u)
	if s.List(Query{}).Total != 0 {
		t.Fatal("phantom")
	}
	s.Before(r)
	s.After(r, pick("a"))
	s.After(r, pick("b"))
	s.Complete(r, Completion{"succeeded", 200, *now, *now})
	second := usage("b")
	second.ServiceTier, second.EffectiveServiceTier = "fast", "default"
	s.Use(second)
	d, _ := s.Detail(only(t, s).ID)
	if len(d.Attempts) != 2 || !d.Attempts[0].Usage.Failed || d.Attempts[1].Usage.Failed || d.Status != "succeeded" || *d.Output != 4 {
		t.Fatal(d)
	}
	if d.ServiceTier != "priority" || d.EffectiveServiceTier != "default" || d.Attempts[0].Usage.EffectiveServiceTier != "priority" {
		t.Fatal("重试后的档位应取最后一次匹配的用量")
	}
	s.Before(req("two"))
	s.Complete(req("two"), Completion{Status: "canceled"})
	s.After(req("two"), pick("c"))
	s.Use(usage("c"))
	p := s.List(Query{Status: "canceled"})
	if p.Total != 1 || p.Active != 0 || p.Items[0].Code != nil {
		t.Fatal(p)
	}
}

func TestServiceTierAllowlist(t *testing.T) {
	s, _ := fixture()
	r := req("one")
	r.ServiceTier = "priority-secret"
	s.Before(r)
	u := usage("a")
	u.ServiceTier, u.EffectiveServiceTier, u.ResponseServiceTier = "unknown", "fast@example.invalid", "<fast>"
	s.Use(u)
	s.After(r, pick("a"))
	d, _ := s.Detail(only(t, s).ID)
	b, err := json.Marshal(d)
	if err != nil || d.Metrics == nil || strings.Contains(string(b), "service_tier") {
		t.Fatal("列表与尝试记录不应保留未知档位")
	}
}

func TestAmbiguity(t *testing.T) {
	s, _ := fixture()
	r := req("x")
	s.Before(r)
	s.After(r, pick("a"))
	wrong := usage("a")
	wrong.Trace = "unrelated"
	s.Use(wrong)
	s.Use(usage(""))
	if only(t, s).Metrics != nil {
		t.Fatal("guessed usage")
	}
	s.Before(req("y"))
	s.After(req("y"), pick("a"))
	s.Use(usage("a"))
	p := s.List(Query{})
	if p.Total != 2 || p.Active != 2 {
		t.Fatal(p)
	}
	for _, item := range p.Items {
		if item.Metrics != nil {
			t.Fatal("ambiguous selection")
		}
	}
	s, _ = fixture()
	s.Before(r)
	s.After(r, pick("a"))
	s.Use(usage("a"))
	s.Before(req("y"))
	s.After(req("y"), pick("a"))
	if s.List(Query{Search: "test"}).Total != 0 {
		t.Fatal("stale attribution")
	}
}

func TestRetention(t *testing.T) {
	s, now := fixture()
	s.Before(req("live"))
	s.Before(req("old"))
	s.Complete(req("old"), Completion{Status: "failed"})
	id := s.List(Query{Status: "failed"}).Items[0].ID
	for i := range maxDone {
		s.Before(req(fmt.Sprint(i)))
		s.Complete(req(fmt.Sprint(i)), Completion{Status: "rejected"})
	}
	s.Before(req("old"))
	p := s.List(Query{Limit: 5000})
	if _, ok := s.Detail(id); ok || p.Active != 1 || p.Total != maxDone+1 || p.Items[0].Status != "active" || len(p.Items) > 100 {
		t.Fatal("retention")
	}
	*now = now.Add(3 * time.Hour)
	p = s.List(Query{Status: "unknown"})
	if p.Active != 0 || p.Total != 1 || p.Items[0].Duration != nil {
		t.Fatal(p)
	}
}

func TestLimitsAndSafety(t *testing.T) {
	s, now := fixture()
	r := req("sk-not-a-real-key")
	r.Requested = "<img onerror=alert(1)>"
	r.Protocol = "a@example.invalid"
	s.Use(usage("first"))
	*now = now.Add(time.Minute)
	s.Before(r)
	s.After(r, pick("first"))
	if only(t, s).Metrics != nil {
		t.Fatal("expired pending usage")
	}
	for i := range 100 {
		s.After(r, Selection{ID: fmt.Sprint(i), Model: "sk-synthetic-credential", Account: "someone@example.invalid"})
	}
	d, _ := s.Detail(only(t, s).ID)
	if !d.Incomplete || len(d.Attempts) > maxAttempts {
		t.Fatal("attempt cap")
	}
	b, _ := json.Marshal(d)
	for _, bad := range []string{"sk-", "example.invalid", "onerror"} {
		if strings.Contains(string(b), bad) {
			t.Fatal("leak")
		}
	}
}

func TestConcurrentSharedTrace(t *testing.T) {
	s, _ := fixture()
	var wg sync.WaitGroup
	for i := range 100 {
		wg.Go(func() {
			id := fmt.Sprint(i)
			r := req(id)
			s.Before(r)
			s.After(r, pick(id))
			s.List(Query{})
			status := "succeeded"
			if i%2 == 0 {
				status = "canceled"
			}
			s.Complete(r, Completion{Status: status})
			s.Use(usage(id))
		})
	}
	wg.Wait()
	p := s.List(Query{Status: "canceled"})
	if p.Active != 0 || p.Total != 50 {
		t.Fatal(p)
	}
}

func TestBoundsAndLateCompletion(t *testing.T) {
	s, now := fixture()
	start := *now
	for i := range maxActive + 1 {
		s.Before(req(fmt.Sprint(i)))
	}
	for i := range maxPending + 1 {
		s.Use(usage(fmt.Sprint(i)))
	}
	p := s.List(Query{})
	if p.Active != maxActive || p.Dropped != 2 || len(s.pending) != maxPending {
		t.Fatal("容量未限制")
	}
	*now = now.Add(maxAge)
	s.Complete(req("0"), Completion{"failed", 502, start, *now})
	p = s.List(Query{Status: "failed"})
	if p.Total != 1 || p.Active != 0 || *p.Items[0].Code != 502 || len(s.pending) != 0 {
		t.Fatal("缺失终态清理或迟到补偿失败")
	}
}

func TestConflictingUsage(t *testing.T) {
	s, _ := fixture()
	s.Before(req("one"))
	s.After(req("one"), pick("one"))
	s.Before(req("two"))
	s.After(req("two"), pick("two"))
	u := usage("one")
	s.Use(u)
	u.Selection = "two"
	s.Use(u)
	if p := s.List(Query{Search: "test"}); p.Total != 1 {
		t.Fatal("重复上报")
	}
	u.ID = "new"
	u.Selection = "one"
	s.Use(u)
	if p := s.List(Query{Search: "test"}); p.Total != 0 {
		t.Fatal("同一选择存在多份用量时仍做归属")
	}
}

func TestLateTraceAndSnapshotIsolation(t *testing.T) {
	s, now := fixture()
	r := req("one")
	r.Trace = ""
	s.Before(r)
	s.After(r, pick("one"))
	s.Use(usage("one"))
	if only(t, s).Metrics == nil {
		t.Fatal("未关联唯一选择")
	}
	r.Trace = "another"
	s.Complete(r, Completion{"succeeded", 200, *now, *now})
	row := only(t, s)
	if row.Metrics != nil || !row.Incomplete {
		t.Fatal("没有撤销冲突用量")
	}
	*row.Code = 400
	*row.End = 0
	*row.Duration = 42
	row = only(t, s)
	if *row.Code != 200 || *row.End == 0 || *row.Duration != 0 {
		t.Fatal("快照互相污染")
	}
}

func TestTraceFallbackAndEffort(t *testing.T) {
	t.Run("unique trace and account", func(t *testing.T) {
		s, now := fixture()
		r := Request{ID: "req-1", Trace: "trace-1", Requested: "demo", Protocol: "openai", Stream: true, Effort: " HIGH "}
		s.Before(r)
		s.After(r, Selection{Model: "demo-upstream", Account: "acct-a"})
		if row := only(t, s); row.Effort != "high" || row.Metrics != nil {
			t.Fatalf("unexpected active row: %+v", row)
		}
		*now = now.Add(2 * time.Second)
		s.Complete(r, Completion{"succeeded", 200, now.Add(-2 * time.Second), *now})
		s.Use(Usage{
			ID: "u-1", Trace: "trace-1", Provider: "mock", Model: "served-model",
			Account: "acct-a", Effort: "XHIGH", TTFT: 45 * time.Millisecond,
			Input: 100, Output: 25, Read: 40,
		})
		row := only(t, s)
		if row.Provider != "mock" || row.Model != "served-model" || row.Effort != "xhigh" {
			t.Fatalf("unexpected row metadata: %+v", row)
		}
		if row.Metrics == nil || !row.Inferred || *row.TTFT != 45 || *row.Input != 100 || *row.Output != 25 || *row.Read != 40 {
			t.Fatalf("unexpected metrics: %+v", row.Metrics)
		}
		d, ok := s.Detail(row.ID)
		if !ok || d.Attempts[0].Usage == nil || !d.Attempts[0].Usage.Inferred || d.Attempts[0].Usage.Effort != "xhigh" {
			t.Fatalf("unexpected detail: %+v", d)
		}
	})

	t.Run("failover to different accounts", func(t *testing.T) {
		s, now := fixture()
		r := Request{ID: "req-retry", Trace: "trace-retry", Requested: "demo", Protocol: "openai"}
		s.Before(r)
		s.After(r, Selection{Model: "demo-a", Account: "acct-a"})
		s.Use(Usage{ID: "u-fail", Trace: "trace-retry", Provider: "p-a", Account: "acct-a", Failed: true, Input: 10})
		s.After(r, Selection{Model: "demo-b", Account: "acct-b"})
		s.Use(Usage{ID: "u-ok", Trace: "trace-retry", Provider: "p-b", Model: "served-b", Account: "acct-b", Effort: "medium", TTFT: 33 * time.Millisecond, Input: 12, Output: 6})
		s.Complete(r, Completion{"succeeded", 200, *now, *now})
		row := only(t, s)
		if row.Provider != "p-b" || row.Model != "served-b" || row.Effort != "medium" || row.Metrics == nil || !row.Inferred || *row.Output != 6 {
			t.Fatalf("unexpected retry row: %+v", row)
		}
		d, _ := s.Detail(row.ID)
		if len(d.Attempts) != 2 || d.Attempts[0].Usage == nil || !d.Attempts[0].Usage.Failed || d.Attempts[1].Usage == nil || d.Attempts[1].Usage.Failed {
			t.Fatalf("unexpected retry attempts: %+v", d.Attempts)
		}
	})

	t.Run("out of order usage and late trace", func(t *testing.T) {
		s, now := fixture()
		s.Use(Usage{ID: "u-early", Trace: "trace-early", Provider: "p", Account: "acct-a", Input: 5, Output: 2, TTFT: 10 * time.Millisecond})
		if s.List(Query{}).Total != 0 {
			t.Fatal("phantom row")
		}
		r := Request{ID: "req-early", Trace: "trace-early", Requested: "demo"}
		s.Before(r)
		s.After(r, Selection{Model: "demo-upstream", Account: "acct-a"})
		if row := only(t, s); row.Metrics == nil || !row.Inferred || *row.Input != 5 {
			t.Fatalf("early usage not attached: %+v", row)
		}

		s, now = fixture()
		s.Use(Usage{ID: "u-late-trace", Trace: "trace-late", Provider: "p", Account: "acct-b", Input: 7, Output: 3})
		noTrace := Request{ID: "req-late-trace", Requested: "demo"}
		s.Before(noTrace)
		s.After(noTrace, Selection{Model: "demo-upstream", Account: "acct-b"})
		if only(t, s).Metrics != nil {
			t.Fatal("attached before trace arrived")
		}
		noTrace.Trace = "trace-late"
		s.Complete(noTrace, Completion{"succeeded", 200, *now, *now})
		if row := only(t, s); row.Metrics == nil || !row.Inferred || *row.Input != 7 {
			t.Fatalf("late trace did not attach usage: %+v", row)
		}
	})

	t.Run("duplicate account in same request", func(t *testing.T) {
		s, _ := fixture()
		r := Request{ID: "req-dup-acct", Trace: "trace-dup", Requested: "demo"}
		s.Before(r)
		s.After(r, Selection{Model: "demo", Account: "acct-a"})
		s.Use(Usage{ID: "u-1", Trace: "trace-dup", Provider: "p", Account: "acct-a", Input: 10})
		if only(t, s).Metrics == nil {
			t.Fatal("expected initial attachment")
		}
		s.After(r, Selection{Model: "demo", Account: "acct-a"})
		s.Use(Usage{ID: "u-2", Trace: "trace-dup", Provider: "p", Account: "acct-a", Input: 20})
		row := only(t, s)
		if row.Metrics != nil || !row.Incomplete {
			t.Fatalf("expected revocation on duplicate account: %+v", row)
		}
	})

	t.Run("shared trace revokes fallback without affecting selection id", func(t *testing.T) {
		s, _ := fixture()
		r1 := Request{ID: "ws-1", Trace: "shared-ws", Requested: "demo"}
		r2 := Request{ID: "ws-2", Trace: "shared-ws", Requested: "demo"}
		s.Before(r1)
		s.After(r1, Selection{Model: "demo", Account: "acct-a"})
		s.Use(Usage{ID: "u-ws-1", Trace: "shared-ws", Provider: "p", Account: "acct-a", Input: 10})
		s.Before(r2)
		s.After(r2, Selection{Model: "demo", Account: "acct-b"})
		s.Use(Usage{ID: "u-ws-2", Trace: "shared-ws", Provider: "p", Account: "acct-b", Input: 20})
		for _, item := range s.List(Query{}).Items {
			if item.Metrics != nil {
				t.Fatalf("shared trace must not infer usage: %+v", item)
			}
		}

		// 带 SelectionID 的共享 Trace 请求不受影响。
		s, _ = fixture()
		e1 := Request{ID: "sel-1", Trace: "shared-sel", Requested: "demo"}
		e2 := Request{ID: "sel-2", Trace: "shared-sel", Requested: "demo"}
		s.Before(e1)
		s.After(e1, Selection{ID: "s1", Model: "demo", Account: "acct-a"})
		s.Before(e2)
		s.After(e2, Selection{ID: "s2", Model: "demo", Account: "acct-a"})
		s.Use(Usage{ID: "u-s1", Selection: "s1", Trace: "shared-sel", Provider: "p", Account: "acct-a", Input: 11})
		s.Use(Usage{ID: "u-s2", Selection: "s2", Trace: "shared-sel", Provider: "p", Account: "acct-a", Input: 22})
		for _, item := range s.List(Query{}).Items {
			if item.Metrics == nil || item.Inferred {
				t.Fatalf("exact selection should remain attached: %+v", item)
			}
		}
	})

	t.Run("second usage for same trace and account revokes", func(t *testing.T) {
		s, _ := fixture()
		r := Request{ID: "req-two-u", Trace: "trace-two-u", Requested: "demo"}
		s.Before(r)
		s.After(r, Selection{Model: "demo", Account: "acct-a"})
		s.Use(Usage{ID: "u-1", Trace: "trace-two-u", Provider: "p", Account: "acct-a", Input: 10})
		s.Use(Usage{ID: "u-2", Trace: "trace-two-u", Provider: "p", Account: "acct-a", Input: 20})
		row := only(t, s)
		if row.Metrics != nil || !row.Incomplete {
			t.Fatalf("expected revocation on conflicting fallback usage: %+v", row)
		}
	})
}

func BenchmarkLifecycle(b *testing.B) {
	s, _ := fixture()
	b.ReportAllocs()
	for i := range b.N {
		r := req(fmt.Sprint(i))
		s.Before(r)
		s.After(r, pick(""))
		s.Complete(r, Completion{Status: "succeeded"})
	}
}

func TestAccountIndexes(t *testing.T) {
	s, now := fixture()
	const index = "fedcba9876543210"
	for i, raw := range []string{"0123456789abcdef", index, "name@example.invalid", "sk-test-fixture"} {
		r := req(fmt.Sprint(i))
		s.Before(r)
		s.After(r, Selection{Account: raw})
		*now = now.Add(time.Second)
	}
	page := s.List(Query{Search: "FEDC", Limit: 1})
	if page.Total != 1 || page.Items[0].Account != index {
		t.Fatal("不能按原始账号索引搜索")
	}
	if got := s.AccountIndexes(page.Items, ""); len(got) != 1 || !got[index] {
		t.Fatal("目录查询超出本页")
	}
	all := s.List(Query{})
	if got := s.AccountIndexes(all.Items, ""); len(got) != 2 || all.Items[0].Account != "" || all.Items[1].Account != "" {
		t.Fatal("任意字符串不能当作账号索引展示或查询")
	}
}

func TestClientIP(t *testing.T) {
	cases := map[string]string{
		"192.0.2.10":           "192.0.2.10",
		"  ::ffff:192.0.2.10 ": "192.0.2.10",
		"2001:0db8::0001":      "2001:db8::1",
		"fe80::1%eth0":         "fe80::1",
		"0.0.0.0":              "",
		"::":                   "",
		"192.0.2.10:8080":      "",
		"not-an-ip":            "",
		"sk-synthetic-secret":  "",
		"":                     "",
	}
	for raw, want := range cases {
		if got := ClientIP(raw); got != want {
			t.Errorf("ClientIP(%q) = %q, want %q", raw, got, want)
		}
	}

	s, now := fixture()
	r1 := req("ip-1")
	r1.ClientIP = " ::ffff:192.0.2.10 "
	s.Before(r1)

	r2 := req("ip-2")
	r2.ClientIP = "invalid"
	s.Before(r2)
	r2.ClientIP = "2001:db8::2"
	s.After(r2, pick("ip-2-sel"))

	r3 := req("ip-3")
	r3.ClientIP = "198.51.100.7"
	*now = now.Add(time.Second)
	s.Before(r3)

	page := s.List(Query{Search: "192.0.2."})
	if page.Total != 1 || page.Items[0].ClientIP != "192.0.2.10" {
		t.Fatalf("unexpected search page: %+v", page)
	}
	if ips := s.ClientIPs(page.Items, ""); len(ips) != 1 || !ips["192.0.2.10"] {
		t.Fatalf("unexpected ClientIPs: %+v", ips)
	}
	all := s.List(Query{})
	var detailID string
	for _, item := range all.Items {
		if item.ClientIP == "2001:db8::2" {
			detailID = item.ID
		}
	}
	if detailID == "" {
		t.Fatalf("late client IP not filled: %+v", all.Items)
	}
	if ips := s.ClientIPs(page.Items, detailID); len(ips) != 2 || !ips["192.0.2.10"] || !ips["2001:db8::2"] {
		t.Fatalf("detail client IP missing from scope: %+v", ips)
	}
	if d, ok := s.Detail(detailID); !ok || d.ClientIP != "2001:db8::2" {
		t.Fatalf("unexpected detail client IP: %+v", d)
	}
}
