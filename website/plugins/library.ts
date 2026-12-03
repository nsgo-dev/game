// The library's index, library/index.yaml, for the plugins page. It is read and checked at build time as pkg/tooling/library's ParseIndex reads it: version 1 holds packs, version 2 adds Go plugins and the optional authors, homepage, icon and screenshots, and an unknown field, a duplicate key, a second document or a value ParseIndex refuses fails the build, so a broken index is never published.

import { readFile } from 'node:fs/promises'
import path from 'node:path'
import { CORE_SCHEMA, load } from 'js-yaml'
import type { LibraryIndex, LibraryPack, LibraryPlugin, PackKind } from '../src/content/types'

// LIBRARY_INDEX is the index's path below the repository's root.
export const LIBRARY_INDEX = 'library/index.yaml'

const PACK_KINDS: readonly PackKind[] = ['asset', 'plugin', 'template']
const PACK_FIELDS = ['name', 'kind', 'packVersion', 'description', 'tags', 'license', 'authors', 'homepage', 'icon', 'screenshots', 'source', 'sha256'] as const
const PLUGIN_FIELDS = ['name', 'module', 'version', 'engine', 'description', 'tags', 'license', 'authors', 'homepage', 'icon', 'screenshots', 'manifestSHA256'] as const
// The fields of a pack that version 2 added, which a version 1 index refuses.
const V2_PACK_FIELDS = ['authors', 'homepage', 'icon', 'screenshots'] as const

// loadLibraryIndex reads and checks the index in the repository at repoDir.
export async function loadLibraryIndex(repoDir: string): Promise<LibraryIndex> {
  return parseLibraryIndex(await readFile(path.join(repoDir, LIBRARY_INDEX), 'utf8'))
}

// parseLibraryIndex decodes and checks an index's YAML, throwing an error that names the file and the field at fault.
export function parseLibraryIndex(source: string): LibraryIndex {
  let doc: unknown
  try {
    // The core schema reads what Go's YAML decoder reads: no timestamps or other JavaScript-only types. load refuses duplicate keys and a second document.
    doc = load(source, { schema: CORE_SCHEMA, filename: LIBRARY_INDEX })
  } catch (error) {
    throw new Error(`${LIBRARY_INDEX}: ${error instanceof Error ? error.message : String(error)}`)
  }
  try {
    return checkIndex(doc)
  } catch (error) {
    throw new Error(`${LIBRARY_INDEX}: ${error instanceof Error ? error.message : String(error)}`)
  }
}

function checkIndex(doc: unknown): LibraryIndex {
  if (doc === undefined || doc === null) throw new Error('the index is empty')
  const top = record(doc, '')
  refuseUnknown(top, ['version', 'packs', 'plugins'], '')
  const version = top.version
  if (version !== 1 && version !== 2) throw new Error(`version: unsupported version ${JSON.stringify(version)} (want 1 or 2)`)
  const packs = list(top.packs, 'packs').map((value, i) => checkPack(value, `packs[${i}]`, version))
  if (version === 1 && top.plugins !== undefined && list(top.plugins, 'plugins').length > 0) throw new Error('plugins: needs index version 2')
  const plugins = list(top.plugins, 'plugins').map((value, i) => checkPlugin(value, `plugins[${i}]`))
  unique(packs.map((p) => p.name), (i) => `packs[${i}].name`, 'pack')
  unique(plugins.map((p) => p.name), (i) => `plugins[${i}].name`, 'plugin')
  unique(plugins.map((p) => p.module), (i) => `plugins[${i}].module`, 'module')
  return { version, packs, plugins }
}

function checkPack(value: unknown, at: string, version: 1 | 2): LibraryPack {
  const e = record(value, at)
  refuseUnknown(e, PACK_FIELDS, at)
  if (version === 1) {
    const field = V2_PACK_FIELDS.find((f) => e[f] !== undefined)
    if (field) throw new Error(`${at}.${field}: needs index version 2`)
  }
  const kind = text(e, 'kind', at)
  if (!PACK_KINDS.includes(kind as PackKind)) throw new Error(`${at}.kind: ${JSON.stringify(kind)} must be one of ${PACK_KINDS.join(', ')}`)
  const source = text(e, 'source', at)
  if (!isPackSource(source)) throw new Error(`${at}.source: ${JSON.stringify(source)} must be a slash-separated directory inside the library, or an https URL`)
  return {
    name: name(e, at),
    kind: kind as PackKind,
    packVersion: semver(e, 'packVersion', at),
    description: line(e, 'description', at),
    license: license(e, at),
    source,
    sha256: sha256(e, 'sha256', at),
    ...metadata(e, at),
  }
}

function checkPlugin(value: unknown, at: string): LibraryPlugin {
  const e = record(value, at)
  refuseUnknown(e, PLUGIN_FIELDS, at)
  const module = text(e, 'module', at)
  if (!isModulePath(module)) throw new Error(`${at}.module: ${JSON.stringify(module)} must be a Go module path, such as example.com/healthkit`)
  return {
    name: name(e, at),
    module,
    version: semver(e, 'version', at),
    engine: line(e, 'engine', at),
    description: line(e, 'description', at),
    license: license(e, at),
    manifestSHA256: sha256(e, 'manifestSHA256', at),
    ...metadata(e, at),
  }
}

// metadata checks what packs and plugins share for a listing: tags, authors, homepage, icon and screenshots.
function metadata(e: Record<string, unknown>, at: string): Pick<LibraryPack, 'tags' | 'authors' | 'homepage' | 'icon' | 'screenshots'> {
  const tags = strings(e, 'tags', at)
  tags.forEach((tag, i) => {
    if (tag === '' || /[\s\p{Cc}\p{Lu}]/u.test(tag)) throw new Error(`${at}.tags[${i}]: tag ${JSON.stringify(tag)} must be a lower-case word without spaces`)
  })
  unique(tags, (i) => `${at}.tags[${i}]`, 'tag')
  const authors = strings(e, 'authors', at)
  authors.forEach((author, i) => checkLine(author, `${at}.authors[${i}]`))
  unique(authors, (i) => `${at}.authors[${i}]`, 'author')
  const homepage = optionalText(e, 'homepage', at)
  if (homepage !== undefined && !isUrl(homepage, ['http:', 'https:'])) throw new Error(`${at}.homepage: ${JSON.stringify(homepage)} must be an http or https URL with a host and without credentials`)
  const icon = optionalText(e, 'icon', at)
  if (icon !== undefined && !isImageUrl(icon)) throw new Error(`${at}.icon: ${JSON.stringify(icon)} must be an https URL without credentials or fragment`)
  const screenshots = strings(e, 'screenshots', at)
  screenshots.forEach((shot, i) => {
    if (!isImageUrl(shot)) throw new Error(`${at}.screenshots[${i}]: ${JSON.stringify(shot)} must be an https URL without credentials or fragment`)
  })
  unique(screenshots, (i) => `${at}.screenshots[${i}]`, 'screenshot')
  return { tags, authors, ...(homepage !== undefined ? { homepage } : {}), ...(icon !== undefined ? { icon } : {}), screenshots }
}

// ---- Values ----

function record(value: unknown, at: string): Record<string, unknown> {
  if (typeof value !== 'object' || value === null || Array.isArray(value)) throw new Error(`${at || 'the index'}: must be a mapping`)
  return value as Record<string, unknown>
}

function refuseUnknown(e: Record<string, unknown>, known: readonly string[], at: string) {
  const field = Object.keys(e).find((key) => !known.includes(key))
  if (field !== undefined) throw new Error(`${at ? `${at}.` : ''}${field}: unknown field`)
}

function list(value: unknown, at: string): unknown[] {
  if (value === undefined || value === null) return []
  if (!Array.isArray(value)) throw new Error(`${at}: must be a list`)
  return value
}

function text(e: Record<string, unknown>, field: string, at: string): string {
  const value = e[field]
  if (value === undefined || value === null || value === '') throw new Error(`${at}.${field}: is required`)
  if (typeof value !== 'string') throw new Error(`${at}.${field}: must be a string`)
  return value
}

function optionalText(e: Record<string, unknown>, field: string, at: string): string | undefined {
  return e[field] === undefined || e[field] === null || e[field] === '' ? undefined : text(e, field, at)
}

function strings(e: Record<string, unknown>, field: string, at: string): string[] {
  return list(e[field], `${at}.${field}`).map((value, i) => {
    if (typeof value !== 'string') throw new Error(`${at}.${field}[${i}]: must be a string`)
    return value
  })
}

// line is a required single line without surrounding spaces or control characters.
function line(e: Record<string, unknown>, field: string, at: string): string {
  const value = text(e, field, at)
  checkLine(value, `${at}.${field}`)
  return value
}

function checkLine(value: string, at: string) {
  if (value === '') throw new Error(`${at}: is required`)
  if (value.trim() !== value || /\p{Cc}/u.test(value)) throw new Error(`${at}: ${JSON.stringify(value)} must have no surrounding spaces or control characters`)
}

// name is a pack's or plugin's name: 1 to 64 lower-case ASCII letters, digits and '-', starting with a letter or digit.
function name(e: Record<string, unknown>, at: string): string {
  const value = text(e, 'name', at)
  if (!/^[a-z0-9][a-z0-9-]{0,63}$/.test(value)) throw new Error(`${at}.name: ${JSON.stringify(value)} must be 1 to 64 lower-case letters, digits and '-', starting with a letter or digit`)
  return value
}

// SEMVER is a strict semantic version without a leading v (semver.org's pattern).
const SEMVER = /^(0|[1-9]\d*)\.(0|[1-9]\d*)\.(0|[1-9]\d*)(?:-((?:0|[1-9]\d*|\d*[a-zA-Z-][0-9a-zA-Z-]*)(?:\.(?:0|[1-9]\d*|\d*[a-zA-Z-][0-9a-zA-Z-]*))*))?(?:\+([0-9a-zA-Z-]+(?:\.[0-9a-zA-Z-]+)*))?$/

function semver(e: Record<string, unknown>, field: string, at: string): string {
  const value = text(e, field, at)
  if (!SEMVER.test(value)) throw new Error(`${at}.${field}: ${JSON.stringify(value)} must be a semantic version without a leading "v", such as 1.2.0`)
  return value
}

function license(e: Record<string, unknown>, at: string): string {
  const value = text(e, 'license', at)
  if (!value.split(' ').every((word) => /^[A-Za-z0-9.\-+():]+$/.test(word))) throw new Error(`${at}.license: ${JSON.stringify(value)} must be an SPDX license expression such as CC0-1.0`)
  return value
}

function sha256(e: Record<string, unknown>, field: string, at: string): string {
  const value = text(e, field, at)
  if (!/^[0-9a-f]{64}$/.test(value)) throw new Error(`${at}.${field}: ${JSON.stringify(value)} must be 64 lower-case hexadecimal digits`)
  return value
}

function unique(values: string[], at: (i: number) => string, what: string) {
  const seen = new Set<string>()
  values.forEach((value, i) => {
    if (seen.has(value)) throw new Error(`${at(i)}: ${what} ${JSON.stringify(value)} is listed twice`)
    seen.add(value)
  })
}

// isModulePath accepts a Go module path as the plugin manifest's ValidateModulePath does: slash-separated elements of letters, digits and -._~, lower-case in the first, none empty, starting or ending with '.', or a name Windows reserves.
function isModulePath(module: string): boolean {
  return module.split('/').every((elem, i) => {
    if (!(i === 0 ? /^[a-z0-9._~-]+$/ : /^[A-Za-z0-9._~-]+$/).test(elem)) return false
    if (elem.startsWith('.') || elem.endsWith('.') || (i === 0 && elem.startsWith('-'))) return false
    return !/^(CON|PRN|AUX|NUL|COM[1-9]|LPT[1-9])$/.test(elem.split('.')[0]!.toUpperCase())
  })
}

// isPackSource accepts what a pack's source may be: a URL the library would fetch, without query or fragment, or a slash-separated path that stays inside the index's directory.
function isPackSource(source: string): boolean {
  if (source.startsWith('https://') || source.startsWith('http://')) {
    const u = fetchUrl(source)
    return u !== undefined && u.search === '' && u.hash === ''
  }
  return source !== '.' && !source.includes('\\') && source.split('/').every((elem) => elem !== '' && elem !== '.' && elem !== '..')
}

// isImageUrl accepts a URL a tool may fetch an image from, as the Go package does: https, or http to a loopback host, without credentials or fragment.
function isImageUrl(raw: string): boolean {
  const u = fetchUrl(raw)
  return u !== undefined && u.hash === ''
}

function fetchUrl(raw: string): URL | undefined {
  if (/[\s\p{Cc}]/u.test(raw) || !URL.canParse(raw)) return undefined
  const u = new URL(raw)
  if (u.username !== '' || u.password !== '') return undefined
  if (u.protocol === 'https:' && u.hostname !== '') return u
  if (u.protocol === 'http:' && ['localhost', '127.0.0.1', '[::1]'].includes(u.hostname)) return u
  return undefined
}

function isUrl(raw: string, protocols: string[]): boolean {
  if (/[\s\p{Cc}]/u.test(raw) || !URL.canParse(raw)) return false
  const u = new URL(raw)
  return protocols.includes(u.protocol) && u.hostname !== '' && u.username === '' && u.password === ''
}
