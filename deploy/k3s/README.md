# k3s 部署

`forklane.yaml` 在现有 `app` 命名空间创建 API/Worker 共享 Pod、前端 Pod、两个 ClusterIP Service 和媒体 PVC。API 与 Worker 使用同一个镜像和持久化目录；前端镜像的 Nginx 将 `/api/` 转发到 `forklane-api`。

部署前需要现有 `data` 命名空间的 PostgreSQL、集群镜像仓库 `10.43.161.212:5000`，以及 `app/forklane-runtime` Secret：

- `DATABASE_URL`：专用 `forklane` 数据库连接字符串。
- `config.json`：模型和集成配置，`auth.publicOrigin` 设为 `https://forklane.yanmengsss.xyz`。

真实密钥不放进 Git。镜像分别由 `server/Dockerfile` 和 `web/Dockerfile` 构建，推送为清单中的 `forklane/server:main` 与 `forklane/web:main`。更新同名标签后执行 `kubectl -n app rollout restart deployment/forklane-core deployment/forklane-web`。

```sh
kubectl apply -f deploy/k3s/forklane.yaml
kubectl -n app rollout status deployment/forklane-core
kubectl -n app rollout status deployment/forklane-web
kubectl -n app get svc forklane-api forklane-web
```

公网入口由 Nginx Proxy Manager 将 `forklane.yanmengsss.xyz` 的 HTTPS 请求代理到 `app/forklane-web` Service 的 80 端口；公网仅需暴露前端入口。
