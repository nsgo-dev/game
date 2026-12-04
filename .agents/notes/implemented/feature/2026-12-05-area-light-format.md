# Agent Note: Area light scene format foundation

Status: implemented

## Problem

Scene files accepted only directional, point and spot lights, so authors could not represent a rectangular softbox intent in the versioned YAML format.

## Decision

Version 4 scene lights accept `kind: area` with a finite positive `[width, height]` `size`. Area lights are validated as unshadowed and non-static until clustered area-light shading lands. Size on other light kinds and missing or non-positive area sizes are field errors.

## Alternatives considered

Treating an area light as a point light was rejected because it silently loses source extent and would make valid files render with a different light model. Accepting unsupported shadowing and baking was rejected because those fields would appear to work while being ignored.

## Consequences

Scene parsing, round trips, published schema, and validation can carry area-light authoring intent. Runtime shading still requires the area-light renderer follow-up, while unsupported modes fail early.
