### Fixed

- `pkg/editor`: on Windows, moving or renaming a file or folder, undoing and redoing the move, saving, and installing or removing a pack no longer fail with "The process cannot access the file because it is being used by another process" or "Access is denied" because the editor's own background problem check or disk watcher was reading a project file at that moment.
