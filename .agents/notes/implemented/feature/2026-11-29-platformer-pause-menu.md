# Agent Note: Platformer template pause menu

Status: implemented

## Problem

The platformer template had no way to stop a run during an interruption. Its real-time world continued to step whenever the app was visible, and its touch HUD had no pause affordance.

## Decision

The platformer keeps a paused signal alongside its run state. The fixed update samples the pause action before world input and returns while paused, so the player and camera retain their exact state. The native HUD pause button and Escape, P, or controller Start set the same signal. Resume and Restart buttons clear it and reset held actions. `game.Loop.OnLeave` opens the same menu when the window loses focus or the app goes to the background, and the menu stays until Resume so returning never drops the player into a run already in progress.

## Alternatives considered

Pausing the fixed loop itself would also stop input sampling, which would prevent keyboard and controller resume without a second input path. The template therefore keeps the loop alive while skipping simulation steps, matching the other templates' pause-menu pattern.

## Consequences

The pause menu is available from the platformer HUD on desktop, mobile, and controller play. The loop still redraws the frozen scene while the menu is open. Focus loss and backgrounding stop the run and leave the menu on screen until the player resumes.
