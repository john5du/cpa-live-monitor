package cpa

import (
	"context"
	"net"
	"net/netip"
	"regexp"
	"strings"
	"sync"
	"time"
)

const (
	maxHostCache      = 512
	maxHostLookups    = 4
	hostHitTTL        = 10 * time.Minute
	hostMissTTL       = 2 * time.Minute
	hostLookupTimeout = 800 * time.Millisecond
	hostWaitBudget    = 80 * time.Millisecond
)

var (
	cgnatPrefix = netip.MustParsePrefix("100.64.0.0/10")
	hostPattern = regexp.MustCompile(`^[a-zA-Z0-9](?:[a-zA-Z0-9._-]{0,126}[a-zA-Z0-9])?$`)
)

func isLANIP(raw string) bool {
	addr, err := netip.ParseAddr(raw)
	if err != nil {
		return false
	}
	addr = addr.Unmap().WithZone("")
	return addr.IsPrivate() || addr.IsLinkLocalUnicast() || cgnatPrefix.Contains(addr)
}

func sanitizeHostname(names []string) string {
	for _, raw := range names {
		name := strings.TrimSuffix(strings.TrimSpace(raw), ".")
		if name == "" || len(name) > 128 || strings.Contains(name, "..") {
			continue
		}
		if _, err := netip.ParseAddr(name); err == nil {
			continue
		}
		if hostPattern.MatchString(name) {
			return name
		}
	}
	return ""
}

type hostEntry struct {
	name   string
	expire time.Time
}

type hostResolver struct {
	now    func() time.Time
	lookup func(context.Context, string) ([]string, error)
	sem    chan struct{}

	mu      sync.Mutex
	gen     uint64
	cache   map[string]hostEntry
	pending map[string]struct{}
}

func newHostResolver(now func() time.Time, lookup func(context.Context, string) ([]string, error)) *hostResolver {
	if now == nil {
		now = time.Now
	}
	if lookup == nil {
		r := &net.Resolver{PreferGo: true}
		lookup = r.LookupAddr
	}
	return &hostResolver{
		now:     now,
		lookup:  lookup,
		sem:     make(chan struct{}, maxHostLookups),
		cache:   make(map[string]hostEntry),
		pending: make(map[string]struct{}),
	}
}

func (r *hostResolver) Clear() {
	r.mu.Lock()
	r.gen++
	clear(r.cache)
	clear(r.pending)
	r.mu.Unlock()
}

func (r *hostResolver) Resolve(ips map[string]bool) map[string]string {
	if len(ips) == 0 {
		return nil
	}
	now := r.now()
	var toLookup []string
	out := make(map[string]string)

	r.mu.Lock()
	gen := r.gen
	for ip := range ips {
		if !isLANIP(ip) {
			continue
		}
		if entry, ok := r.cache[ip]; ok && now.Before(entry.expire) {
			if entry.name != "" {
				out[ip] = entry.name
			}
			continue
		}
		if _, ok := r.pending[ip]; !ok {
			r.pending[ip] = struct{}{}
			toLookup = append(toLookup, ip)
		}
	}
	r.mu.Unlock()

	if len(toLookup) > 0 {
		done := make(chan struct{})
		var wg sync.WaitGroup
		for _, ip := range toLookup {
			wg.Add(1)
			go func(addr string) {
				defer wg.Done()
				name := r.doLookup(addr)
				r.store(gen, addr, name)
			}(ip)
		}
		go func() {
			wg.Wait()
			close(done)
		}()
		timer := time.NewTimer(hostWaitBudget)
		select {
		case <-done:
			timer.Stop()
		case <-timer.C:
		}
		r.mu.Lock()
		if r.gen == gen {
			for _, ip := range toLookup {
				if entry, ok := r.cache[ip]; ok && entry.name != "" {
					out[ip] = entry.name
				}
			}
		}
		r.mu.Unlock()
	}
	if len(out) == 0 {
		return nil
	}
	return out
}

func (r *hostResolver) doLookup(ip string) string {
	select {
	case r.sem <- struct{}{}:
		defer func() { <-r.sem }()
	default:
		return ""
	}
	ctx, cancel := context.WithTimeout(context.Background(), hostLookupTimeout)
	defer cancel()
	names, err := r.lookup(ctx, ip)
	if err != nil {
		return ""
	}
	return sanitizeHostname(names)
}

func (r *hostResolver) store(gen uint64, ip, name string) {
	now := r.now()
	ttl := hostMissTTL
	if name != "" {
		ttl = hostHitTTL
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.gen != gen {
		return
	}
	delete(r.pending, ip)
	if len(r.cache) >= maxHostCache {
		if _, exists := r.cache[ip]; !exists {
			r.evictLocked(now)
		}
	}
	r.cache[ip] = hostEntry{name: name, expire: now.Add(ttl)}
}

func (r *hostResolver) evictLocked(now time.Time) {
	for k, v := range r.cache {
		if !now.Before(v.expire) {
			delete(r.cache, k)
		}
	}
	if len(r.cache) < maxHostCache {
		return
	}
	var oldestKey string
	var oldestExp time.Time
	first := true
	for k, v := range r.cache {
		if first || v.expire.Before(oldestExp) {
			oldestKey = k
			oldestExp = v.expire
			first = false
		}
	}
	if oldestKey != "" {
		delete(r.cache, oldestKey)
	}
}
