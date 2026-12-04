// Helpers shared by the scripts that open a built web bundle in Playwright's Chromium: measure-web.mjs (startup budget) and smoke-web.mjs (smoke run).
import { spawn } from "node:child_process"
import { existsSync } from "node:fs"
import { createRequire } from "node:module"
import path from "node:path"
import { createInterface } from "node:readline"
import process from "node:process"
import { pathToFileURL } from "node:url"

// loadPlaywright imports playwright, falling back to the copy bunx --package=playwright@1.65.1 puts on PATH, which the script's own directory cannot resolve.
export async function loadPlaywright() {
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

// launchChromium starts Playwright's headless Chromium, or the binary CHROMIUM_EXECUTABLE_PATH names.
export async function launchChromium(chromium) {
  const options = { headless: true }
  if (process.env.CHROMIUM_EXECUTABLE_PATH) {
    options.executablePath = process.env.CHROMIUM_EXECUTABLE_PATH
  }
  return chromium.launch(options)
}

// serveBundle serves webDir with go run ./tools/startupcheck -serve and returns its URL and a stop function that ends the server's whole process group.
export async function serveBundle(webDir) {
  const repoRoot = new URL("../../", import.meta.url)
  const server = spawn("go", ["run", "./tools/startupcheck", "-serve", path.resolve(webDir)], {
    cwd: repoRoot,
    stdio: ["ignore", "pipe", "inherit"],
    detached: true,
  })
  const stop = async () => {
    if (server.exitCode !== null) return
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

  const lines = createInterface({ input: server.stdout })
  try {
    const infoLine = await new Promise((resolve, reject) => {
      const timer = setTimeout(() => reject(new Error("startupcheck static server did not start")), 60_000)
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
    return { url: JSON.parse(infoLine).url, stop }
  } catch (err) {
    await stop()
    throw err
  }
}
