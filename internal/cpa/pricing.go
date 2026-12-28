package cpa

import (
	"net/http"
	"slices"
	"strings"
	"sync"
	"sync/atomic"

	"github.com/john5du/cpa-live-monitor/internal/monitor"
	wire "github.com/router-for-me/CLIProxyAPI/v8/sdk/pluginabi/v2"
	"gopkg.in/yaml.v3"
)

// 每个插件实例独立持有只读价表。只在注册或重新配置时解析，不保留配置帧。
type priceTable map[string]*monitor.Price

type aliasTable map[string]string

// 切换设置路径时同时发布对应的别名和价表，用量回调只读同一份快照。
type priceState struct {
	file             string
	custom           priceTable
	aliases          aliasTable
	cloud            monitor.Catalog
	migrationPending bool
}

type pricing struct {
	state    atomic.Pointer[priceState]
	update   sync.Mutex
	settings sync.Mutex
	fetch    func() (monitor.Catalog, error)
}

func (p *pricing) snapshot() priceState {
	if current := p.state.Load(); current != nil {
		return *current
	}
	return priceState{file: defaultSettingsFile, aliases: aliasTable{}}
}

func (p *pricing) configure(table priceTable, file string) error {
	p.settings.Lock()
	defer p.settings.Unlock()
	next, err := loadSettings(file)
	if err != nil {
		return err
	}
	next.custom = table
	if old := p.state.Load(); next.cloud == nil && old != nil && old.file == next.file {
		next.cloud = old.cloud
	}
	p.state.Store(&next)
	return nil
}

func (p *pricing) saveAliases(in map[string]string) error {
	aliases, err := normalizeAliases(in)
	if err != nil {
		return err
	}
	p.settings.Lock()
	defer p.settings.Unlock()
	next := p.snapshot()
	if err := writeAliases(next.file, aliases); err != nil {
		return err
	}
	next.aliases = aliases
	next.migrationPending = false
	p.state.Store(&next)
	return nil
}

func (s priceState) cloudModels() []string {
	models := make([]string, 0, len(s.cloud))
	for model := range s.cloud {
		models = append(models, model)
	}
	slices.Sort(models)
	return models
}

func (p *pricing) refresh() (int, int) {
	if !p.update.TryLock() {
		return 0, http.StatusConflict
	}
	defer p.update.Unlock()
	file := p.snapshot().file
	table, err := p.fetch()
	if err != nil || len(table) == 0 {
		return 0, http.StatusBadGateway
	}
	// 下载期间允许保存别名。若设置路径已切换，不能把旧请求写到新目录。
	p.settings.Lock()
	defer p.settings.Unlock()
	next := p.snapshot()
	if next.file != file {
		return 0, http.StatusConflict
	}
	if err := writePrices(file, table); err != nil {
		return 0, http.StatusInternalServerError
	}
	next.cloud = table
	p.state.Store(&next)
	return len(table), http.StatusOK
}

func billingModel(model string, custom priceTable, aliases aliasTable) string {
	// 完整模型名的配置优先。去前缀后仍先查自定义价，再解析计费别名。
	if custom[model] == nil && aliases[model] == "" {
		model = monitor.BasePriceModel(model)
	}
	if custom[model] != nil || aliases[model] == "" {
		return model
	}
	// 设置保存时已排除循环，仍限制查找次数。别名终点只查价，不重新展开别名。
	for range maxAliases {
		model = aliases[model]
		if aliases[model] == "" {
			if custom[model] == nil {
				return monitor.BasePriceModel(model)
			}
			return model
		}
	}
	return ""
}

func (p *pricing) lookup(model string) (*monitor.Price, []monitor.PriceTier, string) {
	s := p.snapshot()
	target := billingModel(model, s.custom, s.aliases)
	pricedAs := ""
	if target != model {
		pricedAs = target
	}
	if price := s.custom[target]; price != nil {
		return price, nil, pricedAs
	}
	if s.cloud != nil && monitor.ValidModelName(target) {
		return nil, s.cloud.Lookup(target), pricedAs
	}
	return nil, nil, pricedAs
}

func readConfig(c *wire.Call) (priceTable, string, error) {
	var req struct {
		ConfigYAML []byte `json:"config_yaml"`
	}
	var cfg struct {
		SettingsFile string `yaml:"settings_file"`
		Prices       map[string]struct {
			Input  *float64 `yaml:"input"`
			Read   *float64 `yaml:"cache_read"`
			Write  *float64 `yaml:"cache_write"`
			Output *float64 `yaml:"output"`
		} `yaml:"prices"`
	}
	if c.Borrow(&req) != nil || yaml.Unmarshal(req.ConfigYAML, &cfg) != nil {
		return nil, "", wire.ErrInvalid
	}
	file := strings.TrimSpace(cfg.SettingsFile)
	if len(file) > 1024 || strings.ContainsRune(file, 0) {
		return nil, "", wire.ErrInvalid
	}
	prices := make(priceTable, len(cfg.Prices))
	for model, p := range cfg.Prices {
		if !monitor.ValidModelName(model) {
			return nil, "", wire.ErrInvalid
		}
		for _, n := range []*float64{p.Input, p.Read, p.Write, p.Output} {
			if n == nil || !(*n >= 0 && *n <= 1e9) {
				return nil, "", wire.ErrInvalid
			}
		}
		prices[model] = &monitor.Price{Input: *p.Input, Read: *p.Read, Write: *p.Write, Output: *p.Output}
	}
	return prices, file, nil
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
