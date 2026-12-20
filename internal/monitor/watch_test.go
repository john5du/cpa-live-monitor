package monitor

import (
	"sync"
	"testing"
	"testing/synctest"
	"time"
)

func TestSharedWindow(t *testing.T) {
	now := time.Unix(1700000000, 0)
	w := NewWatchers(func() time.Time { return now })
	defer w.Close()
	a, b := [16]byte{1}, [16]byte{2}
	if w.Current() != nil || w.Watch(a, false) != nil {
		t.Fatal("未加入就开启监听")
	}
	first := w.Watch(a, true)
	r := req("old")
	first.Before(r)
	first.After(r, pick("old"))
	first.Use(usage("next"))
	row := only(t, first)
	if w.Watch(a, true) != first || w.Watch(b, true) != first {
		t.Fatal("重复加入或新页面重置了记录")
	}
	w.Leave(a)
	w.Leave(a)
	if w.Watch(a, false) != nil || w.Watch(b, false) != first || only(t, w.Current()).ID != row.ID {
		t.Fatal("迟到心跳复活或关闭页面影响了其他页面")
	}
	w.Leave(b)
	if w.Current() != nil || w.timer != nil || len(w.viewers) != 0 {
		t.Fatal("末页离开后未释放监听")
	}
	now = now.Add(time.Second)
	next := w.Watch(b, true)
	// 已获取旧 Store 的并发回调、晚到的选择与终态均不能补录。
	first.Before(req("late"))
	next.After(r, pick("old"))
	next.Complete(r, Completion{Status: "succeeded"})
	if _, ok := next.Detail(row.ID); ok || next.List(Query{}).Total != 0 {
		t.Fatal("上一轮请求进入了新列表")
	}
	u := usage("next")
	u.RequestedAt = now.Add(-time.Second)
	next.Use(u)
	next.Before(req("new"))
	next.After(req("new"), pick("next"))
	if got := only(t, next); got.Metrics != nil || got.Account != row.Account || got.ID == row.ID {
		t.Fatal("用量或请求跨轮保留，或 CPA 账号索引发生变化")
	}
}

func TestViewerTimeout(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		w := NewWatchers(time.Now)
		defer w.Close()
		a, b := [16]byte{1}, [16]byte{2}
		first := w.Watch(a, true)
		w.Watch(b, true)
		time.Sleep(viewerTTL / 2)
		w.Watch(b, false)
		time.Sleep(viewerTTL / 2)
		if w.Watch(a, false) != nil || w.Current() != first {
			t.Fatal("各页面未独立续期")
		}
		w.Watch(a, true)
		w.Leave(a) // 最近续期的页面离开，定时器应提前到 b 的截止时间。
		time.Sleep(viewerTTL / 2)
		synctest.Wait()
		if w.active.Load() != nil || len(w.viewers) != 0 || w.timer != nil {
			t.Fatal("无请求和查询时未主动清空")
		}
	})
}

func TestExpiredWindowBeforeTimer(t *testing.T) {
	now := time.Unix(1700000000, 0)
	w := NewWatchers(func() time.Time { return now })
	defer w.Close()
	id := [16]byte{1}
	first := w.Watch(id, true)
	now = now.Add(viewerTTL)
	if w.Current() != nil || w.Watch(id, true) == first {
		t.Fatal("超时后仍接受回调或复用了过期记录")
	}
}

func TestConcurrentWatchers(t *testing.T) {
	w := NewWatchers(time.Now)
	defer w.Close()
	var wg sync.WaitGroup
	for i := range 32 {
		wg.Go(func() {
			id := [16]byte{byte(i)}
			for range 20 {
				w.Watch(id, true)
				w.Current().Before(req("test"))
				w.Watch(id, false).List(Query{})
				w.Leave(id)
			}
		})
	}
	wg.Wait()
	if w.Current() != nil {
		t.Fatal("并发关闭后仍在监听")
	}
}
