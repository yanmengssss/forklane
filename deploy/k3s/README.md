# k3s 部署

`forklane.yaml` 在现有 `app` 命名空间创建 API/Worker 共享 Pod、前端 Pod、两个 ClusterIP Service。API 与 Worker 使用同一个镜像与 OSS 存储，合成时的临时目录挂载在内存卷上；前端镜像的 Nginx 将 `/api/` 转发到 `forklane-api`。

部署前需要现有 `data` 命名空间的 PostgreSQL、集群镜像仓库 `10.43.161.212:5000`，以及 `app/forklane-runtime` Secret：

- `DATABASE_URL`：专用 `forklane` 数据库连接字符串。
- `config.json`：模型和集成配置，`auth.publicOrigin` 设为 `https://forklane.yanmengsss.xyz`。

在 `config.json` 配置 `storage.baseUrl`、`storage.appId`、`storage.bucket`。签名直读模式还需要 `storage.region` 和 Secret 中的 `FORKLANE_OSS_ACCESS_KEY`、`FORKLANE_OSS_SECRET_KEY`。未配置区域时必须确保 BaseServer 返回的下载域名可用。部署前确认旧 PVC 中需保留的文件已通过 [迁移工具](../../server/README.md#oss-存储) 上传并验证。新版清单不挂载原 PVC，保留旧卷以供核对。

真实密钥不放进 Git。镜像分别由 `server/Dockerfile` 和 `web/Dockerfile` 构建，推送为清单中的 `forklane/server:main` 与 `forklane/web:main`。更新同名标签后执行 `kubectl -n app rollout restart deployment/forklane-core deployment/forklane-web`。

```sh
kubectl apply -f deploy/k3s/forklane.yaml
kubectl -n app rollout status deployment/forklane-core
kubectl -n app rollout status deployment/forklane-web
kubectl -n app get svc forklane-api forklane-web
```

### 账号发放

集群使用自己的 PostgreSQL 账号表。首次部署后由管理员在 API 容器中运行发号命令，终端会提示输入新密码。迁移已有账号时追加 `-owner 原用户ID` 以关联对应作品，新账号省略该参数。为已有账号重置密码时只需在邮箱参数后追加 `-reset`。

```sh
kubectl -n app exec -it deployment/forklane-core -c api -- forklane-account -email writer@example.org
```

公网入口由 Nginx Proxy Manager 将 `forklane.yanmengsss.xyz` 的 HTTPS 请求代理到 `app/forklane-web` Service 的 80 端口；公网仅需暴露前端入口。
