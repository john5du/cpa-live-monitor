package livemonitor

import (
	"bytes"
	"encoding/json"
	"os"
	"regexp"
	"strings"
	"testing"
)

func TestReleaseVersion(t *testing.T) {
	v := Version()
	if !regexp.MustCompile(`^(0|[1-9][0-9]*)(\.(0|[1-9][0-9]*)){2}$`).MatchString(v) || version != v+"\n" {
		t.Fatalf("VERSION 应为单行 X.Y.Z，实际为 %q", version)
	}
	tag := "v" + v
	if supplied := os.Getenv("RELEASE_TAG"); supplied != "" && supplied != tag {
		t.Fatalf("标签 %q 与 VERSION 不一致，应为 %s", supplied, tag)
	}
	notes, err := os.ReadFile(".github/release-notes/" + tag + ".md")
	if err != nil {
		t.Fatal(err)
	}
	title, body, _ := strings.Cut(string(notes), "\n")
	if title != "# "+tag || strings.TrimSpace(body) == "" {
		t.Fatalf("缺少 %s 的发布标题或说明", tag)
	}
}

func TestRegistry(t *testing.T) {
	data, err := os.ReadFile("registry.json")
	if err != nil {
		t.Fatal(err)
	}
	var registry struct {
		Schema  int `json:"schema_version"`
		Plugins []struct {
			ID, Name, Description, Author, Repository, Logo, License string
			Install                                                  struct{ Type string }
		}
	}
	if err := json.Unmarshal(data, &registry); err != nil {
		t.Fatal(err)
	}
	if registry.Schema != 1 || len(registry.Plugins) != 1 {
		t.Fatal("registry.json 应仅声明一个 schema 1 插件")
	}
	p := registry.Plugins[0]
	if p.ID != ID || p.Name != Name || p.Author != Author || p.Repository != Repository || p.Logo != Logo ||
		strings.TrimSpace(p.Description) == "" || p.License != "MIT" || p.Install.Type != "github-release" {
		t.Fatalf("registry.json 与插件元数据不符: %+v", p)
	}
}

func TestIconAssets(t *testing.T) {
	docSVG, err := os.ReadFile("docs/images/icon.svg")
	if err != nil {
		t.Fatal(err)
	}
	webSVG, err := os.ReadFile("frontend/public/icon.svg")
	if err != nil {
		t.Fatal(err)
	}
	if len(docSVG) == 0 || !bytes.Contains(docSVG, []byte("<svg")) || !bytes.Equal(docSVG, webSVG) {
		t.Fatal("docs/images/icon.svg 与 frontend/public/icon.svg 应非空、包含 <svg 且字节一致")
	}
	png, err := os.ReadFile("docs/images/icon.png")
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.HasPrefix(png, []byte("\x89PNG\r\n\x1a\n")) {
		t.Fatal("docs/images/icon.png 不是有效的 PNG 文件")
	}
}
