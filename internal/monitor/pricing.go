package monitor

import "strings"

// TokenFormat 描述用量回调的计数口径，不根据请求模型猜测上游协议。
type TokenFormat uint8

const (
	UnknownTokens TokenFormat = iota
	OpenAITokens              // 输入包含缓存，输出包含推理。
	ClaudeTokens              // 缓存独立于输入，输出包含推理。
	GeminiTokens              // 输入包含缓存，推理独立于输出。
)

// ValidModelName 限定价表只能引用允许展示的模型名。
func ValidModelName(model string) bool { return label(model) != "" }

// BasePriceModel 仅在查价时去掉路由前缀，保留模型本身的版本和后缀。
func BasePriceModel(model string) string {
	i := strings.LastIndexByte(model, '/')
	if i <= 0 || strings.Contains(model, "//") || !ValidModelName(model) || !ValidModelName(model[i+1:]) {
		return model
	}
	return model[i+1:]
}

// Price 是单个模型的自定义固定单价，单位为美元 / 百万 Token。
type Price struct {
	Input, Read, Write, Output float64
}

// PriceTier 在总输入超过 After 时适用。缓存价缺失与明确免费不同。
type PriceTier struct {
	After         int64
	Input, Output float64
	Read, Write   *float64
}

type Catalog map[string][]PriceTier

// Lookup 只保留该次用量对应的只读分档，不让待关联事件持有整张旧价表。
func (c Catalog) Lookup(model string) []PriceTier {
	model = strings.ToLower(BasePriceModel(model))
	if tiers := c[model]; len(tiers) != 0 {
		return tiers
	}
	return c[snapshots[model]]
}

// Cost 只表示一次尝试的文本 Token 等价成本，不是实际扣费。
type Cost struct {
	Input    float64 `json:"input"`
	Read     float64 `json:"cache_read"`
	Write    float64 `json:"cache_write"`
	Output   float64 `json:"output"`
	Total    float64 `json:"total"`
	Custom   bool    `json:"custom,omitempty"`
	Cloud    bool    `json:"cloud,omitempty"`
	PricedAs string  `json:"priced_as,omitempty"`
}

func (u Usage) unitPrice(model string, input int64) (Price, bool) {
	if u.CustomPrice != nil {
		return *u.CustomPrice, true
	}
	if len(u.CloudPrices) == 0 {
		p, ok := standardPrice(model, input)
		if strings.HasPrefix(model, "claude-") {
			p.Write = 1.25 * p.Input
		} else if u.Write != 0 {
			return Price{}, false
		}
		return p, ok && (u.Read == 0 || p.Read != 0)
	}
	t := u.CloudPrices[0]
	for _, next := range u.CloudPrices[1:] {
		if input <= next.After {
			break
		}
		t = next
	}
	p := Price{Input: t.Input, Output: t.Output}
	if u.Read > 0 {
		if t.Read == nil {
			return Price{}, false
		}
		p.Read = *t.Read
	}
	if u.Write > 0 {
		if t.Write == nil {
			return Price{}, false
		}
		p.Write = *t.Write
	}
	return p, true
}

func (u Usage) estimate() (*float64, *Cost) {
	// 拒绝负值及超出页面精确整数范围的异常计数，也避免下面的求和溢出。
	for _, n := range [...]int64{u.Input, u.Output, u.Reasoning, u.Read, u.Write, u.Total} {
		if n < 0 || n >= 1<<53 {
			return nil, nil
		}
	}
	input, output := u.Input, u.Output
	switch u.Format {
	case ClaudeTokens:
		input += u.Read + u.Write
	case GeminiTokens:
		output += u.Reasoning
	case OpenAITokens:
	default:
		return nil, nil
	}
	uncached := input - u.Read - u.Write
	if input == 0 || uncached < 0 || u.Reasoning > output || u.Total != 0 && u.Total != input+output {
		return nil, nil
	}
	rate := float64(u.Read) / float64(input)
	if u.NonText || u.Model == "" {
		return &rate, nil
	}
	billModel := u.Model
	if u.PriceModel != "" {
		billModel = u.PriceModel
	}
	model := strings.ToLower(BasePriceModel(billModel))
	price, ok := u.unitPrice(model, input)
	if !ok {
		return &rate, nil
	}
	write := float64(u.Write) * price.Write
	if u.CustomPrice == nil && (u.Write != 0 || u.Write5m != 0 || u.Write1h != 0) {
		if strings.HasPrefix(model, "claude-") {
			// Claude 的缓存写入单价对应 5 分钟，1 小时按普通输入的两倍估算。
			if u.Write5m < 0 || u.Write1h < 0 || u.Write5m != u.Write-u.Write1h {
				return &rate, nil
			}
			write = price.Write*float64(u.Write5m) + 2*price.Input*float64(u.Write1h)
		} else if u.Write5m != 0 || u.Write1h != 0 {
			return &rate, nil
		}
	}
	c := &Cost{
		Input:  float64(uncached) * price.Input / 1e6,
		Read:   float64(u.Read) * price.Read / 1e6,
		Write:  write / 1e6,
		Output: float64(output) * price.Output / 1e6,
		Custom: u.CustomPrice != nil,
		Cloud:  u.CustomPrice == nil && len(u.CloudPrices) > 0,
	}
	if u.PriceModel != "" && u.PriceModel != u.Model {
		c.PricedAs = u.PriceModel
	}
	c.Total = c.Input + c.Read + c.Write + c.Output
	return &rate, c
}

// 标准文本价快照（美元 / 百万 Token，来源见 docs/development.md）。
// 只匹配列出的模型，不把未知变体套到同系列的基础价上。
func standardPrice(model string, input int64) (Price, bool) {
	if base, ok := snapshots[model]; ok {
		model = base
	}
	p, ok := textPrices[model]
	if !ok {
		return Price{}, false
	}
	switch {
	case model == "claude-haiku-5-5" && input > 100_000:
		return Price{Input: 0.5, Read: 0.05, Output: 2.5}, true
	case p.longAfter > 0 && input > p.longAfter:
		return Price{Input: 2 * p.input, Read: 2 * p.read, Output: 1.5 * p.output}, true
	default:
		return Price{Input: p.input, Read: p.read, Output: p.output}, true
	}
}

var snapshots = map[string]string{
	"gpt-4.1-mini-2025-04-14": "gpt-4.1-mini",
	"gpt-4.1-2025-04-14":      "gpt-4.1",
	"gpt-4o-mini-2024-07-18":  "gpt-4o-mini",
	"gpt-4o-2024-08-06":       "gpt-4o",
	"gpt-5-mini-2025-08-07":   "gpt-5-mini",
	"gpt-5-nano-2025-08-07":   "gpt-5-nano",
	"gpt-5.1-2025-11-13":      "gpt-5.1",
	"gpt-5.2-pro-2025-12-11":  "gpt-5.2-pro",
	"gpt-5.2-2025-12-11":      "gpt-5.2",
	"gpt-5.4-mini-2026-03-17": "gpt-5.4-mini",
	"gpt-5.4-nano-2026-03-17": "gpt-5.4-nano",
	"gpt-5.4-pro-2026-03-05":  "gpt-5.4-pro",
	"gpt-5.4-2026-03-05":      "gpt-5.4",
	"gpt-5.5-pro-2026-04-23":  "gpt-5.5-pro",
	"gpt-5.5-2026-04-23":      "gpt-5.5",
	"gpt-5-2025-08-07":        "gpt-5",
}

var textPrices = map[string]struct {
	input, read, output float64
	longAfter           int64
}{
	"gpt-6.3-astra":     {8, .4, 40, 272_000},
	"gpt-6.2-astra":     {8, .4, 40, 272_000},
	"gpt-6.2-sol":       {2, .1, 10, 272_000},
	"gpt-6.1-sol":       {2, .1, 10, 272_000},
	"gpt-6.1-terra":     {1, .05, 5, 272_000},
	"gpt-6-luna":        {.1, .01, .5, 272_000},
	"gpt-6-astra":       {10, 1, 50, 272_000},
	"gpt-6-sol":         {2, .2, 10, 272_000},
	"gpt-5.6-sol":       {5, .5, 30, 272_000},
	"gpt-5.6-terra":     {2, .2, 12, 272_000},
	"gpt-5.6-luna":      {.2, .02, 1.2, 272_000},
	"gpt-5.5":           {5, .5, 30, 272_000},
	"gpt-5.5-pro":       {30, 0, 180, 272_000},
	"gpt-5.4":           {2.5, .25, 15, 272_000},
	"gpt-5.4-mini":      {.75, .075, 4.5, 0},
	"gpt-5.4-nano":      {.2, .02, 1.25, 0},
	"gpt-5.4-pro":       {30, 0, 180, 272_000},
	"gpt-5.3-codex":     {1.75, .175, 14, 0},
	"gpt-5.2-codex":     {1.75, .175, 14, 0},
	"gpt-5.2":           {1.75, .175, 14, 0},
	"gpt-5.2-pro":       {21, 0, 168, 0},
	"gpt-5.1":           {1.25, .125, 10, 0},
	"gpt-5.1-codex":     {1.25, .125, 10, 0},
	"gpt-5.1-codex-max": {1.25, .125, 10, 0},
	"gpt-5-codex":       {1.25, .125, 10, 0},
	"gpt-5":             {1.25, .125, 10, 0},
	"gpt-5-mini":        {.25, .025, 2, 0},
	"gpt-5-nano":        {.05, .005, .4, 0},
	"gpt-4.1":           {2, .5, 8, 0},
	"gpt-4.1-mini":      {.4, .1, 1.6, 0},
	"gpt-4o":            {2.5, 1.25, 10, 0},
	"gpt-4o-mini":       {.15, .075, .6, 0},

	"claude-fable-5-2":           {8, .2, 40, 0},
	"claude-fable-5-1":           {10, .25, 50, 0},
	"claude-fable-5":             {10, 1, 50, 0},
	"claude-opus-5-5":            {4, .2, 20, 0},
	"claude-opus-5":              {5, .5, 25, 0},
	"claude-opus-4-8":            {5, .5, 25, 0},
	"claude-opus-4-7":            {5, .5, 25, 0},
	"claude-opus-4-6":            {5, .5, 25, 0},
	"claude-opus-4-5":            {5, .5, 25, 0},
	"claude-opus-4-5-20251101":   {5, .5, 25, 0},
	"claude-opus-4-1-20250805":   {15, 1.5, 75, 0},
	"claude-opus-4-20250514":     {15, 1.5, 75, 0},
	"claude-sonnet-5-5":          {2, .1, 10, 0},
	"claude-sonnet-5":            {2, .2, 10, 0},
	"claude-sonnet-4-6":          {3, .3, 15, 0},
	"claude-sonnet-4-5":          {3, .3, 15, 0},
	"claude-sonnet-4-5-20250929": {3, .3, 15, 0},
	"claude-sonnet-4-20250514":   {3, .3, 15, 0},
	"claude-haiku-5-5":           {.1, .01, .5, 0},
	"claude-haiku-4-5":           {1, .1, 5, 0},
	"claude-haiku-4-5-20251001":  {1, .1, 5, 0},

	"gemini-4-carbon":        {4, .2, 20, 0},
	"gemini-4-neon":          {3, .15, 15, 0},
	"gemini-helium":          {1.5, .075, 7.5, 0},
	"gemini-4-hydrogen":      {1.5, .075, 7.5, 0},
	"gemini-3.8-flash":       {.75, .075, 3.75, 0},
	"gemini-3.6-flash":       {.75, .075, 3.75, 0},
	"gemini-3.5-flash-lite":  {.3, .03, 2.5, 0},
	"gemini-3.1-flash-lite":  {.25, .025, 1.5, 0},
	"gemini-3.1-pro-preview": {2, .2, 12, 200_000},
	"gemini-3-flash-preview": {.5, .05, 3, 0},
	"gemini-2.5-pro":         {1.25, .125, 10, 200_000},
	"gemini-2.5-flash":       {.3, .03, 2.5, 0},
	"gemini-2.5-flash-lite":  {.1, .01, .4, 0},
}
