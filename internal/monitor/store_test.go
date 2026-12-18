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
	return Selection{ID: id, Model: "demo-upstream", Account: "synthetic@example.invalid"}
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
	if first.Status != "active" || first.Metrics != nil || first.Account == "" {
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
	s.Use(u)
	if s.List(Query{}).Total != 0 {
		t.Fatal("phantom")
	}
	s.After(r, pick("a"))
	s.After(r, pick("b"))
	s.Complete(r, Completion{"succeeded", 200, *now, *now})
	s.Use(usage("b"))
	d, _ := s.Detail(only(t, s).ID)
	if len(d.Attempts) != 2 || !d.Attempts[0].Usage.Failed || d.Attempts[1].Usage.Failed || d.Status != "succeeded" || *d.Output != 4 {
		t.Fatal(d)
	}
	s.Complete(req("two"), Completion{Status: "canceled"})
	s.After(req("two"), pick("c"))
	s.Use(usage("c"))
	p := s.List(Query{Status: "canceled"})
	if p.Total != 1 || p.Active != 0 || p.Items[0].Code != nil {
		t.Fatal(p)
	}
}

func TestAmbiguity(t *testing.T) {
	s, _ := fixture()
	r := req("x")
	s.After(r, pick("a"))
	wrong := usage("a")
	wrong.Trace = "unrelated"
	s.Use(wrong)
	s.Use(usage(""))
	if only(t, s).Metrics != nil {
		t.Fatal("guessed usage")
	}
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
	s.After(r, pick("a"))
	s.Use(usage("a"))
	s.After(req("y"), pick("a"))
	if s.List(Query{Search: "test"}).Total != 0 {
		t.Fatal("stale attribution")
	}
}

func TestRetention(t *testing.T) {
	s, now := fixture()
	s.Before(req("live"))
	s.Complete(req("old"), Completion{Status: "failed"})
	id := s.List(Query{Status: "failed"}).Items[0].ID
	for i := range maxDone {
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
	s.After(req("one"), pick("one"))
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
