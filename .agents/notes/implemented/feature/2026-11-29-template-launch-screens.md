# Agent Note: Template launch-screen backgrounds

Status: implemented

## Problem

Mobile platforms can show their default launch screen before a template's first dark frame. The templates had no `launch_screen` configuration, so the transition could flash a mismatched color.

## Decision

Every embedded and source template declares `launch_screen.background` and the same `dark.background` in `nsgo.yaml`. The values match each template's first-frame background or clear color, and each template declares that color once as a package constant its root view paints, so the two cannot drift. Each template's own test reads its embedded `nsgo.yaml` and fails when either background differs from that color; the template registry test checks that every embedded template has both values and that light and dark backgrounds agree.

## Alternatives considered

Using only a light background would leave dark-mode launches mismatched. Adding generated logo images would create a new asset requirement, so this change sets the opaque color and leaves images for game authors.

## Consequences

New projects inherit a matching opaque launch color on iOS and Android 12+. Template authors must update the launch color when changing the first-frame palette: the template's test fails until `nsgo.yaml` follows the root view's color. A template without a background in its root view, such as `coop2d`'s stub screen, paints the launch color so its first frame has one too.
