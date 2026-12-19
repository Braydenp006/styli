# Styli — App Store Connect Kit

Ready-to-paste metadata, review notes, featuring nomination, and Custom Product Page copy following Apple's App Store guidelines.

---

## 1. Core Metadata (Default Product Page)

- **App Name** *(26 / 30 chars — highest search weight)*
  `Styli: Private Ink & Notes`
- **Subtitle** *(29 / 30 chars — high search weight, no repeated words)*
  `Handwriting, Markdown & Audio`
- **Keywords** *(98 / 100 chars — comma-separated, no spaces, no repeats from Name/Subtitle/Category)*
  `notebook,journal,pdf,annotate,transcribe,voice,offline,selfhosted,sync,graph,diagram,stylus,tablet`
- **Primary Category**: Productivity
- **Secondary Category**: Education
- **Age Rating**: 4+
- **Privacy Nutrition Label**: **Data Not Collected** (see `core/internal/legal/privacy.md` — the canonical in-app & store privacy policy, contact `brayden@styli.ink` — plus `docs/PRIVACY.md` and `apple/Styli/Resources/PrivacyInfo.xcprivacy`)

### Promotional Text *(166 / 170 chars — conversion-focused, editable anytime without a new build)*
> Handwrite on iPad, type in plain Markdown, record and transcribe on-device, and map how your ideas connect — synced only between your own devices, with zero cloud.

### Description
> Styli is a private, local-first notes app built for people who think with a pen, a keyboard, and their voice — without handing their notes to a third-party cloud.
>
> Handwrite notebooks and annotate PDFs with Apple Pencil on iPad, type fast in standard CommonMark Markdown on iPhone, record and transcribe lectures or meetings on-device, and explore how every note connects on an interactive star-chart map.
>
> **Tabularium — Your notebooks and Markdown together**
> • Natural handwriting canvas with pen, highlighter, shapes, tables, charts, and PDF annotation
> • Standard CommonMark Markdown files with Mermaid diagrams and math (KaTeX) — plain files you always own
> • Visible in the Files app under On My iPad / On My iPhone
> • Import existing notes from Notability (.note), GoodNotes (.goodnotes), Samsung Notes (.sdocx), Evernote (.enex), Notion exports, and PDFs
>
> **Nexus — See how your ideas connect**
> • Interactive star-chart map of every linked note and topic
> • Build curated Paths through your notes for studying, projects, or research
> • Switch effortlessly between the constellation map and a searchable topic list
>
> **Audire — On-device recording & transcription**
> • Record meetings, lectures, or voice memos right from any screen — the bottom bar grows to show live levels and transcription
> • On-device speech recognition turns recordings into searchable transcripts and structured notes
> • Tap any word in the transcript to jump straight to that moment in the audio
>
> **Private by design — Your devices, your server**
> • Works completely offline with no account required
> • Optional self-hosted sync across your own trusted devices over Wi-Fi/LAN or your VPN via your own Styli atrium
> • Zero tracking, zero analytics, zero third-party cloud storage
>
> **Built for iOS & iPadOS**
> • Native Liquid Glass interface with automatic Light and Dark mode
> • Thoughtful accessibility: VoiceOver labels, Reduce Motion support, and high-contrast outlines

---

## 2. App Review Notes (Paste into App Store Connect → App Review Information)

> **No account or external server required:** Styli works completely offline out of the box. You do not need to pair with a self-hosted server ("atrium") to review the app.
>
> **How to test core features:**
> 1. **Tabularium:** Tap `+` (or hold down the Tabularium tab icon) to create a new Markdown note or handwritten Ink notebook. You can also import sample PDFs or notes via Settings → Import notes.
> 2. **Nexus:** Open the Nexus tab to view the map (a built-in interactive first-run tour also includes a sample map and sample recordings).
> 3. **Audire:** Open the Audire tab (or hold down the Audire tab icon → Start recording) to record audio and see live on-device transcription. Background audio (`UIBackgroundModes: audio`) keeps active recordings running if the screen locks or the user switches apps.
> 4. **Local Network (`_styli._tcp`):** Used strictly to discover the user's own self-hosted Styli atrium on their LAN if they choose to pair devices in Settings → Sync.

---

## 3. App Store Featuring Nomination (App Store Connect → Nominations)

Submit 2–3 weeks before your 1.0 launch:

- **One-line pitch:** Styli unites Apple Pencil handwriting, plain Markdown, on-device voice transcription, and a constellation knowledge map — with zero third-party cloud and "Data Not Collected" privacy.
- **What makes it shine on Apple platforms:**
  - **iOS 26 Liquid Glass & unified morphing bar:** Our custom bottom pill bar adopts Liquid Glass when idle, supports hold-down quick actions on every section, and smoothly morphs into a solid card surface when a note card, Paths sheet, audio player, or live recording docks into it.
  - **iPadOS & Apple Pencil craft:** Low-latency ink canvas with paper templates, shapes, charts, tables, PDF markup, and seamless landscape/portrait adaptation.
  - **Privacy & on-device AI:** On-device speech recognition (Apple Speech + speaker embeddings) and optional local LLM inference keep every word on the user's hardware.
  - **Accessibility first:** Respects system Reduce Motion (`StyA11y.calm`), offers high-contrast outlines, Dynamic Type-friendly typography, and full VoiceOver labeling.

---

## 4. Custom Product Pages (CPPs)

Create these targeted pages in App Store Connect after 1.0 is live:

1. **GoodNotes / Notability Switchers**
   - *Promo text:* Ready to own your handwritten notes? Import your Notability, GoodNotes, Samsung Notes, and PDFs into Styli — no subscriptions or cloud lock-in.
   - *Lead screenshots:* Import flow → Ink canvas with Apple Pencil → Plain Markdown + Files app ownership.
2. **Self-Hosted / Markdown / Obsidian Users**
   - *Promo text:* Plain CommonMark Markdown, Mermaid diagrams, handwriting, and a constellation link map — synced only to your own self-hosted atrium.
   - *Lead screenshots:* Nexus constellation map → Markdown editor → Self-hosted sync settings.
3. **Students & Lecture Recording**
   - *Promo text:* Handwrite lecture notes while Audire records and transcribes on-device. Tap any word in the transcript to replay that exact moment.
   - *Lead screenshots:* Audire live recording pill → Transcript playback → Ink notebook.

---

## 5. Product Page Optimization (PPO) Test Ideas

Run one test at a time until App Store Connect reaches **90%+ confidence**:
- **Test A (First-impression hook):** Lead screenshot #1 with *Handwriting & Apple Pencil* (baseline) vs. *Nexus Constellation Map* (treatment 1) vs. *Zero-Cloud Privacy + All-in-One* (treatment 2).
- **Test B (Dark vs. Light hero):** Warm bone parchment Light Mode screenshots vs. deep ink Dark Mode screenshots (especially strong for the Nexus star-chart map).

---

## 6. Pre-Launch Checklist (Manual in App Store Connect)

- **For developers card (Settings):** hide it before the App Store release, or show it only in TestFlight builds. It previews every card (update, review, milestones, crash) and is for testing only. Not changed in the app yet.
- **Coming later (Settings):** take the section out before the App Store release, so the release shows only what works. Not changed in the app yet.

- **iPhone Duo screenshots:** Before the App Store push, set up and upload the iPhone Duo screenshots section in App Store Connect.
- **Header & Search Results (animated creative assets):** Upload the CI-generated assets from the `appstore-screenshots` artifact (built by `apple/tools/appstore_header.py`):
  - **Product Page Header (`21:9`, `3840×1646`):** `header/header.mp4` (looping hand-drawn Roman colonnade + `Styli` wordmark) or `header/header.png`.
  - **Search Results Card (`3:2`, `1920×1280`):** `search-results/search-results.mp4` (looping hand-drawn *"Every way you think, kept at home."* + ruins + sketchy phone checklist) or `search-results/search-results.png`.
