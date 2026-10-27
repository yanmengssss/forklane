# Forklane 后端技术方案

版本：v0.1 / 2026-10-25  
状态：历史整体设计稿；当前已完成作品持久化、版本控制、任务运行时和真实聊天模型接入。剧本、分镜、媒体资产生产及 HTML 导出仍待实现。  
明确选型：Go + Gin，以 baseAgent 为 Agent 基础；第一阶段使用 PostgreSQL。具体落地范围、验证结果和剩余工作见 [后端联调记录](BACKEND_INTEGRATION.md)，以下为完整目标设计，不代表全部功能已经实现。

## 1. 目标与产品边界

输入主题后自动产出剧情 DAG、角色/场景设定、分镜图片、旁白、字幕、片段视频和可独立运行的 HTML 游戏包。画布与右侧角色对话共用作品数据和业务服务，用户不需要操作后台生产步骤。

沿用当前前端布局：无限画布、节点详情浮窗、右侧创作搭档。搭档形象是平台交互身份，不自动成为生成故事的主角。PRD 6.2 中“画布底部对话输入”已被后续确定的右侧对话栏取代。

MVP 采用漫画分镜剪辑视频；连续动作视频是后续供应商能力。首版不做多用户实时协同、支付、社区和自动公开发布。多人同时编辑仍需要乐观锁，不能静默覆盖。

## 2. baseAgent 核查与复用决策

仓库：https://github.com/yanmengssss/baseAgent.git  
当前本地目录：`G:/Forklane/server`（原 `baseAgent`）  
基准提交：`323bb47c5c31bfc547442472214cfae07cc1bedd`（feat:init）。

以下依据实际源码，不把架构文档中的计划当作已实现能力：

| 源码 | 已有能力 | Forklane 的处理 |
| --- | --- | --- |
| `go.mod` | module 为 server-greate；Go 1.26，Gin 1.12.0 | 沿用基线，开发部署优先 amd64；不在设计阶段升级依赖 |
| `internal/app/server.go`、`cmd/server/main.go` | 空 Gin Router、HTTP 进程优雅退出；入口尚未装配 Agent | 在此补 HTTP 控制器、中间件和依赖装配 |
| `internal/agent/agent.go` | Create/Get/Run/Approve、计划摘要、进程内锁 | 复用短程 Agent 用例；不把媒体生产塞进一次 Run |
| `internal/agent/pipeline.go` | 模型前后、工具前后中间件及可选扩展 | 保留可信上下文、参数校验、权限与审计机制 |
| `internal/agent/tool_middleware.go` | 具名结构化工具、作用域、前检、执行后验证、产物引用 | 新增故事业务工具，通过服务执行业务 |
| `internal/adapters/llm/mock.go` | 只有模拟模型回复 | 新增真实模型适配器、结构化输出校验及供应商错误分类 |
| `internal/store/file.go` | 单进程 JSONL 任务快照，写后 Sync | 测试可保留；生产任务及作品迁移 PostgreSQL |
| `RecoverInterrupted` | 把未完成任务置为失败，注明结果可能未知 | 不能当作断点续跑；新增任务恢复与外部状态对账 |
| `internal/agent/services.go` | Memory、Knowledge、Skills、Sandbox 等注入接口 | 按需接入；首版不默认启用通用沙箱和跨作品记忆 |
| `cmd/checkdeps` | 检查部分层间依赖与中间件顺序 | 扩充新 service/pipeline/tools 的依赖检查 |

关键差距：Run 是一次规划、顺序执行计划调用、结果汇报；不是持续重规划的通用 Agent 循环。默认 RunTimeout 为 2 分钟、ToolTimeout 为 30 秒；这不是视频生成的合理生命周期。并发槽和 mutex 只在进程内生效，不提供分布式任务认领。

当前变更工具 Change=true 必须审批，且 RepeatPolicy 要求 never-retry。Forklane 不能把变更工具伪装成只读来绕过它：增加服务端授权策略，区分首次明确发起的生成范围与已有作品的变更提案。已授权首次生成在指定范围内自动推进；批量删除和重构操作先展示提案。授权绑定作品、输入版本和计划摘要，重新规划后重新验证。

仓库原 AGENTS.md 面向运维，且写着暂不开业务接口。用户本轮明确指定将其作为 Forklane 基础，产品范围以此为准；进入实现时更新仓库说明和依赖检查，不引入 SSH/Kubernetes 等无关运维工具。本轮保持克隆仓库源码原样。

采用在 `baseAgent` 同一 Go module 内扩展的方案。其核心包位于 internal，不能从外部独立 module 直接 import；不通过 replace 假装解决 internal 边界。日后若需跨产品共享，再抽公共运行时包并单独管理版本。保留上游 remote 与基准提交，不自动向上游提交或推送。

## 3. 架构与职责

```text
React 画布 / 右侧搭档
    -> Gin HTTP 控制器 (internal/app)
        -> 应用服务 (internal/service)
            -> Agent 短程规划 / 对话 (internal/agent)
            -> 作品与任务领域规则 (internal/domain)
            -> 仓储接口 -> PostgreSQL 实现 (internal/store)
            -> 媒体与模型接口 -> providers/storage/render adapters

独立 Worker -> pipeline 应用编排 -> 同一应用服务
                            -> Provider API / FFmpeg / 文件存储
```

- 控制器负责绑定、格式校验、身份获取、服务调用和 JSON 返回；不直接访问 store、写 SQL 或开启事务。
- service 负责作品用例、权限、业务校验和事务边界；使用 context.Context，不依赖 gin.Context。
- domain 负责实体、状态转换、图约束、条件与效果求值，不依赖 HTTP、队列和数据库。
- store 负责事务机制、CAS、查询、锁与持久化；不决定“是否允许发布/生成”等策略。
- Agent 的工具用接口回调 service；service 通过 AgentRunner 接口启动 Agent，cmd 装配，避免 Go 包循环依赖。
- pipeline 是后台应用编排，和 HTTP 复用服务；API 进程不靠临时 goroutine 承载长任务。

建议新增目录（实现时按需创建，不先建空目录）：

```text
server/
  cmd/server/              HTTP 启动与装配
  cmd/worker/              认领任务、恢复、停止与装配
  internal/app/            路由、DTO、响应、鉴权
  internal/service/        project、conversation、generation、asset、export
  internal/agent/          复用的运行时与中间件
  internal/pipeline/       生成依赖图与后台用例
  internal/domain/         task + story、revision、asset、generation
  internal/tools/          注册故事工具，依赖服务接口
  internal/store/postgres/ 仓储、事务、认领、事件
  internal/adapters/llm/   文本模型
  internal/adapters/media/ 图像、TTS、可选视频供应商
  internal/adapters/render/ FFmpeg/ffprobe
  internal/adapters/storage/ 本地文件 / 后续对象存储
  migrations/             有序 SQL 迁移
  contracts/              OpenAPI、JSON Schema、跨语言规则夹具
```

当前使用 PostgreSQL + pgx + SQL migrations 保存任务和 outbox，Redis 控制并发名额，RocketMQ 传递任务通知。Worker 用状态和执行轮次认领，不持数据库锁等待外部服务；本地默认仍可直接轮询数据库。[PostgreSQL 官方说明](https://www.postgresql.org/docs/current/sql-select.html)

Gin 按已有框架维护路由、绑定与中间件，统一实现 Recovery、错误映射、请求 ID 和认证，不让框架默认错误页打破 JSON 契约。[Gin 官方文档](https://gin-gonic.com/en/docs/)

## 4. 核心数据与版本

首版用关系表保存可查询的对象、任务和资产；剧情文档用版本化 JSONB 保存，避免每次迭代都调整大量剧情字段。初始限制建议 100 个节点、每节点 6 个选项，由配置控制并压测校正。

| 表 | 主要字段和约束 |
| --- | --- |
| projects | id、owner_id、title、theme、settings、head_revision_id、created_at、deleted_at |
| project_revisions | id、project_id、parent_id、schema_version、story_document、content_hash；创建后不可修改 |
| canvas_layouts | project_id、layout_version、positions、viewport；独立于内容版本 |
| conversations / messages | project_id、角色、消息内容、context_snapshot、关联 agent_run / proposal |
| change_proposals | base_revision_id、操作列表、影响范围、摘要、状态、applied_revision_id |
| agent_runs | 保存适配后的 baseAgent Task、版本、消息关联；不等同生成 job |
| generation_runs | project_id、input_revision_id、mode、scope、状态 |
| jobs / job_dependencies | kind、输入摘要、依赖、状态、租约、attempt、外部 ID、next_poll_at、产物 |
| provider_attempts | 提交键、请求摘要、provider、外部任务 ID、已知/未知结果 |
| assets / asset_versions | 逻辑资产、不可变文件版本、hash、类型、尺寸/时长、生成输入版本 |
| asset_bindings | 作品对象的角色/镜头/音轨引用、期望输入摘要、当前已采用版本 |
| project_events | project_id、单调 sequence、类型、对象 ID、版本、时间；用于增量同步 |
| exports | revision_id、冻结 manifest、播放器版本、状态、包 hash、校验报告 |
| idempotency_records | owner、资源范围、请求键、请求 hash、响应资源 ID；唯一约束 |

故事文档包含 startNodeId、variables、characters、locations、nodes、choices、shots；每个对象有稳定 ID。node 类型 scene/ending，choice 包含 sourceId、targetId、text、conditions、effects、memory。镜头包含资产引用、旁白引用与顺序。媒体文件路径不是领域 ID。

编辑请求必须携带 baseRevisionId。服务在同一事务中读取当前 head、验证操作、创建新 revision、CAS 更新 head、记录事件。版本不匹配按用户约定返回 HTTP 400，data.reason=revision_conflict，并附 currentRevisionId；不自动覆盖。前端保留未提交草稿，提供重新加载或重新应用。

布局独立 CAS layoutVersion；拖动不创建剧情版本、不触发媒体失效。撤销/恢复是基于旧内容创建新版本，不能倒拨全局 revision；旧引用资产须仍可用。

媒体产物完成与采用分开：任务输入摘要包括相关文本、参考资产版本、声音、模型配置、提示模板和渲染版本。完成时与当前对象期望摘要比较，一致才原子更新 binding；不一致保存为历史候选，绝不覆盖新编辑。旧视频仍可预览，但标注需要更新。导出默认拒绝混用过期资产。

## 5. 剧情规则与确定性校验

1. 首版故事是 DAG，允许汇合、不允许剧情循环；仅一个明确起点。
2. 编辑草稿允许尚未连接的选项，但标记问题；正式生成媒体前和正式导出前执行严格验证。
3. 所有目标必须属于同一作品；结局不能有出口；非结局须有选项或明确 autoNext。
4. 变量初始支持有界整数和布尔。条件是白名单表达式树，不执行模型输出的 JS、SQL 或 shell。
5. 一次选择顺序固定：用当前状态检查条件 → 从同一旧状态计算全部效果 → 类型/边界校验并 clamp → 写入路线记录 → 进入目标节点。首版仅支持加减/赋值及比较，限制表达式深度。
6. Go 验证器与浏览器播放器各自实现同一契约，以 JSON 输入/输出夹具验证一致性，不能声称跨语言直接共享实现。
7. 拓扑可达不等于条件可达。小规模遍历 (nodeId,state) 并去重，验证结局和无可用选项的死锁；设状态上限与超时，超限输出 incomplete，不冒充全量通过，正式导出前需缩小规模或补充可验证规则。
8. 从中间试玩使用有效前置路径计算状态，或明确采用作者测试状态。当前前端固定初始值的中途试玩不算路线验收。

## 6. 一键生成与任务编排

```text
主题 -> 故事方案与图校验 -> 角色/场景设定 -> 分镜脚本
                                         -> 参考图 -> 镜头图片 --+
                                         -> TTS -> 时间对齐 ----+-> 节点合成
                                         -> 音乐/音效 ----------+    |
                                               媒体验证 <-------------+
                                                  -> 冻结版本 -> HTML 打包 -> 包验收
```

- 用户创建 generation_run，HTTP 200 只表示任务已持久化，返回 runId 和 queued；不代表生成完成。
- Agent 产出结构化故事或工具请求；确定性编排器根据产物建立任务依赖，非模型自己决定数据库任务状态。
- 角色设定冻结后生成参考图，镜头明确引用对应版本；不靠重复文字描述保证角色一致。
- 图片与配音可并行。配音实际长度、分句时间戳是 timing 的依据；无时间戳则加入强制对齐步骤，不能直接把估算时长当真值。
- 每个节点生成一个不可变 timing 文档，记录整数毫秒/帧的画面区间、字幕、旁白和音轨。图片切换、字幕和 FFmpeg 都消费同一时间数据。
- 合成建议固定输出 H.264/AAC MP4，尺寸/帧率随项目配置冻结。音乐来源先支持用户素材或明确可用的库；“未接入音乐生成”不能伪装为已生成全部资产。
- 必需任务全部成功、严格图验证和媒体校验通过才算 run succeeded；可选音效允许按配置省略，记录到 manifest。

### 6.1 状态、重试和恢复

Job 状态：blocked → queued → running → succeeded；失败分 retry_wait / failed / outcome_unknown，取消分 cancel_requested / cancelled。外部等待任务使用 waiting_provider，Worker 不长期占用执行槽。取消无法撤回的外部请求仍须对账，完成后可保存产物但不自动采用。

Run 聚合状态：queued、running、partially_failed、succeeded、cancel_requested、cancelled。前端显示分类型完成数量，动态展开任务时不显示失真的固定百分比。

每次认领获得 lease_owner、lease_until、递增 lease_epoch；心跳续租。提交状态和产物时检查 epoch，过期 Worker 无权回写。外部 API 不在数据库事务内执行。

任务交付按至少一次设计，不承诺跨供应商恰好一次：提交前记录 provider_attempt，能传幂等键则传；有 externalTaskId 则先查状态。提交超时且供应商不支持幂等或查询时，标记 outcome_unknown 等待对账，不盲目重复生成。确认未提交才重试，临时错误指数退避带抖动，次数/截止时间可配置。业务校验错误不自动重试。

首版建议文字并发 2、图片 2、TTS 2、渲染 1，按资源及供应商限制调整。任务执行与资源名额分开记录；资源名额在终态或租约过期时释放。

任务状态、业务更新和 project_event 在同一数据库事务提交。首版轮询事件表，不必额外建立消息中间件；未来队列化再引入事务 Outbox。

## 7. 创作搭档与工具

ConversationService 持久化用户消息和上下文快照，Worker 启动关联 Agent run。可信上下文来自服务端身份与作品归属；nodeId、projectId 仍逐项校验。平台角色人设只影响表达风格，不影响权限、剧情事实或工具范围。

提供少量领域工具：

| 工具 | 行为 |
| --- | --- |
| get_project / get_scene / list_assets | 读取授权范围内的精简上下文 |
| validate_story | 输出结构、条件、缺失引用问题 |
| propose_story_changes | 创建带 baseRevisionId 的变更提案，不直接改画布 |
| apply_story_proposal | 校验授权、摘要、版本，事务应用提案 |
| create_generation_run | 提交限定范围生成任务，立即返回 runId |
| get_generation_run | 查询真实任务进度 |
| create_export | 请求固定版本的导出任务 |

Agent 不直接接触仓储或执行任意 FFmpeg 参数。工具调用业务服务，服务生成受控参数和任务。提案采用类型化操作（新增节点、更新字段、增删选项），不接受任意路径 JSON Patch 修改 owner 或状态。

用户首次点击一键生成即授权明确范围内的生产，服务记录该授权；已有作品自然语言重构默认返回可审阅提案。apply 必须记录操作人，且同一 proposal 只应用一次。范围扩大或提案基准过期时重新评估。

上下文按作品设定、相关节点、邻接关系、资产摘要和最近消息组织；超长用摘要保留来源与版本，不把旧摘要当新事实。聊天文字完成只说明回复完成，生成任务仍通过 runId 展示真实状态。

## 8. HTTP 契约与前端接入

前缀 `/api/v1`。所有业务接口的已处理响应为 `{"code":200,"data":{},"msg":"success"}`，code 等于 HTTP 状态，data 始终是对象。创建、更新、删除、排队均成功返回 200；参数/版本/业务约束错误 400，未登录 401、权限不足 403、不存在 404、内部错误 500。业务错误标识放 data.reason 字符串，不另设数字 code。

| 方法与资源 | 用途 |
| --- | --- |
| POST /projects；GET /projects | 创建、分页查询作品 |
| GET/PATCH/DELETE /projects/:id | 详情、标题设置、软删除并停止待提交任务 |
| GET /projects/:id/revisions/:revisionId | 读取不可变剧情版本 |
| POST /projects/:id/changes | 提交 baseRevisionId + 类型化操作 |
| PUT /projects/:id/layout | 批量保存位置与 baseLayoutVersion |
| POST /projects/:id/imports | 导入旧原型 JSON，异步时返回 importId |
| POST /projects/:id/validations | 指定版本的结构/规则验证 |
| POST /projects/:id/generation-runs | all / missing / selected 模式，指定基准与范围 |
| GET /projects/:id/generation-runs/:runId | 聚合状态、问题、任务计数 |
| POST /projects/:id/generation-runs/:runId/retries | 仅重试明确失败的任务，返回新的尝试关联 |
| POST /projects/:id/generation-runs/:runId/cancellations | 记录停止请求 |
| GET /projects/:id/jobs | 按 runId/status 查询，cursor 分页 |
| POST /projects/:id/conversations | 创建会话 |
| GET/POST /projects/:id/conversations/:conversationId/messages | 消息分页、发送消息并返回 agentRunId |
| GET /projects/:id/proposals/:proposalId | 查看结构化提案和影响 |
| POST /projects/:id/proposals/:proposalId/applications | 应用提案，携带基准版本 |
| GET/POST /projects/:id/assets | 素材列表/受限上传，返回元信息对象 |
| POST /projects/:id/asset-bindings | 采用指定资产版本，检查内容基准 |
| POST/GET /projects/:id/exports | 创建导出任务、列出导出版本 |
| GET /projects/:id/exports/:exportId | 状态、校验报告、下载地址与到期时间 |
| GET /projects/:id/events?after=123&limit=100 | 增量状态，返回 items、nextCursor、hasMore |

所有子资源必须验证归属，不只查询子资源 ID。列表用 data.items 与分页元信息。创建任务、发消息、应用提案、导出支持 Idempotency-Key；作用域为用户+资源+操作，同键同 hash 返回原资源，不同 hash 返回 400。

MVP 用 Axios 轮询 JSON 事件，先不引入 SSE，以保持全部业务 API 的 JSON 契约。活动任务 1–2 秒轮询，无活动降低频率；断线退避。事件有递增 sequence、revisionId、jobId、type；前端忽略重复，先取含 eventCursor 的一致性快照再续读；事件过期返回 400 data.reason=cursor_expired，引导重新取快照。

媒体和 ZIP 通过独立 `/files` 内容服务或对象存储下载地址读取，属于二进制传输，不伪装成 JSON API；需支持视频 Range。业务接口只返回 JSON 元信息与受控 URL。首版媒体私有、下载地址短期有效，导出包内部改为相对路径。

前端新增共享 Axios request、模块 api；页面不直接调用底层请求。保留现有组件布局，用服务响应替换 localStorage；先由用户触发导入本地草稿，原备份保留直到服务端确认。请求失败时继续保留未保存编辑。

## 9. 原型数据迁移

| 当前字段/行为 | 后端映射 |
| --- | --- |
| 所有项目 id=local | 分配独立项目 ID，幂等导入防重复 |
| story 以 start 等键索引 | 稳定 nodeId，显式 startNodeId；保存 legacyId |
| choices 以数组下标生成连线 ID | 分配 choiceId，排序不改变身份 |
| shots 是图片名称数组，允许重复 | 每个出现位置生成独立 shotId，共享相同 assetId |
| mediaId/poster 拼接本地路径 | 导入为不可变 assetVersion，映射旧名称 |
| requires / effect / memory | 完整映射条件、增量和路线记忆，不丢字段 |
| 固定 money/skill/kin/energy，0–7 | 写入作品变量定义、初始值与边界 |
| positions | 独立布局版本，不影响内容摘要 |
| 撤销整份本地对象 | 后端创建恢复 revision，前端仍保留短期编辑历史 |
| 本地模板 / 占位聊天 | 明确标记演示来源；真实 Agent 接通后替换 |

以现有 16 节点、4 结局样例建立迁移夹具，对比所有选项条件、状态变化、镜头顺序、记忆和媒体引用。导入完整样例通过后再接真实生成。

## 10. 媒体存储、合成与导出

开发单机文件存储在配置的 data 根目录，数据库仅存 storageKey，不存 Windows 绝对路径；正式多机部署切换对象存储适配器，API/Worker 必须能访问同一资产。文件以 hash/版本寻址，先写临时文件、校验后原子采用；DB 失败留下的孤儿文件延迟清理。

上传限制体积、类型、数量，解码检查真实格式；外部 URL 下载限制协议、目标网段、重定向、大小和超时。FFmpeg 使用固定可执行文件和参数数组，不走 shell；限制 CPU/内存/时长，字体随部署固定，所有渲染临时文件隔离到 job 目录。

ffprobe 检查音视频流、编码、尺寸和时长，再实际解码验证；有音轨不等于有有效旁白，增加静音/截断检测与抽样试听。字幕不能超出成片，音画误差阈值在夹具中固定。仅取得服务商成功状态不足以标记媒体可用。[ffprobe 文档](https://www.ffmpeg.org/ffprobe.html)

导出先冻结 storyRevisionId、所有 assetVersionId、timing 版本和 playerVersion，再生成 manifest 与 ZIP。资产 GC 必须保留任何 revision、任务、导出仍引用的文件；软删除作品后按保留期清理，不能影响已下载包。

包结构：index.html、player.js、styles.css、story.json、assets/、manifest.json、README。播放器是固定受测试模板，模型生成数据，不生成可执行 JS。标题/字幕按文本渲染，禁止注入脚本。包不含密钥、内部路径、日志或过期签名 URL。

正式导出需：严格图验证完整通过、必需资产匹配输入且可解码、所有引用存在、hash 一致、独立静态 HTTP 服务可播放并走到结局。玩家端不连接创作服务或模型；存档使用 exportId/schemaVersion 隔离。不承诺 file:// 双击播放。

## 11. 部署、观测与验证

本地：Go API + Go Worker + PostgreSQL + 本地媒体根目录 + FFmpeg；前端继续使用 Vite，代理 /api，生产使用同源反向代理。基线 Go 环境当前检测为 go1.26.1 windows/386，后续正式开发建议核实并使用 amd64 工具链。当前不安装数据库、不启动新后端服务、不修改现有前端。

单机首版也通过服务端固定本地身份形成 TrustedContext；仅监听回环地址。开放远程访问前接正式认证、作品归属检查和会话防护，不能接受请求体提供的 UserID/权限。凭据只在服务端配置，不写入模型上下文、项目 JSON 或导出包。

记录 projectId/runId/jobId/attempt/traceId，日志脱敏。观测任务排队时间、供应商耗时、重试、未知结果、失败原因、媒体校验和导出成功率。API 和 Worker 的存活与就绪分开；关闭进程时停止认领并释放/等待租约。

验证重点：

- 领域测试：图循环、悬空引用、条件死锁、状态边界、Go/JS 夹具一致。
- 服务集成：CAS 冲突、重复提交、提案重复应用、晚到产物不覆盖、项目越权。
- Worker 故障注入：提交后崩溃、未知外部结果、租约过期双执行、供应商超时/限流、取消后完成。
- 媒体夹具：短/长旁白、中文字体、空字幕、音轨缺失、损坏文件、镜头复用。
- 端到端：输入主题到真实成品、关闭页面恢复、单镜头重生成、静态包离线于平台播放、移动端试玩。
- 基线检查：gofmt、go vet ./...、go test ./...、go run ./cmd/checkdeps；没有测试用例时编译通过不代表行为已验证。

## 12. 实施顺序与待定项

1. **基础接入**：完善仓库范围说明、配置、Gin 契约、PostgreSQL、项目/版本/布局、样例导入；验收保存重开与冲突处理。
2. **可恢复任务**：jobs、租约、事件、幂等、Worker、假供应商故障注入；验收重启恢复与晚到结果隔离。
3. **真实文本与搭档**：真实 LLM 适配、故事 Schema、提案工具和应用；验收主题生成有效图、聊天修改可追踪。
4. **资产生产**：参考图、分镜、TTS、时间对齐、FFmpeg；先短篇端到端，再扩展节点规模。
5. **独立交付**：固定播放器、manifest、ZIP、状态规则夹具与浏览器验收；通过后再扩大并发。

每阶段都交付可操作闭环，不用“所有服务已搭建”代替作品可玩。当前图片任务使用单独配置的 OpenAI 兼容图像接口，视频任务将已生成图片通过 FFmpeg 剪辑为 MP4；生成文件尚需调用方确认采用。AI 动态视频、TTS、配音时间戳、音乐来源和目标时长仍需在接入前确定。通过 provider 接口隔离选择，不因此阻塞项目保存、样例导入和任务基础层。

本方案优先确定 Go + Gin + 现有 baseAgent 的复用路径，不引入新 Agent 框架、微服务集群或多 Agent 分工。后续变更采用有依据的技术决策记录。

## 13. 本轮落地记录

- 当时 baseAgent 克隆在 `G:/Forklane/baseAgent`；当前已迁移到 `G:/Forklane/server`，origin 保持上游。
- 实际执行 go test ./...：所有包可编译，输出均为 no test files；不代表已有行为测试覆盖。
- 实际执行 go vet ./...：通过。
- 实际执行 go run ./cmd/checkdeps：dependency boundaries OK。
- 本轮仅新增技术方案并克隆基础仓库；未实现业务接口、未配置真实模型、未启动数据库或后端服务。
