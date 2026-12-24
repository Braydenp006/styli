# Desktop app (Wails): plan (agreed 2026-12-10)

No code yet. Once agreed, the decisions move into `DESIGN.md` and this file goes.

**The spike passed on Linux (2026-12-10).** The editor was choppy at first while the Tabularium grid was smooth; WebKitGTK's own MiniBrowser was smooth, so the cause was Wails: it turns the GPU off for its window on Linux unless asked. With `Linux: &linux.Options{WebviewGpuPolicy: linux.WebviewGpuPolicyAlways}` the editor is as smooth as Firefox (checked by hand on Wayland with an Nvidia card). The app sets that option. If a machine draws badly with it, `WEBKIT_DISABLE_DMABUF_RENDERER=1` is the known workaround to try first.

## What the first version does

A window on Linux, Windows and macOS that is the Styli app on that machine: the existing web UI, the Go core inside, its own vault copy, so it works offline. On first run it either joins an atrium (magic words, then emoji) or becomes the atrium. It replaces the loopback page a device's `styli serve` shows today, which the design calls a stand-in for this app.

## How it fits together

| Part | Proposal |
| --- | --- |
| Starting the core | The app calls the same `app.Run` as `styli serve`, device or atrium, with the same folders |
| Showing the UI | Wails' asset server calls the web handler directly, in memory. No port is opened for the window |
| Signing in | None in the window. The window's handler is a separate handler that no listener ever serves, so only the window can reach it. An atrium's network listener (for the iPhone) keeps its sign-in exactly as now |
| The host guard | Accepts the window's own origin, and only on the window's handler. The spike's rewrite (it pretends to be `127.0.0.1:7878`) never goes into the app |
| Go called from the page | Nothing bound. The page talks to the core only through the same HTTP API as in a browser, so there is one API to secure, not two |
| Links in notes | Open in the system browser. The window never leaves the app's own pages |
| Joining an atrium | A first-run screen in the web UI: find the atrium (or type its address), type the words, compare the emoji. It calls the existing `pairing.Join` through new API routes that exist only on the window's handler |
| Storage choice | Asked on the join screen, as the tablet does |
| One copy at a time | A lock on the vault, held by whatever opens it (the app or `styli serve`). Today the only guard is the web port, which the app no longer has, so two copies could write the same vault |
| Quitting | Closing the window stops sync, unless "Keep syncing when the window is closed" is on (see below). A pass cut short is safe today (it is crash-safe), so nothing special is needed |
| GPU on Linux | Always on (`WebviewGpuPolicyAlways`); Wails' default is off, which made the editor crawl |
| Packaging | `wails build` per OS: an AppImage on Linux, a zip with the `.exe` on Windows, an `.app` on macOS. No installer services. Updates: see below |

## Syncing with the window closed (built 2026-12-11)

Two choices in Settings, Desktop app, both off by default and kept on this computer (`desktop-background.json` in the vault's config folder):

- **Keep syncing when the window is closed.** Closing the window hides it and sync carries on. Opening Styli again (or a second copy) brings the window back. File, Quit Styli stops it, and so do signing out and shutting down. Off: closing quits, as before.
- **Open Styli when I sign in.** Starts the app with `--hidden`, one entry per vault: on Linux `~/.config/autostart/styli-<id>.desktop`; on macOS a LaunchAgent, `~/Library/LaunchAgents/app.styli.desktop.<id>.plist` (built 2026-12-16); on Windows a `Styli-<id>` value in `HKCU\Software\Microsoft\Windows\CurrentVersion\Run` (built 2026-12-16, `starter_windows.go`). Other systems show "Not available on this system yet".
- **Lock when this computer locks** (atrium lock, an optional switch, off until set): Linux through D-Bus; Windows and macOS (built 2026-12-16) ask every two seconds whether the session is locked (`WTSQuerySessionInformation` on Windows, so a UAC prompt is not a lock; CoreGraphics' `CGSSessionScreenIsLocked` on macOS), in `core/desktop/systemlock`. The Windows code was built and its tests run under Wine, which cannot answer the lock question; the macOS code first compiles in `release.yml`. Both are tried by hand in phase 6.5.

There is no tray icon (Wails v2 has none). One copy runs per vault (`SingleInstanceLock`, keyed on the vault path). The routes (`GET`/`PUT /api/window/background`, `POST /api/window/quit`) are only on the window's handler. Code: `core/internal/background`, `core/internal/web/background.go`, `core/desktop/main.go`.

## Opened without a notes folder (built 2026-12-23)

A double click or a menu gives no `--vault`. The app then opens the folder chosen before, or asks "Where should your notes live?": a new folder, `Styli` in the home folder, or one picked in the system's own dialog. It is not in Documents, which iCloud and OneDrive often sync. Nothing is made or written until the person has chosen, and the home folder itself is refused.

The choice is kept in `styli/desktop-folder` in the computer's settings folder, and Styli starts again on it, because the one-copy lock is per folder and is taken before a window opens. Until setup is finished the setup screen has "Change folder". A folder that has gone (a drive that isn't connected) brings the question back, with its name. `--vault DIR` works as before and is not remembered. Code: `core/internal/notesfolder`, `core/internal/web/setupfolder.go`.

## Updating itself (built 2026-12-23)

Signed releases on GitHub, checked twice a day at most, installed only on Update Now ([RELEASING.md](RELEASING.md) has the keys and the steps). Code: `core/internal/update`, `core/internal/web/update.go`, `js/updates.js`.

1. The window shows the Colosseum page once for each new version. Settings, Desktop app has the version, Check now or Update Now, and the switch for the checks.
2. Update Now waits for a recording or a transcript, and for the atrium when the new version syncs in a newer way. It downloads to the settings folder (never the notes folder, which syncs), checks the signature, size and hash, and unpacks.
3. The new files take the old ones' place, and the old ones are kept beside them as `.styli-old-…`. A folder that can't be written is said here, before anything has changed.
4. The app closes as Quit Styli does, with its work saved. The old program, started with `--finish-update`, waits for that, opens the new one and watches. Once the new one has the notes open it removes the old files. If it ends, or two minutes pass, the old files go back and the old version opens and says so.

An atrium is away for those few seconds, and its devices carry on by themselves.

## Not in the first version

- Drawing on notebooks from the desktop (already "possible later, not planned").
- Code signing on Windows and macOS. Unsigned builds warn on first run; fine for your own machines.
- Removing the iPhone's browser access. That is its own plan, later.

## Steps

| # | Step | Model |
| --- | --- | --- |
| 0 | Spike on Linux: done, passes with the GPU on | You |
| 1 | The window's handler: own origin, no sign-in, no port, links out to the system browser. Tests that the network listener still needs sign-in and that the window's routes are not on it | Opus (login)  **Built 2026-12-10:** `web.Deps.Window` and `OpenURL`, `app.Config.Window`, `core/desktop/` (`styli-desktop --vault DIR`) |
| 2 | Vault lock, with tests that a second open is refused and that a crashed app's lock does not block the next start | Opus (data). **Built 2026-12-10:** `internal/vaultlock` (flock on Unix and Android, an unshared open on Windows) on `.ids/lock`, taken by `app.Run`. A disk that cannot lock files only warns. The tablet (`mobile.Open`) does not take it. |
| 3 | Join and "become the atrium" screens and their window-only routes | Opus (pairing). **Built 2026-12-10:** `web.NewSetup` (`/api/setup/…`, window only), `views/setup.js` (written by Claude, not a brief: it is pairing UI, like `pairing.js`), the choice to be the atrium kept as `desktop-atrium` in the settings folder |
| 4 | App shell: menu wiring, window size remembered, icons, `wails build` for each OS | **Built 2026-12-10 by Claude** (`core/desktop` holds the window's security setup): size kept in `desktop-window.json` (not when maximised), Linux icon from `design/logos`, an error page in the window when the core cannot start, `make desktop` (Linux). No native menu: the web UI has its own menu bar. Windows and macOS icons and builds wait for those machines (phase 7) |
| 5 | Retire the device's loopback page: a device's `styli serve` syncs headless | Opus (login). **Built 2026-12-10:** a device opens no web page (its window still gets a handler); the atrium's window sets the web password (`browsers.ThisMachine`) |
| 6 | Try it on Linux, then Windows in a VM | You. **Linux, 2026-12-10:** paired as a device with the test atrium and opened into the notes. Found and fixed on the way: the setup page waited forever after pairing (the app took over before the page saw "done"; a 404 from `/api/setup` now reloads), and notes not on this device were a bare list of links (now dimmed covers in the same grid). Windows and macOS move to phase 7 |

## Where it stands (2026-12-11)

Steps 1 to 5 were committed on 2026-12-10 (`a481283`). Built since, on 2026-12-11: background sync with the window closed and open at sign-in on Linux (`be06fc8`, see below), the first-run setup wizard (`b751999`), and the atrium lock with its three switches (`a5a98de`, written into `DESIGN.md`). The answers below are all built: the window is used in atrium mode too, the loopback page is gone, and syncing while closed is an opt-in.

Still to do before this file's decisions move into `DESIGN.md` and the file goes:

1. **The user tries the desktop app on Linux for a while,** as a device and as an atrium ("Become the atrium"). Untried on screen: the window size being kept, the error page when a second copy opens the same vault, setting the web password from the atrium's window, the setup wizard and the atrium lock.
2. **Not checked:** the real `Origin` and `Sec-Fetch-Site` headers Wails sends (the guard accepts no Origin or the window's own); a burst of about a dozen `/api/activity` requests seen once (cause not found; since 2026-12-15 the toasts' poll keeps at least 2 s between looks, `MIN_GAP_MS` in `toasts.js`); the editor copies the whole note on each keystroke (`tools/editor/src/editor.js`, `u.state.doc.toString()`).
3. **Windows and macOS:** desktop builds and icons; open at sign-in and locking when the computer locks are built (2026-12-16) and wait for a try on each (phase 6.5).
4. **Then** move the decisions into `DESIGN.md` (How it is built, desktop app) and delete this file.

## Risks

1. **The window's origin differs per OS** (Wails v2 uses `wails://wails` on Linux and macOS, `http://wails.localhost` on Windows). Step 1 checks each and accepts only the exact one.
2. **A note link that navigates the window to an outside site.** Notes already drop raw HTML and the CSP blocks outside resources; step 1 also blocks navigation away and checks it.
3. **Downloads and "open with".** A web view handles a file download differently from a browser. Attached files that are not PDFs or images may need "save as" through Wails. Checked in step 4.
4. **Two machines, one vault folder** (a vault on a network share or a synced folder). The lock only covers one machine. Say in setup that the vault must be on a local disk.

## Questions

1. **The window in atrium mode too?** I suggest yes: a laptop that is the atrium gets the same window, with no sign-in for it, and its network listener for the iPhone stays as it is.
2. **Retire the device's loopback page (step 5)?** I suggest yes. Today any program on that machine can read notes through it without signing in. The window has no port, so that hole closes.
3. **Sync while closed:** leave it for later, as above?

## Answers
1. Yes, the window will be for atrium mode too - could add optional account locking timeouts, like lock atrium on every device lock, once per month, and maybe remote locking from other devices aswell 
2. yes retire
3. syncing while closed as a background service can be a possibilty added in the list of additional ideas for phase 7 - optional opt in to have it run as a background service 
