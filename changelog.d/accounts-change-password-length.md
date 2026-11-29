### Fixed

- `online/accounts`: `ChangePassword` and `POST /v1/password` refuse a new password shorter than `password.minLength` with `weak_password`, as registration does, and `ValidatePassword` counts characters rather than bytes, matching the service.
