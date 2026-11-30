# Agent Note: Ask-in-place draft and context visibility

Status: implemented

## Problem

The anchored `⌘L` composer discarded typed instructions when `Esc` closed it, and its card did not show that a viewport PNG would accompany the request.

Once introduced, the context line used the IDs recorded when the composer opened and refreshed only when the card itself rebuilt. Deleting a target or changing viewport privacy could leave the line describing context that submission would omit.

## Decision

The composer stores a non-empty draft with its target IDs and scene path when closed or before it is reopened for a selection changed outside the card. The latest saved draft replaces the previous one. Reopening the same target restores it and announces that restoration together with the target label. Another target starts empty. Submission clears the stored draft. The Clear draft button appears when the open draft has text, clears that target's draft, and returns focus to the input. Clearing a different target preserves the saved draft.

`prepareAskInPlaceContext` resolves the existing targets, scene metadata and `ViewportImages` policy for both the preview and submission. The card updates the context text and accessible dialog description from the same reactive value while the input stays mounted. Submission captures the scene YAML and permitted viewport PNG once when the request is sent.

## Alternatives considered

A global draft would restore text into an unrelated selection, so the draft is keyed by target IDs and scene path. Leaving the context implicit would preserve the old UI but make privacy-relevant image attachment surprising, so the card displays the privacy-filtered summary.

Rebuilding the whole card on every context change could reuse its existing static text props, but would remount the focused input while someone was typing. Building the full payload for the preview would pick up any rendering errors immediately, but would render and encode the viewport on editor updates. The preview resolves metadata and attachment eligibility without capturing bytes.

## Consequences

Accidental dismissals preserve work and the card makes outbound context visible. The general Agent-panel composer remains outside this slice, as does editing which context items are attached.

The preview re-resolves target IDs on editor updates and omits targets removed before submission. The viewport item describes attachment eligibility. A capture error at send time can still leave the turn without an image.

## Verification

`TestAskInPlaceContextTracksTargetsAndViewportPrivacy` exercises the mounted composer, its accessible description, focus and draft retention, and the submitted context after a target is deleted and viewport sharing is disabled.

`TestAskInPlaceClearButtonAndRestoredDraftAnnouncement` verifies the Escape and reopen path, the announcement batch, keyboard traversal and activation of Clear draft, and focus after activation. `TestAskInPlaceMacOSScreenshots` checks the outgoing context and clear control in English and Simplified Chinese and captures both on the native target.

`TestAskInPlaceKeepsDraftWhenRetargetingAfterOutsidePress` clicks a different Scene Tree row while a draft is open, verifies the draft stays pinned to the original object, and reopens the composer on both selections before submitting the restored draft.
