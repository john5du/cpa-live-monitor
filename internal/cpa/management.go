package cpa

import (
	"encoding/json"
	"net/http"
	"net/url"
	"strconv"

	"github.com/john5du/cpa-live-monitor"
	"github.com/john5du/cpa-live-monitor/internal/monitor"
	"github.com/john5du/cpa-live-monitor/internal/web"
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

func routes() registrationRoutes {
	return registrationRoutes{
		Routes:    []pluginapi.ManagementRoute{{Method: "GET", Path: api + "requests"}, {Method: "GET", Path: api + "detail"}},
		Resources: []pluginapi.ResourceRoute{{Path: "open", Menu: "实时请求"}, {Path: "app.js"}, {Path: "style.css"}, {Path: "icon.svg"}},
	}
}

func serve(s *monitor.Store, method, path string, q url.Values) pluginapi.ManagementResponse {
	h := http.Header{"Cache-Control": {"no-store"}, "X-Content-Type-Options": {"nosniff"}, "Referrer-Policy": {"no-referrer"}}
	res := pluginapi.ManagementResponse{StatusCode: 404, Headers: h}
	if method != "GET" {
		return res
	}
	var data any
	switch path {
	case resource + "open", resource + "style.css", resource + "app.js", resource + "icon.svg":
		body, mime := web.Asset(path[len(resource):])
		h.Set("Content-Type", mime)
		h.Set("Content-Security-Policy", "default-src 'none'; script-src 'self'; style-src 'self'; img-src 'self'; connect-src 'self'; frame-ancestors 'self'; base-uri 'none'; form-action 'none'")
		res.Body = body
		res.StatusCode = 200
		return res
	case api + "requests":
		if len(q.Get("q")) > 256 {
			res.StatusCode = 400
			return res
		}
		offset, _ := strconv.Atoi(q.Get("offset"))
		limit, _ := strconv.Atoi(q.Get("limit"))
		data = s.List(monitor.Query{Search: q.Get("q"), Status: q.Get("status"), Offset: offset, Limit: limit})
	case api + "detail":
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
