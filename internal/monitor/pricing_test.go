package monitor

import (
	"math"
	"testing"
)

func TestEstimate(t *testing.T) {
	for _, tc := range []struct {
		name string
		u    Usage
		rate float64
		want Cost
	}{
		{"Codex 缓存和推理均为子集", Usage{Format: OpenAITokens, Model: "gpt-5.3-codex", AuthType: "oauth", Input: 10_000, Read: 8_000, Output: 200, Reasoning: 150, Total: 10_200}, .8,
			Cost{Input: .0035, Read: .0014, Output: .0028, Total: .0077}},
		{"Claude 混合写入时长", Usage{Format: ClaudeTokens, Model: "claude-sonnet-4-6", Input: 1000, Write: 1000, Write5m: 800, Write1h: 200, Read: 8000, Output: 200, Reasoning: 50, Total: 10200}, .8,
			Cost{Input: .003, Read: .0024, Write: .0042, Output: .003, Total: .0126}},
		{"Claude 完全命中", Usage{Format: ClaudeTokens, Model: "claude-haiku-4-5-20251001", Read: 1000}, 1, Cost{Read: .0001, Total: .0001}},
		{"Gemini 单独计推理", Usage{Format: GeminiTokens, Model: "models/gemini-2.5-flash", Input: 5000, Read: 2000, Output: 200, Reasoning: 100, Total: 5300}, .4,
			Cost{Input: .0009, Read: .00006, Output: .00075, Total: .00171}},
		{"按含缓存的总输入区分长上下文", Usage{Format: OpenAITokens, Model: "gpt-5.4-2026-03-05", Input: 300000, Read: 150000, Output: 1000}, .5,
			Cost{Input: .75, Read: .075, Output: .0225, Total: .8475}},
		{"恰好达到阈值不加价", Usage{Format: OpenAITokens, Model: "gpt-5.4", Input: 272000}, 0, Cost{Input: .68, Total: .68}},
		{"多级前缀保留快照和长上下文分档", Usage{Format: OpenAITokens, Model: "route/vendor/GPT-5.4-2026-03-05", Input: 300000}, 0,
			Cost{Input: 1.5, Total: 1.5}},
		{"兼容接口自定义固定价格", Usage{Format: OpenAITokens, Model: "demo", Input: 1000, Write: 200, Read: 500, Output: 100, CustomPrice: &Price{Input: 2, Write: 3, Read: .1, Output: 4}}, .5,
			Cost{Input: .0006, Read: .00005, Write: .0006, Output: .0004, Total: .00165, Custom: true}},
		{"明确的零单价", Usage{Format: OpenAITokens, Model: "gpt-5", Input: 100, CustomPrice: &Price{}}, 0, Cost{Custom: true}},
		{"计费别名使用目标内置价", Usage{Format: OpenAITokens, Model: "alias-demo", PriceModel: "gpt-5", Input: 1_000_000, Read: 400_000, Output: 100_000}, .4,
			Cost{Input: .75, Read: .05, Output: 1, Total: 1.8, PricedAs: "gpt-5"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			rate, got := tc.u.estimate()
			want := tc.want
			if rate == nil || *rate != tc.rate || got == nil || got.Custom != want.Custom || got.PricedAs != want.PricedAs ||
				math.Abs(got.Input-want.Input) > 1e-12 ||
				math.Abs(got.Read-want.Read) > 1e-12 || math.Abs(got.Write-want.Write) > 1e-12 ||
				math.Abs(got.Output-want.Output) > 1e-12 || math.Abs(got.Total-want.Total) > 1e-12 {
				t.Fatalf("rate=%v cost=%+v, want %v %+v", rate, got, tc.rate, want)
			}
		})
	}
}

func TestUncertainEstimates(t *testing.T) {
	for _, u := range []Usage{
		{Input: 100}, {Format: OpenAITokens, Output: 5}, {Format: GeminiTokens, Input: 1, Read: 2},
		{Format: OpenAITokens, Input: 10, Read: 7, Write: 4}, {Format: OpenAITokens, Input: 1, Output: 2, Reasoning: 3},
		{Format: ClaudeTokens, Input: 1, Read: 3, Total: 2}, {Format: ClaudeTokens, Input: -1, Read: 1},
		{Format: ClaudeTokens, Input: math.MaxInt64, Read: 1},
	} {
		u.Model = "gpt-5"
		if rate, cost := u.estimate(); rate != nil || cost != nil {
			t.Errorf("不应猜测: %+v", u)
		}
	}
	for _, u := range []Usage{
		{Format: OpenAITokens, Model: "gpt-5-unknown", Input: 10, Read: 5},
		{Format: OpenAITokens, Model: "route/gpt-5-unknown", Input: 10, Read: 5},
		{Format: OpenAITokens, Model: "route//gpt-5", Input: 10, Read: 5},
		{Format: OpenAITokens, Model: "route/gpt-5", Input: 10, Read: 5, NonText: true},
		{Format: OpenAITokens, Model: "gpt-5", Input: 10, Read: 5, NonText: true},
		{Format: OpenAITokens, Model: "gpt-5.4-pro", Input: 10, Read: 5},
		{Format: ClaudeTokens, Model: "claude-sonnet-4-6", Read: 5, Write: 5},
		{Format: ClaudeTokens, Model: "claude-sonnet-4-6", Read: 5, Write: 5, Write5m: 4, Write1h: 2},
	} {
		if rate, cost := u.estimate(); rate == nil || *rate != .5 || cost != nil {
			t.Errorf("应保留缓存率而不估价: %+v", u)
		}
	}
}

func TestEstimateFollowsAttempt(t *testing.T) {
	s, _ := fixture()
	r := req("r")
	s.Before(r)
	u := usage("a")
	u.Format, u.Model, u.Read, u.Failed = OpenAITokens, "gpt-5", 21, true
	s.Use(u)
	s.After(r, pick("a"))
	s.After(r, pick("b"))
	row := only(t, s)
	if row.Metrics != nil {
		t.Fatal("不应沿用上次尝试的费用")
	}
	u.ID, u.Selection, u.Read, u.Failed = "ub", "b", 0, false
	s.Use(u)
	row = only(t, s)
	if row.Cost == nil || row.CacheRate == nil || *row.CacheRate != 0 {
		t.Fatal("缺少最后一次用量")
	}
	row.Cost.Total = -1
	*row.CacheRate = -1
	d, _ := s.Detail(row.ID)
	if d.Cost.Total <= 0 || *d.CacheRate != 0 || *d.Attempts[0].Usage.CacheRate != 1 || d.Cost.Total == d.Attempts[0].Usage.Cost.Total {
		t.Fatal("快照未隔离或尝试混算")
	}
	u.ID = "conflict"
	s.Use(u)
	if row = only(t, s); row.Metrics != nil || !row.Incomplete {
		t.Fatal("关联冲突未撤销用量和估算")
	}
}

func TestCloudPrices(t *testing.T) {
	free, write := 0.0, 2.5
	catalog := Catalog{
		"gpt-5.4":     {{Input: 3, Output: 7, Read: &free}, {After: 1000, Input: 4, Output: 12}},
		"claude-demo": {{Input: 2, Output: 8, Write: &write}},
	}
	u := Usage{Format: OpenAITokens, Model: "gpt-5.4-2026-03-05", Input: 1000, Read: 500}
	u.CloudPrices = catalog.Lookup(u.Model)
	if _, c := u.estimate(); c == nil || !c.Cloud || c.Custom || c.Total != .0015 {
		t.Fatal("应使用快照对应的云端基础价格，显式免费的缓存不收费")
	}
	u.Input++
	if rate, c := u.estimate(); c != nil || rate == nil {
		t.Fatal("缺少长上下文缓存价不能当作免费")
	}
	u.Read = 0
	if _, c := u.estimate(); c == nil || c.Total != .004004 {
		t.Fatal("未使用长上下文价格")
	}
	u = Usage{Format: ClaudeTokens, Model: "models/Claude-demo", Input: 1000, Write: 500, Write5m: 300, Write1h: 200}
	u.CloudPrices = catalog.Lookup(u.Model)
	if _, c := u.estimate(); c == nil || !c.Cloud || c.Write != .00155 {
		t.Fatal("云端单价未区分 Claude 两种写入时长")
	}
	u.Model = "route/Claude-demo"
	u.CloudPrices = catalog.Lookup(u.Model)
	if _, c := u.estimate(); c == nil || !c.Cloud || c.Write != .00155 {
		t.Fatal("带前缀的 Claude 应沿用云端价格和缓存写入时长")
	}
	u.Write1h = 0
	if _, c := u.estimate(); c != nil {
		t.Fatal("写入时长冲突时不能估算")
	}
}
