# 安装 CPA Live Monitor

发布包面向使用 glibc 的 **Linux amd64 和 arm64**。请使用支持原生 ABI v2 动态库插件的 CLIProxyAPI（CPA）构建，不能使用 `no-plugin` 版。插件在 CPA 进程内运行，请仅使用可信来源的动态库。先在隔离环境验证，并备份原配置和旧版插件。

## 1. 获取并校验

按 **CPA 可执行文件的架构**选择下载包。容器部署时以容器内运行的 CPA 为准。

| CPA 架构 | 发布包文件名 | 原生构建命令 |
| --- | --- | --- |
| x86-64 / amd64 | `live-monitor_X.Y.Z_linux_amd64.zip` | `make linux-amd64` |
| AArch64 / arm64 | `live-monitor_X.Y.Z_linux_arm64.zip` | `make linux-arm64` |

从同一可信版本下载一个 ZIP 和对应的 `.zip.sha256`，在只含这两个文件的目录中执行以下命令。若同时下载两种架构的 ZIP，可用 `sha256sum -c checksums.txt` 校验两份，再选择其中一个解压。

```sh
sha256sum -c live-monitor_*_linux_*.zip.sha256
unzip live-monitor_*_linux_*.zip -d live-monitor
(cd live-monitor && sha256sum -c checksums.sha256)
```

从源码构建时，在对应架构的 Linux 上用 Go 1.26.10+、CGO 和系统 C 编译器运行表中命令，再到 `dist/` 下运行 `shasum -a 256 -c live-monitor.so.sha256`。

校验失败请停止。校验和用于检测文件损坏，不能代替来源验证。仅需安装 `live-monitor.so`，不用复制头文件、页面或整个 ZIP。

## 2. 放置文件并启用

1. 确认插件与 CPA 架构一致，运行环境使用 glibc。检查 CPA 的 `plugins.dir`。若有旧版本，先禁用并卸载，**不要覆盖正在加载的动态库**。保守做法是在维护窗口停止实例后再替换。
2. 将 `live-monitor.so` 放在插件目录根部，例如 `plugins/live-monitor.so`，确保 CPA 进程可读取。插件目录中不要同时保留不同版本的同名插件；备份放到目录外。
3. 将下列字段合并到现有 CPA 配置。保留原目录和其他插件的配置，不要添加第二个 `plugins` 节点。启用全局插件功能前，检查目录中是否还有其他动态库。

```yaml
plugins:
  enabled: true
  dir: ./plugins
  configs:
    live-monitor:
      enabled: true
```

4. 按原有方式启动或在维护窗口重启 CPA，确认插件列表中 `live-monitor` 已启用。无需修改管理面板或开放新端口。

### 手动更新价格（可选）

默认使用内置价表，不自动联网更新。点击实时请求页的「更新价格」时，**CPA 所在主机或容器**需能通过 HTTPS 访问 `models.dev`。插件只下载公开目录，不上传请求数据。下载的文本单价和上下文分档保存成功后生效，重启或重载后可离线使用。下载或保存失败时继续使用原价表。

### 计费别名与设置文件（可选）

用量上报的模型名带有路由前缀时，插件自动按最后一个 `/` 后的模型名估算成本。例如，`route/gpt-6.3-astra` 默认按 `gpt-6.3-astra` 计价，无需另设别名。为完整名称配置的自定义单价或计费别名优先。日志保留原名，详情显示实际计价依据。

点击实时请求页工具栏的设置按钮，可以为没有可用单价的模型指定计费别名，例如让 `deepseek-v4.1-flash` 按已下载的 `deepseek-chat` 云端价格估算。同一名称优先使用自定义单价，其次使用别名指向模型的单价。支持多级别名，但不能循环或自引用。别名只用于之后收到的用量，不重算已有记录。

默认在 CPA 进程工作目录下的 `plugins/live-monitor/` 保存两个文件，权限均为 `0600`。升级时请保留整个目录。

- `settings.json` 保存计费别名。文件无效时插件注册或重新配置会失败，请从备份恢复或修正内容。
- `settings.prices.json` 保存最近一次成功更新的价表。启动时缓存缺失或损坏不影响别名、自定义单价和内置价，可重新点击「更新价格」。

**首次从旧版升级**时，如果没有指定 `settings_file` 且新文件不存在，插件会导入工作目录下的 `live-monitor-settings.json`，保留原文件。若要同时重建容器，请先把旧文件备份到宿主机，确认新位置没有设置后再复制到挂载目录的 `live-monitor/settings.json`。旧版下载的价格只在内存里，升级后需手动更新一次。

默认路径固定为相对工作目录的 `./plugins/live-monitor/`，不会随 `plugins.dir` 改变。使用其他挂载目录时，可在 `plugins.configs.live-monitor` 下添加与 `enabled` 同级的 `settings_file`。例如下面的配置将别名和价表分别保存到 `./data/live-monitor-settings.json` 和 `./data/live-monitor-settings.prices.json`。

```yaml
settings_file: ./data/live-monitor-settings.json
```

已配置 `settings_file` 时继续使用原路径。更换位置前请一起迁移两个文件。回退到旧版时，如需使用最新别名，可把 `settings_file` 指向保留的 `settings.json`。

### 自定义单价（可选）

自定义单价优先于下载和内置的价格。需要覆盖单价或添加模型时，可在 `plugins.configs.live-monitor` 下添加 `prices`，与 `enabled` 同级。以下仅为合成示例：

```yaml
prices:
  demo-model: {input: 2, cache_read: 0.5, cache_write: 3, output: 5}
```

按用量事件的响应模型名查价，没有响应模型时使用执行模型名。可为完整名称单独定价，也可为去掉前缀的模型名统一定价。四项均为美元 / 百万 Token，必须全部填写，免费项填 `0`。单价须为 0 到 10 亿之间的有限数值；模型名须能在请求日志中正常显示。配置无效会导致插件注册或重新配置失败。

自定义价格覆盖该模型的整套单价，不再区分上下文长度或缓存写入时长；仍需能识别上游的用量口径。价表变更只用于之后收到的用量，不重算已有记录。

### Docker Compose

使用工作目录为 `/CLIProxyAPI` 的镜像时，可在现有 CPA 服务的 `volumes` 中增加以下挂载，并将 `plugins.dir` 设为 `/CLIProxyAPI/plugins`。若已有挂载，沿用它，不要覆盖原插件目录。

```yaml
volumes:
  - ./plugins:/CLIProxyAPI/plugins
```

把动态库放在宿主机挂载源 `./plugins/` 中。使用默认设置路径时，确保 CPA 能写入挂载目录下的 `live-monitor/`。如果插件目录只读，请用 `settings_file` 指向另一个可写的持久化目录。请挂载整个设置目录，保存时需要在同一目录创建临时文件并替换原文件。

新增挂载后需按原有 Compose 流程重建该服务容器，仅重启不会应用新的卷配置。其他镜像应按容器内实际路径调整。未验证 Alpine / musl。

## 3. 验证与回退

- 打开管理面板「实时请求」或同源路径 `/v0/resource/plugins/live-monitor/open`。使用 HTTPS 或本机回环地址。页面能打开不代表有权查看数据；输入 **CPA 管理密钥**，不是模型 API Key。不要把密钥放进 URL。
- 默认不保存密钥。如果曾点击书签图标记住密钥，卸载或回退前请先点击插件右上角的锁，清除浏览器内的明文密钥。退出面板或移除动态库不会自动清除它。
- 匿名访问 `/v0/management/plugins/live-monitor/requests` 应被拒绝。在隔离环境中，先通过管理鉴权进入实时请求页，再发起一条延迟的合成请求，确认进行中条目在请求结束后原行更新。未上报用量或无法唯一匹配时，Token、TTFT 等显示 `—` 属正常现象。
- 新开第二个页面应能看到同一批记录。关闭最后一个页面后重新连接，列表应从空白开始；若关闭通知未送达，等最后一次续期 90 秒后再验证。
- 若加载失败，检查平台、glibc、文件名、目录、开关及宿主是否支持插件 ABI。若数据接口可匿名读取，立即禁用并排查管理路由与反代配置。
- 回退时先禁用 `live-monitor`，确认页面与数据路由已移除、模型请求正常。卸载后再移走动态库或恢复备份；无法卸载时等维护窗口停机处理。不要直接关闭其他插件。内存记录随插件实例销毁而清空。
