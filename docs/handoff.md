# 开发交接

项目仅实现 **实时请求日志**。首版已在本地隔离实例验证，未操作线上环境。构建与版本流程见[开发与发布](development.md)，复现步骤和未验证范围见[验证记录](verification.md)。

## 首版进度

- `internal/monitor/` 使用合成事件和可控时钟测试并发、重复、乱序、取消、淘汰和共享追踪信息的独立执行。
- 在 CPA `v8.1.31` 上验证了 ABI v2 注册、请求放行、静态资源与管理数据鉴权隔离，以及禁用、重新启用和卸载。
- HTTP、Responses SSE、取消、失败切换账号和 WebSocket 多轮通过模拟上游验证。默认调度未提供可唯一关联用量的选择 ID，不能据此推测 Token 或首 Token 延迟。
- 已验证本地页面交互和 Linux amd64 打包产物。真实管理面板整站联调、其他宿主版本和生产负载不在验证范围内。

## 上游源码导航

2026-12-18 核对 CPA 标签 `v8.1.31` 对应 `4bcc50d`。目标平台 `linux/amd64`；本机原生构建不等于 Linux 产物。公共 SDK 固定为 `github.com/router-for-me/CLIProxyAPI/v8@v8.1.31`，不要直接追 `main`。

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
