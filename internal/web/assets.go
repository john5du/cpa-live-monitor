// Package web 仅包含静态资源，不持有请求状态。
package web

import _ "embed"

//go:embed index.html
var html []byte

//go:embed app.js
var script []byte

//go:embed style.css
var css []byte

//go:embed icon.svg
var icon []byte

func Asset(name string) ([]byte, string) {
	switch name {
	case "open":
		return html, "text/html; charset=utf-8"
	case "app.js":
		return script, "text/javascript; charset=utf-8"
	case "style.css":
		return css, "text/css; charset=utf-8"
	case "icon.svg":
		return icon, "image/svg+xml; charset=utf-8"
	}
	return nil, ""
}
