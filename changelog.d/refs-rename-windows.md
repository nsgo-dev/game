### Fixed

- `pkg/tooling/refs`: on Windows, moving or renaming a project file (and undoing the move) no longer fails with "The process cannot access the file because it is being used by another process" when another reader, such as the editor background problem check, has the file open for a moment; the rename is retried for up to two seconds.
