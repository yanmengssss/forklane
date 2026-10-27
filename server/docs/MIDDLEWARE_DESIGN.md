# Agent 中间件设计

状态：DeerFlow 完整链的对照基线；本项目已有运维 Agent 基线，并新增可选 Docker 沙箱、文件记忆、外部策略和模型错误处理。尚未实现完整 DeerFlow 中间件链，也未接入 Gin、真实模型或业务工具。本节根据 2026-09-29 查阅的 [DeerFlow 官方中间件文档](https://github.com/bytedance/deer-flow/blob/main/frontend/src/content/en/harness/middlewares.mdx)、[共享运行时装配源码](https://github.com/bytedance/deer-flow/blob/main/backend/packages/harness/deerflow/agents/middlewares/tool_error_handling_middleware.py)和[主 Agent 装配源码](https://github.com/bytedance/deer-flow/blob/main/backend/packages/harness/deerflow/agents/lead_agent/agent.py)整理，保留名称与顺序，职责说明由本项目重新表述。官方文档给出 22 个主链位置，其中第 1 位包含一组运行时中间件；源码还包含文档主表未单列的条件组件。

## 边界

`检查 → 制订计划 → 等待确认 → 执行 → 验证 → 汇报` 是**任务工作流**，不是中间件。中间件处理身份、输入净化、工具授权、审计和错误处理等横切规则。Gin middleware 只处理 HTTP 请求；Agent middleware 随任务运行，不能依赖 Gin。当前空路由服务尚未接入 HTTP 中间件。Agent 中间件在 `internal/agent/pipeline.go` 注册固定顺序，运行、模型和工具钩子分别实现于同目录文件。

## DeerFlow 主 Agent 的完整主链

下表按 DeerFlow 官方文档的**注册位置**排列。某些位置按配置启用；第 17、18 位是扩展插槽，不是固定的内置类。`after_model` 等钩子的实际执行方向由其框架决定，不能把表中注册顺序简单理解为所有钩子的调用顺序。

| 位置 | DeerFlow 中间件或插槽 | 主要作用 | 本项目现状 |
| ---: | --- | --- | --- |
| 1 | Runtime middlewares | 输入、工具结果、会话、容器、授权、收据及错误处理；见下表展开 | 部分能力已有，整体未移植 |
| 2 | `DynamicContextMiddleware` | 注入当前日期和可选记忆上下文 | 仅有环境与时间注入 |
| 3 | `SkillActivationMiddleware` | 根据明确的技能调用激活技能内容 | 已有任务级显式激活和目录接口；尚无具体 Skills |
| 4 | `SkillToolPolicyMiddleware` | 按当前激活技能限制其工具可见性与执行 | 已按任务快照限制可见工具并在执行点复核 |
| 5 | `DurableContextMiddleware` | 在压缩前保存可持续使用的摘要、委派和技能引用 | 压缩前保留计划、审批和动作结构化副本；尚无委派和技能引用 |
| 6 | `SummarizationMiddleware` | 压缩较早会话并保存摘要 | 可选摘要提供方已接入；无提供方时仍用确定性裁剪 |
| 7 | `TodoMiddleware` | 计划模式中的结构化待办状态 | 已持久化计划动作及其执行状态 |
| 8 | `TokenUsageMiddleware` | 记录模型调用的 token 用量 | 已有累计用量记录 |
| 9 | `TitleMiddleware` | 自动生成会话标题 | 已从任务输入确定性生成标题；尚非模型生成 |
| 10 | `MemoryMiddleware` | 跨会话读取记忆并排队写入更新 | 可选文件记忆已接入读写；尚无异步写队列 |
| 11 | `ViewImageMiddleware` | 在视觉模型可用时向模型注入图像内容 | 未实现 |
| 12 | `DeferredToolFilterMiddleware` | 延迟工具发现时隐藏尚未提升的工具 schema | 已支持任务级工具提升、可见性过滤与执行点复核 |
| 13 | `SystemMessageCoalescingMiddleware` | 合并面向模型提供方的系统消息 | 已合并输入中的系统消息；提示词系统尚未接入 |
| 14 | `SubagentLimitMiddleware` | 限制子 Agent 并发量与单次运行总量 | 未实现 |
| 15 | `LoopDetectionMiddleware` | 终止重复且无进展的工具调用循环 | 有简化的重复调用检测 |
| 16 | `TokenBudgetMiddleware` | 强制单次运行 token 上限 | 本项目已取消累计 token 与成本预算，未装配 |
| 17 | Custom middlewares | 调用方传入的自定义中间件 | 已提供进程内自定义校验钩子插槽 |
| 18 | Configured extension middlewares | 配置或插件贡献的中间件 | 已提供配置注入的进程内校验钩子插槽；尚无插件加载器 |
| 19 | `TerminalResponseMiddleware` | 处理空的终态答复 | 已对空答复重试一次，并在仍为空时生成兜底答复 |
| 20 | `ModelLengthFinishReasonMiddleware` | 识别输出长度截断并记录停止原因 | 已记录截断并阻止后续工具执行 |
| 21 | `SafetyFinishReasonMiddleware` | 模型因安全原因终止时抑制工具执行 | 已识别常见安全停止原因并阻止工具执行 |
| 22 | `ClarificationMiddleware` | 将澄清请求交给用户；注册在链尾 | 有任务暂停能力，尚无澄清工具协议 |

### 第 1 位：共享运行时链展开

官方页面把运行时链压缩为一项。下面依据当前[共享运行时装配源码](https://github.com/bytedance/deer-flow/blob/main/backend/packages/harness/deerflow/agents/middlewares/tool_error_handling_middleware.py)展开其内部注册顺序。`条件`表示只有配置、能力或运行模式满足时才加入；因此某次实际运行不会同时拥有下表所有项。

| 顺序 | 运行时中间件 | 启用条件与职责 | 本项目现状 |
| ---: | --- | --- | --- |
| R1 | `InputSanitizationMiddleware` | 默认；清理进入模型的外部输入 | 有简化的角色标记清理与数据标记 |
| R2 | `KnowledgeScopeMiddleware` | 默认；限制知识内容的适用范围 | 可选知识提供方已接入，按可信用户与环境复核范围 |
| R3 | `ToolOutputBudgetMiddleware` | 默认；约束工具输出大小 | 已有字节上限 |
| R4 | `ToolResultSanitizationMiddleware` | 默认；净化不可信工具结果 | 有基础净化与脱敏 |
| R5 | `PiiRedactionMiddleware` | 条件：PII 脱敏开启；在后续处理前遮蔽个人信息 | 可选基础邮箱和手机号脱敏；不覆盖全部 PII 类型 |
| R6 | `ThreadDataMiddleware` | 默认；准备会话作用域的数据 | 仅有任务状态加载 |
| R7 | `UploadsMiddleware` | 条件：入口允许上传；处理会话上传文件 | 未实现 |
| R8 | `SandboxMiddleware` | 默认装配；取得并释放隔离执行环境，可由容器等执行环境承载 | 可选 Docker 容器租约已实现；尚未为具体工具接入容器执行 |
| R9 | `DanglingToolCallMiddleware` | 条件：需要修补缺失的工具结果消息 | 已把无终态动作标为结果未知并停止自动重放；当前没有聊天消息修补协议 |
| R10 | `LLMErrorHandlingMiddleware` | 默认；在模型边界处理模型错误或空停止 | 已净化和记录模型异常；尚无恢复重试 |
| R11 | `ToolReceiptMiddleware` | 条件：工具收据开启；包住工具调用形成证据账本 | 有动作审计收据，格式不同 |
| R12 | `ArtifactResolutionMiddleware` | 条件：工具产物句柄解析开启；执行前解析参数里的句柄 | 可选解析器已接入，解析后重验 schema 与作用域，并记录原始及解析后参数摘要 |
| R13 | 授权用 `GuardrailMiddleware` | 条件：授权提供方开启；在工具执行点拦截越权调用 | 有执行点复核，尚无可插拔提供方 |
| R14 | 外部策略用 `GuardrailMiddleware` | 条件：显式策略提供方开启；独立执行额外策略 | 可选策略接口已在工具执行点接入 |
| R15 | `SandboxAuditMiddleware` | 默认装配；审计沙箱内文件和命令活动 | 未实现 |
| R16 | `ReadBeforeWriteMiddleware` | 条件：读后写策略开启；阻止未读取当前版本即写入 | 可选要求任务内先有同目标已验证只读动作；版本新鲜度仍由工具前置检查保证 |
| R17 | `ToolProgressMiddleware` | 条件：工具进度开启；跟踪工具阶段和进度 | 已记录工具开始、失败与验证完成事件；没有细粒度百分比进度 |
| R18 | `ToolErrorHandlingMiddleware` | 默认；把工具异常整理为可消费的错误结果 | 有错误分类，协议不同 |
| R19 | `ArtifactCaptureMiddleware` | 条件：工具产物开启；提取结果中的产物元数据 | 结构化工具结果可返回受限产物元数据并持久化到动作收据 |

主 Agent 在共享运行时链之后还可能按条件插入 `ToolPromotionAuditMiddleware`、MCP 路由中间件、`DeferredToolFilterMiddleware`；它们负责延迟工具提升的审计、路由和可见性。这些不在官方 22 位主表中单列，当前项目均未实现。[主 Agent 装配源码](https://github.com/bytedance/deer-flow/blob/main/backend/packages/harness/deerflow/agents/lead_agent/agent.py)是这些条件插入点的依据。

### 顺序约束与子 Agent

- 运行时包装层先处理外部输入和工具结果，再进入会话与容器层；工具收据包住授权、沙箱审计、读后写、进度和工具错误处理，才能记录短路返回。
- `ThreadDataMiddleware` 必须先于上传与沙箱初始化；`DurableContextMiddleware` 先于摘要压缩；澄清中间件注册在主链末尾。DeerFlow 的 `after_model` 钩子按框架规则逆注册顺序调用，Go 版不能直接照抄列表迭代方向。
- DeerFlow 子 Agent 有独立的精简链：共享运行时能力之外，按配置加入技能激活和工具策略、延迟工具过滤、循环与 token 预算、安全停止、持久上下文和摘要；通常不含主 Agent 的标题、记忆与澄清尾部。本项目当前没有子 Agent，不存在这条运行链。

## 本项目现有 19 项中间件：钩子与固定顺序

| 钩子 | 顺序 | 中间件 | 职责 | 首版 |
| --- | ---: | --- | --- | --- |
| `BeforeRun` | 1 | `TrustedContext` | 由服务端注入用户、环境、权限；拒绝客户端覆盖 | 必须 |
| `BeforeRun` | 2 | `TaskState` | 加载任务、会话、已完成动作，建立可恢复状态 | 必须 |
| `BeforeRun` | 3 | `RunDeadline` | 设置单次运行超时，不限制累计 token、费用或调用次数 | 必须 |
| `BeforeModel` | 4 | `InputSanitization` | 标记外部日志/仓库内容为数据，过滤伪造系统角色 | 必须 |
| `BeforeModel` | 5 | `DynamicContext` | 注入当前环境、时间和允许使用的运维能力 | 必须 |
| `BeforeModel` | 6 | `ToolVisibility` | 仅向模型展示当前用户和环境可用的工具 | 必须 |
| `BeforeModel` | 7 | `ContextCompaction` | 长会话压缩；保留计划、审批和动作结果等结构化状态 | 后续 |
| `AfterModel` | 8 | `TokenUsage` | 记录 token、费用与模型调用次数，不据此终止任务 | 必须 |
| `AfterModel` | 9 | `LoopDetection` | 检测重复无进展的工具调用并终止循环 | 必须 |
| `BeforeTool` | 10 | `ToolArgumentValidation` | 以工具 schema 校验参数和目标资源 | 必须 |
| `BeforeTool` | 11 | `ToolAuthorization` | 在执行点复核身份、权限、环境、审批和计划摘要 | 必须 |
| `BeforeTool` | 12 | `ToolIdempotency` | 根据动作 ID 与目标状态防止重复变更 | 必须 |
| `AroundTool` | 13 | `ToolTimeout` | 单工具超时、取消和并发限制 | 必须 |
| `AfterTool` | 14 | `ToolOutputBudget` | 限制日志、事件和命令输出大小 | 必须 |
| `AfterTool` | 15 | `ToolResultSanitization` | 脱敏凭据；把外部文本按不可信数据交给模型 | 必须 |
| `AroundTool` | 16 | `ToolAuditReceipt` | 持久化调用参数摘要、目标、结果、耗时和证据引用 | 必须 |
| `OnToolError` | 17 | `ToolErrorHandling` | 统一错误类型；区分可重试、需澄清与需人工处理 | 必须 |
| `AfterModel` | 18 | `TerminalResponse` | 空最终答复或截断时给出明确任务状态，不重复执行工具 | 必须 |
| `AfterModel` | 19 | `Clarification` | 将缺参或歧义转为用户问题，并暂停任务；始终在链尾 | 必须 |

表中职责可由较少的 Go 组件实现，但每项行为都要单独验证。顺序是逻辑顺序：`AroundTool` 包住工具调用，审计收据在成功与失败两条路径都生成。模型只看到经过净化和大小限制的工具结果；授权必须在实际工具调用点再次检查，不能只靠隐藏工具 schema。

## 完整链的落地要求

本项目保留当前 19 项运维护栏，同时将上面的 DeerFlow 完整链作为后续中间件能力清单。可选组件按配置和实际能力启用，未实现项必须明确保持“未实现”，不能以空中间件冒充已支持。

1. **当前基线：**运行、模型和工具三组钩子已覆盖本项目 19 项职责；`ContextCompaction` 目前是确定性文本裁剪，不等价于 DeerFlow 的摘要中间件。
2. **补齐运行时层：**先定义会话、上传、隔离执行环境、模型错误恢复和工具消息协议，再接入沙箱、审计、工具收据、产物句柄和外部策略；授权与幂等仍在执行点复核。
3. **补齐主 Agent 层：**依次接入技能激活及策略、持久上下文及摘要、待办、标题、记忆、图像、延迟工具发现、系统消息合并、子 Agent 限额和终态原因处理；每项保留官方的条件开关及顺序约束。
4. **补齐扩展与子 Agent 链：**只有在插件和子 Agent 能力真实存在后才启用相应插槽，并为主链与子链分别维护顺序检查。当前 Gin 服务不接入任何一条 Agent 链。

## 验收

- 伪造的用户文本、Pod 日志或仓库文件不能改变身份、权限、目标环境和审批状态。
- 工具列表过滤后，仍在 `BeforeTool` 对直接或伪造调用执行授权复核。
- 重试、服务重启和客户端断开不会让同一变更动作重复执行。
- 超时、工具错误、空模型答复和反复调用都生成可查询的任务事件与审计记录。
- 中间件顺序有自动检查；任务工作流与中间件分别测试。
- 声称与 DeerFlow 完整链对齐之前，逐项核对上面 22 个主位置及运行时展开项的启用条件、钩子方向和缺省行为；缺失功能不得只靠名称占位。
