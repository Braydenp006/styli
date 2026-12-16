# Windows names: plan (agreed 2026-12-10: rename automatically; built 2026-12-11)

Built in the security audit 2 commit (`98011ae`, `core/internal/vault/winnames.go`). The rule is written into `DESIGN.md` (Names Windows cannot hold). Once the last steps below are done, this file goes.

## Where it stands (2026-12-11)

- **Built:** steps 1 to 3 and the web part of step 5. `portableName`, `PortablePath` and `ErrNotPortable`; the vault refuses such names wherever it makes one (create, move, restore, recovery, notebooks), the filer and the itinerarium use the same rule, `abs` refuses them for reading on Windows, and the atrium renames ones it holds at start (`RenameUnportable`). The web UI says "Windows can't use this name. Avoid names like CON or NUL, the characters < > \" | ? *, and a dot or space at the end."
- **Built 2026-12-15 (step 4):** every atrium, not only a Windows one, refuses a push with such a name (`not_portable`, `syncsrv` `groupPortable`), so the rule is the same everywhere; the device holds that note with "This note's name can't be used on Windows" and sends it once renamed. A pull on Windows waits with the same words. Tests: `syncdev/winnames_test.go`.
- **Built 2026-12-16 (step 5, tablet, iPhone and iPad):** every field that names a file or folder says "Windows can't use this name…" as it is typed and keeps its OK button off: new file, new folder, rename, rename recording and start a path (`PortableName.kt`, `PortableName.swift`, the same cases tested in `PortableNameTest` on both). The iPhone's rename recording is a system alert, so there the hint shows after Rename instead.
- **Not done (step 6):** trying it on Windows in a VM.

## The problem

Windows cannot hold some names that Linux, FreeBSD and Android can:

- **Device names:** `CON`, `PRN`, `AUX`, `NUL`, `COM0`–`COM9`, `LPT0`–`LPT9`, and `COM¹ ² ³`, `LPT¹ ² ³`. In any case, with any extension (`con.md`, `NUL.tar.gz`), and with spaces before the dot (`CON .md`).
- **Characters:** `< > : " / \ | ? *` and control characters. (`\` and `:` are already refused by `vault.abs`.)
- **A trailing dot or space** on a file or folder name. Windows drops it silently, so `Notes.` and `Notes` become one.

The worst case is not an error. On Windows, writing `CON.md` can open the console device and report success, so a note would be "saved" and gone. That is why this is Opus work.

## Proposal

The same shape as the case twins built today (`vault/twins.go`).

1. **One rule, on every OS.** `vault.portableName` says whether a name is safe on Windows. The vault refuses any other name wherever it makes, imports, moves, renames, restores or recovers a file or folder: the same places that call `noTwin`. Linux refuses them too, so no machine makes a vault that cannot move to Windows. The itinerarium's own name cleaner uses the same rule.
2. **On Windows, `vault.abs` refuses them for reading too,** so a path from anywhere (a sync pull, an API call) can never touch a device.
3. **The atrium renames ones it already holds,** at start, like `RenameTwins`: device names get `-1` (`CON-1.md`), bad characters become `-`, a trailing dot or space is dropped, and a clash takes the next free number. An ordinary rename that devices pull.
4. **A name that still reaches a Windows machine** (from a device or atrium on an older build) is never written. A pull of that note waits, with "This note's name can't be used on Windows" on the dashboard; a push of it to a Windows atrium is refused and the note stays on the device. Nothing is dropped; it syncs once the atrium has renamed it.
5. **The screens say it plainly:** "Windows can't use this name" when you type one.

## Steps

| # | Step | Model |
| --- | --- | --- |
| 1 | `portableName` and a table test of names | Opus |
| 2 | Check it at every place that makes a name; `abs` refuses on Windows. Tests for each place | Opus |
| 3 | Rename at atrium start, with tests (clashes, a twin and a bad name together, notebooks' folders) | Opus |
| 4 | Pull and push of a bad name on Windows wait and say why, with offline-device tests | Opus |
| 5 | Wording on the web and tablet forms | Brief |
| 6 | Try it on Windows in a VM | You |

## Known limits

- **Renames do not rewrite links,** the same as twins today: a link to `CON.md` breaks. These names are rare.
- **A bad name made on a Linux atrium by hand** (outside the app) is renamed only at the next atrium start, like twins. A Windows device waits on that note until then. Running the repair after each scan would fix this for twins too; I'd leave it unless you want it.
- Long paths: Go already handles Windows paths over 260 characters, so nothing is planned for them.

## The decision

**Rename automatically (recommended), or ask first?** Automatic is what twins do and needs no screen. Asking would put each one under "Needs your attention" with a rename button, and Windows devices wait on that note until you act.

yes I think renaming automatically is fine
