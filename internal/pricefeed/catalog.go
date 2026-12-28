// Package pricefeed 仅在管理员手动更新时下载公开价表，不接收宿主请求或配置。
package pricefeed

import (
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"slices"
	"strings"
	"time"

	"github.com/john5du/cpa-live-monitor/internal/monitor"
)

const (
	endpoint = "https://models.dev/api.json"
	maxBytes = 16 << 20
)

var errInvalid = errors.New("模型价表不可用")

func Fetch() (monitor.Catalog, error) {
	return fetch(http.DefaultTransport)
}

func fetch(transport http.RoundTripper) (monitor.Catalog, error) {
	client := http.Client{
		Transport: transport, Timeout: 15 * time.Second,
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
	}
	res, err := client.Get(endpoint)
	if err != nil {
		return nil, err
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK || res.ContentLength > maxBytes {
		return nil, errInvalid
	}
	body, err := io.ReadAll(io.LimitReader(res.Body, maxBytes+1))
	if err != nil || len(body) > maxBytes {
		return nil, errInvalid
	}
	return parse(body)
}

type rates struct {
	Input     *float64 `json:"input"`
	Output    *float64 `json:"output"`
	Reasoning *float64 `json:"reasoning,omitempty"`
	Read      *float64 `json:"cache_read,omitempty"`
	Write     *float64 `json:"cache_write,omitempty"`
}

type offer struct {
	rates
	Legacy *rates `json:"context_over_200k"`
	Tiers  []struct {
		rates
		Tier struct {
			Type string
			Size int64
		}
	}
}

type provider struct {
	Models map[string]struct {
		ID         string
		Modalities struct{ Input, Output []string }
		Cost       offer
	}
}

func (r rates) tier(after int64) (monitor.PriceTier, bool) {
	if r.Input == nil || r.Output == nil || r.Reasoning != nil && *r.Reasoning != *r.Output {
		return monitor.PriceTier{}, false
	}
	for _, n := range []*float64{r.Input, r.Output, r.Read, r.Write} {
		if n != nil && !(*n >= 0 && *n <= 1e9) {
			return monitor.PriceTier{}, false
		}
	}
	return monitor.PriceTier{After: after, Input: *r.Input, Output: *r.Output, Read: r.Read, Write: r.Write}, true
}

func (o offer) prices() []monitor.PriceTier {
	base, ok := o.rates.tier(0)
	if !ok {
		return nil
	}
	out := []monitor.PriceTier{base}
	// 新版 tiers 的实际阈值可能不是 200k，不能重复套用兼容字段。
	if len(o.Tiers) == 0 && o.Legacy != nil {
		long, ok := o.Legacy.tier(200_000)
		if !ok {
			return nil
		}
		return append(out, long)
	}
	for _, t := range o.Tiers {
		p, ok := t.rates.tier(t.Tier.Size)
		if !ok || t.Tier.Type != "context" || p.After <= out[len(out)-1].After {
			return nil
		}
		out = append(out, p)
	}
	return out
}

// 仅取各原厂名下的文本模型，避免聚合商或其他渠道的同名报价覆盖原厂价。
func parse(body []byte) (monitor.Catalog, error) {
	var feed struct {
		OpenAI, Anthropic, Google, DeepSeek, XAI, MoonshotAI, Alibaba provider
	}
	if json.Unmarshal(body, &feed) != nil {
		return nil, errInvalid
	}
	catalog := make(monitor.Catalog)
	for prefix, p := range map[string]provider{
		"gpt-": feed.OpenAI, "claude-": feed.Anthropic, "gemini-": feed.Google,
		"deepseek-": feed.DeepSeek, "grok-": feed.XAI, "kimi-": feed.MoonshotAI, "qwen": feed.Alibaba,
	} {
		for id, m := range p.Models {
			if id != m.ID || !strings.HasPrefix(id, prefix) || !monitor.ValidModelName(id) ||
				!slices.Contains(m.Modalities.Input, "text") || !slices.Equal(m.Modalities.Output, []string{"text"}) ||
				strings.HasPrefix(id, "gemini-embedding-") {
				continue
			}
			if prices := m.Cost.prices(); len(prices) != 0 {
				catalog[strings.ToLower(id)] = prices
			}
		}
	}
	if len(catalog) == 0 {
		return nil, errInvalid
	}
	return catalog, nil
}
