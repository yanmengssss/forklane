# Forklane MCP

Forklane 提供 Streamable HTTP MCP 服务，地址为站点根路径 `/mcp`。网页继续使用 `/api/v1`，两个入口调用同一套应用服务。MCP 使用官方 Go SDK；REST 接口继续保持 `{code,data,msg}`，MCP 返回原生工具结果和业务错误。

## 连接

1. 启动 API、媒体 Worker 和网页。使用管理员分配的 Forklane 邮箱和密码登录网页。
2. 在网页右侧「MCP 连接」中创建凭据。保存一次性显示的原始值。
3. 给 AI 客户端 进程设置 `FORKLANE_MCP_TOKEN` 环境变量，值为该凭据，并添加配置：

```toml
[mcp_servers.forklane]
url = "http://127.0.0.1:5173/mcp"
bearer_token_env_var = "FORKLANE_MCP_TOKEN"
```

使用部署站点时把 URL 换成站点的 HTTPS 地址。也可直接连接本地 API `http://127.0.0.1:8080/mcp`。网页开发代理和部署反向代理均已转发 `/mcp`。凭据关联签发时的用户，90 天过期，数据库仅保存哈希；撤销后后续 MCP 请求和 Bearer 文件下载均失效。凭据不能通过工具参数指定或更换作品所有者。

凭据管理使用网页身份。作品和图片 HTTP 接口还接受 `Authorization: Bearer ...`，用于下载导出文件、上传较大媒体和工程包。返回的文件路径仅供授权用户访问。

### 本机开发

初次使用时按[账号说明](README.md#独立账号与发号)发号。迁移时复用原用户 ID 即可保留对应作品和已有 MCP 凭据。网页退出只撤销当前浏览器会话。

从项目根目录启动。已有数据库容器时脚本会识别其端口。前端端口可以调整，MCP 客户端推荐直接连接 API 的 `http://127.0.0.1:8080/mcp`。

```powershell
./server/scripts/start-backend.ps1
npm --prefix web run dev -- --port 5193 --strictPort
```

仅更新 API 时用 `./server/scripts/start-backend.ps1 -ApiOnly`，保留正在生成媒体的 Worker。用 `GET /api/v1/auth/me` 检查 `data.user.userId` 和邮箱。用 `list_projects` 确认 MCP 能看到相同项目，再创建或修改作品。

### 其他 agent 接手续作

1. 用 `get_project_context(includeStory=true)` 同时取回 `revisionId`、`layoutVersion`、`story` 和 `positions`。剧情和布局分别使用自己的版本号。调用 `update_layout` 时传入 `baseLayoutVersion`、完整的 `positions` 对象（例如 `{"start":{"x":0,"y":120}}`）和稳定的幂等键。
2. 分镜工作可在上一步传 `creativeKind="storyboarding"`，也可单独用 `get_creative_rules(kind="storyboarding")` 读取分镜规范和复验工作单。审片者应收到原始提示词、所选参考图、实际媒体 ID、音轨和剪辑时码。记录覆盖范围，分别给样片、整条路线和仅抽查的分支下结论。
3. 用 `list_deliverables` 和 `get_deliverable` 按节点找最近有效的分镜稿。一个项目可能按章节保存多份分镜。用 `list_assets` 检查角色参考版本，用 `list_project_media` 检查成片、节点封面和镜头图。外部合成的视频只关联节点。需要可视化镜头时，用相同 `nodeId` 和同批 `batchId` 登记各个 `shotId` 的图片、提示词和时长。跨批次重做应保留仍需展示的镜头。
4. 用 `validate_project` 复核路径。导出后实测条件不可用、解锁、重播、数字键选择和多结局收集。用源文件与下载文件的字节摘要复核 MP4。图片导入会转码，可比较解码后的像素。

## 创作流程

在 AI 客户端 中可以直接提出：

> 使用 Forklane 创建一个互动故事，先保存故事策划，再生成剧情图和分镜。生成图片后检查结果，合成各节点视频并导出 HTML。

AI 客户端 应依次读取创作规则和作品版本、提交结构化成果、检查校验结果，再启动媒体任务。保存策划或剧本资料不会隐式替换剧情图；剧情修改使用独立工具。生成工具返回排队任务，后续通过 `get_job` 查询；成功后用 `get_media_image` 读取原生 MCP 图片内容进行检查。

| 能力 | 工具 |
| --- | --- |
| 作品 | `list_projects`、`create_project`、`get_project_context` |
| 剧情修改与校验 | `apply_story_changes`、`validate_project` |
| 创作规则与资料 | `get_creative_rules`、`list_deliverables`、`get_deliverable`、`save_deliverable` |
| 素材 | `list_assets`、`list_project_media`、`generate_image`、`select_asset_version`、`get_media_image` |
| 外部图片和视频 | `register_media` |
| 视频 | `render_node_video` |
| 任务 | `list_jobs`、`get_job`、`cancel_job`、`retry_job` |
| 历史 | `list_revisions`、`restore_revision` |
| 交付 | `export_project`、`export_html`、`import_project` |

所有创建和内容修改工具要求稳定的 `idempotencyKey`；同一请求重试复用原键和原始参数。剧情和资料写入指定 `baseRevisionId`，媒体请求指定 `inputRevisionId`。版本冲突后重新读取内容并重新制定修改，不盲目覆盖。布局不随文字写入改变。

单个作品最多保存 1000 个剧情节点（含结局）；`apply_story_changes` 单次局部修改的新增/替换与删除数量合计最多 1000，合并后的作品仍受总节点上限约束。REST、MCP 和工程导入共用领域层的节点上限。该限制用于控制图校验和编辑规模，并非数据库容量限制；请求大小限制和 50000 次状态遍历保护仍然保留。

`get_project_context` 默认返回节点与交付物摘要；`includeStory=true` 读取完整剧情，`nodeId` 读取单节点。资料正文按 `get_deliverable` 读取，避免把历史全部放入模型上下文。

### 按阶段读取 Skill

动笔前用 `get_project_context(projectId, creativeKind)` 同时读取作品和当前阶段的 `creativeRules.instructions`。在 `life_sim` 作品的策划、编剧、美术、分镜和创作讨论中，同时参考 `themeInstructions`。浏览作品时省略 `creativeKind`，只取作品数据。

还没有项目或只需切换阶段时，调用 `get_creative_rules(kind)` 获取 `instructions` 和 `rulesVersion`。空白项目 `create_project(story={})` 会直接返回策划规则和主题配方。讨论与修改建议使用 `creative-partner`，人生副本配方可单独读取 `theme-life-simulation`。

创作工具的顶层参数 `rulesVersion` 取自 `creativeRules.rulesVersion` 或单独读取的 `rulesVersion`。同阶段的连续操作可以复用。它与作品版本、幂等键各自独立。

| 操作 | 所需 Skill |
| --- | --- |
| 带剧情新建作品、替换剧情、增改或删除节点 | `screenplay` |
| `save_deliverable` 保存策划、剧本、美术、分镜 | 与提交的 `kind` 一致 |
| `generate_image`、`queue_deliverable_images` 生成人物、场景、道具 | `asset-generation` |
| 单张或批量生成节点镜头图 | `storyboarding` |
| `render_node_video` 合成节点视频 | `video-production` |

缺失、过期或阶段不符时，工具返回 `isError=true` 和 `creative_rules_required`，在文本及结构化结果中附上当前规则与版本。此时没有写入或入队。阅读规则、复核和修订内容后，带上正确版本重新提交。校验针对规则版本，内容质量仍需单独审核。升级后请刷新客户端的工具定义，旧脚本也需传入该参数。只读查询、改标题、调整布局、沿用已有资料、导入和任务重试保持原调用方式。

本机通过 `scripts/start-backend.ps1` 启动时，API 从 `server/skills` 按需读取已登记的 `SKILL.md` 和分镜 `review.md`。本地文件缺失或为空时停止对应操作。自定义目录用服务端进程变量 `FORKLANE_MCP_SKILLS_DIR` 指向可信的技能根目录。直接运行二进制且未设置该变量时使用内嵌文件，更新需重新构建发布。MCP 使用自己的提交契约，旧聊天的 `contract.md` 仍由聊天 Worker 使用。

## 独立交付物与媒体

`save_deliverable` 支持 `story-planning`、`screenplay`、`art-direction`、`storyboarding`，内容为非空 JSON 对象。资料独立持久保存，旧聊天中的交付物继续作为 `legacy-chat` 来源读取。

生成人物、场景、道具资产时指定美术资料的 `sourceDeliverableId`、稳定的 `assetId`、`assetKind`、`assetName` 和提示词。生成节点分镜时指定分镜资料来源和 `nodeId`、`shotId`、`batchId`、`durationSeconds`；分镜资料使用 `nodeBoards[nodeId].shots` 声明镜头。参考素材使用 `referenceAssetIds`，服务会固化当时选用的图片版本。`sourceMediaId` 可用于已有资产或镜头的修改，保持原身份。

图片生成、配音和视频合成仍由服务端 Worker 执行；视频是静帧分镜剪辑，并非连续动作视频模型。媒体任务在 AI 客户端 断开后仍可执行；尚未提交的后续创作步骤需要 AI 客户端 恢复后继续。

导入图片支持 PNG/JPEG，并转为统一 PNG 存储；MP4 按容器类型检查后保存，不转码，不保证任意源编码均能被浏览器播放。导入文件有明确 `origin: imported`，不会显示为模型生成。仅关联 `nodeId` 的图片用作节点封面；分镜图还需 `shotId` 和 1–10 秒时长。独立节点视频不要求伪造图片来源。

## HTTP 补充接口

| 方法与路径 | 请求 / 响应 data |
| --- | --- |
| GET `/api/v1/mcp/tokens` | `{items:[credential]}` |
| POST `/api/v1/mcp/tokens` | `{name}` → `{credential,token}`，原始 token 只返回一次 |
| DELETE `/api/v1/mcp/tokens/:tokenId` | `{}` |
| GET/POST `/api/v1/projects/:id/deliverables` | 读取 `{items}`；保存 `{baseRevisionId,kind,content}` → `{deliverable}` |
| GET `/api/v1/projects/:id/deliverables/:deliverableId` | `{deliverable}` |
| GET `/api/v1/projects/:id/media` | `{items}`，包含 `effectiveRevisionId`、`outdated` |
| GET `/api/v1/projects/:id/revisions` | `{items:[{id,title,createdAt}]}`，最多最近 200 条 |
| POST `/api/v1/projects/:id/restorations` | `{baseRevisionId,revisionId}` → `{project}`，需要幂等键 |
| GET `/api/v1/projects/:id/bundle` | `{bundle}`，可附 `revisionId` 拒绝漂移版本 |
| POST `/api/v1/projects/import` | `{bundle}` → `{project}`，需要幂等键 |
| POST `/api/v1/projects/:id/media-imports` | `{baseRevisionId,media,dataBase64}` → `{job}`，需要幂等键 |

大文件通过以上 HTTP 上传，不放进 MCP 模型上下文。MCP 请求上限 4 MiB，单媒体 HTTP 请求上限 48 MiB，工程包 HTTP 请求上限 192 MiB；单文件解码后上限 32 MiB，工程媒体合计上限 128 MiB。

生成和导入结果中的 `result.objectKey` 标识 OSS 对象。使用 `result.fileUrl` 经鉴权读取，不拼接本地目录或缓存签名地址。MP4 支持 Range。老记录未迁移时文件接口返回 HTTP 404 和 `data.reason=not_migrated`。OSS 不可用或回读校验失败时不提交成功记录。`GET /api/v1/images/file?key=...` 读取当前用户已登记的手动上传图片。

工程包保存当前可编辑状态、资料与可继承媒体，不复制用户凭据、聊天日志和全部历史版本。导入分配新作品与媒体 ID，并重映射引用；数据库记录在同一事务发布。媒体先上传 OSS 并校验。数据库事务失败时可能留下未引用对象，导入结果以接口返回为准。外部 OSS 封面保留原引用并在包中警告，跨账号可能需要重新上传。

历史恢复创建新剧情版本，保留当前布局，并从目标历史版本继承媒体。旧图片和视频不会因一次文字修改消失，会显示需复核；新生成失败时已有媒体仍可读取。

## 运行与验证

默认媒体模式不要求聊天或 Jev 密钥。图片仍需要 `image.key`；本地测试可用 `FORKLANE_SIMULATE_IMAGES=1`，结果明确标为模拟。保留旧聊天时，API 和 Worker 同时设置 `FORKLANE_LEGACY_CHAT=1` 并配置聊天与 Jev。

```powershell
$env:GOMAXPROCS = '2'
go test -p 1 ./...
go vet -p 1 ./...
go run ./cmd/checkdeps
```

数据库测试需要 `DATABASE_URL`，每个测试使用隔离 schema。`TestMCPDatabaseWorkflow` 覆盖真实 MCP 协议、凭据、独立交付物、媒体登记、图片读取、HTML 导出和受保护工程包下载，不调用付费供应商。

2026-11-26 本地验收：后端 `go test -p 1 ./...`（配置独立 PostgreSQL）、`go vet -p 1 ./...`、`go run ./cmd/checkdeps` 均通过。MCP 集成用例还覆盖提交分镜生图、无聊天模型的 Worker 执行和明确标记的模拟图片产物。前端 21 项测试、105 个源码文件规范检查和构建通过；模拟 API 的 Playwright 检查覆盖 390、1920、2560 宽度、外部刷新、在途编辑保护、一次性凭据，以及工程导入响应中断后的原请求重试。

验收没有调用真实付费图片供应商，也没有发布到部署环境。原有视频编码器保留，完整视频和配音供应商联调仍需可用 FFmpeg/Edge TTS 环境。

### 逐场验收与在线播放

调用只读工具 `get_production_status`，传入 `projectId` 和可选的 `revisionId`。版本不匹配会返回冲突。检查 `production.nodes` 中的当前批次、去重后的镜头数、待复核镜头数、封面和成片任务 ID。按 `missingVideoNodeIds` 补缺，按 `reviewVideoNodeIds` 排查继承的旧片、已替换的绑定镜头、模拟片和含模拟图的视频。独立导入的 MP4 没有镜头绑定，需人工对照其剪辑表。计数表示任务和版本状态，仍需核对实际 OSS 文件、声画、剪辑和每个选择的去向。

剧情完整且每个节点有当前有效视频时会返回 `production.playUrl`。在已登录的同站浏览器打开该地址，播放器按场请求受保护的 OSS 媒体。链接不含密钥，浏览器进度按作品和剧情版本隔离。此链接随同版本成片更新，固定交付时再调用 `export_html`。传输入口为 `GET /api/v1/projects/:id/play?revisionId=...`，成功响应为 HTML 文件，版本冲突或节点缺片时返回 JSON 错误。

### 通关后按路线显示创作注释

可在同版最新的 `story-planning` 交付物内写入可选对象 `afterword`。其 `title` 为标题，`intro` 为引言，`source` 为来源说明，`choices` 为稳定选项 ID 到一段文字的映射。通过受保护的在线播放入口或新导出的 HTML 进入结局后，打开回顾可看到本轮所选选项的注释。仅在界面上延迟揭晓，资料仍包含在 HTML 里。历史比较要区分史料、改编和虚构结果。

### 成片对白

同版最新 `screenplay` 可以附 `transcripts`。键为节点 ID，值为 `{"videoJobId":"已核对的任务 ID","lines":["角色　对白"]}`。在线播放和新导出 HTML 的「本段文字」仅在绑定的任务与当前选中的视频一致时采用对应对白，换片后回退到原稿。以 `get_production_status` 核实当前选用的任务，保留原有 `storyDraft`、`continuityNotes` 等剧本资料。更新对白资料无需重建剧情图。

## 多轨视频

`render_node_video` 沿用现有的项目、版本、节点及幂等键。传入 `audio.edit.tracks` 后，画面按 `frames` 的顺序和 `durationMs` 拼接，字幕和声音各自使用相对节点开头的毫秒计时。下例中的标识需替换为当前项目的真实标识。

```json
{
  "projectId": "project", "inputRevisionId": "revision", "nodeId": "start",
  "rulesVersion": "<get_creative_rules 返回的 video-production 版本>",
  "idempotencyKey": "edit-001", "imageJobIds": ["image-a"], "secondsPerImage": 4,
  "frames": [
    {"imageJobId":"image-a","shotId":"shot-a","clipId":"picture-1","durationSeconds":4,"durationMs":4200,"motion":"in","transition":"fade"}
  ],
  "audio": {
    "narratorVoice": "yunxi", "characterVoices": {"老范":"yunjian"},
    "edit": {"tracks":[
      {"id":"v1","kind":"voice","speaker":"老范","text":"船来了。","startMs":200,"durationMs":2500,"volume":100},
      {"id":"s1","kind":"subtitle","text":"船来了。","startMs":150,"durationMs":2800,"volume":100,"position":"bottom","size":38},
      {"id":"b1","kind":"bgm","preset":"calm","startMs":0,"durationMs":4200,"volume":20,"fadeOutMs":400}
    ]}
  }
}
```

- 画面 1–64 个，每个 100–60000 毫秒，节点最多 10 分钟。保留 1–10 秒的兼容字段 `durationSeconds` 与 `secondsPerImage`。可重复使用同一张分镜，所有 `clipId` 和轨道片段 `id` 全局唯一。
- 独立片段最多 256 个，类型为 `voice`、`subtitle`、`bgm`、`ambience` 或 `effect`。片段可以重叠，最短 50 毫秒，结束时间不超过画面末尾。台词和字幕每段最多 200 字。
- 声音可传入当前用户已有的 `asset`、源音频偏移 `offsetMs`、音量 `volume`（0–200）、`muted`、`fadeInMs`、`fadeOutMs`。配乐与环境音循环播放。人声优先使用已有素材，缺少素材时按本句、角色、旁白的顺序选音合成。可选 `rate`、`pitch`。使用百炼时将 `voice` 设置为与模型绑定的完整 CosyVoice 3.5 Plus 或 Flash 音色 ID，可设置自然语言 `instruction`（限 100 字符，汉字计 2 个）。已配置的 MiniMax 音色可指定 `emotion`。
- 工具提交任务后通过 `get_job` 查询结果。网页草稿与渲染任务分开保存，工具调用不会更新已保存的网页草稿。
