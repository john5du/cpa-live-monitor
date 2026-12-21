package cpa

import (
	"context"
	"errors"
	"fmt"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

func TestIsLANIP(t *testing.T) {
	cases := map[string]bool{
		"10.0.0.1":           true,
		"172.16.0.5":         true,
		"192.168.1.25":       true,
		"169.254.10.2":       true,
		"100.64.0.1":         true,
		"100.127.255.254":    true,
		"fd00::1":            true,
		"fe80::1":            true,
		"::ffff:192.168.1.5": true,
		"127.0.0.1":          false,
		"::1":                false,
		"8.8.8.8":            false,
		"1.1.1.1":            false,
		"100.63.255.255":     false,
		"100.128.0.0":        false,
		"2001:db8::1":        false,
		"invalid":            false,
	}
	for ip, want := range cases {
		if got := isLANIP(ip); got != want {
			t.Errorf("isLANIP(%q) = %v, want %v", ip, got, want)
		}
	}
}

func TestSanitizeHostname(t *testing.T) {
	cases := []struct {
		names []string
		want  string
	}{
		{[]string{"dev-box.lan."}, "dev-box.lan"},
		{[]string{"192.168.1.10", "macbook.local."}, "macbook.local"},
		{[]string{"bad..name", "ok-host"}, "ok-host"},
		{[]string{"-bad", "bad-", "<b>x</b>", "host with space"}, ""},
		{[]string{"a"}, "a"},
		{nil, ""},
	}
	for _, tc := range cases {
		if got := sanitizeHostname(tc.names); got != tc.want {
			t.Errorf("sanitizeHostname(%v) = %q, want %q", tc.names, got, tc.want)
		}
	}
}

func TestHostResolverCacheAndClear(t *testing.T) {
	now := time.Unix(1700000000, 0)
	var mu sync.Mutex
	calls := make(map[string]int)
	r := newHostResolver(func() time.Time {
		mu.Lock()
		defer mu.Unlock()
		return now
	}, func(_ context.Context, ip string) ([]string, error) {
		mu.Lock()
		calls[ip]++
		mu.Unlock()
		switch ip {
		case "192.168.1.25":
			return []string{"dev-box.lan."}, nil
		case "10.0.0.9":
			return nil, errors.New("not found")
		default:
			return []string{"unknown."}, nil
		}
	})

	ips := map[string]bool{
		"192.168.1.25": true,
		"10.0.0.9":     true,
		"8.8.8.8":      true,
		"127.0.0.1":    true,
	}
	got := r.Resolve(ips)
	if len(got) != 1 || got["192.168.1.25"] != "dev-box.lan" {
		t.Fatalf("unexpected resolve result: %+v", got)
	}
	mu.Lock()
	if calls["8.8.8.8"] != 0 || calls["127.0.0.1"] != 0 || calls["192.168.1.25"] != 1 || calls["10.0.0.9"] != 1 {
		mu.Unlock()
		t.Fatalf("unexpected lookup calls: %+v", calls)
	}
	mu.Unlock()

	// 命中缓存与负缓存时不重复查询。
	got = r.Resolve(ips)
	if got["192.168.1.25"] != "dev-box.lan" {
		t.Fatalf("expected cached hostname, got %+v", got)
	}
	mu.Lock()
	if calls["192.168.1.25"] != 1 || calls["10.0.0.9"] != 1 {
		mu.Unlock()
		t.Fatalf("cache was not used: %+v", calls)
	}
	mu.Unlock()

	// 负缓存过期后重新查询，正缓存仍有效。
	mu.Lock()
	now = now.Add(hostMissTTL + time.Second)
	mu.Unlock()
	r.Resolve(ips)
	mu.Lock()
	if calls["192.168.1.25"] != 1 || calls["10.0.0.9"] != 2 {
		mu.Unlock()
		t.Fatalf("unexpected TTL behavior: %+v", calls)
	}
	mu.Unlock()

	// Clear 清空缓存。
	r.Clear()
	r.Resolve(map[string]bool{"192.168.1.25": true})
	mu.Lock()
	if calls["192.168.1.25"] != 2 {
		mu.Unlock()
		t.Fatalf("expected lookup after Clear, got %d", calls["192.168.1.25"])
	}
	mu.Unlock()
}

func TestHostResolverTimeoutAndClearGeneration(t *testing.T) {
	release := make(chan struct{})
	var started atomic.Int32
	r := newHostResolver(nil, func(_ context.Context, _ string) ([]string, error) {
		started.Add(1)
		<-release
		return []string{"stale-host.lan."}, nil
	})
	if got := r.Resolve(map[string]bool{"192.168.1.50": true}); got != nil {
		t.Fatalf("slow lookup should return nil immediately after budget, got %+v", got)
	}
	r.Clear()
	close(release)
	time.Sleep(30 * time.Millisecond)

	r.mu.Lock()
	_, exists := r.cache["192.168.1.50"]
	r.mu.Unlock()
	if exists {
		t.Fatal("stale lookup result should not repopulate cache after Clear")
	}
}

func TestHostResolverEviction(t *testing.T) {
	now := time.Unix(1700000000, 0)
	r := newHostResolver(func() time.Time { return now }, func(_ context.Context, ip string) ([]string, error) {
		return []string{"host.lan."}, nil
	})
	for i := range maxHostCache + 5 {
		ip := fmt.Sprintf("10.0.%d.%d", i/250, i%250+1)
		r.store(r.gen, ip, "host.lan")
		now = now.Add(time.Millisecond)
	}
	r.mu.Lock()
	n := len(r.cache)
	r.mu.Unlock()
	if n != maxHostCache {
		t.Fatalf("cache size = %d, want %d", n, maxHostCache)
	}
}
