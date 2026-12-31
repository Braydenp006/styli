// Untested: written on Linux from LibraryScreen.kt; not compiled until it is built on a Mac.
import StyliKit
import SwiftUI
import UniformTypeIdentifiers

/// Something that needs a dialog (LibraryScreen.kt's Action).
enum LibAction: Identifiable {
    case renameFile(Folder, NoteFile), moveFile(Folder, NoteFile), deleteFile(Folder, NoteFile)
    case renameFolder(Folder), moveFolder(Folder), deleteFolder(Folder), colourFolder(Folder), newFolder(Folder)
    case viewOptions, moveSelected, deleteSelected, newFile(Folder), newMarkdown(Folder), fromTemplate(Folder)

    var id: String {
        switch self {
        case .renameFile(_, let f), .moveFile(_, let f), .deleteFile(_, let f): return "\(self.kind)-\(ObjectIdentifier(f).hashValue)"
        case .renameFolder(let f), .moveFolder(let f), .deleteFolder(let f), .colourFolder(let f), .newFolder(let f), .newFile(let f), .newMarkdown(let f), .fromTemplate(let f):
            return "\(self.kind)-\(ObjectIdentifier(f).hashValue)"
        default: return kind
        }
    }

    private var kind: String { String(describing: self).components(separatedBy: "(").first ?? "" }
}

/// Throwaway folder colours (not in tokens.json yet, as on Android); nil is the default.
let folderColours: [(String, UInt32?)] = [
    ("Default", nil), ("Honey", 0xFFC8_902E), ("Red", 0xFFC0_504D), ("Orange", 0xFFD9_772B),
    ("Green", 0xFF4F_9A6B), ("Teal", 0xFF3A_9AA0), ("Blue", 0xFF4A_78C2), ("Purple", 0xFF8A_64B8),
]

/// The Tabularium: folders as coloured icons, files as covers, pinned and recent files, a kind filter, search, select mode,
/// and the buttons that make notes. Opening a note is the model's (AppShell shows it over everything).
struct LibraryView: View {
    @EnvironmentObject private var model: LibraryModel
    @EnvironmentObject private var core: CoreBridge
    @Environment(\.horizontalSizeClass) private var width
    @Environment(\.statusColumn) private var statusColumn
    @State private var query = ""
    @State private var byMeaning = false // search by meaning: the atrium's linking reader finds notes about the same thing
    @State private var meaningHits: Result<[String], MeaningRefusal>? // the found notes' paths, best first; nil while asked
    @State private var atriumHits: [SyncCore.AtriumHit] = [] // content hits from the atrium's search (with 1-based page for notebooks)
    @State private var notHere: [SyncCore.NotHere] = [] // notes on the atrium that are not on this device (the core's notHere)
    @State private var openWhenHere: (path: String, page: Int)? // one tapped: opened once its file is here
    @State private var action: LibAction?
    @State private var minute = 0 // "Edited 5 min ago" moves once a minute
    // The menu's glass pop-out (Select and View options). CI's screenshots open it with -styliMenu YES.
    @State private var menuOpen = UserDefaults.standard.bool(forKey: "styliMenu")
    // The plus button's pop-out (new folder, new Markdown file), the same glass card. CI opens it with -styliAdd YES.
    @State private var addOpen = UserDefaults.standard.bool(forKey: "styliAdd")
    @State private var holdMenu = false // the phone's quick note button was held: its menu shows
    @State private var held = false // the quick note button was held: today's note opened, so the tap that ends it does nothing
    @State private var pickingFiles = false // Import files: the document picker is up
    @State private var pdfChoice: PdfChoice? // the PDFs picked, waiting for the person to choose a preset
    @State private var importInto: Folder? // the folder they go to (kept apart, as the picker clears pickingFiles before it answers)
    @State private var dragging: (token: String, item: AnyObject)? // a note or folder being dragged onto a folder
    @State private var dropOver: ObjectIdentifier? // the folder it is over
    @State private var swipeBackX: CGFloat = 0 // interactive right-swipe offset when sliding out of a folder
    @State private var swipeBackActive = false
    @State private var panelSwipe = false // this swipe is pulling the folders panel out
    @State private var scrollMemory: [ObjectIdentifier: CGFloat] = [:] // how far each folder was scrolled, so coming back keeps the place

    private var ui: LibUi { model.ui }

    var body: some View {
        if let lib = model.lib { screen(lib) } else {
            Text("Opening…").font(StyType.body).foregroundStyle(Sty.inkMuted).frame(maxWidth: .infinity, maxHeight: .infinity).background(Sty.bg)
        }
    }

    private func screen(_ lib: Library) -> some View {
        _ = model.version; _ = minute
        let inFolder = ui.openFolder.flatMap { lib.contains($0) ? $0 : nil }
        let here = inFolder ?? lib.root
        let compact = width == .compact
        let side = compact ? StySize.space3 : StySize.space6
        // The bar floats over the list, which scrolls under it edge to edge; search and the kind filter scroll with the list.
        return pageBody(lib, inFolder, compact: compact, side: side, live: true)
        // The folder's own paper moves with it, so what it uncovers is the folder it goes back to, not an empty page.
        .background(Sty.bg.ignoresSafeArea())
        .shadow(color: Color.black.opacity(swipeBackX > 0 ? 0.12 : 0), radius: 14, x: -4)
        .offset(x: swipeBackX)
        .background {
            if swipeBackX > 0, let f = inFolder {
                pageBody(lib, f.parent.flatMap { $0 === lib.root ? nil : $0 }, compact: compact, side: side, live: false)
                    .background(Sty.bg.ignoresSafeArea())
                    .offset(x: -min(90, max(0, 90 - swipeBackX / 4)))
                    .allowsHitTesting(false)
                    .accessibilityHidden(true)
            }
        }
        .simultaneousGesture(
            DragGesture(minimumDistance: 16)
                .onChanged { g in
                    // At the top of the Tabularium a swipe in from the left edge pulls the folders panel out under the finger (in a
                    // folder it goes back); it can be held part way, or pushed back to cancel.
                    if inFolder == nil, !ui.selecting, !model.panelShown {
                        if !panelSwipe {
                            // Only from the screen's left edge, as Brayden asked (Dec 19): a swipe across the page scrolls it.
                            guard g.startLocation.x < FolderDrawer.edge, g.translation.width > 12, abs(g.translation.width) > abs(g.translation.height) * 1.3 else { return }
                            panelSwipe = true
                        }
                        var t = Transaction()
                        t.disablesAnimations = true
                        withTransaction(t) { model.panelPeek = max(0, g.translation.width) }
                        return
                    }
                    guard inFolder != nil, !ui.selecting else { return }
                    if !swipeBackActive {
                        guard g.translation.width > 12, abs(g.translation.width) > abs(g.translation.height) * 1.3 else { return }
                        swipeBackActive = true
                    }
                    swipeBackX = max(0, g.translation.width)
                }
                .onEnded { g in
                    if panelSwipe {
                        panelSwipe = false
                        let open = g.translation.width > 110 || g.predictedEndTranslation.width > 260
                        withAnimation(styMotion(.spring(response: 0.32, dampingFraction: 0.88))) { model.panelShown = open; model.panelPeek = nil }
                        return
                    }
                    guard swipeBackActive, let f = inFolder else {
                        if swipeBackX != 0 { withAnimation(styMotion(.spring(response: 0.3, dampingFraction: 0.85))) { swipeBackX = 0 } }
                        swipeBackActive = false
                        return
                    }
                    swipeBackActive = false
                    let go = g.translation.width > 110 || g.predictedEndTranslation.width > 240
                    if go {
                        let outX = max(UIScreen.main.bounds.width, 420)
                        withAnimation(styMotion(.easeOut(duration: 0.18))) { swipeBackX = outX }
                        DispatchQueue.main.asyncAfter(deadline: .now() + (StyA11y.calm ? 0 : 0.16)) {
                            set { ui.openFolder = f.parent.flatMap { $0 === lib.root ? nil : $0 } }
                            swipeBackX = 0
                        }
                    } else {
                        withAnimation(styMotion(.spring(response: 0.32, dampingFraction: 0.86))) { swipeBackX = 0 }
                    }
                }
        )
        .frame(maxWidth: .infinity, maxHeight: .infinity, alignment: .topLeading)
        .background(Sty.bg.ignoresSafeArea())
        .overlay(alignment: .bottomTrailing) { if !ui.selecting { buttons(lib, here) } }
        // The folders as a drawer at the left edge, its tab low down: drag the tab, tap it, or swipe in from the page.
        .overlay { if !ui.selecting { FolderDrawer(onFolder: { f in set { ui.openFolder = f } }, onFile: { f in model.show(f) }) } }
        .overlayPreferenceValue(AddAnchor.self) { a in GeometryReader { g in if addOpen, let a { addPopout(g[a], g, here) } } }
        // A note's cover menu (Cover... on a note): its own cover, the saved designs, a new cover.
        .background {
            if let f = model.coverFor, let c = model.coverControls() {
                CoverPicker(file: f, c: c) { model.coverFor = nil; model.changed() }.id(ObjectIdentifier(f))
            }
        }
        .fileImporter(isPresented: $pickingFiles, allowedContentTypes: [.item], allowsMultipleSelection: true) { result in
            let into = importInto ?? lib.root
            switch result {
            case .success(let picked):
                // Each file goes to the reader its type needs (MainActivity.kt's importKind), so nothing is asked about it.
                let kind = { (u: URL) in u.pathExtension.lowercased() }
                for u in picked where ["md", "markdown", "txt"].contains(kind(u)) { model.importMarkdown(u, into: into) }
                // Notes from other apps go where the person is; from the top of the Tabularium, into Imported as from Settings.
                let notes = picked.filter { !["pdf", "md", "markdown", "txt"].contains(kind($0)) }
                if !notes.isEmpty { model.importNotes(notes, into: into === lib.root ? nil : into) }
                let urls = picked.filter { kind($0) == "pdf" }
                guard !urls.isEmpty else { return }
                // With the atrium's PDF presets the person first chooses one (which kind, and where it goes), as on the tablet.
                let api = core.api
                Task {
                    let presets = await Task.detached { api?.pdfPresets() ?? [] }.value
                    if presets.isEmpty { for u in urls { model.importPdf(u, into: into) } } else { pdfChoice = PdfChoice(urls: urls, into: into, presets: presets) }
                }
            case .failure(let e): model.notice = e.localizedDescription
            }
        }
        .alert("This PDF has handwriting", isPresented: Binding(get: { model.inkAsk != nil }, set: { if !$0 { model.inkAsk?.answer(nil) } }), presenting: model.inkAsk) { a in
            Button("Make it editable") { a.answer(true) }
            Button("Keep it as it is") { a.answer(false) }
            Button("Cancel", role: .cancel) { a.answer(nil) }
        } message: { a in
            Text("Make it editable, so you can move, change and erase it? The PDF itself is kept as it is. (\(a.strokes == 1 ? "1 stroke" : "\(a.strokes) strokes") found.)")
        }
        .styDialog(isPresented: Binding(get: { pdfChoice != nil }, set: { if !$0 { pdfChoice = nil } })) {
            if let c = pdfChoice {
                PdfPresetDialog(presets: c.presets, onChoose: { p in
                    pdfChoice = nil
                    var target = c.into
                    if !p.folder.isEmpty {
                        do { target = try lib.folderAtPath(p.folder); model.changed() } catch { model.notice = "The folder \(p.folder) could not be made: \(error.localizedDescription)" }
                    }
                    for u in c.urls { model.importPdf(u, into: target, preset: p.id) }
                }, onDismiss: { pdfChoice = nil })
            }
        }
        .overlayPreferenceValue(MenuAnchor.self) { a in GeometryReader { g in if menuOpen, let a { menuPopout(g[a], g) } } }
        .task { while !Task.isCancelled { try? await Task.sleep(for: .seconds(60)); minute += 1 } }
        .styDialog(item: $action) { a in dialog(lib, a) }
        .onAppear { Speed.mark("tab") }
        .onChange(of: notHere.isEmpty, initial: true) { _, none in if !none { Speed.mark("elsewhere") } }
        .background { AtriumMovedPrompt() } // a new atrium that replaces a lost one: follow it?
        .onChange(of: model.request?.id, initial: true) { if let r = model.request { model.request = nil; action = r } }
        .onAppear { if notHere.isEmpty { notHere = model.notHere } }
        .task(id: notHereKey) { await loadNotHere() }
    }

    // MARK: The bar at the top

    @ViewBuilder private func header(_ lib: Library, _ inFolder: Folder?, _ compact: Bool) -> some View {
        if ui.selecting {
            let any = !ui.selected.isEmpty
            let allPinned = ui.selected.allSatisfy { ($0 as? NoteFile)?.pinned ?? ($0 as! Folder).pinned }
            HStack(spacing: StySize.space2) {
                Button("Done") { set { ui.stopSelect() } }.buttonStyle(StyButtonStyle(primary: true))
                Text("\(ui.selected.count)\nselected")
                    .font(StyType.small).foregroundStyle(Sty.inkMuted).lineLimit(2).fixedSize(horizontal: false, vertical: true)
                    .frame(maxWidth: .infinity, alignment: .leading)
                Button {
                    set { for x in ui.selected { if let f = x as? NoteFile { lib.setPinned(f, !allPinned) } else if let f = x as? Folder { lib.setPinned(f, !allPinned) } } }
                } label: { SteadyText(allPinned && any ? "Unpin" : "Pin", all: ["Unpin", "Pin"]) }
                .buttonStyle(StyButtonStyle()).disabled(!any)
                Button("Move") { action = .moveSelected }.buttonStyle(StyButtonStyle()).disabled(!any)
                Button(role: .destructive) { action = .deleteSelected } label: {
                    StyIcon(ic: .trash, color: Sty.danger, size: 18)
                        .frame(width: StySize.touch, height: StySize.touch)
                        .background(Sty.danger.opacity(0.14), in: StyShape.md)
                        .overlay { StyShape.md.strokeBorder(Sty.danger.opacity(0.35), lineWidth: 1) }
                        .contentShape(StyShape.md)
                }
                .buttonStyle(.plain)
                .disabled(!any)
                .opacity(any ? 1 : 0.4)
                .accessibilityLabel("Delete everywhere")
            }
        } else {
            HStack(spacing: StySize.space2) {
                if let f = inFolder {
                    Button { set { ui.openFolder = f.parent.flatMap { $0 === lib.root ? nil : $0 } } } label: {
                        StyIcon(ic: .chevron).rotationEffect(.degrees(180)).styThemedButton()
                    }
                    .buttonStyle(.plain).accessibilityLabel("Back")
                    .dropTarget(self, f.parent ?? lib.root) // drag a note onto Back to move it up a level
                }
                trail(lib, inFolder).frame(maxWidth: .infinity, alignment: .leading)
                if !compact { search.frame(width: 260) }
                HelpButton(section: .tabularium, look: .bordered)
                // The plus tips 45 degrees into an X while its pop-out is open, as the menu's lines swing into one.
                Button { withAnimation(styMotion(.spring(duration: 0.25))) { addOpen.toggle(); menuOpen = false } } label: {
                    StyIcon(ic: .plus).rotationEffect(.degrees(addOpen ? 45 : 0)).animation(styMotion(.spring(duration: 0.3)), value: addOpen).styThemedButton()
                }
                .buttonStyle(.plain).accessibilityLabel(addOpen ? "Close the add menu" : "Add")
                .anchorPreference(key: AddAnchor.self, value: .bounds) { $0 }
                .tourTarget("tab.add")
                Button { withAnimation(styMotion(.spring(duration: 0.25))) { menuOpen.toggle(); addOpen = false } } label: { MenuIcon(open: menuOpen).styThemedButton() }
                    .buttonStyle(.plain).accessibilityLabel(menuOpen ? "Close the menu" : "Menu")
                    .anchorPreference(key: MenuAnchor.self, value: .bounds) { $0 }
            }
        }
    }

    /// The menu's pop-out: Select and View options on a floating glass card under the menu button, its right edge in line
    /// with the button's. A tap anywhere else closes it.
    private func menuPopout(_ btn: CGRect, _ g: GeometryProxy) -> some View {
        let close = { withAnimation(styMotion(.spring(duration: 0.25))) { menuOpen = false } }
        return StyPopout(btn: btn, size: g.size, close: close) {
            StyPopoutRow(text: "Select") { close(); set { ui.startSelect() } }
            StyPopoutRow(text: "View options") { close(); action = .viewOptions }
        }
    }

    /// The plus button's pop-out: the same glass card as the menu's, under the plus, its right edge in line with the plus.
    private func addPopout(_ btn: CGRect, _ g: GeometryProxy, _ here: Folder) -> some View {
        let close = { withAnimation(styMotion(.spring(duration: 0.25))) { addOpen = false } }
        return StyPopout(btn: btn, size: g.size, close: close) {
            if AppSettingsStore.shared.settings.dailyNotes { StyPopoutRow(text: "Today's note") { close(); model.openToday(phone: width == .compact) } }
            StyPopoutRow(text: "New folder") { close(); action = .newFolder(here) }
            StyPopoutRow(text: "New Markdown file") { close(); newMarkdown(here) }
            StyPopoutRow(text: "New from template…") { close(); action = .fromTemplate(here) }
            StyPopoutRow(text: "Import files") { close(); importInto = here; pickingFiles = true }
        }
    }

    /// Where the plus button is, for placing its pop-out.
    private struct AddAnchor: PreferenceKey {
        static var defaultValue: Anchor<CGRect>? = nil
        static func reduce(value: inout Anchor<CGRect>?, nextValue: () -> Anchor<CGRect>?) { value = value ?? nextValue() }
    }

    private var search: some View {
        TextField("Search by name", text: $query)
            .textFieldStyle(.plain).font(StyType.body)
            .padding(.horizontal, StySize.space3).frame(minHeight: StySize.touch)
            .stySurface(in: StyShape.md, border: Sty.borderStrong)
            .autocorrectionDisabled()
            .tourTarget("tab.search")
    }

    /// The way back up: each folder above this one is a link.
    /// The folder a swipe back goes to, drawn still under the one sliding away: its trail and its contents as they are.
    /// The Tabularium's page for one folder: the list with its search and kinds, under the header. `live` is the page in
    /// use; the copy behind a swipe out of a folder is the same page, not live, opened where that folder was left
    /// scrolled, so what the swipe uncovers is exactly what comes back.
    private func pageBody(_ lib: Library, _ inFolder: Folder?, compact: Bool, side: CGFloat, live: Bool) -> some View {
        return ScrollView {
            VStack(alignment: .leading, spacing: 0) {
                if compact { search.padding(.trailing, statusColumn) } // still beside the Duo's status icons
                ScrollView(.horizontal, showsIndicators: false) {
                    HStack(spacing: StySize.space2) {
                        if !query.trimmingCharacters(in: .whitespaces).isEmpty { FilterChip(text: "Match meaning", on: byMeaning) { byMeaning.toggle() } }
                        FilterChip(text: "All", on: ui.filter == nil) { set { ui.filter = nil } }
                        ForEach(FileKind.allCases, id: \.self) { k in FilterChip(text: kindLabel(k), on: ui.filter == k) { set { ui.filter = k } } }
                    }
                    .tourTarget("tab.kinds")
                }.scrollClipDisabled()
                .padding(.top, compact ? StySize.space3 : 0)
                .padding(.trailing, compact ? statusColumn : 0)
                content(lib, inFolder, now: nowMs())
                    .padding(.top, StySize.space4).padding(.bottom, 96)
                    .task(id: live ? "\(byMeaning)|\(query)" : "behind") {
                        guard live else { return }
                        if byMeaning { await findByMeaning() } else { await findOnAtrium() }
                    }
            }
            .padding(.horizontal, side)
        }
        .scrollDismissesKeyboard(.immediately)
        .modifier(FolderScrollMemory(key: ObjectIdentifier(inFolder ?? lib.root), saved: $scrollMemory, live: live))
        .modifier(LiveOnly(live: live) { $0.styTrackScrollMinimize() })
        .safeAreaInset(edge: .top, spacing: 0) {
            header(lib, inFolder, compact)
                .padding(.horizontal, side).padding(.trailing, statusColumn).padding(.top, StySize.space2).padding(.bottom, StySize.space3)
                .background { LinearGradient(colors: [Sty.bg, Sty.bg, Sty.bg.opacity(0)], startPoint: .top, endPoint: .bottom).ignoresSafeArea(edges: .top) }
        }
    }

    @ViewBuilder private func trail(_ lib: Library, _ inFolder: Folder?) -> some View {
        if let f = inFolder {
            let up = sequence(first: f) { $0.parent }.prefix { $0 !== lib.root }.reversed().map { $0 }
            ScrollView(.horizontal, showsIndicators: false) {
                HStack(spacing: StySize.space1) {
                    crumb("Tabularium") { set { ui.openFolder = nil } }.dropTarget(self, lib.root)
                    ForEach(up.indices, id: \.self) { i in
                        Text("/").font(StyType.ui).foregroundStyle(Sty.inkMuted)
                        if i == up.count - 1 {
                            if let c = up[i].color { Circle().fill(Color(argb: c)).frame(width: 14, height: 14) }
                            Text(up[i].name).font(StyType.heading).foregroundStyle(Sty.ink).lineLimit(1)
                        } else {
                            crumb(up[i].name) { set { ui.openFolder = up[i] } }.dropTarget(self, up[i])
                        }
                    }
                }
            }.scrollClipDisabled()
        } else {
            Text("Tabularium").font(StyType.title).foregroundStyle(Sty.ink).lineLimit(1)
        }
    }

    private func crumb(_ text: String, _ go: @escaping () -> Void) -> some View {
        Button(action: go) {
            Text(text).font(StyType.ui).foregroundStyle(Sty.honeyText)
                .padding(.horizontal, StySize.space2).padding(.vertical, StySize.space1).frame(minHeight: StySize.touch)
        }.buttonStyle(.plain)
    }

    // MARK: The lists

    private func visible(_ lib: Library, _ files: [NoteFile]) -> [NoteFile] { lib.sorted(files.filter { f in (ui.filter == nil || f.kind == ui.filter) && !ui.hidden.contains { h in h === f } }, ui.sort) }

    private var columns: [GridItem] {
        [GridItem(.adaptive(minimum: noteWidth(ui.noteSize)), spacing: gridGap(ui.noteSize), alignment: .top)]
    }

    @ViewBuilder private func content(_ lib: Library, _ inFolder: Folder?, now: Int) -> some View {
        let q = query.trimmingCharacters(in: .whitespacesAndNewlines)
        if !q.isEmpty && byMeaning {
            switch meaningHits {
            case nil: muted("Searching by meaning…")
            case .failure(let e): muted(e.text)
            case .success(let paths):
                let files = lib.root.allFiles()
                let ext: [FileKind: String] = [.ink: ".ink", .markdown: ".md", .pdf: ".pdf"]
                let hits = paths.compactMap { p in files.first { (lib.path($0.0) + [$0.1.name + (ext[$0.1.kind] ?? "")]).joined(separator: "/") == p } }.filter { ui.filter == nil || $0.1.kind == ui.filter }
                if hits.isEmpty { muted(paths.isEmpty ? "Nothing about that yet." : "What was found is not on this device yet.") }
                grid(folders: [], files: hits, now: now)
            }
        } else if !q.isEmpty {
            let files = lib.root.allFiles()
            let ext: [FileKind: String] = [.ink: ".ink", .markdown: ".md", .pdf: ".pdf"]
            var hitPages: [ObjectIdentifier: Int] = [:]
            let fromAtrium = atriumHits.compactMap { h -> (Folder, NoteFile)? in
                guard let found = files.first(where: { (lib.path($0.0) + [$0.1.name + (ext[$0.1.kind] ?? "")]).joined(separator: "/") == h.path }) else { return nil }
                if h.page > 0 && hitPages[ObjectIdentifier(found.1)] == nil { hitPages[ObjectIdentifier(found.1)] = h.page }
                return found
            }.filter { ui.filter == nil || $0.1.kind == ui.filter }
            var seen = Set<ObjectIdentifier>()
            let hits = (lib.search(q, ui.filter) + fromAtrium).filter { seen.insert(ObjectIdentifier($0.1)).inserted }
            let elsewhere = atriumHits.compactMap { h in notHere.first { $0.id == h.id } }
            if hits.isEmpty && elsewhere.isEmpty { muted("Nothing matched that.") }
            grid(folders: [], files: hits, now: now, pages: hitPages)
            notHereRows(elsewhere, showFolder: true)
        } else if let f = inFolder {
            let files = visible(lib, f.files)
            let elsewhere = notHereIn(notHere, lib.path(f))
            if f.folders.isEmpty && f.files.isEmpty && elsewhere.isEmpty {
                muted("Empty folder. Tap the pen and paper to add a note.")
            } else {
                if files.isEmpty && !f.files.isEmpty { muted("No \(ui.filter.map(kindLabel) ?? "") files here.") }
                grid(folders: f.folders.sorted { $0.name.lowercased() < $1.name.lowercased() }, files: files.map { (f, $0) }, now: now)
                notHereRows(elsewhere, showFolder: false)
            }
        } else if lib.root.allFolders().count == 1 && lib.root.files.isEmpty {
            VStack(alignment: .leading, spacing: StySize.space2) {
                Text("Nothing here yet").font(StyType.heading).foregroundStyle(Sty.ink)
                muted("Tap the pen and paper to write your first note, or the plus to add a folder.")
            }
        } else {
            home(lib, now: now)
            notHereRows(notHere, showFolder: true)
        }
    }

    /// Asks the atrium, or the on-device linking model, for the notes closest in meaning to the search, once typing pauses (SyncCore.kt's searchMeaning).
    private func findByMeaning() async {
        meaningHits = nil
        let q = query.trimmingCharacters(in: .whitespacesAndNewlines)
        guard byMeaning, !q.isEmpty else { return }
        try? await Task.sleep(nanoseconds: 400_000_000)
        guard !Task.isCancelled else { return }
        let api = core.api
        let found = await Task.detached { () -> Result<[String], MeaningRefusal> in
            let needs = "Search by meaning on your atrium, or get the on-device linking model in Settings, On-device AI to search on this device."
            guard let api else { return .failure(MeaningRefusal(text: needs)) }
            let here = api.relatedHere()
            if !api.paired() && !here { return .failure(MeaningRefusal(text: needs)) }
            do {
                let o = try JSONSerialization.jsonObject(with: Data(try api.searchMeaning(q).utf8)) as? [String: Any]
                return .success(((o?["hits"] as? [[String: Any]]) ?? []).compactMap { $0["path"] as? String })
            } catch {
                let said = (error as NSError).localizedDescription
                if here { return .failure(MeaningRefusal(text: said.isEmpty ? "The on-device linking model could not search your notes." : said)) }
                return .failure(MeaningRefusal(text: said.hasPrefix("no_reader:")
                    ? "Searching by meaning needs a linking reader on the atrium (Settings, AI), or the on-device linking model (Settings, On-device AI)."
                    : "Can't reach the atrium to search by meaning right now. Get the on-device linking model in Settings, On-device AI to search on this device."))
            }
        }.value
        if !Task.isCancelled { meaningHits = found }
    }

    /// Asks the atrium's full-text search so notes on this device are found by their words too, with the page a hit came from.
    private func findOnAtrium() async {
        atriumHits = []
        let q = query.trimmingCharacters(in: .whitespacesAndNewlines)
        guard !byMeaning, !q.isEmpty else { return }
        try? await Task.sleep(nanoseconds: 250_000_000)
        guard !Task.isCancelled else { return }
        let api = core.api
        let found = await Task.detached { api?.searchAtrium(q) ?? [] }.value
        if !Task.isCancelled { atriumHits = found }
    }

    private func muted(_ s: String) -> some View { Text(s).font(StyType.body).foregroundStyle(Sty.inkMuted) }

    // MARK: Notes on the atrium that are not on this device (NotHereUi.kt)

    private var notHereKey: String { "\(model.version)-\(core.changes)-\(core.api == nil)-\(core.status.paired)-\(core.status.lastSync)" }

    /// Asks the core which notes are on the atrium but not here, once a burst of changes has settled; then opens one that
    /// was tapped, once its file is here.
    private func loadNotHere() async {
        if notHere.isEmpty, let root = model.root { // at a start: as they were last time, until the core has opened and answered
            let kept = await Task.detached { LastShown.notHere.read(root).flatMap { try? SyncCore.parseNotHere($0) } }.value
            if let kept, notHere.isEmpty { notHere = kept; model.notHere = kept }
        }
        guard let api = core.api else { return }
        try? await Task.sleep(nanoseconds: 150_000_000) // a burst of changes asks once
        guard !Task.isCancelled else { return }
        let found = await Task.detached { () -> (json: String, list: [SyncCore.NotHere])? in
            guard api.paired() else { return ("[]", []) } // none while unpaired
            guard let json = try? api.notHereJSON(), let list = try? SyncCore.parseNotHere(json) else { return nil }
            return (json, list)
        }.value
        guard !Task.isCancelled, let found else { return }
        if found.list != model.notHere { LastShown.notHere.keep(found.json, model.root) }
        model.notHere = found.list
        if found.list != notHere { notHere = found.list }
        if let t = openWhenHere, let f = fileAtPath(t.path) {
            openWhenHere = nil
            model.show(f, page: t.page)
        }
    }

    /// A note on the atrium that is not on this device, as a row: a tap opens it (downloading it to open), the button keeps it here.
    private func notHereRow(_ n: SyncCore.NotHere, showFolder: Bool) -> some View {
        let folder = notHereFolder(n.path).joined(separator: " / ")
        let sub = n.downloading ? "Downloading at the next sync"
            : [kindWord(n.kind), showFolder && !folder.isEmpty ? folder : nil].compactMap { $0 }.joined(separator: " · ")
        return HStack(spacing: StySize.space3) {
            Button { fetch(n, keep: false) } label: {
                VStack(alignment: .leading, spacing: 2) {
                    Text(notHereName(n.path)).font(StyType.body).foregroundStyle(Sty.inkMuted).lineLimit(1)
                    Text(sub).font(StyType.small).foregroundStyle(Sty.inkMuted).lineLimit(1)
                }
                .frame(maxWidth: .infinity, alignment: .leading)
                .contentShape(Rectangle())
            }
            .buttonStyle(.plain)
            .accessibilityLabel("Open \(notHereName(n.path))")
            if !n.downloading {
                Button("Download") { fetch(n, keep: true) }.buttonStyle(StyButtonStyle())
                    .accessibilityLabel("Download \(notHereName(n.path)) to this device")
            }
        }
        .padding(.leading, StySize.space3).padding(.vertical, StySize.space1)
        .background(Sty.surface, in: StyShape.md)
        .overlay { StyShape.md.strokeBorder(Sty.borderStrong, style: StrokeStyle(lineWidth: 1, dash: [4, 3])).opacity(0.55) } // dashed, dimmed: nothing of it is here
    }

    @ViewBuilder private func notHereRows(_ list: [SyncCore.NotHere], showFolder: Bool) -> some View {
        if !list.isEmpty {
            VStack(alignment: .leading, spacing: StySize.space2) {
                section("Not on this device").padding(.top, StySize.space5)
                // Lazy: there can be thousands, and a plain stack built every one again at each change of the page.
                LazyVStack(alignment: .leading, spacing: StySize.space2) {
                    ForEach(list, id: \.id) { n in notHereRow(n, showFolder: showFolder) }
                }
            }
        }
    }

    /// Brings a note not on this device here, for good or to open it; false means the atrium could not be reached, and it comes at
    /// the next sync.
    private func fetch(_ n: SyncCore.NotHere, keep: Bool, page: Int = 0) {
        guard let api = core.api else { return }
        Task { @MainActor in
            let got = await Task.detached { (try? api.download(n.id)) ?? false }.value
            guard got else {
                model.notice = "The atrium can't be reached. \"\(notHereName(n.path))\" downloads at the next sync."
                return
            }
            if keep { model.notice = "\"\(notHereName(n.path))\" is on this device now." }
            else { openWhenHere = (n.path, page) }
            model.coreChanged() // look at the folder again, so the note's file is found
        }
    }

    private func notHereFolder(_ path: String) -> [String] { path.split(separator: "/").dropLast().map(String.init) }

    private func notHereName(_ path: String) -> String {
        let last = path.split(separator: "/").last.map(String.init) ?? path
        for ext in [".ink", ".md", ".pdf"] where last.lowercased().hasSuffix(ext) { return String(last.dropLast(ext.count)) }
        return last
    }

    private func notHereIn(_ list: [SyncCore.NotHere], _ folder: [String]) -> [SyncCore.NotHere] { list.filter { notHereFolder($0.path) == folder } }

    private func fileAtPath(_ path: String) -> NoteFile? {
        guard let lib = model.lib else { return nil }
        let folder = notHereFolder(path), name = notHereName(path)
        return lib.root.allFiles().first { (f, file) in file.name == name && lib.path(f) == folder }?.1
    }

    private func kindWord(_ kind: String) -> String { kind == "ink" ? "Ink" : kind == "pdf" ? "PDF" : "Markdown" }

    @ViewBuilder private func home(_ lib: Library, now: Int) -> some View {
        let pinnedFolders = lib.pinnedFolders()
        let pinnedFiles = lib.pinnedFiles(ui.filter)
        let recent = lib.recent(6, kind: ui.filter)
        let loose = visible(lib, lib.root.files)
        VStack(alignment: .leading, spacing: StySize.space5) {
            if !pinnedFolders.isEmpty || !pinnedFiles.isEmpty {
                VStack(alignment: .leading, spacing: StySize.space2) {
                    section("Pinned", open: ui.pinnedOpen) { set { ui.pinnedOpen.toggle() } }
                    if ui.pinnedOpen {
                        if !pinnedFolders.isEmpty {
                            subHeading("Pinned folders")
                            FlowLayout { ForEach(pinnedFolders.indices, id: \.self) { i in tile(pinnedFolders[i]) } }
                        }
                        if !pinnedFiles.isEmpty {
                            subHeading("Pinned notes").padding(.top, pinnedFolders.isEmpty ? 0 : StySize.space4)
                            FlowLayout(spacing: StySize.space3, lineSpacing: StySize.space3) {
                                ForEach(pinnedFiles.indices, id: \.self) { i in card(pinnedFiles[i].0, pinnedFiles[i].1, now: now) }
                            }
                        }
                    }
                }
            }
            if !recent.isEmpty {
                VStack(alignment: .leading, spacing: StySize.space2) {
                    section("Recent", open: ui.recentOpen) { set { ui.recentOpen.toggle() } }
                    if ui.recentOpen {
                        ScrollView(.horizontal, showsIndicators: false) {
                            HStack(alignment: .top, spacing: StySize.space3) { ForEach(recent.indices, id: \.self) { i in card(recent[i].0, recent[i].1, now: now) } }
                                .tourTarget("tab.recent")
                                .padding(.vertical, StySize.space2) // room for the cards' shadow
                        }.scrollClipDisabled()
                    }
                }
            }
            if !lib.root.folders.isEmpty {
                VStack(alignment: .leading, spacing: StySize.space2) {
                    section("Folders")
                    grid(folders: lib.root.folders.sorted { $0.name.lowercased() < $1.name.lowercased() }, files: [], now: now)
                        .tourTarget("tab.folders")
                }
            }
            if !loose.isEmpty {
                VStack(alignment: .leading, spacing: StySize.space2) {
                    section("Files")
                    grid(folders: [], files: loose.map { (lib.root, $0) }, now: now)
                }
            }
        }
    }

    /// Folders first, packed close together from the left (not spread over columns as wide as the covers), then the files.
    private func grid(folders: [Folder], files: [(Folder, NoteFile)], now: Int, pages: [ObjectIdentifier: Int] = [:]) -> some View {
        VStack(alignment: .leading, spacing: StySize.space3) {
            if !folders.isEmpty {
                FlowLayout(spacing: gridGap(ui.folderSize), lineSpacing: gridGap(ui.folderSize)) { ForEach(folders.indices, id: \.self) { i in tile(folders[i]) } }
            }
            if !files.isEmpty {
                LazyVGrid(columns: columns, alignment: .leading, spacing: gridGap(ui.noteSize)) {
                    ForEach(files.indices, id: \.self) { i in card(files[i].0, files[i].1, now: now, page: pages[ObjectIdentifier(files[i].1)] ?? 0) }
                }
            }
        }
    }

    /// A heading; with `open` it is an accordion: tap to fold the section up or down.
    private func section(_ text: String, open: Bool? = nil, toggle: @escaping () -> Void = {}) -> some View {
        Button(action: toggle) {
            HStack(spacing: StySize.space1) {
                if let o = open { StyIcon(ic: .chevron, color: Sty.inkMuted, size: 22).rotationEffect(.degrees(o ? 90 : 0)) }
                Text(text).font(StyType.heading).foregroundStyle(Sty.ink)
            }
        }
        .buttonStyle(.plain).disabled(open == nil)
        .accessibilityAddTraits(open == nil ? .isHeader : [.isHeader, .isButton])
    }

    private func subHeading(_ text: String) -> some View {
        Text(text).font(StyType.ui).foregroundStyle(Sty.inkMuted).padding(.leading, StySize.space2)
    }

    // MARK: Cards and tiles

    private func card(_ folder: Folder, _ file: NoteFile, now: Int, page: Int = 0) -> some View {
        CardFace(color: folder.color, file: file, width: noteWidth(ui.noteSize), sub: cardSub(file, now),
                 picked: ui.selecting ? ui.selected.contains { ($0 as AnyObject) === file } : nil,
                 onConflict: ui.selecting ? nil : { model.settling = file }, refresh: model.version)
            .onTapGesture { if ui.selecting { set { ui.toggle(file) } } else { model.show(file, page: page) } }
            .contextMenu {
                if !ui.selecting {
                    if file.contested && !file.missing { Button("Settle conflict") { model.settling = file } }
                    Button("Select") { set { ui.startSelect(file) } }
                    Button(file.pinned ? "Unpin" : "Pin") { set { model.lib?.setPinned(file, !file.pinned) } }
                    if file.hasPages { Button("Cover...") { model.coverFor = file } }
                    Button("Rename") { action = .renameFile(folder, file) }
                    Button("Move to folder") { action = .moveFile(folder, file) }
                    if file.kind == .ink || file.kind == .markdown {
                        let ext = file.kind == .ink ? ".ink" : ".md"
                        Button("Sum up") {
                            model.sumUp(folder, [file], name: file.name, sourceLine: "From [\(file.name)](\((file.name + ext).replacingOccurrences(of: " ", with: "%20")))", api: core.api)
                        }
                        if AudireRecorder.shared.note == nil, let api = core.api, let lib = model.lib {
                            Button("Record into this note") {
                                let rel = (lib.path(folder) + [file.name + ext]).joined(separator: "/")
                                Task { await AudireRecorder.shared.start(core, find: { try await offMain { try api.idForPath(rel) } }) }
                            }
                        }
                    }
                    Button("Delete", role: .destructive) { action = .deleteFile(folder, file) }
                }
            }
            .draggable(lift(file))
            .accessibilityElement(children: .combine)
            .accessibilityAddTraits(.isButton)
    }

    private func tile(_ folder: Folder) -> some View {
        FolderFace(folder: folder, width: folderWidth(ui.folderSize), picked: ui.selecting ? ui.selected.contains { ($0 as AnyObject) === folder } : nil)
            .onTapGesture { set { if ui.selecting { ui.toggle(folder) } else { ui.openFolder = folder } } }
            .contextMenu {
                if !ui.selecting {
                    Button("Select") { set { ui.startSelect(folder) } }
                    Button(folder.pinned ? "Unpin" : "Pin") { set { model.lib?.setPinned(folder, !folder.pinned) } }
                    Button("Change colour") { action = .colourFolder(folder) }
                    Button("Rename folder") { action = .renameFolder(folder) }
                    Button("Move to folder") { action = .moveFolder(folder) }
                    Button("Sum up this folder") { model.sumUp(folder, Array(folder.files), name: folder.name, sourceLine: "From the notes in \(folder.name).", api: core.api) }
                    Button("Delete folder", role: .destructive) { action = .deleteFolder(folder) }
                }
            }
            .overlay { if dropOver == ObjectIdentifier(folder) { StyShape.lg.fill(Sty.honeyTint).overlay { StyShape.lg.strokeBorder(Sty.honeyText, lineWidth: 2) }.allowsHitTesting(false) } }
            .draggable(lift(folder))
            .dropTarget(self, folder)
            .accessibilityElement(children: .combine)
            .accessibilityAddTraits(.isButton)
    }

    // MARK: Dragging onto a folder

    /// Picks up a note or folder: press and hold, then drag it onto a folder (a tile, a crumb or Back) to move it there.
    /// Uses a deterministic token from the item's identity (no @State mutation during view evaluation), so text dragged
    /// from another app moves nothing and re-renders during drag never lose the picked-up item.
    fileprivate func lift(_ file: NoteFile) -> String { "styli-file:\(UInt(bitPattern: ObjectIdentifier(file)))" }
    fileprivate func lift(_ folder: Folder) -> String { "styli-folder:\(UInt(bitPattern: ObjectIdentifier(folder)))" }

    /// What was picked up, dropped on [to]: moved there, as the Move to folder dialog does, with Undo.
    fileprivate func drop(_ tokens: [String], into to: Folder) -> Bool {
        dropOver = nil
        guard let lib = model.lib, let tok = tokens.first, !ui.selecting else { return false }
        if tok.hasPrefix("styli-file:"), let bits = UInt(tok.dropFirst("styli-file:".count)),
           let (from, f) = lib.root.allFiles().first(where: { UInt(bitPattern: ObjectIdentifier($0.1)) == bits }),
           from !== to {
            let old = f.name
            let ok = model.attempt("move it") { try lib.moveFile(from, f, to) }
            if ok {
                let now = f.name
                offerUndo(movedText(lib, old, now, to)) { try lib.putBack(f, was: from, old, now: to, now) }
            }
            return ok
        }
        if tok.hasPrefix("styli-folder:"), let bits = UInt(tok.dropFirst("styli-folder:".count)),
           let f = lib.root.allFolders().first(where: { UInt(bitPattern: ObjectIdentifier($0)) == bits }),
           let from = f.parent, f !== to, from !== to {
            let old = f.name
            var moved = false
            _ = model.attempt("move it") { moved = try lib.moveFolder(f, to) }
            if moved {
                let now = f.name
                offerUndo(movedText(lib, old, now, to)) { try lib.putBack(f, was: from, old, now: to, now) }
            } else if model.notice == nil {
                model.notice = "A folder cannot go inside itself"
            }
            return moved
        }
        return false
    }

    fileprivate func hover(_ folder: Folder, _ over: Bool) {
        let id = ObjectIdentifier(folder)
        dropOver = over ? id : (dropOver == id ? nil : dropOver)
    }

    // MARK: The buttons at the bottom right: a new note and the quick note

    /// On a phone the yellow honey button is Markdown (lines) on the right and ink (stylus) is the plain glass button on
    /// the left; on a tablet the yellow honey button is ink (stylus) and Markdown (lines) is plain. Both open instantly.
    private func buttons(_ lib: Library, _ here: Folder) -> some View {
        let phone = width == .compact
        let top = here === lib.root
        let openMd: () -> Void = {
            if !top { newMarkdown(here); return }
            var made: NoteFile?
            model.attempt("make the quick note") { made = try lib.quickMarkdown() }
            if let f = made { model.show(f) }
        }
        let openInk: () -> Void = {
            var made: NoteFile?
            let look = defaultLook(model.settings)
            if top { model.attempt("make the quick note") { made = try lib.quickNote(look) } }
            else {
                let now = Int(Date().timeIntervalSince1970 * 1000)
                model.attempt("make the note") { made = try lib.newFile(here, quickNoteName(now), look) }
            }
            if let f = made { model.show(f) }
        }
        return HStack(spacing: StySize.space3) {
            if phone {
                // One button on a phone: a tap is a Markdown quick note, a hold offers a handwritten note or today's note.
                Button {
                    if held { held = false; return }
                    tapHaptic()
                    openMd()
                } label: { StyIcon(ic: .lines, color: Sty.onHoney, size: 26).styHoneyFab() }
                .buttonStyle(.plain).accessibilityLabel("New Markdown note")
                .accessibilityAction(named: "New handwritten note") { openInk() }
                .tourTarget("tab.quick")
                .simultaneousGesture(LongPressGesture(minimumDuration: 0.45).onEnded { _ in
                    held = true
                    UIImpactFeedbackGenerator(style: .medium).impactOccurred()
                    holdMenu = true
                })
                .popover(isPresented: $holdMenu, attachmentAnchor: .point(.top), arrowEdge: .bottom) {
                    VStack(alignment: .leading, spacing: 0) {
                        holdRow("New ink note", "pencil.tip") { holdMenu = false; held = false; openInk() }
                        if AppSettingsStore.shared.settings.dailyNotes {
                            Rectangle().fill(Sty.border).frame(height: 1)
                            holdRow("Today's daily note", "calendar") { holdMenu = false; held = false; model.openToday(phone: true) }
                        }
                    }
                    .frame(width: 230)
                    .background(Sty.surface)
                    .presentationCompactAdaptation(.popover)
                    .onDisappear { held = false }
                }
            } else {
                Button { tapHaptic(); openMd() } label: { fab { StyIcon(ic: .lines, size: 26) } }
                    .buttonStyle(.plain).accessibilityLabel("New Markdown note")
                Button {
                    if held { held = false; return }
                    tapHaptic()
                    openInk()
                } label: { StyIcon(ic: .stylus, color: Sty.onHoney, size: 28).styHoneyFab() }
                .buttonStyle(.plain).accessibilityLabel("New handwritten note")
                .tourTarget("tab.quick")
                .simultaneousGesture(holdForToday)
            }
        }
        .padding(.trailing, phone ? cornerMargin(statusColumn) : StySize.space6)
        .padding(.bottom, cornerMargin(statusColumn))
    }

    private func holdRow(_ title: String, _ icon: String, _ act: @escaping () -> Void) -> some View {
        Button(action: act) {
            HStack(spacing: StySize.space3) {
                Image(systemName: icon).font(.system(size: 17, weight: .medium)).foregroundStyle(Sty.ink).frame(width: 22)
                Text(title).font(StyType.body).foregroundStyle(Sty.ink)
                Spacer(minLength: 0)
            }
            .padding(.horizontal, StySize.space4).frame(minHeight: StySize.touch + 4).contentShape(Rectangle())
        }
        .buttonStyle(.plain)
    }

    /// A light tap felt on a new note button.
    private func tapHaptic() { UIImpactFeedbackGenerator(style: .light).impactOccurred() }

    /// Holding the quick note button opens today's note, when daily notes are on.
    private var holdForToday: some Gesture {
        LongPressGesture(minimumDuration: 0.6).onEnded { _ in
            guard AppSettingsStore.shared.settings.dailyNotes else { return }
            held = true
            model.openToday(phone: width == .compact)
        }
    }

    /// A floating button of glass with the honey edge.
    private func fab<C: View>(@ViewBuilder _ icon: () -> C) -> some View {
        let shape = RoundedRectangle(cornerRadius: 18, style: .continuous)
        return icon()
            .frame(width: 60, height: 60)
            .styGlass(in: shape)
            .overlay { shape.strokeBorder(Sty.honeyText, lineWidth: 2) }
    }

    // MARK: Dialogs

    @ViewBuilder private func dialog(_ lib: Library, _ a: LibAction) -> some View {
        let close = { action = nil }
        switch a {
        case let .renameFile(folder, file):
            NameDialog(title: "Rename file", start: file.name, onDismiss: close) { n in
                if clash(n, folder.files.filter { $0 !== file }.map(\.name)) { return }
                close()
                let old = file.name
                if model.attempt("rename it", { try lib.renameFile(folder, file, n) }), file.name != old {
                    let now = file.name
                    offerUndo("Renamed \"\(old)\" to \"\(now)\".") { try lib.putBack(file, was: folder, old, now: folder, now) }
                }
            }
        case let .renameFolder(f):
            NameDialog(title: "Rename folder", start: f.name, onDismiss: close) { n in
                if clash(n, (f.parent?.folders ?? []).filter { $0 !== f }.map(\.name)) { return }
                close()
                let old = f.name
                if model.attempt("rename it", { try lib.renameFolder(f, n) }), f.name != old, let p = f.parent {
                    let now = f.name
                    offerUndo("Renamed \"\(old)\" to \"\(now)\".") { try lib.putBack(f, was: p, old, now: p, now) }
                }
            }
        case let .moveFile(folder, file):
            MoveDialog(lib: lib, exclude: nil, onDismiss: close) { to in
                close()
                let old = file.name
                if model.attempt("move it", { try lib.moveFile(folder, file, to) }), to !== folder {
                    let now = file.name
                    offerUndo(movedText(lib, old, now, to)) { try lib.putBack(file, was: folder, old, now: to, now) }
                }
            }
        case let .moveFolder(f):
            MoveDialog(lib: lib, exclude: f, onDismiss: close) { to in
                close()
                let (from, old) = (f.parent, f.name)
                var moved = false
                model.attempt("move it") { moved = try lib.moveFolder(f, to); if !moved { model.notice = "A folder cannot go inside itself" } }
                if moved, let from, from !== to {
                    let now = f.name
                    offerUndo(movedText(lib, old, now, to)) { try lib.putBack(f, was: from, old, now: to, now) }
                }
            }
        case .moveSelected:
            MoveDialog(lib: lib, exclude: nil, onDismiss: close) { to in close(); moveSelected(lib, to) }
        case let .colourFolder(f):
            DialogCard(title: "Colour for \"\(f.name)\"", onDismiss: close) {
                Swatches(chosen: f.color) { c in
                    let old = f.color
                    f.color = c; close(); model.changed()
                    if old != c { offerUndo("Changed the colour of \"\(f.name)\".") { guard f.color == c else { return false }; f.color = old; return true } }
                }
            } buttons: { Button("Cancel", action: close).buttonStyle(StyButtonStyle()) }
        case let .newFolder(parent):
            NewFolderDialog(onDismiss: close) { name, color in
                if clash(name, parent.folders.map(\.name)) { return }
                close(); if model.attempt("make the folder", { try lib.newFolder(name, color, parent: parent) }) { GettingStarted.shared.complete(.folder) }
            }
        case let .fromTemplate(here):
            TemplateDialog(templates: model.templates(), onDismiss: close) { t, name in
                if clash(name, here.files.map(\.name)) { return }
                close(); model.fromTemplate(t, here, name)
            }
        case .viewOptions:
            ViewOptionsDialog(ui: ui, onChange: { model.changed() }, onDone: close)
        case let .newFile(start):
            NewFileDialog(lib: lib, start: start, look: defaultLook(model.settings), onDismiss: close) { name, folder, look in
                if clash(name, folder.files.map(\.name)) { return }
                close()
                var made: NoteFile?
                model.attempt("make the note") { made = try lib.newFile(folder, name, look) }
                if let f = made { model.show(f) }
            }
        case let .newMarkdown(folder):
            Color.clear.onAppear { close(); newMarkdown(folder) }
        case .deleteFile, .deleteFolder, .deleteSelected:
            let items = deleteItemsOf(a)
            DialogCard(title: deleteTitle(a), onDismiss: close) {
                Text(deleteMessage(items)).font(StyType.body).foregroundStyle(Sty.ink)
            } buttons: {
                Button("Cancel", action: close).buttonStyle(StyButtonStyle())
                Button("Delete everywhere") { close(); delete(items, .everywhere) }
                    .buttonStyle(StyButtonStyle()).disabled(!(paired && canDeleteEverywhere(items, core.status.notebooks)))
                Button("Delete from this device") { close(); delete(items, .thisDevice) }.buttonStyle(DangerButtonStyle())
            }
        }
    }

    /// Moves every selected thing into `to`; any the disk refuses are left as they were and counted in one message.
    private func moveSelected(_ lib: Library, _ to: Folder) {
        let items = ui.selected
        var done = 0, refused = 0
        var why: String?
        var back: [() throws -> Bool] = [] // undo of each one that moved
        for x in items {
            do {
                if let f = x as? NoteFile {
                    if let from = model.folder(of: f), from !== to {
                        let old = f.name
                        try lib.moveFile(from, f, to)
                        let now = f.name
                        back.append { try lib.putBack(f, was: from, old, now: to, now) }
                    }
                } else if let f = x as? Folder, let from = f.parent {
                    let old = f.name
                    if try !lib.moveFolder(f, to) { refused += 1 } else if from !== to {
                        let now = f.name
                        back.append { try lib.putBack(f, was: from, old, now: to, now) }
                    }
                }
                done += 1
            } catch { why = LibraryModel.message(error) }
        }
        ui.stopSelect(); model.changed()
        if let why { model.notice = "Moved \(done) of \(items.count). Could not do the rest: \(why)" } else if refused > 0 { model.notice = "A folder cannot go inside itself" } else if !back.isEmpty {
            offerUndo("Moved \(back.count == 1 ? "1 item" : "\(back.count) items") to \(placeName(lib, to)).") {
                var all = true
                for b in back.reversed() { if try !b() { all = false } }
                return all
            }
        }
    }

    // MARK: Deleting (always says where it reaches; it goes to the trash first)

    /// Delete everywhere needs the atrium, and the core's trash wired to the vault (until then everything goes to this device's trash).
    private var paired: Bool { core.status.paired && model.vault?.coreTrash != nil }

    private func deleteItemsOf(_ a: LibAction) -> [Any] {
        switch a {
        case let .deleteFile(_, f): return [f]
        case let .deleteFolder(f): return [f]
        case .deleteSelected: return ui.selected
        default: return []
        }
    }

    private func deleteTitle(_ a: LibAction) -> String {
        switch a {
        case let .deleteFile(_, f): return "Delete \"\(f.name)\"?"
        case let .deleteFolder(f): return "Delete the folder \"\(f.name)\" and everything in it (\(f.allFiles().count) file(s))?"
        case .deleteSelected: return "Delete \(ui.selected.count) selected item(s)?"
        default: return ""
        }
    }

    private func deleteMessage(_ items: [Any]) -> String {
        if paired && !canDeleteEverywhere(items, core.status.notebooks) {
            return "Only Markdown files sync for now, so this can only be deleted from this device. It goes to the trash first, so you can bring it back."
        }
        if paired {
            return "From this device only: it is removed here once the atrium has this exact version, and stays on the atrium. Everywhere: it goes to the trash here and on the atrium, and on your other devices when they sync. Either way it goes to the trash first, so you can bring it back."
        }
        return "It goes to the trash on this device first, so you can bring it back. \"Delete everywhere\" is not available until this device is paired with an atrium."
    }

    /// Nothing is cleared until the core has answered; a refusal leaves the rest as it was and says why.
    private func delete(_ items: [Any], _ scope: DeleteScope) {
        guard let lib = model.lib else { return }
        let files = items.flatMap { x -> [NoteFile] in (x as? NoteFile).map { [$0] } ?? ((x as? Folder)?.allFiles().map { $0.1 } ?? []) }
        let name = (items.first as? NoteFile)?.name ?? (items.first as? Folder)?.name ?? ""
        // The snappy rule: the page believes the delete at once (select mode closes, the cards go) and the work catches
        // up behind it. The files come back if the disk refuses, and the undo toast is as before.
        ui.hidden.append(contentsOf: files)
        if ui.selecting { ui.stopSelect() }
        model.changed()
        Task { @MainActor in
            let got = await model.trashWork { lock, onUI in try deleteItems(lib, items, scope, lock, onUI: onUI) }
            ui.hidden.removeAll { h in files.contains { f in f === h } }
            let why: String?
            do { why = try got.get() } catch { why = LibraryModel.message(error) }
            model.changed()
            if let why { model.notice = "Not everything was deleted. \(why)"; return }
            let what = items.count == 1 ? "\"\(name)\"" : "\(items.count) items"
            let text = scope == .everywhere ? "Moved \(what) to the trash everywhere." : "Moved \(what) to the trash on this device."
            let trashed = lib.trash.filter { t in files.contains { $0 === t.file } }
            if trashed.isEmpty { model.notice = text } else { model.say(text) { model.restore(trashed) } }
        }
    }

    // MARK: Undo

    /// Says "\"name\" already exists here" and answers true if [n] is one of [names] (the dialog then stays open).
    private func clash(_ n: String, _ names: [String]) -> Bool {
        guard Library.taken(n, names) else { return false }
        model.notice = "\"\(n.trimmingCharacters(in: .whitespacesAndNewlines))\" already exists here. Try another name."
        return true
    }

    /// Shows [text] with Undo, which runs [putBack]; that answers false when the thing has changed since, and then nothing is undone.
    private func offerUndo(_ text: String, _ putBack: @escaping () throws -> Bool) {
        model.say(text) {
            model.attempt("undo it") { if try !putBack() { model.notice = "It has changed since, so it was left as it is." } }
        }
    }

    private func placeName(_ lib: Library, _ f: Folder) -> String { lib.path(f).last ?? "Tabularium" }

    /// "\"Plan\" moved to Ideas.", saying so when a clash gave it a new name.
    private func movedText(_ lib: Library, _ old: String, _ now: String, _ to: Folder) -> String {
        old == now ? "\"\(old)\" moved to \(placeName(lib, to))." : "\"\(old)\" moved to \(placeName(lib, to)) as \"\(now)\", since that name was taken there."
    }

    /// Changes LibUi (a plain class) and draws again.
    private func set(_ change: () -> Void) { change(); model.changed() }
}

/// The red button of a screen (a delete).
struct DangerButtonStyle: ButtonStyle {
    @Environment(\.isEnabled) private var enabled
    func makeBody(configuration: Configuration) -> some View {
        configuration.label.font(StyType.ui).foregroundStyle(Color.white)
            .padding(.horizontal, StySize.space4).frame(minHeight: StySize.touch)
            .stySoft(in: StyShape.md, fill: Sty.danger, edge: Sty.danger, sunk: configuration.isPressed)
            .opacity(enabled ? 1 : 0.5)
            .offset(y: configuration.isPressed ? 1 : 0)
            .animation(styMotion(configuration.isPressed ? nil : .spring(duration: 0.25)), value: configuration.isPressed) // as StyButtonStyle
            .contentShape(StyShape.md)
    }
}

/// Where the Tabularium's menu button is, for placing its pop-out.
private struct MenuAnchor: PreferenceKey {
    static var defaultValue: Anchor<CGRect>? = nil
    static func reduce(value: inout Anchor<CGRect>?, nextValue: () -> Anchor<CGRect>?) { value = value ?? nextValue() }
}

/// On the library: asks once a run whether to follow a new atrium that another device confirmed (AtriumMove.kt's AtriumMovedPrompt).
private struct AtriumMovedPrompt: View {
    @EnvironmentObject private var core: CoreBridge
    @State private var move = AtriumMove.NONE
    @State private var notNow = false
    @State private var said: String?

    var body: some View {
        let st = core.status
        ZStack {
            Color.clear
                .alert("Follow your new atrium?", isPresented: Binding(get: { !notNow && move.asks }, set: { if !$0 { notNow = true } })) {
                    Button("Follow") {
                        notNow = true
                        Task {
                            let err = await core.followMovedAtrium()
                            said = err.map { "Not followed: \($0). Try again in Settings, Sync." } ?? "This device now syncs with the new atrium."
                        }
                    }
                    Button("Not now", role: .cancel) { notNow = true }
                } message: {
                    if let o = move.offer { Text(AtriumMove.followText(o) + " This device keeps its notes and sends the new atrium anything it lacks.") }
                }
            Color.clear
                .alert(said ?? "", isPresented: Binding(get: { said != nil }, set: { if !$0 { said = nil } })) { Button("OK") { said = nil } }
        }
        .allowsHitTesting(false)
        .task(id: "\(st.paired)|\(st.lastSync)|\(st.error)") { if st.paired { move = await core.atriumMove() } }
    }
}

private extension View {
    /// Makes this a place to drop a dragged note or folder, which then moves into [folder].
    func dropTarget(_ lib: LibraryView, _ folder: Folder) -> some View {
        dropDestination(for: String.self) { tokens, _ in lib.drop(tokens, into: folder) } isTargeted: { lib.hover(folder, $0) }
    }
}

extension LibraryView {
    /// A new Markdown note: no name to ask for. It opens on its "# " title line, and what is typed there names it on the way out.
    func newMarkdown(_ folder: Folder) {
        guard let lib = model.lib else { return }
        var made: NoteFile?
        _ = model.attempt("make the file") { made = try lib.addFile(folder, "Untitled", .markdown) }
        if let f = made { model.show(f) }
    }
}

/// PDFs picked in the library, waiting for "Add the PDF as".
struct PdfChoice {
    let urls: [URL]
    let into: Folder
    let presets: [PdfPreset]
}

/// Why a search by meaning found nothing to show, for the person.
struct MeaningRefusal: Error { let text: String }

/// Keeps each folder's place in the Tabularium's one scroll view: leaving a folder remembers how far down it was, and
/// coming back to it (a swipe or the back button) puts it there again instead of at the top; a folder opened for the
/// first time starts at the top. iOS 18 and later; on iOS 17 the list starts at the top as before.
private struct FolderScrollMemory: ViewModifier {
    let key: ObjectIdentifier
    @Binding var saved: [ObjectIdentifier: CGFloat]
    var live = true

    func body(content: Content) -> some View {
        if #available(iOS 18.0, *) {
            if live { content.modifier(FolderScrollMemory18(key: key, saved: $saved)) } else { content.modifier(OpenedAt18(y: saved[key] ?? 0)) }
        } else {
            content
        }
    }
}

/// The copy behind a swipe: opened at the place its folder was left, and never moving it.
@available(iOS 18.0, *)
private struct OpenedAt18: ViewModifier {
    let y: CGFloat
    @State private var position: ScrollPosition

    init(y: CGFloat) {
        self.y = y
        _position = State(initialValue: y > 0 ? ScrollPosition(point: CGPoint(x: 0, y: y)) : ScrollPosition(edge: .top))
    }

    func body(content: Content) -> some View { content.scrollPosition($position) }
}

/// Applies `change` only to the page in use, not to the copy behind a swipe.
private struct LiveOnly<V: View>: ViewModifier {
    let live: Bool
    let change: (AnyView) -> V
    init(live: Bool, _ change: @escaping (AnyView) -> V) { self.live = live; self.change = change }
    func body(content: Content) -> some View {
        if live { change(AnyView(content)) } else { content }
    }
}

@available(iOS 18.0, *)
private struct FolderScrollMemory18: ViewModifier {
    let key: ObjectIdentifier
    @Binding var saved: [ObjectIdentifier: CGFloat]
    @State private var position = ScrollPosition(edge: .top)
    @State private var y: CGFloat = 0

    func body(content: Content) -> some View {
        content
            .scrollPosition($position)
            .onScrollGeometryChange(for: CGFloat.self) { $0.contentOffset.y + $0.contentInsets.top } action: { _, v in y = max(0, v) }
            .onChange(of: key) { old, new in
                saved[old] = y
                var t = Transaction()
                t.disablesAnimations = true
                withTransaction(t) {
                    if let back = saved[new], back > 0 { position.scrollTo(y: back) } else { position.scrollTo(edge: .top) }
                }
            }
    }
}
