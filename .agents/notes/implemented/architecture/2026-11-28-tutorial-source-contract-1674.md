# Agent Note: Tutorial source-file contract

Status: implemented

## Problem

Chapter 1 showed partial Go declarations without the constants and helpers needed to compile them. Later chapters used excerpts without naming the complete files, so a reader could not reconstruct a project from the pages alone.

## Decision

Chapter 1 now includes complete `game.go` and `game_test.go` blocks in both languages, copied verbatim from `examples/tutorial/ch01-empty-project`. Every later chapter names its changed files and links to the matching complete example directory. `TestTutorialChapterOneHasCompleteSource` in `internal/repocheck` fails when either page's blocks differ from the example's files, and the Examples workflow builds and tests that directory, so the copyable page compiles and its test passes; the test also checks the bilingual overview wording.

## Alternatives considered

- Linking only to the examples would leave the first chapter's copy-and-paste path incomplete, so the complete source remains on the page.
- Duplicating every later chapter's full files would make the docs drift from the examples. Later chapters link to the canonical complete files instead.
- Keeping the complete blocks in English only and linking the Chinese page to the example directory (the first version of this change, merged next to this one as a second attempt at #1674) left the Chinese page telling readers to copy blocks it did not have.
- Checking the blocks for a few declarations by substring, as that first version did, passed while the page's code drifted from the compiled example; comparing whole files does not.

## Consequences

The first chapter can be copied into an empty module and has the declarations its snippets use. The examples remain the canonical complete source for chapters 2 through 9, while the docs identify their file-level changes.
