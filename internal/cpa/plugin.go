// Package cpa 从 CPA 同步借用帧中提取白名单字段。
package cpa

import (
	"cmp"
	"context"
	"net/http"
	"net/url"
	"time"

	"github.com/john5du/cpa-live-monitor"
	"github.com/john5du/cpa-live-monitor/internal/monitor"
	"github.com/john5du/cpa-live-monitor/internal/pricefeed"
	"github.com/router-for-me/CLIProxyAPI/v8/sdk/pluginabi"
	wire "github.com/router-for-me/CLIProxyAPI/v8/sdk/pluginabi/v2"
	"github.com/router-for-me/CLIProxyAPI/v8/sdk/pluginapi"
)

type registration struct {
	Schema       uint32             `json:"schema_version"`
	Metadata     pluginapi.Metadata `json:"metadata"`
	Capabilities map[string]bool    `json:"capabilities"`
}

func Handler(w *monitor.Watchers) wire.Handler {
	return handler(w, pricefeed.Fetch)
}

func handler(w *monitor.Watchers, fetch func() (monitor.Catalog, error)) wire.Handler {
	return handlerWithLookup(w, fetch, nil)
}

func handlerWithLookup(w *monitor.Watchers, fetch func() (monitor.Catalog, error), lookup func(context.Context, string) ([]string, error)) wire.Handler {
	prices := &pricing{fetch: fetch}
	hosts := newHostResolver(time.Now, lookup)
	return func(c *wire.Call) (*wire.Result, error) {
		var out any
		switch c.Method() {
		case pluginabi.MethodPluginRegister, pluginabi.MethodPluginReconfigure:
			table, file, err := readConfig(c)
			if err != nil {
				return nil, err
			}
			if err := prices.configure(table, file); err != nil {
				return nil, wire.ErrInvalid
			}
			out = registration{
				Schema: pluginabi.SchemaVersion,
				Metadata: pluginapi.Metadata{
					Name:             livemonitor.Name,
					Version:          livemonitor.Version(),
					Author:           livemonitor.Author,
					GitHubRepository: livemonitor.Repository,
					Logo:             livemonitor.Logo,
				},
				Capabilities: map[string]bool{
					"request_interceptor":                  true,
					"request_interceptor_omit_body_before": true,
					"request_interceptor_omit_body_after":  true,
					"request_lifecycle_plugin":             true,
					"usage_plugin":                         true,
					"management_api":                       true,
				},
			}
		case pluginabi.MethodPluginQuiesce:
			w.Close()
			hosts.Clear()
			return nil, nil
		case pluginabi.MethodManagementRegister:
			out = routes()
		case pluginabi.MethodManagementHandle:
			var req struct {
				Method, Path string
				Query        url.Values
				Body         []byte
			}
			if c.Borrow(&req) != nil {
				return nil, wire.ErrInvalid
			}
			out = serve(w, prices, hosts, c.HostClient(), req.Method, req.Path, req.Query, req.Body)
		case pluginabi.MethodRequestInterceptBefore, pluginabi.MethodRequestInterceptAfter, pluginabi.MethodRequestComplete, pluginabi.MethodUsageHandle:
			if s := w.Current(); s != nil {
				observe(s, c, prices)
			}
			// 空对象代表无修改；不使用 ReuseBody，不触发正文替换。
			out = struct{}{}
		default:
			return nil, wire.ErrInvalid
		}
		return &wire.Result{Data: out}, nil
	}
}

type lifecycle struct {
	RequestID, TraceID, SourceFormat, Model, RequestedModel string
	Stream                                                  bool
	Headers                                                 http.Header
	Outcome                                                 string
	StatusCode                                              int
	StartedAt, CompletedAt                                  time.Time
	Metadata                                                struct {
		Selection        string `json:"selection_id"`
		Account          string `json:"selected_auth_index"`
		Effort           string `json:"reasoning_effort"`
		ServiceTier      string `json:"service_tier"`
		ClientIP         string `json:"client_ip"`
		ResolvedClientIP string `json:"resolved_client_ip"`
		RemoteAddr       string `json:"remote_addr"`
		Session          string `json:"canonical_session_id"`
		ParentSession    string `json:"parent_session_id"`
		LCPSession       string `json:"lcp_affinity_session_id"`
	}
}

type usage struct {
	ServiceTier, EffectiveServiceTier, ResponseServiceTier string

	RequestedAt                                  time.Time
	RequestID, TraceID, SelectionID              string
	Provider, ExecutorType, Model, ResponseModel string
	AuthIndex, AuthType, ReasoningEffort         string
	TTFT, Latency                                time.Duration
	Failed                                       bool
	Detail                                       struct {
		InputTokens, OutputTokens, ReasoningTokens, TotalTokens                    int64
		CachedTokens, CacheReadTokens, CacheCreationTokens                         int64
		CacheCreation5mTokens, CacheCreation1hTokens                               *int64
		ImageInputTokens, AudioInputTokens, VideoInputTokens, FileInputTokens      *int64
		ImageOutputTokens, AudioOutputTokens, CachedImageTokens, CachedAudioTokens *int64
	}
}

func observe(s *monitor.Store, c *wire.Call, prices *pricing) {
	// 观测失败不能影响请求，也不要将解码错误或宿主内容写入日志。
	defer func() { _ = recover() }()
	if c.Method() == pluginabi.MethodUsageHandle {
		var u usage
		if c.Borrow(&u) != nil {
			return
		}
		d := u.Detail
		model := cmp.Or(u.ResponseModel, u.Model)
		read := d.CacheReadTokens
		if d.CachedTokens != 0 && read == 0 && d.CacheCreationTokens == 0 {
			// 聚合数不能区分读取和写入，避免误报零命中或按普通输入估价。
			read = -1
		}
		price, tiers, pricedAs := prices.lookup(model)
		s.Use(monitor.Usage{RequestedAt: u.RequestedAt, ID: u.RequestID, Trace: u.TraceID, Selection: u.SelectionID,
			Provider: u.Provider, Model: model, Account: u.AuthIndex, AuthType: u.AuthType,
			ServiceTier: u.ServiceTier, EffectiveServiceTier: u.EffectiveServiceTier, ResponseServiceTier: u.ResponseServiceTier,
			Effort: u.ReasoningEffort, Failed: u.Failed, TTFT: u.TTFT, Latency: u.Latency,
			Input: d.InputTokens, Output: d.OutputTokens, Total: d.TotalTokens,
			Format: tokenFormat(u.Provider, u.ExecutorType), CustomPrice: price, CloudPrices: tiers, PriceModel: pricedAs,
			Write5m: tokens(d.CacheCreation5mTokens), Write1h: tokens(d.CacheCreation1hTokens),
			NonText: hasMedia(d.ImageInputTokens, d.AudioInputTokens, d.VideoInputTokens, d.FileInputTokens,
				d.ImageOutputTokens, d.AudioOutputTokens, d.CachedImageTokens, d.CachedAudioTokens),
			Read: read, Write: d.CacheCreationTokens, Reasoning: d.ReasoningTokens})
		return
	}
	var v lifecycle
	if c.Borrow(&v) != nil {
		return
	}
	r := monitor.Request{ID: v.RequestID, Trace: v.TraceID, Requested: cmp.Or(v.RequestedModel, v.Model),
		Protocol: v.SourceFormat, Stream: v.Stream, Effort: v.Metadata.Effort, ServiceTier: v.Metadata.ServiceTier,
		Session: v.Metadata.Session, ParentSession: v.Metadata.ParentSession,
		SessionInferred: inferredSession(v.Metadata.Session, v.Metadata.LCPSession),
		ClientIP:        extractClientIP(v.Headers, v.Metadata.ClientIP, v.Metadata.ResolvedClientIP, v.Metadata.RemoteAddr)}
	switch c.Method() {
	case pluginabi.MethodRequestInterceptBefore:
		s.Before(r)
	case pluginabi.MethodRequestInterceptAfter:
		s.After(r, monitor.Selection{ID: v.Metadata.Selection, Model: v.Model, Account: v.Metadata.Account})
	case pluginabi.MethodRequestComplete:
		s.Complete(r, monitor.Completion{Status: v.Outcome, Code: v.StatusCode, Start: v.StartedAt, End: v.CompletedAt})
	}
}
