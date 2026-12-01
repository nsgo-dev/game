// Tests for the release version the site shows, run with `bun test`.

import assert from 'node:assert/strict'
import { describe, test } from 'node:test'
import { fileURLToPath } from 'node:url'
import { copies } from '../src/copy.ts'
import { LANGS } from '../src/locales.ts'
import { DEV_RELEASE_VERSION, gitTags, latestRelease, RELEASE_TAG, releaseVersion } from './release.ts'

const REPO = fileURLToPath(new URL('../../', import.meta.url))

// strings returns every string in value, walking objects and arrays.
function strings(value: unknown): string[] {
  if (typeof value === 'string') return [value]
  if (Array.isArray(value)) return value.flatMap(strings)
  if (value && typeof value === 'object') return Object.values(value).flatMap(strings)
  return []
}

describe('latestRelease', () => {
  test('picks the highest vX.Y.Z by version and skips prereleases', () => {
    assert.equal(latestRelease(['v0.2.0', 'v0.10.0', 'v0.9.1', 'v1.0.0-rc.1', 'v0.11.0-beta.2', 'other']), 'v0.10.0')
    assert.equal(latestRelease(['v0.3.0-rc.1', 'v0.2.2', 'v0.3.0']), 'v0.3.0')
  })

  test('is undefined without a release tag', () => {
    assert.equal(latestRelease([]), undefined)
    assert.equal(latestRelease(['v0.3.0-rc.1', 'nightly']), undefined)
  })
})

describe('releaseVersion', () => {
  test('a production build fails without a release tag', () => {
    assert.throws(() => releaseVersion(['v0.4.0-rc.1'], true), /no release tag/)
  })

  test('a dev server falls back to a placeholder that is not a version', () => {
    assert.equal(releaseVersion([], false), DEV_RELEASE_VERSION)
    assert.doesNotMatch(DEV_RELEASE_VERSION, RELEASE_TAG)
  })

  // The CI checkout fetches the tags, so the repository the site builds from always has a release to name.
  test("the repository's tags name a release", () => {
    const version = releaseVersion(gitTags(REPO), true)
    assert.match(version, RELEASE_TAG)
  })
})

describe('copy', () => {
  // The release's version comes from the tags through {version}; a version written into the words goes stale with the next release. NSGo's own minimum version, a requirement of another module, is the one exception.
  test('no language writes a release version into its words', () => {
    for (const lang of LANGS) {
      for (const text of strings(copies[lang])) {
        const literal = text.replace(/NSGo v\d+\.\d+\.\d+\+?/g, '').match(/\bv\d+\.\d+(\.\d+)?\b/)
        assert.equal(literal, null, `${lang}: "${text}" holds ${literal?.[0]}; use {version}`)
      }
    }
  })
})
