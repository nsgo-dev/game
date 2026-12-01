# Agent Note: gameui canvas accessibility bridge

Status: implemented

## Problem

Canvas games had to duplicate gameui widget traversal, role mapping, layout bounds, and activation handling to expose screens to assistive technology.

## Decision

BuiltScreen now exports visible widget descriptions as core.CanvasNode values in stable spatial order and accepts core.CanvasActionEvent values by widget ID. Activation uses Root's existing widget activation path; slider actions set an explicit value when supplied and otherwise use the existing step adjustment path.

## Consequences

Canvas games can publish screen-reader nodes and forward accessibility actions without a second widget walk. The helper covers the built-in label, button, toggle, slider, and progress widgets; custom widgets remain application-defined.
