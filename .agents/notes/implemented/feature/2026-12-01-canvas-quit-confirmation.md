# Agent Note: canvas quit confirmation

Status: implemented

## Problem

The existing QuitConfirmation is a native NSGo dialog and cannot be used by canvas games that navigate menus through gameui input actions.

## Decision

Add CanvasQuitConfirmation, a gameui Root-backed confirmation with Cancel, Quit, and optional Save and quit buttons. It exposes Draw, OnPress, and OnKeyDown, starts focus on Cancel, and treats Escape/Back as Cancel while preserving save retry and report callbacks.

## Consequences

Canvas games keep one input model for their menus and quit confirmation. The native dialog remains available for native-view apps.

## Alternatives considered

Reusing the native dialog was rejected because it requires enabling native focus navigation and releasing gameplay input. Making every game rebuild the dialog was rejected because it duplicates save retry and focus behavior.
