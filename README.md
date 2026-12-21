# Forklane

React + Vite + React Flow 无限画布，Go + Gin 业务 API 与 MCP 服务，PostgreSQL 持久化，以及独立媒体 Worker。前端位于 `web/`，后端位于 `server/`。

## AI 客户端 创作与 MCP

默认由 AI 客户端 编写策划、文案和分镜，通过 `/mcp` 读取及修改作品、保存创作资料、提交图片和视频任务。Forklane 网页保留画布编辑、素材库、任务中心、试玩与 HTML 导出，并新增工程包导入导出和独立版本恢复。

使用管理员分配的邮箱和密码登录 Forklane。支持多设备同时在线，发号和密码重置见[账号说明](server/README.md#独立账号与发号)。

登录后在右侧「MCP 连接」入口创建连接凭据，将服务地址和凭据配置到 AI 客户端。凭据绑定当前账号，90 天过期，可在网页撤销；原始凭据只显示一次。连接配置、工具参数与操作示例见 [MCP 使用说明](server/MCP.md)。

右侧默认显示创作资料和变更记录；旧对话仍可查看。服务默认不运行内部聊天模型或 Jev 职责路由；确需继续旧聊天时，给 API 与 Worker 同时设置 `FORKLANE_LEGACY_CHAT=1` 并提供原有模型配置。下文涉及内置搭档对话的操作仅适用于该兼容模式。图片供应商与视频编码仍由媒体 Worker 执行。

AI 客户端 修改内容后网页会检查作品事件，无未保存编辑时自动刷新；有本地编辑或请求在途时保留本地内容。内容写入仍检查基础版本，画布坐标独立版本。旧版本媒体沿作品继承关系继续可见并标记需复核，恢复到历史版本不会采用被撤回分支中的素材。

工程管理可导出 `.forklane.json`，包含当前剧情、布局、创作资料、已完成且可继承的媒体与资产选用关系；导入创建一个新作品。恢复历史版本只恢复剧情和作品信息，保留当前布局。手动上传的外部封面暂保留原引用，工程包会提示跨账号迁移可能需要重新上传。

## 本地启动

创作媒体、音频试听和单文件导出统一存储在 OSS。启动前配置 [BaseServer 和七牛云存储](server/README.md#oss-存储)。服务端不再读取媒体目录或导出目录。

需要 Node.js、Go 1.26 和已启动的 Docker Desktop。在本目录执行：

```powershell
./server/scripts/start-backend.ps1
cd web
npm install
npm run dev -- --host 127.0.0.1 --port 5173 --strictPort
```

访问 http://127.0.0.1:5173/ 。Vite 将 `/api` 转发到 `127.0.0.1:8080`。健康检查为 `/api/v1/health`。

启动脚本创建或启动 `forklane-postgres` 容器，使用 `forklane_pgdata` 卷和本机端口 54329；构建并启动 API、Worker。日志在 `server/.run/`。重复执行会重启本项目两个进程。自管数据库可设置 `DATABASE_URL` 并传入 `-SkipDatabase`。自动迁移需要建表权限。

仓库中的 `server/config.local.json` 是已清空密钥的配置。真实密钥保存在本机且不提交的 `server/config.private.json`；启动脚本会优先读取它。直接运行 Go 命令时可设置 `FORKLANE_CONFIG` 指向该私有文件。

从 Forklane 根目录执行 `./server/scripts/stop-backend.ps1`，只停止本项目 API 与 Worker，保留数据库和数据卷。

## 操作

- 原来的本地草稿继续保存在浏览器；点击“保存到服务端”后启用自动同步。
- 作品选择器位于“新建作品”旁，聚焦时刷新服务端列表。
- 剧情内容与画布坐标分开保存，分别检查版本；冲突时保留本地草稿并停止自动覆盖。
- 刷新页面后优先恢复本地草稿；可点击保存继续同步，或重新打开服务端作品。
- 未确认的保存请求保留原始请求与幂等键；确认结果前阻止切换作品。
- 右侧搭档对话通过 API、数据库队列和 baseAgent 执行；实际模型由 `server/config.local.json` 选择。创建作品后，可在对话中要求生成完整分支故事；有效剧情图会自动写入作品新版本并刷新画布。选中片段的标题、台词及已有选项文案可先预览卡片再应用；新增分支等结构修改经校验后自动写入剧情图。版本变化时旧结果不会覆盖新编辑。
- 新建作品窗口可恢复之前的本地草稿。
- 点击顶部“导出 HTML”会先保存作品并校验剧情，再把当前版本的剧情与已完成媒体内嵌为单个 HTML。完成后可直接打开或下载；导出文件不随之后的编辑变化。

对话任务的真实 Worker 过程显示在发起消息下方，包括技能、模型调用、校验和重试。服务端持续推送进度；刷新后从持久化快照恢复，任务完成后可展开回看。最终回复在校验通过后显示。

## 检查

在 `web` 目录执行：

```powershell
npm test
npm run check:conventions
npm run build
node scripts/backend-smoke.mjs
```

`backend-smoke.mjs` 会发送一条真实模型消息；运行前确认本地聊天配置。

Go 检查见 [后端说明](server/README.md)，验收结果见 [联调记录](BACKEND_INTEGRATION.md)，整体设计见 [后端技术方案](BACKEND_TECHNICAL_PLAN.md)。

k3s 容器、Service 和持久化配置见 [部署说明](deploy/k3s/README.md)。

## 当前边界

当前支持登录、对话生成和修改剧情图、媒体任务，以及单文件 HTML 导出。OpenAI 兼容聊天适配器已经实现，配置和验证范围见 [模型配置](server/OPENAI_CONFIGURATION.md)。导出文件目前只在本机 API 上供作者打开或下载；公开分享链接尚未实现。主题输入先创建起始草稿；随后可通过对话生成完整剧情。

前端业务位于 `web/src/modules/workspace`；后端位于同一仓库的 `server/`。`.github/workflows/web.yml` 与 `server.yml` 按目录分别运行检查。遵循用户级代码规范，保留原有无限画布布局。

旧版《小城人生》示例及演示媒体已移除。打开新版页面时，浏览器会清理该示例的本地草稿与关联对话指针，不影响其他草稿。
