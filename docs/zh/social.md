# 社交

`online/social` 包含游戏服务社交功能的内存核心，`online/realtime` 提供经过鉴权的实时 WebSocket、在线状态广播和持久通知收件箱，`online/realtime/client` 则供原生端与 Web 端的 NSGo 游戏连接该服务。

## 队伍

`social.Parties` 管理开放队伍、成员上限、确定性的队长交接和匹配前的排队状态。创建时人数上限小于 1 的队伍可容纳 4 人；队长离开时由最早加入的成员接任，最后一名成员离开时队伍解散。任何成员加入或离开都会清除排队状态，队长需要用新的成员重新排队。

## 好友与屏蔽

`social.Graph` 维护账号之间的好友邀请、好友关系和屏蔽。`AddFriend(a, b)` 向 `b` 发出邀请；若 `b` 已经邀请过 `a`，二者直接成为好友。再次添加好友或已邀请的账号不会改变任何状态。任一方向的屏蔽会以 `ErrBlocked` 拒绝；超过 `MaxFriends`（接受邀请时双方都检查）或 `MaxPendingInvites` 则返回 `ErrLimit`。`RemoveFriend` 在双方同时取消邀请、拒绝邀请或解除好友关系。`Block(a, b)` 记录 `a` 屏蔽了 `b`，并删除二者之间的好友关系或邀请；只有屏蔽者调用 `Unblock(a, b)` 才能解除，`Blocked` 报告任一方向的屏蔽。`Friends(a, state)` 按排序列出 `a` 处于某一状态（或全部状态）的关系。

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
- 客户端到服务端：`follow`、`unfollow`、`status`、`ping`。

### 在线状态与好友自动关注

客户端通过 `follow` 和 `unfollow` 信封关注或取消关注其他账号（受 `Config.MaxFollow` 上限约束，默认 200），并通过 `status` 更新最长 128 字节（`MaxStatusBytes`）的状态文本。只要账号仍有至少一个设备在线，该账号即保持在线；上下线与状态变更会推送给本进程及跨副本的所有关注者。配置 `Config.Friends`（`FriendLister` 接口，可适配 `social.Graph` 或数据库好友存储）后，账号连入时会自动关注其好友并立即收到对方当前的在线状态。

### 持久通知收件箱与 SQL 存储

服务端代码通过 `Service.Notify(ctx, realtime.Notification{To, Code, Subject, Content, Sender, Persistent})` 发送通知：

- 小于 `0` 的事件码保留给内置事件（`CodeFriendRequest = -1`、`CodeFriendAccepted = -2`、`CodeGroupJoinRequest = -3`、`CodeGroupJoinAccepted = -4`、`CodeTournamentRoundEnd = -5`、`CodeReward = -6`）；游戏自定义通知使用 `>= 0` 的事件码。
- 当 `Persistent` 为 `true` 时，通知先写入 `Config.Store` 再实时推送，离线玩家之后可通过 `GET /v1/notifications?cursor=&limit=` 分页拉取，并仅能由收件人通过 `DELETE /v1/notifications/{id}` 删除。
- 当 `Persistent` 为 `false` 时，通知仅推送给当前在线会话，收件人离线时直接丢弃。

`MemoryStore` 在内存中保存持久通知；`online/realtime/sqlitestore`（基于纯 Go `modernc.org/sqlite`）与 `online/realtime/pgstore`（基于 `pgx/v5`）共用 `online/realtime/sqlstore` 中的表结构与查询，并全部通过 `online/realtime/storetest` 契约测试。

### 跨进程总线

在多副本部署中，`Service` 通过 `realtime.Bus` 分发实时通知、在线状态变更和重复会话踢出事件。默认使用进程内 `MemoryBus`；`pgstore.OpenBus(ctx, dsn, channel)` 基于已有 `pgx/v5` 依赖使用 PostgreSQL `LISTEN/NOTIFY`。超过 `MaxBusPayloadBytes` 的持久通知会以紧凑 ID 引用经总线广播，由接收副本从共享 SQL 存储加载完整内容后推送给本地连接。

### 游戏客户端

`online/realtime/client` 为原生与浏览器（`GOOS=js GOARCH=wasm`）上的 NSGo 游戏提供实时客户端。调用 `client.New` 与 `Start(ctx)` 在后台以指数退避维持连接；在游戏主循环的 `Update` 中非阻塞调用 `Poll()` 或 `Drain(fn)` 即可消费 `EventConnected`、`EventDisconnected`、`EventNotification`、`EventStatus` 和 `EventError`。`Follow`、`Unfollow` 与 `SetStatus` 会在重连后自动重放，`ListNotifications` 与 `DeleteNotification` 用于访问 HTTP 收件箱。
