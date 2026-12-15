// The web UI's accessibility check: starts a throwaway atrium with a few sample notes, signs in, and runs axe-core
// (WCAG 2.2 A and AA rules) on the main pages, in light and in dark. Any violation fails it, with what and where.
//
//   make build && cd tools/a11y && npm ci && npx playwright install chromium && node check.mjs
//
// STYLI points at another styli binary (default: out/styli from the repo root).
import { spawn } from "node:child_process";
import { mkdtempSync, mkdirSync, writeFileSync, readFileSync, existsSync, rmSync } from "node:fs";
import { tmpdir } from "node:os";
import path from "node:path";
import { fileURLToPath } from "node:url";
import { chromium } from "playwright";
import { AxeBuilder } from "@axe-core/playwright";

const root = path.resolve(path.dirname(fileURLToPath(import.meta.url)), "../..");
const bin = process.env.STYLI || path.join(root, "out", "styli");
const port = 7897;
const base = `http://127.0.0.1:${port}/`;
const pages = ["#/", "#/folder/Lectures", "note", "#/nexus", "#/audire", "#/trash", "#/dashboard", "#/activity", "#/conflicts", "#/settings"];

const dir = mkdtempSync(path.join(tmpdir(), "styli-a11y-"));
const vault = path.join(dir, "vault");
mkdirSync(path.join(vault, "Lectures"), { recursive: true });
writeFileSync(path.join(vault, "Welcome.md"), "# Welcome\n\nA sample note with a [link](Lectures/Cells.md) and a list:\n\n- one\n- two\n");
writeFileSync(path.join(vault, "Lectures", "Cells.md"), "# Cells\n\nThe cell is the smallest unit of life.\n\n| Part | Job |\n| --- | --- |\n| Nucleus | Holds DNA |\n");

const atrium = spawn(bin, ["serve", "--vault", vault, "--config", path.join(dir, "config"), "--data", path.join(dir, "data"),
  "--addr", `127.0.0.1:${port}`, "--sync-addr", `127.0.0.1:${port + 1}`, "--no-announce", "--new-browser-link"], { stdio: "inherit" });
const stop = () => { atrium.kill(); rmSync(dir, { recursive: true, force: true }); };

let failed = 0;
try {
  const linkFile = path.join(dir, "config", "signin-link.txt");
  for (let i = 0; i < 100 && !existsSync(linkFile); i++) await new Promise((r) => setTimeout(r, 100));
  const link = readFileSync(linkFile, "utf8").split("\n").find((l) => l.startsWith("http"));
  if (!link) throw new Error("the atrium wrote no sign-in link");

  const browser = await chromium.launch();
  const context = await browser.newContext({ bypassCSP: true }); // axe needs eval, which the app's policy rightly forbids
  const page = await context.newPage();
  await page.goto(link);
  await page.getByRole("button", { name: "Sign in" }).click();
  await page.waitForURL((u) => u.hash === "#/");
  let noteId; // a note to open: the atrium may still be reading the sample vault
  for (let i = 0; i < 50 && !noteId; i++, await page.waitForTimeout(100)) {
    noteId = (await (await context.request.get(base + "api/notes")).json()).notes?.[0]?.id; // signed in: the context has the cookie
  }
  if (!noteId) throw new Error("the atrium listed no notes");

  for (const scheme of ["light", "dark"]) {
    await page.emulateMedia({ colorScheme: scheme });
    for (const p of pages) {
      const hash = p === "note" ? `#/note/${encodeURIComponent(noteId)}` : p;
      await page.goto(base + hash);
      await page.waitForLoadState("networkidle");
      await page.waitForTimeout(500); // the views draw after their data arrives
      // A dialog left open (the first-run "Bring notes over" one) hides the page from axe: it is checked once, then closed.
      if (p !== pages[0] || scheme !== "light") {
        for (let i = 0; i < 3 && await page.evaluate(() => !!document.querySelector("dialog:modal")); i++) await page.keyboard.press("Escape");
      }
      const title = await page.title();
      if (/sign in/i.test(title)) throw new Error(`${hash} showed the sign-in page: the check would test nothing`);
      // A11Y_SELFTEST=1 plants a known problem (a picture with no alt text), to show that the check fails on one.
      if (process.env.A11Y_SELFTEST) await page.evaluate(() => {
        const i = Object.assign(document.createElement("img"), { src: "data:image/gif;base64,R0lGODlhAQABAIAAAP///wAAACwAAAAAAQABAAACAkQBADs=", width: 40, height: 40 });
        (document.querySelector("main") || document.body).prepend(i);
      });
      const res = await new AxeBuilder({ page }).withTags(["wcag2a", "wcag2aa", "wcag21a", "wcag21aa", "wcag22aa"]).analyze();
      console.log(`${hash} (${scheme}): "${title}", ${res.passes.length} rules passed, ${res.violations.length} failed`);
      for (const v of res.violations) {
        failed++;
        console.log(`\n${hash} (${scheme}): ${v.id}, ${v.impact}: ${v.help}\n  ${v.helpUrl}`);
        for (const n of v.nodes.slice(0, 5)) console.log(`  - ${n.target.join(" ")}: ${n.failureSummary.split("\n").slice(1).join(" ").trim()}`);
      }
    }
  }
  await browser.close();
} catch (e) {
  console.error(e);
  failed = failed || 1;
} finally {
  stop();
}
console.log(failed ? `\n${failed} accessibility problem(s)` : "\nno accessibility problems found");
process.exit(failed ? 1 : 0);
