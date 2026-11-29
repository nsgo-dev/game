# Social friends and blocks

`social.Graph` models invite, mutual friend and blocked edges with deterministic listings and block checks for chat, parties and leaderboards. A block belongs to the account that made it: `Unblock` by the blocked account does not lift it, and `RemoveFriend` never removes a block. See [Social](social.md#friends-and-blocks) for the calls and limits.
