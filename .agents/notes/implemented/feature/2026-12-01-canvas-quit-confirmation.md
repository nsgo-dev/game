# Agent Note: canvas quit confirmation

Status: implemented

## Problem

The existing QuitConfirmation is a native NSGo dialog and cannot be used by canvas games that navigate menus through gameui input actions.

## Decision

Add CanvasQuitConfirmation, a centered modal gameui Root and SpatialNavigator confirmation with Cancel, Quit, and optional Save and quit buttons. It exposes Draw, StepActions, HandleAction, Back, OnPress, OnPointerMove, OnPointerDown, OnPointerUp, and OnKeyDown; resets focus to Cancel and clears prior save errors whenever it opens; dynamically hides or shows the Save button from CanSave; and treats NavBack, Back, and Escape as Cancel while preserving save retry and report callbacks.

## Consequences

Canvas games keep one input model across keyboard, gamepad actions, pointer, and touch for both their menus and quit confirmation without enabling native focus navigation. The native QuitConfirmation remains available for native-view apps.

## Alternatives considered

Reusing the native dialog was rejected because it requires enabling native focus navigation and releasing gameplay input. Making every game rebuild the dialog was rejected because it duplicates save retry, CanSave gating, and focus reset behavior.
