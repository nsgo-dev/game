# portmap

`game/pkg/online/portmap` 是玩家主机网关映射的稳定契约。`Request` 校验传输协议、内部端口和租约时长。提供者返回带有外部地址、续租和关闭操作的 `Mapping`。在安装平台提供者前，默认提供者返回 `ErrUnsupported`。

## 回退到中继

原生 UPnP、NAT-PMP 或 PCP 提供者可以通过 `portmap.SetProvider` 安装。`Open` 返回 `ErrNoGateway`、`ErrRefused`、`ErrDoubleNAT` 或 `ErrUnsupported` 时，玩家主机无法被直接访问，应回退到 `netplay.RelayTransport`。
