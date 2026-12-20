<div align="center">

<img src="docs/images/icon.svg" alt="CPA Live Monitor 图标" width="76" height="76">

# CPA Live Monitor

**在 [CLIProxyAPI](https://github.com/router-for-me/CLIProxyAPI) 管理面板中查看实时请求日志**

`CPA v8.1.31` · `原生 ABI v2` · `Linux amd64 / glibc` · [MIT](LICENSE)

[安装与配置](#安装与配置) · [使用说明](#使用说明) · [Docker](docs/install.md#docker-compose) · [常见问题](#常见问题) · [开发与发布](docs/development.md)

</div>

<picture>
  <source media="(prefers-color-scheme: dark)" srcset="docs/images/preview-dark.png">
  <img alt="实时请求列表：进行中请求置顶，已结束请求显示状态、耗时和可用的用量" src="docs/images/preview-light.png">
</picture>

[浅色](docs/images/preview-light.png) · [深色](docs/images/preview-dark.png) · [请求详情](docs/images/preview-detail.png) · [移动端](docs/images/preview-mobile.png)　截图使用合成数据，实际字段取决于宿主回调。

## 功能概览

- **跟踪单次请求**：进行中置顶并实时计时。请求成功、失败或取消后，原行更新；流式输出不会逐块新增记录。
- **排查模型与账号选择**：点击行查看请求模型、可观测的选中模型、脱敏账号和尝试时间线。只显示能可靠关联的首 Token 延迟（TTFT）与用量。
- **只读观察**：不改写请求或响应，不接管调度，不记录对话正文。页面随动态库加载，不新增 HTTP 端口，不依赖 Keeper 或外部数据库。

交互参考 [Claude Code Hub 的请求日志页](https://github.com/ding113/claude-code-hub/tree/7fa05d2491a71da85752384ae2403481135e479a/src/app/%5Blocale%5D/dashboard/logs)，独立实现。仅用于实时排查，不做统计大屏、计费或长期审计。

## 安装与配置

目标是 **CPA v8.1.31、Linux x86-64、glibc**。仓库名为 `cpa-live-monitor`，插件 ID、动态库基础名和配置键均为 **`live-monitor`**。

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

默认每秒刷新一次。可按状态筛选，按模型、供应商或脱敏账号搜索。暂停只停止页面刷新，不会暂停模型请求或后台观测。搜索词会进入管理请求的 URL，请勿输入密钥、邮箱或原始报文。

## 常见问题

**为什么 Token、TTFT 或供应商显示 `—`？**

优先使用 `selection_id` 精确关联用量。当 CPA 默认调度未提供 `selection_id` 时，插件仅在单条请求的 `TraceID` 与脱敏账号**均无歧义**时兜底关联（并在详情中说明）。共享 `TraceID`（例如同一 WebSocket 多轮）、同账号重复尝试或缺少用量上报时仍显示 `—`，不按时间或模型猜配。`—` 表示缺少可靠数据，不等于 `0`。详见[回调实测](docs/verification.md#回调实测与支持边界)。

**能打开页面，为什么看不到日志？**

公开路由只返回静态页面，列表和详情需要单独通过管理鉴权。认证成功后仍为空时，检查是否有新请求进入 CPA 模型执行链；在此前被拒绝的请求不保证可见。

**能找回重启前的记录吗？**

不能。插件在内存中保留最多 2,000 条已结束记录。插件实例销毁后记录清空，账号短标识也会变化。

## 本地构建

原生 Linux amd64 需要 Go 1.26.10+、CGO、C 编译器、Make 和 `shasum`。打包另需 Bash、`zip` 和 `unzip`。

```sh
make check         # 格式、依赖、静态检查、测试和竞态检测
make linux-amd64   # dist/live-monitor.so 和对应的 SHA-256
make package       # 发布用 ZIP、ZIP.sha256 和 checksums.txt
```

[开发与发布](docs/development.md) · [安装与回退](docs/install.md) · [本地验证](docs/verification.md) · [页面验收](docs/requirements.md) · [插件设计](docs/design.md) · [源码导航](docs/handoff.md) · [开发约定](AGENTS.md)

## 许可证

本项目采用 [MIT 许可证](LICENSE)。发布包中的 `licenses/` 目录包含 Go 工具链和所链接依赖的许可文件。
