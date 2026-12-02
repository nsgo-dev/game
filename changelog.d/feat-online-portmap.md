### Added

- `game/online/portmap`: native default port-mapping provider (`!js`) trying PCP (RFC 6887), NAT-PMP (RFC 6886), and UPnP IGD v2/v1 (`github.com/huin/goupnp`) within a bounded timeout (`DefaultTimeout`), detecting private and CGNAT (`100.64.0.0/10`) external addresses as `ErrDoubleNAT`, renewing mappings in the background until `Close`, and adding `CloseAll` for graceful shutdown while keeping web (`js`) builds free of `goupnp` and socket dependencies (#1446).
