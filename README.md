<div align="center">

<img src="docs/images/icon.svg" alt="CPA Live Monitor 图标" width="76" height="76">

# CPA Live Monitor

**在 [CLIProxyAPI](https://github.com/router-for-me/CLIProxyAPI) 管理面板中查看实时请求日志**

`原生 ABI v2` · `Linux amd64 / arm64 · glibc` · [MIT](LICENSE)

[功能](#功能) · [安装](#安装) · [使用说明](#使用说明) · [常见问题](#常见问题) · [开发与发布](docs/development.md)

</div>

<picture>
  <source media="(prefers-color-scheme: dark)" srcset="docs/images/preview-dark.png">
  <img alt="实时请求列表：进行中请求置顶，已结束请求显示状态、耗时和可用的用量" src="docs/images/preview-light.png">
</picture>

[浅色](docs/images/preview-light.png) · [深色](docs/images/preview-dark.png) · [请求详情](docs/images/preview-detail.png) · [移动端](docs/images/preview-mobile.png)　截图使用合成数据，实际字段取决于宿主回调。

## 功能

- **按需记录**：首个页面认证连接后开始记录，多个页面共享日志；最后一个页面离开后停止并清空。
- **实时跟踪**：进行中请求置顶并计时，结束后原行更新；流式输出不逐块新增记录。
- **详情排查**：查看模型、供应商、账号选择与尝试时间线，以及可关联的 TTFT、生成速度、用量、缓存命中率和预估成本。
- **会话追踪**：查看同一会话的请求、所用账号、Token 用量和预估成本，按当前会话或父会话筛选日志。
- **只读观察**：不改写请求或响应，不记录对话正文，不新增 HTTP 端口，不依赖 Keeper 或外部数据库。

仅用于实时排查，不做统计大屏、账单结算或长期审计。

## 安装

发布包面向使用 glibc 的 **Linux amd64（x86-64）和 arm64（AArch64）**，需使用支持原生 ABI v2 动态库插件的 CPA 构建。插件 ID、动态库基础名和配置键均为 **`live-monitor`**。

1. 从 [Releases](https://github.com/john5du/cpa-live-monitor/releases) 选择与 **CPA 进程架构**一致的 `linux_amd64.zip` 或 `linux_arm64.zip`，下载对应的 `.zip.sha256` 并[校验](docs/install.md#1-获取并校验)，也可[从源码构建](#本地构建)。
2. 将 `live-monitor.so` 放到 CPA 的插件目录根部，例如 `plugins/live-monitor.so`；升级时不要覆盖已加载的动态库。
3. 合并以下配置后，按原方式启动或在维护窗口重启 CPA：

```yaml
plugins:
  enabled: true
  dir: ./plugins
  configs:
    live-monitor:
      enabled: true
```

容器部署、自定义单价、升级和回退见[完整安装说明](docs/install.md)。插件在 CPA 进程内运行，只加载可信来源的文件。

## 使用说明

打开管理面板的 **实时请求**，或访问同源路径 `/v0/resource/plugins/live-monitor/open`。请使用 HTTPS 或本机回环地址，输入 **CPA 管理密钥**（不是模型 API Key）。

- 在同源 CPA 面板中，用右上角的地球菜单切换语言。面板可能重新加载插件页，未记住密钥时需重新连接。
- 独立打开时，页面默认沿用同源面板的语言偏好，没有偏好时跟随浏览器。简繁中文均显示简体中文，其他语言显示英文。也可用右上角的地球菜单选择 **简体中文** 或 **English**，选择仅保存在当前浏览器，不影响面板。
- 页面默认每秒刷新；暂停或切到后台时仍通过心跳保持监听。可按状态筛选，按模型、供应商、账号索引或 IP 搜索。
- 点击列表底部的 **清空记录**（窄屏为垃圾桶图标）并确认，可删除所有页面共享的全部记录，包括被筛选隐藏和进行中的记录。清空无法撤销，不会中断请求或停止监听。其他页面下次刷新时同步。
- 列表和详情显示可关联的模型、供应商、账号、访问 IP、延迟、TTFT、Token、生成速度、缓存命中率和预估成本；模型名旁显示本地单色厂商图标（优先按模型名识别，识别不了再按供应商兜底，均不匹配时用通用图标），点击列表中的模型名可复制。缺少可靠数据时显示 `—`，不按时间或模型猜测。
- 模型名旁的 **Fast** 表示请求指定了快速档位（`service_tier` 为 `priority` 或 `fast`）。优先看 CPA 转发的档位，缺少时看客户端请求。详情可对照客户端、转发和响应档位。标记不保证实际提速，也不调整预估成本。
- 点击请求详情顶部的 **会话**，可跳到 **会话追踪**。点击 ID 复制完整值，点击另一条请求切换详情。汇总只统计本轮监听保留的同会话记录，明细最多显示最近 200 条。
- 点击会话 ID 或父会话旁的 **筛选**，再点 **查看列表**。会话筛选可与搜索、状态筛选叠加，点击列表上方的 **清除** 只移除会话筛选。筛选使用内部索引，原始会话 ID 不进入请求 URL。手动清空记录会保留筛选条件。
- 默认不保存密钥。仅在可信设备上点击输入框右侧的书签图标，可在当前浏览器记住密钥（明文存于 `localStorage`，退出 CPA 面板不会清除）；点击右上角锁可忘记。
- 预估成本按文本 Token 折算美元，不代表实际扣费。点击「更新价格」才会从 [Models.dev](https://models.dev/) 下载公开价表。工具栏设置可为缺少单价的模型指定计费别名。别名和下载的价格默认保存在 CPA 工作目录下的 `plugins/live-monitor/`，重启后自动读取，仅用于后续用量。容器升级前请查看[迁移说明](docs/install.md#计费别名与设置文件可选)。
- 账号信息不打码，分享截图前请检查；搜索词会进入管理请求的 URL，请勿输入密钥、邮箱或原始报文。

## 常见问题

**为什么 Token、TTFT、生成速度或供应商显示 `—`？** 缺少可唯一关联的用量或账号选择记录，不等于 `0`；生成速度还需要同一次用量中有效的输出 Token、耗时和 TTFT，且耗时大于 TTFT。

**能打开页面，为什么看不到日志？** 公开路由只返回静态页面，列表和详情需要管理鉴权。页面只显示本轮监听开始后的请求，最多保留 2,000 条已结束记录；关闭页面、锁定或续期超过 90 秒后停止监听并清空日志。

**「推断」是什么意思？为什么有些请求没有会话信息？** 客户端未提供会话标识时，CPA 可能根据对话前缀或上下文推断会话 ID。对话压缩或分叉后，推断的 ID 可能变化。插件只读取 CPA 回调中的标识，不读取对话正文。若请求在选中账号前结束，或 CPA 未传递有效标识，详情中就不会显示会话信息。

## 本地构建

需要 Go 1.26.10+、CGO、C 编译器、Make、Node.js 22.12+、npm 和 `shasum`。检查和打包还需 Git、Bash、`zip` 和 `unzip`。

```sh
make check         # 构建前端，并检查格式、依赖、静态检查、测试和竞态检测
make linux-amd64   # x86-64，生成 dist/live-monitor.so 和对应的 SHA-256
make linux-arm64   # ARM64，输出路径相同，按目标架构二选一
make package       # 打包 amd64，ARM64 使用 make package-linux-arm64
```

在对应架构的原生 Linux 上运行 `make integration-linux-amd64` 或 `make integration-linux-arm64` 可验证 CPA 能否实际加载发布包。更多见[开发与发布](docs/development.md)。

## 许可证

本项目采用 [MIT 许可证](LICENSE)。发布包中的 `licenses/` 目录包含 Go 工具链、所链接依赖和[内联模型图标](frontend/src/assets/model-icons/LICENSE)的许可文件。
