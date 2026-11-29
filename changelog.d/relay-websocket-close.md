### Fixed

- `online/netplay`: `WebSocketTransport.Close` no longer reports "use of closed network connection" when its read or ping loop closed the connection first, after the server answered the close frame or dropped the connection (#2420).
