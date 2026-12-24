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

// 内置/云端/自定义价表与别名独立发布。用量回调从不等待更新或磁盘 I/O。
type pricing struct {
	custom   atomic.Pointer[priceTable]
	cloud    atomic.Pointer[monitor.Catalog]
	aliases  atomic.Pointer[aliasTable]
	update   sync.Mutex
	settings sync.Mutex
	file     string
	fetch    func() (monitor.Catalog, error)
}

func (p *pricing) configure(table priceTable, file string) error {
	p.settings.Lock()
	defer p.settings.Unlock()
	aliases, err := loadAliases(file)
	if err != nil {
		return err
	}
	p.custom.Store(&table)
	p.file = file
	p.aliases.Store(&aliases)
	return nil
}

func (p *pricing) saveAliases(in map[string]string) error {
	aliases, err := normalizeAliases(in)
	if err != nil {
		return err
	}
	p.settings.Lock()
	defer p.settings.Unlock()
	if err := writeAliases(p.file, aliases); err != nil {
		return err
	}
	table := aliasTable(aliases)
	p.aliases.Store(&table)
	return nil
}

func (p *pricing) aliasSnapshot() map[string]string {
	out := make(map[string]string)
	if aliases := p.aliases.Load(); aliases != nil {
		for source, target := range *aliases {
			out[source] = target
		}
	}
	return out
}

func (p *pricing) cloudModels() []string {
	cloud := p.cloud.Load()
	if cloud == nil {
		return nil
	}
	models := make([]string, 0, len(*cloud))
	for model := range *cloud {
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
	table, err := p.fetch()
	if err != nil || len(table) == 0 {
		return 0, http.StatusBadGateway
	}
	p.cloud.Store(&table)
	return len(table), http.StatusOK
}

// resolveAlias 返回别名链的最终模型；没有别名时 ok 为 false，遇到异常环时 target 为空。
func resolveAlias(aliases aliasTable, model string) (target string, ok bool) {
	target, ok = aliases[model]
	if !ok {
		return "", false
	}
	seen := map[string]bool{model: true}
	for range maxAliases {
		if target == "" || seen[target] {
			return "", true
		}
		seen[target] = true
		next, found := aliases[target]
		if !found {
			return target, true
		}
		target = next
	}
	return "", true
}

func (p *pricing) lookup(model string) (*monitor.Price, []monitor.PriceTier, string) {
	custom := p.custom.Load()
	if custom != nil {
		if price := (*custom)[model]; price != nil {
			return price, nil, ""
		}
	}
	target, pricedAs := model, ""
	if aliases := p.aliases.Load(); aliases != nil {
		if resolved, ok := resolveAlias(*aliases, model); ok {
			if resolved == "" {
				return nil, nil, ""
			}
			target, pricedAs = resolved, resolved
			if custom != nil {
				if price := (*custom)[target]; price != nil {
					return price, nil, pricedAs
				}
			}
		}
	}
	if cloud := p.cloud.Load(); cloud != nil && monitor.ValidModelName(target) {
		return nil, cloud.Lookup(target), pricedAs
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
	if file == "" {
		file = defaultSettingsFile
	}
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
