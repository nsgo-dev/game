# 社交

`online/social` 提供游戏服务端的社交层：好友与屏蔽关系图（内存版 `Graph`、SQLite 与 Postgres 持久化 `Store` 以及带配置与 HTTP 接口的 `Service`）、带角色的群组（`Groups`）、一起排队的队伍（`Parties`）以及带审核的聊天频道（`Chat`）。`online/realtime` 提供经过鉴权的实时 WebSocket、在线状态广播和持久通知收件箱，`online/realtime/client` 则供原生端与 Web 端的 NSGo 游戏连接该服务。

## 队伍

`social.PartyService` 通过 `online/realtime` 管理临时队伍，让好友在赛前组队、赛后继续保持同一队伍，并将整支队伍合并为一张匹配票据排队：

- **开放与封闭队伍**：`Create(ctx, leader, maxSize, open, label)` 创建队伍（`maxSize < 1` 时默认 `DefaultPartyMaxSize = 4`，上限由 `MaxPartySize` / `64` 控制；`label` 须为不超过 `MaxPartyLabelBytes = 128` 的合法 UTF-8）。队长已属于本副本 `MaxPartiesPerAccount`（默认 `DefaultMaxPartiesPerAccount = 8`）个队伍时，`Create` 返回 `ErrPartyFull`，避免单个账号占满本副本的队伍表；除此之外，一个账号可同时带领或加入多个队伍。`Join(ctx, partyID, member)` 在队伍开放或 `member` 持有有效邀请时直接加入（`PartyJoined`），在队伍封闭时记录入队申请并向队长推送 `CodePartyJoinRequest`（`PartyRequested`）。`Accept` 允许队长批准申请（向申请者推送 `CodePartyJoinAccepted`）或被邀请者接受自己的邀请。
- **邀请与屏蔽**：`Invite(ctx, partyID, inviter, invitee)` 通过 `online/realtime` 发送 `CodePartyInvite` 通知（受 `InviteTTL`、`InviteRateLimit` 与 `PartyOptions.Friends` 的 `Blocked` 屏蔽检查及可选 `RequireFriendToInvite` 约束）。`Kick`、`Promote`、`SetOpen`、`SetLabel`、`Decline` 与 `CloseParty` 均校验队长权限。
- **确定性队长交接与断线宽限**：队长调用 `Leave` 或在 `online/realtime` 上断线超过 `LeaderGracePeriod`（默认 `15s`，多设备在线不会误触发）后，断线成员被移出队伍并确定性地由最早加入的剩余成员（`Members[0]`）接任队长；最后一名成员离开时队伍解散。
- **匹配与座位预留**：队长调用 `Queue(ctx, partyID, leader, mode, region, properties)` 会为全部当前成员生成一张带 `QueueProperties`（`Rating`、`Deadline`、`Strings`、`Numbers`、`Query`、`MinCount`、`MaxCount`、`CountMultiple`）的 `gameserver.Ticket`，已有等待票据时返回 `ErrPartyPending`。任何成员变动（`Join`、`Accept`、`Leave`、`Kick`、`CloseParty` 或断线超时）都会自动向 `PartyMatchmaker` 取消当前票据。调用 `DeliverMatch` 会向每位成员推送 `CodePartyMatchFound`（包含 `Matchup` 及各自对应的 `gameserver.SignedReservation`），同时保留队伍供下一局继续排队。
- **队内小消息**：`SendData(ctx, partyID, sender, opcode, payload)` 以 `CodePartyData` 将不超过 `MaxPartyDataBytes = 2048` 字节的消息中继给其他成员，并受 `DataRateLimit` 限流。
- **跨进程路由与实时套接字**：队伍状态保存在创建它的副本内存中，队伍 ID 内嵌所属节点标识，来自任意副本的操作都会经 `realtime.Bus` 自动路由到拥有该队伍的节点。`NewPartyService` 会在 `PartyOptions.Realtime` 上注册 `"party"` 消息处理器，供 `online/realtime/client` 通过 `Client.Request` 调用 `create`、`get`、`join`、`accept`、`decline`、`invite`、`leave`、`kick`、`promote`、`close`、`set_open`、`set_label`、`queue`、`cancel_queue` 与 `data`。

```go
rt, _ := realtime.NewService(realtime.Config{})
defer rt.Close()
mm := gameserver.NewMatchmaker(4)
parties, _ := social.NewPartyService(social.PartyOptions{
	Realtime:   rt,
	Matchmaker: mm,
})
defer parties.Close()

p, _ := parties.Create(context.Background(), "ana", 4, true, "coop")
_, _, _ = parties.Join(context.Background(), p.ID, "ben")
_, _ = parties.Queue(context.Background(), p.ID, "ana", "coop", "eu", social.QueueProperties{
	Rating:  1200,
	Strings: map[string]string{"version": "1.0"},
})
```

对于不需要实时通知、限流或跨副本路由的单进程轻量调用方，`social.NewParties()` 保留同步内存版 `Parties`（`Create`、`Get`、`Join`、`RequestJoin`、`Accept`、`Leave`、`Kick`、`Promote`、`Close`、`SetOpen`、`SetLabel`、`SetPending`）。

## 好友与屏蔽

两个账号之间的每种关系都以两条有向边 `Edge{Account, Other, State, Updated}`（`StateFriend`、`StateInviteSent`、`StateInviteReceived`、`StateBlocked`）保存在存储中，并在单个事务里原子更新：

- `AddFriend(a, b)` 向 `b` 发出邀请；若 `b` 已经邀请过 `a`，则双方同时变为互为好友（`StateFriend`）；重复添加好友或已邀请对象不会改变状态。任一方向的屏蔽以 `ErrBlocked` 拒绝；超过 `MaxFriends`（接受邀请时同时检查双方）或 `MaxPendingInvites` 则以 `ErrLimit` 拒绝。
- `RemoveFriend(a, b)` 在双方同时取消发出的邀请、拒绝收到的邀请或解除互为好友关系，但绝不会解除屏蔽。
- `Block(a, b)` 将 `a -> b` 设为 `StateBlocked`，并原子删除 `b -> a` 的非屏蔽边，同时保留 `b` 原本对 `a` 的屏蔽。只有屏蔽者调用 `Unblock(a, b)` 才能解除屏蔽，`Blocked(a, b)` 报告任一方向的屏蔽，供聊天、队伍和排行榜检查。
- `Friends(ctx, account, state, cursor, limit)` 返回按 `Other` 字节升序（Postgres 使用 `COLLATE "C"`）排列的游标分页 `EdgePage`，可按 `state` 过滤，空值返回全部状态。

### 服务、YAML 配置、好友码、导入与 HTTP

`social.Service` 在 `social.Store`（`NewMemoryStore`、`pkg/online/social/sqlitestore.Open` 或 `pkg/online/social/pgstore.Open`，均由 `pkg/online/social/storetest.Run` 校验）之上提供带版本 YAML `Config`（`version: 1`，见[文件格式](formats.md)）：

```yaml
version: 1
audience: social
maxFriends: 100
maxPendingInvites: 50
inviteRateLimit:
  limit: 20
  window: 1h
allowedOrigins:
  - https://play.example.com
```

- **邀请限流**：`inviteRateLimit` 按滚动时间窗口限制单个账号发送新好友邀请的频率（超限时返回 `ErrRateLimited` / HTTP 429）。接受收到的邀请、重复添加已有好友或已邀请对象，以及命中屏蔽均不消耗配额。
- **好友码**：`FriendCode` 确定性地生成并持久化唯一的 8 位好友码（`XXXX-XXXX`，发生碰撞时自动重试）。`AccountByFriendCode` 与 `AddFriendByCode` 会规范化大小写和空格，并严格走相同的邀请、接受、屏蔽、上限与限流规则。配置 `disableFriendCodes: true` 可关闭好友码功能。
- **平台好友导入**：`ImportFriends(ctx, account, provider, subjects)` 通过 `Options.Identities`（即 `accounts.Store.AccountByIdentity`）把 Steam 或 Game Center 等平台好友 ID 映射到账号，并逐个调用 `AddFriend`，遵守屏蔽、上限与限流规则。
- **通知回调**：`Options.Notifier` 接收 `EventInviteReceived` 和 `EventInviteAccepted` 事件（`Event{Kind, To, From, At}`），可直接转发给 `pkg/online/realtime.Service.Notify`。
- **HTTP 路由**：`Service.Handler()` 在 `/v1/friends` 下提供基于 `Config.TokenAudience()`（默认 `"social"`）Bearer 令牌认证的接口；可通过 `backend.Backend.MountSocial(svc.Handler())` 直接挂载到可嵌入的 `pkg/online/backend.Backend`：

| 请求 | 响应 |
| --- | --- |
| `GET /v1/friends?state=&cursor=&limit=` | `{"edges": [...], "next": "..."}` |
| `POST /v1/friends` `{"account"}` 或 `{"code"}` | `{"account", "result": "invited"\|"accepted"\|"unchanged"}` |
| `DELETE /v1/friends/{account}` | `{"removed": true\|false}` |
| `POST /v1/friends/blocks` `{"account"}` | `{"blocked": true}` |
| `DELETE /v1/friends/blocks/{account}` | `{"unblocked": true\|false}` |
| `GET /v1/friends/code` | `{"code": "XXXX-XXXX"}` |
| `POST /v1/friends/import` `{"provider", "subjects"}` | `ImportResult` |

### 排行榜服务端好友范围

`*social.Service` 与 `*social.Graph` 均实现了 `FriendIDs(ctx, account, limit) ([]string, error)`，直接满足 `pkg/online/leaderboard/selfhost.FriendGraph`。传入 `selfhost.Options{Friends: socialSvc}` 后，排行榜的 `GET /v1/boards/{board}/friends`、`POST /v1/boards/{board}/friends` 以及 `Service.FriendsOf` 会直接从服务端好友图读取调用者的互为好友，而不再信任客户端请求体提供的账号列表。

### 内存关系图

对于不需要 SQL 持久化或 HTTP 路由的轻量测试或内嵌调用方，`social.NewGraph()` 保留了原有的同步内存版 `Graph`（支持 `MaxFriends`、`MaxPendingInvites` 和 `FriendIDs`）。

## 群组

`social.Groups` 管理带有所有者、管理员、成员、申请中和已封禁角色的群组。开放群组直接接纳加入的账号为成员，封闭群组把它记为申请中，再次加入不会改变账号已有的角色。`MaxMembers` 限制所有者、管理员和成员的人数，不计申请。只有所有者或管理员可以 `Promote`，且只能把成员提升为管理员；所有者不能离开自己的群组，已封禁的账号不能通过离开来解除封禁，`Search` 按不区分大小写的名称前缀查找群组。

## 聊天

`social.Chat` 维护频道成员和消息。`ChannelID` 为房间、群组或私聊频道生成 ID，私聊频道会对两个账号排序，使双方得到同一个频道。`BeforeSend` 可以在消息保存前改写或拒绝它，用作审核过滤；`MaxBytes` 限制消息内容大小，群组频道只接受已加入的账号发送的消息，私聊频道只接受其两个账号发送的消息，`Blocks` 在任一方屏蔽另一方时拒绝私聊，`Sweep` 删除超过 `Retention` 的消息。发送者可以 `Edit` 或 `Delete` 自己的消息；已删除的消息仍保留在 `History` 和从某条消息 ID 向前翻页的 `HistoryBefore` 中的原位置。

## 实时通知

`online/realtime.Service` 在 `GET /v1/socket` 为每个 `(account, device)` 提供一条经过鉴权的 WebSocket 连接，同时提供基于 HTTP 的持久通知收件箱（支持游标分页的 `GET /v1/notifications` 和 `DELETE /v1/notifications/{id}`）。可通过 `backend.Backend.MountRealtime(svc.Handler())` 直接挂载到组合后端的 `/v1/socket` 与 `/v1/notifications` 路由，或使用 `Mount` 挂载到自定义前缀下。

### 握手鉴权与信封格式

客户端在 WebSocket 握手阶段携带由 `Config.Verify` 校验的账号令牌：

- 原生客户端通过 `Authorization: Bearer <token>` 请求头鉴权，并协商子协议 `nsgo-realtime.v1`。
- 浏览器（`js/wasm`）客户端无法为 `WebSocket` 设置自定义 HTTP 头，因此通过 `Sec-WebSocket-Protocol` 携带 `realtime.EncodeAuthSubprotocol(token)` 与 `nsgo-realtime.v1`，服务端响应中仅返回 `nsgo-realtime.v1`。
- 可选的 `?device=<id>` 查询参数或 `X-Device-ID` 请求头将连接绑定到 `(account, device)`。同一 `(account, device)` 的重复登录默认使用 `DuplicateReplaceOld`（以关闭码 `4000` 关闭旧连接），也可配置 `DuplicateRejectNew` 以 HTTP `409 Conflict` 拒绝新连接。

所有消息均以 UTF-8 JSON 文本帧传输，采用严格校验的版本化信封 `{v, type, id, body}`（`v: 1`）：

- 服务端到客户端：`welcome`、`notification`、`status`、`ack`、`error`。
- 客户端到服务端：`follow`、`unfollow`、`status`、`ping`、`party`。

### 在线状态与好友自动关注

客户端通过 `follow` 和 `unfollow` 信封关注或取消关注其他账号（受 `Config.MaxFollow` 上限约束，默认 200），并通过 `status` 更新最长 128 字节（`MaxStatusBytes`）的状态文本。只要账号仍有至少一个设备在线，该账号即保持在线；上下线与状态变更会推送给本进程及跨副本的所有关注者。配置 `Config.Friends`（`FriendLister` 接口，可适配 `social.Graph` 或数据库好友存储）后，账号连入时会自动关注其好友并立即收到对方当前的在线状态。

### 持久通知收件箱与 SQL 存储

服务端代码通过 `Service.Notify(ctx, realtime.Notification{To, Code, Subject, Content, Sender, Persistent})` 发送通知：

- 小于 `0` 的事件码保留给内置事件（`CodeFriendRequest = -1`、`CodeFriendAccepted = -2`、`CodeGroupJoinRequest = -3`、`CodeGroupJoinAccepted = -4`、`CodeTournamentRoundEnd = -5`、`CodeReward = -6`、`CodePartyInvite = -7`、`CodePartyJoinRequest = -8`、`CodePartyJoinAccepted = -9`、`CodePartyUpdated = -10`、`CodePartyClosed = -11`、`CodePartyMatchFound = -12`、`CodePartyData = -13`）；游戏自定义通知使用 `>= 0` 的事件码。
- 当 `Persistent` 为 `true` 时，通知先写入 `Config.Store` 再实时推送，离线玩家之后可通过 `GET /v1/notifications?cursor=&limit=` 分页拉取，并仅能由收件人通过 `DELETE /v1/notifications/{id}` 删除。
- 当 `Persistent` 为 `false` 时，通知仅推送给当前在线会话，收件人离线时直接丢弃。

`MemoryStore` 在内存中保存持久通知；`online/realtime/sqlitestore`（基于纯 Go `modernc.org/sqlite`）与 `online/realtime/pgstore`（基于 `pgx/v5`）共用 `online/realtime/sqlstore` 中的表结构与查询，并全部通过 `online/realtime/storetest` 契约测试。

### 跨进程总线

在多副本部署中，`Service` 通过 `realtime.Bus` 分发实时通知、在线状态变更、重复会话踢出和跨副本队伍路由事件。默认使用进程内 `MemoryBus`；`pgstore.OpenBus(ctx, dsn, channel)` 基于已有 `pgx/v5` 依赖使用 PostgreSQL `LISTEN/NOTIFY`。超过 `MaxBusPayloadBytes` 的持久通知会以紧凑 ID 引用经总线广播，由接收副本从共享 SQL 存储加载完整内容后推送给本地连接。

### 游戏客户端

`online/realtime/client` 为原生与浏览器（`GOOS=js GOARCH=wasm`）上的 NSGo 游戏提供实时客户端。调用 `client.New` 与 `Start(ctx)` 在后台以指数退避维持连接；在游戏主循环的 `Update` 中非阻塞调用 `Poll()` 或 `Drain(fn)` 即可消费 `EventConnected`、`EventDisconnected`、`EventNotification`、`EventStatus` 和 `EventError`。`Follow`、`Unfollow` 与 `SetStatus` 会在重连后自动重放，`Request` / `Send` 用于收发 `realtime.TypeParty` 等应用信封并等待服务端 `ack` 或 `error`，`ListNotifications` 与 `DeleteNotification` 用于访问 HTTP 收件箱。
