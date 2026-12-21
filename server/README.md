# Forklane backend / baseAgent

基于 `yanmengssss/baseAgent`，保留 Go module `server-greate`。当前提供 Go + Gin API、PostgreSQL 作品与任务存储、独立 Agent Worker。

默认入口现为 MCP 创作，协议地址 `/mcp`；连接凭据、独立交付物、工程包与新接口见 [MCP 使用说明](MCP.md)。内部聊天默认关闭，仍保留历史兼容代码与下文原有流程说明；需要时对 API 和 Worker 同时设置 `FORKLANE_LEGACY_CHAT=1`。媒体 Worker 不依赖聊天/Jev 配置。

MCP 创作前[按阶段读取 Skill](MCP.md#按阶段读取-skill)，在提交剧情、保存资料和生成媒体时传入对应的 `rulesVersion`。本机开发启动脚本支持修改 Skill 后直接读取新版。

剧情容量：单部作品最多 1000 个节点（包含结局），单次局部修改最多 1000 项新增/替换与删除；局部修改合并后仍检查作品总数。完整保存与独立校验共用 `internal/domain/workspace/MaxStoryNodes`。请求体大小限制和 50000 次状态遍历保护保持不变。

## 启动

### 独立账号与发号

网页只提供邮箱密码登录。管理员在有数据库访问权限的终端发号或重置密码。在仓库根目录运行以下 PowerShell 命令，按提示输入两次密码。密码至少 8 个字符，最多 72 字节。

```powershell
# 新账号自动分配新的用户 ID
./server/scripts/account.ps1 -Email writer@example.org -Name "编剧"

# 仅在首次迁移旧账号时，使用经核实的原作品 owner_id
./server/scripts/account.ps1 -Email existing@example.org -Owner "已有作品的原用户 ID"

# 重置密码，同时让该账号已登录的所有浏览器重新登录
./server/scripts/account.ps1 -Email writer@example.org -Reset
```

在 `server` 目录下也可指定 `DATABASE_URL` 后运行 `go run ./cmd/account -email writer@example.org`，可选 `-name`、`-owner` 或单独加 `-reset`。命令自动应用迁移，支持从标准输入读取一行密码。密码不通过命令参数传入。发号时邮箱忽略大小写，邮箱或用户 ID 重复均拒绝写入。旧作品和 MCP 凭据按原用户 ID 关联，浏览器密码重置不撤销独立的 MCP 凭据。

未指定 `DATABASE_URL` 时启动脚本优先读取 `forklane-postgres` 的本机 IPv4 端口映射，未检测到时使用 54329。

本地默认模式直接从 PostgreSQL 认领任务；启用 Redis 并发名额和 RocketMQ 投递时，运行 `./scripts/start-backend.ps1 -Queue`，脚本会启动 PostgreSQL、Redis、RocketMQ，以及 API、dispatcher、worker。该模式默认全局同时运行 4 个任务、单用户 2 个；可用 `FORKLANE_QUEUE_GLOBAL_LIMIT` 和 `FORKLANE_QUEUE_USER_LIMIT` 调整（1–32）。`REDIS_URL` 和 `ROCKETMQ_NAMESRV` 可覆盖本地地址。MQ 中只传任务 ID 与执行轮次，任务内容和结果仍以 PostgreSQL 为准。`./scripts/stop-backend.ps1` 停止三个 Go 进程，不删除容器数据。

队列模式处理聊天、`validate`、图片和分镜剪辑视频任务。任务放行和 MQ 发送意图在同一 PostgreSQL 事务提交，发送失败由 outbox 重试，MQ 重复投递由执行轮次与状态 CAS 拦截。Redis 不保存任务正文或最终状态。图片由 `image` 模型配置生成 PNG；视频将当前作品版本中已完成的 1–64 张图片任务按顺序剪辑为 H.264 MP4，传统逐镜模式每张展示 1–10 秒，多轨模式按毫秒计时。视频渲染优先使用系统 FFmpeg，未安装时使用 Docker FFmpeg 镜像；可通过 `FORKLANE_FFMPEG` 和 `FORKLANE_FFPROBE` 指定本机可执行文件。

### OSS 存储

API 与 Worker 共用 BaseServer 和七牛云存储。生成、单媒体导入、工程包恢复及 HTML 导出均在上传、登记和 SHA-256 回读校验后发布。媒体任务只持久化对象键 `job.result.objectKey` 和鉴权接口地址。对象键按所有者、作品、任务及内容摘要隔离，旧任务重试不会覆盖新内容。任何存储错误都会中止发布。服务端不保存媒体文件或磁盘缓存。FFmpeg 和 Edge TTS 使用随任务清理的临时工作目录。工程包按请求在内存打包，下载时由客户端自行保存。

- `storage.baseUrl` 为文件服务入口，`storage.appId` 和 `storage.bucket` 必填。`FORKLANE_STORAGE_BASE_URL` 可临时覆盖入口。需要 BaseServer 能签发直传凭证、登记对象并解析键。
- 设置 `storage.region` 或 `FORKLANE_OSS_REGION` 后使用七牛 S3 签名直读。华南区填写 `cn-south-1`，按需设置 `storage.s3Bucket`。服务进程从 `FORKLANE_OSS_ACCESS_KEY` 和 `FORKLANE_OSS_SECRET_KEY` 读取凭据。未设置区域时使用 BaseServer 返回的有效下载地址。两种模式都只读云端。详见 [七牛 S3 服务域名](https://developer.qiniu.com/products/kodo/development-guidelines/aws-s3-compatible/0-s3-access-domainname)。
- 本机有已配置的 ye-base 开发环境时，可在忽略的 `.run/oss.local.json` 中填入 `{"baseRoot":"F:/ye-base","region":"cn-south-1"}`。`scripts/start-backend.ps1` 在非集群且未指定入口时加载它，需要已完成迁移的本地数据库、Python 虚拟环境及该服务的 `.env`。脚本仅启动缺失的服务。配置文件中只放路径和地区。
- `storage.audioPresets` 可将 `bgm/tense`、`ambience/rain` 等预设映射到已登记的 MP3、M4A、WAV 对象键，单文件不超过 32 MiB。未配置的预设按原算法合成，配音和音轨试听也会上传并校验。
- 历史文件可用 `go run ./cmd/migrateoss -project <项目ID> -media-dir <旧媒体目录> -export-dir <旧导出目录>` 预览。需要 `DATABASE_URL`，加 `-apply` 后才上传并更新对象键。工具跳过已有键或外部地址，不删除原件。只在这个工具中兼容旧目录变量。
- 真实云端联测使用隔离数据库 schema。显式设置 `DATABASE_URL`、`FORKLANE_CONFIG`、`FORKLANE_TEST_LIVE_OSS=1` 后运行 `go test -count=1 ./internal/store/postgres -run '^TestMCPDatabaseWorkflow$'` 会上传测试对象。额外设置 `FORKLANE_TEST_VIDEO_RENDER=1` 后包含真实 FFmpeg 渲染与 Range 校验。

任务成功后 `job.result.fileUrl` 提供受登录保护的文件接口，MP4 支持 HTTP Range。OmniaKey 图片任务以本地媒体任务 ID 派生稳定幂等键，创建请求中断后重试可复用供应商任务；填写 `image.key` 后才会真实调用 `gpt-image-2.5-flare`。生成文件目前不会自动写回作品的 `poster` 或 `mediaId`，由调用方确认后采用。

单文件 HTML 导出保存在 OSS。`POST /api/v1/projects/:id/exports` 接收 `{ "revisionId": "..." }`，返回 `{ "export": { "id", "revisionId", "size" } }`；`GET /api/v1/projects/:id/exports/:exportId/file` 打开 HTML，加 `?download=1` 下载。两个接口都验证登录和作品归属。导出只接受当前已保存且通过完整剧情校验的版本，内嵌当前版本的成功媒体任务，媒体原始总量上限 256 MiB；仅有外部封面而无可内嵌媒体的片段会提示补全。导出 HTML 沿用 `forklane-life` 的全屏播放器、选择和人生手记布局，可脱离创作 API 运行；当前不提供公开链接。

推荐在 Forklane 根目录执行 `./server/scripts/start-backend.ps1`；或进入 `server` 目录并准备 PostgreSQL 后分别运行：

Windows 启动脚本在未显式设置 `HTTPS_PROXY` 时，读取系统对 Jev 地址的代理设置并仅传给 Worker。直接运行 `go run ./cmd/worker` 时需自行提供相同的网络环境。

```powershell
$env:DATABASE_URL='postgres://forklane:forklane_local_dev@127.0.0.1:54329/forklane?sslmode=disable'
go run ./cmd/server
# 在第二个终端设置相同 DATABASE_URL
go run ./cmd/worker
```

Go 版本为 1.26；启动时自动执行嵌入的 SQL 迁移。API 默认 `127.0.0.1:8080`。k3s 部署设置 `FORKLANE_CLUSTER_MODE=1` 和 `LISTEN_ADDR=0.0.0.0:8080`，通过 ClusterIP Service 与前端反向代理访问；浏览器 Host 和 Origin 只接受 `auth.publicOrigin` 指定的公开地址。Forklane 在 PostgreSQL 中验证独立会话，按账号的 `userId` 隔离作品。本地默认数据库凭据仅用于开发，集群使用独立数据库用户和 Secret，见 [k3s 部署说明](../deploy/k3s/README.md)。

## 分层

- `internal/app`：Gin 路由、绑定、传输校验、响应和错误映射。
- `internal/service`：作品和任务用例、授权、编排。
- `internal/domain`：剧情、版本、任务状态及业务规则。
- `internal/store/postgres`：事务、锁、幂等记录、历史版本和持久化。
- `internal/pipeline`：PostgreSQL 任务调度、Worker 租约、任务执行和 Agent 调用。
- `internal/bootstrap` 与 `cmd`：数据库迁移和依赖装配。
- `internal/agent`：原基础 Agent 框架；聊天 Worker 注入 OpenAI 兼容模型和内嵌创作技能。美术、分镜、视频职责的已校验交付物分别通过受限 Agent 工具提交媒体任务。

## API

统一前缀 `/api/v1`，JSON 响应 `{code:200,data:{},msg:"success"}`；code 与 HTTP 状态一致。创建、更新、删除、入队成功均为 200。版本冲突为 400，data.reason 提供可读原因。

| 资源 | 方法及路径 |
| --- | --- |
| 健康状态 | GET `/health` |
| 账号登录 | POST `/auth/login`，GET `/auth/me`，POST `/auth/logout` |
| 图片 | GET `/images/upload-token?ext=png`，POST `/images`，GET `/images?key=...` |
| 作品 | GET/POST `/projects`，GET/DELETE `/projects/:id` |
| 内容与布局 | POST `/projects/:id/changes`，PUT `/projects/:id/layout` |
| 历史与校验 | GET `/projects/:id/revisions/:revisionId`，POST `/projects/:id/validations` |
| 事件 | GET `/projects/:id/events?after=0&limit=100` |
| 对话 | GET/POST `/projects/:id/conversations` |
| 消息 | GET/POST `/projects/:id/conversations/:conversationId/messages`；POST 的 `context` 可指定 `scope: "node"` 与 `nodeId`，或 `scope: "all"`；`task: "storyboard"` / `"video"` 固定生成职责 |
| 对话回退 | POST `/projects/:id/conversations/:conversationId/restorations`，请求体 `{ "messageId": "..." }`，携带 `Idempotency-Key` |
| 任务 | GET `/projects/:id/jobs`，GET `/projects/:id/jobs/:jobId` |
| 对话过程 | GET `/projects/:id/jobs/:jobId/progress`，GET `/projects/:id/jobs/:jobId/progress/stream` |
| 停止对话 | POST `/projects/:id/jobs/:jobId/cancellations` |
| 异步校验 | POST `/projects/:id/generation-runs`，`mode: validate` |
| 异步图片 | POST `/projects/:id/generation-runs`，`mode: image`，`prompt` 必填 |
| 分镜视频 | POST `/projects/:id/generation-runs`，`mode: video`，`imageJobIds` 和 `secondsPerImage` 必填 |
| 生成文件 | GET `/projects/:id/generation-runs/:jobId/file` |
| 取消/重试 | POST `/projects/:id/generation-runs/:jobId/cancellations` 或 `/retries` |

美术设定和独立资产生成职责分别从 `imagePrompts` 与 `assetPrompts` 提交资产图片；分镜镜头的 `imagePrompt` 提交节点图片任务；视频职责的 `videoPlans` 引用当前版本已完成的图片任务，提交剪辑视频。媒体任务的 `input.sourceJobId`、`assetId`、`assetKind`、`assetName`、`nodeId`、`shotId` 记录来源、资产身份和镜头身份，聊天任务的 `result.mediaJobs` 返回已入队任务。资产任务写入时，同一事务将提示词和资产关联保存到 `fl_art_asset_images`，因此排队中的资产也可查询。Agent 提交成功即完成，不等待媒体执行；任务中心只展示图片、视频队列。当前视频处理器为图片剪辑，AI 连续动作视频供应商尚未接入。

分镜请求会按服务端确认的范围校验：选择一个节点时由分镜模型根据该节点剧情决定镜头数量和内容，并提交 2–12 个镜头的图片任务；选择整个作品时一次请求在 Worker 内以最多三个并发模型调用逐节点制作分镜，覆盖当前版本所有节点（含结局），逐节点校验后提交图片任务。每个镜头同时交付 `shotId`、`subtitle` 和 `durationSeconds`（1–10 秒），随图片任务持久保存；画布分镜图库可检查字幕与时长。视频计划按 `shotId` 排序并引用同批已完成图片，逐镜沿用其字幕和时长；视频编码按逐镜时长拼接，并将字幕按镜头时间烧录进 MP4：720p 画面使用底部居中白字、深色描边和阴影，中文字体为随服务打包的 Noto Sans CJK SC（SIL OFL 1.1）。新视频结果的 `captionsBurned` 标明字幕已烧录，试玩播放器不再重复叠字；旧视频仍由播放器按时间叠加字幕。旧图片没有时长时继续使用 4 秒，没有字幕时不显示字幕。父任务进度会记录各节点的分镜开始、完成和图片提交，失败或停止后仍可展开查看已保存步骤。重试时相同分镜批次复用媒体任务，重新生成的分镜使用新的 `batchId`，节点展示及视频选图只取同一批镜头。自动规划节点视频要求每节点至少两张当前版本、同节点已完成的分镜图片；全作品视频请求要求覆盖所有节点。界面按节点展示当前版本的镜头图和剪辑视频；素材明确标记模拟状态。`GET /projects/:id/jobs` 当前按时间倒序最多返回 1000 条任务，超过上限的历史任务仍需通过任务 ID 查询。

美术资产库按持久化图片关联的 `kind`（人物、场景、物品）、名称和稳定 `assetId` 展示共用参考图；普通节点分镜图不进入资产库。`GET /projects/:id/art-assets/images` 返回当前版本的 `{items:[{imageJobId,assetId,kind,name,prompt}]}`。`GET /projects/:id/art-assets/selections` 返回 `{items:{[assetId]:imageJobId}}`，未明确选用时默认最早完成的该资产参考图。`POST /projects/:id/art-assets/:assetId/versions` 接收 `{sourceImageId,prompt}` 和 `Idempotency-Key`，以已完成的资产图为参考生成新版本；`PUT /projects/:id/art-assets/:assetId/selection` 接收 `{imageJobId}`，只允许选用当前版本、同资产、已完成的图片。分镜镜头列出当前版本全部资产，并按生成时保存的 `referenceAssetIds` 自动勾选角色、场景和道具；资产关联不依赖图片完成状态。`POST /projects/:id/storyboard-images/:jobId/versions` 接收 `{prompt,referenceAssetIds}` 和 `Idempotency-Key`，在原批次中生成单镜头的新版本并保留字幕和时长；省略 `referenceAssetIds` 时沿用原引用，传空数组时清除引用。所有响应沿用 `{code,data,msg}`。提交图片时仅把已有成功选用图片的资产固化为内部 `referenceImageJobIds`，OmniaKey 编辑任务以压缩的参考图作为输入。镜头图更新后原视频仍引用旧图片，需要重新生成视频。

本地全流程联调可在启动 API 和 Worker 时设置 `FORKLANE_SIMULATE_IMAGES=1`。该模式只替换图片生成器，为每个图片任务生成确定性的 1280×720 PNG，不调用图片供应商；文本和分镜仍调用配置的真实模型，视频仍由 FFmpeg 实际编码、校验为 MP4。带字幕的视频任务还需要安装 Edge TTS 命令行工具，制作时使用云希旁白并合成背景音乐，输出同时校验 H.264 画面和 AAC 音轨；可用 `FORKLANE_EDGE_TTS` 指定命令路径。图片任务结果带 `simulated: true`；使用这些图片的视频带 `usesSimulatedImages: true`，不标记视频渲染为模拟。带 `nodeId` 和 `shotId` 的模拟镜头可用于当前版本的画布预览、视频合成与试玩；单张旧流程测试图仍不算完整节点分镜。关闭该环境变量并重启后，新图片任务回到配置的图片供应商，已有模拟产物继续明确标记。

发送消息时会保存发送前的作品版本与画布位置。对话里的“回到此处”会新建一个恢复版本，隐藏该消息及其后续对话，并取消作品中尚未完成的任务；旧记录仍保留在数据库中。恢复后的新消息沿可见对话继续。迁移前的消息没有检查点，因此不显示回退按钮。回退会作用于整部作品，其他对话在检查点之后产生的作品改动也会被恢复，但其消息记录不会自动隐藏。

创建作品、内容/布局保存、发消息与生成请求支持 `Idempotency-Key`；相同键必须使用相同请求。新作品暂只接受 `style: "life_sim"`，省略时也采用该风格；已有其他风格作品仍可读取和编辑，但不能切换到新的其他风格。内容变更传 `baseRevisionId` 与完整 `story`；布局传 `baseLayoutVersion` 与 `positions`。生成请求立即返回排队任务，结果位于 `job.result`；图片和视频产物需在任务成功后通过 `fileUrl` 读取。AI 动态视频供应商尚未接入；当前视频由分镜静帧、字幕、Edge TTS 旁白和背景音乐在 Worker 中合成。

`POST /auth/login` 接收 `{"email":"writer@example.org","password":"<密码>"}`。成功时设置 HttpOnly Cookie，响应与 `GET /auth/me` 一样返回 `data.user`（`userId`、`name`、`email`）。邮箱或密码错误统一返回 401。每次登录生成独立的 30 天会话，允许多设备同时在线。`POST /auth/logout` 仅撤销当前会话，成功时 `data` 为 `{}`。数据库保存 bcrypt 密码哈希和会话令牌摘要。配置中的 `auth.publicOrigin` 为 Forklane 浏览器地址。旧配置内的 `auth.baseUrl` 和 `auth.webUrl` 仅为读取兼容保留。

图片上传由 BaseServer 签发短期凭证，浏览器直传 OSS，再将对象 key 登记到 BaseServer；作品内容只保存 key。`storage.baseUrl`、`storage.appId`、`storage.bucket` 见 `config.example.json`。已验证集群内的 `ye-base.app.svc.cluster.local:8000`、`forklane-server`、`yanmengsss` 可签发凭证；本机若无法访问该集群地址，需要可达的 BaseServer 入口才能在本地使用图片上传。

对话过程快照返回 `{code:200,data:{status,startedAt,endedAt?,draft?,failure?,items},msg:"success"}`；`/progress/stream` 在身份验证后以 SSE `progress` 事件发送同一进度对象，任务结束时关闭。`startedAt` 取任务创建时间，`endedAt` 在终态取任务更新时间，界面计时覆盖排队和执行。普通文字回答在运行中通过 `draft` 增量展示；停止后保留已输出文字并隔离迟到的任务结果。完整剧情也流式接收，前台按已完整接收的节点对象展示“已编写 N 个剧情节点（待校验）”；完整剧情须校验通过才写入画布、展示最终回复。过程标签来自持久化 Agent 事件，不包含原始提示词、模型内部错误或未经校验的剧情 JSON；失败时只返回简短的安全原因。

## 验证

设置有效 DATABASE_URL 可执行真实 PostgreSQL 集成测试；未设置时数据库相关测试会跳过，不能作为完整验收。设置 `REDIS_URL` 和 `ROCKETMQ_NAMESRV` 可测完整队列；系统未安装 FFmpeg 时，设置 `FORKLANE_TEST_VIDEO_RENDER=1` 可用 Docker 对真实 MP4 渲染、探测和解码进行测试。

设置 `FORKLANE_TEST_LIVE_PROVIDERS=1` 可运行 `go test ./internal/store/postgres -run '^TestLiveChatProviders$' -count=1 -v`，用本地配置中的真实 Jev 和聊天模型执行隔离测试；需要同时设置 `DATABASE_URL`，且会产生实际供应商调用。

```powershell
go test ./...
go vet ./...
go run ./cmd/checkdeps
```

本次执行含真实数据库测试；跨前后端冒烟脚本为 `../web/scripts/backend-smoke.mjs`，需要 API、Worker 与 Vite 运行。验收范围见 `../BACKEND_INTEGRATION.md`。

Worker 的所有聊天 Agent 模型调用和 Jev 路由统一上报到可选 Langfuse OTLP 端点；任务 trace 关联实际 Agent 角色，完整剧情的过程仍通过现有 SSE 输出模型原始字符串。配置与验证方法见 [模型配置](OPENAI_CONFIGURATION.md)。

长会话由创作职责共用同一份结构化记忆。Worker 在旧消息达到 6 条或约 8 KiB 时，分批提炼用户确认的要求、决定和待解决问题，给每项保存来源消息 ID；最近 6 条仍按原文传入。记忆快照只随成功聊天任务原子保存到 `fl_conversation_memory`，不出现在聊天任务的公开结果中。读取时只选当前作品、当前会话、可见分支的快照；节点范围的记忆只在来源剧情版本一致时注入。剧情图和角色交付物仍从当前版本读取。模型提炼失败时记录错误并继续使用已有快照和近期原文；每次最多处理四批旧消息，极长的既有会话会逐轮追赶。

已通过 config 注入 OpenAI 兼容聊天适配器，配置详见 [模型配置](OPENAI_CONFIGURATION.md)。Worker 按作品输入版本加载人生副本主题技能；聊天职责只由 Jev 判断；临时 409/429/5xx 使用同一 Idempotency-Key 和退避间隔最多尝试 3 次，仍失败时聊天任务显示职责判断服务不可用，不使用本地关键词路由。对话历史共用；选中节点的非结构任务只带服务端确认的节点快照，整部作品任务及结构修改带剧情图。剧本读取同版本故事策划交付物，美术设定读取剧本与策划交付物，分镜读取剧本与美术交付物；缺失或旧版本交付物不会作为已验证输入。`skills/story-planning` 和 `skills/screenplay` 定义真实选择节点的创作规则；完整剧情的提交校验要求每个非结局节点有至少两个不同目标的选项，且用户指定的节点下限只统计这类节点，结局与自动过场不计入。编辑器仍可读取和保存旧版单线剧情。baseAgent 按任务产出契约校验完整剧情、选中片段文案提案以及故事策划、剧本、美术设定、分镜交付物；格式不合格时将校验原因反馈给模型，单次模型操作最多尝试 3 次，仍不合格则任务失败且不写入画布。临时聊天模型错误同样最多尝试 3 次。任务不设累计 token、费用、模型调用次数或工具调用次数预算；仍保留请求时长、上下文与输出大小等技术边界。路由结果写入聊天任务的 `job.result.roleSkill` 与 `themeSkill`，结构化角色交付物保存在 `job.result.deliverable`。有效的完整剧情图在任务完成事务中生成作品新版本，结果带 `appliedRevisionId`；版本冲突会使任务失败，保留用户的新编辑。选中片段的文案提案可通过 `job.result.proposal` 预览并应用。分镜图已接入异步生图；单文件 HTML 导出已接入；AI 动态视频供应商尚未接入；现有视频使用分镜静帧和预渲染配音；图片文件上传使用上述 OSS 流程。原框架设计保留在 `docs/ARCHITECTURE.md`；整体设计位于 `../BACKEND_TECHNICAL_PLAN.md`。


通过 [MCP 逐场验收与在线播放](MCP.md#逐场验收与在线播放)，客户端可使用 `get_production_status` 读取缺片及复核清单。全部节点视频齐备后，已认证浏览器从 `GET /api/v1/projects/:id/play?revisionId=...` 获取轻量播放器，按节点加载 OSS 媒体。

## 多轨剪辑台和角色配音

工作台打开节点编辑，选择「视频剪辑台 · 配音与合成」。顶部「TTS 音色」设置当前节点旁白与角色音色，单句可独立指定音色、语速和音调。在时间轴点选人声可生成并试听，顶部「生成配音」补齐缺音的台词。「导出视频」保存草稿后提交视频任务。旧成片如无剪辑数据，只能用分镜和剧本重建起点，无法从混合音频还原原始分轨。

### 阿里云百炼 CosyVoice 3.5

本地使用 `server/scripts/start-backend.ps1` 启动时，脚本优先选择被 Git 忽略的 `server/config.private.json`。如已设置 `FORKLANE_CONFIG`，以该路径为准。请将以下配置合并到顶层，保留已有的其他字段。

```json
{
  "cosyVoice": {
    "key": "",
    "workspaceId": "",
    "voices": {}
  }
}
```

- `key` 填华北 2（北京）地域百炼 API Key。业务空间专属域名的第一个片段填入 `workspaceId`，例如 `ws-xxx`。服务自动拼接域名及语音 API 路径。空间留空时使用兼容域名 `dashscope.aliyuncs.com`。
- 环境变量 `DASHSCOPE_API_KEY` 与 `DASHSCOPE_WORKSPACE_ID` 分别覆盖文件字段。改动后重启 API 和 Worker。请勿把真实 Key 写入受版本控制的配置、前端环境或请求参数。
- 可选的 `voices` 按 `{"百炼返回的完整音色ID":"显示名称"}` 配置服务端共享音色。只添加可供此实例所有用户使用的音色。新建剪辑和快捷合成优先选择已配置的 Plus，其次 Flash。已有音色分配保留，未配置共享音色时使用原先的 Edge 默认值。已选的 CosyVoice 请求失败时会显示错误。
- `cosyvoice-v3.5-plus` 和 `cosyvoice-v3.5-flash` 各自绑定独立的设计或复刻音色。打开「TTS 音色 → 设计或添加音色」可使用已有 ID 或主动请求百炼创建音色。创建时会向百炼发送声音描述和试听台词，结果音色 ID 保存在百炼，显示别名按项目保存在当前浏览器。应用后的 ID 随剪辑草稿保存。重新合成会使用所选音色绑定的模型，按百炼实际用量计费。
- 人声片段支持自然语言表演指令，最多 100 个计费字符，每个汉字计 2 个。使用[官方语音合成接口](https://help.aliyun.com/zh/model-studio/cosyvoice-tts-http-api)返回的 24 kHz PCM 制作 WAV，预览完成后导出复用已保存的音频。音色创建使用[官方音色设计接口](https://help.aliyun.com/zh/model-studio/voice-design-api-references)。

### 兼容语音服务

使用 Edge TTS 时需安装 `edge-tts` 或设置 `FORKLANE_EDGE_TTS` 指向可执行文件。可选的 MiniMax 配音使用 `speech-2.8-hd`，在 API 和 Worker 进程环境中设置 `FORKLANE_MINIMAX_KEY` 和 `FORKLANE_MINIMAX_VOICES`，后者为音色 ID 到显示名称的 JSON 对象，如 `{"已授权的音色ID":"老范"}`。重启后可在音色下拉框选择。选择该服务并生成配音时会发送台词及声音参数，可能产生费用。密钥仅保留在服务端。上传已有录音无需语音服务。

### 登录态接口

下表路径以 `/api/v1` 为前缀。JSON 接口沿用 `{code,data,msg}`。音频下载和试听成功返回二进制，错误返回 JSON。

| 方法与路径 | 用途 |
| --- | --- |
| `GET /audio/voices` | 返回 `data.items` 中配置的共享音色和 `data.cosyVoiceConfigured`。内置 Edge 列表在前端。 |
| `POST /audio/voices` | 提交 `{model,prompt,text}` 设计音色，返回 `data.id` 与可选的 Base64 WAV `data.preview`。 |
| `POST /audio/tts-preview` | 提交 `text`、`voice`、`rate`、`pitch` 和可选 `emotion` 或 `instruction`，得到 MP3 或 WAV 与可复用的 `X-Audio-Asset` 响应头。 |
| `GET /audio/track-preview` | 查询参数 `category` 为 bgm 或 ambience，另传 `preset`、`seconds`。剪辑台预设使用 16 秒参数。 |
| `POST /audio/clips` | 请求体为 MP3 或 WAV 原始字节，最多 32 MiB。返回当前用户的 `data.asset`。 |
| `GET /audio/clips/:asset` | 仅从当前用户存储空间读取，并核对内容摘要。 |
| `GET /projects/:id/revisions/:revisionId/nodes/:nodeId/timeline` | 读取当前版本的节点草稿。未保存时 `data.version` 为 0。 |
| `PUT /projects/:id/revisions/:revisionId/nodes/:nodeId/timeline` | 提交 `{version,frames,audio}`，返回新的 `data.version`。版本冲突时拒绝覆盖，需重新读取。 |

草稿使用迁移 `011_timelines.sql`，按用户、项目、剧情版本和节点隔离。保存不会生成视频。导出仍调用 `POST /projects/:id/generation-runs`，设置 `mode` 为 video，并传入 `inputRevisionId`、`nodeId`、`imageJobIds`、`secondsPerImage`、`frames`、`audio` 和请求头 `Idempotency-Key`。字段和时间限制见 [MCP 多轨示例](MCP.md#多轨视频)。每个任务保存提交时的剪辑参数。
