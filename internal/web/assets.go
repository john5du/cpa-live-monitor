// Package web 仅包含静态资源，不持有请求状态。
package web

import (
	"embed"
	"path"
	"sort"
)

//go:embed index.html app.js icon.svg
//go:embed js/*.js css/*.css
var files embed.FS

var mimeTypes = map[string]string{
	".html": "text/html; charset=utf-8",
	".js":   "text/javascript; charset=utf-8",
	".css":  "text/css; charset=utf-8",
	".svg":  "image/svg+xml; charset=utf-8",
}

var assetNames = map[string]bool{}

func init() {
	assetNames["open"] = true
	entries, err := files.ReadDir(".")
	if err != nil {
		panic(err)
	}
	for _, entry := range entries {
		if !entry.IsDir() {
			if entry.Name() != "index.html" && mimeTypes[path.Ext(entry.Name())] != "" {
				assetNames[entry.Name()] = true
			}
			continue
		}
		children, err := files.ReadDir(entry.Name())
		if err != nil {
			panic(err)
		}
		for _, child := range children {
			if !child.IsDir() {
				assetNames[path.Join(entry.Name(), child.Name())] = true
			}
		}
	}
}

// ResourcePaths 返回除入口页外需要向宿主注册的静态资源路径。
func ResourcePaths() []string {
	names := make([]string, 0, len(assetNames))
	for name := range assetNames {
		if name != "open" {
			names = append(names, name)
		}
	}
	sort.Strings(names)
	return names
}

func Asset(name string) ([]byte, string) {
	if !assetNames[name] {
		return nil, ""
	}
	file := name
	if file == "open" {
		file = "index.html"
	}
	body, err := files.ReadFile(file)
	if err != nil {
		return nil, ""
	}
	return body, mimeTypes[path.Ext(file)]
}
