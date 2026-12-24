# Styli

Handwrite on a tablet, type anywhere, and let a local AI turn it all into plain Markdown on your own devices. Styli's look borrows from the Roman wax tablet: bone and ink neutrals, one honey accent, inscription capitals for titles, and a clean modern sans for everything you read and tap.

Styli is the working name. This system covers the Android tablet app (Kotlin), the desktop app (Wails) and the web UI (iPhone and hub).

## Content fundamentals

- **Voice:** calm, plain and direct, like a good study partner. Say what happened and what to do next.
- **Sentence case** everywhere: buttons, menus, headings. "Convert now", not "Convert Now".
- **Name things by what they are to the user:** "your hub", "this device", "everywhere". Avoid sync jargon in the UI ("replica", "tombstone").
- **Deletes and data loss are explicit.** Say exactly what goes and where: "Delete from this device only" or "Delete everywhere".
- **No emoji** in the UI. The pairing emoji check is the only exception, because the emoji are the security code.
- Examples: "Converted 2 min ago" · "Waiting for your hub to come online" · "Pinned: the AI won't move this note".

## Visual foundations

- **Neutrals carry the interface.** `bg` for the page, `surface` for cards and the note body, `sidebar` for navigation, `border` for hairlines. Depth has three levels (decided 2026-12-10, replacing flat cards): resting cards add `shadow-raised`; things that float (menus, popovers, drawers, toasts, a card under the pointer) use `shadow-card`; the one thing a screen is about (a centered card, a dialog) uses `shadow-focal`. Each level also carries a light line along its top edge, as if lit from above (decided 2026-12-13, when the app still read too flat): strong in light mode, faint in dark mode, where a shadow barely shows. Controls are raised the soft way (decided 2026-12-13, replacing gradient sheens on buttons): a flat `raise` fill, a shade lighter and browner than the page, lifted by `shadow-soft` (a faint shade straight below; the light glow above-left was dropped 2026-12-15, because beside the shade it traced every control like an outline); pressed, on or picked controls sink in with `shadow-sunk`. No gradients on buttons, chips or settings rows. Honey buttons keep their honey fill with the same shadows. **No borders on buttons, softer shading** (refined 2026-12-15): buttons, chips and icon controls carry no borders — they get their lift from `shadow-soft` / `shadow-sunk` alone (while larger cards may keep subtle borders). Outlines (`border-strong` / `honey-text`) return on controls only when the system asks for more contrast (Increase Contrast on iOS, high contrast on Android, `prefers-contrast: more` on the web), through `edge` and `edge-strong` (`Sty.edge`, `sty.edge`, `--edge`). All depth shadows (`shadow-raised`, `shadow-card`, `shadow-focal`, `shadow-soft`, `shadow-sunk`) are tuned slightly softer so depth reads warm and calm rather than heavy. Separators, form fields, switch tracks, page thumbnails and the empty selection hexagon keep their lines.
- **Centered cards.** A screen that is one card alone (setup, sign-in, signed out) puts it in the middle of the window at `shadow-focal`, with its heading, text and buttons centered; form fields and choices inside it stay left-aligned, so labels line up with what they name.
- **Honey is the only accent, and it's used sparingly:** the primary action on a screen, active toggles, selection, links (`honey-text`) and highlights (`honey-tint`). One honey button per screen at most.
- **One meaning per state** (decided 2026-12-15): `honey-tint` means on or active (the current page, a filter that is on, a picked chip) and highlights in notes, nothing else. **Hover** (pointer only) is the neutral `hover` overlay. **Selection** (a picked cover, tile or row) is a 2 px `honey-text` outline, never plain `honey`, which is 1.9:1 against the page. In select mode every card, folder and notebook page carries the **selection mark** in its top-right corner (decided 2026-12-15): a small point-up honeycomb hexagon with slightly rounded corners (2026-12-15), empty (`surface` with a `border-strong` edge) when not picked, `honey` with a `honey-text` edge and an `on-honey` tick when picked. It replaces round checkboxes and the old tab along the top edge, on every app.
- **Switches:** the off track has a `border-strong` outline; the on track is honey with a `honey-text` outline, so both states read without relying on the honey fill (honey is 1.9:1 against `bg`). The knob's position also shows the state.
- **Text on honey is always `on-honey`.** Links and focus rings use `honey-text`, which passes 4.5:1 on `bg` and `surface` in both themes. Plain `honey` is never used for text.
- **Status colours** `danger` and `success` are for state only, never decoration.
- **Bone** belongs to the logo's stylus. Don't use it (or `wood`, which the logo no longer uses) for UI.
- **Type:** Marcellus (`display`, `title`, `heading`) for note titles and section headings only; Inter for body and all UI; JetBrains Mono for code and Mermaid. Marcellus has one weight; never fake bold. Every app bundles Marcellus and Inter (decided 2026-12-15): no app falls back to Georgia, the system serif or the system sans.
- **Shape:** every rounded box (buttons, inputs, cards, sheets, dialogs, menus) is a squircle: a corner that eases into the edge, kept gentle. `radius-md` for controls, `radius-lg` for cards and sheets, `radius-pill` for toggles. Circles stay circles (dots, avatars). On the web this is `corner-shape: squircle`, with radii of 8, 13 and 22 px so it looks as round as the apps' corners (it falls back to the plain 6, 10 and 16 px where unsupported); on Android it is `SquircleShape`.
- **Spacing** runs on a 4 px base (`space-1` to `space-7`).
- **Touch targets are at least 44 by 44** (px on the web, dp on Android, pt on iPhone and iPad) on every touch screen, for every control: buttons, menu items, nav items, filters, chips, switches. A control may draw smaller (a 24 px chip) if its tappable area is 44. With a mouse (the desktop app, a fine pointer on the web) controls may be 36 to 40 high.
- **Text grows with the system text size** on every app (Dynamic Type on iPhone and iPad, `sp` on Android, the browser's size on the web), up to 200 %. The px sizes in `tokens.json` are the default size, never a fixed one. Text in text fields and search uses the `input` style (16 px), so Safari on iPhone does not zoom in on focus.
- **Motion follows the system's reduced-motion setting** on every app (Reduce Motion on iPhone and iPad, Remove animations on Android, `prefers-reduced-motion` on the web). With it on, nothing slides, springs, bounces, scales or drifts: a change is instant or a short cross-fade (150 ms at most). Meaning is never carried by motion alone.
- **Themes:** the apps follow the system setting. Light is bone and ink; dark is deep ink with lighter honey.

## Iconography

Line icons, 1.5 px stroke at 20 px, rounded caps and joins, drawn in `ink` or `ink-muted`. [Lucide](https://lucide.dev) (ISC licence) matches this style and covers the app's needs: pen, highlighter, eraser, pin, lock, folder, search, share, trash, sync. Active icons stay `ink`; honey shows the active state through the background (`honey-tint`), not the icon colour.

## Logo

A squircle honey tile that is the wax itself (bright honey at the top left deepening to amber at the bottom right), with three dark brown written lines and a large bone stylus lying across it: a writing point at the lower left, a jointed shaft, and a bone's rounded head at the upper right, outlined in dark brown with a soft shadow (redesigned 2026-12-14). The same mark works on light and dark backgrounds.

- `styli-mark-light-bg.svg` and `styli-mark-dark-bg.svg` are the same file, kept under both names so existing references keep working. The logo is a picture (a PNG inside the SVG), not a drawing.
- Every icon and logo file is made from the three pictures in `logos/source/` (the tile full bleed, the tile without the stylus, the stylus alone on green) by `python3 design/logos/source/make_icons.py`. To change the logo, replace those three (same 2048 px grid) and run it again.
- The app icons use the tile full bleed (iOS `AppIcon.png`, desktop `icon.png`); Android's adaptive icon splits it into a honey background and a stylus foreground, with a stylus-only monochrome layer for themed icons.
- Next to the name, the wordmark is STYLI in Marcellus capitals with 0.06em letter spacing.
- It stays readable down to 16 px, so favicons use it as is.

## Fonts

All three faces are free (SIL Open Font Licence): Marcellus, Inter (400, 500, 600) and JetBrains Mono (400). Every app bundles them so they work offline: the web UI as WOFF2 in `core/internal/web/ui/static/fonts`, Android as TTF in `android/app/src/main/res/font`, iPhone and iPad as TTF in `apple/Styli/Resources/Fonts` (Inter 4.1 static, Marcellus from Google Fonts). Their licences are in `core/internal/legal/licences.txt`.

## Components

Components are plain CSS classes in `components/styli.css` (prefix `sty-`), so the web UI and the Wails app can use them directly. The Kotlin app mirrors them using the same tokens. Each component's page shows its states.
