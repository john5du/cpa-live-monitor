# 下一会话交接

工作目录是本仓库根目录。用户只选了 **A：实时请求日志**。目前只有项目结构、需求和技术设计，没有插件实现、前端、构建产物或线上变更。

## 第一轮从哪里开始

- [ ] 先在 `internal/monitor/` 用合成事件和可控时钟写测试，再实现进行中集合、终态缓存与只读快照。验证并发、重复、乱序、取消、淘汰及不同执行共享追踪信息。运行 `go test -race ./...`。
- [ ] 在本地隔离的 CPA `v8.1.31` 做最小加载验证：原生 ABI v2 注册、请求放行、空静态页和受保护的只读接口。先证明无凭据读不到数据、有凭据能读，再接入请求列表。不要在生产实例试装。
- [ ] 用本地模拟上游分别跑普通 HTTP、Responses SSE、取消、失败后重试、WebSocket 多轮。记录每种路径可用的**字段名与时序**，确认哪些事件能唯一关联。不要转储完整回调。先打通「请求进行中 → 同行结束」，再补用量。
- [ ] 接入内嵌页面，逐条验证[验收场景](requirements.md)。最后在目标 Linux 架构验证构建、加载、重载及卸载，记录兼容范围和回退步骤。

首个可演示结果：本地模拟请求挂起时，页面上有一条计时中的记录；完成或取消后同一行更新，进行中计数归零。未验证的字段保持空值。

## 上游源码导航

2026-12-18 核对 CPA 标签 `v8.1.31` 对应 `4bcc50d`。目标平台 `linux/amd64`；本机原生构建不等于 Linux 产物。首次引入 SDK 时固定 `github.com/router-for-me/CLIProxyAPI/v8@v8.1.31`，不要直接追 `main`。

| 需要确认的内容 | 对应源码 |
| --- | --- |
| 动态库、入口和内存生命周期 | [插件指南](https://github.com/router-for-me/CLIProxyAPI/blob/v8.1.31/examples/plugin/README_CN.md) · [公共 native 包](https://github.com/router-for-me/CLIProxyAPI/tree/v8.1.31/sdk/pluginabi/v2/native) · [协议](https://github.com/router-for-me/CLIProxyAPI/blob/v8.1.31/sdk/pluginabi/v2/contract.proto) |
| 回调参数和能力声明 | [pluginapi 类型](https://github.com/router-for-me/CLIProxyAPI/blob/v8.1.31/sdk/pluginapi/types.go) · [注册字段](https://github.com/router-for-me/CLIProxyAPI/blob/v8.1.31/internal/pluginhost/rpc_schema.go) |
| 生命周期 | [官方示例](https://github.com/router-for-me/CLIProxyAPI/tree/v8.1.31/examples/plugin/request-lifecycle/go) · [宿主创建与结束请求](https://github.com/router-for-me/CLIProxyAPI/blob/v8.1.31/sdk/api/handlers/handlers_interceptors.go) |
| 用量 ID 与调度 | [UsageReporter](https://github.com/router-for-me/CLIProxyAPI/blob/v8.1.31/internal/runtime/executor/helps/usage_helpers.go) · [元数据键](https://github.com/router-for-me/CLIProxyAPI/blob/v8.1.31/sdk/cliproxy/executor/types.go) · [Usage 转换](https://github.com/router-for-me/CLIProxyAPI/blob/v8.1.31/internal/pluginhost/adapters_usage_translation.go) |
| 菜单与数据路由 | [管理示例](https://github.com/router-for-me/CLIProxyAPI/tree/v8.1.31/examples/plugin/management-api/go) · [宿主路由实现](https://github.com/router-for-me/CLIProxyAPI/blob/v8.1.31/internal/pluginhost/management.go) |

两个容易踩的坑：

- 官方 Go 示例引用 `examples/plugin/internal/bridge`，独立 Go 模块不能直接导入。应通过公共 SDK 适配，不能把示例的相对 `replace` 复制到这里。
- 官方生命周期示例会限流、拒绝请求，本项目不复用这段策略。管理示例中的 `Menu` 会把 GET 路由变成资源入口；敏感数据必须走不带 `Menu` 的管理路由。
