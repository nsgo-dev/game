# Agent Note: Website API Pagefind indexing

Status: implemented

## Problem

Pagefind excludes pages without `data-pagefind-body` once guide pages opt into
that marker, so API reference pages were absent from search.

## Decision

The API article carries `data-pagefind-body`, `data-pagefind-meta="kind:api"`,
and an API filter marker. The existing `check-api` build script validates both
reference anchors and the marker on every localized package page.

## Alternatives considered

- Adding markers only to the API index was rejected because package reference
  pages contain the searchable identifiers.
- Replacing Pagefind with a custom search index was rejected because the site
  already ships Pagefind and its language routing.

## Consequences

API identifiers become searchable in every localized index and a missing marker
fails the website build. The [body-marker check](2026-11-29-pagefind-body-1566.md)
also covers the package catalog and tutorial. The
[result check](../bug-fix/2026-11-30-pagefind-search-results.md) queries the
generated index and checks declaration links and API facet counts.
