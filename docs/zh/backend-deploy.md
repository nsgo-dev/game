# 部署后端服务

生产环境的账号、云存档和自托管排行榜使用 Postgres。SQLite 适合开发、测试和带持久卷的单节点部署，内存存储仅用于测试。

让 `accountsd`、`cloudsaved` 和 `leaderboardd` 位于同一个 TLS 终止代理之后，并配置限流与健康检查。为每个守护进程指定明确的监听地址，并通过受保护的密钥存储共享 `accountsd genkey` 生成的账号服务密钥集。

使用托管 Postgres 快照或 `pg_dump` 备份，并演练恢复。每个守护进程打开数据库时会创建或迁移自己的 schema；在 Postgres 上迁移会持有咨询锁，因此多个实例可以同时启动。守护进程拒绝 schema 版本比自己更新的数据库，所以应向前升级，而不要让旧二进制连接更新过的数据库。

文件排行榜把排行榜保存在内存中，在接入共享 SQL 存储前只适合单进程。SQLite 文件需要持久卷，WAL 文件必须一同备份。

在每个守护进程的配置中加入 `admin:` 块，为运维人员提供[管理监听地址](admin.md)。把它绑定到私有地址，绝不要用代理向玩家转发的公开地址；只通过 VPN 或带访问控制、终止 TLS 并设置 `X-Forwarded-Proto: https` 的代理暴露它，这样会话 Cookie 才带 `Secure`。运维人员文件放在版本控制中，其 `.totp.yaml` 密钥文件和审计目录放在受保护的存储上，并让共用同一运维人员文件的每个守护进程都能写入它旁边记录已接受 TOTP 验证码的 `.totp-used` 目录；审计目录是只追加的文本，可以像其他日志一样发送到日志存储。

## 健康检查与指标

配置把 `metrics` 设为监听地址时，每个守护进程都会提供部署端点；不设置时这些端点不存在，它们也从不与玩家访问的监听器共用：

```yaml
metrics: 127.0.0.1:9101
```

| 端点 | 响应 |
| --- | --- |
| `GET /healthz` | 进程运行期间返回 `200` |
| `GET /readyz` | 数据库在 2 秒内响应 ping 时返回 `200`，否则返回 `503`；`leaderboardd -data` 检查分数目录是否存在 |
| `GET /metrics` | 下表中的序列，使用 Prometheus 文本格式 |

把负载均衡器的就绪探针指向 `/readyz`，失去数据库的实例会离开轮转，等数据库恢复后再回来；把存活探针指向不依赖数据库的 `/healthz`，这样数据库故障时编排器不会重启所有实例。使用 SQLite 时，`/readyz` 和存储统计通过数据库文件上另开的一个只读句柄读取，所以存储唯一连接上的长时间写入（例如慢磁盘上的大存档）既不会让探针失败，也不必排在抓取之后。这些端点没有身份验证：把 `metrics` 绑定到 `127.0.0.1`、私有网卡，或代理不转发的端口。`metrics` 地址不是回环地址（例如为集群内 Prometheus 设的 `:9101`）时，守护进程启动时会记录一条警告作为提醒。

| 序列 | 守护进程 | 含义 |
| --- | --- | --- |
| `nsgo_http_requests_total{route,code}` | 全部 | 已处理的请求数，按路由模式（例如 `POST /v1/guest`）和状态码区分；没有匹配任何路由的请求计入 `route="unmatched"` |
| `nsgo_http_request_duration_seconds{route}` | 全部 | 处理请求耗时的直方图，从 5 ms 到 10 s |
| `nsgo_accounts_signins_total{method}` | `accountsd` | 返回了凭据的登录次数，`method` 为 `guest`、`register`、`email` 或 `identity` |
| `nsgo_accounts_signin_failures_total{method}` | `accountsd` | 以错误状态码结束的登录次数 |
| `nsgo_accounts_accounts`、`nsgo_accounts_sessions` | `accountsd` | 账号数，以及已登录且尚未登出的设备会话数 |
| `nsgo_cloudsave_accounts` | `cloudsaved` | 至少有一个槽位（有效或已删除）的账号数 |
| `nsgo_cloudsave_slots` | `cloudsaved` | 最新版本是存档而不是删除的槽位数 |
| `nsgo_cloudsave_stored_bytes` | `cloudsaved` | 所有槽位所有保留版本的载荷字节数 |
| `nsgo_leaderboard_entries{board}` | `leaderboardd` | 在排行榜当前周期有分数的账号数 |

账号、会话、槽位和字节数的统计会全表扫描，所以守护进程每 15 秒最多统计一次，其间的抓取都返回上一次的结果；抓取间隔短于 15 秒时会看到重复的值。每次统计 5 秒内未完成就放弃，下一次统计之前的抓取都不含这些序列，并在日志中记录一条警告。围绕 `accounts.New`、`cloudsave.New` 或 `selfhost.New` 构建自己服务器的程序，可以从 `servicehealth` 包得到相同的端点：用 `servicehealth.Requests` 包装玩家处理器，向 `servicehealth.Health` 添加收集器，再用 `servicehealth.Listen` 提供服务，或用 `Register` 挂到另一个监听器上。`servicehealth.AuditCollector` 把 `audit.Writer` 丢弃的记录导出为 `nsgo_audit_dropped_total`。
