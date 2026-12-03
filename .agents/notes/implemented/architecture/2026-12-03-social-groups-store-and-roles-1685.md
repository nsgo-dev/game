# Agent Note: Social groups persist in the social SQL stores with one role decision function

Status: implemented

## Problem

[Social groups](../feature/2026-11-28-social-groups.md) landed as a process-local `social.Groups` map: groups vanished on restart, could not be shared by several backend processes, had no HTTP API, no per-account limit, no notifications and no chat channel, and its search returned every match at once (#1685). Clans need membership that outlives a process and role checks that hold when two owners leave at the same moment or twenty players join the last free slot.

## Decision

Groups live beside friends in `pkg/online/social`, behind a `GroupStore` interface implemented by `MemoryGroupStore` and by `sqlstore.Store` (so `sqlitestore` and `pgstore` get it too). `social.Service` takes `Options.Groups`, or uses `Options.Store` when it is also a `GroupStore`, and serves the calls under `/v1/groups` from the same `Handler`, which `backend.MountSocial` now mounts at both `/v1/friends` and `/v1/groups`.

### One decision function

`social.DecideMember(MemberChange, MemberState) (Role, error)` is the only place the role rules live. A store reads the group's open flag, `MaxMembers`, member and owner counts, the actor's and target's roles and the target's group count inside its transaction, calls `DecideMember`, and writes the role it returns (empty removes the row). Memory and SQL stores therefore cannot disagree on a rule, and `storetest.RunGroups` checks every store against the same table of cases. The rules:

- Ranks are owner > admin > member = request. Kick and ban need an actor that outranks the target; promoting an admin to owner and demoting an owner need an owner; an admin may demote itself.
- The last owner cannot leave, be demoted, kicked or banned, even by server code.
- `MaxMembers` counts owners, admins and members; `maxGroupsPerAccount` counts those and requests, so an account cannot flood closed groups with requests and accepting a request never passes the account's limit.
- An empty actor is server code (`social.AsServer(ctx)` in the Service): it passes role checks, joins closed groups directly and may set `Metadata` or a `MaxMembers` above `defaultMaxMembers`, but meets every invariant above.
- Repeating a join, kicking an account outside the group or kicking a banned account changes nothing; a kick never lifts a ban.

### Schema version 2

`sqlstore.SchemaVersion` is 2. Version 2 adds `social_groups` (`id`, `name`, `name_key` unique, `description`, `avatar_url`, `lang`, `is_open`, `max_members`, `member_count`, `metadata` as JSON text, `created_at` in Unix ms) and `social_group_members` (`(group_id, account)` primary key, `role`, `updated_at`, indexed on `(account, group_id)` and `(group_id, role, account)`). `New` creates both on a fresh database and adds them to a version 1 database in the migration transaction.

- `name_key` is `social.GroupNameKey`: trimmed, NFKC and case-folded, so uniqueness and prefix search ignore case and compatibility forms. `ListGroups` pages on `name_key` with `LIKE ? ESCAPE '\'` for the prefix and the same byte-order collation (`COLLATE "C"` on Postgres) the friends pages use; `member_count` is kept in the row so member-count filters need no join.
- Each group call is one transaction. On Postgres it takes advisory locks on a key for the group and one for the target account (distinct prefixes from the friends' account locks), in ascending key order, so concurrent leaves of the last two owners serialize and concurrent joins by one account cannot pass its limit. SQLite already runs one write transaction at a time.

### Service and HTTP

- `Config` gains `maxGroupsPerAccount` (default 10), `defaultMaxMembers` (default 50, also the most a player may set), `groupNameMinLength` and `groupNameMaxLength` (3 and 32, capped at 64). `Options.GroupNameFilter` has the type of `accounts.PublicDirectory.NameFilter` so a game passes one word filter to both.
- The Service validates fields (name length and control characters, description, http(s) avatar URL, BCP 47 language canonicalized with `golang.org/x/text/language`, metadata as valid JSON of at most 16 KiB) and generates 24-hex-character random IDs; stores trust validated input.
- `Options.Notifier` gets `group_join_requested` (to every owner and admin, first page of each), `group_join_accepted`, `group_kicked`, `group_banned` and `group_role_changed`, carrying `Event.Group` and `Event.Role`. `Options.Chat` keeps the group channel's members equal to the group's owners, admins and members for changes made through the Service. After each change commits, the Service rereads the account's role from the store and sets its place in the channel under one mutex, so the last sync applies the last committed role; applying each call's own result instead let a join synced after a concurrent kick leave the kicked account in the channel.
- HTTP handlers never run as server code, refuse `metadata` in request bodies, and show requests and bans only to owners and admins.

## Alternatives considered

- **Role checks in each store's own code**: the friends stores each implement their rules, which works for four states. Groups have five roles, eight operations and server-code exceptions; a second copy of that matrix in SQL would drift from the memory store, so the decision is one pure function and the stores only gather its inputs.
- **Counting members with `COUNT(*)` on every call instead of `member_count`**: no denormalized column to keep right. It makes `ListGroups`' member-count filters a grouped join over every group; the column is updated in the same transaction as the membership row, so it cannot drift.
- **Integer auto-increment group IDs**: SQLite and Postgres spell them differently and they reveal how many groups exist; random IDs need no dialect switch.
- **A separate `groups` package or service**: the issue asks for groups in `pkg/online/social` on the same stores, and a second service would need its own token audience, config file and mount for what is one social backend.
- **Separate routes for decline**: a decline is a kick of a request, with the same permission; one `kick` keeps the route set small.

## Consequences

- Groups survive restarts and work across Postgres-backed processes; memory, SQLite and Postgres pass the same contract, including concurrent owner leaves and concurrent joins, and CI's Postgres job now runs the social store tests.
- `social.Groups`, `NewGroups` and the numeric `Role` it used are gone; `Role` is a string stored as is in SQL and JSON.
- `Chat` keeps channel members in memory, so a restarted game must rejoin group channels from `Members`; moving chat membership to the stores belongs with persistent chat history.
- Request notifications reach at most the first 100 owners and 100 admins of a group.
