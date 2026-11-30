### Security

- `online/accounts`: changing the password signs out every other device. `ChangePassword` takes the session to keep, `POST /v1/password` reads it from a new `session` field (without it every session of the account ends), and every other session of the account stops refreshing. A sign-in that checked the old password just before the change no longer gets a session that outlives it, and rehashing an old password at a new cost can no longer undo a change (#1651).
- `online/accounts`: two concurrent `UnlinkIdentity` calls can no longer remove an account's last way to sign in; the stores check and remove in one step (#1651).

### Changed

- `online/accounts`: `Store` gains `ChangePasswordHash`, `SetPasswordHash` takes the hash it replaces, `Store.UnlinkIdentity` returns `ErrLastCredential` itself, and `CreateSession` checks `Session.PasswordHash`. Stores of your own must implement the new contract, which `storetest` checks (#1651).
- `online/accounts/sqlstore`: `Store.SetPasswordHash` takes the hash it replaces, `Store` implements `ChangePasswordHash`, and `Dialect` gains `RowLock`, which `pgstore` sets to `FOR UPDATE` (#1651).
