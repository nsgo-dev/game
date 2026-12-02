// Package social is experimental: its API and documented formats may change in a minor release; see https://nsgo.games/docs/stability/.
//
// Package social provides a game server's social features: the friend and block graph (in-memory Graph, persistent Store implementations via sqlstore/sqlitestore/pgstore, and the HTTP/config-backed Service with friend codes, invite rate limits, identity import and notifications), groups with roles (Groups), parties that queue together (Parties) and chat channels with moderation and retention (Chat).
package social
