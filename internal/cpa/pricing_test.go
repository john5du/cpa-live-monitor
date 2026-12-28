package cpa

import (
	"errors"
	"math"
	"slices"
	"testing"
	"time"

	"github.com/john5du/cpa-live-monitor/internal/monitor"
	"github.com/router-for-me/CLIProxyAPI/v8/sdk/pluginabi"
	wire "github.com/router-for-me/CLIProxyAPI/v8/sdk/pluginabi/v2"
	"github.com/router-for-me/CLIProxyAPI/v8/sdk/pluginapi"
)

type priceConfig struct {
	YAML []byte `json:"config_yaml"`
}

func TestUsagePricing(t *testing.T) {
	t.Chdir(t.TempDir())
	now := time.Unix(1700000000, 0)
	w := watching(t, func() time.Time { return now })
	updates := 0
	h := handler(w, func() (monitor.Catalog, error) {
		updates++
		if updates > 1 {
			return nil, errors.New("synthetic error body")
		}
		return monitor.Catalog{"claude-sonnet-4-6": {{Input: 9, Output: 15}}}, nil
	})
	call := func(method, path string, status int) string {
		t.Helper()
		var res pluginapi.ManagementResponse
		invoke(t, h, pluginabi.MethodManagementHandle, pluginapi.ManagementRequest{Method: method, Path: path}, &res)
		if res.StatusCode != status || res.Headers.Get("Cache-Control") != "no-store" {
			t.Fatalf("%s %s: got %d, want %d", method, path, res.StatusCode, status)
		}
		return string(res.Body)
	}
	invoke(t, h, pluginabi.MethodPluginRegister, priceConfig{[]byte(`prices:
  claude-sonnet-4-6: {input: 2, cache_read: 1, cache_write: 3, output: 5}
`)}, nil)
	record := func(id string, d pluginapi.UsageDetail) *monitor.Metrics {
		t.Helper()
		r := pluginapi.RequestInterceptRequest{RequestID: id, RequestedModel: id, Model: "alias", Metadata: map[string]any{"selection_id": id}}
		invoke(t, h, pluginabi.MethodRequestInterceptBefore, r, nil)
		invoke(t, h, pluginabi.MethodRequestInterceptAfter, r, nil)
		invoke(t, h, pluginabi.MethodUsageHandle, pluginapi.UsageRecord{RequestID: "usage-" + id, SelectionID: id,
			Provider: "custom", ExecutorType: "ClaudeExecutor", Model: "gpt-5", ResponseModel: "claude-sonnet-4-6", Detail: d}, nil)
		for _, item := range w.Current().List(monitor.Query{}).Items {
			if item.Metrics != nil && item.Requested == id {
				return item.Metrics
			}
		}
		t.Fatal("未关联用量")
		return nil
	}
	five, hour := int64(20), int64(30)
	d := pluginapi.UsageDetail{InputTokens: 100, OutputTokens: 20, CacheReadTokens: 150, CacheCreationTokens: 50, CacheCreation5mTokens: &five, CacheCreation1hTokens: &hour, TotalTokens: 320}
	m := record("one", d)
	if m.CacheRate == nil || *m.CacheRate != .5 || m.Cost == nil || !m.Cost.Custom || math.Abs(m.Cost.Total-.0006) > 1e-12 {
		t.Fatal("自定义价格未匹配响应模型")
	}
	invoke(t, h, pluginabi.MethodPluginReconfigure, priceConfig{[]byte("enabled: true\n")}, nil)
	m = record("two", d)
	if m.Cost == nil || m.Cost.Custom || math.Abs(m.Cost.Write-.000255) > 1e-12 {
		t.Fatal("未恢复默认价格或丢失写入时长")
	}
	d.ImageInputTokens = &five
	m = record("media", d)
	if m.CacheRate == nil || m.Cost != nil {
		t.Fatal("不能按纯文本估算媒体费用")
	}
	m = record("ambiguous", pluginapi.UsageDetail{InputTokens: 10, CachedTokens: 5})
	if m.Read != nil || m.CacheRate != nil || m.Cost != nil {
		t.Fatal("不能把缓存聚合量当作读取量")
	}
	call("GET", api+"requests", 200)
	call("GET", api+"prices", 404)
	call("POST", resource+"prices", 404)
	if updates != 0 {
		t.Fatal("未手动更新就下载了价格")
	}
	if call("POST", api+"prices", 200) != `{"models":1}` || updates != 1 {
		t.Fatal("手动更新未返回可用模型数")
	}
	d = pluginapi.UsageDetail{InputTokens: 1000}
	if c := record("cloud", d).Cost; c == nil || !c.Cloud || c.Custom || c.Total != .009 {
		t.Fatal("云端价格未覆盖内置价格")
	}
	if call("POST", api+"prices", 502) != "" || updates != 2 {
		t.Fatal("更新失败不应返回外部错误正文")
	}
	invoke(t, h, pluginabi.MethodPluginReconfigure, priceConfig{[]byte(`prices:
  claude-sonnet-4-6: {input: 2, cache_read: 1, cache_write: 3, output: 5}
`)}, nil)
	if c := record("custom", d).Cost; c == nil || !c.Custom || c.Cloud || c.Total != .002 {
		t.Fatal("自定义价格应优先于云端价格")
	}
	invoke(t, h, pluginabi.MethodPluginReconfigure, priceConfig{}, nil)
	if c := record("retained", d).Cost; c == nil || !c.Cloud || c.Total != .009 || updates != 2 {
		t.Fatal("失败或重新配置不应清空或重新下载云端价格")
	}
	for _, row := range w.Current().List(monitor.Query{}).Items {
		if row.Requested == "two" && (row.Cost == nil || row.Cost.Cloud || math.Abs(row.Cost.Write-.000255) > 1e-12) {
			t.Fatal("更新不应重算旧记录")
		}
	}
}

func TestPrefixedPriceLookup(t *testing.T) {
	custom := priceTable{
		"demo":        {Input: 2},
		"fixed/demo":  {Input: 3},
		"fixed/cloud": {Input: 4},
	}
	aliases := aliasTable{
		"demo":       "cloud",
		"fixed/demo": "cloud",
		"route/demo": "alias",
		"alias":      "cloud",
		"other":      "vendor/demo",
	}
	cloud := monitor.Catalog{"cloud": {{Input: 5}}}
	var p pricing
	p.state.Store(&priceState{custom: custom, aliases: aliases, cloud: cloud})
	for _, tc := range []struct {
		model, pricedAs string
		price           *monitor.Price
		tiers           []monitor.PriceTier
	}{
		{"fixed/demo", "", custom["fixed/demo"], nil},
		{"fixed/cloud", "", custom["fixed/cloud"], nil},
		{"route/demo", "cloud", nil, cloud["cloud"]},
		{"vendor/demo", "demo", custom["demo"], nil},
		{"vendor/alias", "cloud", nil, cloud["cloud"]},
		{"vendor/other", "demo", custom["demo"], nil},
		{"vendor/cloud", "cloud", nil, cloud["cloud"]},
		{"vendor/gpt-6.3-astra", "gpt-6.3-astra", nil, nil},
		{"vendor/", "", nil, nil},
		{"sk-synthetic/cloud", "", nil, nil},
	} {
		price, tiers, pricedAs := p.lookup(tc.model)
		if price != tc.price || pricedAs != tc.pricedAs || !slices.Equal(tiers, tc.tiers) {
			t.Errorf("%s: 自定义价 %+v，云端价 %+v，计价模型 %q", tc.model, price, tiers, pricedAs)
		}
	}
}

func TestTokenFormat(t *testing.T) {
	for _, tc := range []struct {
		provider, executor string
		want               monitor.TokenFormat
	}{
		{"custom", "plugin:workbuddy", monitor.OpenAITokens},
		{"workbuddy", "", monitor.OpenAITokens},
		{"custom", "ClaudeExecutor", monitor.ClaudeTokens},
		{"custom", "GeminiExecutor", monitor.GeminiTokens},
		{"unknown", "UnknownExecutor", monitor.UnknownTokens},
	} {
		if got := tokenFormat(tc.provider, tc.executor); got != tc.want {
			t.Errorf("tokenFormat(%q, %q) = %v, want %v", tc.provider, tc.executor, got, tc.want)
		}
	}
}

func TestConcurrentPriceUpdate(t *testing.T) {
	t.Chdir(t.TempDir())
	started, release := make(chan struct{}), make(chan struct{})
	p := &pricing{fetch: func() (monitor.Catalog, error) {
		close(started)
		<-release
		return monitor.Catalog{"gpt-demo": {{Input: 2}}}, nil
	}}
	old := monitor.Catalog{"gpt-demo": {{Input: 1}}}
	p.state.Store(&priceState{file: defaultSettingsFile, cloud: old})
	result := make(chan int, 1)
	go func() {
		_, status := p.refresh()
		result <- status
	}()
	<-started
	if _, status := p.refresh(); status != 409 {
		t.Error("并发更新应直接返回冲突")
	}
	if err := p.saveAliases(aliasTable{"demo": "gpt-demo"}); err != nil {
		t.Error(err)
	}
	_, before, _ := p.lookup("gpt-demo")
	close(release)
	if <-result != 200 {
		t.Fatal("手动更新失败")
	}
	_, after, _ := p.lookup("demo")
	if len(before) != 1 || before[0].Input != 1 || len(after) != 1 || after[0].Input != 2 {
		t.Fatal("更新期间应继续读取旧价，成功后切换到新价")
	}
}

func TestReconfigureDuringPriceUpdate(t *testing.T) {
	t.Chdir(t.TempDir())
	var p pricing
	if err := p.configure(nil, "one.json"); err != nil {
		t.Fatal(err)
	}
	p.fetch = func() (monitor.Catalog, error) {
		if err := p.configure(nil, "two.json"); err != nil {
			t.Fatal(err)
		}
		return monitor.Catalog{"gpt-demo": {{Input: 2}}}, nil
	}
	if _, status := p.refresh(); status != 409 || p.snapshot().cloud != nil || loadPrices("two.json") != nil {
		t.Fatal("设置路径切换后不得写入旧下载结果")
	}
}

func TestInvalidPrices(t *testing.T) {
	h := Handler(monitor.NewWatchers(time.Now))
	key, _ := wire.Lookup(wire.Plugin, pluginabi.MethodPluginRegister)
	for _, prices := range []string{
		"demo: {input: 1}",
		"demo: {input: .nan, output: 1, cache_read: 0, cache_write: 1}",
		"demo: {input: 1, output: -1, cache_read: 0, cache_write: 1}",
		"sk-synthetic: {input: 1, output: 1, cache_read: 0, cache_write: 1}",
	} {
		f, err := wire.Encode(key, wire.Request, priceConfig{[]byte("prices:\n  " + prices + "\n")})
		if err != nil {
			t.Fatal(err)
		}
		reply, err := wire.Handle(f, nil, h)
		f.Expire()
		if err != nil {
			t.Fatal(err)
		}
		ok := reply.Kind == wire.Success
		reply.Expire()
		if ok {
			t.Fatal("接受了不完整或非法价表")
		}
	}
}
