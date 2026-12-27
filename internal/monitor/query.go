package monitor

import (
	"cmp"
	"slices"
	"strings"
)

type Query struct {
	Search, Status string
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
	Attempts []Attempt `json:"attempts"`
}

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
	return d, true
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
