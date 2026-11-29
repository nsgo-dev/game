# backend

`github.com/nsgo-dev/game/pkg/online/backend` 把在线服务的 HTTP 处理器和编译进游戏的 RPC 路由组合为一个可嵌入的 `http.Handler`，让一个服务器进程同时承载 [accounts](accounts.md)、[cloudsave](cloudsave.md)、[leaderboard/selfhost](leaderboard-selfhost.md) 以及游戏自己的服务端调用。

```go
b := backend.New(func(r *http.Request) (backend.Caller, error) {
    claims, err := verifyBearer(r)
    if err != nil {
        return backend.Caller{}, err
    }
    return backend.Caller{AccountID: claims.Subject}, nil
})
if err := b.Mount("/accounts/", accountsService.Handler()); err != nil {
    log.Fatal(err)
}
if err := b.Mount("/saves/", cloudsaveService.Handler()); err != nil {
    log.Fatal(err)
}
if err := b.RPC("claim-daily-reward", func(ctx context.Context, caller backend.Caller, raw json.RawMessage) (any, error) {
    return rewards.Claim(ctx, caller.AccountID)
}); err != nil {
    log.Fatal(err)
}
log.Fatal(http.ListenAndServe(":8080", b))
```

## 挂载

`Mount` 在一个前缀下提供处理器，并在处理器看到请求前去掉该前缀，所以挂载在 `/accounts/` 的账号服务会在 `GET /accounts/v1/me` 响应它自己的 `GET /v1/me`。每个服务保留自己的认证、CORS、校验和错误响应。没有结尾斜杠的前缀会补上一个。对于 `/`、不是规范路径的前缀、位于 `/v1/rpc/` 之下的前缀、含有字母、数字、`-`、`_`、`.` 和 `/` 以外字符的前缀、nil 处理器，以及重复挂载的前缀，`Mount` 返回错误。

## RPC

`RPC` 提供 `POST /v1/rpc/{name}`。名称由字母、数字、`-`、`_` 和 `.` 组成，每个名称只能注册一次。每次调用都会运行传给 `New` 的认证函数，它返回的 `Caller` 与原始 JSON 请求体一起传给处理函数；没有认证函数时，所有 RPC 都返回 401。

| 情况 | 状态码 |
| --- | --- |
| 处理函数返回结果 | 200，结果编码为 JSON |
| 认证失败 | 401 |
| 请求体缺失、不是单个 JSON 值，或超过 1 MiB | 400 |
| 处理函数返回 4xx 或 5xx 的 `backend.StatusError` | 该状态码，附带错误消息 |
| 处理函数返回其他错误，或返回无法编码的结果 | 500，附带通用消息 |

对客户端需要看到的错误（例如“已领取”），返回 `backend.StatusError{Code: http.StatusConflict, Err: err}`，其消息会发送给客户端。其他错误只留在服务端，因此数据库错误的文本不会泄露给玩家。

## 限制

在开始提供服务前注册挂载和 RPC：注册不能与 `ServeHTTP` 并发进行。该 mux 本身不创建协程，也不持有服务存储。令牌校验、限流、服务的 before/after hook 和组合 YAML 配置，在各服务暴露类型化 hook 点之前仍由应用负责。
