// Package main 只提供 CPA 原生 ABI v2，不启动独立服务。
package main

/*
#include <stdint.h>
*/
import "C"
import (
	"time"
	"unsafe"

	"github.com/john5du/cpa-live-monitor/internal/cpa"
	"github.com/john5du/cpa-live-monitor/internal/monitor"
	"github.com/router-for-me/CLIProxyAPI/v8/sdk/pluginabi/v2/native"
)

//export cliproxy_plugin_init_v2
func cliproxy_plugin_init_v2(host, plugin unsafe.Pointer) C.int32_t {
	watchers := monitor.NewWatchers(time.Now)
	return C.int32_t(native.Init(host, plugin, cpa.Handler(watchers), watchers.Close))
}
func main() {}
