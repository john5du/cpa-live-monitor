# 安装 CPA Live Monitor

发布包面向 **Linux x86-64 / glibc**。请使用支持原生 ABI v2 动态库插件的 CLIProxyAPI（CPA）构建，不能使用 `no-plugin` 版。插件在 CPA 进程内运行，请仅使用可信来源的动态库。先在隔离环境验证，并备份原配置和旧版插件。

## 1. 获取并校验

- 从源码构建：在 Linux amd64 上用 Go 1.26.10+、CGO 和系统 C 编译器运行 `make linux-amd64`。在 `dist/` 下运行 `shasum -a 256 -c live-monitor.so.sha256`。
- 使用发布包：从同一可信版本获取 ZIP 和 `checksums.txt`，在只含这两个文件的目录中执行：

```sh
sha256sum -c checksums.txt
unzip live-monitor_*_linux_amd64.zip -d live-monitor
(cd live-monitor && sha256sum -c checksums.sha256)
```

校验失败请停止。校验和用于检测文件损坏，不能代替来源验证。仅需安装 `live-monitor.so`，不用复制头文件、页面或整个 ZIP。

## 2. 放置文件并启用

1. 确认运行 CPA 的系统或容器是 Linux amd64，且使用 glibc。检查 CPA 的 `plugins.dir`。若有旧版本，先禁用并卸载，**不要覆盖正在加载的动态库**。保守做法是在维护窗口停止实例后再替换。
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

### Docker Compose

使用工作目录为 `/CLIProxyAPI` 的镜像时，可在现有 CPA 服务的 `volumes` 中增加以下挂载，并将 `plugins.dir` 设为 `/CLIProxyAPI/plugins`。若已有挂载，沿用它，不要覆盖原插件目录。

```yaml
volumes:
  - ./plugins:/CLIProxyAPI/plugins
```

把文件放在宿主机挂载源 `./plugins/` 中。新增挂载后需按原有 Compose 流程重建该服务容器，仅重启不会应用新的卷配置。其他镜像应按容器内实际路径调整；未验证 Alpine / musl。

## 3. 验证与回退

- 打开管理面板「实时请求」或同源路径 `/v0/resource/plugins/live-monitor/open`。使用 HTTPS 或本机回环地址。页面能打开不代表有权查看数据；输入 **CPA 管理密钥**，不是模型 API Key。不要把密钥放进 URL。
- 默认不保存密钥。如果曾点击书签图标记住密钥，卸载或回退前请先点击插件右上角的锁，清除浏览器内的明文密钥。退出面板或移除动态库不会自动清除它。
- 匿名访问 `/v0/management/plugins/live-monitor/requests` 应被拒绝。在隔离环境中，先通过管理鉴权进入实时请求页，再发起一条延迟的合成请求，确认进行中条目在请求结束后原行更新。未上报用量或无法唯一匹配时，Token、TTFT 等显示 `—` 属正常现象。
- 新开第二个页面应能看到同一批记录。关闭最后一个页面后重新连接，列表应从空白开始；若关闭通知未送达，等最后一次续期 90 秒后再验证。
- 若加载失败，检查平台、glibc、文件名、目录、开关及宿主是否支持插件 ABI。若数据接口可匿名读取，立即禁用并排查管理路由与反代配置。
- 回退时先禁用 `live-monitor`，确认页面与数据路由已移除、模型请求正常。卸载后再移走动态库或恢复备份；无法卸载时等维护窗口停机处理。不要直接关闭其他插件。内存记录随插件实例销毁而清空。
