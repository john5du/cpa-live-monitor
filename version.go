// Package livemonitor 定义插件对外标识与嵌入动态库的版本。
package livemonitor

import (
	_ "embed"
	"strings"
)

const (
	ID         = "live-monitor"
	Name       = "CPA Live Monitor"
	Author     = "john5du"
	Repository = "https://github.com/john5du/cpa-live-monitor"
	Logo       = "https://raw.githubusercontent.com/john5du/cpa-live-monitor/main/docs/images/icon.svg"
)

//go:embed VERSION
var version string

func Version() string { return strings.TrimSpace(version) }
