package monitor

import (
	"sync"
	"sync/atomic"
	"time"
)

const (
	viewerTTL  = 90 * time.Second
	maxViewers = 256
)

// Watchers 只在有页面观看时持有一份共享记录。回调拿到的始终是同一轮的 Store；
// 即使它在最后一个页面离开后才执行完，也不会写入下一轮。
type Watchers struct {
	mu      sync.Mutex
	now     func() time.Time
	viewers map[[16]byte]time.Time
	timer   *time.Timer
	active  atomic.Pointer[window]
}

type window struct {
	store *Store
	until time.Time
}

func NewWatchers(now func() time.Time) *Watchers {
	return &Watchers{now: now, viewers: make(map[[16]byte]time.Time)}
}

// Current 在请求路径上只读快照。即使超时清理尚未调度，也不再接受新事件。
func (w *Watchers) Current() *Store {
	if a := w.active.Load(); a != nil && w.now().Before(a.until) {
		return a.store
	}
	return nil
}

// Watch 只允许显式加入时创建页面，迟到的列表轮询或心跳不能重新开启记录。
func (w *Watchers) Watch(id [16]byte, join bool) *Store {
	w.mu.Lock()
	defer w.mu.Unlock()
	now := w.now()
	w.expire(now)
	if _, ok := w.viewers[id]; !ok && (!join || len(w.viewers) >= maxViewers) {
		return nil
	}
	until := now.Add(viewerTTL)
	w.viewers[id] = until
	var s *Store
	if a := w.active.Load(); a != nil {
		s = a.store
	} else {
		s = New(w.now)
	}
	w.publish(s, until, now)
	return s
}

// Clear 只允许仍在监听的页面清空共享记录。保留各页面的到期时间，
// 已取得旧 Store 的回调即使晚到，也不会写入新列表。
func (w *Watchers) Clear(id [16]byte) bool {
	w.mu.Lock()
	defer w.mu.Unlock()
	now := w.now()
	w.expire(now)
	if _, ok := w.viewers[id]; !ok {
		return false
	}
	w.active.Store(&window{store: New(w.now), until: w.active.Load().until})
	return true
}

func (w *Watchers) Leave(id [16]byte) {
	w.mu.Lock()
	defer w.mu.Unlock()
	delete(w.viewers, id)
	w.expire(w.now())
}

func (w *Watchers) Close() {
	w.mu.Lock()
	defer w.mu.Unlock()
	clear(w.viewers)
	w.stop()
}

// 只需按最后一个页面的到期时间唤醒。移除最近续期的页面时，提前到剩余页面的截止时间。
func (w *Watchers) expire(now time.Time) {
	var last time.Time
	for id, until := range w.viewers {
		if !now.Before(until) {
			delete(w.viewers, id)
		} else if until.After(last) {
			last = until
		}
	}
	if last.IsZero() {
		w.stop()
	} else if a := w.active.Load(); !a.until.Equal(last) {
		w.publish(a.store, last, now)
	}
}

func (w *Watchers) publish(s *Store, until, now time.Time) {
	w.active.Store(&window{store: s, until: until})
	if w.timer == nil {
		w.timer = time.AfterFunc(until.Sub(now), func() {
			w.mu.Lock()
			defer w.mu.Unlock()
			w.expire(w.now())
		})
	} else {
		w.timer.Reset(until.Sub(now))
	}
}

func (w *Watchers) stop() {
	w.active.Store(nil)
	if w.timer != nil {
		w.timer.Stop()
		w.timer = nil
	}
}
