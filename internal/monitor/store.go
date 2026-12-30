package monitor

import (
	"container/list"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"net/netip"
	"regexp"
	"strings"
	"sync"
	"time"
)

const (
	maxActive   = 1024
	maxDone     = 2000
	maxAttempts = 16
	maxPending  = 512
	maxRetired  = 8192
	maxAge      = 2 * time.Hour
	pendingAge  = 30 * time.Second
)

type Request struct {
	ID, Trace, Requested, Protocol, Effort, ClientIP string
	Session, ParentSession                           string
	ServiceTier                                      string
	Stream, SessionInferred                          bool
}

type Selection struct{ ID, Model, Account string }

type Completion struct {
	Status     string
	Code       int
	Start, End time.Time
}

type Usage struct {
	RequestedAt                                                      time.Time
	ID, Selection, Trace, Provider, Model, Account, AuthType, Effort string
	ServiceTier, EffectiveServiceTier, ResponseServiceTier           string
	Failed                                                           bool
	Input, Output, Read, Write, Reasoning                            int64
	TTFT, Latency                                                    time.Duration
	Format                                                           TokenFormat
	Total, Write5m, Write1h                                          int64
	NonText                                                          bool
	CustomPrice                                                      *Price
	CloudPrices                                                      []PriceTier
	PriceModel                                                       string
}

type Metrics struct {
	AuthType  string   `json:"auth_type,omitempty"`
	Input     *int64   `json:"input"`
	Output    *int64   `json:"output"`
	Read      *int64   `json:"cache_read"`
	Write     *int64   `json:"cache_write"`
	Reasoning *int64   `json:"reasoning"`
	CacheRate *float64 `json:"cache_rate"`
	Cost      *Cost    `json:"cost_usd"`
	TTFT      *int64   `json:"ttft_ms"`
	Latency   *int64   `json:"latency_ms"`
	Effort    string   `json:"effort"`
	Failed    bool     `json:"failed"`
	Inferred  bool     `json:"inferred,omitempty"`

	ServiceTier          string `json:"service_tier,omitempty"`
	EffectiveServiceTier string `json:"effective_service_tier,omitempty"`
	ResponseServiceTier  string `json:"response_service_tier,omitempty"`
}

type Attempt struct {
	Selected                                   int64    `json:"selected_ms"`
	Account                                    string   `json:"account"`
	Model                                      string   `json:"model"`
	Provider                                   string   `json:"provider"`
	Served                                     string   `json:"served_model"`
	Reported                                   *int64   `json:"reported_ms"`
	Usage                                      *Metrics `json:"usage"`
	selection, accountKey, usageID, usageTrace string
	viaTrace, ambiguous                        bool
}

type entry struct {
	id, trace, requested, protocol, status, effort, clientIP string
	serviceTier                                              string
	session, sessionKey, parentSession, parentKey            string
	sessionInferred                                          bool
	order                                                    uint64
	stream, incomplete, truncated, timedOut                  bool
	created, start                                           time.Time
	code, end, duration                                      *int64
	attempts                                                 []Attempt
	active                                                   *list.Element
}

type pending struct {
	key       string
	u         Usage
	at        time.Time
	ambiguous bool
}

type traceSlot struct {
	owner    *entry
	refs     int
	poisoned bool
}

type Store struct {
	mu           sync.Mutex
	now          func() time.Time
	started      time.Time
	salt         [32]byte
	rows         map[string]*entry
	active, done list.List
	owners       map[string]*entry // nil 表示选择 ID 冲突，禁止关联。
	traces       map[string]*traceSlot
	pending      map[string]*list.Element
	waiting      list.List
	retired      map[string]bool
	retiredIDs   []string
	next         int
	order        uint64
	dropped      uint64
}

func New(now func() time.Time) *Store {
	s := &Store{
		now: now, started: now(), rows: make(map[string]*entry), owners: make(map[string]*entry),
		traces: make(map[string]*traceSlot), pending: make(map[string]*list.Element),
		retired: make(map[string]bool),
	}
	rand.Read(s.salt[:])
	return s
}

// 同一轮监听内稳定。关联只使用内部键，与页面展示的账号信息无关。
func (s *Store) key(kind, raw string) string {
	if raw == "" || len(raw) > 512 {
		return ""
	}
	h := hmac.New(sha256.New, s.salt[:])
	h.Write([]byte(kind + ":"))
	h.Write([]byte(raw))
	return hex.EncodeToString(h.Sum(nil)[:12])
}

// CPA 生成的 auth_index 为 8 字节十六进制。非标准值仍可关联，但不把任意元数据当作索引展示。
func accountIndex(raw string) string {
	if len(raw) == 16 {
		if _, err := hex.DecodeString(raw); err == nil {
			return strings.Clone(raw)
		}
	}
	return ""
}

// AuthType 统一宿主目录和用量事件中的认证类型。
func AuthType(raw string) string {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case "oauth":
		return "oauth"
	case "api_key", "apikey":
		return "api_key"
	}
	return ""
}

var labelPattern = regexp.MustCompile(`^[a-zA-Z0-9][a-zA-Z0-9._:/+()\-]{0,95}$`)
var privatePattern = regexp.MustCompile(`(?i)(sk-|ak-|key-|gh[pousr]_|github_pat_|AIza|::|[a-f0-9]+:[a-f0-9]+:|token|secret|bearer|://|\d+\.\d+\.\d+\.\d+|[a-z0-9]{32,}|\.internal|\.local|localhost)`)

var accountTextPattern = regexp.MustCompile(`^[\p{L}\p{N}\p{M} ._+()（）-]+$`)

// AccountText 允许中文备注和标签，拒绝路径、地址、疑似凭据及其他自由文本。
func AccountText(v string) string {
	v = strings.TrimSpace(v)
	if len(v) > 192 || !accountTextPattern.MatchString(v) || privatePattern.MatchString(v) {
		return ""
	}
	return v
}

// ClientIP 校验并规范化 IP 字面量，拒绝未指定地址、端口、zone 与非 IP 文本。
func ClientIP(raw string) string {
	v := strings.TrimSpace(raw)
	if v == "" || len(v) > 64 {
		return ""
	}
	addr, err := netip.ParseAddr(v)
	if err != nil {
		return ""
	}
	addr = addr.Unmap().WithZone("")
	if !addr.IsValid() || addr.IsUnspecified() {
		return ""
	}
	return addr.String()
}

func effort(v string) string {
	switch strings.ToLower(strings.TrimSpace(v)) {
	case "none", "minimal", "low", "medium", "high", "xhigh", "max", "auto", "adaptive":
		return strings.ToLower(strings.TrimSpace(v))
	}
	return ""
}

// 只保留已知档位，统一 Codex Fast 的两种写法，不保留宿主传入的原始字符串。
func serviceTier(v string) string {
	if len(v) > 32 {
		return ""
	}
	switch tier := strings.ToLower(strings.TrimSpace(v)); tier {
	case "priority", "fast":
		return "priority"
	case "auto", "default", "standard", "flex", "scale", "ultrafast":
		return strings.Clone(tier)
	}
	return ""
}

func label(v string) string {
	if len(v) > 96 || !labelPattern.MatchString(v) || privatePattern.MatchString(v) {
		return ""
	}
	return v
}

func (s *Store) expire(now time.Time) {
	for s.active.Len() > 0 {
		e := s.active.Front().Value.(*entry)
		if now.Sub(e.created) < maxAge {
			break
		}
		e.incomplete = true
		e.timedOut = true
		s.finish(e, Completion{Status: "unknown"})
	}
	for s.waiting.Len() > 0 {
		front := s.waiting.Front()
		if now.Sub(front.Value.(*pending).at) < pendingAge {
			break
		}
		s.removePending(front)
	}
}

func (s *Store) removePending(el *list.Element) {
	delete(s.pending, el.Value.(*pending).key)
	s.waiting.Remove(el)
}

func traceAccountKey(trace, account string) string {
	return trace + "|" + account
}

func (s *Store) registerTrace(e *entry, t string) {
	if t == "" {
		return
	}
	if slot := s.traces[t]; slot != nil {
		slot.refs++
		if slot.owner != e {
			if slot.owner != nil {
				invalidateTrace(slot.owner)
			}
			slot.owner = nil
			slot.poisoned = true
		}
		return
	}
	slot := &traceSlot{owner: e, refs: 1}
	if s.retired[t] {
		slot.owner = nil
		slot.poisoned = true
	}
	s.traces[t] = slot
}

func (s *Store) releaseTrace(old *entry) {
	if old.trace == "" {
		return
	}
	slot := s.traces[old.trace]
	if slot == nil {
		return
	}
	slot.refs--
	if slot.owner == old {
		slot.owner = nil
	}
	if slot.refs <= 0 {
		delete(s.traces, old.trace)
		s.retire(old.trace)
	}
}

func (s *Store) enqueuePending(key string, u Usage, now time.Time) {
	if el := s.pending[key]; el != nil {
		w := el.Value.(*pending)
		if w.u.ID != u.ID {
			w.ambiguous = true
		}
		return
	}
	if len(s.pending) >= maxPending {
		s.removePending(s.waiting.Front())
		s.dropped++
	}
	s.pending[key] = s.waiting.PushBack(&pending{key: key, u: u, at: now})
}

func (s *Store) get(r Request, now time.Time, create bool) *entry {
	s.expire(now)
	id := s.key("row", r.ID)
	if id == "" || s.retired[id] {
		return nil
	}
	if e := s.rows[id]; e != nil {
		if e.effort == "" {
			e.effort = effort(r.Effort)
		}
		if e.serviceTier == "" {
			e.serviceTier = serviceTier(r.ServiceTier)
		}
		if e.clientIP == "" {
			e.clientIP = ClientIP(r.ClientIP)
		}
		s.setSession(e, r)
		if e.trace == "" && r.Trace != "" {
			e.trace = s.key("trace", r.Trace)
			s.registerTrace(e, e.trace)
			// 选择先到、终态才有 trace 时，撤销已经冲突的用量。
			for _, a := range e.attempts {
				if a.usageTrace != "" && a.usageTrace != e.trace {
					invalidate(e, a.selection)
					s.owners[a.selection] = nil
				}
			}
			for _, a := range e.attempts {
				if a.selection == "" && a.accountKey != "" && !a.ambiguous {
					s.drainTracePending(e, a.accountKey)
				}
			}
		}
		return e
	}
	// 只有本轮看到开始回调的请求才可建行，不能用迟到的选择或终态补录。
	if !create {
		return nil
	}
	if s.active.Len() >= maxActive {
		s.dropped++
		return nil
	}
	s.order++
	e := &entry{
		id: id, trace: s.key("trace", r.Trace), requested: label(r.Requested), protocol: label(r.Protocol),
		stream: r.Stream, created: now, start: now, status: "active", effort: effort(r.Effort),
		serviceTier: serviceTier(r.ServiceTier), clientIP: ClientIP(r.ClientIP), order: s.order,
	}
	s.setSession(e, r)
	s.registerTrace(e, e.trace)
	s.rows[id] = e
	e.active = s.active.PushBack(e)
	return e
}

// setSession 只写入一次有效会话标识，后续重试或终态回调不覆盖已归类的会话。
func (s *Store) setSession(e *entry, r Request) {
	if e.sessionKey != "" {
		return
	}
	clean := sessionText(r.Session)
	if clean == "" {
		return
	}
	e.session = clean
	e.sessionKey = s.key("session", clean)
	e.sessionInferred = r.SessionInferred
	if p := sessionText(r.ParentSession); p != "" && p != clean {
		e.parentSession = p
		e.parentKey = s.key("session", p)
	}
}

func (s *Store) Before(r Request) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.get(r, s.now(), true)
}

func (s *Store) Complete(r Request, c Completion) {
	s.mu.Lock()
	defer s.mu.Unlock()
	now := s.now()
	e := s.get(r, now, false)
	if e == nil {
		return
	}
	if e.timedOut {
		e.timedOut = false
		e.setOutcome(c)
		return
	}
	if e.status == "active" {
		s.finish(e, c)
	}
}

func (e *entry) setOutcome(c Completion) {
	switch c.Status {
	case "succeeded", "failed", "canceled", "rejected":
		e.status = c.Status
	default:
		e.status = "unknown"
	}
	if !c.Start.IsZero() {
		e.start = c.Start
		if !c.End.IsZero() && !c.End.Before(c.Start) {
			e.duration = ptr(c.End.Sub(c.Start).Milliseconds())
		}
	}
	if !c.End.IsZero() {
		e.end = ptr(c.End.UnixMilli())
	}
	if c.Code >= 100 && c.Code <= 599 {
		e.code = ptr(int64(c.Code))
	}
}

func (s *Store) finish(e *entry, c Completion) {
	e.setOutcome(c)
	if e.active != nil {
		s.active.Remove(e.active)
		e.active = nil
	}
	s.done.PushBack(e)
	if s.done.Len() <= maxDone {
		return
	}
	old := s.done.Remove(s.done.Front()).(*entry)
	delete(s.rows, old.id)
	s.retire(old.id)
	s.releaseTrace(old)
	for _, a := range old.attempts {
		if a.selection != "" {
			delete(s.owners, a.selection)
			s.retire(a.selection)
		}
	}
}

// 有界墓碑，防止已淘汰记录被迟到的重复事件重新激活。
func (s *Store) retire(id string) {
	if s.retired[id] {
		return
	}
	if len(s.retiredIDs) < maxRetired {
		s.retiredIDs = append(s.retiredIDs, id)
	} else {
		delete(s.retired, s.retiredIDs[s.next])
		s.retiredIDs[s.next] = id
		s.next = (s.next + 1) % len(s.retiredIDs)
	}
	s.retired[id] = true
}

func (s *Store) After(r Request, p Selection) {
	a := Attempt{selection: s.key("select", p.ID), accountKey: s.key("account", p.Account),
		Account: accountIndex(p.Account), Model: label(p.Model)}
	s.mu.Lock()
	defer s.mu.Unlock()
	now := s.now()
	e := s.get(r, now, false)
	if e == nil {
		return
	}
	a.Selected = now.UnixMilli()
	k := a.selection
	if k != "" {
		if s.retired[k] {
			e.truncated = true
			e.incomplete = true
			return
		}
		if other, ok := s.owners[k]; ok {
			if other == e {
				for _, prev := range e.attempts {
					if prev.selection == k && prev.accountKey == a.accountKey && prev.Model == a.Model {
						return
					}
				}
			}
			if other != nil {
				invalidate(other, k)
			}
			s.owners[k] = nil
			e.truncated = true
			e.incomplete = true
			return
		}
	}
	if len(e.attempts) >= maxAttempts {
		e.truncated = true
		e.incomplete = true
		invalidateTrace(e)
		s.dropped++
		return
	}
	if k == "" && a.accountKey != "" {
		dup := false
		for i := range e.attempts {
			prev := &e.attempts[i]
			if prev.accountKey == a.accountKey {
				dup = true
				if prev.selection == "" {
					if prev.viaTrace && prev.Usage != nil {
						clearAttemptUsage(prev)
						e.incomplete = true
					}
					prev.ambiguous = true
				}
			}
		}
		if dup {
			a.ambiguous = true
			if e.trace != "" {
				if el := s.pending[traceAccountKey(e.trace, a.accountKey)]; el != nil {
					s.removePending(el)
				}
			}
		}
	} else if k != "" && a.accountKey != "" {
		for i := range e.attempts {
			prev := &e.attempts[i]
			if prev.accountKey == a.accountKey && prev.selection == "" {
				if prev.viaTrace && prev.Usage != nil {
					clearAttemptUsage(prev)
					e.incomplete = true
				}
				prev.ambiguous = true
			}
		}
	}
	e.truncated = false
	e.attempts = append(e.attempts, a)
	if k != "" {
		s.owners[k] = e
		if el := s.pending[k]; el != nil {
			w := el.Value.(*pending)
			s.removePending(el)
			if w.ambiguous {
				e.incomplete = true
				s.owners[k] = nil
			} else {
				s.apply(e, w.u, w.at)
			}
		}
	} else if !a.ambiguous && a.accountKey != "" && e.trace != "" {
		s.drainTracePending(e, a.accountKey)
	}
}

func clearAttemptUsage(a *Attempt) {
	a.Usage = nil
	a.Reported = nil
	a.Provider = ""
	a.Served = ""
	a.viaTrace = false
}

func invalidate(e *entry, k string) {
	e.incomplete = true
	for i := range e.attempts {
		a := &e.attempts[i]
		if a.selection == k {
			clearAttemptUsage(a)
		}
	}
}

func invalidateTrace(e *entry) {
	for i := range e.attempts {
		a := &e.attempts[i]
		if a.viaTrace {
			if a.Usage != nil {
				clearAttemptUsage(a)
				e.incomplete = true
			}
			a.ambiguous = true
		}
	}
}

func (s *Store) Use(u Usage) {
	if !u.RequestedAt.IsZero() && u.RequestedAt.Before(s.started) {
		return
	}
	if u.ID == "" || len(u.Selection) > 512 || len(u.Trace) > 512 || len(u.Account) > 512 {
		return
	}
	if u.Selection == "" && (u.Trace == "" || u.Account == "") {
		return
	}
	u.Selection = s.key("select", u.Selection)
	u.ID = s.key("usage", u.ID)
	if u.ID == "" {
		return
	}
	u.Trace = s.key("trace", u.Trace)
	u.Account = s.key("account", u.Account)
	u.AuthType = AuthType(u.AuthType)
	u.Model = label(u.Model)
	u.PriceModel = label(u.PriceModel)
	u.Provider = label(u.Provider)
	u.Effort = effort(u.Effort)
	u.ServiceTier = serviceTier(u.ServiceTier)
	u.EffectiveServiceTier = serviceTier(u.EffectiveServiceTier)
	u.ResponseServiceTier = serviceTier(u.ResponseServiceTier)
	s.mu.Lock()
	defer s.mu.Unlock()
	now := s.now()
	s.expire(now)
	if s.retired[u.ID] {
		return
	}
	if u.Selection != "" {
		k := u.Selection
		if s.retired[k] {
			return
		}
		// 同一上报即使从不同分支重放也只处理一次。未匹配的记录由 waiting 限时清理。
		if e, ok := s.owners[k]; ok {
			if e != nil {
				s.apply(e, u, now)
			}
			return
		}
		s.enqueuePending(k, u, now)
		return
	}
	if u.Trace == "" || u.Account == "" || s.retired[u.Trace] {
		return
	}
	if slot := s.traces[u.Trace]; slot != nil {
		if slot.poisoned || slot.owner == nil {
			return
		}
		if !s.applyByTrace(slot.owner, u, now) && !slot.owner.truncated {
			s.enqueuePending(traceAccountKey(u.Trace, u.Account), u, now)
		}
		return
	}
	s.enqueuePending(traceAccountKey(u.Trace, u.Account), u, now)
}

func (s *Store) applyByTrace(e *entry, u Usage, now time.Time) bool {
	if s.retired[u.ID] || e.truncated {
		return true
	}
	matches, idx := 0, -1
	for i := range e.attempts {
		a := &e.attempts[i]
		if a.accountKey != u.Account {
			continue
		}
		if a.selection != "" {
			return true
		}
		matches++
		idx = i
	}
	if matches == 0 {
		return false
	}
	if matches > 1 {
		for i := range e.attempts {
			a := &e.attempts[i]
			if a.accountKey == u.Account {
				if a.viaTrace && a.Usage != nil {
					clearAttemptUsage(a)
					e.incomplete = true
				}
				a.ambiguous = true
			}
		}
		return true
	}
	a := &e.attempts[idx]
	if a.ambiguous || a.usageID == u.ID {
		return true
	}
	if a.usageID != "" {
		clearAttemptUsage(a)
		a.ambiguous = true
		e.incomplete = true
		return true
	}
	s.recordUsage(a, u, now, true)
	return true
}

func (s *Store) drainTracePending(e *entry, account string) {
	if e.trace == "" || account == "" || e.truncated {
		return
	}
	el := s.pending[traceAccountKey(e.trace, account)]
	if el == nil {
		return
	}
	w := el.Value.(*pending)
	s.removePending(el)
	slot := s.traces[e.trace]
	if slot == nil || slot.poisoned || slot.owner != e {
		return
	}
	if w.ambiguous {
		for i := range e.attempts {
			a := &e.attempts[i]
			if a.accountKey == account && a.selection == "" {
				if a.viaTrace && a.Usage != nil {
					clearAttemptUsage(a)
				}
				a.ambiguous = true
			}
		}
		e.incomplete = true
		return
	}
	s.applyByTrace(e, w.u, w.at)
}

func (s *Store) apply(e *entry, u Usage, now time.Time) {
	if s.retired[u.ID] || e.trace != "" && u.Trace != "" && u.Trace != e.trace {
		return
	}
	for i := range e.attempts {
		a := &e.attempts[i]
		if a.selection != u.Selection || a.usageID == u.ID {
			continue
		}
		if a.accountKey != "" && u.Account != "" && a.accountKey != u.Account {
			return
		}
		if a.usageID != "" {
			invalidate(e, u.Selection)
			s.owners[u.Selection] = nil
			return
		}
		s.recordUsage(a, u, now, false)
		return
	}
}

func (s *Store) recordUsage(a *Attempt, u Usage, now time.Time, inferred bool) {
	s.retire(u.ID)
	a.usageID = u.ID
	a.usageTrace = u.Trace
	a.Provider = u.Provider
	a.Served = u.Model
	a.Reported = ptr(now.UnixMilli())
	a.viaTrace = inferred
	m := &Metrics{AuthType: u.AuthType, Failed: u.Failed, Effort: u.Effort, Inferred: inferred,
		ServiceTier: u.ServiceTier, EffectiveServiceTier: u.EffectiveServiceTier, ResponseServiceTier: u.ResponseServiceTier}
	a.Usage = m
	if u.TTFT > 0 {
		m.TTFT = ptr(u.TTFT.Milliseconds())
	}
	if u.Latency > 0 {
		m.Latency = ptr(u.Latency.Milliseconds())
	}
	// CPA 的空 Detail 也会全为零；不能把没有报告的用量当成确定的零。
	if u.Input > 0 || u.Output > 0 || u.Read > 0 || u.Write > 0 || u.Reasoning > 0 {
		m.Input = count(u.Input)
		m.Output = count(u.Output)
		m.Read = count(u.Read)
		m.Write = count(u.Write)
		m.Reasoning = count(u.Reasoning)
		m.CacheRate, m.Cost = u.estimate()
	}
}

func ptr[T any](v T) *T { return &v }

func count(v int64) *int64 {
	if v < 0 {
		return nil
	}
	return ptr(v)
}
