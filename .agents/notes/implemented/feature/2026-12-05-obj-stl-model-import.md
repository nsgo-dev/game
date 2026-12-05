# Agent Note: OBJ and STL scene model documentation

Status: implemented

## Problem

The scene model loader accepts OBJ and STL, but the editor and `game check` documentation still described model paths and loading as glTF-only.

## Decision

Document `.obj` and `.stl` as valid scene model paths and name `gltf.LoadModelFS` as the loader. Keep glTF as the recommended shipping format because OBJ/STL are converted in memory and have fewer scene features.

## Alternatives considered

Leaving the editor and CLI docs glTF-only would make valid OBJ/STL scenes appear unsupported and mislead users about checker behavior.

## Consequences

English and Chinese editor and CLI pages now describe the same supported extensions and loader. The changelog records the user-visible documentation correction.
