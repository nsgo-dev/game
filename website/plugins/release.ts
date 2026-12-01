// The version the site names as the latest release, from the repository's tags at build time, so no page's words hold a version number that goes stale with the next release.

import { execFileSync } from 'node:child_process'
import { fileURLToPath } from 'node:url'
import type { Plugin } from 'vite'

// RELEASE_TAG is a published release's tag: vX.Y.Z, without the -rc.N, -beta.N or other suffix a prerelease carries.
export const RELEASE_TAG = /^v(\d+)\.(\d+)\.(\d+)$/

// DEV_RELEASE_VERSION is what a dev server shows when the clone holds no release tag, such as a shallow clone; it is plainly not a real version.
export const DEV_RELEASE_VERSION = 'vX.Y.Z'

// latestRelease returns the highest release tag among tags, by version rather than by name, or undefined when none is a release.
export function latestRelease(tags: readonly string[]): string | undefined {
  let best: { tag: string; parts: number[] } | undefined
  for (const tag of tags) {
    const match = RELEASE_TAG.exec(tag.trim())
    if (!match) continue
    const parts = match.slice(1).map(Number)
    if (!best || compare(parts, best.parts) > 0) best = { tag: tag.trim(), parts }
  }
  return best?.tag
}

function compare(a: number[], b: number[]): number {
  for (let i = 0; i < a.length; i++) {
    const d = a[i]! - b[i]!
    if (d !== 0) return d
  }
  return 0
}

// gitTags lists the tags of the repository at dir, or none when git or the repository is missing.
export function gitTags(dir: string): string[] {
  try {
    return execFileSync('git', ['tag', '--list', 'v*'], { cwd: dir, encoding: 'utf8', stdio: ['ignore', 'pipe', 'ignore'] }).split('\n').filter(Boolean)
  } catch {
    return []
  }
}

// releaseVersion is the version the site shows. A production build without a release tag fails, since it would otherwise publish a wrong number; the CI checkout fetches the tags for it. A dev server falls back to DEV_RELEASE_VERSION.
export function releaseVersion(tags: readonly string[], production: boolean): string {
  const tag = latestRelease(tags)
  if (tag) return tag
  if (production) throw new Error('website: no release tag (vX.Y.Z) in the repository, so the site cannot name the latest release. Fetch the tags (git fetch --tags, or fetch-tags in actions/checkout) and build again.')
  return DEV_RELEASE_VERSION
}

// releaseVersionDefine defines __RELEASE_VERSION__, the latest release's tag, for the site's code; `vite build` requires one, `vite dev` falls back.
export function releaseVersionDefine(): Plugin {
  return {
    name: 'nsgo-release-version',
    config(_, { command }) {
      // URL.pathname is not a filesystem path on Windows (`/C:/...`); convert the file URL so git receives a native cwd on every platform.
      const repo = fileURLToPath(new URL('../../', import.meta.url))
      return { define: { __RELEASE_VERSION__: JSON.stringify(releaseVersion(gitTags(repo), command === 'build')) } }
    },
  }
}
