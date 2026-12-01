import { spawn } from "node:child_process"
import { existsSync, readFileSync } from "node:fs"
import { createRequire } from "node:module"
import path from "node:path"
import { createInterface } from "node:readline"
import process from "node:process"
import { pathToFileURL } from "node:url"

async function loadPlaywright() {
  try {
    return await import("playwright")
  } catch {
    for (const dir of (process.env.PATH ?? "").split(path.delimiter)) {
      if (!dir) continue
      const esm = path.resolve(dir, "..", "playwright", "index.mjs")
      if (existsSync(esm)) {
        return await import(pathToFileURL(esm).href)
      }
      const cjs = path.resolve(dir, "..", "playwright", "index.js")
      if (existsSync(cjs)) {
        return createRequire(import.meta.url)(cjs)
      }
    }
    throw new Error("cannot locate playwright package; run via bunx --package=playwright@1.65.1")
  }
}

const { chromium } = await loadPlaywright()

const [webDir, budgetPath = "benchmarks/startup-budget.json"] = process.argv.slice(2)
if (!webDir) {
  console.error("usage: node tools/startupcheck/measure-web.mjs <web-bundle-dir> [budget-json]")
  process.exit(2)
}

const budget = JSON.parse(readFileSync(budgetPath, "utf8"))
const profile = budget.network_profile ?? {
  name: "slow-4g",
  download_bps: 200000,
  upload_bps: 93750,
  latency_ms: 150,
}

const repoRoot = new URL("../../", import.meta.url)
const server = spawn("go", ["run", "./tools/startupcheck", "-serve", webDir], {
  cwd: repoRoot,
  stdio: ["ignore", "pipe", "inherit"],
  detached: true,
})

const lines = createInterface({ input: server.stdout })
const infoLine = await new Promise((resolve, reject) => {
  const timer = setTimeout(() => reject(new Error("startupcheck static server did not start")), 30_000)
  lines.once("line", (line) => {
    clearTimeout(timer)
    resolve(line)
  })
  server.once("error", reject)
  server.once("exit", (code) => {
    clearTimeout(timer)
    reject(new Error(`startupcheck static server exited early with code ${code}`))
  })
})
const { url } = JSON.parse(infoLine)

const launchOptions = { headless: true }
if (process.env.CHROMIUM_EXECUTABLE_PATH) {
  launchOptions.executablePath = process.env.CHROMIUM_EXECUTABLE_PATH
}
const browser = await chromium.launch(launchOptions)
try {
  const context = await browser.newContext({ viewport: { width: 1280, height: 720 } })
  const page = await context.newPage()
  const errors = []
  page.on("pageerror", (error) => errors.push(error.message))

  let wasmEncoding = ""
  let wasmTransferHeader = 0
  page.on("response", (res) => {
    if (res.url().endsWith(".wasm")) {
      wasmEncoding = res.headers()["content-encoding"] ?? ""
      const cl = Number(res.headers()["content-length"] ?? "0")
      if (Number.isFinite(cl) && cl > 0) {
        wasmTransferHeader = cl
      }
    }
  })

  const cdp = await context.newCDPSession(page)
  await cdp.send("Network.enable")
  await cdp.send("Network.setCacheDisabled", { cacheDisabled: true })
  await cdp.send("Network.emulateNetworkConditions", {
    offline: false,
    latency: profile.latency_ms,
    downloadThroughput: profile.download_bps,
    uploadThroughput: profile.upload_bps,
  })

  const timeoutMs = Math.max(90_000, Math.ceil((budget.max_first_playable_ms ?? 45_000) * 2))
  await page.goto(url, { waitUntil: "commit", timeout: timeoutMs })

  // Time to first frame: Starburst's canvas is mounted with non-zero dimensions
  // and has completed an animation frame paint.
  const firstFrameMs = await page.evaluate(async (timeout) => {
    const deadline = performance.now() + timeout
    while (performance.now() < deadline) {
      const canvas = document.querySelector('[data-testid="arena-canvas"]')
      if (canvas) {
        const rect = canvas.getBoundingClientRect()
        if (rect.width > 0 && rect.height > 0) {
          await new Promise((r) => requestAnimationFrame(r))
          return performance.now()
        }
      }
      await new Promise((r) => requestAnimationFrame(r))
    }
    throw new Error("timed out waiting for arena-canvas first frame")
  }, timeoutMs)

  // Time to first playable: Starburst's playable HUD and controls are visible
  // and painted alongside the active arena canvas.
  const firstPlayableMs = await page.evaluate(async (timeout) => {
    const deadline = performance.now() + timeout
    while (performance.now() < deadline) {
      const root = document.querySelector('[data-testid="starburst-root"]')
      const wave = document.querySelector('[data-testid="hud-wave"]')
      const pauseBtn = document.querySelector('[data-testid="btn-pause"]')
      if (root && wave && pauseBtn) {
        const waveRect = wave.getBoundingClientRect()
        const pauseRect = pauseBtn.getBoundingClientRect()
        if (waveRect.width > 0 && pauseRect.width > 0 && (wave.textContent ?? "").includes("WAVE")) {
          await new Promise((r) => requestAnimationFrame(r))
          return performance.now()
        }
      }
      await new Promise((r) => requestAnimationFrame(r))
    }
    throw new Error("timed out waiting for Starburst playable HUD")
  }, timeoutMs)

  // Gather resource timing for the .wasm module.
  const wasmStats = await page.evaluate(() => {
    const entries = performance.getEntriesByType("resource")
    const wasm = entries.find((e) => e.name.endsWith(".wasm"))
    if (!wasm) return { responseEnd: 0, transferSize: 0 }
    return {
      responseEnd: wasm.responseEnd || 0,
      transferSize: wasm.transferSize || wasm.encodedBodySize || 0,
    }
  })

  // Confirm interactivity after recording timings so the check does not inflate measurements.
  await page.locator('[data-testid="btn-pause"]').click({ timeout: 10_000 })
  await page.locator('[data-testid="overlay-title"]').waitFor({ state: "visible", timeout: 10_000 })
  const overlayTitle = await page.locator('[data-testid="overlay-title"]').innerText()
  if (!overlayTitle.includes("PAUSED")) {
    throw new Error(`expected PAUSED overlay after clicking pause button, got ${JSON.stringify(overlayTitle)}`)
  }

  if (errors.length > 0) {
    throw new Error(`browser page errors: ${errors.join("; ")}`)
  }

  const measurement = {
    wasm_response_end_ms: Number(wasmStats.responseEnd.toFixed(1)),
    wasm_transfer_bytes: wasmStats.transferSize || wasmTransferHeader,
    wasm_encoding: wasmEncoding || "identity",
    first_frame_ms: Number(firstFrameMs.toFixed(1)),
    first_playable_ms: Number(Math.max(firstFrameMs, firstPlayableMs).toFixed(1)),
  }
  console.log(JSON.stringify(measurement))
} finally {
  await Promise.race([browser.close(), new Promise((resolve) => setTimeout(resolve, 1_000))])
  if (server.exitCode === null) {
    try {
      process.kill(process.platform === "win32" ? server.pid : -server.pid, "SIGTERM")
    } catch {
      server.kill("SIGTERM")
    }
    await Promise.race([
      new Promise((resolve) => server.once("exit", resolve)),
      new Promise((resolve) => setTimeout(resolve, 1_000)),
    ])
  }
}
