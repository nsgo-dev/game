### Fixed

- `game/pkg/online/admin/console`: a 401 that answers a call the console made before the operator signed in to a service, such as the identity check it makes when the page loads and a slow network delivers late, no longer signs the console out of the session the operator has opened on that service since; only a 401 to a call made with the session the console still holds signs it out.
