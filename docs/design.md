# 插件设计

基线：2026-12-18 核对的 CPA `v8.1.31`，提交 `4bcc50d0f164888104a1b64a79bb95dd3a459965`。下列接口和默认值是本项目的设计，不是已上线的 CPA 配置。源码入口见[交接文档](handoff.md)。

## 宿主接入

插件 ID `live-monitor`。Go + CGO，使用 `-buildmode=c-shared` 构建，优先验证 CPA 原生 ABI v2。页面随动态库嵌入，不依赖外部 CDN 或独立服务。不要混淆原生 ABI 版本与插件 RPC 的 `schema_version`。

| 回调 | 用途 | 约束 |
| --- | --- | --- |
| `plugin.register` / `plugin.reconfigure` | 声明 `request_interceptor`、`request_lifecycle_plugin`、`usage_plugin`、`management_api` | 同时声明 `request_interceptor_omit_body_before` 和 `request_interceptor_omit_body_after`，核对宿主支持后再启用 |
| `request.intercept_before` | 建立进行中记录，取请求模型、协议、流式标记 | 可能重复；同一生命周期幂等，不申请并发槽位 |
| `request.intercept_after` | 记录选中模型及可用的选择标识、账号索引 | 选择不等于真实发出一次上游请求，不凭回调次数推断重试次数 |
| `request.complete` | 记录终态、状态码和起止时间 | 异步到达；以生命周期结果为准，不能用单次 Usage 失败覆盖最终成功 |
| `usage.handle` | 补充供应商、模型、延迟、用量等已关联字段 | 只复制白名单值，不能保存整个 `UsageRecord` |
| `management.register` / `management.handle` | 分别注册静态页、受保护的只读接口并处理请求 | 菜单只挂到资源页，不挂到数据接口 |

第一版不订阅逐块响应，不在回调中等待 UI 或持有宿主借出的内存。同步拦截返回无修改结果，采集失败也要放行。用测试确认大正文、流式输出和取消行为与关闭插件时一致。

## 事件关联

1. 生命周期 `RequestID` 是主键。`before`、`after` 和 `complete` 合并到同一行。并发从活跃集合计算；重复终态不重复扣减，迟到的开始事件不能复活记录。
2. **Usage 的 `RequestID` 不是可靠的生命周期主键。** 基线 `UsageReporter` 会生成自己的 UUID。将其用于用量事件去重。优先在两端同时提供 `selection_id` / `SelectionID` 时精确关联，并检查可用的 `TraceID` 一致。当默认调度未提供 `selection_id` 时，仅允许在 `TraceID` 全局唯一归属单条生命周期、未发生截断且同一账号在该生命周期中只出现一次的无歧义场景下按 `(TraceID, 账号)` 兜底关联，并在结果中标记 `inferred: true`。一旦检测到多个生命周期共享同一 `TraceID`、同账号重复尝试、混用 `selection_id` 或同一键收到多份用量，立即撤销已挂的兜底用量并阻断后续兜底关联。不按模型或时间猜配。
3. 用量和终态没有固定顺序。允许短时、有容量上限的待匹配集合；匹配不确定则留空，不生成虚假的请求。早期版本可以先只展示生命周期，不把关联失败当作请求失败。
4. `succeeded`、`failed`、`rejected`、`canceled` 分别映射到成功、失败、被拒绝、已取消。清理长期缺少终态的记录时标为未知，区别于宿主确认的失败。完成耗时取生命周期首尾之差，Usage 的 `Latency`、`TTFT` 属于对应执行尝试，不能混用。
5. 已结束记录默认最多 2,000 条；活跃、待匹配、去重索引和单行尝试明细分别设上限与清理策略。容量不足时丢弃观测数据并标记不完整，不阻塞业务。锁内复制必要字段，锁外排序和编码。

首版具体上限：进行中 1,024 条，2 小时未结束标为未知；单行最多 16 次选择；待匹配用量 512 条、30 秒；近期去重与淘汰标记共 8,192 条。事件或查询触发清理，无常驻清扫任务。列表 `status`、`q`、`offset`、`limit` 可选，默认 50 条、最多 100 条。已验证范围见[验证记录](verification.md)。

## 页面与数据接口

| GET 路由 | 内容 |
| --- | --- |
| `/v0/resource/plugins/live-monitor/open` | `Resources` 菜单「实时请求」。仅返回公开的静态 HTML/CSS/JS，不注入凭据或请求快照。 |
| `/v0/management/plugins/live-monitor/requests` | `Routes`，不设置 `Menu`。按状态、搜索词、分页返回脱敏列表，包含 `server_time_ms`、`active_count`、`total`、`items`。 |
| `/v0/management/plugins/live-monitor/detail?id=…` | `Routes`，按不透明行 ID 查询已脱敏详情。仅在打开详情时读取；记录淘汰后提示已过期。 |

宿主按精确路径匹配路由。列表时间使用 Unix 毫秒，时长用毫秒，缺失值用 `null`。限制单次返回条数，不每秒下发全部记录。数据响应设置 `Cache-Control: no-store`。不要直接序列化 SDK 类型、原始元数据、失败正文或错误串；账号只显示别名或不可逆短标识。

## 管理鉴权

CPA 资源路由不经过管理鉴权。插件不读取面板私有存储，只通过受保护的同源请求头发送管理密钥，不放入 URL、日志或静态资源。每次打开都要向 CPA 验证，浏览器不缓存日志数据。

- 默认仅在当前页面内存使用密钥。仅当用户勾选「在此浏览器记住管理密钥」且首次读取列表成功时，才写入同源 `localStorage` 的 `cpa-live-monitor.managementKey`。这是明文存储，同源脚本可读取，与 CPA 面板的登录和退出独立。
- 在安全上下文中自动连接。离开页面只清内存；锁定或收到 401/403 时清空页面并删除匹配的已存密钥。其他使用该密钥自动连接的页面收到存储变更后也要锁定。
- 自动连接时遇到网络错误，允许重试或忘记密钥，不将暂时不可用当作密钥失效。存储不可用时仍允许手动连接；删除失败时提示用户清除网站数据。
