<div align="center">

<img src="docs/images/icon.svg" alt="CPA Live Monitor 图标" width="76" height="76">

# CPA Live Monitor

**在 [CLIProxyAPI](https://github.com/router-for-me/CLIProxyAPI) 管理面板中查看实时请求日志**

`原生 ABI v2` · `Linux amd64 / glibc` · [MIT](LICENSE)

[安装与配置](#安装与配置) · [使用说明](#使用说明) · [Docker](docs/install.md#docker-compose) · [常见问题](#常见问题) · [开发与发布](docs/development.md)

</div>

<picture>
  <source media="(prefers-color-scheme: dark)" srcset="docs/images/preview-dark.png">
  <img alt="实时请求列表：进行中请求置顶，已结束请求显示状态、耗时和可用的用量" src="docs/images/preview-light.png">
</picture>

[浅色](docs/images/preview-light.png) · [深色](docs/images/preview-dark.png) · [请求详情](docs/images/preview-detail.png) · [移动端](docs/images/preview-mobile.png)　截图使用合成数据，实际字段取决于宿主回调。

## 功能概览

- **按需记录**：首个页面认证连接后才开始记录。多个页面共享同一份日志，最后一个页面离开后停止记录并清空。
- **跟踪单次请求**：进行中置顶并实时计时。请求成功、失败或取消后，原行更新；流式输出不会逐块新增记录。
- **排查模型与账号选择**：点击行查看请求模型、可观测的选中模型、账号和尝试时间线。只显示能可靠关联的首 Token 延迟（TTFT）与用量。
- **查看缓存与成本**：列表显示输入 Token 的缓存命中率和预估美元成本，详情按普通输入、缓存读取、缓存写入、输出拆分费用。
- **只读观察**：不改写请求或响应，不接管调度，不记录对话正文。页面随动态库加载，不新增 HTTP 端口，不依赖 Keeper 或外部数据库。

交互参考 [Claude Code Hub 的请求日志页](https://github.com/ding113/claude-code-hub/tree/7fa05d2491a71da85752384ae2403481135e479a/src/app/%5Blocale%5D/dashboard/logs)，独立实现。仅用于实时排查，不做统计大屏、账单结算或长期审计。

## 安装与配置

发布包面向 **Linux x86-64 / glibc**，需使用支持原生 ABI v2 动态库插件的 CPA 构建。插件 ID、动态库基础名和配置键均为 **`live-monitor`**。

1. [从源码构建](#本地构建)，或在有正式版本时从 [Releases](https://github.com/john5du/cpa-live-monitor/releases) 获取对应 ZIP 和 `checksums.txt`。先[校验 SHA-256](docs/install.md#1-获取并校验)。`registry.json` 是插件清单，不代表已上架插件商店。
2. 将 `live-monitor.so` 放到 CPA 已配置的插件目录根部，例如 `plugins/live-monitor.so`。升级时不要覆盖已加载的动态库。
3. 将以下内容**合并**到 CPA 配置，保留原有目录和其他插件。按原方式启动或在维护窗口重启 CPA。

```yaml
plugins:
  enabled: true
  dir: ./plugins
  configs:
    live-monitor:
      enabled: true
```

容器部署、升级和回退见[完整安装说明](docs/install.md)。插件在 CPA 进程内运行，只加载可信来源的文件。

## 使用说明

打开管理面板的 **实时请求**，或访问 CPA 同源路径 `/v0/resource/plugins/live-monitor/open`。通过 HTTPS 或本机回环地址打开，输入 **CPA 管理密钥**，不是模型 API Key。默认仅在当前页面使用密钥。

点击输入框右侧的**书签图标**可记住管理密钥。图标实心表示已开启，点击「进入」并验证成功后才会保存。下次在同一浏览器、同一站点打开插件时会自动连接，包括重启浏览器后。点击右上角的锁可忘记密钥；管理接口返回 401 或 403 时也会清除。

> 仅在可信的私人设备上勾选。密钥以明文保存在浏览器的 `localStorage`，同源脚本可读取。**退出 CPA 面板不会清除插件保存的密钥**，使用同一浏览器配置的人仍可直接打开插件查看日志。

默认每秒刷新一次。暂停刷新或切到后台时，页面仍通过心跳保持监听。可按状态筛选，按模型、供应商、CPA 账号索引或访问 IP 搜索。搜索词会进入管理请求的 URL，请勿输入密钥、邮箱或原始报文。

**访问 IP**：在请求回调中优先提取 `X-Forwarded-For` 的首个有效 IP，其次依次回退到 `Forwarded`、`X-Real-IP`、`CF-Connecting-IP`、`True-Client-IP`；若 CPA 宿主未透传直连对端地址且请求未经过带转发头的反向代理，则显示 `—`。对于私网（RFC 1918 / IPv6 ULA）、链路本地和 CGNAT（`100.64.0.0/10`）地址，仅在页面查看时通过系统 `/etc/hosts` 和 DNS PTR 反查主机名，不发送 mDNS 组播包。

**供应商 / 账号**：有数据时显示供应商和认证方式，第二行优先显示完整邮箱，其次是备注、标签或可用的认证文件名，最后回退到 CPA 原始账号索引。点击行可查看索引、当前账号状态和优先级，时间线会列出每次选择的账号。目录信息反映查询时的状态，不是请求发生时的快照。

> 账号信息不打码，分享截图前请检查。邮箱和备注只供已认证页面显示，不写入插件的请求记录。页面不会展示 API Key 或令牌。

### 缓存率和预估成本

**缓存率**是缓存读取 Token 占总输入 Token 的比例，不是命中请求的比例。列表中的「输入」保留上游原值：OpenAI / Codex 和 Gemini 的输入已含缓存；Claude 的总输入还需加上缓存读取和写入。例如 Claude 上报输入 2,000、读取 4,000、写入 1,000，缓存率为 `4,000 ÷ 7,000 ≈ 57.1%`。

**预估成本**优先按用量事件中的响应模型匹配，没有响应模型时用执行模型，不按请求别名猜价。单价优先级为[自定义单价](docs/install.md#自定义单价可选) → 手动下载的价表 → [内置价表](internal/monitor/pricing.go)。详情注明价格来源。按文本 Token 折算美元，OAuth 订阅账号也一样，**不代表实际扣费**。不含工具调用、缓存存储、特殊服务档位差价或折扣。

**更新价格**：点击「暂停」旁的「更新价格」，插件才会从 [Models.dev](https://models.dev/) 下载公开价表，不发送模型名、请求数据或管理密钥。启动、定时刷新和「刷新」按钮都不会触发下载。新价表由当前插件实例的所有页面共享，只用于后续用量，更新失败保留旧价表。下载的价格仅存内存，插件重载或 CPA 重启后需重新点击。

列表和详情概览只显示最后一次尝试，重试不累加；各次尝试可在时间线中查看。总输入为零、口径不明、用量冲突时不显示估算。模型无价格、已识别为非纯文本或无法确定缓存写入费用时，成本显示 `—`，仍可显示有效的缓存率。

## 常见问题

**为什么 Token、TTFT 或供应商显示 `—`？**

`—` 表示缺少可靠数据，不等于 `0`。插件优先按 `selection_id` 匹配用量。缺少该标识时，只有 `TraceID` 对应单条请求、且该账号在该请求中只被选中过一次，才会尝试关联，并在详情中注明。多轮请求共用 `TraceID`、同一账号重复尝试或没有用量上报时，插件不会按时间或模型猜测。

**能打开页面，为什么看不到日志？**

公开路由只返回静态页面，列表和详情需要单独通过管理鉴权。认证成功后仍为空时，检查是否有新请求进入 CPA 模型执行链；在此前被拒绝的请求不保证可见。

**新页面能看到哪些记录？**

只显示本轮监听开始后进入的请求，不补录之前已在执行的请求。同一插件实例的其他页面加入时，可以看到本轮已有的记录。日志只保存在内存，最多保留 2,000 条已结束记录。

关闭页面或锁定时，页面会通知插件退出监听。最后一个页面退出或插件实例销毁后，记录清空。若浏览器崩溃、断网或关闭通知未送达，页面在最后一次续期 **90 秒后**过期。后台页面被系统长时间冻结也可能过期，恢复后会重新连接。

## 本地构建

原生 Linux amd64 需要 Go 1.26.10+、CGO、C 编译器、Make 和 `shasum`。打包另需 Bash、`zip` 和 `unzip`。

```sh
make check         # 格式、依赖、静态检查、测试和竞态检测
make linux-amd64   # dist/live-monitor.so 和对应的 SHA-256
make package       # 发布用 ZIP、ZIP.sha256 和 checksums.txt
```

要验证 CPA 能否实际加载发布包中的动态库，请在原生 Linux amd64 上运行 `make integration-linux-amd64`。浏览器回归和发布步骤见[开发与发布](docs/development.md)。

## 许可证

本项目采用 [MIT 许可证](LICENSE)。发布包中的 `licenses/` 目录包含 Go 工具链和所链接依赖的许可文件。
