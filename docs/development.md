# 开发与发布

先读[开发约定](../AGENTS.md)。只在本地临时实例中使用合成数据，不连接现有 CPA 服务，不提交真实配置、请求、凭据或构建产物。

## CPA 适配

实现或更新适配时，先核对 [CPA 最新稳定版](https://github.com/router-for-me/CLIProxyAPI/releases/latest)，使用同一版本的公共 SDK 和测试宿主。升级时同步更新 [go.mod](../go.mod) 和 [go.sum](../go.sum)，再运行本地检查和宿主集成测试。依赖版本用于复现构建，不是用户安装 CPA 的版本要求。

- [插件入口](../cmd/live-monitor/)与[回调处理](../internal/cpa/plugin.go)：用 CGO 导出原生 ABI v2。拦截回调只提取允许字段，不保留宿主借出的内存。即使观测失败也原样放行请求。
- [按需监听](../internal/monitor/watch.go)：每个页面用独立随机 ID 加入，最多同时保留 256 个页面。列表轮询续期，暂停或隐藏时每 15 秒发心跳，90 秒未续期视为离开。最后一个页面退出或过期时释放整份记录，包括待关联用量和去重索引。无人观看时回调跳过帧解析。
- [请求状态](../internal/monitor/store.go)：仅用开始回调建行，按生命周期 `RequestID` 合并账号选择和结束事件，最终状态以 `request.complete` 为准。用量事件的 `RequestID` 只用于去重，不能用来定位请求。
- [会话提取](../internal/cpa/session.go)只读 `After` 回调的 `Metadata`，取 `canonical_session_id` 和 `parent_session_id`，避免将 `Before` 的原始头值与规范化 ID 混用。以 `lcp:`、`ctx:`、`derived:`、`msg:` 开头或等于 `lcp_affinity_session_id` 的 ID 标为推断（`inferred`）。其余按客户端提供的标识处理，包括 `pck:` 和 `user:`，稳定性取决于客户端。
- [会话存储](../internal/monitor/session.go)只接受以字母或数字开头、最长 256 字节的 ID，其余字符限字母、数字和 `-._:#`。单独排除凭据特征，避免误拦 64 位哈希。每个请求只写入首次有效的会话信息。原始 ID 只出现在详情响应中。
- [会话筛选](../internal/cpa/management.go)使用当前记录库生成的 HMAC 键。`requests` 的 `session_key` 可与 `status`、`q` 叠加，非空时须为 24 位小写十六进制，否则返回 400。换库后旧键失效。页面收到 410 重新加入或退出登录时清除会话筛选，手动清空记录后保留筛选，用户可单独清除或重置全部条件。
- [会话汇总](../internal/monitor/query.go)统计本轮保留的同会话请求数、进行中请求数、不同账号数、Token 用量和成本。各项用量和成本只累加有效值，整项缺失时返回 `null`。`detail.session.items` 最多返回最近 200 条，按接收顺序排列。截断时保留原序号 `seq`，并设置 `truncated: true`。打开详情后，`AccountIndexes` 会补查同会话的账号索引，已有 64 个索引时停止补查。
- [用量关联](../internal/monitor/store.go)：优先匹配 `selection_id`。缺失时，仅在 `TraceID` 唯一指向一条请求、账号选择唯一且记录未截断时尝试关联，标记 `inferred: true`。发现冲突就撤销相应关联，不按模型或时间猜配。
- [Fast 标记](../frontend/src/components/FastBadge.svelte)读取生命周期元数据 `service_tier`，缺失时由关联用量的 `ServiceTier` 补充。只保留白名单档位，`fast` 和 `priority` 统一为 `priority`。最后一次尝试有可关联的 `EffectiveServiceTier` 时，按该转发档位显示标记。`ResponseServiceTier` 仅供详情对照。无需读取正文，不按模型名、思考强度或生成速度推断。
- [管理路由](../internal/cpa/management.go)与[页面](../internal/web/)：公开的 `Resources` 只提供静态资源，只有 `open` 设置 `Menu`。`watch`（POST 加入、PUT 续期、DELETE 离开）、`requests`（GET 列表、DELETE 清空）、`detail` 和 `POST prices` 都走管理鉴权，不设置 `Menu`。不带页面 ID 的列表与详情查询只返回[请求快照](../internal/monitor/query.go)，不会开启或延长监听。
- [手动清空](../internal/monitor/watch.go)使用 `DELETE requests?viewer=页面ID`，缺少或无效的 ID 返回 400，未加入或已过期返回 410。成功返回 204，原子切换所有页面共享的记录库，重置待关联用量、索引和丢弃计数，并清空主机名缓存。保留各页面的到期时间，不中断在途请求。页面保留筛选和暂停状态，回到第一页。
- [前端](../frontend/)：使用 Svelte 5 + Vite，源码在 `frontend/src`，构建产物输出到被忽略的 `internal/web/dist`，由 Go `//go:embed` 嵌入后经[静态资源表](../internal/web/assets.go)逐文件注册给宿主。`make frontend` 重新安装依赖并构建。`make check` 和两个架构的构建目标都会先构建前端，直接在干净工作区运行 `go test ./...` 前需先执行 `make frontend`。构建产物不入库，CI 从源码构建，发布时先同步版本再构建。
- [账号展示](../internal/cpa/accounts.go)：保留 CPA 的 16 位十六进制 `auth_index`，其他值只用于内部关联。仅有有效 `viewer` 的列表查询指定 `accounts=1` 时调用 `host.auth.list`，只返回当前页和打开详情中选过的账号信息。页面在内存中缓存目录，通常每 30 秒更新，缺少新索引时提前查询。邮箱、备注不写回请求记录，目录不可用时仍可查看索引。
- [访问 IP 与局域网主机名](../internal/cpa/ip.go)：`observe` 仅从入站请求头按 `X-Forwarded-For` → `Forwarded` → `X-Real-IP` → `CF-Connecting-IP` → `True-Client-IP` 顺序提取并校验规范化 IP，同时兼容读取宿主未来可能透传的 `Metadata` IP 字段；当前 CPA 插件 ABI 未向插件传递直连 TCP `RemoteAddr`，因此无转发头时为空。请求路径零 I/O。[主机名反查](../internal/cpa/hosts.go)仅在带有效 `viewer` 的列表查询时对当前页与已打开详情中的私网/链路本地/CGNAT IP 使用纯 Go `net.Resolver{PreferGo: true}` 查 `/etc/hosts` 与 DNS PTR（不发 mDNS），结果带 TTL 与并发上限缓存在内存中，最后页面离开或插件静默时清空。

## 界面设计约定

后续界面调整或重构须保持以下布局原则，避免破坏列表扫描密度与交互预期：

- [界面语言](../frontend/src/lib/i18n.svelte.js)在同源嵌入时跟随父页 `<html lang>`，不重复显示语言菜单。独立打开或无法读取父页语言时，依次使用插件手动选择、[面板偏好](https://github.com/router-for-me/Cli-Proxy-API-Management-Center/blob/main/src/utils/language.ts)和浏览器首选语言。只读面板的 `cli-proxy-language`，手动选择写入 `cpa-live-monitor.language`，恢复跟随时删除该项。存储不可用时仍可在当前页面切换。
- 界面消息放在[中英文词表](../frontend/src/lib/locales/)，异步提示保留消息键与参数，渲染时翻译。请求状态、筛选值和模型名等接口数据保持原样。宿主侧栏直接显示插件注册的固定菜单名「实时请求」。
- **右侧弹出详情抽屉**：所有视口宽度（包括宽屏桌面与窄屏移动端）下，请求详情均采用从右侧弹出、覆盖在列表之上的固定抽屉（`position: fixed` + 半透明遮罩），不得改为与列表并排停靠分栏或行内展开，确保打开详情时不挤压表格列宽、不改变列表滚动位置。点击遮罩、关闭按钮或按 `Esc` 可关闭，支持 `↑`/`↓`（`j`/`k`）切换相邻记录。在 CPA iframe 嵌入模式下，抽屉头部须避让宿主顶部与右上角悬浮控件。
- **独立生成速度列与一致行高**：桌面宽屏列表按「时间、模型、供应商 / 账号、访问 IP、状态、延迟、Token / 缓存、生成速度、预估成本」分列展示；生成速度单独成列，仅展示速率数值与单位（如 `61 tok/s`，不加「速」字前缀），无有效数据时显示 `—`。`Token / 缓存` 单元格控制在两行内，表格行设置统一基础行高（56px），使进行中与已结束记录高度一致，不因指标补齐导致行高跳动；超长账号仍允许自然换行而不截断。
- **模型厂商图标**：列表模型列与详情标题在模型名前展示本地内联 SVG 单色图标（符号表在 [ModelIconSprite.svelte](../frontend/src/components/ModelIconSprite.svelte)，映射在 [model-icon.js](../frontend/src/lib/model-icon.js)）。图标只从固定白名单 symbol 中引用（模型名为 `requested_model` 非空时展示），按模型名分段前缀优先匹配，识别不了再按 `provider` 精确别名兜底，最后用通用星形图标；不加载外部图片。图标与模型名包在同一弹性容器内，徽标换行时图标不单独成行，不改变 56px 基础行高和点击模型名复制行为。
- **会话追踪**仅在详情抽屉末尾的[会话分组](../frontend/src/components/SessionSection.svelte)展示。有会话时，顶部显示跳转入口。长 ID 在中间省略，复制时保留完整值。所有请求的账号相同时只显示一次。会话请求使用 `<ul>`，与时间线的 `<ol>` 分开，切换请求后焦点回到 `#detail`。会话筛选条独占工具栏下方一行，不改变工具栏布局。

## 缓存与费用口径

- [CPA 适配](../internal/cpa/pricing.go)优先按执行器、其次按供应商确定计数口径。注册或重新配置时解析 `prices` 和 `settings_file`，加载对应的别名与价表缓存，通过一个原子指针发布只读快照。请求路径不访问文件或价格服务。
- [设置接口](../internal/cpa/settings.go)通过管理接口 `GET/PUT settings` 读取和保存计费别名（请求体上限 64 KiB，别名最多 256 条，写入失败返回 500）。保存前校验模型名、自引用与循环。默认文件为 `./plugins/live-monitor/settings.json`，仅在未指定路径且新文件不存在时导入旧版 `./live-monitor-settings.json`。迁移失败时仍可使用旧别名，返回 `migration_pending: true` 提示重新保存。
- [计价模型](../internal/cpa/pricing.go)取用量中的响应模型，缺失时取执行模型。先查完整名称的自定义单价和别名，都没有时按最后一个 `/` 后的模型名查价。同名自定义单价优先于别名。别名链的最终目标按自定义、云端、内置顺序查价。模型名变化时，成本的 `priced_as` 标识计价模型，日志仍保留原名。
- [手动更新](../internal/pricefeed/catalog.go)只由管理接口 `POST prices` 触发，固定下载 [Models.dev 公开目录](https://models.dev/api.json)，不跟随重定向，超时 15 秒，解压后上限 16 MiB。仅选取 GPT、Claude、Gemini、DeepSeek、Grok、Kimi、Qwen 原厂目录中可用的文本报价和上下文分档。先写入[价表缓存](../internal/pricefeed/cache.go)，再发布新快照并返回模型数 `models`。并发更新或下载期间切换设置路径返回 409，下载或解析失败返回 502，保存失败返回 500，均不覆盖原价表。
- 缓存文件名由设置路径去掉末尾的 `.json` 后加 `.prices.json` 得到。读取上限 16 MiB，校验版本、模型名、单价和分档顺序。缺失或损坏时，同路径重新配置保留内存中的有效价表，新实例仍可使用自定义价和内置价。
- [用量估算](../internal/monitor/pricing.go)随每次成功关联的用量生成，使用收到用量时的单价。`metrics.cache_rate` 是 0 到 1 的比例；`metrics.cost_usd` 包含四项费用和 `total`，自定义价格标记 `custom: true`，下载的价格标记 `cloud: true`，否则为内置价。无法计算时相应字段为 `null`。归一化后普通输入不含缓存读写，Gemini 的独立推理量计入输出，OpenAI 和 Claude 的输出不重复加推理。Claude 非自定义价区分 5 分钟和 1 小时写入。生成速度由前端按 `output / (latency_ms - ttft_ms)` 计算，仅在输出 Token、耗时和 TTFT 有效且生成耗时为正值时显示，不新增接口字段。
- 内置标准文本价格快照核对日期：2026-12-20。来源：[OpenAI](https://developers.openai.com/api/docs/pricing/)、[模型目录](https://developers.openai.com/api/docs/models/)、[Claude](https://platform.claude.com/docs/en/about-claude/pricing)、[Gemini](https://ai.google.dev/gemini-api/docs/pricing)、[Vertex AI](https://cloud.google.com/vertex-ai/generative-ai/pricing)。更新价表时核对模型快照、上下文分档和限时价格，并同步测试与日期。插件不会自动跟踪后续调价。

## 本地检查

需要 Git、Go 1.26.10+、Make、CGO、本机 C 编译器、Node.js 22.12+ 和 npm。发布脚本测试还需 Bash、`zip`、`unzip` 和 `shasum`。

```sh
make check
git diff --cached --check
```

`make check` 先执行 `make frontend`（`npm ci` 和 Vite 构建），再检查格式、依赖、版本和清单，运行 vet、单元测试与竞态检测，并执行前端纯逻辑测试、发版脚本测试和集成脚本语法检查。需要能访问 npm registry 安装锁定依赖。`frontend/src` 的样式导入后由 Vite 打包为单个外部 CSS，不注入内联样式，满足宿主 CSP。提交标题使用 `type: 中文描述`，例如 `fix: 避免取消请求重复计数`。可选的[提交钩子](../.githooks/commit-msg)需要 Perl，确认没有其他钩子后可运行 `git config --local core.hooksPath .githooks` 启用。

只检查页面外观时，可先运行 `make frontend`，再运行 `python3 scripts/preview.py`，打开打印的 `127.0.0.1` 地址并输入任意密钥。脚本直接读取 `internal/web/dist` 的当前文件，用合成数据模拟管理接口，不加载插件、不连接 CPA；可用 `PORT=...` 改端口。

## 构建与集成测试

| 命令 | 用途 |
| --- | --- |
| `make frontend` | 安装前端依赖并执行 Vite 构建，输出到 `internal/web/dist`。 |
| `make linux-amd64`、`make linux-arm64` | 先构建前端，再生成 `dist/live-monitor.so` 和 `.so.sha256`。跨平台构建需通过 `CC` 指定目标 Linux 架构的 glibc 编译器。 |
| `make package-linux-amd64`、`make package-linux-arm64` | 重新构建并[打包](../scripts/package.sh)，生成带架构名的 ZIP、`.zip.sha256` 和单架构 `checksums.txt`。`make package` 仍默认打包 amd64。 |
| `make integration-linux-amd64`、`make integration-linux-arm64` | 仅在对应架构的原生 Linux 上运行。打包后从 SDK 所在模块构建 CPA，提取并比对包内动态库，再由临时 CPA 实例加载测试。首次构建需下载宿主依赖。 |

两个架构共用本地 `dist/live-monitor.so` 和 `dist/checksums.txt`，并行构建请使用独立工作目录。打包会检查动态库的目标架构，附上 Go 工具链、所链接依赖、Svelte 和模型图标的许可文件。`docs/install.md` 会作为 `INSTALL.md` 随包分发，须能独立阅读。

已有同平台的宿主和动态库时，可直接运行 `CPA_BIN=/绝对路径/宿主 CPA_PLUGIN=/绝对路径/live-monitor.so make integration`。[宿主测试](../integration/host_test.go)使用本地模拟上游，检查路由鉴权、按需监听、多页面共享与清空、请求透传、缓存率与自定义单价、并发与取消、失败切换、SSE、WebSocket 多轮、插件启停和卸载，以及显式/推断会话分组与 `session_key` 筛选（`TestCPASessionTracking`）。

### 浏览器回归

每个脚本分别用全新的 Playwright CLI 会话，在 `127.0.0.1` 上打开隔离实例的 `/v0/resource/plugins/live-monitor/open` 后运行。脚本会拦截管理请求并返回合成数据，不要使用已登录的浏览器会话。

```sh
playwright-cli run-code "$(cat integration/browser.js)"   # 独立页语言选择、认证、心跳和重新加入、列表与会话交互、清空记录、手动更新价格
playwright-cli run-code "$(cat integration/embedded.js)"  # 模拟面板语言联动、中英文布局、重新进入、跨页锁定
```

### 验证范围

本地隔离测试中，默认调度下的用量事件可能早于或晚于终态到达，且不一定提供 `selection_id`。测试结果仅适用于当次构建的宿主和插件，不代表所有 CPA 版本均兼容。未验证 musl、真实管理面板整站联调或生产负载。

会话追踪已本地验证：单元测试与竞态检测（含窗口汇总、推断前缀、内部键筛选、参数 400 与脱敏）、`make check`、`browser.js`（含会话区块交互与 URL 隐私断言）和 `embedded.js` 浏览器回归，以及预览页在浅/深色、中/英文、1440/375/320px 下的截图与 56px 行高、无横向溢出检查。宿主字段透传依据上游公共源码核对，真实 Linux 宿主加载后的会话行为由 `TestCPASessionTracking` 在 CI 验证（本地 macOS 未执行原生 Linux 宿主集成测试）。

## 版本与发布

仅在 GitHub **Actions → [Release](../.github/workflows/release.yml) → Run workflow** 手动发版。选择默认分支和 `level`，运行成功后会**直接公开 GitHub Release**。推送分支或标签不会发版，发布也不会部署到 CPA。

| `level` | 从 `1.2.3` 升到 |
| --- | --- |
| `patch`（默认） | `1.2.4` |
| `minor` | `1.3.0` |
| `major` | `2.0.0` |

发版前确认要发布的改动已进入默认分支。可在有完整历史和标签的本地仓库运行 `node scripts/prepare-release.mjs patch` 预览版本和说明，不写文件。说明按从旧到新列出上个正式版本以来的提交标题，跳过同步版本的提交。无需手动改版本、写说明或打标签。

1. [准备脚本](../scripts/prepare-release.mjs)以 [VERSION](../VERSION) 为准，检查并同步前端 `package.json` 和锁文件，生成 `.github/release-notes/vX.Y.Z.md`。版本不一致、目标标签或说明已存在时停止。
2. [CI](../.github/workflows/ci.yml) 在 Linux amd64 和 arm64 原生运行器上分别执行 `make check` 和对应的宿主集成测试，使用隔离的 CPA 实例加载 ZIP 内的动态库。版本编入动态库，插件 ID 和文件名仍为 `live-monitor` 和 `live-monitor.so`。
3. 两边都通过后，[汇总脚本](../scripts/collect-release.sh)核对两份 ZIP 的 SHA-256、包内版本、说明和架构，合并为一份 `checksums.txt`。缺包或校验失败时停止发布。
4. 发布任务将版本提交和轻量标签 `vX.Y.Z` 一起推送，再公开两个架构的 ZIP、各自的 `.zip.sha256` 和共用的 `checksums.txt`。[插件清单](../registry.json) 使用 `github-release` 安装，不会自动加入官方商店。

仓库需允许发布任务写入默认分支、标签和 Release。构建期间分支有新提交时，请从最新提交重新发起。若标签已推送但发布失败，先检查该标签对应的 Release 和同次运行的构建产物，补齐该版本，避免再次升版。
