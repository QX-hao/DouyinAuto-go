# DouyinAuto-go

用于连接抖音 WebSocket，并运行自动续火花任务。

## 1. 配置

准备 `config.local.yaml` 并填写账号信息。使用 Docker 时，可以在下方 Docker 部分
通过 `curl` 直接下载配置模板。

至少需要填写：

- `session_id`
- `user_id`
- `cookie` 或可用的 session 信息；
- `send_request_template_base64` 等实际发送所需的请求模板。

自动续火花配置示例：

```yaml
spark:
  state_db: "data/spark.db"
  check_interval: 1m
  default_message: "今天也别忘了续火花"
  send_on_start: false
  reply_on_message: false
  daily_at: "08:00"
  timezone: "Asia/Shanghai"
  max_retries: 3
  retry_backoff: 30s
  targets:
    - user_id: "目标用户的 sender_id"
      enabled: true
      # conversation_id: "可选"
      # conversation_short_id: 0
```

`targets[].user_id` 使用收到消息中的 `sender_id`。如果没有填写会话信息，程序需要
先收到目标用户的消息，才能自动记录会话并发送续火花消息。

## 2. 本地运行

运行自动续火花：

```bash
go run ./cmd/douyin-spark -config ./config.local.yaml
```

运行调试 CLI、监听 WebSocket 消息：

```bash
go run ./cmd/douyin-auto \
  -config ./config.local.yaml \
  -listen
```

## 3. Docker 运行

下载配置文件和 Compose 文件：

```bash
curl -fsSL https://raw.githubusercontent.com/QX-hao/DouyinAuto-go/main/config.yaml.example \
  -o config.local.yaml
curl -fsSL https://raw.githubusercontent.com/QX-hao/DouyinAuto-go/main/compose.yaml \
  -o compose.yaml
```

填写 `config.local.yaml` 中的账号和续火花配置。

启动服务：

```bash
docker compose pull
docker compose up -d
docker compose logs -f douyin-spark
```

停止服务：

```bash
docker compose down
```

配置文件会挂载到容器的 `/etc/douyin/config.yaml`，SQLite 数据保存在 Docker volume 中。

## 4. Kubernetes 部署

下载 Kubernetes 配置：

```bash
curl -fsSL https://raw.githubusercontent.com/QX-hao/DouyinAuto-go/main/deploy/k8s/configmap.yaml \
  -o configmap.yaml
curl -fsSL https://raw.githubusercontent.com/QX-hao/DouyinAuto-go/main/deploy/k8s/secret.example.yaml \
  -o secret.yaml
curl -fsSL https://raw.githubusercontent.com/QX-hao/DouyinAuto-go/main/deploy/k8s/pvc.yaml \
  -o pvc.yaml
curl -fsSL https://raw.githubusercontent.com/QX-hao/DouyinAuto-go/main/deploy/k8s/deployment.yaml \
  -o deployment.yaml
```

填写 `configmap.yaml` 中的目标用户 UID，以及 `secret.yaml` 中的账号凭据和请求模板，
然后部署：

```bash
kubectl apply -f secret.yaml \
  -f pvc.yaml \
  -f configmap.yaml \
  -f deployment.yaml
```

查看运行状态和日志：

```bash
kubectl get pods -l app.kubernetes.io/name=douyin-spark
kubectl logs -f deployment/douyin-spark
```

该任务使用 SQLite，Deployment 固定为单副本，PVC 使用 `ReadWriteOnce`。
