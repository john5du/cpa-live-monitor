package cpa

import (
	"math"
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
	now := time.Unix(1700000000, 0)
	w := watching(t, func() time.Time { return now })
	h := Handler(w)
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
