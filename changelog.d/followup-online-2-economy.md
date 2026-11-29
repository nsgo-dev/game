### Fixed

- `game/pkg/online/economy`: `Wallet.Spend` and `Wallet.Grant` refuse amounts that are not positive with `ErrInvalidAmount`, so a negative spend can no longer mint currency past a cap; a grant past the largest `int64` is `ErrCapExceeded`; an idempotency key reused for a different change is `ErrDuplicateKey` instead of returning the other change's result; and a replayed `Exchange` returns its first results (#1643).
