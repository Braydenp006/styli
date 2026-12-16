// Styli Functionality Showcase — data, live search, Jump menu, and pop-out detail drawer.

const VISUALS = {
  ink: () => `<svg viewBox="0 0 420 150" role="img" aria-label="Handwritten stroke and diagram preview">
    <rect x="8" y="8" width="404" height="134" rx="10" fill="var(--surface)" stroke="var(--border)"/>
    <g stroke="var(--border)" stroke-width="0.8" opacity="0.65">
      <line x1="20" y1="38" x2="400" y2="38"/><line x1="20" y1="68" x2="400" y2="68"/>
      <line x1="20" y1="98" x2="400" y2="98"/><line x1="20" y1="128" x2="400" y2="128"/>
    </g>
    <path d="M 32 54 C 58 28, 86 72, 118 48 C 142 30, 162 66, 194 46" fill="none" stroke="var(--ink)" stroke-width="2.6" stroke-linecap="round"/>
    <path d="M 34 86 L 176 86" stroke="var(--honey)" stroke-width="10" stroke-linecap="round" opacity="0.35"/>
    <rect x="230" y="30" width="66" height="32" rx="6" fill="var(--bg)" stroke="var(--ink)" stroke-width="1.5"/>
    <rect x="326" y="78" width="66" height="32" rx="6" fill="var(--bg)" stroke="var(--honey)" stroke-width="1.8"/>
    <path d="M 296 46 C 314 46, 310 94, 326 94" fill="none" stroke="var(--ink-muted)" stroke-width="1.6"/>
  </svg>`,
  nexus: () => `<svg viewBox="0 0 420 150" role="img" aria-label="Nexus star-chart and path preview">
    <circle cx="210" cy="75" r="62" fill="none" stroke="var(--border)" stroke-width="1"/>
    <circle cx="210" cy="75" r="36" fill="none" stroke="var(--border)" stroke-width="1" stroke-dasharray="3 5"/>
    <g stroke="var(--ink-muted)" stroke-width="1.2" opacity="0.4">
      <line x1="92" y1="54" x2="170" y2="44"/><line x1="170" y1="44" x2="250" y2="62"/>
      <line x1="250" y1="62" x2="332" y2="48"/><line x1="170" y1="44" x2="146" y2="108"/>
      <line x1="146" y1="108" x2="250" y2="62"/><line x1="250" y1="62" x2="294" y2="112"/>
    </g>
    <path d="M 92 54 Q 130 34 170 44 T 250 62 T 332 48" fill="none" stroke="var(--honey)" stroke-width="2.4" stroke-dasharray="5 5" stroke-linecap="round"/>
    <circle cx="92" cy="54" r="6" fill="var(--honey)"/>
    <circle cx="170" cy="44" r="7" fill="var(--honey)"/>
    <circle cx="250" cy="62" r="7" fill="var(--honey)"/>
    <circle cx="332" cy="48" r="6" fill="var(--honey)"/>
    <circle cx="146" cy="108" r="5" fill="#5E9A96"/>
    <circle cx="294" cy="112" r="5" fill="#B0605A"/>
    <g fill="var(--ink)" font-family="Marcellus, Georgia, serif" font-size="10" text-anchor="middle">
      <text x="92" y="42">I</text><text x="170" y="31">II</text><text x="250" y="49">III</text><text x="332" y="36">IV</text>
    </g>
  </svg>`,
  audire: () => `<svg viewBox="0 0 420 140" role="img" aria-label="Audire waveform and timestamped transcript preview">
    <rect x="8" y="8" width="404" height="124" rx="10" fill="var(--surface)" stroke="var(--border)"/>
    <circle cx="34" cy="36" r="5" fill="#B3261E"/>
    <text x="48" y="40" fill="var(--ink)" font-family="Inter, sans-serif" font-size="12" font-weight="600">Team meeting · 23:41</text>
    <g fill="var(--honey)" opacity="0.85">
      <rect x="24" y="64" width="4" height="16" rx="2"/><rect x="32" y="56" width="4" height="32" rx="2"/>
      <rect x="40" y="60" width="4" height="24" rx="2"/><rect x="48" y="52" width="4" height="40" rx="2"/>
      <rect x="56" y="62" width="4" height="20" rx="2"/><rect x="64" y="58" width="4" height="28" rx="2"/>
      <rect x="72" y="66" width="4" height="12" rx="2"/><rect x="80" y="54" width="4" height="36" rx="2"/>
    </g>
    <text x="108" y="68" fill="var(--honey-text)" font-family="Inter, sans-serif" font-size="11" font-weight="600">02:14 · Dana</text>
    <text x="108" y="84" fill="var(--ink)" font-family="Inter, sans-serif" font-size="12">Let's keep the layout simple and test it on Friday.</text>
    <text x="108" y="106" fill="var(--honey-text)" font-family="Inter, sans-serif" font-size="11" font-weight="600">02:29 · You</text>
    <text x="108" y="120" fill="var(--ink-muted)" font-family="Inter, sans-serif" font-size="12">Agreed — I'll link the sketch note right below.</text>
  </svg>`,
  mesh: () => `<svg viewBox="0 0 420 156" role="img" aria-label="Styli Atrium mesh connecting Phone, Tablet, and Laptop">
    <circle cx="210" cy="78" r="64" fill="none" stroke="var(--border)" stroke-width="1"/>
    <path d="M 96 42 Q 152 38 210 78" fill="none" stroke="var(--honey)" stroke-width="2"/>
    <path d="M 324 42 Q 268 38 210 78" fill="none" stroke="var(--honey)" stroke-width="2"/>
    <path d="M 210 132 Q 222 104 210 78" fill="none" stroke="var(--honey)" stroke-width="2"/>
    <path d="M 96 42 Q 210 14 324 42" fill="none" stroke="var(--ink-muted)" stroke-width="1.2" stroke-dasharray="4 5" opacity="0.5"/>
    <circle cx="210" cy="78" r="24" fill="var(--surface)" stroke="var(--honey)" stroke-width="2"/>
    <text x="210" y="81" fill="var(--ink)" font-family="Marcellus, Georgia, serif" font-size="10" text-anchor="middle">ATRIUM</text>
    <circle cx="96" cy="42" r="12" fill="var(--surface)" stroke="var(--honey)" stroke-width="2"/>
    <text x="96" y="22" fill="var(--ink)" font-family="Inter, sans-serif" font-size="11" font-weight="600" text-anchor="middle">Tablet</text>
    <circle cx="324" cy="42" r="12" fill="var(--surface)" stroke="#4F7FC4" stroke-width="2"/>
    <text x="324" y="22" fill="var(--ink)" font-family="Inter, sans-serif" font-size="11" font-weight="600" text-anchor="middle">Desktop</text>
    <circle cx="210" cy="132" r="12" fill="var(--surface)" stroke="#5E9E73" stroke-width="2"/>
    <text x="210" y="152" fill="var(--ink)" font-family="Inter, sans-serif" font-size="11" font-weight="600" text-anchor="middle">Phone</text>
  </svg>`,
};

const CATEGORIES = [
  {
    id: "handwriting",
    name: "Handwriting & Ink",
    summary: "Low-latency pen input, structured pages, tables, live charts, and an append-only vector stroke format.",
    features: [
      {
        id: "ink-canvas",
        title: "Low-latency ink canvas",
        summary: "Write naturally with pressure sensitivity, palm rejection, and automatic dark-mode ink adaptation.",
        lead: "Styli draws directly with low-latency native ink engines on Android and a custom Apple Pencil canvas on iPad — storing every stroke in an open, append-only Protocol Buffer log instead of a proprietary blob.",
        visual: "ink",
        points: [
          "Pressure-sensitive pen, dotted pen, highlighter, and laser pointer tools.",
          "Dark-mode page and ink colour mapping that flips black and near-white greys cleanly.",
          "Built-in palm rejection so resting your hand on the screen never leaves stray marks.",
          "Stroke-ID format allows edits made offline on two tablets to merge without losing strokes.",
        ],
        platforms: ["iPad", "Android Tablet", "iPhone", "Android Phone"],
      },
      {
        id: "ink-tools",
        title: "Pens, erasers, lasso, and ruler",
        summary: "Precision tools for neat diagrams, partial erasing, and moving groups of strokes together.",
        lead: "Switch between freehand writing and clean geometry without breaking flow. Hold at the end of a stroke to snap lines and shapes, or use the on-screen ruler with a live angle readout.",
        points: [
          "Partial and whole-stroke eraser with a filter to target only ink, highlighters, shapes, or tables.",
          "Lasso selection to move, scale, rotate, recolour, or delete strokes, text boxes, images, and tables together.",
          "Saved clipboard shelf that lets you copy handwritten elements from one notebook and paste them into another.",
          "Eyedropper available on every colour picker, including pen and highlighter colours.",
        ],
        platforms: ["iPad", "Android Tablet"],
      },
      {
        id: "pages-templates",
        title: "Fixed pages, templates, and infinite canvas",
        summary: "Choose standard paper sizes or boundless canvases, with seamless or locked-grid scrolling.",
        lead: "Set page size, orientation, and background templates per notebook or per individual page, and rearrange or overview pages at any time.",
        points: [
          "Plain, lined, grid, and dotted templates in portrait or landscape.",
          "Seamless scrolling or locked-grid scrolling with momentum, zoom indicator, and fly-in zoom.",
          "Page overview to lift, move, swap, insert, or delete pages with its own separate undo history.",
          "Custom notebook covers with a built-in cover editor and saved cover designs.",
        ],
        platforms: ["iPad", "Android Tablet", "Desktop", "Web"],
      },
      {
        id: "tables-charts",
        title: "Tables, live charts, shapes, and connectors",
        summary: "Build ruled tables up to 100×100, paste spreadsheet data, and link live charts straight to table cells.",
        lead: "Turn handwritten notes into structured diagrams without leaving your notebook. Draw shapes, fill with paint bucket, connect boxes with smart elbow connectors, and generate live charts from table cells.",
        points: [
          "Ruled tables (up to 100 rows and columns) that hold both handwriting and typed cells, with clipboard paste from spreadsheets.",
          "30 chart types (including subtypes, 3D, error bars, formulas, and maps) that update automatically when their table changes.",
          "Layers, shapes, paint bucket fill, geometry handles, and connectors that stay attached when objects move.",
          "Insert and crop images directly onto any page.",
        ],
        platforms: ["iPad", "Android Tablet"],
      },
      {
        id: "tool-rail",
        title: "Customisable tool rail and focus mode",
        summary: "Dock the toolbar on any edge, reorder tools, save favourite ink slots, and hide chrome in full screen.",
        lead: "Arrange the canvas to match how you write — left-handed, right-handed, top, or bottom — and collapse panels down to a single tap when you need room.",
        points: [
          "Place the tool rail on the left, right, top, or bottom edge.",
          "Add, remove, and reorder tools, ink colour slots, dividers, and spacers.",
          "Collapsible converted-text panel and one-tap full-screen mode.",
        ],
        platforms: ["iPad", "Android Tablet"],
      },
    ],
  },
  {
    id: "markdown",
    name: "Typed Notes & Markdown",
    summary: "Standard CommonMark files on disk, a shared live-preview editor, quick capture, and version history.",
    features: [
      {
        id: "plain-markdown",
        title: "Plain CommonMark files on disk",
        summary: "Every note is an ordinary .md file in a real folder — portable, readable, and never locked in.",
        lead: "Styli stores your typed notes as standard CommonMark Markdown with relative links (no proprietary wikilinks or hidden databases required to read your files).",
        points: [
          "Open, copy, or back up your notes folder with any editor or tool.",
          "Nested folders as deep as you like, with pinning, custom folder colours, and drag-to-move.",
          "Full-text and metadata search powered by SQLite FTS5.",
        ],
        platforms: ["iPad", "iPhone", "Android", "Desktop", "Web"],
      },
      {
        id: "live-editor",
        title: "Live-preview Document editor",
        summary: "Write with live tables, images, math, and formatting controls while keeping raw Markdown untouched.",
        lead: "Powered by one shared CodeMirror 6 editor across Desktop, Web, Android, and iOS. Switch between live Document view and raw Markdown anytime, with optional Vim keybindings.",
        points: [
          "Renders tables, embedded images, and inline/block math live without rewriting your Markdown.",
          "Format bar, keyboard shortcuts (rebindable on desktop), tabs, and split view.",
          "Command palette (Quick Open) to jump to any note or command from the keyboard.",
        ],
        platforms: ["Desktop", "Web", "iPad", "iPhone", "Android"],
      },
      {
        id: "quick-notes",
        title: "Quick notes",
        summary: "Jot something down in one tap; Styli files it into the right folder later.",
        lead: "Capture a thought without stopping to pick a folder or title. Quick notes open straight onto a blank page (Markdown on phones, ink on tablets) in your Quick notes folder.",
        points: [
          "Named automatically by the minute they were created.",
          "Optional AI filing moves quick notes into matching folders once you finish writing.",
          "Every automatic move is logged in Activity with a one-click Undo.",
        ],
        platforms: ["iPad", "iPhone", "Android", "Desktop", "Web"],
      },
      {
        id: "sticky-todos",
        title: "Sticky notes and to-dos",
        summary: "Attach sticky notes and checklists to any note and see them from Tabularium, Nexus, and Paths.",
        lead: "Keep reminders and follow-up items attached directly to the note they belong to — stored in plain Markdown sidecar files that sync cleanly across devices.",
        points: [
          "Pin sticky notes and checkable to-do lists onto any typed or handwritten note.",
          "View and tick off items right from a Path stop card in the Nexus.",
          "Deleting a card offers Undo immediately.",
        ],
        platforms: ["Desktop", "Web", "iPad", "iPhone", "Android"],
      },
      {
        id: "version-history",
        title: "Version history and diffs",
        summary: "Inspect past versions of a note, compare line-by-line diffs, and restore any snapshot.",
        lead: "Toggle version history per note or globally so important drafts keep a clean audit trail without bloating scratch pads.",
        points: [
          "Collapsed line diffs highlight exactly what changed between versions.",
          "Restore any previous version in one click without losing newer history.",
          "Configurable retention and storage limits per device.",
        ],
        platforms: ["Desktop", "Web", "iPad", "iPhone", "Android"],
      },
    ],
  },
  {
    id: "pdfs-import",
    name: "PDFs & Importing",
    summary: "Annotate PDFs, export notebooks cleanly, and bring over existing notes from other apps.",
    features: [
      {
        id: "pdf-annotation",
        title: "PDF annotation and export",
        summary: "Import PDFs as notebooks, write over original pages, insert blank pages, and export selected pages.",
        lead: "Read slides, papers, and textbooks directly in Styli. Your ink sits on a separate layer above the original PDF so highlights stay crisp and original pages remain intact.",
        points: [
          "Anchor highlights to PDF text and insert blank note pages anywhere between PDF pages.",
          "Export whole notebooks or cherry-picked pages to PDF from mobile or desktop.",
          "Browser-cached PDF cover thumbnails load fast without re-downloading files.",
        ],
        platforms: ["iPad", "Android Tablet", "Desktop", "Web"],
      },
      {
        id: "note-app-import",
        title: "Import from Notability, Samsung Notes, and GoodNotes",
        summary: "Bring handwritten notes over as editable Styli notebooks — not flat PDFs.",
        lead: "Import `.note`, `.sdocx`, `.goodnotes`, or `.zip` archives into your `Imported` folder. Strokes stay editable so you can keep writing, erasing, or rearranging pages.",
        points: [
          "Preserves pen and highlighter strokes, pressure, paper templates, images, and underlying PDFs.",
          "Automatically adapts white ink drawn on dark pages so it stays readable.",
          "Reports a clear summary of imported items and anything skipped, without ever sending files off-device.",
        ],
        platforms: ["iPad", "iPhone", "Android", "Desktop", "Web"],
      },
      {
        id: "markdown-folder-import",
        title: "Whole-folder Markdown import",
        summary: "Bring in existing vaults from Obsidian, Logseq, or plain Markdown folders.",
        lead: "Select an existing folder of Markdown notes and attachments to import its structure cleanly into Styli.",
        points: [
          "Keeps folder hierarchy and attached images intact.",
          "Avoids overwriting existing notes with safe name handling.",
        ],
        platforms: ["Desktop", "Web", "iPad", "iPhone", "Android"],
      },
      {
        id: "pdf-profiles",
        title: "PDF conversion profiles",
        summary: "Presets for slides, textbooks, and plain pages control how AI reads and files each PDF.",
        lead: "Different documents need different notes: lecture slides summarise key points, while textbooks extract definitions and formulas.",
        points: [
          "Built-in presets for slides, textbooks, and plain pages, plus custom user-defined presets.",
          "Each preset can set a default folder, conversion timing, and per-device storage preference.",
        ],
        platforms: ["Desktop", "Web", "iPad", "iPhone", "Android"],
      },
    ],
  },
  {
    id: "audire",
    name: "Audire",
    summary: "Record meetings and voice notes, transcribe on your own devices, separate speakers, and fill out notes.",
    features: [
      {
        id: "audire-record",
        title: "Background recording with crash recovery",
        summary: "Keep recording while browsing notes, with a floating glass bar and crash-safe audio capture.",
        lead: "Start a recording from Audire and keep taking handwritten or typed notes across any tab. Audio is written continuously so a crash or battery drop never loses a meeting.",
        visual: "audire",
        points: [
          "Floating liquid-glass recording bar shows elapsed time, live mic level, pause/resume, and recent words.",
          "Expand the bar into a full-screen live transcript view, or swipe it back down anytime.",
          "Optional recording notice prompt with one-tap copyable chat message for remote calls.",
        ],
        platforms: ["iPad", "iPhone", "Android", "Desktop"],
      },
      {
        id: "audire-transcribe",
        title: "On-device transcription and playback",
        summary: "Recordings never leave your devices; tap any transcript line to jump straight to that second.",
        lead: "Transcription runs directly on the device that recorded — using Apple's speech recogniser on iOS/iPadOS and local Whisper models on Android and Desktop.",
        points: [
          "Timestamped lines link directly back to the audio player.",
          "Adjustable playback speed and click-to-seek from both Audire and the linked Markdown note.",
          "Original audio stays alongside the note so you can always verify exact wording.",
        ],
        platforms: ["iPad", "iPhone", "Android", "Desktop", "Web"],
      },
      {
        id: "audire-speakers",
        title: "Speaker separation and naming",
        summary: "Distinguish who said what and rename speakers across the entire transcript at once.",
        lead: "Label speakers in a meeting transcript once and every line updates cleanly in the note.",
        points: [
          "Edit speaker names inline right above the transcript.",
          "Core voiceprint diarisation foundation built to recognise recurring speakers across recordings.",
        ],
        platforms: ["iPad", "iPhone", "Android", "Desktop", "Web"],
      },
      {
        id: "audire-fillout",
        title: "Fill out notes from recordings",
        summary: "Turn a raw transcript into structured meeting notes with timestamped links back to the audio.",
        lead: "Run Fill out automatically after recording or on demand to distil decisions, action items, and summaries right into the note — keeping your own edits intact.",
        points: [
          "Inserts structured sections with clickable timestamp links to key moments.",
          "Choose automatic fill-out or tap-only mode per device or Atrium.",
          "Organise recordings into Audire accordion folders with drag-to-move and Undo.",
        ],
        platforms: ["iPad", "iPhone", "Android", "Desktop", "Web"],
      },
    ],
  },
  {
    id: "nexus",
    name: "Nexus & Paths",
    summary: "An interactive star-chart map of how your ideas connect, paired with curated Paths through your notes.",
    features: [
      {
        id: "nexus-map",
        title: "Interactive star-chart map",
        summary: "Zoom, pan, and explore constellations of related notes grouped into named topics.",
        lead: "Nexus arranges your notes into an ancient-chart-inspired constellation map where related notes cluster into topics and hubs stand out naturally.",
        visual: "nexus",
        points: [
          "Five curated colour palettes (Chart, Honey, Spectrum, Ocean, Forest) in light and dark modes.",
          "Tap any star to open its preview card, neighbouring links, and jump straight into the note.",
          "Layout saves automatically once settled so your mental map stays steady.",
        ],
        platforms: ["Desktop", "Web", "iPad", "iPhone", "Android"],
      },
      {
        id: "nexus-linking",
        title: "Automatic note linking",
        summary: "Local embeddings and reader checks surface genuinely related notes without manual tagging.",
        lead: "Styli finds connections across handwritten notebooks, typed notes, and meeting transcripts automatically — explaining why two notes are linked and letting you dismiss any link.",
        points: [
          "Runs on a quiet nightly schedule or on demand with Find related notes now.",
          "Related notes appear in the side panel beside any open note as well as on the Nexus map.",
        ],
        platforms: ["Atrium", "Desktop", "Web", "iPad", "iPhone", "Android"],
      },
      {
        id: "nexus-paths",
        title: "Paths through your notes",
        summary: "Turn a cluster of notes into an ordered sequence — a course, project, or reading list — drawn on the map.",
        lead: "Trace a numbered Roman-numeral route across your Nexus. Each stop holds a short note, its own sticky notes and to-dos, and marks where you left off.",
        points: [
          "Reorder stops by dragging, step forward and back along the route, and generate an optional overview.",
          "Suggested Paths can propose sequences from tightly connected notes — nothing is saved until you accept.",
          "Accessible List view lets you browse every topic, link, and path with full keyboard support.",
        ],
        platforms: ["Desktop", "Web", "iPad", "iPhone", "Android"],
      },
    ],
  },
  {
    id: "local-ai",
    name: "Local AI",
    summary: "Handwriting reading, diagram conversion, filing, and linking powered by your own local models.",
    features: [
      {
        id: "ai-conversion",
        title: "Handwriting and diagram conversion",
        summary: "Converts handwritten pages into clean CommonMark Markdown and Mermaid diagrams.",
        lead: "Write naturally on your tablet; after 20 minutes idle (or immediately with Convert now), your local vision model turns pages into searchable Markdown and Mermaid diagrams.",
        points: [
          "Uncertain words are marked with [?] so nothing is silently hallucinated.",
          "Works with any OpenAI-compatible local server: Ollama, llama.cpp, or LM Studio.",
          "Notes never leave your own machines unless you explicitly configure a remote endpoint.",
        ],
        platforms: ["Atrium", "Desktop", "iPad", "Android Tablet"],
      },
      {
        id: "ai-reconvert-merge",
        title: "Safe re-conversion with merge",
        summary: "Add new handwriting to a notebook without overwriting the edits you made in its Markdown.",
        lead: "When you add strokes to an already-converted notebook, Styli merges the updated reading with your manual Markdown edits instead of clobbering your work.",
        points: [
          "Lock any note to prevent AI from ever modifying or moving it.",
          "Uses the same three-way merge engine that protects synced notes.",
        ],
        platforms: ["Atrium", "Desktop"],
      },
      {
        id: "ai-filing",
        title: "Smart filing with Activity log and Undo",
        summary: "Files Quick notes and Inbox notes into matching folders, with full transparency and one-click Undo.",
        lead: "Styli never moves a note you filed by hand, pinned, or locked. Every automatic move is recorded in the Atrium Activity feed with an Undo button that puts it back and keeps it there.",
        points: [
          "Configurable per-reader models so you can pair a fast text model for filing with a vision model for handwriting.",
          "Worker pull support lets a stronger machine on your network pick up queued AI jobs.",
        ],
        platforms: ["Atrium", "Desktop", "Web"],
      },
    ],
  },
  {
    id: "atrium-sync",
    name: "Atrium & Private Sync",
    summary: "Works standalone on one device, or links all your devices into a private self-hosted mesh with no cloud.",
    features: [
      {
        id: "atrium-mesh",
        title: "Your own Styli mesh",
        summary: "Run standalone on one device, or pair Phone, Tablet, and Desktop through an Atrium at home.",
        lead: "An Atrium is the single Go binary running on a computer, home server (Linux, FreeBSD, Windows), or even an always-on Android tablet. Devices discover it automatically over mDNS on Wi-Fi/LAN and reach it over VPN when away.",
        visual: "mesh",
        points: [
          "Zero third-party cloud, zero subscriptions, zero accounts.",
          "Manage your Atrium's settings remotely from any paired phone, tablet, or computer.",
          "Move your Atrium to a new machine with guided handover, or rebuild it from your devices' copies if a disk fails.",
        ],
        platforms: ["Linux", "FreeBSD", "Windows", "macOS", "Android Tablet"],
      },
      {
        id: "offline-sync-merge",
        title: "Offline-first sync and three-way merge",
        summary: "Edit offline anywhere; typed notes merge three-way and ink merges by stroke ID.",
        lead: "Every device keeps working with no connection. When it reconnects, changes sync over mutual TLS, merging non-overlapping edits automatically and presenting a visual side-by-side resolver if two devices edited the same page.",
        points: [
          "Resumable transfers for large PDFs and audio files.",
          "Windows-portable filename checks prevent invalid paths across operating systems.",
          "Optional local or cloud-relayed notifications keep devices aware of sync activity.",
        ],
        platforms: ["iPad", "iPhone", "Android", "Desktop", "Atrium"],
      },
      {
        id: "magic-word-pairing",
        title: "Magic-word PAKE pairing",
        summary: "Pair a new device with four words and a six-symbol check — no QR codes or passwords to type.",
        lead: "Uses vetted PAKE cryptography to exchange mutual-TLS device certificates directly over your local network, then lets you revoke any lost device from Settings.",
        points: [
          "Three-step guided setup chooses storage mode and cache limit before the first sync.",
          "Short-lived, single-use words expire after five minutes.",
        ],
        platforms: ["iPad", "iPhone", "Android", "Desktop", "Atrium"],
      },
      {
        id: "storage-states",
        title: "Per-device storage states",
        summary: "Keep everything offline on a laptop, or use Cached and Online-only modes on a phone.",
        lead: "Control how much space Styli uses on each device. Styli never clears a local copy until your Atrium has confirmed that exact version, and never clears unsynced edits.",
        points: [
          "Offline (keep everything), Cached (automatic size cap), or Online-only (download on open).",
          "Dimmed covers show notes stored on the Atrium that can be downloaded in one tap.",
        ],
        platforms: ["iPad", "iPhone", "Android", "Desktop"],
      },
    ],
  },
  {
    id: "safety",
    name: "Safety, Trash & Accessibility",
    summary: "Built so you never lose a note, with Undo, Trash, window lock, and per-device accessibility controls.",
    features: [
      {
        id: "safe-trash",
        title: "Safe deletes with Trash",
        summary: "Every delete specifies 'this device' or 'everywhere' and lands in Trash first.",
        lead: "Nothing disappears without a second chance. Restore single notes or bulk selections back to their original folders, or delete for good only after explicit confirmation.",
        points: [
          "Configurable Trash retention per device and on the Atrium.",
          "Restoring from Trash offers Undo to send the item back if you tapped by mistake.",
        ],
        platforms: ["iPad", "iPhone", "Android", "Desktop", "Web"],
      },
      {
        id: "undo-cards",
        title: "Top message cards with safe Undo",
        summary: "Undo moves, renames, folder colours, trash, restore, and Audire moves — swipe up to dismiss.",
        lead: "A single unobtrusive card at the top of the screen confirms actions without blocking bottom controls, announces itself to screen readers, and lets you swipe up to dismiss.",
        points: [
          "Every Undo verifies the item hasn't changed since (e.g. via sync) before acting.",
          "Name clashes keep New Folder, New Note, and Rename dialogs open with a clear message instead of failing silently.",
        ],
        platforms: ["iPad", "iPhone", "Android", "Desktop", "Web"],
      },
      {
        id: "window-lock-a11y",
        title: "Window lock, guided tour, and accessibility",
        summary: "Lock the desktop Atrium window, replay the interactive tour anytime, and tailor motion and contrast.",
        lead: "Protect an open Atrium desktop window behind your password (on idle, OS lock, or remotely from a paired phone), and adjust Motion and Outlines per device.",
        points: [
          "First-run interactive tour uses real screens with ephemeral sample data and never touches your vault.",
          "Per-device Accessibility settings for Motion (system / reduce / full) and Outlines (system / always / never).",
          "Web UI checked automatically with axe-core on every push.",
        ],
        platforms: ["iPad", "iPhone", "Android", "Desktop", "Web"],
      },
    ],
  },
  {
    id: "platforms",
    name: "Platforms",
    summary: "Native apps where handwriting matters, one shared Go core everywhere.",
    features: [
      {
        id: "platform-apps",
        title: "Android, iOS/iPadOS, Desktop, and headless Atrium",
        summary: "One Go core binary embedded across every platform so sync, search, and ink stay identical.",
        lead: "Use Styli on whatever hardware you own — mix an iPad, an Android phone, a Linux desktop, and a FreeBSD home server seamlessly.",
        points: [
          "Android tablets and phones: Kotlin, Jetpack Compose, androidx.ink, embedded Go core, plus optional Android Atrium mode.",
          "iPad and iPhone: native SwiftUI, custom Apple Pencil canvas, StyliKit, and embedded Go core.",
          "Desktop (Linux, Windows, macOS): Wails native window wrapping the shared web UI, with background sync.",
          "Headless Atrium: single Go binary serving sync, AI queue, and optional web access.",
        ],
        platforms: ["iPad", "iPhone", "Android", "Linux", "Windows", "macOS", "FreeBSD"],
      },
    ],
  },
];

// Flat list for quick prev/next navigation and hash lookup
const ALL_FEATURES = CATEGORIES.flatMap((c) => c.features.map((f) => ({ ...f, categoryId: c.id, categoryName: c.name })));

let activeCategory = "all";
let query = "";
let openId = null;
let lastFocus = null;

const chipsEl = document.getElementById("category-chips");
const sectionsEl = document.getElementById("feature-sections");
const searchEl = document.getElementById("feature-search");
const clearEl = document.getElementById("search-clear");
const jumpBtn = document.getElementById("jump-btn");
const jumpMenu = document.getElementById("jump-menu");
const backdropEl = document.getElementById("drawer-backdrop");
const drawerEl = document.getElementById("drawer");
const drawerCatEl = document.getElementById("drawer-cat");
const drawerTitleEl = document.getElementById("drawer-title");
const drawerBodyEl = document.getElementById("drawer-body");
const drawerCloseEl = document.getElementById("drawer-close");
const drawerPrevEl = document.getElementById("drawer-prev");
const drawerNextEl = document.getElementById("drawer-next");

function esc(s) {
  return String(s).replace(/[&<>"']/g, (c) => ({ "&": "&amp;", "<": "&lt;", ">": "&gt;", '"': "&quot;", "'": "&#39;" }[c]));
}

function renderChips() {
  const items = [{ id: "all", name: `All (${ALL_FEATURES.length})` }, ...CATEGORIES.map((c) => ({ id: c.id, name: c.name }))];
  chipsEl.innerHTML = items
    .map((c) => `<button class="chip" type="button" data-cat="${c.id}" aria-pressed="${activeCategory === c.id}">${esc(c.name)}</button>`)
    .join("");
}

function renderJumpMenu() {
  jumpMenu.innerHTML = CATEGORIES.map(
    (c) => `<button class="jump-item" type="button" data-jump="${c.id}"><span>${esc(c.name)}</span><span class="jump-count">${c.features.length}</span></button>`
  ).join("");
}

function matchesQuery(f, cat) {
  if (!query) return true;
  const hay = [cat.name, f.title, f.summary, f.lead, ...f.points, ...f.platforms].join(" ").toLowerCase();
  return hay.includes(query);
}

function renderSections() {
  const q = query.trim().toLowerCase();
  const visibleCats = CATEGORIES.filter((c) => activeCategory === "all" || c.id === activeCategory)
    .map((c) => ({ ...c, features: c.features.filter((f) => matchesQuery(f, c)) }))
    .filter((c) => c.features.length > 0);

  if (!visibleCats.length) {
    sectionsEl.innerHTML = `<div class="empty-state"><h2>No matching features</h2><p>Try a broader word like ink, PDF, Audire, Nexus, or sync.</p></div>`;
    return;
  }

  sectionsEl.innerHTML = visibleCats
    .map(
      (c) => `<section class="section" id="cat-${c.id}" aria-labelledby="h-${c.id}">
        <div class="section-head">
          <h2 id="h-${c.id}">${esc(c.name)}</h2>
          <p>${esc(c.summary)}</p>
        </div>
        <div class="feature-list">
          ${c.features
            .map(
              (f) => `<button class="feature-row" type="button" data-feature="${f.id}">
                <span class="feature-row-body">
                  <span class="feature-row-title">${esc(f.title)}</span>
                  <span class="feature-row-summary">${esc(f.summary)}</span>
                </span>
                <span class="feature-row-meta" aria-hidden="true">
                  <span class="feature-row-chevron">›</span>
                </span>
              </button>`
            )
            .join("")}
        </div>
      </section>`
    )
    .join("");
}

function openDrawer(id, pushHash = true) {
  const idx = ALL_FEATURES.findIndex((f) => f.id === id);
  if (idx < 0) return;
  const f = ALL_FEATURES[idx];
  if (!openId) lastFocus = document.activeElement;
  openId = f.id;

  drawerCatEl.textContent = f.categoryName;
  drawerTitleEl.textContent = f.title;
  const visualHtml = f.visual && VISUALS[f.visual] ? `<div class="drawer-visual">${VISUALS[f.visual]()}</div>` : "";
  drawerBodyEl.innerHTML = `
    <p class="drawer-lead">${esc(f.lead)}</p>
    ${visualHtml}
    <div>
      <h3 class="drawer-subhead">What it includes</h3>
      <ul class="drawer-points">${f.points.map((p) => `<li>${esc(p)}</li>`).join("")}</ul>
    </div>
    <div>
      <h3 class="drawer-subhead">Available on</h3>
      <div class="platform-list">${f.platforms.map((p) => `<span class="platform-pill">${esc(p)}</span>`).join("")}</div>
    </div>
  `;

  const prev = ALL_FEATURES[(idx - 1 + ALL_FEATURES.length) % ALL_FEATURES.length];
  const next = ALL_FEATURES[(idx + 1) % ALL_FEATURES.length];
  drawerPrevEl.dataset.go = prev.id;
  drawerPrevEl.textContent = `← ${prev.title}`;
  drawerNextEl.dataset.go = next.id;
  drawerNextEl.textContent = `${next.title} →`;

  backdropEl.hidden = false;
  document.body.classList.add("drawer-open");
  drawerBodyEl.scrollTop = 0;
  drawerCloseEl.focus({ preventScroll: true });

  if (pushHash && location.hash !== `#${f.id}`) {
    history.replaceState(null, "", `#${f.id}`);
  }
}

function closeDrawer() {
  if (!openId) return;
  openId = null;
  backdropEl.hidden = true;
  document.body.classList.remove("drawer-open");
  if (location.hash) history.replaceState(null, "", location.pathname + location.search);
  lastFocus?.focus?.({ preventScroll: true });
}

function setJumpOpen(open) {
  jumpMenu.hidden = !open;
  jumpBtn.setAttribute("aria-expanded", String(open));
}

// ---- Events ----
chipsEl.addEventListener("click", (e) => {
  const btn = e.target.closest("[data-cat]");
  if (!btn) return;
  activeCategory = btn.dataset.cat;
  renderChips();
  renderSections();
});

sectionsEl.addEventListener("click", (e) => {
  const row = e.target.closest("[data-feature]");
  if (row) openDrawer(row.dataset.feature);
});

searchEl.addEventListener("input", () => {
  query = searchEl.value.trim().toLowerCase();
  clearEl.classList.toggle("is-shown", query.length > 0);
  renderSections();
});

clearEl.addEventListener("click", () => {
  searchEl.value = "";
  query = "";
  clearEl.classList.remove("is-shown");
  renderSections();
  searchEl.focus();
});

jumpBtn.addEventListener("click", (e) => {
  e.stopPropagation();
  setJumpOpen(jumpMenu.hidden);
});

jumpMenu.addEventListener("click", (e) => {
  const btn = e.target.closest("[data-jump]");
  if (!btn) return;
  const id = btn.dataset.jump;
  setJumpOpen(false);
  if (activeCategory !== "all" && activeCategory !== id) {
    activeCategory = "all";
    renderChips();
    renderSections();
  }
  document.getElementById(`cat-${id}`)?.scrollIntoView({ behavior: "smooth", block: "start" });
});

document.addEventListener("click", (e) => {
  if (!jumpMenu.hidden && !e.target.closest(".jump-wrap")) setJumpOpen(false);
});

backdropEl.addEventListener("click", (e) => {
  if (e.target === backdropEl) closeDrawer();
});

drawerCloseEl.addEventListener("click", closeDrawer);
drawerPrevEl.addEventListener("click", () => openDrawer(drawerPrevEl.dataset.go));
drawerNextEl.addEventListener("click", () => openDrawer(drawerNextEl.dataset.go));

document.addEventListener("keydown", (e) => {
  if (e.key === "Escape") {
    if (openId) closeDrawer();
    else if (!jumpMenu.hidden) { setJumpOpen(false); jumpBtn.focus(); }
  } else if (openId && e.key === "ArrowLeft") {
    openDrawer(drawerPrevEl.dataset.go);
  } else if (openId && e.key === "ArrowRight") {
    openDrawer(drawerNextEl.dataset.go);
  }
});

window.addEventListener("hashchange", () => {
  const id = location.hash.slice(1);
  if (id && ALL_FEATURES.some((f) => f.id === id)) openDrawer(id, false);
  else if (openId) closeDrawer();
});

// ---- Init ----
renderChips();
renderJumpMenu();
renderSections();
if (location.hash.length > 1) {
  openDrawer(location.hash.slice(1), false);
}
