// Package client is experimental: its API and documented formats may change in a minor release; see https://nsgo.games/docs/stability/.
//
// Package client provides a reconnecting realtime WebSocket and notification
// inbox client for NSGo games on both native targets and the browser
// (GOOS=js GOARCH=wasm).
//
// Call New followed by Start to maintain one authenticated WebSocket session
// in the background with exponential backoff. Inside the game loop's Update
// callback, call Poll or Drain without blocking to consume incoming
// notifications, online status updates, and connection lifecycle events.
// Follow, Unfollow, and SetStatus update the active session and are
// automatically replayed after reconnects. ListNotifications and
// DeleteNotification access the persistent notification inbox over HTTP.
package client
