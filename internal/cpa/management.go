package cpa

import (
	"bytes"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/john5du/cpa-live-monitor"
	"github.com/john5du/cpa-live-monitor/internal/monitor"
	"github.com/john5du/cpa-live-monitor/internal/web"
	wire "github.com/router-for-me/CLIProxyAPI/v8/sdk/pluginabi/v2"
	"github.com/router-for-me/CLIProxyAPI/v8/sdk/pluginapi"
)

const (
	resource = "/v0/resource/plugins/" + livemonitor.ID + "/"
	api      = "/v0/management/plugins/" + livemonitor.ID + "/"
)

type registrationRoutes struct {
	Routes    []pluginapi.ManagementRoute `json:"routes"`
	Resources []pluginapi.ResourceRoute   `json:"resources"`
}

func resources() []pluginapi.ResourceRoute {
	list := []pluginapi.ResourceRoute{{Path: "open", Menu: "实时请求"}}
	for _, path := range web.ResourcePaths() {
		list = append(list, pluginapi.ResourceRoute{Path: path})
	}
	return list
}

func routes() registrationRoutes {
	return registrationRoutes{
		Routes: []pluginapi.ManagementRoute{
			{Method: "POST", Path: api + "watch"},
			{Method: "PUT", Path: api + "watch"},
			{Method: "DELETE", Path: api + "watch"},
			{Method: "POST", Path: api + "prices"},
			{Method: "GET", Path: api + "settings"},
			{Method: "PUT", Path: api + "settings"},
			{Method: "GET", Path: api + "requests"},
			{Method: "DELETE", Path: api + "requests"},
			{Method: "GET", Path: api + "detail"},
		},
		Resources: resources(),
	}
}

// 页面 ID 只标识一次连接，不替代管理鉴权。解码为定长值，避免保留宿主借出的字符串。
// sessionKeyParam 只接受 Store.key 生成的 24 位小写十六进制内部键，原始会话 ID 不进入 URL。
func sessionKeyParam(v string) bool {
	if len(v) != 24 {
		return false
	}
	for i := 0; i < len(v); i++ {
		if c := v[i]; !(c >= '0' && c <= '9' || c >= 'a' && c <= 'f') {
			return false
		}
	}
	return true
}

func viewerID(q url.Values) ([16]byte, bool) {
	var id [16]byte
	raw := q.Get("viewer")
	if len(raw) != hex.EncodedLen(len(id)) {
		return id, false
	}
	_, err := hex.Decode(id[:], []byte(raw))
	return id, err == nil
}

func watch(w *monitor.Watchers, method string, q url.Values) int {
	id, ok := viewerID(q)
	if !ok {
		return http.StatusBadRequest
	}
	switch method {
	case "POST":
		if w.Watch(id, true) == nil {
			return http.StatusTooManyRequests
		}
	case "PUT":
		if w.Watch(id, false) == nil {
			return http.StatusGone
		}
	case "DELETE":
		w.Leave(id)
	default:
		return http.StatusNotFound
	}
	return http.StatusNoContent
}

type pageResponse struct {
	monitor.Page
	Accounts *map[string]*accountInfo `json:"accounts,omitempty"`
	Hosts    map[string]string        `json:"hosts,omitempty"`
}

type settingsResponse struct {
	PriceAliases     map[string]string `json:"price_aliases"`
	CloudModels      []string          `json:"cloud_models,omitempty"`
	MigrationPending bool              `json:"migration_pending,omitempty"`
}

func settingsPayload(prices *pricing) []byte {
	state := prices.snapshot()
	body, _ := json.Marshal(settingsResponse{
		PriceAliases:     state.aliases,
		CloudModels:      state.cloudModels(),
		MigrationPending: state.migrationPending,
	})
	return body
}

func serve(w *monitor.Watchers, prices *pricing, hosts *hostResolver, host wire.HostClient, method, path string, q url.Values, body []byte) pluginapi.ManagementResponse {
	h := http.Header{"Cache-Control": {"no-store"}, "X-Content-Type-Options": {"nosniff"}, "Referrer-Policy": {"no-referrer"}}
	res := pluginapi.ManagementResponse{StatusCode: 404, Headers: h}
	if path == api+"watch" {
		res.StatusCode = watch(w, method, q)
		if method == "DELETE" && res.StatusCode == http.StatusNoContent && w.Current() == nil {
			hosts.Clear()
		}
		return res
	}
	if method == "DELETE" && path == api+"requests" {
		id, ok := viewerID(q)
		switch {
		case !ok:
			res.StatusCode = http.StatusBadRequest
		case !w.Clear(id):
			res.StatusCode = http.StatusGone
		default:
			hosts.Clear()
			res.StatusCode = http.StatusNoContent
		}
		return res
	}
	if method == "POST" && path == api+"prices" {
		count, status := prices.refresh()
		res.StatusCode = status
		if status == http.StatusOK {
			h.Set("Content-Type", "application/json; charset=utf-8")
			res.Body, _ = json.Marshal(map[string]int{"models": count})
		}
		return res
	}
	if path == api+"settings" {
		h.Set("Content-Type", "application/json; charset=utf-8")
		switch method {
		case "GET":
			res.Body = settingsPayload(prices)
			res.StatusCode = 200
		case "PUT":
			if len(body) > maxSettingsBytes {
				res.StatusCode = http.StatusRequestEntityTooLarge
				return res
			}
			var req struct {
				PriceAliases map[string]string `json:"price_aliases"`
			}
			dec := json.NewDecoder(bytes.NewReader(body))
			dec.DisallowUnknownFields()
			if dec.Decode(&req) != nil || req.PriceAliases == nil || dec.Decode(&struct{}{}) != io.EOF {
				res.StatusCode = http.StatusBadRequest
				return res
			}
			if err := prices.saveAliases(req.PriceAliases); err != nil {
				if errors.Is(err, errInvalidSettings) {
					res.StatusCode = http.StatusBadRequest
				} else {
					res.StatusCode = http.StatusInternalServerError
				}
				return res
			}
			res.Body = settingsPayload(prices)
			res.StatusCode = 200
		default:
			res.StatusCode = http.StatusNotFound
		}
		return res
	}
	if method != "GET" {
		return res
	}
	if strings.HasPrefix(path, resource) {
		if body, mime := web.Asset(path[len(resource):]); body != nil {
			h.Set("Content-Type", mime)
			h.Set("Content-Security-Policy", "default-src 'none'; script-src 'self'; style-src 'self'; img-src 'self'; connect-src 'self'; frame-ancestors 'self'; base-uri 'none'; form-action 'none'")
			res.Body = body
			res.StatusCode = 200
			return res
		}
	}
	var data any
	switch path {
	case api + "requests":
		if len(q.Get("q")) > 256 {
			res.StatusCode = 400
			return res
		}
		sessionKey := q.Get("session_key")
		if sessionKey != "" && !sessionKeyParam(sessionKey) {
			res.StatusCode = 400
			return res
		}
		// 不带页面 ID 的管理查询只读，不会启动或延长监听。
		var s *monitor.Store
		if q.Has("viewer") {
			id, ok := viewerID(q)
			if !ok {
				res.StatusCode = 400
				return res
			}
			s = w.Watch(id, false)
			if s == nil {
				res.StatusCode = http.StatusGone
				return res
			}
		} else if s = w.Current(); s == nil {
			data = monitor.Page{ServerTime: time.Now().UnixMilli(), Items: []monitor.Row{}}
			break
		}
		offset, _ := strconv.Atoi(q.Get("offset"))
		limit, _ := strconv.Atoi(q.Get("limit"))
		page := s.List(monitor.Query{Search: q.Get("q"), Status: q.Get("status"), SessionKey: sessionKey, Offset: offset, Limit: limit})
		data = page
		if q.Has("viewer") {
			resp := pageResponse{
				Page:  page,
				Hosts: hosts.Resolve(s.ClientIPs(page.Items, q.Get("detail"))),
			}
			if q.Get("accounts") == "1" {
				accts := lookupAccounts(host, s.AccountIndexes(page.Items, q.Get("detail")))
				resp.Accounts = &accts
			}
			data = resp
		}
	case api + "detail":
		s := w.Current()
		if s == nil {
			return res
		}
		d, ok := s.Detail(q.Get("id"))
		if !ok {
			return res
		}
		data = d
	default:
		return res
	}
	h.Set("Content-Type", "application/json; charset=utf-8")
	res.Body, _ = json.Marshal(data)
	res.StatusCode = 200
	return res
}
