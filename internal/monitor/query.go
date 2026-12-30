package monitor

import (
	"cmp"
	"slices"
	"strings"
)

type Query struct {
	Search, Status string
	SessionKey     string
	Offset, Limit  int
}

type Page struct {
	ServerTime int64  `json:"server_time_ms"`
	Active     int    `json:"active_count"`
	Total      int    `json:"total"`
	Dropped    uint64 `json:"dropped"`
	Items      []Row  `json:"items"`
}

type Row struct {
	ID          string `json:"id"`
	Start       int64  `json:"started_ms"`
	End         *int64 `json:"completed_ms"`
	Duration    *int64 `json:"duration_ms"`
	Requested   string `json:"requested_model"`
	Model       string `json:"model"`
	Protocol    string `json:"protocol"`
	Effort      string `json:"effort"`
	ServiceTier string `json:"service_tier,omitempty"`
	Stream      bool   `json:"stream"`
	Provider    string `json:"provider"`
	Account     string `json:"account"`
	ClientIP    string `json:"client_ip,omitempty"`
	Status      string `json:"status"`
	Code        *int64 `json:"code"`
	Incomplete  bool   `json:"incomplete"`
	*Metrics    `json:"metrics"`
}

type Detail struct {
	Row
	Attempts []Attempt    `json:"attempts"`
	Session  *SessionView `json:"session,omitempty"`
}

type SessionPeer struct {
	ID        string   `json:"id"`
	Seq       int      `json:"seq"`
	Start     int64    `json:"started_ms"`
	Duration  *int64   `json:"duration_ms"`
	Requested string   `json:"requested_model"`
	Model     string   `json:"model"`
	Provider  string   `json:"provider"`
	Account   string   `json:"account"`
	Status    string   `json:"status"`
	Code      *int64   `json:"code"`
	TTFT      *int64   `json:"ttft_ms"`
	CacheRate *float64 `json:"cache_rate"`
	Cost      *float64 `json:"cost"`
}

// SessionView 只统计当前监听窗口仍保留的同会话记录，不做历史会话回放。
type SessionView struct {
	Key        string        `json:"key"`
	ID         string        `json:"id"`
	Inferred   bool          `json:"inferred,omitempty"`
	ParentID   string        `json:"parent_id,omitempty"`
	ParentKey  string        `json:"parent_key,omitempty"`
	Total      int           `json:"total"`
	Active     int           `json:"active"`
	Accounts   int           `json:"account_count"`
	Input      *int64        `json:"input"`
	Output     *int64        `json:"output"`
	CacheRead  *int64        `json:"cache_read"`
	CacheWrite *int64        `json:"cache_write"`
	Cost       *float64      `json:"cost"`
	Items      []SessionPeer `json:"items"`
	Truncated  bool          `json:"truncated,omitempty"`
}

const maxExactInt = int64(1 << 53)

func (e *entry) snapshot() Row {
	r := Row{ID: e.id, Start: e.start.UnixMilli(), Requested: e.requested, Protocol: e.protocol,
		Stream: e.stream, Status: e.status, Incomplete: e.incomplete, Effort: e.effort, ServiceTier: e.serviceTier, ClientIP: e.clientIP}
	// 这些指针发布后不可变；只深拷贝命中分页的记录，避免在锁内为整张表分配。
	r.Code, r.End, r.Duration = e.code, e.end, e.duration
	if n := len(e.attempts); n > 0 && !e.truncated {
		a := e.attempts[n-1]
		r.Account = a.Account
		r.Model = a.Model
		if a.Usage != nil && !(a.Usage.Failed && e.status == "succeeded") {
			r.Model = cmp.Or(a.Served, a.Model)
			r.Provider = a.Provider
			r.Effort = cmp.Or(a.Usage.Effort, e.effort)
			r.ServiceTier = cmp.Or(e.serviceTier, a.Usage.ServiceTier)
			r.Metrics = a.Usage
		}
	}
	return r
}

func (r *Row) detach() {
	r.Code = copyValue(r.Code)
	r.End = copyValue(r.End)
	r.Duration = copyValue(r.Duration)
	r.Metrics = r.Metrics.clone()
}

func copyValue[T any](p *T) *T {
	if p == nil {
		return nil
	}
	v := *p
	return &v
}

func (m *Metrics) clone() *Metrics {
	if m == nil {
		return nil
	}
	c := *m
	c.Input = copyValue(m.Input)
	c.Output = copyValue(m.Output)
	c.Read = copyValue(m.Read)
	c.Write = copyValue(m.Write)
	c.Reasoning = copyValue(m.Reasoning)
	c.CacheRate = copyValue(m.CacheRate)
	c.Cost = copyValue(m.Cost)
	c.TTFT = copyValue(m.TTFT)
	c.Latency = copyValue(m.Latency)
	return &c
}

func (s *Store) Detail(id string) (Detail, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.expire(s.now())
	e := s.rows[id]
	if e == nil {
		return Detail{}, false
	}
	d := Detail{Row: e.snapshot(), Attempts: append([]Attempt{}, e.attempts...)}
	d.Row.detach()
	for i := range d.Attempts {
		a := &d.Attempts[i]
		a.Usage = a.Usage.clone()
		a.Reported = copyValue(a.Reported)
		a.selection = ""
		a.accountKey = ""
		a.usageID = ""
		a.usageTrace = ""
	}
	d.Session = s.sessionView(e)
	return d, true
}

func sumToken(dst **int64, v *int64) {
	if v == nil || *v < 0 {
		return
	}
	if *dst == nil {
		*dst = ptr(int64(0))
	}
	if *(*dst) >= maxExactInt-*v {
		**dst = maxExactInt
		return
	}
	**dst += *v
}

// sessionView 在锁内按建行顺序汇总同会话记录，无额外索引生命周期需要维护。
func (s *Store) sessionView(cur *entry) *SessionView {
	if cur.sessionKey == "" {
		return nil
	}
	peers := make([]*entry, 0, 16)
	for _, e := range s.rows {
		if e.sessionKey == cur.sessionKey {
			peers = append(peers, e)
		}
	}
	slices.SortFunc(peers, func(a, b *entry) int { return cmp.Compare(a.order, b.order) })

	out := &SessionView{
		Key: cur.sessionKey, ID: cur.session, Inferred: cur.sessionInferred,
		ParentID: cur.parentSession, ParentKey: cur.parentKey,
		Total: len(peers), Items: make([]SessionPeer, 0, min(len(peers), maxSessionItems)),
	}
	accounts := make(map[string]bool)
	var costSum float64
	hasCost := false
	start := max(0, len(peers)-maxSessionItems)
	out.Truncated = start > 0
	for i, p := range peers {
		r := p.snapshot()
		if p.status == "active" {
			out.Active++
		}
		if r.Account != "" {
			accounts[r.Account] = true
		}
		var itemCost, cacheRate *float64
		var ttft *int64
		if m := r.Metrics; m != nil {
			sumToken(&out.Input, m.Input)
			sumToken(&out.Output, m.Output)
			sumToken(&out.CacheRead, m.Read)
			sumToken(&out.CacheWrite, m.Write)
			if m.Cost != nil {
				costSum += m.Cost.Total
				hasCost = true
				itemCost = ptr(m.Cost.Total)
			}
			cacheRate = copyValue(m.CacheRate)
			ttft = copyValue(m.TTFT)
		}
		if i < start {
			continue
		}
		out.Items = append(out.Items, SessionPeer{
			ID: p.id, Seq: i + 1, Start: r.Start, Duration: copyValue(r.Duration),
			Requested: r.Requested, Model: r.Model, Provider: r.Provider, Account: r.Account,
			Status: r.Status, Code: copyValue(r.Code), TTFT: ttft, CacheRate: cacheRate, Cost: itemCost,
		})
	}
	out.Accounts = len(accounts)
	if hasCost {
		out.Cost = ptr(costSum)
	}
	return out
}

// AccountIndexes 只查询当前页和已打开详情中的选择，包含重试。释放锁后再调用宿主。
func (s *Store) AccountIndexes(rows []Row, detailID string) map[string]bool {
	indexes := make(map[string]bool)
	s.mu.Lock()
	defer s.mu.Unlock()
	add := func(id string) {
		if e := s.rows[id]; e != nil {
			for _, a := range e.attempts {
				if a.Account != "" {
					indexes[a.Account] = true
				}
			}
		}
	}
	for _, r := range rows {
		add(r.ID)
	}
	if detailID != "" {
		add(detailID)
		// 同会话请求可能换过账号，补查这些账号索引以便会话列表也能显示备注/邮箱。
		if cur := s.rows[detailID]; cur != nil && cur.sessionKey != "" {
			for _, e := range s.rows {
				if len(indexes) >= 64 {
					break
				}
				if e.sessionKey == cur.sessionKey && e.sessionKey != "" {
					for _, a := range e.attempts {
						if a.Account != "" {
							indexes[a.Account] = true
						}
					}
				}
			}
		}
	}
	return indexes
}

// ClientIPs 只收集当前页和已打开详情中的客户端 IP。
func (s *Store) ClientIPs(rows []Row, detailID string) map[string]bool {
	ips := make(map[string]bool)
	s.mu.Lock()
	defer s.mu.Unlock()
	add := func(id string) {
		if e := s.rows[id]; e != nil && e.clientIP != "" {
			ips[e.clientIP] = true
		}
	}
	for _, r := range rows {
		add(r.ID)
	}
	if detailID != "" {
		add(detailID)
	}
	return ips
}

func (s *Store) List(q Query) Page {
	s.mu.Lock()
	now := s.now()
	s.expire(now)
	p := Page{ServerTime: now.UnixMilli(), Active: s.active.Len(), Dropped: s.dropped}
	rows := make([]Row, 0, len(s.rows))
	for _, e := range s.rows {
		if q.SessionKey != "" && e.sessionKey != q.SessionKey {
			continue
		}
		if q.Status == "" || q.Status == "all" || q.Status == e.status {
			rows = append(rows, e.snapshot())
		}
	}
	s.mu.Unlock()
	if term := strings.ToLower(strings.TrimSpace(q.Search)); term != "" {
		rows = slices.DeleteFunc(rows, func(r Row) bool {
			return !strings.Contains(strings.ToLower(strings.Join([]string{r.Requested, r.Model, r.Provider, r.Account, r.ClientIP}, " ")), term)
		})
	}
	slices.SortFunc(rows, func(a, b Row) int {
		if (a.Status == "active") != (b.Status == "active") {
			if a.Status == "active" {
				return -1
			}
			return 1
		}
		return cmp.Or(cmp.Compare(b.Start, a.Start), cmp.Compare(a.ID, b.ID))
	})
	p.Total = len(rows)
	start := min(max(0, q.Offset), p.Total)
	if q.Limit <= 0 {
		q.Limit = 50
	}
	end := min(start+min(100, q.Limit), p.Total)
	p.Items = make([]Row, end-start)
	copy(p.Items, rows[start:end])
	for i := range p.Items {
		p.Items[i].detach()
	}
	return p
}
