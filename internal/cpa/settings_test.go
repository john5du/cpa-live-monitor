package cpa

import (
	"bytes"
	"encoding/json"
	"errors"
	"math"
	"os"
	"path/filepath"
	"strconv"
	"testing"
	"time"

	"github.com/john5du/cpa-live-monitor/internal/monitor"
	"github.com/router-for-me/CLIProxyAPI/v8/sdk/pluginabi"
	wire "github.com/router-for-me/CLIProxyAPI/v8/sdk/pluginabi/v2"
	"github.com/router-for-me/CLIProxyAPI/v8/sdk/pluginapi"
)

func managementCall(t *testing.T, h wire.Handler, method, path string, body []byte) pluginapi.ManagementResponse {
	t.Helper()
	var res pluginapi.ManagementResponse
	invoke(t, h, pluginabi.MethodManagementHandle, pluginapi.ManagementRequest{Method: method, Path: path, Body: body}, &res)
	return res
}

func registerWithSettings(t *testing.T, h wire.Handler, path string) {
	t.Helper()
	invoke(t, h, pluginabi.MethodPluginRegister, priceConfig{[]byte("settings_file: " + strconv.Quote(path) + "\n")}, nil)
}

func TestSettingsAPI(t *testing.T) {
	path := filepath.Join(t.TempDir(), "nested", "settings.json")
	h := Handler(monitor.NewWatchers(time.Now))
	registerWithSettings(t, h, path)

	res := managementCall(t, h, "GET", api+"settings", nil)
	if res.StatusCode != 200 || res.Headers.Get("Cache-Control") != "no-store" {
		t.Fatalf("GET settings: %d", res.StatusCode)
	}
	var got settingsResponse
	if json.Unmarshal(res.Body, &got) != nil || len(got.PriceAliases) != 0 || got.PriceAliases == nil {
		t.Fatalf("初始设置: %+v", got)
	}

	valid := []byte(`{"price_aliases":{"deepseek-v4.1-flash":"deepseek-chat"}}`)
	res = managementCall(t, h, "PUT", api+"settings", valid)
	if res.StatusCode != 200 || json.Unmarshal(res.Body, &got) != nil || got.PriceAliases["deepseek-v4.1-flash"] != "deepseek-chat" {
		t.Fatalf("保存设置: %d %s", res.StatusCode, res.Body)
	}
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	var file settingsFile
	if json.Unmarshal(data, &file) != nil || file.Version != settingsVersion || file.PriceAliases["deepseek-v4.1-flash"] != "deepseek-chat" {
		t.Fatalf("设置文件: %s", data)
	}
	if info, err := os.Stat(path); err != nil || info.Mode().Perm() != 0o600 {
		t.Fatalf("设置文件权限: %v %v", info, err)
	}

	restarted := Handler(monitor.NewWatchers(time.Now))
	registerWithSettings(t, restarted, path)
	res = managementCall(t, restarted, "GET", api+"settings", nil)
	if res.StatusCode != 200 || json.Unmarshal(res.Body, &got) != nil || got.PriceAliases["deepseek-v4.1-flash"] != "deepseek-chat" {
		t.Fatalf("重启后未读取设置: %d %s", res.StatusCode, res.Body)
	}

	for _, body := range [][]byte{
		[]byte(`{`),
		[]byte(`{}`),
		[]byte(`{"price_aliases":{"a":"a"}}`),
		[]byte(`{"price_aliases":{"a":"b","b":"a"}}`),
		[]byte(`{"price_aliases":{"bad model":"ok"}}`),
		[]byte(`{"price_aliases":{"ok":"bad model"}}`),
		[]byte(`{"price_aliases":{},"extra":true}`),
	} {
		if res = managementCall(t, h, "PUT", api+"settings", body); res.StatusCode != 400 {
			t.Fatalf("非法设置 %s 返回 %d", body, res.StatusCode)
		}
	}
	if res = managementCall(t, h, "PUT", api+"settings", bytes.Repeat([]byte(" "), maxSettingsBytes+1)); res.StatusCode != 413 {
		t.Fatalf("超长设置返回 %d", res.StatusCode)
	}
	res = managementCall(t, h, "GET", api+"settings", nil)
	if res.StatusCode != 200 || json.Unmarshal(res.Body, &got) != nil || got.PriceAliases["deepseek-v4.1-flash"] != "deepseek-chat" {
		t.Fatal("非法请求不应改动已保存设置")
	}
	if after, err := os.ReadFile(path); err != nil || !bytes.Equal(data, after) {
		t.Fatal("非法请求不应改动设置文件")
	}

	res = managementCall(t, h, "PUT", api+"settings", []byte(`{"price_aliases":{}}`))
	var cleared settingsResponse
	if res.StatusCode != 200 || json.Unmarshal(res.Body, &cleared) != nil || len(cleared.PriceAliases) != 0 {
		t.Fatalf("清空设置失败: %d %s", res.StatusCode, res.Body)
	}
}

func TestSettingsValidation(t *testing.T) {
	path := filepath.Join(t.TempDir(), "settings.json")
	if aliases, err := loadAliases(path); err != nil || len(aliases) != 0 {
		t.Fatal("不存在的设置文件应视为空")
	}
	if err := writeAliases(path, map[string]string{"demo-alias": "demo"}); err != nil {
		t.Fatal(err)
	}
	if aliases, err := loadAliases(path); err != nil || aliases["demo-alias"] != "demo" {
		t.Fatalf("读写设置失败: %+v %v", aliases, err)
	}
	for name, data := range map[string]string{
		"损坏": `{`, "未知字段": `{"version":1,"price_aliases":{},"extra":1}`,
		"未来版本": `{"version":2,"price_aliases":{}}`, "自引用": `{"version":1,"price_aliases":{"a":"a"}}`,
	} {
		bad := filepath.Join(t.TempDir(), "bad.json")
		if err := os.WriteFile(bad, []byte(data), 0o600); err != nil {
			t.Fatal(err)
		}
		if _, err := loadAliases(bad); !errors.Is(err, errInvalidSettings) {
			t.Fatalf("%s: %v", name, err)
		}
	}
	tooMany := make(map[string]string)
	for i := range maxAliases + 1 {
		tooMany["model-"+strconv.Itoa(i)] = "target"
	}
	for _, in := range []map[string]string{
		{"a": "a"}, {"a": "b", "b": "a"}, {"a": "b", "b": "c", "c": "a"},
		{"a": "bad model"}, {"bad model": "a"}, {"a": "b", " a ": "c"},
		tooMany,
	} {
		if _, err := normalizeAliases(in); !errors.Is(err, errInvalidSettings) {
			t.Fatalf("应拒绝别名 %+v", in)
		}
	}
	for _, in := range []map[string]string{
		{" a ": " b "}, {"a": "b", "b": "c"},
	} {
		if _, err := normalizeAliases(in); err != nil {
			t.Fatalf("应接受别名 %+v: %v", in, err)
		}
	}
	if normalized, err := normalizeAliases(map[string]string{" a ": " b "}); err != nil || normalized["a"] != "b" {
		t.Fatalf("未清理别名空白: %+v %v", normalized, err)
	}
}

func TestPriceAliasesLookup(t *testing.T) {
	path := filepath.Join(t.TempDir(), "settings.json")
	read := 0.0
	catalog := monitor.Catalog{"target-cloud": {{Input: 1, Output: 2, Read: &read}}}
	if err := writePrices(path, catalog); err != nil {
		t.Fatal(err)
	}
	p := &pricing{fetch: func() (monitor.Catalog, error) { return nil, errors.New("unused") }}
	if err := p.configure(priceTable{
		"direct":        {Input: 9, Output: 9, Read: 9, Write: 9},
		"target-custom": {Input: 3, Output: 4, Read: 1, Write: 2},
	}, path); err != nil {
		t.Fatal(err)
	}
	if err := p.saveAliases(map[string]string{
		"direct":       "target-cloud",
		"alias-custom": "target-custom",
		"alias-cloud":  "target-cloud",
		"alias-chain":  "alias-cloud",
	}); err != nil {
		t.Fatal(err)
	}
	if price, tiers, billed := p.lookup("direct"); price == nil || price.Input != 9 || tiers != nil || billed != "" {
		t.Fatalf("原模型自定义价应优先: %+v %+v %q", price, tiers, billed)
	}
	if price, tiers, billed := p.lookup("alias-custom"); price == nil || price.Input != 3 || tiers != nil || billed != "target-custom" {
		t.Fatalf("未使用目标的固定单价: %+v %+v %q", price, tiers, billed)
	}
	for _, model := range []string{"alias-cloud", "alias-chain"} {
		price, tiers, billed := p.lookup(model)
		if price != nil || len(tiers) != 1 || tiers[0].Input != 1 || billed != "target-cloud" {
			t.Fatalf("%s 未按目标云端价: %+v %+v %q", model, price, tiers, billed)
		}
	}
	if price, tiers, billed := p.lookup("unknown"); price != nil || tiers != nil || billed != "" {
		t.Fatalf("未知模型不应命中别名: %+v %+v %q", price, tiers, billed)
	}
}

func TestUsagePriceAlias(t *testing.T) {
	now := time.Unix(1700000000, 0)
	w := watching(t, func() time.Time { return now })
	read := 0.5
	h := handler(w, func() (monitor.Catalog, error) {
		return monitor.Catalog{"gpt-5.4": {{Input: 2, Output: 10, Read: &read}}}, nil
	})
	path := filepath.Join(t.TempDir(), "settings.json")
	registerWithSettings(t, h, path)
	if res := managementCall(t, h, "POST", api+"prices", nil); res.StatusCode != 200 {
		t.Fatalf("更新云端价失败: %d", res.StatusCode)
	}
	var settings settingsResponse
	if res := managementCall(t, h, "GET", api+"settings", nil); res.StatusCode != 200 || json.Unmarshal(res.Body, &settings) != nil ||
		len(settings.CloudModels) != 1 || settings.CloudModels[0] != "gpt-5.4" {
		t.Fatalf("设置接口未返回云端模型: %d %s", res.StatusCode, res.Body)
	}
	if res := managementCall(t, h, "PUT", api+"settings", []byte(`{"price_aliases":{"deepseek-v4.1-flash":"gpt-5.4"}}`)); res.StatusCode != 200 {
		t.Fatalf("保存别名失败: %d %s", res.StatusCode, res.Body)
	}
	// 重新加载动态库后，单靠设置目录就应能离线估算费用。
	h = handler(w, func() (monitor.Catalog, error) {
		t.Fatal("重启不应自动联网")
		return nil, nil
	})
	registerWithSettings(t, h, path)
	r := pluginapi.RequestInterceptRequest{RequestID: "alias-req", RequestedModel: "deepseek-v4.1-flash", Model: "deepseek-v4.1-flash", Metadata: map[string]any{"selection_id": "alias-sel"}}
	invoke(t, h, pluginabi.MethodRequestInterceptBefore, r, nil)
	invoke(t, h, pluginabi.MethodRequestInterceptAfter, r, nil)
	invoke(t, h, pluginabi.MethodUsageHandle, pluginapi.UsageRecord{
		RequestID: "alias-usage", SelectionID: "alias-sel", Provider: "workbuddy", ExecutorType: "plugin:workbuddy",
		ResponseModel: "deepseek-v4.1-flash",
		Detail:        pluginapi.UsageDetail{InputTokens: 1000, OutputTokens: 100, CacheReadTokens: 500, TotalTokens: 1100},
	}, nil)
	var m *monitor.Metrics
	for _, item := range w.Current().List(monitor.Query{}).Items {
		if item.Requested == "deepseek-v4.1-flash" {
			m = item.Metrics
		}
	}
	if m == nil || m.CacheRate == nil || *m.CacheRate != .5 || m.Cost == nil || !m.Cost.Cloud ||
		m.Cost.PricedAs != "gpt-5.4" || math.Abs(m.Cost.Total-.00225) > 1e-12 {
		t.Fatalf("别名计费异常: %+v", m)
	}
}

func TestDefaultSettingsSurviveUpgrade(t *testing.T) {
	// 两个工作目录只共享 plugins 卷，模拟更新镜像后重建容器。
	volume := t.TempDir()
	start := func() wire.Handler {
		t.Helper()
		t.Chdir(t.TempDir())
		if err := os.Symlink(volume, "plugins"); err != nil {
			t.Fatal(err)
		}
		h := handler(monitor.NewWatchers(time.Now), func() (monitor.Catalog, error) {
			return monitor.Catalog{"gpt-demo": {{Input: 1, Output: 2}}}, nil
		})
		invoke(t, h, pluginabi.MethodPluginRegister, priceConfig{}, nil)
		return h
	}
	h := start()
	if res := managementCall(t, h, "PUT", api+"settings", []byte(`{"price_aliases":{"demo":"gpt-demo"}}`)); res.StatusCode != 200 {
		t.Fatal(res.StatusCode)
	}
	if res := managementCall(t, h, "POST", api+"prices", nil); res.StatusCode != 200 {
		t.Fatal(res.StatusCode)
	}
	invoke(t, h, pluginabi.MethodPluginQuiesce, struct{}{}, nil)
	res := managementCall(t, start(), "GET", api+"settings", nil)
	var got settingsResponse
	if res.StatusCode != 200 || json.Unmarshal(res.Body, &got) != nil || got.PriceAliases["demo"] != "gpt-demo" ||
		len(got.CloudModels) != 1 || got.CloudModels[0] != "gpt-demo" {
		t.Fatalf("重建后应保留别名和价表，实际为 %s", res.Body)
	}
}

func TestMigrateLegacyAliases(t *testing.T) {
	t.Chdir(t.TempDir())
	if err := writeAliases(legacySettingsFile, aliasTable{"old": "gpt-demo"}); err != nil {
		t.Fatal(err)
	}
	custom, err := loadSettings("elsewhere.json")
	if err != nil || len(custom.aliases) != 0 {
		t.Fatal("显式指定路径时不应导入默认别名")
	}
	// 用失效的目录链接模拟无法创建新文件，确认旧别名仍能使用。
	if err := os.Symlink("missing-volume", "plugins"); err != nil {
		t.Fatal(err)
	}
	if pending, err := loadSettings(""); err != nil || pending.aliases["old"] != "gpt-demo" || !pending.migrationPending {
		t.Fatal("迁移失败应保留旧别名并提示重新保存", err)
	}
	if err := os.Remove("plugins"); err != nil {
		t.Fatal(err)
	}
	first, err := loadSettings("")
	if err != nil || first.aliases["old"] != "gpt-demo" || first.migrationPending {
		t.Fatal("未导入旧文件", err)
	}
	for _, path := range []string{legacySettingsFile, defaultSettingsFile} {
		if aliases, err := loadAliases(path); err != nil || aliases["old"] != "gpt-demo" {
			t.Fatal("迁移后应保留原文件和新副本", path, err)
		}
	}
	if err := writeAliases(defaultSettingsFile, aliasTable{}); err != nil {
		t.Fatal(err)
	}
	if next, err := loadSettings(""); err != nil || len(next.aliases) != 0 {
		t.Fatal("清空后不能重新导入旧别名", err)
	}
}

func TestPriceCacheFailure(t *testing.T) {
	path := filepath.Join(t.TempDir(), "my-settings.json")
	cache := priceCachePath(path)
	original := monitor.Catalog{"gpt-demo": {{Input: 1}}}
	if err := writePrices(path, original); err != nil {
		t.Fatal(err)
	}
	if info, err := os.Stat(cache); err != nil || info.Mode().Perm() != 0600 {
		t.Fatal("价表权限有误", err)
	}
	p := &pricing{fetch: func() (monitor.Catalog, error) {
		return monitor.Catalog{"gpt-demo": {{Input: 2}}}, nil
	}}
	if err := p.configure(nil, path); err != nil {
		t.Fatal(err)
	}
	// 用同名目录模拟无法原子替换，即使以 root 执行也会失败。
	if err := os.Remove(cache); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(cache, 0700); err != nil {
		t.Fatal(err)
	}
	if count, status := p.refresh(); count != 0 || status != 500 {
		t.Fatal("写入失败不应报告成功", count, status)
	}
	if _, tiers, _ := p.lookup("gpt-demo"); len(tiers) != 1 || tiers[0].Input != 1 {
		t.Fatal("写入失败不应覆盖原价表")
	}
	if err := os.Remove(cache); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(cache, []byte("{"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := p.saveAliases(aliasTable{"demo": "gpt-demo"}); err != nil {
		t.Fatal(err)
	}
	var restarted pricing
	if err := restarted.configure(nil, path); err != nil {
		t.Fatal("价表缓存损坏不应阻止加载", err)
	}
	if _, tiers, name := restarted.lookup("demo"); tiers != nil || name != "gpt-demo" {
		t.Fatal("价表损坏时应保留别名")
	}
}
