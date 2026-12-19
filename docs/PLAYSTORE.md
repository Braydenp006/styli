# Styli — Google Play Console Kit

Ready-to-paste metadata, Data Safety answers, review notes, and Store Listing Experiment ideas following Google Play's store listing guidelines.

---

## 1. Main Store Listing (`en-US`)

- **App Name** *(26 / 30 chars)*
  `Styli: Private Ink & Notes`
- **Short Description** *(71 / 80 chars)*
  `Handwrite on tablet, type Markdown & transcribe on-device — zero cloud.`
- **Category**: Productivity
- **Tags**: Note-taking, Productivity, Writing, Offline, Stylus
- **Privacy Policy URL**: `core/internal/legal/privacy.md` in the public repository (contact: `brayden@styli.ink`)

### Full Description *(well within 4,000 chars)*
> Styli is a private, local-first notes app built for people who think with a stylus, a keyboard, and their voice — without handing their notes to a third-party cloud.
>
> Handwrite notebooks and annotate PDFs with low-latency stylus ink on Android tablets, type in standard CommonMark Markdown anywhere, record and transcribe lectures or meetings on-device with Whisper, and explore how every note connects on an interactive star-chart map.
>
> Tabularium — Your notebooks and Markdown together
> • Low-latency handwriting canvas with pen, highlighter, shapes, tables, charts, and PDF annotation
> • Standard CommonMark Markdown files with Mermaid diagrams and math (KaTeX) — plain files in your own folder
> • Import existing notes from Notability (.note), GoodNotes (.goodnotes), Samsung Notes (.sdocx), Evernote (.enex), Notion exports, and PDFs
>
> Nexus — See how your ideas connect
> • Interactive star-chart map of every linked note and topic
> • Build curated Paths through your notes for studying, projects, or research
> • Switch between the constellation map and a searchable topic list
>
> Audire — On-device recording & transcription
> • Record meetings, lectures, or voice memos right from any screen
> • On-device Whisper transcription and speaker separation keep every word on your hardware
> • Tap any word in the transcript to jump straight to that moment in the audio
>
> Private by design — Your devices, your server
> • Works completely offline with no account required
> • Optional self-hosted sync across your own trusted devices over Wi-Fi/LAN or your VPN via your own Styli atrium
> • Zero tracking, zero analytics, zero third-party cloud storage, and no Google Play Services dependency

---

## 2. Data Safety Form Answers

- **Does your app collect or share any of the required user data types?** → **No**
  - Notes, ink strokes, PDFs, audio recordings, and transcripts stay on the device or sync only to the user's own self-hosted atrium.
  - `StyliBackupAgent` is off by default and only backs up local app preferences (accessibility/tour flags) if the user explicitly turns on settings backup — never notes or device keys.
- **Is all of the user data collected by your app encrypted in transit?** → N/A (no data collected by developer; user-to-atrium LAN/VPN sync uses TLS).

---

## 3. App Access & Review Instructions

> **No account or external server required:** Styli works completely offline out of the box. You do not need to pair with a self-hosted atrium server to review the app.
>
> **Permissions rationale:**
> • **Microphone (`RECORD_AUDIO`):** Used by Audire to record audio and transcribe it locally on-device when the user taps Record.
> • **Camera:** Used only when the user chooses to insert a photo onto a notebook page.
> • **Storage / Folder access:** Used to store plain Markdown files, notebooks, and PDFs in the user's chosen notes folder so the user owns their files directly.
> • **Local network / mDNS:** Used only to discover the user's own self-hosted Styli atrium on their LAN when pairing devices in Settings → Sync.

---

## 4. Store Listing Experiments (Google Play A/B Tests)

Once live on Google Play, run one experiment at a time in **Grow → Store listing experiments**:
- **Experiment A (Feature Graphic):** Dark star-chart constellation banner (default) vs. warm parchment handwriting canvas banner.
- **Experiment B (First Tablet Screenshot):** Handwritten Ink notebook + stylus (default) vs. Nexus constellation map vs. Audire on-device transcription.

## Before the Play release

- **For developers card (Settings):** hide it before the production release, or show it only in test builds. It previews every card (update, review, milestones, crash) and is for testing only. Not changed in the app yet.
- **Coming later (Settings):** take the section out before the production release. Not changed in the app yet.
