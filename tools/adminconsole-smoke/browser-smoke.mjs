import { spawn } from "node:child_process"
import { createInterface } from "node:readline"
import process from "node:process"
import { chromium } from "playwright"

const helper = spawn("go", ["run", "./tools/adminconsole-smoke"], {
  cwd: new URL("../../", import.meta.url),
  stdio: ["ignore", "pipe", "inherit"],
  detached: true,
})
const lines = createInterface({ input: helper.stdout })
const endpointLine = await new Promise((resolve, reject) => {
  const timer = setTimeout(() => reject(new Error("admin smoke helper did not start")), 30_000)
  lines.once("line", (line) => {
    clearTimeout(timer)
    resolve(line)
  })
  helper.once("error", reject)
})
const endpoints = JSON.parse(endpointLine)
const browser = await chromium.launch({ headless: true })
try {
  const page = await browser.newPage()
  const errors = []
  page.on("pageerror", (error) => errors.push(error.message))
  const response = await page.goto(`${endpoints.accounts}/admin/`, { waitUntil: "commit" })
  console.log("browser loaded")
  const csp = response?.headers()["content-security-policy"] ?? ""
  for (const expected of ["script-src 'self' 'wasm-unsafe-eval'", `connect-src 'self' ${endpoints.cloudsave} ${endpoints.leaderboard}`]) {
    if (!csp.includes(expected)) throw new Error(`CSP is missing ${expected}: ${csp}`)
  }
  console.log("csp checked")
  const test = (id) => page.locator(`[data-testid="${id}"]`)
  const waitFor = async (id) => {
    await test(id).waitFor({ state: "visible", timeout: 20_000 })
  }
  const waitForVisibleText = async (text) => {
    await page.waitForFunction((wanted) => [...document.querySelectorAll("*")].some((element) => {
      const style = getComputedStyle(element)
      return element.textContent?.includes(wanted) && style.display !== "none" && style.visibility !== "hidden" && element.getBoundingClientRect().width > 0
    }), text, { timeout: 20_000 })
  }
  await waitFor("operator")
  await test("operator").fill("ada")
  await test("password").fill("browser smoke password 1")
  await test("signin").click()
  await waitFor("nav-saves")
  await waitFor("nav-boards")
  console.log("operator signed in")

  await test("nav-players").click()
  await test("search").fill("player@example.com")
  await test("search-button").click()
  await waitFor(`open-${endpoints.player}`)
  await test(`open-${endpoints.player}`).click()
  await waitFor("suspend")
  await test("suspend").click()
  await waitFor("confirm-reason")
  await test("confirm-reason").fill("支付争议，工单42")
  await test("confirm").click()
  await waitFor("unsuspend")
  if ((await test("suspension").innerText()) !== "Suspended") throw new Error("account was not suspended")
  console.log("account suspension completed")

  await test("nav-saves").click()
  await test("save-account").fill(endpoints.player)
  await test("save-open").click()
  await waitFor("slot-main")
  await test("slot-main").click()
  await waitFor("restore-1")
  await test("restore-1").click()
  await waitFor("confirm-reason")
  await test("confirm-reason").fill("player lost progress, ticket 7")
  await test("confirm").click()
  await waitForVisibleText("Restored version 1 of main as version 3.")
  console.log("cloud save restore completed")

  await test("nav-boards").click()
  await waitFor("board-high-score")
  await test("board-high-score").click()
  await waitForVisibleText("4200")
  await test("nav-audit").click()
  await waitForVisibleText("支付争议，工单42")
  console.log("leaderboard and audit pages completed")
  if (errors.length > 0) throw new Error(`browser page errors: ${errors.join("; ")}`)
} finally {
  await Promise.race([browser.close(), new Promise((resolve) => setTimeout(resolve, 1_000))])
  if (helper.exitCode === null) {
    try {
      process.kill(process.platform === "win32" ? helper.pid : -helper.pid, "SIGTERM")
    } catch {
      helper.kill("SIGTERM")
    }
    await Promise.race([
      new Promise((resolve) => helper.once("exit", resolve)),
      new Promise((resolve) => setTimeout(resolve, 1_000)),
    ])
  }
}
