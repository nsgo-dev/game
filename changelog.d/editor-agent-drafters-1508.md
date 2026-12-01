### Added

- `editor`, `editor/editorcmd`: wire default one-shot agent drafters (`Editor.WireDefaultAgentDrafters`, `AgentMergeSuggestion`, `AgentCommitDraft`, `AgentAutomationDraft`) in `editorcmd.New` so scene merge suggestions, commit messages (and Redraft), and natural-language automation drafts route through the connected local or built-in agent and validate strict JSON answers (#1508).

### Changed

- `editor`: label rule-derived fallbacks consistently when no agent is connected (`Suggested by rule`, `Rule` chip, `Take the rule's suggestion for all N`, and `Drafted from files` for commits) and display a visible warning note when a connected agent fails or returns a malformed answer (#1508).
