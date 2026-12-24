package cpa

import (
	"net/http"
	"strings"
	"sync"
	"sync/atomic"

	"github.com/john5du/cpa-live-monitor/internal/monitor"
	wire "github.com/router-for-me/CLIProxyAPI/v8/sdk/pluginabi/v2"
	"gopkg.in/yaml.v3"
)

// 每个插件实例独立持有只读价表。只在注册或重新配置时解析，不保留配置帧。
type priceTable map[string]*monitor.Price

// 两张表独立发布，重新配置与手动下载不会相互覆盖。用量回调从不等待更新。
type pricing struct {
	custom atomic.Pointer[priceTable]
	cloud  atomic.Pointer[monitor.Catalog]
	update sync.Mutex
	fetch  func() (monitor.Catalog, error)
}

func (p *pricing) refresh() (int, int) {
	if !p.update.TryLock() {
		return 0, http.StatusConflict
	}
	defer p.update.Unlock()
	table, err := p.fetch()
	if err != nil || len(table) == 0 {
		return 0, http.StatusBadGateway
	}
	p.cloud.Store(&table)
	return len(table), http.StatusOK
}

func (p *pricing) lookup(model string) (*monitor.Price, []monitor.PriceTier) {
	if custom := p.custom.Load(); custom != nil {
		if price := (*custom)[model]; price != nil {
			return price, nil
		}
	}
	if cloud := p.cloud.Load(); cloud != nil && monitor.ValidModelName(model) {
		return nil, cloud.Lookup(model)
	}
	return nil, nil
}

func readPrices(c *wire.Call) (priceTable, error) {
	var req struct {
		ConfigYAML []byte `json:"config_yaml"`
	}
	var cfg struct {
		Prices map[string]struct {
			Input  *float64 `yaml:"input"`
			Read   *float64 `yaml:"cache_read"`
			Write  *float64 `yaml:"cache_write"`
			Output *float64 `yaml:"output"`
		} `yaml:"prices"`
	}
	if c.Borrow(&req) != nil || yaml.Unmarshal(req.ConfigYAML, &cfg) != nil {
		return nil, wire.ErrInvalid
	}
	prices := make(priceTable, len(cfg.Prices))
	for model, p := range cfg.Prices {
		if !monitor.ValidModelName(model) {
			return nil, wire.ErrInvalid
		}
		for _, n := range []*float64{p.Input, p.Read, p.Write, p.Output} {
			if n == nil || !(*n >= 0 && *n <= 1e9) {
				return nil, wire.ErrInvalid
			}
		}
		prices[model] = &monitor.Price{Input: *p.Input, Read: *p.Read, Write: *p.Write, Output: *p.Output}
	}
	return prices, nil
}

// 优先看执行器：OpenAI 兼容路由可能使用自定义供应商名，不能按模型猜口径。
func tokenFormat(provider, executor string) monitor.TokenFormat {
	switch executor {
	case "OpenAICompatExecutor", "CodexExecutor", "CodexAutoExecutor", "CodexWebsocketsExecutor", "plugin:workbuddy":
		return monitor.OpenAITokens
	case "ClaudeExecutor":
		return monitor.ClaudeTokens
	case "GeminiExecutor", "GeminiCLIExecutor", "GeminiVertexExecutor", "AntigravityExecutor":
		return monitor.GeminiTokens
	}
	switch strings.ToLower(provider) {
	case "openai", "openai-compatibility", "codex", "xai", "grok", "kimi", "qwen", "deepseek", "openrouter", "workbuddy":
		return monitor.OpenAITokens
	case "claude", "anthropic":
		return monitor.ClaudeTokens
	case "gemini", "gemini-cli", "gemini-vertex", "aistudio", "vertex", "antigravity":
		return monitor.GeminiTokens
	}
	return monitor.UnknownTokens
}

func tokens(n *int64) int64 {
	if n == nil {
		return 0
	}
	return *n
}

func hasMedia(counts ...*int64) bool {
	for _, n := range counts {
		if tokens(n) != 0 {
			return true
		}
	}
	return false
}
