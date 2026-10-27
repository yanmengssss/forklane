# OpenAI 兼容聊天配置

右侧搭档通过 config 注入 OpenAI Chat Completions 适配器。普通回复和完整剧情使用流式接收；任务及消息存储在数据库中。

## 填写配置

编辑 `config.local.json`，在 `chat.key`、`jev.key` 和 `image.key` 中分别填写对应 Token：

```json
{
  "chat": {
    "provider": "openai",
    "baseUrl": "https://xhapi.cn/v1",
    "model": "gpt-6.1-sol",
    "key": "",
    "timeoutSeconds": 1200
  },
  "jev": {
    "endpoint": "https://jevmodel.org/v1/systemone",
    "model": "jev-latest",
    "key": "",
    "timeoutSeconds": 15
  },
  "langfuse": {
    "baseUrl": "https://langfuse.yanmengsss.xyz",
    "publicKey": "",
    "secretKey": ""
  },
  "image": {
    "provider": "omniakey",
    "baseUrl": "https://api.omniakey.com/v1",
    "model": "gpt-image-2.5-flare",
    "key": ""
  }
}
```

三个 key 独立配置。OmniaKey 图片任务通过 `POST /v1/media/tasks` 创建、轮询状态、下载签名 PNG，使用媒体任务 ID 生成稳定的幂等键；填写 `image.key` 后重启 Worker 才能真实生图。Worker 从作品的输入版本加载创作技能：`style=life_sim` 时叠加人生副本主题技能。聊天职责由 Jev 判断；启动 Worker 前必须填写 `jev.key`。Jev 调用失败时聊天任务失败，不回退到本地关键词或创作搭档。

Langfuse 为可选配置：留空整个 `langfuse` 块时关闭上报，启用时必须同时设置完整的 `baseUrl`、`publicKey` 和 `secretKey`。Worker 使用 OTLP/HTTP 的 `/api/public/otel/v1/traces`，为每个后台任务建 trace，并为每次 Jev 路由和所有 Agent 的模型尝试建 observation。故事策划、剧本、美术、分镜和创作搭档都走同一个模型入口。模型 observation 记录角色、输入、输出或失败前已收到的片段、总 token 和错误；这些内容仅发往配置的 Langfuse，不进入前端状态事件。Worker 退出时最多等待 10 秒冲刷批量上报。生产密钥仅放在被 Git 忽略的本地配置或安全配置源中。

本地配置已被 Git 忽略。示例文件只保留空 key；密钥不进入前端、模型上下文、响应元数据或日志。

## 启动

填好 `chat.key` 和 `jev.key` 后，从 Forklane 根目录执行：

```powershell
./server/scripts/start-backend.ps1
```

API 和 Worker 读取同一配置，修改后需要一起重启。配置文件缺失、聊天 key 或 Jev key 为空时启动前检查失败。技能随 Worker 编译进程序；更新 `server/skills` 后需重新构建并重启 Worker。完整剧情图可通过对话生成并在服务端校验后写入作品版本。

## 配置规则

- 默认读取后端工作目录的 `config.local.json`；`FORKLANE_CONFIG` 可指定配置文件绝对路径。
- 配置文件不存在、JSON 错误或聊天配置不完整时拒绝启动。
- `chat.provider` 仅支持 `openai`，兼容模式不限于官方服务；`image.provider` 支持 `openai` 和 `omniakey`。
- `baseUrl` 追加 `/chat/completions`；本次为 `https://xhapi.cn/v1/chat/completions`。
- 完整接口 URL 使用 `endpoint` 替代 `baseUrl`；两者不可同时设置，完整 URL 的路径与查询串原样保留。
- `image.provider=omniakey` 时，`image.baseUrl` 追加 `/media/tasks`，也可用完整 `image.endpoint`；图片质量为 `high`，尺寸为 `1536x1024`。现有图片管线只接收 PNG。
- `key` 直接存储 Token，不再使用 `apiKeyEnv` 或密钥环境变量。
- 聊天模型请求超时范围 1–1200 秒，当前本地配置为 1200 秒（20 分钟）。Agent 与 Worker 各留有 30 秒和 1 分钟的收尾余量。聊天模型的连接失败、HTTP 429 和 5xx 在 baseAgent 调用预算内重试；请求上下文取消或超时、4xx 参数/鉴权错误不重试。上游可能对失败请求计费，调用次数会计入任务预算。图片生产仍沿用媒体任务自己的重试规则。
- 当前支持文本 messages、字符串 message.content 和 Chat Completions 流式接收；多模态、工具调用及 Responses 协议尚未实现。
- 完整剧情与普通回复都将模型返回的原始字符串持续写入任务草稿，通过现有进度 SSE 送到前端；不再解析成“已编写 N 个剧情节点”提示。最终剧情图仍在模型完成后校验。

## 验证范围

已通过本地 HTTP 协议测试，包括准确 URL、鉴权、模型、多轮消息、异常状态、超时/取消和重定向拒绝。真实 PostgreSQL、Worker、baseAgent 与本地 HTTP 服务的两轮对话测试验证了历史消息和不可变剧情上下文传递。

2026-10-25 已用 xhapi 的 gpt-6.1-sol 完成两轮真实对话，通过本地 API、PostgreSQL、Worker 和 baseAgent 全链路执行；第二轮准确返回先前设定的搭档代号及选中片段标题。临时验收作品已清理。

图片按供应商文档 https://xhapi.cn/models/281 直接测试：POST /v1/images/generations，model、prompt、size 为 JSON 参数，Bearer 鉴权；可选 response_format 为 url（默认）或 b64_json。编辑为 POST /v1/images/edits，以 multipart 上传 image/image[]，mask 可选。

图片首次测试返回 HTTP 403（model_access_denied，当前渠道模型不可用）。用户要求再次测试后，于 2026-10-25 使用当前配置和默认参数重试成功：HTTP 200，返回 data[0].url，为有效期一小时的签名图片地址，没有 b64_json。真实文生图接口已通；图片业务适配和画布资产回填尚未实现。
