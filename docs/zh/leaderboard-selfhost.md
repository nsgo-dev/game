# leaderboard/selfhost

```go
import "github.com/nsgo-dev/game/pkg/online/leaderboard/selfhost"
```

`leaderboard/selfhost` 是可自行部署的排行榜服务，面向跨多个平台运行、或运行在没有游戏服务的平台（Web、Windows、Linux）上的游戏。[`leaderboard`](leaderboard.md) 显示的是 Game Center 和 Play 游戏服务自己的排行榜；这个服务则为所有平台维护同一张榜，以[账号服务](accounts.md)登录的账号为键，所以浏览器里的成绩和手机上的成绩落在同一张榜上。

它是服务端代码，只依赖标准库、YAML 包、`accounts/authtoken` 和 [`admin`](admin.md)（其配置带有 admin 的设置块），不会链接账号服务的数据库驱动。

| 包 | 内容 |
| --- | --- |
| `leaderboard/selfhost` | `Service`、`Config`、`Store` 接口及 `MemoryStore` 与 `FileStore`、`ProofSigner` 和 HTTP `Handler` |
| `leaderboard/selfhost/sqlitestore` | 存于 SQLite 文件的 `Store`（纯 Go，无 cgo）；本地开发、测试或带持久卷的单节点 |
| `leaderboard/selfhost/pgstore` | 存于 Postgres 的 `Store`（生产环境） |
| `leaderboard/selfhost/sqlstore` | 两种存储共用的 SQL 表结构与查询 |
| `cmd/leaderboardd` | 支持 Postgres、SQLite 或目录持久化的独立 HTTP 服务器 |

生产环境请使用 Postgres（`leaderboard/selfhost/pgstore`），但由于排名仍在内存中维护，每张榜仍由单个 `leaderboardd` 进程提供服务。`sqlitestore` 或 `FileStore` 用于本地开发、测试或自行备份的单节点，`MemoryStore` 仅用于测试；详见[部署后端服务](backend-deploy.md)。

## 声明排行榜

服务从带版本号的 YAML 文件读取排行榜：

```yaml
version: 1
audience: leaderboard
proofTTL: 10m
boards:
  - name: high-score
    order: descending
    reset: allTime
  - name: weekly-sprint
    order: ascending
    reset: weekly
    weekStart: monday
    keep: 4
    validation: signed
    min: 1
    max: 3600000
serverKeys:
  - id: 2317febd373fcbcd
    key: hze+0cYruVRddgjkbHzgCeWWJbEsBkn6K8JNHRDf6Wg=
allowedOrigins:
  - https://play.example.com
metrics: 127.0.0.1:9103
```

| 字段 | 含义 |
| --- | --- |
| `version` | 模式版本，`1` |
| `audience` | 处理器接受的令牌受众，缺省为 `leaderboard`；账号服务必须在 `audiences` 中列出它，而且它必须与密钥集的受众不同 |
| `proofTTL` | 游戏服务器的成绩证明最长有效多久，`1s` 到 `24h`；缺省为 `10m` |
| `boards` | 排行榜，按服务列出它们的顺序 |
| `name` | 排行榜在 URL 和数据目录里的键：`a-z`、`0-9`、`.`、`_` 和 `-`，最多 64 个字符，以字母或数字开头 |
| `order` | `descending` 把最高分排在最前（积分），`ascending` 把最低分排在最前（用时） |
| `reset` | `allTime`、`daily`、`weekly`（在 `weekStart` 那天）或 `monthly`；默认按 UTC 午夜重置（`at: "00:00"`、`tz: UTC`） |
| `weekStart` | 周榜重置的那一天，小写英文星期名；缺省为 `monday` |
| `at` | 可选，可重置榜单在目标时区的 24 小时制 `"HH:MM"` 重置时刻（`00:00`..`23:59`）；缺省为 `"00:00"`。总榜（`allTime`）不可设置 |
| `tz` | 可选，可重置榜单计算周期所用的 IANA 时区，如 `Asia/Tokyo` 或 `America/New_York`（拒绝 `"Local"`）；缺省为 `UTC`。总榜（`allTime`）不可设置 |
| `keep` | 日榜、周榜或月榜重置后仍可读取的往期数量，1 到 1000；缺省为 1 |
| `validation` | `signed` 只接受带游戏服务器证明的成绩；缺省则信任玩家的客户端 |
| `min`、`max` | 排行榜接受的分数范围；正负都不超过 2^53-1，保证每个分数在 JavaScript 的 JSON 数字里不失真 |
| `serverKeys` | 游戏服务器签发证明所用的 Ed25519 公钥；`signed` 排行榜至少需要一个 |
| `allowedOrigins` | 允许其页面调用服务的网页 origin；为空时省略 |
| `metrics` | `leaderboardd serve` 在这个地址上提供 `/healthz`、`/readyz` 和 `/metrics`，例如 `127.0.0.1:9103`，使用独立的监听器（见[健康检查与指标](backend-deploy.md#健康检查与指标)）；未设置时省略，此时这些端点都不存在 |

`ParseConfig` 拒绝未知字段、重复键、其他版本、第二个 YAML 文档、不带端口的 `metrics` 地址，以及重复或带路径、查询、片段、用户信息、通配符、1 到 65535 以外端口或 `http`、`https` 以外协议的 origin。可选字段保留文件里写的内容，`Config.Marshal` 按上表的顺序写出字段并在为空时省略 `allowedOrigins`、未设置时省略 `metrics`，所以这种形式的文件解析后再写出，逐字节不变。

## 排名

排行榜为每个账号记录它在当前周期内的最好成绩。只有按排行榜的顺序胜过该账号最好成绩的分数才会计入；相同的分数保留较早的那一次。分数相同时先达到的排在前面，再按账号 ID 排序，所以每个条目都有自己的名次。

周期通过 [`liveops/schedule`](liveops.md#墙上时钟计划) 计算，默认按 UTC 午夜重置（`at: "00:00"`、`tz: UTC`），因此未设置 `at` 和 `tz` 的榜单会生成与此前完全一致的 UTC 午夜周期 ID。设置 `at` 和 `tz` 可将榜单重置对齐到游戏的本地运营重置时间（例如 `at: "04:00"`、`tz: Asia/Tokyo`，或带夏令时的 `America/New_York`）。日榜、周榜或月榜在重置时开始一个新的空周期，上一个周期仍可读取，更早的周期按 `keep` 的数量保留。每个周期都有 ID：总榜为 `all`，月榜为 `YYYY-MM`，其余为周期在目标时区的本地开始日期，例如 `2026-11-23`。查询用 `current`（默认）、`previous` 或往期的 ID 指定周期。

```go
svc, err := selfhost.New(ctx, cfg, selfhost.Options{
	Store:  store,      // selfhost.OpenFileStore("scores", selfhost.FileStoreOptions{})
	Tokens: verifier,   // authtoken.NewVerifierFor(keySet, cfg.TokenAudience())，不要用 authtoken.NewVerifier
	Logger: slog.Default(),
})

res, err := svc.Submit(ctx, selfhost.Submission{Board: "high-score", Account: claims.Subject, Score: 4200})
// res.Entry.Rank、res.Improved、res.Period.ID

page, err := svc.Top(ctx, "high-score", "current", 0, 25)               // 第 1-25 名
near, err := svc.Around(ctx, "weekly-sprint", "previous", account, 5)   // 上下各 5 名
pals, err := svc.Friends(ctx, "high-score", "", friendIDs)              // 这些账号的排名
```

| 方法 | 作用 |
| --- | --- |
| `Submit` | 在排行榜的当前周期记录一个分数；`Result.Improved` 表示它是否成为该账号的最好成绩 |
| `Top` | 从第 `offset+1` 名起最多 `limit` 个条目（最多 100） |
| `Around` | 该账号的条目及其上下各最多 `radius` 个条目（最多 50）；靠近两端时窗口会平移，保持大小不变 |
| `Friends` | 游戏提供的最多 200 个账号（平台好友列表或游戏自己的社交关系）的条目，每个都带它在整张榜上的名次 |
| `Rank` | 单个账号的条目 |
| `Boards` | 所有排行榜及其当前周期和仍可读取的往期 |

错误有 `ErrUnknownBoard`、`ErrUnknownPeriod`（没有这个周期，或已不再保留）、`ErrNotRanked`、`ErrInvalidAccount`、`ErrScoreOutOfRange`、`ErrProofRequired`、`ErrInvalidProof`、`ErrProofExpired` 和 `ErrInvalidQuery`。

每个周期在内存里是一个顺序统计跳表，所以每次查询的开销是 O(log n) 加上返回的条目数。在一百万个账号的排行榜上，基准测试取前 100 名约 7 µs，取榜单深处的 100 个条目约 60 µs，取账号附近的条目约 40 µs，提交约 10 µs（`go tool nsgo test ./pkg/online/leaderboard/selfhost -run '^$' -bench .`）；任何查询超过 50 ms 时基准测试失败，CI 在每个拉取请求上运行这些查询基准测试。

## 服务器校验的成绩

客户端可以发送任意分数。`validation: signed` 的排行榜只接受带游戏服务器证明的成绩：服务器判定一局比赛或检查完回放后，对排行榜、账号和分数签名，把证明交给该玩家的客户端，客户端连同分数一起提交。

```go
key, err := authtoken.ParsePrivateKey(pemData) // 来自 leaderboardd genkey
prover, err := selfhost.NewProofSigner(key)
proof, err := prover.Sign("weekly-sprint", claims.Subject, result.TimeMillis)
// 把 proof 随比赛结果发给玩家
```

证明的形式是 `v1.<密钥 id>.<unix 秒>.<签名>`，即对排行榜、账号、分数和时间的 Ed25519 签名。服务拒绝缺少证明的成绩（`ErrProofRequired`），拒绝由不在 `serverKeys` 里的密钥签发、针对其他排行榜、账号或分数、或签发时间在未来的证明（`ErrInvalidProof`），也拒绝超过 `proofTTL` 的证明，以及在每日或每周排行榜上于当前周期开始之前签发的证明（`ErrProofExpired`），所以重置之前签发的成绩不会计入重置之后的周期。`Options.Leeway` 容许机器之间的时钟偏差。证明里写明了账号，所以玩家无法提交别人的证明。

## 操作符、元数据与月度周期

排行榜可以声明 `operator: best|set|increment|decrement`、`metadataMaxBytes` 和 `reset: monthly`。`best` 是默认值，保留更好的分数。`set` 替换分数，`increment` 加上提交的分数（不能为负），`decrement` 减去它；结果超出 `MaxSafeScore` 时返回 `score_out_of_range`。这三个操作符都要求 `validation: signed`，否则客户端可以提交任意变化；配置会拒绝未知的操作符。提交可以带一个子分数和一个 JSON 元数据对象，它们与分数一起替换条目中的值：在 best 榜上，分数相同时子分数较高者胜出；元数据大小受 `metadataMaxBytes` 限制（0 到 4096，为零时为 4096）。服务器证明签署的是榜单、账号和分数，不包括子分数和元数据。月度榜在每个 UTC 日历月的第一天重新开始，周期命名为 `YYYY-MM`。不含这些字段的配置含义不变。

## HTTP

`Service.Handler` 以 JSON 提供服务。除 `GET /v1/openapi.yaml` 外，每个请求都在 `Authorization: Bearer <token>` 里携带玩家的账号令牌；处理器用 `Options.Tokens` 离线校验，只接受签给配置中受众的令牌（见[令牌受众](accounts.md#令牌受众)），所以玩家发给游戏服务器的令牌无法替玩家提交成绩；`New` 拒绝其他受众的校验器，也拒绝接受其密钥集中游戏服务器受众的校验器，配置也不能写 `accounts`（账号服务自身的受众）。令牌的主体就是提交成绩的账号，所以玩家只能提交自己的成绩。完整的机器可读契约以 [OpenAPI 3.1 描述文件](https://nsgo.games/schemas/leaderboard-selfhost-openapi.v1.yaml) 发布，也通过 `GET /v1/openapi.yaml` 在线提供。

| 请求 | 响应 |
| --- | --- |
| `GET /v1/openapi.yaml` | YAML 格式的 OpenAPI 3.1 描述（无需认证） |
| `GET /v1/boards` | `{"boards": [{"name", "order", "operator", "metadataMaxBytes", "reset", "validation", "current", "previous"}]}` |
| `POST /v1/boards/{board}/scores` `{"score", "subscore", "metadata", "proof"}` | `{"period", "entry", "total", "improved"}` |
| `GET /v1/boards/{board}/top?period=&offset=&limit=` | 一页条目；缺省 `limit` 为 25 |
| `GET /v1/boards/{board}/around?period=&radius=` | 令牌所属账号附近的一页条目；缺省 `radius` 为 5 |
| `POST /v1/boards/{board}/friends?period=` `{"accounts": [id]}` | 这些账号的一页条目 |

页面会去掉运维人员隐藏的账号（见[运维路由](#运维路由)），令牌自己的账号除外，被隐藏账号之下的名次随之前移。一页是 `{"board", "period", "total", "entries"}`，周期是 `{"id", "start", "end"}`（总榜没有 `start` 和 `end`），条目是 `{"rank", "account", "score", "subscore", "metadata", "achieved"}`。错误是 `{"error": code}`：`invalid_token` 401；`proof_required`、`invalid_proof` 和 `proof_expired` 403；`unknown_board`、`unknown_period` 和 `not_ranked` 404；`bad_request`、`invalid_account`、`invalid_metadata` 和 `score_out_of_range` 400；`request_too_large` 413；`unavailable` 503；`internal` 500。

条目里是账号 ID；要显示名字的游戏到自己的玩家资料里查找。对 `allowedOrigins` 中的 origin，处理器会应答 CORS 预检请求并允许 `Authorization` 和 `Content-Type`；其他 origin 不会收到 CORS 响应头。处理器要放在 TLS 和限流器之后。

## 存储

服务把记录保存在 `Store` 里。`NewMemoryStore` 用于测试。`OpenFileStore` 为每个排行榜周期保存一个 JSON Lines 文件，路径为 `<dir>/<board>/<period>.jsonl`，每创一次新的最好成绩写一行：

```json
{"account":"3f9a...","score":4200,"achieved":"2026-11-24T09:15:02.5Z"}
```

`New` 读取这些文件。它截掉崩溃时写了一半的最后一行，把大多是已被超越的成绩的文件改写为每个账号一行，并删除比排行榜保留的周期更早的周期；重置发生时也会随即删除。写入失败时会撤回已写的部分，所以文件里不会留下已告知客户端丢失的成绩。`New` 只删除它能归位的周期：从配置里移除的排行榜的成绩，以及在排行榜修改 `reset` 或 `weekStart` 之前保存的周期，都留在磁盘上，不再提供，并记录一条警告。比当前周期更晚的周期（开机时时钟落后的机器会看到这种情况）会保留下来，等时钟走到它时再提供。`FileStoreOptions.Sync` 让每次写入都刷到磁盘，适用于可能断电的机器。成绩之外的运维改动，即被隐藏的账号和手动重置，保存在 `<dir>/_admin.yaml` 中，这是一个带版本的 YAML 文件（见[文件格式](formats.md)），通过临时文件加重命名改写；删除账号的条目时也以同样方式改写其周期文件。自己实现的 `Store` 需要提供 `Load`、`Save`、`Drop`、`DeleteAccount`、`LoadAdmin`、`SaveHidden`、`DeleteHidden` 和 `SaveReset`。

## SQL 持久化

`selfhost/sqlitestore.Open` 打开纯 Go 的 SQLite 数据库，`selfhost/pgstore.Open` 打开 Postgres；把任一存储传给 `selfhost.New` 即可。两者都会创建 `leaderboard_records` 表（每个榜单、周期和账号一行，含分数、达成时间、子分数和元数据），以及 `leaderboard_hidden`（每个被隐藏的账号一行）和 `leaderboard_resets`（每次手动重置一行），并在 `leaderboard_schema` 中记录结构版本（3）；版本 1 的数据库会加上子分数和元数据两列，原有行读作子分数 0、没有元数据；版本 2 的数据库会加上这两张新表；更新的版本会被拒绝。每次写入都是一个事务：在 best 榜上保留更好的分数，其次是更高的子分数，因此重试和并发写入不会用较差成绩覆盖最佳成绩；在 set、increment 或 decrement 榜上保存服务计算出的结果。服务仍在内存中排名，所以一个榜单只能由一个进程提供服务。SQLite 使用单写连接和 WAL 模式；Postgres 在迁移和每条记录的写入时获取事务级 advisory lock。

## leaderboardd

```sh
leaderboardd init   -config leaderboards.yaml
leaderboardd genkey -key server.pem
leaderboardd serve  -config leaderboards.yaml -keyset keys.yaml -data scores -addr :8082
LEADERBOARD_POSTGRES_DSN=postgres://... leaderboardd serve -config leaderboards.yaml -keyset keys.yaml -addr :8082
```

`init` 写出一份只有一个总榜 `high-score` 且不含 `allowedOrigins` 的配置供修改；如果网页构建需要从其他 origin 调用该服务，请在 `serve` 之前把游戏页面的 origin 加入 `leaderboards.yaml` 的 `allowedOrigins`。`genkey` 写出一个游戏服务器签名密钥，并打印要粘贴进配置的 `serverKeys` 条目。`serve` 用账号服务的密钥集文件（由 `accountsd genkey` 写出）校验玩家令牌，只接受配置中 `audience` 的令牌，如果它等于密钥集的受众（即游戏服务器的受众）就拒绝启动，把成绩保存在 `-data` 下，收到 SIGINT 或 SIGTERM 时停止。`-sync` 在确认每条成绩之前先把它刷到磁盘，适用于可能断电的机器。也可以不用 `-data`，改用 `-sqlite <file>` 把成绩保存在 SQLite 数据库中，或用 `-postgres <dsn>`（或 `LEADERBOARD_POSTGRES_DSN`）保存在 Postgres 中；三者同时给出多个时 `serve` 会拒绝。设置了 `metrics` 时，`serve` 还会在该地址上响应 `/healthz`、`/readyz` 和 `/metrics`，导出请求和每个排行榜当前周期的条目数（见[健康检查与指标](backend-deploy.md#健康检查与指标)）。

`leaderboards.yaml` 末尾可选的 `admin:` 块让 `serve` 在单独的地址上运行[管理监听地址](admin.md)，接受运维人员会话和账号服务签发的 `admin` 持有者令牌，并提供[运维路由](#运维路由)；没有该块时不存在任何管理路由。配置拒绝把 `admin` 用作 `audience`。

## 运维路由

`Service.AdminRoutes` 返回排行榜的运维路由；配置中有 `admin:` 块时，`leaderboardd serve` 把它们加到自己的[管理监听地址](admin.md)上。每条路由要求一个权限，每次改变状态的调用都会写入一条审计记录，记下运维人员，作用对象为 `board:<board>/<account>` 或 `board:<board>`。内置的 `moderator` 角色可以读取、删除和隐藏；`operator` 和 `owner` 还可以重置。

| 请求 | 权限 | 响应 |
| --- | --- | --- |
| `GET /admin/v1/leaderboard/boards` | `leaderboard.read` | `{"boards": [{"name", "reset", "current", "previous", "hidden"}]}`，每个周期带有条目数 `entries`，`hidden` 是该榜上被隐藏的账号数 |
| `GET /admin/v1/leaderboard/boards/{board}/entries?period=&account=&offset=&limit=` | `leaderboard.read` | 一页条目，排名包括被隐藏的条目，每条带 `"hidden"`；给出 `account` 时只返回该账号的条目 |
| `DELETE /admin/v1/leaderboard/boards/{board}/entries/{account}?period=` | `leaderboard.delete` | `{"board", "account", "periods"}`，最新的周期在前；`period` 必填：`current`、`previous`、仍保留的周期 ID，或表示从该榜清除此账号的 `all` |
| `GET /admin/v1/leaderboard/boards/{board}/hidden` | `leaderboard.read` | `{"hidden": [{"account", "until", "reason", "by", "at"}]}` |
| `POST /admin/v1/leaderboard/boards/{board}/hide` `{"account", "until", "reason"}` | `leaderboard.hide` | 当前生效的隐藏 |
| `POST /admin/v1/leaderboard/boards/{board}/unhide` `{"account"}` | `leaderboard.hide` | 204；审计动作为 `leaderboard.unhide` |
| `POST /admin/v1/leaderboard/boards/{board}/reset` | `leaderboard.reset` | `{"board", "current", "previous"}` |

每项改动都经过内存中的排名，所以下一次查询就能看到；同时写入存储，所以重启后依然有效。删除的条目从 `top`、`around` 和 `friends` 中消失，其下的名次随之前移。被隐藏的账号不出现在其他玩家的任何页面中，对他们而言其下的名次也随之前移；而该账号自己的 `top`、`around`、`friends` 和提交结果仍会显示它，名次按它在未被隐藏账号中的位置计算。`until` 是未来的 RFC 3339 时间，到时隐藏结束；不给出时账号一直隐藏到被取消隐藏。`reason`（最多 256 字节）和运维人员只供运维查看，从不展示给玩家。重置每日、每周或每月榜时，当前周期在当前这一秒结束，并开始一个 ID 为该 UTC 时间（`20261125T163000Z`）的新周期，一直持续到被截断的周期原本的结束时间；结束的周期成为 `previous`，排行榜按 `keep` 保留更早的周期，自身的定期重置照常进行。总榜不保留更早的周期，所以重置会删除全部条目。同一秒内再次重置，或因时钟回拨而早于该榜上一次重置的重置，返回 `reset_too_soon`（409）。删除的审计记录列出每条被删条目的周期、分数、子分数和达成时间，重置的审计记录写明删除的条目数，因此运维失误可以查明并手工修复。错误是 `{"error": code}`：`bad_request` 和 `invalid_account` 400，`unauthorized` 401，`forbidden` 和 `csrf` 403，`unknown_board`、`unknown_period`、`not_ranked` 和 `not_hidden` 404，`request_too_large` 413，`unavailable` 503，`internal` 500。这些路由与玩家路由一起列在 [OpenAPI 描述文件](https://nsgo.games/schemas/leaderboard-selfhost-openapi.v1.yaml)中。

在 Go 中，`Service.DeleteAccount`、`Hide`、`Unhide`、`HiddenAccounts` 和 `ResetBoard` 完成同样的操作；`DeleteAccount(ctx, board, selfhost.AllPeriods, account)` 从该榜清除账号数据：它还会在服务不提供的周期中删除该账号，并移除对它的隐藏及其原因和运维人员；即使服务提供的周期里没有它的条目也会成功。`Top` 和 `Friends` 显示任何玩家看到的内容；`TopAs` 和 `FriendsAs` 接受查看的账号，HTTP 处理器从令牌中取得它。与其他进程共享 Postgres 存储时，在一个进程中所做的改动和成绩一样，要等其他进程重启后才能看到。

## 锦标赛生命周期核心

`selfhost.Tournament` 为限额竞赛提供确定性的生命周期边界。`Join` 检查赛程窗口和 `MaxEntrants`，`Submit` 检查 `JoinRequired` 与 `MaxAttempts`，`Round` 根据配置的持续时长计算重复窗口。每一轮各自保存最佳成绩和尝试次数，因此 `MaxAttempts` 按轮计算；最后一轮在 `End` 结束，即使因此短于设定时长。`EndRound` 按轮次顺序结算所有已经结束的轮次，每轮只结算一次，按账号 ID 为同分结果确定排序，并在不持有锦标赛锁的情况下通过 `OnRoundEnd` 传递每轮的排名条目；向已结算轮次提交成绩返回 `ErrTournamentClosed`。该核心保存在内存中：重启会丢失参赛者、成绩以及哪些轮次已结算，因此持久化适配器必须先记录已结束的轮次，再启用奖励发放。

另见[部署后端服务](backend-deploy.md)，了解生产存储和守护进程拓扑。
