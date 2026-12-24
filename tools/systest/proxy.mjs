// A real browser uses Styli on port 443 through the nginx example in docs/FREEBSD-SERVER.md. Run from tools/a11y.
import { spawn, execSync } from "node:child_process";
import { mkdtempSync, mkdirSync, readFileSync, writeFileSync, existsSync } from "node:fs";
import { createRequire } from "node:module";
const { chromium } = createRequire(process.cwd() + "/")("playwright");

const d = mkdtempSync("/tmp/styli-proxy-"), name = "notes.example.com", sh = (c) => execSync(c, { stdio: "pipe" }).toString();
mkdirSync(d + "/vault");
writeFileSync(d + "/vault/Welcome.md", "# Welcome\n\nA sample note.\n");
sh("sudo ip addr add 10.9.0.1/32 dev lo; sudo ip addr add 10.9.0.2/32 dev lo");
sh(`openssl req -x509 -newkey rsa:2048 -nodes -subj /CN=${name} -keyout ${d}/k -out ${d}/c -days 2 2>/dev/null`);
const block = readFileSync("../../docs/FREEBSD-SERVER.md", "utf8").match(/```nginx\n([^]*?)```/)[1]
  .replaceAll("10.0.0.2", "10.9.0.2").replace("/path/to/fullchain.pem", d + "/c").replace("/path/to/privkey.pem", d + "/k").replace(/listen (\d+) ssl/g, "listen 10.9.0.1:$1 ssl");
writeFileSync(d + "/ng.conf", `events {}\nhttp {\n${block}\n}\n`);
const styli = spawn("../../out/styli", ["serve", "--vault", d + "/vault", "--config", d + "/config", "--data", d + "/data", "--addr", "10.9.0.2:7878", "--sync-addr", "10.9.0.2:7879", "--web-name", name, "--no-announce"], { stdio: ["ignore", "inherit", "inherit"] });
let bad = 0;
const ok = (what, yes, more = "") => { console.log(`${yes ? "PASS" : "FAIL"}  ${what} ${more}`); if (!yes) bad = 1; };
try {
  for (let i = 0; i < 100 && !existsSync(d + "/config/signin-link.txt"); i++) await new Promise((r) => setTimeout(r, 100));
  execSync(`sudo nginx -c ${d}/ng.conf`, { stdio: "ignore" }); // nginx keeps an open pipe, which would never end
  const link = readFileSync(d + "/config/signin-link.txt", "utf8").match(/https:\S+/)[0];
  ok("the sign-in link uses the name", link.startsWith(`https://${name}:7878/`));
  const browser = await chromium.launch({ channel: "chrome", args: [`--host-resolver-rules=MAP ${name} 10.9.0.1`] });
  const page = await (await browser.newContext({ ignoreHTTPSErrors: true })).newPage();
  const refused = [], all = [];
  page.on("request", (r) => all.push(new URL(r.url()).pathname));
  page.on("response", (r) => { if (r.status() >= 400 && r.status() !== 404) refused.push(`${r.status()} ${r.request().method()} ${new URL(r.url()).pathname}`); });
  await page.goto(link);
  await page.getByRole("button", { name: "Sign in" }).click();
  await page.waitForURL((u) => u.hash === "#/");
  await page.getByText("Welcome").first().waitFor(); // it loads the page once more after signing in
  ok("signed in from the link, on 7878", true);
  refused.length = 0;
  await page.goto(`https://${name}/`);
  await page.getByText("Welcome").first().waitFor();
  ok("still signed in on 443, and the notes show", new URL(page.url()).port === "");
  const made = await page.evaluate(async () => (await fetch("/api/notes", { method: "POST", headers: { "Content-Type": "application/json" }, body: JSON.stringify({ path: "Made here.md", text: "through the proxy\n" }) })).status);
  ok("a note is saved on 443", made === 201 && readFileSync(d + "/vault/Made here.md", "utf8") === "through the proxy\n", made);
  for (const p of ["#/nexus", "#/audire", "#/trash", "#/dashboard", "#/settings"]) { await page.goto(`https://${name}/${p}`); await page.waitForTimeout(1500); }
  ok("nothing refused on the main pages", refused.length === 0, refused.join(", "));
  await page.route("https://evil.test/", (r) => r.fulfill({ contentType: "text/html", body: "<p>evil" }));
  await page.goto("https://evil.test/");
  const evil = await page.evaluate(async (n) => { try { await fetch(`https://${n}/api/notes`, { method: "POST", mode: "no-cors", credentials: "include", headers: { "Content-Type": "text/plain" }, body: '{"path":"Bad.md","text":"x"}' }); } catch (e) { return String(e); } return "sent"; }, name);
  ok("another site can't write a note", !existsSync(d + "/vault/Bad.md"), evil);
  await browser.close();
} finally {
  styli.kill();
  sh("sudo pkill nginx || true");
}
process.exit(bad);
