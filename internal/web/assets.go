// Package web 仅包含构建后的静态资源，不持有请求状态。
package web

import (
	"embed"
	"path"
	"sort"
)

//go:embed dist/index.html dist/icon.svg dist/assets/*
var files embed.FS

var mimeTypes = map[string]string{
	".html": "text/html; charset=utf-8",
	".js":   "text/javascript; charset=utf-8",
	".css":  "text/css; charset=utf-8",
	".svg":  "image/svg+xml; charset=utf-8",
}

// assetFiles 将公开资源名映射到嵌入路径；不直接暴露构建目录结构。
var assetFiles = map[string]string{}

func init() {
	assetFiles["open"] = "dist/index.html"
	assetFiles["icon.svg"] = "dist/icon.svg"
	entries, err := files.ReadDir("dist/assets")
	if err != nil {
		panic(err)
	}
	for _, entry := range entries {
		if entry.IsDir() || mimeTypes[path.Ext(entry.Name())] == "" {
			continue
		}
		name := "assets/" + entry.Name()
		assetFiles[name] = "dist/assets/" + entry.Name()
	}
}

// ResourcePaths 返回除入口页外需要向宿主注册的静态资源路径。
func ResourcePaths() []string {
	names := make([]string, 0, len(assetFiles)-1)
	for name := range assetFiles {
		if name != "open" {
			names = append(names, name)
		}
	}
	sort.Strings(names)
	return names
}

func Asset(name string) ([]byte, string) {
	file, ok := assetFiles[name]
	if !ok {
		return nil, ""
	}
	body, err := files.ReadFile(file)
	if err != nil {
		return nil, ""
	}
	return body, mimeTypes[path.Ext(file)]
}
