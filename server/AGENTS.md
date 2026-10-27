# Forklane 后端开发约定

本仓库由 baseAgent 323bb47 克隆，现用于 Forklane 互动影游平台，技术方案见 ../BACKEND_TECHNICAL_PLAN.md。用户授权 Go + Gin 后端开发和 Agent 团队协作；旧运维范围和仅空路由阶段已结束。

- 保留 internal/agent 核心，不增加无关运维工具。
- internal/app 仅做 HTTP、DTO、身份、服务调用和 JSON；不直接依赖仓储、SQL或事务。
- internal/service 负责用例、业务授权、校验和事务边界；通过接口访问仓储，使用 context.Context。
- internal/domain 定义实体规则，不依赖 HTTP、数据库、队列；internal/store 负责持久化和事务机制。
- internal/pipeline 与 Worker 调用服务；cmd/internal/bootstrap 仅装配、基础设施初始化与启动。
- REST 响应 {code,data,msg}；data 始终为对象，code 与 HTTP 状态一致；成功含创建/删除 200，错误 400/401/403/404/500。
- 保持原型剧情字段兼容；布局独立版本；CAS、任务幂等、租约与旧结果隔离必须验证。
- 不信任模型/工具输出的权限声明；身份由服务端确定，凭据不进入日志或模型上下文。
- 当前已获用户授权通过配置注入 OpenAI 兼容聊天；聊天和图片密钥分别使用本地配置的 chat.key 和 image.key，不返回前端或写入日志，不把模拟文本标记为真实生成的媒体。
- 每个新增方法写准确单句注释；按职责拆分，不迁移无关代码。
- 执行 gofmt、go vet ./...、go test ./...、go run ./cmd/checkdeps；核心用例覆盖冲突、重复、越权和恢复。
- 更新 README 和接口契约，保留 origin；未经请求不推送。

前端位于父目录的 web/src，按用户全局规范组织。历史设计文档保留为基线参考，以 Forklane 技术方案及本约定为当前依据。
