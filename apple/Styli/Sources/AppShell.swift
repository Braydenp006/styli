import StyliKit
import SwiftUI
import UIKit
import UniformTypeIdentifiers

/// The app's sections, as the tablet's bar (LibraryScreen.kt): Tabularium, Nexus, Audire, Trash and Settings. Paths live in
/// the Nexus.
enum AppSection: String, CaseIterable, Identifiable {
    case tabularium, nexus, audire, trash, settings

    var id: String { rawValue }

    var title: String {
        switch self {
        case .tabularium: return "Tabularium"
        case .nexus: return "Nexus"
        case .audire: return "Audire"
        case .trash: return "Trash"
        case .settings: return "Settings"
        }
    }

    /// shortcut: SF Symbols stand in for the Lucide line icons of the design system until those are bundled.
    var icon: String {
        switch self {
        case .tabularium: return "books.vertical"
        case .nexus: return "point.3.connected.trianglepath.dotted"
        case .audire: return "mic"
        case .trash: return "trash"
        case .settings: return "gearshape"
        }
    }
}

/// The frame of the app: a rail on the left on a wide screen (iPad), a tab bar at the bottom on a narrow one (iPhone, and
/// iPad in a narrow split view). It holds the library (one for the whole app, on the notes folder) and shows an open note,
/// Markdown file or conflict over every section.
struct AppShell: View {
    @Environment(\.horizontalSizeClass) private var width
    @Environment(\.scenePhase) private var phase
    @EnvironmentObject private var folder: NotesFolder
    @EnvironmentObject private var core: CoreBridge
    @ObservedObject private var keyboard = KeyboardWatch.shared
    @StateObject private var model = LibraryModel()
    // CI's screenshots start the app with -styliShots YES -styliSection <section> [-styliPanel YES]: no first-start
    // question, and the screen to photograph (see .github/workflows/apple.yml).
    @State private var section: AppSection = AppSection(rawValue: UserDefaults.standard.string(forKey: "styliSection") ?? "") ?? .tabularium
    /// The first start (or the first since importing came in): offer it once (MainActivity.kt's offerImport).
    @State private var offerImport = !Storage.importOffered() && !UserDefaults.standard.bool(forKey: "styliShots")
    @State private var renamingMarkdown: String? // the new name being typed, after a tap on a Markdown note's name
    @Namespace private var recordingSpace // the recording bar grows into its full-screen view (RecordingDock, RecordingFullView)
    @ObservedObject private var rec = AudireRecorder.shared
    @ObservedObject private var tour = TourState.shared
    @ObservedObject private var mini = MiniTour.shared
    @ObservedObject private var start = GettingStarted.shared
    @ObservedObject private var artCards = ArtCards.shared
    @AppStorage(StyA11y.outlinesKey) private var outlines = "" // colours are read when drawn: a change draws the screens again
    @AppStorage(StyThemes.lightKey) private var lightTheme = "honey"
    @AppStorage(StyThemes.darkKey) private var darkTheme = "honey"
    @AppStorage(StyThemes.customRevKey) private var customThemeRev = 0
    // Asked for from the section bar's hold-down menus: the Trash clears its trash, the Nexus makes a path, Audire warns.
    @State private var emptyTrashRequest = false
    @State private var newPathRequest = false
    @State private var audireNotice = false
    /// True while a scrolling screen has pushed the bottom bar down to the icon of the section in use, as the iPhone's
    /// bar does; a recording or a merged card keeps it open, and a tap on the icon brings it back.
    @State private var barMinimized = false
    @State private var heldSection: AppSection? = nil // a section's hold card, open above the bar
    @State private var barH: CGFloat = 64 // the bar's measured height, so a page's fixed buttons clear it however tall it grows (recording, a docked card)
    @State private var barW: CGFloat = 96 // and its width, for the standing bar in landscape
    @State private var barMeasured = false // the first measure lands as it is; only later growth glides
    /// A bottom card, sheet or control bar from the active section, merged into the bottom pill.
    @State private var docked: BottomDockItem?
    /// The session id of the note open over the sections (an ink note, or the Markdown editor's file), so a recording
    /// can be attached to it: asked of the core whenever the open note changes.
    @State private var openNoteId: String?
    /// Sample data feed for CI screenshots (-styliSample YES), without showing the tour overlay.
    @State private var sampleFeed: TourFeed?

    private var libraryEmpty: Bool { model.lib.map { $0.root.files.isEmpty && $0.root.folders.isEmpty } ?? true }

    var body: some View {
        let activeFeed = tour.shown ?? mini.feed ?? sampleFeed
        shell.id("\(outlines)-\(lightTheme)-\(darkTheme)-\(customThemeRev)")
            .overlay { panel(inNote: false) }
            .overlay { if rec.note != nil && rec.expanded { RecordingFullView(space: recordingSpace).transition(.identity) } }
            .overlay {
                TourOverlay(
                    section: section,
                    onSelectSection: { section = $0 },
                    onStartPairing: { AppSettingsStore.shared.open(.sync); section = .settings },
                    onMakeFirst: { try model.makeFirst($0) },
                    onJoin: { mine, order in
                        let at = String(decoding: try JSONEncoder().encode(order.map { mine.notes[$0].path }), as: UTF8.self)
                        try await core.call { try $0.joinFirstNotes(mine.subject, pathsJSON: at) }
                    },
                    onOpenMine: { model.ui.openFolder = $0; model.changed() },
                    onTrialOver: trialOver
                )
            }
            .modifier(MiniTourHost(onShow: { if let s = $0 { section = s }; model.notice = nil; model.ui.openFolder = nil; model.changed() }, onTrialOver: trialOver))
            .styDialog(isPresented: $start.showing) { GettingStartedCard() }
            .onChange(of: start.request) { _, b in
                guard let b else { return }
                start.request = nil
                startBranch(b)
            }
            .overlay {
                if !tour.active {
                    UpdateCardOverlay()
                    ReviewCardOverlay()
                    ArtCardOverlay() // the milestones and the crash page
                    EmptyCardOverlay() // For developers' look at the empty pages
                }
            }
            .onAppear { UpdateChecker.shared.checkIfNeeded(); cardForShots() }
            // While a tour step (or CI screenshot sample) shows the sample, the sections are given it in place of the notes folder.
            .environmentObject(activeFeed?.library ?? model)
            .environment(\.tourFeed, activeFeed)
            .overlay(alignment: .top) { Toast(text: model.notice, undo: model.undo) { model.notice = nil } }
            .fullScreenCover(isPresented: covered) {
                cover.overlay { panel(inNote: true) }.environmentObject(model).environmentObject(core)
                    // Recording while an ink note or the cover editor is open: a mic in glass at the top right, just
                    // under the editor's header, out of the way of its own bars. A tap opens what it is doing: the
                    // clock, pause, stop and the live words; the clock grows it full screen. The Markdown editor has
                    // no mic here: its page carries one beside the settings menu (host.js, pushed by MarkdownEditorView).
                    .overlay(alignment: .topTrailing) {
                        if (model.open != nil || model.editingCover != nil) && (rec.note != nil || rec.starting) && !rec.expanded {
                            RecordingMic(currentNoteId: openNoteId,
                                         onAttach: {
                                             if let id = openNoteId {
                                                 rec.attach(to: id, core)
                                                 model.notice = "Recording attached to this note"
                                             }
                                         })
                                .padding(.top, 76).padding(.trailing, StySize.space3)
                        }
                    }
                    .overlay { if rec.note != nil && rec.expanded { RecordingFullView(space: recordingSpace).transition(.identity) } }
                    .overlay(alignment: .top) { Toast(text: model.notice, undo: model.undo) { model.notice = nil } }
                    // The open note's session id: its path in the notes folder, as the core names it.
                    .task(id: "\(model.markdown.map { ObjectIdentifier($0).hashValue } ?? 0)-\(model.open.map { ObjectIdentifier($0).hashValue } ?? 0)") {
                        guard let active = model.markdown ?? model.open, let rel = Self.relPath(active, root: model.root), let api = core.api else {
                            openNoteId = nil
                            return
                        }
                        openNoteId = try? await offMain { try api.idForPath(rel) }
                    }
            }
            .onChange(of: folder.url, initial: true) { _, url in
                model.use(url) // the vault first: the core asks its lock before it changes a notebook
                if let url { core.open(notes: url, lock: model.vault?.lock) } else { core.close() }
            }
            // "Import notes": files from Notability or Samsung Notes become notebooks in the Imported folder (see importNotes).
            // Any type: .note and .sdocx have no type of their own; the core says what it can't read.
            // On a view beside the sections, not around them: on iPad (no TabView between) a picker around them stops theirs
            // (Import files, the folder pickers in Settings) from opening.
            .background {
                Color.clear.fileImporter(isPresented: $model.pickingNotes, allowedContentTypes: [.item], allowsMultipleSelection: true) { result in
                    switch result {
                    case .success(let urls): model.importNotes(urls)
                    case .failure(let e): model.notice = e.localizedDescription
                    }
                }
            }
            // Offered once the notes folder is open, to someone whose notes are there already: a first start has the tour, whose
            // list offers it.
            .alert("Bring notes over from another app?", isPresented: Binding(get: { offerImport && !tour.active && (tour.isDone || !libraryEmpty) && folder.url != nil }, set: { if !$0 { Storage.markImportOffered(); offerImport = false } })) {
                Button("Choose files") { Storage.markImportOffered(); offerImport = false; model.pickingNotes = true }
                Button("Not now", role: .cancel) { Storage.markImportOffered(); offerImport = false }
            } message: {
                Text("Styli can import notes from Notability (.note), Samsung Notes (.sdocx), GoodNotes (.goodnotes), Evernote (.enex), Notion (its zipped export) and PDFs, or a .zip of them. They go in the \(NoteImport.FOLDER) folder. You can do this later in Settings, under Import notes.")
            }
            // Recording from the section bar without having been told (AudireView's own notice): said once, then it records.
            .alert("Let people know you're recording", isPresented: $audireNotice) {
                Button("Record") {
                    rec.showStarting()
                    AudireRecorder.noticeSeen = true
                    Task { _ = try? await core.callSlow { try $0.audireNoticeSeen() } }
                    Task { await rec.start(core, into: nil) }
                }
                Button("Copy a line for the chat") { UIPasteboard.general.string = Audire.chatLine; model.notice = "Copied: \(Audire.chatLine)" }
                Button("Cancel", role: .cancel) {}
            } message: {
                Text("Recording people may need their permission, and the rules differ by place: in some, everyone in the conversation has to agree. Styli keeps your recordings on your own devices.")
            }
            .onAppear {
                ReviewPrompt.noteLaunch()
                let c = core; model.onWritten = { [weak c] in c?.rescan() }; model.onLetGo = { [weak c] in c?.notebookClosed() }
                model.coreTrash = core.trash
                if UserDefaults.standard.bool(forKey: "styliSample"), sampleFeed == nil {
                    sampleFeed = TourFeed.make()
                }
                if UserDefaults.standard.bool(forKey: "styliPanel") {
                    model.panelShown = true
                    sampleFeed?.library.panelShown = true
                }
                // CI's screenshots of Settings opened on Local AI (-styliSettingsSection localAI).
                if UserDefaults.standard.string(forKey: "styliSettingsSection") == "localAI" {
                    AppSettingsStore.shared.open(.localAI)
                }
                // CI's landscape screenshots of the iPad (-styliLandscape YES): the simulator has no command to turn it.
                if UserDefaults.standard.bool(forKey: "styliLandscape"), let scene = UIApplication.shared.connectedScenes.first as? UIWindowScene {
                    scene.requestGeometryUpdate(.iOS(interfaceOrientations: .landscapeRight)) { _ in }
                }
                // The screenshots of the iPad's note screen open a sample notebook; a second late, so the notes folder is open first.
                if UserDefaults.standard.bool(forKey: "styliNote") { DispatchQueue.main.asyncAfter(deadline: .now() + 1) { model.openSample() } }
                // -styliMarkdown YES: the sample library's first Markdown note, open in the editor with its folder tab.
                if UserDefaults.standard.bool(forKey: "styliMarkdown") { DispatchQueue.main.asyncAfter(deadline: .now() + 2) { markdownForShots() } }
                if UserDefaults.standard.bool(forKey: "styliDark") { darkForShots() }
                if let step = UserDefaults.standard.string(forKey: "styliTour") { TourState.shared.showForShots(step) } // CI's screenshots of the tour
                // CI App Preview recording (-styliPreview YES): starts the tour on step 1 (real UI) and auto-advances.
                if UserDefaults.standard.bool(forKey: "styliPreview") { DispatchQueue.main.asyncAfter(deadline: .now() + 0.8) { TourState.shared.start(fromIntro: false) } }
                offerTour()
            }
            .onChange(of: model.version) {
                offerTour()
            }
            // The home screen's widgets and iMessage app stay in step with the folder. They look through the whole of it, so they
            // wait until the changes stop for a second: at the start one comes with every few notes read.
            .task(id: model.version) {
                countNotes() // the 113 and 1,000 notes pages
                try? await Task.sleep(for: .seconds(1))
                if Task.isCancelled { return }
                WidgetSync.refreshDaily(root: model.root)
                SharedNotesSync.refresh(root: model.root, lib: model.lib)
                Task { await SharedAudioSync.refresh(core) } // recordings for the iMessage app, beside their notes
            }
            // A widget's tap comes back as styli://daily or styli://nexus; iMessage ink export fallback uses styli://export-pdf?path=...
            .onOpenURL { url in
                guard url.scheme?.lowercased() == "styli" else { return }
                switch url.host?.lowercased() {
                case "daily":
                    section = .tabularium
                    model.openToday(phone: width == .compact)
                case "nexus":
                    section = .nexus
                case "export-pdf":
                    if let path = URLComponents(url: url, resolvingAgainstBaseURL: false)?.queryItems?.first(where: { $0.name == "path" })?.value {
                        SharedNotesSync.exportInkToSharedPdf(relPath: path, model: model)
                    }
                default:
                    break
                }
            }
            .onChange(of: tour.active) { _, on in
                if on { model.ui.openFolder = nil; model.changed(); if !tour.trial { Storage.markImportOffered(); offerImport = false } }
            }
            .onChange(of: core.changes) { model.coreChanged() } // the core changed notes (a pull): look at the folder again
            .onChange(of: core.api != nil) { _, open in if open { model.coreChanged() } } // the core's trash shows once it opens
            .onChange(of: phase) { _, p in
                switch p {
                case .background:
                    model.leave() // everything saved, so the core may sync it while the app is away
                    SharedNotesSync.refresh(root: model.root, lib: model.lib) // Messages must not send what was just erased from the open note
                case .active: model.back(); offerTour()
                default: break
                }
            }
    }

    /// Offers the tour at a first start, once the app is active: put up while the app is still launching, the tour's layer
    /// never drew again, and a new person was left on its first card.
    private func offerTour() {
        guard phase == .active, let root = model.lib?.root else { return }
        TourState.shared.maybeOffer(isEmpty: root.files.isEmpty && root.folders.isEmpty)
    }

    /// Whether something is open over the sections: a note, one being settled, a cover, or a mini tour's practice note.
    private var covered: Binding<Bool> {
        Binding(get: { mini.practice != nil || model.open != nil || model.markdown != nil || model.settling != nil || model.editingCover != nil },
                set: { if !$0 { mini.end(); closeAll() } })
    }

    /// A trial from For developers has ended: back where it was started.
    private func trialOver() {
        AppSettingsStore.shared.open(.developers); section = .settings
        model.notice = "That was a trial. Nothing in it was kept."
    }

    /// Carries out a getting-started branch, asked for at the end of its mini tour.
    private func startBranch(_ b: StartBranch) {
        let here: Folder? = model.lib.map { lib in model.ui.openFolder.flatMap { lib.contains($0) ? $0 : nil } ?? lib.root }
        switch b {
        case .markdown: if let here { section = .tabularium; model.request = .newMarkdown(here) }
        case .ink: if let here { section = .tabularium; model.request = .newFile(here) }
        case .folder: if let here { section = .tabularium; model.request = .newFolder(here) }
        case .daily: section = .tabularium; model.openToday(phone: width == .compact)
        case .importNotes: section = .tabularium; model.pickingNotes = true
        case .pair: AppSettingsStore.shared.open(.sync); section = .settings
        case .record: section = .audire
        }
    }

    @ViewBuilder private var shell: some View {
        // One bar on every width: the iPhone's floating glass bar, along the bottom in portrait and standing at the left in
        // landscape. The sections run under it, as under the iPhone's tab bar.
        GeometryReader { g in
            let side = width == .regular && g.size.width > g.size.height
            // The Duo's status column: a safe-area edge on one side only (no other device has one edge alone). It is on the
            // right, or on the left when the folded Duo lies on its other side.
            let (left, right) = (g.safeAreaInsets.leading, g.safeAreaInsets.trailing)
            let column = right > 20 && left < 4 ? right : 0
            // Folded, the Duo's bar stands in that column (Brayden, Dec 20), so the page runs to the bottom edge and stops at
            // the column; unfolded, the bar stands at the left as on an iPad on its side.
            let rail: BarRail? = side ? nil : column > 0 ? BarRail(trailing: true, room: Self.railRoom(right), lying: g.size.width > g.size.height)
                : left > 20 && right < 4 ? BarRail(trailing: false, room: Self.railRoom(left), lying: g.size.width > g.size.height) : nil
            // The Nexus stays under the other sections, so a switch does not rebuild its map.
            ZStack {
                page(.nexus)
                    .opacity(section == .nexus ? 1 : 0).allowsHitTesting(section == .nexus).accessibilityHidden(section != .nexus)
                if section != .nexus {
                    page(section)
                        .safeAreaInset(edge: .leading, spacing: 0) {
                            if side { Color.clear.frame(width: barW + StySize.space3).allowsHitTesting(false) }
                        }
                        .safeAreaInset(edge: .bottom, spacing: 0) {
                            if !side && rail == nil { Color.clear.frame(height: keyboard.height > 0 ? 0 : barH + max(g.safeAreaInsets.bottom - 14, 10)).allowsHitTesting(false) } // the pill is under the keyboard while it is up
                        }
                }
            }
            // Padding and a straight edge, not a safe-area inset: rows that scroll sideways and the map would run on under the bar.
            .clipShape(BarEdge(trailing: rail?.trailing))
            .padding(.leading, rail?.trailing == false ? rail!.room : 0)
            .padding(.trailing, rail?.trailing == true ? rail!.room : 0)
            .environment(\.bottomBarDocked, true)
            .environment(\.sideBarRoom, side ? barW + StySize.space3 : 0)
            .environment(\.statusColumn, rail != nil ? 0 : column) // folded, the page stops at the column already
            // A scroll in the page pushes the bar down to one icon (native iOS 26); while recording or with a card merged
            // in, the bar stays open.
            .environment(\.onScrollMinimize) { want in
                let locked = docked != nil || rec.starting || (rec.note != nil && !rec.expanded)
                let next = locked ? false : want
                if next != barMinimized { withAnimation(styMotion(.spring(duration: 0.34, bounce: 0.16))) { barMinimized = next } }
            }
            .onPreferenceChange(BottomDockKey.self) { item in
                // A card docking in or folding away is one animated change, so the pill grows around the card as it slides
                // in and shuts around its leaving — the same morph as the recording strip. The card's inner changes (the
                // Audire player's ticking id) are set as they come, without an animation.
                if (item?.slot ?? "") == (docked?.slot ?? "") {
                    docked = item
                } else {
                    withAnimation(item == nil ? RecordingDock.fold(StyA11y.calm) : RecordingDock.morph(StyA11y.calm)) { docked = item }
                }
            }
            .frame(maxWidth: .infinity, maxHeight: .infinity)
            // The bar floats low over the page in portrait and along the left in landscape, integrating recording and docked cards.
            // A tap anywhere on the page closes a section's grown menu (the menu itself is inside the pill).
            .overlay {
                if heldSection != nil {
                    Color.clear.contentShape(Rectangle())
                        .onTapGesture { withAnimation(styMotion(.snappy(duration: 0.2))) { heldSection = nil } }
                        .accessibilityHidden(true)
                }
            }
            .overlay(alignment: .leading) {
                if side {
                    sectionBar(vertical: true)
                        // Its real width as it grows: the first measure lands at once, later ones glide, so the page's
                        // content moves with the glass instead of jumping ahead of it.
                        .onGeometryChange(for: CGFloat.self) { $0.size.width } action: { w in
                            guard barMeasured else { barW = w; barMeasured = true; return }
                            withAnimation(w < barW ? RecordingDock.fold(StyA11y.calm) : RecordingDock.morph(StyA11y.calm)) { barW = w }
                        }
                        .padding(.leading, StySize.space3)
                }
            }
            .overlay(alignment: rail?.trailing == false ? .topLeading : .topTrailing) {
                if let rail {
                    sectionBar(vertical: true, rail: rail)
                        .padding(rail.trailing ? .trailing : .leading, (rail.room - 52) / 2) // centred in the column; a docked card grows over the page
                        .ignoresSafeArea(.container, edges: .top)
                }
            }
            .overlay {
                if !side && rail == nil {
                    // The pill stays where it is when the keyboard comes up (it ignores the keyboard's room); only a card
                    // docked in it, which may hold the field being typed in, rises to sit just above the keyboard.
                    let home = keyboard.height > 0 ? KeyboardWatch.homeInset : g.safeAreaInsets.bottom
                    let lift = docked != nil ? max(0, keyboard.height - home) : 0
                    VStack(spacing: 0) {
                        Spacer(minLength: 0)
                        sectionBar(vertical: false)
                            .onGeometryChange(for: CGFloat.self) { $0.size.height } action: { h in
                                // Floor at the resting bar height so scroll-minimizing never shrinks the bottom
                                // safe-area inset and pushes a ScrollView sitting at the bottom back up.
                                let next = max(h, 64)
                                guard barMeasured else { barH = next; barMeasured = true; return }
                                guard next != barH else { return }
                                withAnimation(next < barH ? RecordingDock.fold(StyA11y.calm) : RecordingDock.morph(StyA11y.calm)) { barH = next }
                            }
                            .padding(.bottom, max(home - 14, 10) + lift)
                    }
                    .frame(maxWidth: .infinity, maxHeight: .infinity, alignment: .bottom)
                    .ignoresSafeArea(.keyboard, edges: .bottom)
                }
            }
            .ignoresSafeArea(.container, edges: column > 0 ? [.bottom, .trailing] : rail != nil ? [.bottom, .leading] : .bottom)
        }
        .background(Sty.bg.ignoresSafeArea())
        // View All Notes and Restart App (the milestone and crash pages): every note closed, back at the top of the Tabularium.
        .onChange(of: artCards.goHome) { goHome() }
        .onChange(of: section) { withAnimation(RecordingDock.morph(StyA11y.calm)) { barMinimized = false; heldSection = nil } }
        .onChange(of: docked?.slot) { withAnimation(RecordingDock.morph(StyA11y.calm)) { barMinimized = false } }
        .onChange(of: rec.problem) { _, p in if let p { model.notice = p; rec.problem = nil } } // here, so it shows over an open note too
        .onChange(of: rec.note != nil || rec.starting) { withAnimation(RecordingDock.morph(StyA11y.calm)) { barMinimized = false } }
    }

    /// How much room the folded Duo's bar takes at the side: the column, or the bar's own width if that is wider.
    static func railRoom(_ column: CGFloat) -> CGFloat { max(column, 52 + StySize.space2 * 2) }

    /// The bar, its hold-down menus asking the section for what they name. `RecordingDock.glassID` in `recordingSpace`
    /// lets the recording bar grow out of the pill into RecordingFullView.
    private func sectionBar(vertical: Bool, rail: BarRail? = nil) -> some View {
        let here: Folder? = model.lib.map { lib in model.ui.openFolder.flatMap { lib.contains($0) ? $0 : nil } ?? lib.root }
        return SectionBar(selection: $section, vertical: vertical,
                          compact: width == .compact,
                          rail: rail,
                          recordingSpace: recordingSpace,
                          docked: docked,
                          trashEmpty: (model.lib?.trash ?? []).isEmpty,
                          minimized: barMinimized && !vertical, // standing, it is only icons already: a scroll leaves it alone
                          held: $heldSection,
                          onExpand: { withAnimation(styMotion(.spring(duration: 0.34, bounce: 0.16))) { barMinimized = false } },
                          onNewMarkdown: {
                              guard let here else { return }
                              section = .tabularium
                              model.request = .newMarkdown(here)
                          },
                          onNewInk: {
                              guard let here else { return }
                              section = .tabularium
                              model.request = .newFile(here)
                          },
                          onNewPath: { section = .nexus; newPathRequest = true },
                          onStartRecording: {
                              rec.showStarting() // the hold-down's Start recording answers at once, while the core is asked
                              Task {
                                  var seen = AudireRecorder.noticeSeen
                                  if !seen { seen = Audire.noticeSeen((try? await core.callSlow { try $0.speechJSON() }) ?? "") }
                                  if seen { await rec.start(core, into: nil) } else { rec.cancelStarting(); audireNotice = true }
                              }
                          },
                          onClearTrash: { section = .trash; emptyTrashRequest = true })
    }

    @ViewBuilder private func page(_ s: AppSection) -> some View {
        switch s {
        case .tabularium: LibraryView().id(tour.active ? "tour-tab" : "live-tab")
        case .trash: TrashView(emptyTrash: $emptyTrashRequest) { AppSettingsStore.shared.open(.trash); section = .settings }.id(tour.active ? "tour-trash" : "live-trash")
        case .settings: SettingsView()
        case .nexus: NexusView(visible: s == section, newPath: $newPathRequest, onSettings: { AppSettingsStore.shared.open($0); section = .settings })
        case .audire: AudireView().id(tour.active ? "tour-audire" : "live-audire")
        }
    }

    /// What shows over the sections: the conflict screen, the Markdown editor, or the open note.
    @ViewBuilder private var cover: some View {
        if let p = mini.practice {
            switch p {
            case .markdown(let url): MarkdownEditorView(file: url, root: url.deletingLastPathComponent()) { mini.end() }
            case .ink(let l, let f): NoteScreen(file: f).environmentObject(l)
            }
        } else if let f = model.editingCover {
            CoverEditor(note: f).id(ObjectIdentifier(f))
        } else if let f = model.settling {
            ClashView(note: f) { model.settling = nil }
        } else if let f = model.markdown, let url = Self.markdownFile(f), let root = model.root {
            // .id: a file opened from the folder panel replaces this one, so the editor starts again on it.
            MarkdownEditorView(file: url, root: root, noteId: openNoteId, core: core, onSaved: { core.rescan() }, onFolders: { withAnimation(styMotion(.spring(duration: 0.3))) { model.panelShown = true } },
                               onRename: { renamingMarkdown = f.name },
                               onRecPause: { rec.pause(!rec.paused) },
                               onRecStop: { withAnimation(RecordingDock.morph(StyA11y.calm)) { rec.stop(core) } },
                               onRecAttach: { if let id = openNoteId { rec.attach(to: id, core); model.notice = "Recording attached to this note" } },
                               onClose: { model.markdown = nil; model.nameFromTitle(f, url); model.changed() })
                .id(url)
                .alert("Rename note", isPresented: Binding(get: { renamingMarkdown != nil }, set: { if !$0 { renamingMarkdown = nil } })) {
                    TextField("Name", text: Binding(get: { renamingMarkdown ?? "" }, set: { renamingMarkdown = $0 }))
                    Button("Cancel", role: .cancel) { renamingMarkdown = nil }
                    Button("Rename") {
                        let n = renamingMarkdown ?? ""; renamingMarkdown = nil
                        if !n.trimmingCharacters(in: .whitespaces).isEmpty && n != f.name { model.renameNote(f, n) }
                    }
                }
        } else if let f = model.open {
            NoteScreen(file: f).id(ObjectIdentifier(f))
        } else {
            Color.clear.onAppear { closeAll() } // a Markdown file with nothing on disk yet
        }
    }

    /// The folder panel, sliding in from the left over the Tabularium or the open note. Going to a folder leaves the
    /// note for the Tabularium; opening a file leaves the note that was open first.
    @ViewBuilder private func panel(inNote: Bool) -> some View {
        let here = inNote == (model.open != nil || model.markdown != nil || model.settling != nil)
        // The Tabularium carries its folders itself, as a drawer (FolderDrawer); this is the one over an open note.
        let shown = model.panelShown && here && inNote
        if here && inNote && model.markdown != nil && model.editingCover == nil && model.settling == nil {
            // Over a Markdown note, the same drawer and tab as the Tabularium's (Brayden, Dec 19).
            FolderDrawer(inNote: true, onFolder: { f in
                closeAll()
                section = .tabularium
                model.ui.openFolder = f
                model.changed()
            }, onFile: { f in
                guard f !== model.open && f !== model.markdown else { return }
                closeAll()
                model.show(f)
            })
        } else {
        ZStack {
            if shown { folderPanel(inNote: inNote).transition(.move(edge: .leading)).zIndex(0) }
            // The arrow stays put over the sliding panel and turns the moment it is tapped (PanelArrow), uncovering the
            // closed arrow on the same spot once the panel has slid away.
            if here && inNote { PanelArrow(inNote: inNote, open: shown).zIndex(1) }
        }
        }
    }

    private func folderPanel(inNote: Bool) -> some View {
        FolderPanel(inNote: inNote, onFolder: { f in
            closeAll()
            section = .tabularium
            model.ui.openFolder = f
            model.changed()
        }, onFile: { f in
            guard f !== model.open && f !== model.markdown else { return }
            closeAll()
            model.show(f)
        })
    }

    /// CI's dark mode pictures (-styliDark YES): the app's windows in dark mode, whatever the simulator is set to.
    private func darkForShots() {
        for case let scene as UIWindowScene in UIApplication.shared.connectedScenes {
            for window in scene.windows { window.overrideUserInterfaceStyle = .dark }
        }
    }

    /// CI's picture of the Markdown editor (-styliMarkdown YES). The editor opens on a real file, so this makes one in the
    /// simulator's own notes folder if it has none.
    private func markdownForShots() {
        guard let lib = model.lib else { return }
        var made: NoteFile? = lib.root.files.first(where: { $0.kind == .markdown })
        if made == nil { _ = model.attempt("make the file") { made = try lib.addFile(lib.root, "Shopping list", .markdown) } }
        if let f = made { model.show(f) }
    }

    /// CI's card pictures (-styliCard 113, 1000, crash, review or update): that card, over the app, as it comes up.
    private func cardForShots() {
        switch UserDefaults.standard.string(forKey: "styliCard") {
        case "113": ArtCards.shared.preview(.milestone113)
        case "1000": ArtCards.shared.preview(.milestone1000)
        case "crash": ArtCards.shared.preview(.crash)
        case "review": ReviewCard.shared.preview()
        case "update": UpdateChecker.shared.preview()
        case "emptytrash": EmptyCards.shared.preview(.trash)
        case "emptyaudire": EmptyCards.shared.preview(.audire)
        case "emptynexus": EmptyCards.shared.preview(.nexus)
        default: break
        }
    }

    private func countNotes() {
        guard let root = model.lib?.root else { return }
        ArtCards.shared.count(root.allFiles().count)
    }

    private func goHome() {
        closeAll()
        model.ui.openFolder = nil
        section = .tabularium
        model.changed()
    }

    private func closeAll() {
        let hadNote = model.open != nil || model.markdown != nil
        model.editingCover = nil
        model.settling = nil
        model.markdown = nil
        model.closeNote()
        if hadNote { ReviewPrompt.recordMoment() }
    }

    /// The .md file of a Markdown note: its place on disk, or the Markdown file inside it when that is a folder.
    private static func markdownFile(_ f: NoteFile) -> URL? {
        guard let d = LibraryModel.disk(f) else { return nil }
        var dir: ObjCBool = false
        guard FileManager.default.fileExists(atPath: d.path, isDirectory: &dir) else { return nil }
        if !dir.boolValue { return d }
        let inside = (try? FileManager.default.contentsOfDirectory(at: d, includingPropertiesForKeys: nil)) ?? []
        return inside.sorted { $0.lastPathComponent < $1.lastPathComponent }.first(where: Vault.isMd)
    }

    /// A file's path inside the notes folder, as the core names it: a note's session id is that path.
    private static func relPath(_ f: NoteFile, root: URL?) -> String? {
        guard let d = LibraryModel.disk(f)?.standardizedFileURL.resolvingSymlinksInPath(),
              let r = root?.standardizedFileURL.resolvingSymlinksInPath() else { return nil }
        let file = d.path, base = r.path
        guard file.hasPrefix(base + "/") else { return nil }
        return String(file.dropFirst(base.count + 1))
    }
}

/// A short message at the top of the screen, with an optional Undo button; swipe up to dismiss, or it clears after 8 seconds.
private struct Toast: View {
    let text: String?
    var undo: (() -> Void)? = nil
    let onGone: () -> Void
    @State private var dragY: CGFloat = 0

    var body: some View {
        if let text {
            HStack(spacing: StySize.space3) {
                Text(text).font(StyType.ui).foregroundStyle(Sty.ink).multilineTextAlignment(.leading)
                if let undo { Button("Undo") { onGone(); undo() }.buttonStyle(StyTextButtonStyle()) }
            }
                .padding(.horizontal, StySize.space4).padding(.vertical, StySize.space3)
                .stySurface(in: StyShape.md, depth: .card)
                .padding(.top, StySize.space2).padding(.horizontal, StySize.space4).frame(maxWidth: 560)
                .offset(y: min(dragY, 0))
                .gesture(
                    DragGesture(minimumDistance: 6)
                        .onChanged { v in if v.translation.height < 0 { dragY = v.translation.height } }
                        .onEnded { v in
                            if v.translation.height < -24 || v.predictedEndTranslation.height < -60 {
                                dragY = 0; onGone()
                            } else {
                                withAnimation(styMotion(.spring(duration: 0.25))) { dragY = 0 }
                            }
                        }
                )
                .transition(.move(edge: .top).combined(with: .opacity))
                .task(id: text) { dragY = 0; try? await Task.sleep(for: .seconds(8)); onGone() }
                .accessibilityAddTraits(.isStaticText)
                .onAppear { UIAccessibility.post(notification: .announcement, argument: text) }
        }
    }
}

/// Where the folded iPhone Duo's bar stands (Brayden, Dec 20, as Instagram does it): in the column the system keeps for the
/// clock and the camera. Upright it is at the bottom of the column, well under the clock and the status icons. Lying down
/// the column shows no clock, but the camera sits at one end of it: at the bottom on the right, at the top on the left.
/// shortcut: the system doesn't say where the clock and the camera are, so measure again if Apple moves them.
private struct BarRail {
    let trailing: Bool, room: CGFloat, lying: Bool
    private static let edge: CGFloat = 34, camera: CGFloat = 80, clock: CGFloat = 196
    var top: CGFloat { !lying ? Self.clock : trailing ? Self.edge : Self.camera }
    var bottom: CGFloat { lying && trailing ? Self.camera : Self.edge }
}

/// Cuts the page off at the folded Duo's bar and nowhere else: shadows and what runs under the safe areas stay whole.
private struct BarEdge: SwiftUI.Shape {
    let trailing: Bool? // the bar's side, nil without one
    func path(in r: CGRect) -> Path {
        let far: CGFloat = 2000, left = trailing == false ? r.minX : r.minX - far, right = trailing == true ? r.maxX : r.maxX + far
        return Path(CGRect(x: left, y: r.minY - far, width: right - left, height: r.height + 2 * far))
    }
}

/// The iPad's section bar, styled as the iPhone's tab bar: a capsule of liquid glass tinted with the surface colour (so its
/// icons read over any page), floating over it, each section an icon over its name, spread evenly along the bar, the chosen
/// one in honey behind a lens that slides between the tabs. `vertical` stands it at the left (landscape). Flat along the
/// bottom, it grows the recording bar out of its own pill, and a scroll in the page shrinks it to its icons (every one
/// of them: never a single icon), so the person can still navigate. A hold-down on a section offers what it makes.
private struct SectionBar: View {
    @Binding var selection: AppSection
    let vertical: Bool
    var compact = false
    var rail: BarRail? = nil // the folded iPhone Duo's bar, nil everywhere else
    var recordingSpace: Namespace.ID
    @ObservedObject private var keyboard = KeyboardWatch.shared
    var docked: BottomDockItem? = nil
    var trashEmpty = false
    var minimized = false
    @Binding var held: AppSection? // the section whose hold card is open; the shell owns it (the scrim lives there)
    var onExpand: () -> Void = {}
    var onNewMarkdown: () -> Void = {}
    var onNewInk: () -> Void = {}
    var onNewPath: () -> Void = {}
    var onStartRecording: () -> Void = {}
    var onClearTrash: () -> Void = {}
    @EnvironmentObject private var core: CoreBridge
    @ObservedObject private var rec = AudireRecorder.shared
    @Namespace private var tabSpace // the honey lens slides from the tab just left to the one just tapped
    @State private var rowWidth: CGFloat = 0
    @State private var colHeight: CGFloat = 0
    @State private var swallowed = false // the release of the hold that opened a section's menu is not a tap
    @State private var shownHeld: AppSection? // what the pill shows: latched, so it fades out before the glass resizes
    @State private var shownDocked: BottomDockItem?
    @State private var shownRecording = false
    @State private var upperOpacity: Double = 1 // the bottom bar's upper content, faded out before it is dropped
    @State private var sideOpacity: Double = 1 // the standing bar's side content, the same
    @State private var collapse: Task<Void, Never>? // the pending fold, cancelled if something opens again

    var body: some View {
        glassShell
            .onAppear { syncShown() }
            .onChange(of: held) { syncShown() }
            .onChange(of: docked?.slot) { syncShown() }
            .onChange(of: docked?.id) {
                // Live inner updates (e.g. Audire player ticking) refresh the latched card in place without re-animating.
                if let d = docked, d.slot == shownDocked?.slot { shownDocked = d }
            }
            .onChange(of: recordingLive) { syncShown() }
    }

    /// While the recorder is up (and not grown into RecordingFullView) the bar holds it.
    private var recordingLive: Bool { (rec.note != nil || rec.starting) && !rec.expanded }

    /// What the pill holds (a hold's menu, a docked card, the recording strip) grows in as it opens and folds away in two
    /// steps: it fades out where it stands, and only once it is invisible does the glass resize around it, so nothing ever
    /// slides behind the tabs. The fold waits in a task, so reopening cancels it and nothing flickers.
    private func syncShown() {
        collapse?.cancel()
        if held != nil || docked != nil || recordingLive {
            withAnimation(RecordingDock.morph(StyA11y.calm)) {
                shownHeld = held
                shownDocked = docked
                shownRecording = recordingLive
                upperOpacity = 1
                sideOpacity = 1
            }
        } else {
            withAnimation(styMotion(.easeOut(duration: 0.1))) { upperOpacity = 0; sideOpacity = 0 }
            collapse = Task { @MainActor in
                try? await Task.sleep(for: .milliseconds(110))
                guard !Task.isCancelled else { return }
                withAnimation(RecordingDock.fold(StyA11y.calm)) {
                    shownHeld = nil
                    shownDocked = nil
                    shownRecording = false
                    upperOpacity = 1
                    sideOpacity = 1
                }
            }
        }
    }

    /// One glass surface for the bar in whichever state it is in: the whole pill, or the same pill shrunk to its icons.
    /// Minimizing is one view changing size, not two swapping, so the icons stay put inside the glass. No
    /// GlassEffectContainer: it let the surfaces merge and refract each other's icons; one surface renders clean.
    /// A hold grows the same pill into the held section's menu (never a card floating off the bar).
    @ViewBuilder private var glassShell: some View {
        Group {
            if vertical { verticalBar } else { horizontalBar }
        }
        .animation(RecordingDock.morph(StyA11y.calm), value: minimized)
    }

    /// The bar standing at the left (iPad landscape): a Liquid Glass pill that integrates recording and docked cards.
    /// It is always only the icons, one width: it never shrinks or grows sideways. While recording it grows upward
    /// (the strip sits over the tabs, as the bottom bar grows up in portrait); a held section's menu grows upward
    /// too, a column over the icons; a docked card or sheet still opens beside it, widening the glass.
    @ViewBuilder private var verticalBar: some View {
        let expanded = shownRecording || shownDocked != nil || shownHeld != nil
        let shape = RoundedRectangle(cornerRadius: expanded ? 28 : 26, style: .continuous)
        let heavyTint = shownDocked?.tinted == true
        let barBg = ZStack {
            // The app's own paper, not floating glass: cream with the card edge and a soft lift, so it matches the pages.
            shape.fill(Sty.surface).overlay { shape.strokeBorder(Sty.border, lineWidth: 1) }
                .shadow(color: Color.black.opacity(0.10), radius: 12, y: 4)
            shape.fill(Sty.raise.opacity(0.6)).overlay { shape.strokeBorder(Sty.edge, lineWidth: 1) }
                .opacity(heavyTint ? 1 : 0) // a merged card deepens the glass, it does not replace it; the deepening crossfades
        }
        HStack(spacing: 0) {
            // On the right (the folded Duo) a docked card opens to the bar's left, onto the page, not off the screen.
            if rail?.trailing == true, let card = shownDocked {
                HStack(spacing: 0) {
                    card.build().frame(maxWidth: 340)
                    Rectangle().fill(Sty.edge).frame(width: 1).padding(.vertical, StySize.space3)
                }
                .opacity(sideOpacity)
                .transition(.asymmetric(insertion: .opacity, removal: .identity))
            }
            VStack(alignment: .leading, spacing: 0) {
                // What the bar holds over the tabs, latched: a closing menu or strip fades where it stands, and only then
                // does the glass shrink around the tabs.
                VStack(alignment: .leading, spacing: 0) {
                    if let s = shownHeld {
                        menuColumn(s)
                        Rectangle().fill(Sty.edge).frame(height: 1).padding(.horizontal, StySize.space3)
                    }
                    if shownRecording {
                        RecordingDockVerticalContent().transition(.asymmetric(insertion: .opacity, removal: .identity))
                        Rectangle().fill(Sty.edge).frame(height: 1).padding(.horizontal, StySize.space2)
                    }
                }
                .opacity(sideOpacity)
                VStack(spacing: StySize.space1) { ForEach(AppSection.allCases) { s in item(s) } }
                    .frame(width: 44).frame(maxHeight: rail == nil ? 560 : 340).padding(StySize.space1) // on the folded Duo a short rail, as Instagram's
                    .background {
                        GeometryReader { g in
                            Color.clear
                                .onAppear { colHeight = g.size.height }
                                .onChange(of: g.size.height) { _, h in colHeight = h }
                        }
                    }
                    .simultaneousGesture(
                        DragGesture(minimumDistance: 10)
                            .onChanged { v in
                                guard abs(v.translation.height) > abs(v.translation.width), colHeight > 0 else { return }
                                let count = AppSection.allCases.count
                                let slot = colHeight / CGFloat(count)
                                let next = AppSection.allCases[min(max(Int(v.location.y / slot), 0), count - 1)]
                                guard next != selection else { return }
                                UISelectionFeedbackGenerator().selectionChanged()
                                withAnimation(styMotion(.spring(duration: 0.32, bounce: 0.18))) { selection = next }
                            }
                    )
            }
            if rail?.trailing != true, let card = shownDocked {
                HStack(spacing: 0) {
                    Rectangle().fill(Sty.edge).frame(width: 1).padding(.vertical, StySize.space3)
                    card.build().frame(maxWidth: 340)
                }
                .opacity(sideOpacity)
                .transition(.asymmetric(insertion: .opacity, removal: .identity))
            }
        }
            .clipShape(shape)
            .background { barBg.matchedGeometryEffect(id: RecordingDock.glassID, in: recordingSpace, isSource: recordingLive) }
            .animation(expanded ? RecordingDock.morph(StyA11y.calm) : RecordingDock.fold(StyA11y.calm), value: expanded)
            .animation(RecordingDock.morph(StyA11y.calm), value: shownDocked?.slot)
            .animation(RecordingDock.morph(StyA11y.calm), value: heavyTint)
            .padding(.top, rail?.top ?? StySize.space6).padding(.bottom, rail?.bottom ?? StySize.space6)
            .frame(maxHeight: .infinity, alignment: rail?.lying == false ? .bottom : .center)
    }

    @ViewBuilder private var horizontalBar: some View {
        let expanded = shownRecording || shownDocked != nil || shownHeld != nil
        let shape = RoundedRectangle(cornerRadius: expanded ? 28 : 24, style: .continuous)
        // Liquid Glass always, tinted with the surface colour so its icons read over any page. A merged card deepens the
        // tint, it does not replace the glass with an opaque surface.
        let heavyTint = shownDocked?.tinted == true
        let barBg = ZStack {
            // The app's own paper, not floating glass: cream with the card edge and a soft lift, so it matches the pages.
            shape.fill(Sty.surface).overlay { shape.strokeBorder(Sty.border, lineWidth: 1) }
                .shadow(color: Color.black.opacity(0.10), radius: 12, y: 4)
            shape.fill(Sty.raise.opacity(0.6)).overlay { shape.strokeBorder(Sty.edge, lineWidth: 1) }
                .opacity(heavyTint ? 1 : 0) // a merged card deepens the glass, it does not replace it; the deepening crossfades
        }
        // Pushed down by a scroll, the same bar shrinks: the names go and the pill closes around the icons, which stay
        // put (one view either way, so nothing swaps and the icons never float out of the glass).
        VStack(spacing: 0) {
            // What grows above the tabs, latched: a closing menu, card or strip fades where it stands, and only then does
            // the glass close around the tabs, so nothing ever slides behind them.
            VStack(spacing: 0) {
                // A held section grows the pill upward: its making in a row over the tabs, one glass, nothing floating off.
                if let s = shownHeld {
                    HStack(spacing: StySize.space2) { menu(s) { withAnimation(RecordingDock.morph(StyA11y.calm)) { held = nil } } }
                        .padding(StySize.space2)
                        .fixedSize(horizontal: false, vertical: true)
                        .buttonStyle(.plain)
                        .transition(.asymmetric(insertion: .opacity, removal: .identity))
                    Rectangle().fill(Sty.edge).frame(height: 1).padding(.horizontal, StySize.space3)
                }
                // Any bottom card, sheet or player from the active section merges into the pill above the tabs.
                if let card = shownDocked {
                    card.build().transition(.asymmetric(insertion: .opacity, removal: .identity))
                    Rectangle().fill(Sty.edge).frame(height: 1).padding(.horizontal, StySize.space3)
                }
                // While recording the bar grows upward: the recording bar sits on top of the sections, one surface.
                if shownRecording {
                    RecordingDockContent().transition(.asymmetric(insertion: .opacity, removal: .identity))
                    Rectangle().fill(Sty.edge).frame(height: 1).padding(.horizontal, StySize.space3)
                }
            }
            .opacity(upperOpacity)
            // Typing in a card docked here (a path search), the tabs step aside: only the card sits over the keyboard.
            let typing = keyboard.height > 0 && shownDocked != nil
            HStack(spacing: StySize.space1) { ForEach(AppSection.allCases) { s in item(s) } }
                .frame(height: typing ? 0 : minimized ? (compact ? 44 : 48) : 56).padding(typing ? 0 : StySize.space1)
                .opacity(typing ? 0 : 1).clipped()
                .accessibilityHidden(typing)
                .background {
                    GeometryReader { g in
                        Color.clear
                            .onAppear { rowWidth = g.size.width }
                            .onChange(of: g.size.width) { _, w in rowWidth = w }
                    }
                }
                .simultaneousGesture(
                    DragGesture(minimumDistance: 10)
                        .onChanged { v in
                            guard abs(v.translation.width) > abs(v.translation.height), rowWidth > 0 else { return }
                            let count = AppSection.allCases.count
                            let slot = rowWidth / CGFloat(count)
                            let next = AppSection.allCases[min(max(Int(v.location.x / slot), 0), count - 1)]
                            guard next != selection else { return }
                            UISelectionFeedbackGenerator().selectionChanged()
                            withAnimation(styMotion(.spring(duration: 0.32, bounce: 0.18))) { selection = next }
                        }
                )
        }
        // Never wider than 440, so on a phone on its side it stays the size it is upright and a docked card grows it upward,
        // not across the screen (Brayden, Dec 21). An upright phone is narrower than that, so it still spans the width there.
        .frame(maxWidth: minimized ? (compact ? nil : 360) : 440)
        .clipShape(shape)
        .background { barBg.matchedGeometryEffect(id: RecordingDock.glassID, in: recordingSpace, isSource: recordingLive) }
        .animation(expanded ? RecordingDock.morph(StyA11y.calm) : RecordingDock.fold(StyA11y.calm), value: expanded)
        .animation(RecordingDock.morph(StyA11y.calm), value: shownDocked?.slot)
        .animation(RecordingDock.morph(StyA11y.calm), value: heavyTint)
        .padding(.horizontal, compact ? StySize.space3 : StySize.space6)
        .frame(maxWidth: .infinity)
    }

    @ViewBuilder private func item(_ s: AppSection) -> some View {
        let on = s == selection
        let tap: () -> Void = {
            if swallowed { swallowed = false; return } // the release of the hold that opened a menu is not a tap
            if held == s { withAnimation(styMotion(.snappy(duration: 0.2))) { held = nil }; return } // the tab whose menu is open closes it
            if minimized && on {
                onExpand() // the pill is down to its icons: tapping the section in use brings the bar back
            } else {
                if !on { UISelectionFeedbackGenerator().selectionChanged() } // a light tick on switching section
                withAnimation(styMotion(.spring(duration: 0.32, bounce: 0.18))) { selection = s }
            }
        }
        let label = VStack(spacing: 2) {
            if s == .audire {
                StyIcon(ic: .audire, color: on ? Sty.honeyText : Sty.ink, size: 22)
            } else {
                Image(systemName: s.icon).font(.system(size: 20, weight: on ? .semibold : .regular))
            }
            // The standing bar is always only icons; along the bottom the name goes when the pill is open.
            let bare = minimized || vertical
            Text(s.title).font(.system(size: 10, weight: .medium)).lineLimit(1).minimumScaleFactor(0.7)
                .frame(height: bare ? 0 : 14, alignment: .top)
                .opacity(bare ? 0 : 1)
                .accessibilityHidden(bare) // the button itself says the section
        }
        .foregroundStyle(on ? Sty.honeyText : Sty.ink)
        .frame(minWidth: minimized ? (compact ? StySize.touch : 64) : nil)
        .frame(maxWidth: (minimized && compact) ? nil : .infinity, maxHeight: .infinity)
        // The honey lens is one capsule sliding between the tabs, not a new one fading in under each tap.
        .background { if on { RoundedRectangle(cornerRadius: 16, style: .continuous).fill(Sty.honeyTint).overlay { RoundedRectangle(cornerRadius: 16, style: .continuous).strokeBorder(Sty.honey.opacity(0.35), lineWidth: 1) }.matchedGeometryEffect(id: "tabLens", in: tabSpace) } }
        .contentShape(Capsule())
        Group {
            if s == .settings {
                Button(action: tap) { label } // Settings makes nothing: nothing to offer
            } else {
                // A hold grows the pill into the section's menu with a haptic; the tab itself never moves, and the
                // release that ends the hold is swallowed — it opens the menu, it does not switch section.
                Button(action: tap) { label }
                    .simultaneousGesture(
                        LongPressGesture(minimumDuration: 0.35).onEnded { _ in
                            UIImpactFeedbackGenerator(style: .light).impactOccurred()
                            swallowed = true
                            withAnimation(styMotion(.snappy(duration: 0.2))) { held = s }
                        }
                    )
                    .accessibilityAction(named: "More") { withAnimation(styMotion(.snappy(duration: 0.2))) { held = s } }
            }
        }
        .buttonStyle(.plain)
        .accessibilityLabel(s.title)
        .accessibilityAddTraits(on ? .isSelected : [])
        .tourTarget("bar.\(s.rawValue)") // the tour asks for a tap here
    }

    /// What a hold-down on a section offers: the section's own making, so it need not be open first. [after] closes
    /// the menu, once the chosen thing has been asked for.
    @ViewBuilder private func menu(_ s: AppSection, after: @escaping () -> Void = {}) -> some View {
        switch s {
        case .tabularium:
            Button { onNewMarkdown(); after() } label: { row("New Markdown", "doc.text") }
            Button { onNewInk(); after() } label: { row("New ink note", "pencil.tip") }
        case .nexus:
            Button { onNewPath(); after() } label: { row("New path", "point.topleft.down.to.point.bottomright.curvepath") }
        case .audire:
            if rec.note == nil && !rec.starting {
                Button {
                    withAnimation(RecordingDock.morph(StyA11y.calm)) {
                        onStartRecording()
                        held = nil
                    }
                } label: { row("Start recording", ic: .audire) }
            } else if rec.note != nil {
                Button { rec.pause(!rec.paused); after() } label: { row(rec.paused ? "Resume" : "Pause", rec.paused ? "play.fill" : "pause.fill") }
                Button { withAnimation(RecordingDock.morph(StyA11y.calm)) { rec.stop(core) }; after() } label: { row("Stop recording", "stop.fill") }
            }
        case .trash:
            Button(role: .destructive) { onClearTrash(); after() } label: { row("Clear trash", "trash", destructive: true) }.disabled(trashEmpty)
        case .settings:
            EmptyView()
        }
    }

    /// One action button in a grown hold-menu: concentric with the outer 28 pt pill (28 - 8 = 20 pt corner radius).
    private func row(_ text: String, _ symbol: String? = nil, ic: Ic? = nil, destructive: Bool = false) -> some View {
        let shape = RoundedRectangle(cornerRadius: 20, style: .continuous)
        let fg = destructive ? Sty.danger : Sty.ink
        return HStack(spacing: StySize.space2) {
            if let ic { StyIcon(ic: ic, color: fg, size: 18) }
            else if let symbol { Image(systemName: symbol) }
            Text(text)
        }
            .font(StyType.ui)
            .lineLimit(1)
            .minimumScaleFactor(0.82)
            .foregroundStyle(fg)
            .frame(maxWidth: .infinity, minHeight: 40)
            .padding(.horizontal, StySize.space3)
            .background(destructive ? Sty.danger.opacity(0.12) : Sty.raise.opacity(0.85), in: shape)
            .overlay { shape.strokeBorder(destructive ? Sty.danger.opacity(0.35) : Sty.border, lineWidth: 1) }
            .contentShape(shape)
    }

    /// The held section's menu grown out of the standing pill: the same action buttons as a column over the icons.
    private func menuColumn(_ s: AppSection) -> some View {
        VStack(alignment: .leading, spacing: StySize.space2) {
            menu(s) { withAnimation(styMotion(.snappy(duration: 0.2))) { held = nil } }
        }
        .padding(StySize.space2)
        .frame(width: 220, alignment: .leading)
        .buttonStyle(.plain)
        .transition(.asymmetric(insertion: .opacity, removal: .identity)) // the pill fades it out before it goes
    }
}

/// Recording while a note or the Markdown editor is open: a mic in glass at the top right, out of the way of the editors'
/// own bars (the old bottom pill covered them). Collapsed it is only the mic — red while it hears, muted when paused —
/// with no live words; open, it adds the clock, pause and stop, and the last words heard. The clock grows the recording
/// full screen (RecordingFullView, as a tap on the bar's strip does).
private struct RecordingMic: View {
    /// The note open over the sections, if any: the recording can be attached to it (answer: [onAttach]).
    var currentNoteId: String? = nil
    var onAttach: () -> Void = {}
    @State private var open = false
    @State private var cardOffset: CGSize = .zero
    @State private var dragDelta: CGSize = .zero
    @State private var liveHeight: CGFloat = 54
    @State private var resizeStart: CGFloat? = nil
    @State private var resized = false
    @EnvironmentObject private var core: CoreBridge
    @ObservedObject private var rec = AudireRecorder.shared

    var body: some View {
        if (rec.note != nil || rec.starting) && !rec.expanded {
            let iconColor = rec.note != nil ? (rec.paused ? Sty.inkMuted : Color.red) : Sty.inkMuted
            VStack(alignment: .trailing, spacing: StySize.space2) {
                Button {
                    withAnimation(styMotion(.snappy(duration: 0.2))) { open.toggle() }
                } label: {
                    StyIcon(ic: .audire, color: iconColor, size: 20)
                        .frame(width: 40, height: 40)
                        .contentShape(StyShape.md)
                }
                .buttonStyle(.plain)
                .stySoft(in: StyShape.md, fill: Sty.raise, edge: Sty.borderStrong, sunk: false)
                .accessibilityLabel(rec.starting ? "Starting recording" : (open ? "Hide the recording controls" : "Recording: show the controls"))

                if open {
                    let canAttach = (currentNoteId.map { !$0.isEmpty } ?? false) && rec.note != nil && rec.note != currentNoteId
                    let attached = (currentNoteId.map { !$0.isEmpty } ?? false) && rec.note == currentNoteId
                    VStack(alignment: .leading, spacing: StySize.space2) {
                        if rec.starting {
                            RecordingSkeleton(kind: .popover).transition(.opacity)
                        } else {
                            // All controls in one centered horizontal row: pause, stop, attach (or clock/attached).
                            HStack(spacing: StySize.space2) {
                                Button { rec.pause(!rec.paused) } label: {
                                    Image(systemName: rec.paused ? "play.fill" : "pause.fill").font(.system(size: 14, weight: .semibold))
                                        .foregroundStyle(Sty.ink)
                                        .frame(width: 36, height: 36).background(Sty.raise.opacity(0.85), in: RoundedRectangle(cornerRadius: StySize.radiusMd, style: .continuous))
                                        .contentShape(Rectangle())
                                }
                                .buttonStyle(.plain).accessibilityLabel(rec.paused ? "Resume recording" : "Pause recording")
                                Button { withAnimation(RecordingDock.morph(StyA11y.calm)) { rec.stop(core) } } label: {
                                    Image(systemName: "stop.fill").font(.system(size: 13, weight: .semibold))
                                        .foregroundStyle(Sty.onHoney)
                                        .frame(width: 36, height: 36).background(Sty.honey, in: RoundedRectangle(cornerRadius: StySize.radiusMd, style: .continuous))
                                        .contentShape(Rectangle())
                                }
                                .buttonStyle(.plain).accessibilityLabel("Stop recording")
                                if canAttach {
                                    Button { onAttach() } label: {
                                        Text("Attach to this note").font(StyType.caption).foregroundStyle(Sty.honeyText)
                                            .lineLimit(1).minimumScaleFactor(0.8)
                                            .padding(.horizontal, StySize.space3).frame(height: 36)
                                            .background(Sty.honeyTint, in: RoundedRectangle(cornerRadius: StySize.radiusMd, style: .continuous))
                                            .overlay { RoundedRectangle(cornerRadius: StySize.radiusMd, style: .continuous).strokeBorder(Sty.honey, lineWidth: 1) }
                                    }
                                    .buttonStyle(.plain)
                                } else {
                                    HStack(spacing: 5) {
                                        Circle().fill(rec.paused ? Sty.inkMuted : Color.red).frame(width: 8, height: 8)
                                        Text(attached ? "Attached · \(Audire.clock(rec.elapsedMs))" : Audire.clock(rec.elapsedMs))
                                            .font(StyType.caption).foregroundStyle(attached ? Sty.honeyText : Sty.ink).monospacedDigit().lineLimit(1)
                                    }
                                    .contentShape(Rectangle())
                                    .onTapGesture { withAnimation(RecordingDock.morph(StyA11y.calm)) { rec.expanded = true } }
                                    .accessibilityLabel("Recording, show full screen")
                                }
                            }
                            .frame(maxWidth: .infinity, alignment: .center)
                            if !rec.liveText.isEmpty || resized {
                                ScrollView {
                                    Text(rec.liveText.isEmpty ? "Listening…" : rec.liveText)
                                        .font(StyType.caption).foregroundStyle(Sty.inkMuted)
                                        .frame(maxWidth: .infinity, alignment: .leading)
                                        .accessibilityLabel("Heard: \(rec.liveText)")
                                }
                                .frame(height: liveHeight)
                            }
                            // Bottom resize pill: pull down to show more live transcription at once.
                            Capsule().fill(Sty.borderStrong).frame(width: 36, height: 4)
                                .frame(maxWidth: .infinity).frame(height: 16).contentShape(Rectangle())
                                .gesture(
                                    DragGesture(minimumDistance: 2)
                                        .onChanged { v in
                                            let base = resizeStart ?? liveHeight
                                            if resizeStart == nil { resizeStart = liveHeight }
                                            resized = true
                                            liveHeight = min(max(base + v.translation.height, 48), 320)
                                        }
                                        .onEnded { _ in resizeStart = nil }
                                )
                                .accessibilityLabel("Resize transcription")
                        }
                    }
                    .padding(StySize.space2)
                    .frame(width: 244, alignment: .center)
                    .stySurface(in: StyShape.lg, depth: .card, border: Sty.borderStrong)
                    .offset(x: cardOffset.width + dragDelta.width, y: cardOffset.height + dragDelta.height)
                    .gesture(
                        DragGesture(minimumDistance: 6)
                            .onChanged { v in dragDelta = v.translation }
                            .onEnded { v in
                                cardOffset.width += v.translation.width
                                cardOffset.height += v.translation.height
                                dragDelta = .zero
                            }
                    )
                    .transition(.scale(scale: 0.9, anchor: .topTrailing).combined(with: .opacity))
                }
            }
        }
    }
}
