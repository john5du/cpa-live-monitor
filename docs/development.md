# 开发与发布

## 本地开发

先读[开发约定](../AGENTS.md)和[交接记录](handoff.md)。只使用合成数据和临时实例，不连接现有 CPA 服务。不要提交真实配置、请求、凭据或本机构建产物。

| 位置 | 职责 |
| --- | --- |
| `cmd/live-monitor/` | CGO 导出入口 |
| `internal/cpa/` | 公共 SDK 适配、回调字段投影、管理与资源路由 |
| `internal/monitor/` | 内存状态、事件关联和查询，不依赖 CPA 或浏览器 |
| `internal/web/` | 内嵌 HTML、CSS 和 JavaScript，不需要前端打包器 |
| `integration/` | 隔离宿主测试和浏览器回归脚本 |
| `VERSION`、`version.go`、`registry.json` | 插件版本、注册元数据和 CPA 插件清单 |
| `scripts/package.sh`、`.github/` | 发布包、版本说明、CI 和发布草稿 |

使用 Go 1.26.10+、Make、CGO 和本机 C 编译器。CI 额外用 Node.js 做脚本语法检查。提交标题使用 `type: 中文描述`，例如 `fix: 避免取消请求重复计数`。如需本地校验，可在确认没有其他钩子后自行运行 `git config --local core.hooksPath .githooks`（需要 Perl）。构建不会修改 Git 配置。

```sh
make check
node --check internal/web/app.js
node --check integration/browser.js
git diff --cached --check
```

`make check` 校验 gofmt、模块、版本和清单，运行 vet、单元测试与竞态检查。它不启动宿主。浏览器行为需按[本地验证](verification.md)单独回归，语法检查不能替代浏览器测试。

## 构建和集成测试

- `make linux-amd64` 生成 `dist/live-monitor.so` 和 `.so.sha256`。需要 `shasum`。跨平台构建时用 `CC` 指定 Linux amd64 的 glibc 编译器，不要使用本机默认编译器。
- `make package` 重新构建并打包，需要 Bash、`zip`、`unzip` 和 Go 工具链的许可文件。ZIP 根目录只放一份动态库，另含安装与发布说明、版本、构建信息、依赖许可和内部校验清单。不打包 `dist/` 下已有的其他文件。
- `make integration-linux-amd64` 仅在原生 Linux amd64 上运行：构建发布包、从 `go.mod` 固定的 CPA 模块构建宿主、提取并比对包内动态库，再用临时配置和本地模拟上游执行集成测试。首次构建需下载宿主依赖。
- 已有同平台的测试宿主和动态库时，可用 `CPA_BIN=/绝对路径/宿主 CPA_PLUGIN=/绝对路径/live-monitor.so make integration`。测试程序只接收文件路径，不接受远程管理地址。

## 版本和发布流程

1. 修改根目录 `VERSION`（单行 `X.Y.Z`，不含 `v`），新增 `.github/release-notes/vX.Y.Z.md`，第一行写 `# vX.Y.Z`。`go:embed` 将版本编入动态库，注册与重新配置共用该值。仓库名不是插件 ID，不能据此重命名 `live-monitor.so`。
2. 在本地运行 `RELEASE_TAG="v$(cat VERSION)" make check` 和 Linux 集成测试。核对下列文件以及 ZIP 中的许可、说明和版本。项目采用 [MIT 许可证](../LICENSE)，打包时同时保留项目和所链接依赖的许可文件。

   ```text
   dist/live-monitor_X.Y.Z_linux_amd64.zip
   dist/live-monitor_X.Y.Z_linux_amd64.zip.sha256
   dist/checksums.txt
   ```

3. [CI](../.github/workflows/ci.yml) 用于主分支、拉取请求和手动检查。提交与推送、打版本标签及公开发布是不同操作，均不由本地构建触发。
4. 经授权推送 `vX.Y.Z` 标签后，[发布流程](../.github/workflows/release.yml) 复用 CI。只有通过版本、测试和打包检查，才会下载同一次运行的产物，复核摘要并创建 **GitHub Release 草稿**。不会自动公开、覆盖现有版本或部署到 CPA。
5. 人工核对草稿后再决定是否公开。`registry.json` 使用 CPA 的 `github-release` 安装方式，正式版本需要同时提供按插件 ID 命名的 ZIP 和 `checksums.txt`。仓库清单不会自动加入官方商店。
