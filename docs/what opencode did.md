# What OpenCode did

Updated 2026-11-27 after the second performance round. This is the OpenCode record for the Tabularium/Settings stutter work. `docs/HANDOFF.md` was deliberately **not** edited for this work; this file sits next to it instead.

## Release build for honest measurement

- `android/app/build.gradle.kts`: added a `release` build type. It is not debuggable (so ART can compile ahead of time) and is signed with the existing `debug` key. That means `./gradlew installRelease` / `adb install -r app/build/outputs/apk/release/app-release.apk` replaces the old debug app without losing notes, the chosen notes folder, or the all-files grant. Replace the key before distributing the app.
- R8 was off in the first batch and is **on** in the final build (see below).
- `android/app/src/main/AndroidManifest.xml`: added `<profileable android:shell="true" />` so Perfetto or Android Studio can still attach to the non-debuggable build.
- The release APK was built and installed over the app already on the SM-P620. Android Studio's Run button still builds debug; use the release APK for speed checks.

The release baseline from the earlier session was: cold start about 1409 ms, Tabularium return 133 ms worst, Settings first open 200 ms worst, Toolbar 150 ms, Penmanship 36 ms median / 200 ms worst. Small sample, so those numbers are relative, not lab-grade.

## The three approved UI optimizations

### 2. `SvgIcon` no longer reparses paths on every composition

- `android/app/src/main/kotlin/app/styli/ink/ToolRail.kt`: parsed paths are now cached by their SVG string and read-only after parsing. `SvgIcon` uses `remember(d)` over that cache. The tool rail, popouts, fields and Settings all draw the same handful of icons many times; the first Toolbar open now parses each distinct path once instead of once per icon instance.
- `SettingsScreen.kt`: the Toolbar editor gives every rail row its own stable key (with an occurrence count for repeated dividers/spaces) and every "add" chip a stable key. Reordering or adding no longer makes Compose rebuild every icon slot from scratch.

### 3. Settings is split into small sections

- `SettingsScreen.kt`: the old single composable was split into a static heading, a sidebar that alone reads the chosen section, a content switcher, and separate functions for Penmanship, Pen button, Pens, Pages, Selection, Trash and Storage.
- Changing a setting now invalidates only that section. Changing section no longer rebuilds the heading, and the other sections are not composed at all.
- Wording, controls and order are unchanged. The Pen button settings are still inside Penmanship (as they were in the current code), not a separate sidebar group.

### 4. Tabularium cards are lazy and "edited just now" is no longer recomputed per frame

- `LibraryScreen.kt`: the top-level list is now a `LazyVerticalGrid` with stable keys (`group + object identity`) instead of a `Column` with `verticalScroll` and `FlowRow` for every card. Only visible cards and covers are composed; this is the change that matters as the library grows.
- The Pinned and Recent accordion bodies are still one full-width cell each so their fold animation is unchanged. Their cards keep stable keys inside the nested rows. The long Folders and Files lists below them are lazy.
- `now` comes from a remembered value refreshed once a minute, not `System.currentTimeMillis()` on every recomposition.
- Folder tiles and cards use `noteWidth`/`folderWidth` as the grid's minimum column width. Grid spacing is `StySize.space3`; folder tiles used `space2` in the old FlowRow, so the gap between folder tiles is slightly wider now.
- Drag and drop, select mode, menus, search, kind filter, accordions, plus button and folder panel are unchanged.

## Checks and measurements after the first round

- `./gradlew assembleRelease testDebugUnitTest` passed. Release APK was 33 MB (debug was 41 MB). Installed over the current app on the tablet; notes and the UI opened normally.
- Measured with `adb shell dumpsys gfxinfo app.styli.ink` on the release APK. Small sample, same tablet:
  - First launch: worst frame about 1050 ms (the rest of the frames were mostly 6–27 ms).
  - Settings first open: worst frame 200 ms, median 8 ms.
  - Settings → Toolbar, first open: worst frame 150 ms, median 16 ms.
  - Toolbar reorder (Move down): worst frame 46 ms. This is the case the stable keys and path cache were meant to fix.
  - Settings → Penmanship, first open: worst frame 150 ms, median 34 ms.
  - Changing a Penmanship chip: median 10 ms, p99 19 ms. Splitting the sections worked; no whole-screen hitch.
  - Tabularium return, first pass: worst frame 150 ms, p90 48 ms; warm second pass: worst frame 113 ms, p90 38 ms.
- The measurement changed in-memory settings only: the Toolbar was returned to the standard layout with its Reset button, and Penmanship → Lines was restored to Medium (its default and the value before the chip tap). Nothing was committed.
- At that point the remaining Tabularium hitch was still the covers: `Covers.of` rendered an off-screen `InkCanvasView` and a bitmap pyramid synchronously, and the Pinned/Recent blocks still composed their cards in one animated cell. That was step 5, which was not part of that approved batch. It is handled in the second round below.
- Not tried by hand in that pass: gestures on the tablet (drag, select, pen input), the note screen's popouts, and the folder panel's first-open animation. The screens were opened and their UI hierarchy checked; the unit tests and release build passed.

## Fresh baseline before the second round

Taken after the first batch was installed, with the same `gfxinfo` method and the same tablet:

- Cold launch: worst frame about 1000 ms, median 65 ms, 3 slow UI-thread frames.
- Settings first open: p99 about 250 ms, median 8 ms.
- Settings → Toolbar first open: worst 150 ms, median 18 ms.
- Settings → Penmanship first open: worst 150 ms, median 10 ms, no slow UI-thread frames.
- Tabularium return from a note: worst 150 ms, p90 48 ms, median 27 ms.

These are small samples; they are a before/after yardstick for the next perf round, not lab numbers.

## Second round: covers, shapes, drag/scroll, R8 and a baseline profile

### Covers are bounded, right-sized and made without blocking the main thread

- `Covers.kt`: `Covers.of` is now a suspend function. The off-screen `InkCanvasView.snapshot(1200, thicken = 2.5f)` still runs on the main thread (the View must be measured/laid out there), but the bitmap halvings now run on `Dispatchers.Default`.
- Only the levels a card can actually pick are generated: 600/300/150/75 px as needed, instead of every cover carrying the whole ladder. `Cover` derives its target width from `BoxWithConstraints` and asks for the matching bucket, so a small card does not build a 600 px ladder it will never use.
- A synchronous `Covers.peek` gives the first frame a cached picture when the card size changes, so it does not flash a placeholder.
- The old `WeakHashMap` is replaced by a 24 MiB `LruCache` keyed by `(file identity, page version, size bucket)`. The old cache had no byte limit.
- In-flight renders are de-duplicated with a `CompletableDeferred` per key, so a card and its drag preview asking for the same cover trigger one render, and scrolling a card away cannot cancel a render another card is waiting for.
- Evicted bitmaps are deliberately **not** recycled: a visible card can still hold a pyramid until its next composition. Recycling on eviction would risk drawing into a recycled bitmap.
- Pinned and Recent are still single animated cells, so their covers compose together on first open. Changing that would alter the fold animation, so it was left alone.

### Shared squircle shapes

- `Squircle.kt`: added `StyShapes`, a set of shared immutable `SquircleShape` instances. `Md` and `Lg` read `StySize.radiusMd` / `StySize.radiusLg` so the token remains the source of truth.
- Replaced the repeated `SquircleShape(...)` constructor calls across `LibraryScreen.kt`, `ToolRail.kt`, `SettingsScreen.kt`, `FolderPanel.kt`, `Buttons.kt`, `Fields.kt`, `Popouts.kt`, `MainActivity.kt`, `StyliTheme.kt`, and the two dialog files. Hot cards, tiles, icons, chips and the drag ghost now reuse an instance instead of allocating four `CornerSize` objects on every composition.
- Radii were kept exactly as they were, including the ad-hoc 2/4/9/14/20/28 dp ones. No visual design was changed. `SquircleShape.copy` already returns `this`, and the shape is immutable, so sharing is safe. The per-outline `Path` allocation in `createOutline` remains; caching that would be a separate, riskier change because `Path` is mutable.

### Drag and scroll no longer write snapshot state per card

- `LibUi.kt`: `dropTarget` and `dragSource` are now plain `@Composable` Modifier extensions instead of `Modifier.composed`, removing one child composition per visible card/tile/row. All five `rememberUpdatedState` wrappers and the `pointerInput(enabled)` key were kept, so tap/menu/drop callbacks stay fresh and select mode still disables dragging.
- `drag.targets` and `drag.trashBox` are now plain fields, and `dragSource` keeps its `origin`/`tile` geometry in a plain remembered holder. Layout callbacks no longer write snapshot state for every visible item on every scroll frame. Hover still follows the finger because `drag.item`/`drag.pos` are snapshot state and `hover` is a `derivedStateOf { drag.over() }`.
- `LibraryScreen.kt`: the trash bin reads `derivedStateOf { drag.overTrash() }` instead of recomposing from its own layout callback. The `DisposableEffect` that clears `drag.trashBox` was kept.
- Known trade-off: if the list scrolls under a perfectly stationary finger during a drag, the hover highlight will not change until the finger moves. Drop detection still reads current geometry on release.

### R8 is on, with one narrow protobuf keep rule

- `build.gradle.kts`: `isMinifyEnabled = true` for release only, using `proguard-android-optimize.txt` plus `app/proguard-rules.pro`. `androidx.profileinstaller:profileinstaller:1.4.1` is declared explicitly.
- The first minified build **crashed on device** when opening the library: protobuf's generated field name `width_` had been renamed, so reflection-based parsing failed. This was caught by the on-device smoke test, not by the JVM unit tests.
- `proguard-rules.pro` now keeps `app.styli.ink.proto.**` only. That fixed the crash. There is no blanket keep for `app.styli.ink.**`, which would defeat most of R8.
- The final minified APK is about 11 MB (the unminified release was about 33 MB). No `missing_rules.txt` was produced. `mapping.txt`, `seeds.txt`, `usage.txt` and `configuration.txt` are under `app/build/outputs/mapping/release/`.
- R8 is safe for this app today because it uses protobuf-lite and hand-written JSON, with no reflection-based app models. If gomobile is embedded later, add targeted keep rules for the generated `go.**` bindings, `go.Seq` and any JNI callbacks.

### A hand-written baseline profile seeds Styli's own hot classes

- `app/src/main/baseline-prof.txt` is a small seed profile for `MainActivity`, `Root`/theme startup, `Storage`, `Vault`, `Library`, `LibraryScreen`, `Covers`, `LibUi`, `InkCanvasView`, `TrashScreen`, `SettingsScreen`, `ToolRail` and `Buttons`. Library-provided profiles are still merged in by AGP; before this, the packaged profile had **zero** Styli rules.
- Class-only rules carry no flags (the profile parser rejects flags on class rules); stable methods such as `MainActivity.onCreate`, `Covers.of/version/bucket` and `LibUi.changed` carry hot/startup/post-startup flags. The suspend signature of `Covers.of` was checked against `javap` so the rule matches the compiled method.
- This is a seed, not a macrobenchmark-generated profile. A generated profile from a `:baselineprofile` module would capture Compose lambda/mangled names more precisely, but would add a new module and device-driven generation step.

## Checks and measurements after the second round

- `./gradlew assembleRelease testDebugUnitTest` passed after the cover patch, after the shape patch, and again after R8/profile. `git diff --check -- . ':!docs/notes.txt'` is clean; `docs/notes.txt:31` has a pre-existing blank line at EOF that was left alone.
- On-device smoke on the final installed release APK: cold launch, Tabularium with covers, open an existing note with protobuf-backed content, back, folder panel, Trash, and all Settings sections (Penmanship, Toolbar, Pages, Selection, Trash, Storage, Coming later). No `AndroidRuntime` errors.
- Profile installation was forced with `androidx.profileinstaller.action.INSTALL_PROFILE` and `cmd package compile -f -m speed-profile app.styli.ink`. `dumpsys package dexopt` reports `status=speed-profile` for the app.
- Final measurements, release APK with the profile installed, same tablet and small sample:
  - Cold launch: `am start -W` TotalTime **673 ms**; gfxinfo worst frame about **600 ms**, median 32 ms (fresh baseline: worst ~1000 ms / median 65 ms).
  - Settings first open: p99 **69 ms**, median 19 ms (fresh baseline: p99 ~250 ms / median 8 ms).
  - Settings → Toolbar first open: p99 **73 ms**, median 18 ms (fresh baseline: worst 150 ms / median 18 ms).
  - Settings → Penmanship first open: p99 **53 ms**, median 19 ms (fresh baseline: worst 150 ms / median 10 ms).
  - Tabularium return from a note: p99 **48 ms**, p90 32 ms, median 20 ms (fresh baseline: worst 150 ms / p90 48 ms / median 27 ms).
- These are small, warm-ish samples; use them as relative yardsticks, not lab numbers. Median Settings and Penmanship numbers moved a little because the sample is noisy, but the worst-case hitches all came down.
- No settings were changed during the final pass: Toolbar was not reordered and Penmanship → Lines was left at Medium. No notes or vault files were edited.

## Still worth checking by hand

- Actual pen/stylus strokes and autosave from the minified release APK. Opening and protobuf parsing were checked on device and `InkFormatTest`/`VaultTest` pass in the unit-test build, but no new stroke was drawn during this pass.
- Drag-and-drop and select-mode gestures: the gesture code was refactored and compiles, and the screens open, but no finger drag was driven from `adb`.
- Folder moves, pin/unpin, rename, delete to `.trash`, restore and permanent delete were not exercised in this pass. These are data-safety paths and should be checked before distribution.

## Not done

- No rewrite. The expensive parts were local composition patterns, not the architecture. The hand-tuned `InkCanvasView` was left alone.
- OpenCode made no commit. The user later committed the work as `ebcd7bb` ("preformance enhancing modifications..."), so the working tree is clean.
- `docs/HANDOFF.md` was never edited.
- No Opus review. Under `CLAUDE.md`, Opus is reserved for sync, keys, pairing, deletes, security and similar data-loss risks; this was ordinary Compose/performance work. Opus can still review these patches if wanted.
- OmniRoute was not used. `http://localhost:20128/v1/models` returned 401 (an API key is needed). No notes or vault contents were sent to OmniRoute or any outside service.

## A/B test for the pen-fluency report

- The user reported that pen testing felt less fluent after the final R8-on build.
- Checked the current commit: the substantive pen changes (`PenButton` button handling, stylus key/button event interception, 90 ms release grace, popout/selection-bar drag handles, 400→450 ms click window) were already in the user's working tree when OpenCode started. OpenCode's edits in those files were only shape-instance replacements, which cannot change input latency.
- Built an A/B release APK with `isMinifyEnabled = false` and everything else unchanged: covers, shapes, drag/scroll fixes, baseline profile, ProfileInstaller, and debug signing. The R8-off APK is `/tmp/opencode/app-release-r8-off.apk` (33 MB); the R8-on APK was preserved at `/tmp/opencode/app-release-r8-on.apk` (11 MB).
- Installed the R8-off APK on SM-P620, forced profile installation and `speed-profile` compilation, and confirmed a clean launch with no `AndroidRuntime` errors. `dumpsys package dexopt` reports `status=speed-profile`.
- Restored `build.gradle.kts` to the committed R8-on state immediately after installing the test build. The tablet is now on the R8-off test APK; the source tree remains clean. Awaiting the user's pen test before deciding whether R8 is the cause.
- End of day: user paused here. Pen A/B result is still pending. To return to the committed build: `adb install -r /tmp/opencode/app-release-r8-on.apk`.
