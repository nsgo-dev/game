# Agent Note: Pagefind declaration and catalog search results

Status: implemented

## Problem

The API reference repeated every signature in its in-page index, so a search for an API-only method linked to the index before the declaration. Plain package names also ranked the catalog below many reference and guide results. The existing build checks inspected the prerendered HTML, so they could pass when the generated search index had either problem.

## Decision

Pagefind indexes the declaration headings at a higher weight and skips the duplicate in-page API index. The catalog weights the displayed package names so a package query can find the catalog in the first results. The API facet takes its visible label from the locale's existing API reference title, while reference results retain their machine-readable `kind:api` metadata.

The site build queries the generated Pagefind bundle. It checks the first declaration link and API facet count in all site languages. English and Simplified Chinese checks also look for the catalog and tutorial, confirm a guide leads a prose query, and check that the API facet returns only reference pages.

The earlier [Pagefind body markers](../feature/2026-11-29-pagefind-body-1566.md) and [API metadata](../feature/2026-11-29-website-pagefind-api.md) remain inputs to the index.

## Alternatives considered

- Check the new weights and filter labels in prerendered HTML. That would avoid loading the search bundle, but it cannot catch changes in anchor ranking or verify the results of an actual filtered query.
- Add a browser driver to every site build. It would exercise the search dialog and styling, but the generated Pagefind API already returns the ranked and filtered links, so the build can test those with its existing Bun runtime.

## Consequences

The visible API index remains available for browsing, and searches use the declaration section for its terms. Query probes make changes to Pagefind ranking or reference contents visible to the build. Browser captures cover the dialog and its localized filter label.
