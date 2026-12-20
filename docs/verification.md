# 本地验证与回退

## 已验证（2026-12-18）

- `go mod download -json github.com/router-for-me/CLIProxyAPI/v8@v8.1.31` 的 Origin 为 `4bcc50d0f164888104a1b64a79bb95dd3a459965`。宿主从这个模块的 `cmd/server` 原样构建。插件仅导入公共 `pluginapi`、`pluginabi`、`pluginabi/v2` 及 `native`；导出 `cliproxy_plugin_init_v2`，RPC schema 16。
- Go 1.27.5，macOS arm64 原生和 Linux amd64 虚拟机（QEMU TCG，Debian 12 用户空间，Linux 6.1，禁用外部网卡）均由 CPA 实际加载。Linux 宿主及插件用 Zig 0.14.1 的 `cc -target x86_64-linux-gnu.2.28` 交叉构建。测试全用临时配置、回环地址和合成数据。
- 两端均通过 `integration/host_test.go`：公开页面 200，匿名请求列表/详情 401，认证后列表 200，资源目录同名数据路径 404；并发挂起、取消、失败重试、最终失败、Responses SSE、WebSocket 两轮均符合断言。对照启用和禁用插件时的 1 MiB 正文、普通响应与 SSE 完成事件。临时副本禁用、重新启用、再次禁用、删除卸载后验证路由可用性。
- `make check`、`go vet -tags integration ./integration`、`go mod verify` 通过。ABI 帧测试覆盖无修改返回、解码异常、敏感字段隔离、可唯一关联的用量。领域测试覆盖共用追踪信息、乱序、冲突、取消、快照隔离、超时和容量限制。
- `make package` 生成 `live-monitor_0.1.0_linux_amd64.zip`，内外 SHA-256 校验通过；同一动态库重复打包的摘要一致。从 ZIP 提取的 `.so` 与构建产物逐字节相同，已在上述 Linux 虚拟机通过宿主测试。错误标签 `v0.1.1` 被版本检查拒绝。`actionlint` 已通过；本地验证不涵盖 GitHub Actions 运行和商店下载。
- 本地 Chrome 验证了深浅主题、窄屏、认证、挂起请求耗时增长、选中行完成后保持详情、暂停与恢复、隐藏与恢复、快速切换筛选、网络错误保留快照、401 清空和合成 HTML 不执行。预览图中含用量的示例为浏览器合成数据，不代表默认调度能提供这些字段。

## 回调实测与支持边界

本地 OpenAI 兼容模拟上游，默认调度，开启用量统计。仅检查必要字段是否存在，不保存回调内容。

| 路径 | 观测结果 |
| --- | --- |
| Chat Completions | `before → after → complete`。挂起时可见，5 秒后同一行成功；`StartedAt`、`CompletedAt`、`StatusCode` 由终态提供。 |
| Responses SSE | `Stream=true`，`SourceFormat=openai-response`。只观察执行，不订阅流块；一次执行一行。 |
| 客户端取消 | `complete.Outcome=canceled`，无状态码；晚到用量不改变结果。 |
| 首次 503 后切换账号成功 | 一行、两次 `after` 选择、一个成功终态。无法唯一关联时不展示中间 HTTP 码，也不将选择次数当成重试次数。 |
| 同一 Responses WebSocket 连续两次 `response.create` | 两条独立生命周期，均结束。未覆盖所有供应商的直通或长连接模式。 |
| Usage | 普通和流式路径均可能收到独立的 `usage.handle`；实测既有早于终态也有晚于终态的情形。默认路径 `after.Metadata.selected_auth_index` 存在，但 `after.Metadata.selection_id` 和 `UsageRecord.SelectionID` 缺失。 |

列表模型优先显示可关联的 `ResponseModel`，否则显示最近观察到的选中模型，不是对上游实际服务模型的证明。账号是对选中索引做实例级随机密钥 HMAC 后的短标识。没有选择 ID 时，**不按 TraceID、模型、账号或时间推算**供应商、TTFT、Token。全零 `Detail` 与未上报不可区分，按缺失处理；有计数的报告中保留显式的零。仅在唯一匹配时展示相应尝试的用量，不累加重试或缓存。

管理面板参考 `Cli-Proxy-API-Management-Center` 的 `dab0272`，`PluginResourcePage` 用 iframe 打开资源，未提供共享管理凭据的接口。页面要求同源嵌入及 HTTPS（本机回环除外），不读面板私有存储。不要把凭据、邮箱或原始请求粘贴到搜索框，搜索词属于管理 GET 查询参数。

未验证其他 CPA 版本、musl、生产负载、第三方调度器实际提供选择 ID 的路径或真实管理面板整站联调。认证前被拦截或不经过宿主生命周期的流量不保证可见。未修改线上实例。

## 记住密钥（2026-12-20）

本地 Chrome 使用独立的临时浏览器配置，拦截页面和管理请求，只用合成数据。默认不保存；勾选并验证成功后，刷新、重载模拟面板 iframe、关闭并以同一配置重开 Chrome 均能自动连接。已验证主动锁定、跨页面清除、401/403 清除、断网重试和写入受限时退回当前页面连接。未在真实面板或线上环境验证。

## 复现

在原生 Linux amd64 上可按[开发环境要求](development.md)运行 `make check` 和 `make integration-linux-amd64`，直接测试 ZIP 中的动态库。若只需验证单个 `.so`，可分步执行：

```sh
make check
make linux-amd64
(cd dist && shasum -a 256 -c live-monitor.so.sha256)
root="$PWD"
sdk=$(go list -m -f '{{.Dir}}' github.com/router-for-me/CLIProxyAPI/v8)
(cd "$sdk" && CGO_ENABLED=1 go build -trimpath -o "$root/dist/cpa-test" ./cmd/server)
CPA_BIN="$root/dist/cpa-test" CPA_PLUGIN="$root/dist/live-monitor.so" make integration
```

跨平台构建时可给 `make linux-amd64` 设置 `CC` 为目标工具链，例如调用上述 Zig 命令的包装脚本。macOS 原生测试将插件构建命令改为 `go build -buildmode=c-shared -o dist/live-monitor.dylib ./cmd/live-monitor`，同步替换 `CPA_PLUGIN` 后缀。宿主和插件必须同平台；集成测试自行创建并清理隔离实例，不接收外部管理地址。

浏览器回归：用全新 Playwright CLI 会话打开本地回环测试实例的 `/v0/resource/plugins/live-monitor/open`，运行 `playwright-cli run-code "$(cat integration/browser.js)"` 检查认证、记住密钥及列表交互。另用 `playwright-cli run-code "$(cat integration/embedded.js)"` 检查模拟面板布局、重新进入和跨页面锁定。两个脚本均拦截管理请求并返回合成数据。不要在已登录的管理会话中运行。

## 回退（仅供获授权后的操作参考）

先在管理面板禁用 `live-monitor`，确认资源和认证数据路由均已移除、正常模型请求不受影响。再按需卸载插件或恢复备份的匹配版本及配置。若宿主拒绝卸载，先保留禁用状态，另行安排维护窗口；不要覆盖已加载的动态库。实例内存历史不持久化，不涉及 Keeper 数据回滚。
