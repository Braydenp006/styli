// Screenshots of every web UI page, for looking at without the machines: the desktop app is this UI in the system's web
// view, so Chromium stands for Windows (WebView2) and WebKit for macOS and Linux (WKWebView, WebKitGTK). Each page in
// light and dark, at a laptop window's size and at a phone's (the iPhone's home-screen web app). Same throwaway atrium and
// sample notes as check.mjs; never a real vault.
//
//   make build && cd tools/a11y && npm ci && npx playwright install chromium webkit && node shots.mjs [OUT]
import { spawn } from "node:child_process";
import { mkdtempSync, mkdirSync, writeFileSync, readFileSync, existsSync, rmSync } from "node:fs";
import { tmpdir } from "node:os";
import path from "node:path";
import { fileURLToPath } from "node:url";
import { chromium, webkit } from "playwright";

const root = path.resolve(path.dirname(fileURLToPath(import.meta.url)), "../..");
const bin = process.env.STYLI || path.join(root, "out", "styli");
const out = path.resolve(process.argv[2] || path.join(root, "out", "web-shots"));
const port = 7899;
const base = `http://127.0.0.1:${port}/`;
const pages = { tabularium: "#/", folder: "#/folder/Lectures", note: "note", nexus: "#/nexus", audire: "#/audire", trash: "#/trash",
  dashboard: "#/dashboard", activity: "#/activity", conflicts: "#/conflicts", settings: "#/settings" };
const sizes = { desktop: { width: 1280, height: 800 }, phone: { width: 390, height: 844 } };
const engines = { chromium: ["windows", chromium], webkit: ["macos-linux", webkit] };

const dir = mkdtempSync(path.join(tmpdir(), "styli-shots-"));
const vault = path.join(dir, "vault");
mkdirSync(path.join(vault, "Lectures"), { recursive: true });
mkdirSync(out, { recursive: true });
writeFileSync(path.join(vault, "Welcome.md"), "# Welcome\n\nA sample note with a [link](Lectures/Cells.md) and a list:\n\n- one\n- two\n");
writeFileSync(path.join(vault, "Lectures", "Cells.md"), "# Cells\n\nThe cell is the smallest unit of life.\n\n| Part | Job |\n| --- | --- |\n| Nucleus | Holds DNA |\n");
writeFileSync(path.join(vault, "Lectures", "Proteins.md"), "# Proteins\n\nMade in the ribosomes; see [Cells](Cells.md).\n");

const atrium = spawn(bin, ["serve", "--vault", vault, "--config", path.join(dir, "config"), "--data", path.join(dir, "data"),
  "--addr", `127.0.0.1:${port}`, "--sync-addr", `127.0.0.1:${port + 1}`, "--no-announce", "--new-browser-link"], { stdio: "inherit" });
const stop = () => { atrium.kill(); rmSync(dir, { recursive: true, force: true }); };

let code = 0;
try {
  const linkFile = path.join(dir, "config", "signin-link.txt");
  for (let i = 0; i < 100 && !existsSync(linkFile); i++) await new Promise((r) => setTimeout(r, 100));
  const link = readFileSync(linkFile, "utf8").split("\n").find((l) => l.startsWith("http"));
  if (!link) throw new Error("the atrium wrote no sign-in link");

  // One sign-in (the link works once); its cookies are handed to every browser and size.
  const first = await chromium.launch();
  const signIn = await first.newContext();
  const p0 = await signIn.newPage();
  await p0.goto(link);
  await p0.getByRole("button", { name: "Sign in" }).click();
  await p0.waitForURL((u) => u.hash === "#/");
  let noteId;
  for (let i = 0; i < 50 && !noteId; i++, await p0.waitForTimeout(100)) {
    noteId = (await (await signIn.request.get(base + "api/notes")).json()).notes?.[0]?.id;
  }
  if (!noteId) throw new Error("the atrium listed no notes");
  const state = await signIn.storageState();
  await first.close();

  for (const [engine, [label, type]] of Object.entries(engines)) {
    const browser = await type.launch();
    for (const [size, viewport] of Object.entries(sizes)) {
      for (const scheme of ["light", "dark"]) {
        const context = await browser.newContext({ storageState: state, viewport, colorScheme: scheme, deviceScaleFactor: 2 });
        const page = await context.newPage();
        for (const [name, p] of Object.entries(pages)) {
          const hash = p === "note" ? `#/note/${encodeURIComponent(noteId)}` : p;
          await page.goto(base + hash);
          await page.waitForLoadState("networkidle");
          await page.waitForTimeout(600); // the views draw after their data arrives
          for (let i = 0; i < 3 && await page.evaluate(() => !!document.querySelector("dialog:modal")); i++) await page.keyboard.press("Escape");
          const file = path.join(out, `${label}-${size}-${scheme}-${name}.png`);
          await page.screenshot({ path: file });
          console.log("shot", path.basename(file));
        }
        await context.close();
      }
    }
    await browser.close();
  }
} catch (e) {
  console.error(e);
  code = 1;
} finally {
  stop();
}
process.exit(code);
