// Package cpa 从 CPA 同步借用帧中提取白名单字段。
package cpa

import (
	"cmp"
	"net/url"
	"time"

	"github.com/john5du/cpa-live-monitor"
	"github.com/john5du/cpa-live-monitor/internal/monitor"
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
	return func(c *wire.Call) (*wire.Result, error) {
		var out any
		switch c.Method() {
		case pluginabi.MethodPluginRegister, pluginabi.MethodPluginReconfigure:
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
			return nil, nil
		case pluginabi.MethodManagementRegister:
			out = routes()
		case pluginabi.MethodManagementHandle:
			var req struct {
				Method, Path string
				Query        url.Values
			}
			if c.Borrow(&req) != nil {
				return nil, wire.ErrInvalid
			}
			out = serve(w, c.HostClient(), req.Method, req.Path, req.Query)
		case pluginabi.MethodRequestInterceptBefore, pluginabi.MethodRequestInterceptAfter, pluginabi.MethodRequestComplete, pluginabi.MethodUsageHandle:
			if s := w.Current(); s != nil {
				observe(s, c)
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
	Outcome                                                 string
	StatusCode                                              int
	StartedAt, CompletedAt                                  time.Time
	Metadata                                                struct {
		Selection string `json:"selection_id"`
		Account   string `json:"selected_auth_index"`
		Effort    string `json:"reasoning_effort"`
	}
}

type usage struct {
	RequestedAt                          time.Time
	RequestID, TraceID, SelectionID      string
	Provider, Model, ResponseModel       string
	AuthIndex, AuthType, ReasoningEffort string
	TTFT, Latency                        time.Duration
	Failed                               bool
	Detail                               struct{ InputTokens, OutputTokens, ReasoningTokens, CacheReadTokens, CacheCreationTokens int64 }
}

func observe(s *monitor.Store, c *wire.Call) {
	// 观测失败不能影响请求，也不要将解码错误或宿主内容写入日志。
	defer func() { _ = recover() }()
	if c.Method() == pluginabi.MethodUsageHandle {
		var u usage
		if c.Borrow(&u) != nil {
			return
		}
		d := u.Detail
		s.Use(monitor.Usage{RequestedAt: u.RequestedAt, ID: u.RequestID, Trace: u.TraceID, Selection: u.SelectionID,
			Provider: u.Provider, Model: cmp.Or(u.ResponseModel, u.Model), Account: u.AuthIndex, AuthType: u.AuthType,
			Effort: u.ReasoningEffort, Failed: u.Failed, TTFT: u.TTFT, Latency: u.Latency,
			Input: d.InputTokens, Output: d.OutputTokens,
			Read: d.CacheReadTokens, Write: d.CacheCreationTokens, Reasoning: d.ReasoningTokens})
		return
	}
	var v lifecycle
	if c.Borrow(&v) != nil {
		return
	}
	r := monitor.Request{ID: v.RequestID, Trace: v.TraceID, Requested: cmp.Or(v.RequestedModel, v.Model),
		Protocol: v.SourceFormat, Stream: v.Stream, Effort: v.Metadata.Effort}
	switch c.Method() {
	case pluginabi.MethodRequestInterceptBefore:
		s.Before(r)
	case pluginabi.MethodRequestInterceptAfter:
		s.After(r, monitor.Selection{ID: v.Metadata.Selection, Model: v.Model, Account: v.Metadata.Account})
	case pluginabi.MethodRequestComplete:
		s.Complete(r, monitor.Completion{Status: v.Outcome, Code: v.StatusCode, Start: v.StartedAt, End: v.CompletedAt})
	}
}
