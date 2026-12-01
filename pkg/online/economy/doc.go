// Package economy is experimental: its API and documented formats may change in a minor release; see https://nsgo.games/docs/stability/.
//
// Package economy is a self-hostable, server-owned wallet and inventory service with idempotent grants, spends, exchanges, catalog purchases, App Store purchase verification and revocations, append-only transaction history, and operator adjustment endpoints.
//
// Every mutation runs inside a records.Tx over server-owned records (package records), so balances, inventory, idempotency records, purchase receipts and append-only ledger entries commit atomically, and callers can compose match result grants with other server records in one transaction via Service.PlanGrant.
//
// Authentication is strictly separated by token audience:
//   - Player routes accept account-service bearer tokens for Config.TokenAudience ("economy" by default) and may only read the player's wallet/history, run catalog-defined exchanges and verify store purchases.
//   - Server routes accept bearer tokens for Config.ServerTokenAudience ("economy-server" by default), signed by Ed25519 keys configured in Config.ServerKeys or Options.ServerTokens, and may grant, spend and exchange arbitrarily.
//   - Operator routes (Service.AdminRoutes) run on the admin listener (package admin) with economy.read, economy.grant and economy.debit permissions and write audit records.
package economy
