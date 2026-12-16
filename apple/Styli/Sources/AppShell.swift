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

    /// What the placeholder says until the section is built.
    var coming: String {
        switch self {
        case .tabularium: return "Soon your folders, notebooks and Markdown files will show here."
        case .nexus: return "Soon your notes will show here as a map of how they link."
        case .audire: return "Soon your recordings and their transcripts will show here."
        case .trash: return "Soon the notes you delete will wait here until you restore them or delete them for good."
        case .settings: return ""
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
    @AppStorage(StyA11y.outlinesKey) private var outlines = "" // colours are read when drawn: a change draws the screens again
    // Asked for from the section bar's hold-down menus: the Trash clears its trash, the Nexus makes a path, Audire warns.
    @State private var emptyTrashRequest = false
    @State private var newPathRequest = false
    @State private var audireNotice = false
    /// A bottom card, sheet or control bar from the active section, merged into the bottom pill.
    @State private var docked: BottomDockItem?

    var body: some View {
        shell.id(outlines)
            .overlay { panel(inNote: false) }
            .overlay { if rec.note != nil && rec.expanded { RecordingFullView(space: recordingSpace).transition(.identity) } }
            .overlay {
                TourOverlay(
                    section: section,
                    onSelectSection: { section = $0 },
                    onStartPairing: { AppSettingsStore.shared.open(.sync); section = .settings }
                )
            }
            // While a tour step shows the sample, the sections are given it in place of the notes folder.
            .environmentObject(tour.shown?.library ?? model)
            .environment(\.tourFeed, tour.shown)
            .overlay(alignment: .top) { Toast(text: model.notice, undo: model.undo) { model.notice = nil } }
            .fullScreenCover(isPresented: Binding(get: { model.open != nil || model.markdown != nil || model.settling != nil || model.editingCover != nil }, set: { if !$0 { closeAll() } })) {
                cover.overlay { panel(inNote: true) }.environmentObject(model).environmentObject(core)
                    .overlay(alignment: .top) { Toast(text: model.notice, undo: model.undo) { model.notice = nil } }
            }
            .onChange(of: folder.url, initial: true) { _, url in model.use(url) }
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
            // Offered once the notes folder is open.
            .alert("Bring notes over from another app?", isPresented: Binding(get: { offerImport && folder.url != nil }, set: { if !$0 { Storage.markImportOffered(); offerImport = false } })) {
                Button("Choose files") { Storage.markImportOffered(); offerImport = false; model.pickingNotes = true }
                Button("Not now", role: .cancel) { Storage.markImportOffered(); offerImport = false }
            } message: {
                Text("Styli can import notes from Notability (.note), Samsung Notes (.sdocx), GoodNotes (.goodnotes), Evernote (.enex), Notion (its zipped export) and PDFs, or a .zip of them. They go in the \(NoteImport.FOLDER) folder. You can do this later in Settings, under Import notes.")
            }
            // Recording from the section bar without having been told (AudireView's own notice): said once, then it records.
            .alert("Let people know you're recording", isPresented: $audireNotice) {
                Button("Record") {
                    Task {
                        _ = try? await core.call { try $0.audireNoticeSeen() }
                        await rec.start(core, into: nil)
                    }
                }
                Button("Copy a line for the chat") { UIPasteboard.general.string = Audire.chatLine; model.notice = "Copied: \(Audire.chatLine)" }
                Button("Cancel", role: .cancel) {}
            } message: {
                Text("Recording people may need their permission, and the rules differ by place: in some, everyone in the conversation has to agree. Styli keeps your recordings on your own devices.")
            }
            .onAppear {
                ReviewPrompt.noteLaunch()
                let c = core; model.onWritten = { [weak c] in c?.rescan() }
                model.coreTrash = core.trash
                if UserDefaults.standard.bool(forKey: "styliPanel") { model.panelShown = true }
                // CI's landscape screenshots of the iPad (-styliLandscape YES): the simulator has no command to turn it.
                if UserDefaults.standard.bool(forKey: "styliLandscape"), let scene = UIApplication.shared.connectedScenes.first as? UIWindowScene {
                    scene.requestGeometryUpdate(.iOS(interfaceOrientations: .landscapeRight)) { _ in }
                }
                // The screenshots of the iPad's note screen open a sample notebook; a second late, so the notes folder is open first.
                if UserDefaults.standard.bool(forKey: "styliNote") { DispatchQueue.main.asyncAfter(deadline: .now() + 1) { model.openSample() } }
                // CI App Preview recording (-styliPreview YES): starts the tour on step 1 (real UI) and auto-advances.
                if UserDefaults.standard.bool(forKey: "styliPreview") { DispatchQueue.main.asyncAfter(deadline: .now() + 0.8) { TourState.shared.start(fromIntro: false) } }
                if let root = model.lib?.root {
                    TourState.shared.maybeOffer(isEmpty: root.files.isEmpty && root.folders.isEmpty)
                }
            }
            .onChange(of: model.version) {
                if let root = model.lib?.root {
                    TourState.shared.maybeOffer(isEmpty: root.files.isEmpty && root.folders.isEmpty)
                }
            }
            .onChange(of: tour.active) { _, on in
                if on { model.ui.openFolder = nil; model.changed() }
            }
            .onChange(of: core.changes) { model.coreChanged() } // the core changed notes (a pull): look at the folder again
            .onChange(of: core.api != nil) { _, open in if open { model.coreChanged() } } // the core's trash shows once it opens
            .onChange(of: phase) { _, p in
                switch p {
                case .background: model.leave() // everything saved, so the core may sync it while the app is away
                case .active: model.back()
                default: break
                }
            }
    }

    @ViewBuilder private var shell: some View {
        // One bar on every width: the iPhone's floating glass bar, along the bottom in portrait and standing at the left in
        // landscape. The sections run under it, as under the iPhone's tab bar.
        GeometryReader { g in
            let side = width == .regular && g.size.width > g.size.height
            // The Nexus stays under the other sections, so a switch does not rebuild its map.
            ZStack {
                page(.nexus).opacity(section == .nexus ? 1 : 0).allowsHitTesting(section == .nexus).accessibilityHidden(section != .nexus)
                if section != .nexus { page(section) }
            }
            .environment(\.bottomBarDocked, !side)
            .onPreferenceChange(BottomDockKey.self) { docked = $0 }
            .frame(maxWidth: .infinity, maxHeight: .infinity)
            .safeAreaInset(edge: .leading, spacing: 0) { if side { sectionBar(vertical: true) } }
            .safeAreaInset(edge: .bottom, spacing: 0) {
                if side { RecordingDock(space: recordingSpace) } // while recording, on every section
                else { sectionBar(vertical: false) } // the bar grows it out of its own pill
            }
        }
        .background(Sty.bg.ignoresSafeArea())
    }

    /// The bar, its hold-down menus asking the section for what they name. `RecordingDock.glassID` in `recordingSpace`
    /// lets the recording bar grow out of the pill into RecordingFullView.
    private func sectionBar(vertical: Bool) -> some View {
        let here: Folder? = model.lib.map { lib in model.ui.openFolder.flatMap { lib.contains($0) ? $0 : nil } ?? lib.root }
        return SectionBar(selection: $section, vertical: vertical,
                          compact: width == .compact,
                          recordingSpace: recordingSpace,
                          docked: vertical ? nil : docked,
                          trashEmpty: (model.lib?.trash ?? []).isEmpty,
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
                              Task {
                                  let seen = Audire.noticeSeen((try? await core.call { try $0.speechJSON() }) ?? "")
                                  if seen { await rec.start(core, into: nil) } else { audireNotice = true }
                              }
                          },
                          onClearTrash: { section = .trash; emptyTrashRequest = true })
    }

    @ViewBuilder private func page(_ s: AppSection) -> some View {
        switch s {
        case .tabularium: LibraryView().id(tour.active ? "tour-tab" : "live-tab")
        case .trash: TrashView(emptyTrash: $emptyTrashRequest) { AppSettingsStore.shared.open(.trash); section = .settings }.id(tour.active ? "tour-trash" : "live-trash")
        case .settings: SettingsView()
        case .nexus: NexusView(visible: s == section, newPath: $newPathRequest)
        case .audire: AudireView().id(tour.active ? "tour-audire" : "live-audire")
        }
    }

    /// What shows over the sections: the conflict screen, the Markdown editor, or the open note.
    @ViewBuilder private var cover: some View {
        if let f = model.editingCover {
            CoverEditor(note: f).id(ObjectIdentifier(f))
        } else if let f = model.settling {
            ClashView(note: f) { model.settling = nil }
        } else if let f = model.markdown, let url = Self.markdownFile(f), let root = model.root {
            // .id: a file opened from the folder panel replaces this one, so the editor starts again on it.
            MarkdownEditorView(file: url, root: root, onSaved: { core.rescan() }, onFolders: { withAnimation(styMotion(.spring(duration: 0.3))) { model.panelShown = true } },
                               onRename: { renamingMarkdown = f.name },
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
        let shown = model.panelShown && here
        ZStack {
            if shown { folderPanel(inNote: inNote).transition(.move(edge: .leading)).zIndex(0) }
            // The arrow stays put over the sliding panel and turns the moment it is tapped (PanelArrow), uncovering the
            // closed arrow on the same spot once the panel has slid away.
            if here { PanelArrow(inNote: inNote, open: shown).zIndex(1) }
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

/// The iPad's section bar, styled as the iPhone's tab bar: a capsule of liquid glass floating over the page, each section an
/// icon over its name, spread evenly along the bar, the chosen one in honey. `vertical` stands it at the left (landscape).
/// Flat along the bottom, it grows the recording bar out of its own pill; a hold-down on a section offers what it makes.
private struct SectionBar: View {
    @Binding var selection: AppSection
    let vertical: Bool
    var compact = false
    var recordingSpace: Namespace.ID
    var docked: BottomDockItem? = nil
    var trashEmpty = false
    var onNewMarkdown: () -> Void = {}
    var onNewInk: () -> Void = {}
    var onNewPath: () -> Void = {}
    var onStartRecording: () -> Void = {}
    var onClearTrash: () -> Void = {}
    @EnvironmentObject private var core: CoreBridge
    @ObservedObject private var rec = AudireRecorder.shared

    var body: some View {
        let items = ForEach(AppSection.allCases) { s in item(s) }
        let recording = rec.note != nil && !rec.expanded
        let expanded = recording || docked != nil
        let shape = RoundedRectangle(cornerRadius: expanded ? 28 : 32, style: .continuous)
        Group {
            if vertical {
                VStack(spacing: StySize.space1) { items }.frame(width: 76).frame(maxHeight: 560)
                    .padding(StySize.space1)
                    .styGlass(in: Capsule())
                    .padding(.leading, StySize.space3)
                    .padding(.vertical, StySize.space6)
                    .frame(maxHeight: .infinity) // centred along its edge
            } else {
                VStack(spacing: 0) {
                    // Any bottom card, sheet or player from the active section merges into the pill above the tabs.
                    if let docked {
                        docked.build().transition(.move(edge: .bottom).combined(with: .opacity))
                        Rectangle().fill(Sty.edge).frame(height: 1).padding(.horizontal, StySize.space3)
                    }
                    // While recording the bar grows upward: the recording bar sits on top of the sections, one surface.
                    if recording {
                        RecordingDockContent().transition(.move(edge: .bottom).combined(with: .opacity))
                        Rectangle().fill(Sty.edge).frame(height: 1).padding(.horizontal, StySize.space3)
                    }
                    HStack(spacing: StySize.space1) { items }.frame(height: 56).padding(StySize.space1)
                }
                .frame(maxWidth: compact ? .infinity : 600)
                .clipShape(shape)
                .background {
                    let bg = ZStack {
                        // Liquid Glass while idle; smoothly fades into the solid card surface when anything merges in.
                        shape.fill(Color.clear).styGlass(in: shape).opacity(expanded ? 0 : 1)
                        shape.fill(Sty.surface)
                            .overlay { shape.strokeBorder(Sty.borderStrong, lineWidth: 1) }
                            .styDepth(.card, in: shape)
                            .opacity(expanded ? 1 : 0)
                    }
                    if recording { bg.matchedGeometryEffect(id: RecordingDock.glassID, in: recordingSpace) }
                    else { bg }
                }
                .animation(RecordingDock.morph(StyA11y.calm), value: expanded)
                .animation(RecordingDock.morph(StyA11y.calm), value: docked?.id)
                .padding(.bottom, compact ? StySize.space2 : StySize.space3)
                .padding(.horizontal, compact ? StySize.space3 : StySize.space6)
                .frame(maxWidth: .infinity)
            }
        }
    }

    @ViewBuilder private func item(_ s: AppSection) -> some View {
        let on = s == selection
        let button = Button { selection = s } label: {
            VStack(spacing: 2) {
                Image(systemName: s.icon).font(.system(size: 20, weight: on ? .semibold : .regular))
                Text(s.title).font(.system(size: 10, weight: .medium)).lineLimit(1).minimumScaleFactor(0.7)
            }
            .foregroundStyle(on ? Sty.honeyText : Sty.ink)
            .frame(maxWidth: .infinity, maxHeight: .infinity)
            .background(on ? Sty.honeyTint : Color.clear, in: Capsule())
            .contentShape(Capsule())
        }
        .buttonStyle(.plain)
        .accessibilityLabel(s.title)
        .accessibilityAddTraits(on ? .isSelected : [])
        .tourTarget("bar.\(s.rawValue)") // the tour asks for a tap here
        if s == .settings { button } else { button.contextMenu { menu(s) } } // Settings makes nothing: nothing to offer
    }

    /// What a hold-down on a section offers: the section's own making, so it need not be open first.
    @ViewBuilder private func menu(_ s: AppSection) -> some View {
        switch s {
        case .tabularium:
            Button { onNewMarkdown() } label: { Label("New Markdown note", systemImage: "doc.text") }
            Button { onNewInk() } label: { Label("New ink note", systemImage: "pencil.tip") }
        case .nexus:
            Button { onNewPath() } label: { Label("New path", systemImage: "point.topleft.down.to.point.bottomright.curvepath") }
        case .audire:
            if rec.note == nil {
                Button { onStartRecording() } label: { Label("Start recording", systemImage: "mic") }
            } else {
                Button { rec.pause(!rec.paused) } label: {
                    Label(rec.paused ? "Resume recording" : "Pause recording", systemImage: rec.paused ? "play.fill" : "pause.fill")
                }
                Button { withAnimation(RecordingDock.morph(StyA11y.calm)) { rec.stop(core) } } label: { Label("Stop recording", systemImage: "stop.fill") }
            }
        case .trash:
            Button(role: .destructive) { onClearTrash() } label: { Label("Clear trash", systemImage: "trash") }.disabled(trashEmpty)
        case .settings:
            EmptyView()
        }
    }
}

/// A section that is not built yet: its title and one sentence.
private struct ComingSoon: View {
    let section: AppSection

    var body: some View {
        VStack(spacing: StySize.space3) {
            Text(section.title).font(StyType.title).foregroundStyle(Sty.ink)
            Text(section.coming).font(StyType.body).foregroundStyle(Sty.inkMuted).multilineTextAlignment(.center)
        }
        .padding(StySize.space6)
        .frame(maxWidth: 520)
        .frame(maxWidth: .infinity, maxHeight: .infinity)
        .background(Sty.bg.ignoresSafeArea())
    }
}
