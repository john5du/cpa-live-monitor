package web

import (
	"path"
	"regexp"
	"strings"
	"testing"
)

func TestAssetsAndReferences(t *testing.T) {
	names := map[string]bool{"open": true}
	for _, name := range ResourcePaths() {
		names[name] = true
	}
	for name := range names {
		body, mime := Asset(name)
		if len(body) == 0 || mime == "" {
			t.Fatal("静态资源为空或缺少 MIME", name)
		}
	}
	for _, bad := range []string{"", "style.css", "js/", "../go.mod", "assets.go", "index.html", "dist/index.html"} {
		if body, mime := Asset(bad); body != nil || mime != "" {
			t.Fatal("不应提供静态资源", bad)
		}
	}

	html, _ := Asset("open")
	for _, match := range regexp.MustCompile(`(?:href|src)="([^"#]+)"`).FindAllStringSubmatch(string(html), -1) {
		ref := strings.TrimPrefix(match[1], "./")
		if ref == "icon.svg" || strings.HasSuffix(ref, ".css") || strings.HasSuffix(ref, ".js") {
			if !names[ref] {
				t.Fatal("index.html 引用了未注册的资源", match[1])
			}
		}
	}
	importRE := regexp.MustCompile(`from\s+['"]\./([^'"]+)['"]`)
	for _, name := range ResourcePaths() {
		if !strings.HasSuffix(name, ".js") {
			continue
		}
		body, _ := Asset(name)
		for _, match := range importRE.FindAllStringSubmatch(string(body), -1) {
			target := path.Clean(path.Join(path.Dir(name), match[1]))
			if !names[target] {
				t.Fatal(name, "引用了未注册的模块", target)
			}
		}
	}
}
