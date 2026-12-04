// smoke-web.mjs smoke-runs a built example in Playwright's headless Chromium, as TestMobileSmoke does on an iOS simulator and an Android emulator: it presses Start, holds the move key for a second, and fails on a blank frame, two frames a second apart that barely differ, an uncaught page error, a console error or a Go panic.
import { mkdirSync, writeFileSync } from "node:fs"
import path from "node:path"
import process from "node:process"

import { launchChromium, loadPlaywright, serveBundle } from "./browser.mjs"

// The thresholds of the examples' smoke_test.go: a frame is blank when fewer than 2% of its sampled pixels differ from its dominant colour, and two frames are the same when fewer than 0.1% of them changed.
const minNonBlankRatio = 0.02
const minFrameDiff = 0.001
const holdMs = 1_000
const loadTimeoutMs = 90_000

// games names each example the script knows: the button that starts a game, the view shown only while one is played, the key that moves the player, and the play region whose pixels are checked.
const games = {
  caverun: {
    start: (page) => page.getByTestId("start-btn"),
    playing: (page) => page.getByTestId("hud-top"),
    moveKey: "ArrowRight",
    region: (page) => page.getByTestId("game-view"),
  },
  starcatcher: {
    start: (page) => page.getByRole("button", { name: "Start", exact: true }),
    playing: (page) => page.getByTestId("hud"),
    moveKey: "ArrowRight",
    region: (page) => page.getByTestId("game-view"),
  },
}

const [webDir, name, shotDir = "web-smoke-screenshots"] = process.argv.slice(2)
const game = games[name]
if (!webDir || !game) {
  console.error(`usage: node tools/startupcheck/smoke-web.mjs <web-bundle-dir> <${Object.keys(games).join("|")}> [screenshot-dir]`)
  process.exit(2)
}
mkdirSync(shotDir, { recursive: true })

const { chromium } = await loadPlaywright()
const server = await serveBundle(webDir)
let browser
let page
let failed = false
const errors = []
try {
  browser = await launchChromium(chromium)
  const context = await browser.newContext({ viewport: { width: 1280, height: 720 } })
  page = await context.newPage()

  page.on("pageerror", (error) => errors.push(`page error: ${error.message}`))
  // Go's wasm_exec.js writes a program's stderr through console.log, so a panic shows up as a log line rather than an error.
  page.on("console", (msg) => {
    const text = msg.text()
    if (msg.type() === "error") {
      errors.push(`console error: ${text}`)
    } else if (/^(panic|fatal error): /m.test(text)) {
      errors.push(`Go: ${text}`)
    }
  })
  const assertNoErrors = (when) => {
    if (errors.length > 0) {
      throw new Error(`${when}:\n  ${errors.join("\n  ")}`)
    }
  }

  await page.goto(server.url, { waitUntil: "load", timeout: loadTimeoutMs })
  const start = game.start(page)
  // Poll rather than wait once, so an error while the bundle loads fails at once instead of after the timeout.
  const deadline = Date.now() + loadTimeoutMs
  while (!(await start.isVisible())) {
    assertNoErrors("while loading")
    if (Date.now() > deadline) {
      throw new Error(`the start button did not appear within ${loadTimeoutMs}ms`)
    }
    await page.waitForTimeout(250)
  }
  assertNoErrors("before Start")
  await start.click()
  await game.playing(page).waitFor({ state: "visible", timeout: 15_000 })
  // Let the first frames of play draw before the first capture.
  await page.waitForTimeout(300)

  const region = game.region(page)
  const before = await region.screenshot({ path: path.join(shotDir, `${name}-before.png`) })
  await page.keyboard.down(game.moveKey)
  await page.waitForTimeout(holdMs)
  await page.keyboard.up(game.moveKey)
  const after = await region.screenshot({ path: path.join(shotDir, `${name}-after.png`) })

  if (!(await game.playing(page).isVisible())) {
    throw new Error(`${name} left play while ${game.moveKey} was held`)
  }
  const stats = await page.evaluate(measureFrames, [before.toString("base64"), after.toString("base64")])
  assertNoErrors(`while playing ${name}`)

  const problems = []
  if (stats.beforeRatio < minNonBlankRatio) {
    problems.push(`before frame looks blank or uniform (non-dominant pixel share ${stats.beforeRatio.toFixed(4)} < ${minNonBlankRatio})`)
  }
  if (stats.afterRatio < minNonBlankRatio) {
    problems.push(`after frame looks blank or uniform (non-dominant pixel share ${stats.afterRatio.toFixed(4)} < ${minNonBlankRatio})`)
  }
  if (stats.diff < minFrameDiff) {
    problems.push(`frame barely changed while ${game.moveKey} was held for ${holdMs}ms (diff=${stats.diff.toFixed(4)}, want >= ${minFrameDiff})`)
  }
  if (problems.length > 0) {
    throw new Error(problems.join("\n"))
  }
  console.log(JSON.stringify({ game: name, size: stats.size, non_blank_before: round(stats.beforeRatio), non_blank_after: round(stats.afterRatio), diff: round(stats.diff) }))
} catch (err) {
  failed = true
  console.error(`${name} web smoke failed: ${err.message}`)
  if (errors.length > 0 && !err.message.includes(errors[0])) {
    console.error(`the page reported:\n  ${errors.join("\n  ")}`)
  }
  if (page) {
    try {
      writeFileSync(path.join(shotDir, `${name}-failure.png`), await page.screenshot({ timeout: 5_000 }))
    } catch {
      // The page may already be gone; the error above is what matters.
    }
  }
} finally {
  if (browser) {
    await Promise.race([browser.close(), new Promise((resolve) => setTimeout(resolve, 5_000))])
  }
  await server.stop()
}
process.exit(failed ? 1 : 0)

function round(v) {
  return Number(v.toFixed(4))
}

// measureFrames runs in the page, which decodes the PNGs without a dependency here, and ports smokeNonDominantRatio and smokeFrameDiffRatio from the examples' smoke_test.go.
async function measureFrames([beforeB64, afterB64]) {
  const decode = async (b64) => {
    const bytes = Uint8Array.from(atob(b64), (c) => c.charCodeAt(0))
    const bitmap = await createImageBitmap(new Blob([bytes], { type: "image/png" }))
    const canvas = new OffscreenCanvas(bitmap.width, bitmap.height)
    const cx = canvas.getContext("2d")
    cx.drawImage(bitmap, 0, 0)
    return cx.getImageData(0, 0, bitmap.width, bitmap.height)
  }
  const samples = (img, visit) => {
    const stepX = Math.max(1, Math.floor(img.width / 320))
    const stepY = Math.max(1, Math.floor(img.height / 320))
    for (let y = 0; y < img.height; y += stepY) {
      for (let x = 0; x < img.width; x += stepX) {
        visit((y * img.width + x) * 4)
      }
    }
  }
  const nonDominantRatio = (img) => {
    const d = img.data
    const counts = new Map()
    let dominant = 0
    let maxCount = 0
    let total = 0
    samples(img, (i) => {
      const k = ((d[i] >> 3) << 10) | ((d[i + 1] >> 3) << 5) | (d[i + 2] >> 3)
      const n = (counts.get(k) ?? 0) + 1
      counts.set(k, n)
      if (n > maxCount) {
        maxCount = n
        dominant = k
      }
      total++
    })
    if (total === 0) return 0
    const domR = (((dominant >> 10) & 31) << 3) + 4
    const domG = (((dominant >> 5) & 31) << 3) + 4
    const domB = ((dominant & 31) << 3) + 4
    let differing = 0
    samples(img, (i) => {
      if (Math.abs(d[i] - domR) + Math.abs(d[i + 1] - domG) + Math.abs(d[i + 2] - domB) > 24) differing++
    })
    return differing / total
  }
  const diffRatio = (a, b) => {
    if (a.width !== b.width || a.height !== b.height || a.width === 0 || a.height === 0) return 1
    let total = 0
    let changed = 0
    samples(a, (i) => {
      if (Math.abs(a.data[i] - b.data[i]) + Math.abs(a.data[i + 1] - b.data[i + 1]) + Math.abs(a.data[i + 2] - b.data[i + 2]) > 18) changed++
      total++
    })
    return total === 0 ? 0 : changed / total
  }
  const [before, after] = await Promise.all([decode(beforeB64), decode(afterB64)])
  return {
    size: `${before.width}x${before.height}`,
    beforeRatio: nonDominantRatio(before),
    afterRatio: nonDominantRatio(after),
    diff: diffRatio(before, after),
  }
}
