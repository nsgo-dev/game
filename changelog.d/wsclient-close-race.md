### Fixed

- `pkg/online/wsclient`: `Client.Close` no longer reports "use of closed network connection" when the server answers the close frame or drops the connection before `Close` closes the socket itself (#2729).
