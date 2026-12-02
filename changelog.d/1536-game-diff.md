### Added

- `game diff`: summarize scene, prefab and data table changes object by object between two revisions, for pull request comments and `git difftool`, following renames through stable file uids (#1536).
- The editor's Changes panel now uses the same comparisons, shows changed data table rows and YAML fields, and offers Compare with branch (#1536).
- Templates and `game merge -setup` register the `nsgo-scene` diff driver, so `git diff` and `git log -p --ext-diff` print the object-level summary above the text diff (#1536).
