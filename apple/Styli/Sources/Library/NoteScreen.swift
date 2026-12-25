// Untested: written on Linux from MainActivity.kt (the open note, MissingNote, NoteMessage) and ToolRail.kt (NoteHeader); not compiled until it is built on a Mac.
import PhotosUI
import StyliKit
import SwiftUI
import UniformTypeIdentifiers

/// The open ink note: the page with its tool rail, or why it cannot show yet (its pages being read, unreadable, or gone).
struct NoteScreen: View {
    let file: NoteFile
    @EnvironmentObject private var model: LibraryModel

    var body: some View {
        _ = model.version
        return Group {
            if file.missing {
                MissingNote(file: file) { model.closeNote() }
            } else if let nb = file.notebook {
                // A new canvas for each file, so it starts on that file's own pages.
                let startPage = model.openPage?.0 === file ? (model.openPage?.1 ?? 0) : 0
                InkScreen(file: file, notebook: nb, settings: model.settings, initialPage: startPage) { model.closeNote() }.id(ObjectIdentifier(file))
            } else if let why = file.loadError {
                NoteMessage(text: "This note could not be read, so it is left exactly as it is: \(why)") { model.closeNote() }
            } else {
                NoteMessage(text: "Opening…") { model.closeNote() }
            }
        }
    }
}

/// Shown in place of a note while its pages are read, or if they cannot be.
private struct NoteMessage: View {
    let text: String
    let onBack: () -> Void

    var body: some View {
        VStack(alignment: .leading, spacing: 0) {
            IconBtn("Back to the Tabularium", MoreIcons.back, action: onBack).padding(StySize.space3)
            Text(text).font(StyType.body).foregroundStyle(Sty.inkMuted).multilineTextAlignment(.center)
                .padding(StySize.space6).frame(maxWidth: .infinity, maxHeight: .infinity)
        }
        .background(Sty.surface.ignoresSafeArea())
    }
}

/// A note whose folder was taken away outside the app: it can be written back from what the app still holds, or forgotten.
private struct MissingNote: View {
    let file: NoteFile
    let close: () -> Void
    @EnvironmentObject private var model: LibraryModel

    var body: some View {
        let folder = model.folder(of: file)
        // One card alone on the screen: centred, at the focal level, with its heading, text and buttons centred (design system).
        VStack(spacing: 0) {
            Text("\"\(file.name)\" is missing").font(StyType.heading).foregroundStyle(Sty.ink)
            Text("Its files are no longer in the Tabularium folder: something outside Styli moved or deleted them. Nothing was deleted by the app. "
                + (file.notebook != nil ? "Styli still holds the note, so you can write it back." : "Styli had not read it yet, so it cannot be written back."))
                .font(StyType.body).foregroundStyle(Sty.inkMuted).padding(.vertical, StySize.space4)
            FlowLayout(spacing: StySize.space3, lineSpacing: StySize.space3) {
                if file.notebook != nil, let folder {
                    Button("Put it back") {
                        guard let lib = model.lib, let vault = model.vault else { return }
                        if let why = vault.putBack(lib, folder, file) { model.notice = "Could not put it back: \(why)" }
                        model.changed()
                    }.buttonStyle(StyButtonStyle(primary: true))
                }
                Button("Forget it on this device") {
                    if let folder, let lib = model.lib { model.attempt("forget it") { try lib.forget(folder, file) } }
                    model.changed(); close()
                }.buttonStyle(StyButtonStyle())
                Button("Close", action: close).buttonStyle(StyButtonStyle())
            }
        }
        .multilineTextAlignment(.center)
        .padding(StySize.space6)
        .frame(maxWidth: 560)
        .stySurface(in: StyShape.lg, depth: .focal)
        .padding(StySize.space6)
        .frame(maxWidth: .infinity, maxHeight: .infinity)
        .background(Sty.bg.ignoresSafeArea())
    }
}

/// The page and its tool rail. The rail docks on the side the Settings say; on a compact width it is a bottom bar.
private struct InkScreen: View {
    let file: NoteFile
    let notebook: Notebook
    let onBack: () -> Void
    @StateObject private var rail: RailState
    @Environment(\.horizontalSizeClass) private var width
    @State private var popSize = CGSize.zero
    @State private var exported: Exported?
    @State private var exportError: String?
    @AppStorage("styli.ink.bottomTucked") private var tucked = false // the page bar and converted text tucked to one arrow, in every ink note
    @State private var sheet: SheetHeight = UserDefaults.standard.bool(forKey: "styliSheet") ? .half : .closed // the converted-text sheet under the page (CI's screenshots open it)
    @EnvironmentObject private var model: LibraryModel
    @EnvironmentObject private var core: CoreBridge
    @AppStorage("phoneRail") private var phoneRail = RailSide.bottom.rawValue // a phone's own toolbar position (Settings), bottom at first
    @State private var full = false // full screen: the page alone, with a button to come back
    @State private var addOpen = false // the header's "Add to this page" card
    @State private var pickingImage = false
    @State private var photo: PhotosPickerItem?
    @State private var camera = false
    @State private var pickingPdf = false
    @State private var convert: ConvertController? // "Convert now" and the reader's progress, made when the screen shows
    // The sheet's "Note" view (ToolRail.kt's ConvertedSheet): sticky notes and to-dos, related notes, versions, the AI switches.
    @State private var cards: FolderCards?
    @State private var related: RelatedController<NoteFile>?
    @State private var versions: VersionsController?
    @State private var aiFlags: AiFlagsController?
    @State private var converted: String? // the text the reader wrote, read while the sheet is open
    @State private var spoken: (Int, ConvertState.Stamp?)? // the page and file VoiceOver's description was made from
    @State private var highlights: [HighlightRow] = []

    let cover: CoverEdit? // set when this is the cover editor: the page is the note's cover
    let initialPage: Int // 1-based page from a search hit, to jump to on open (0 for default)
    @State private var coverName: String? // naming a cover design to save (the cover editor only)
    @State private var renaming: String? // the new name being typed, after a tap on the note's name
    @State private var inkOffer = 0 // strokes of handwriting printed in this note's PDF, offered once on first open (E3)

    init(file: NoteFile, notebook: Notebook, settings: AppSettings, cover: CoverEdit? = nil, initialPage: Int = 0, onBack: @escaping () -> Void) {
        self.file = file
        self.notebook = notebook
        self.cover = cover
        self.initialPage = initialPage
        self.onBack = onBack
        let r = RailState(settings: settings, file: file)
        r.noPictures = cover != nil
        _rail = StateObject(wrappedValue: r)
    }

    @State private var railDrag: CGPoint? // where the held toolbar is being dragged, in the note screen
    @State private var screenSize: CGSize = .zero
    @ObservedObject private var settingsStore = AppSettingsStore.shared // a toolbar moved here redraws the screen

    @ViewBuilder private func railDropHints(_ p: CGPoint) -> some View {
        let to = nearestEdge(p)
        let edges: [RailSide] = width == .compact ? [.top, .bottom] : RailSide.allCases
        ZStack {
            ForEach(edges, id: \.self) { e in
                let on = e == to
                RoundedRectangle(cornerRadius: 10, style: .continuous)
                    .fill(on ? Sty.honey.opacity(0.35) : Sty.raise.opacity(0.5))
                    .overlay { RoundedRectangle(cornerRadius: 10, style: .continuous).strokeBorder(on ? Sty.honey : Sty.borderStrong, style: StrokeStyle(lineWidth: on ? 2 : 1, dash: on ? [] : [5, 4])) }
                    .frame(width: e.vertical ? 52 : nil, height: e.vertical ? nil : 44)
                    .frame(maxWidth: .infinity, maxHeight: .infinity, alignment: e == .left ? .leading : e == .right ? .trailing : e == .top ? .top : .bottom)
                    .padding(6)
                    .animation(styMotion(.easeOut(duration: 0.15)), value: on)
            }
            Capsule().fill(Sty.surface).overlay { Capsule().strokeBorder(Sty.borderStrong, lineWidth: 1) }
                .frame(width: to.vertical ? 44 : 160, height: to.vertical ? 160 : 44)
                .shadow(color: .black.opacity(0.18), radius: 10, y: 4)
                .position(p)
                .animation(styMotion(.spring(duration: 0.25)), value: to.vertical)
        }
        .allowsHitTesting(false)
        .accessibilityHidden(true)
    }

    /// The edge a dragged toolbar goes to: the one nearest the finger (a phone's toolbar only along the top or bottom,
    /// as Settings offers there, so the page keeps its width).
    private func nearestEdge(_ p: CGPoint) -> RailSide {
        let w = max(screenSize.width, 1), h = max(screenSize.height, 1)
        let d: [(RailSide, CGFloat)] = [(.top, p.y), (.bottom, h - p.y), (.left, p.x), (.right, w - p.x)]
        let allowed = width == .compact ? d.filter { !$0.0.vertical } : d
        return allowed.min { $0.1 < $1.1 }?.0 ?? side
    }

    private var side: RailSide {
        // The Settings screen's place (AppSettingsStore), which a drag of the toolbar also sets; a phone keeps its own.
        RailSide(rawValue: width == .compact ? phoneRail : settingsStore.settings.rail) ?? (width == .compact ? .bottom : .left)
    }

    var body: some View {
        let canvas = NoteCanvas(notebook: notebook, controller: rail.controller)
            .anchorPreference(key: RailAnchors.self, value: .bounds) { ["canvas": $0] }
            .overlay { SelectionBar(rail: rail, controller: rail.controller) }
        // Hold the toolbar, then drag it to the top, bottom or a side to move it there (as in Samsung Notes); the place
        // is kept as Settings keeps it, a phone's on its own.
        let bar = ToolRail(rail: rail, controller: rail.controller, side: side).tourTarget("ink.rail")
            .opacity(railDrag == nil ? 1 : 0.35)
            .simultaneousGesture(
                LongPressGesture(minimumDuration: 0.35)
                    .sequenced(before: DragGesture(minimumDistance: 0, coordinateSpace: .named("noteScreen")))
                    .onChanged { v in
                        switch v {
                        case .first(true):
                            if railDrag == nil { UIImpactFeedbackGenerator(style: .medium).impactOccurred(); rail.open = nil }
                        case .second(true, let d?):
                            railDrag = d.location
                        default: break
                        }
                    }
                    .onEnded { v in
                        defer { withAnimation(styMotion(.spring(duration: 0.3))) { railDrag = nil } }
                        guard case .second(true, let d?) = v else { return }
                        let to = nearestEdge(d.location)
                        guard to != side else { return }
                        UIImpactFeedbackGenerator(style: .light).impactOccurred()
                        withAnimation(styMotion(.spring(duration: 0.34, bounce: 0.12))) {
                            if width == .compact { phoneRail = to.rawValue } else { AppSettingsStore.shared.change { $0.rail = to.rawValue } }
                        }
                    }
            )
        // The page with its page bar underneath and the zoom pill over its bottom (a phone has no page bar).
        // Over the page's bottom, as on the tablet: the zoom pill, then the page bar and the converted-text sheet (not on a phone).
        let page = GeometryReader { g in
            canvas.overlay(alignment: .bottom) {
                VStack(spacing: 0) {
                    // A phone: the folder panel's arrow in the bottom left corner, on top of the page bar and the sheet, never under them;
                    // the zoom bar beside it. The row fills the width, so the arrow stays in the corner while the zoom bar is hidden.
                    HStack(alignment: .bottom, spacing: 0) {
                        if width == .compact && !full { FolderArrowButton().padding(StySize.space3) }
                        ZoomPill(controller: rail.controller, onFull: full ? nil : { rail.open = nil; addOpen = false; full = true })
                            .tourTarget("ink.zoom")
                            .frame(maxWidth: .infinity)
                    }
                    .frame(maxWidth: .infinity, alignment: .leading)
                    if cover == nil && !full && tucked { // tucked away: only the arrow that brings it back
                        // The whole squircle is the button (not only the arrow drawn in it), and it sits clear of the home bar.
                        Button { tucked = false } label: {
                            SvgIcon(d: "M6 15l6-6 6 6").frame(width: 20, height: 20).styThemedButton()
                        }
                        .buttonStyle(.plain)
                        .accessibilityLabel("Show the page bar and converted text")
                        .frame(maxWidth: .infinity, alignment: .trailing)
                        .padding(.trailing, StySize.space3)
                        .padding(.bottom, StySize.space4 + max(g.safeAreaInsets.bottom, KeyboardWatch.homeInset))
                    } else if cover == nil && !full { // the cover editor has one page and nothing to convert; full screen is the page and its tools
                        PageBar(controller: rail.controller).tourTarget("ink.pages")
                        ConvertedSheet(height: $sheet, highlights: highlights, text: converted, ended: false, hasNote: cards != nil,
                                       onOpenNote: { if let r = related { Task.detached { r.load() } } },
                                       onGo: { h in rail.controller.with { $0.showPage(h.page) } },
                                       note: { noteView }, screenHeight: g.size.height, bottomInset: g.safeAreaInsets.bottom,
                                       onTuck: { tucked = true })
                            .tourTarget("ink.converted")
                    }
                }
                // One piece: the sheet, the page bar and the zoom bar and arrow on top move together, never one after the other.
                .animation(styMotion(.spring(duration: 0.3)), value: sheet)
                .animation(styMotion(.spring(duration: 0.3)), value: tucked)
            }
        }
        // The page and its sheet reach the bottom edge (the sheet keeps its text clear of the home bar), unless the toolbar
        // sits there; a toolbar at the side keeps its buttons above the home bar.
        .ignoresSafeArea(.container, edges: side != .bottom ? .bottom : [])
        let screen = VStack(spacing: 0) {
            if !full { Group { if let cover { coverHeader(cover) } else { header } }.zIndex(1) } // its buttons' shadows fall over the page, not under it
            Group {
                switch side {
                case .left: HStack(spacing: 0) { bar; page }
                case .right: HStack(spacing: 0) { page; bar }
                case .top: VStack(spacing: 0) { bar; page }
                case .bottom: VStack(spacing: 0) { page; bar }
                }
            }
            .overlayPreferenceValue(RailAnchors.self) { anchors in
                GeometryReader { g in popout(anchors, g) }
            }
        }
        // The keyboard (renaming the note, naming a clip) covers the screen instead of pushing the page and its bars up.
        .ignoresSafeArea(.keyboard)
        .coordinateSpace(name: "noteScreen")
        .background(GeometryReader { g in Color.clear.onAppear { screenSize = g.size }.onChange(of: g.size) { _, v in screenSize = v } })
        // While the toolbar is held: where it can go, the nearest edge lit in honey, and the bar under the finger.
        .overlay { if let p = railDrag { railDropHints(p) } }
        // Over the page, under the header, while the reader converts this notebook; drawing stays possible around it.
        .overlay(alignment: .top) {
            if let c = convert?.conv, c.converting, !full {
                ConvertBar(c: c, canCancel: !(convert?.busy ?? true)) { runConvert { $0.cancel() } }
                    .padding(.top, 60 + StySize.space2).padding(.horizontal, StySize.space2)
            }
        }
        .overlay(alignment: .topTrailing) {
            if full {
                IconBtn("Exit full screen", "M4 14h6v6M20 10h-6V4M14 10l7-7M3 21l7-7") { full = false }
                    .stySurface(in: StyShape.md, depth: .card).padding(16)
            } else if addOpen {
                ZStack(alignment: .topTrailing) {
                    Color.clear.contentShape(Rectangle()).onTapGesture { addOpen = false }.accessibilityHidden(true)
                    AddCard(onImage: { addOpen = false; pickingImage = true },
                            onCamera: { addOpen = false; if CameraPicker.available { camera = true } else { model.notice = "The camera could not be opened" } },
                            onPdf: { addOpen = false; pickingPdf = true })
                        .padding(.top, 64).padding(.trailing, 8)
                }
            }
        }
        .overlay(alignment: .top) {
            ChooseBar(controller: rail.controller) { export($0) }.padding(.top, full ? StySize.space3 : 60)
        }
        .overlay { EditorTourOverlay(kind: .ink) } // "See the ink editor": its tour, over the real screen
        .task { if cover == nil { try? await Task.sleep(for: .milliseconds(450)); EditorTour.shared.startIfExpected(.ink) } } // once the page has settled
        .sheet(item: $exported) { e in ShareSheet(items: [e.url]) }
        .modifier(DataWindows(controller: rail.controller))
        .alert(exportError ?? "", isPresented: Binding(get: { exportError != nil }, set: { if !$0 { exportError = nil } })) { Button("OK") { exportError = nil } }
        .alert("This PDF has handwriting", isPresented: Binding(get: { inkOffer > 0 }, set: { if !$0 { inkOffer = 0 } })) {
            Button("Make it editable") { inkOffer = 0; model.makePdfInkEditable(file, rail.controller) }
            Button("Not now", role: .cancel) { inkOffer = 0 }
        } message: {
            Text("Make it editable, so you can move, change and erase it? The PDF itself is kept as it is, and undo on a page puts it back.")
        }
        // A PDF note whose pages still show handwriting printed in the PDF: offered once per note, on first open (E3).
        .task {
            if initialPage > 0 {
                model.openPage = nil
                try? await Task.sleep(for: .milliseconds(50))
                rail.controller.with { v in
                    let order = v.readingOrder()
                    if initialPage <= order.count { v.showPage(order[initialPage - 1]) }
                }
            }
            if cover != nil || PdfInkAsked.asked(file) { return }
            try? await Task.sleep(for: .seconds(1)) // the canvas is made first
            if rail.controller.pdfSources.isEmpty { return }
            let n = await model.pdfInkShown(file, rail.controller)
            PdfInkAsked.mark(file)
            if n > 0 { inkOffer = n }
        }
        .background(Sty.bg.ignoresSafeArea())
        .onChange(of: rail.open) { popSize = .zero }
        .task { while !Task.isCancelled { try? await Task.sleep(for: .seconds(1)); rail.keep(file) } } // the pens are changed from the menus: keep them
        // The converted text and the highlights, looked at every 2 s (a stat and a small file, off the main thread).
        .task {
            while !Task.isCancelled {
                if sheet != .closed, let dir = LibraryModel.disk(file) { converted = await Task.detached { ConvertState.readText(dir) }.value }
                // VoiceOver's description of the canvas: the page on show (numbered in grid order, as the reader does) and its text.
                if let dir = LibraryModel.disk(file) {
                    let grid = notebook.pages.sorted { ($0.page.row, $0.page.col) < ($1.page.row, $1.page.col) }
                    let n = (grid.firstIndex { $0 === notebook.current } ?? 0) + 1
                    let f = ConvertState.markdownOf(dir), stamp = ConvertState.stampOf(f)
                    if spoken?.0 != n || spoken?.1 != stamp {
                        spoken = (n, stamp)
                        let md = await Task.detached { f.flatMap { try? MarkdownDoc.read($0) } ?? "" }.value
                        rail.controller.describe(CoreBridge.pageDescription(md, n, grid.count))
                    }
                }
                let h = rail.controller.read { $0.highlightList() } ?? []
                if h != highlights { highlights = h }
                try? await Task.sleep(for: .seconds(2))
            }
        }
        .alert("Clip name", isPresented: Binding(get: { rail.naming != nil }, set: { if !$0 { rail.naming = nil } })) {
            TextField("Name", text: $rail.nameText)
            Button("Cancel", role: .cancel) { rail.naming = nil }
            Button("Save") { if let c = rail.naming { rail.shelf?.rename(c, rail.nameText) }; rail.naming = nil }
        }
        .alert("Rename note", isPresented: Binding(get: { renaming != nil }, set: { if !$0 { renaming = nil } })) {
            TextField("Name", text: Binding(get: { renaming ?? "" }, set: { renaming = $0 }))
            Button("Cancel", role: .cancel) { renaming = nil }
            Button("Rename") {
                let n = renaming ?? ""; renaming = nil
                if !n.trimmingCharacters(in: .whitespaces).isEmpty && n != file.name { rail.keep(file); model.renameNote(file, n) }
            }
        }
        .alert("Save as a cover design", isPresented: Binding(get: { coverName != nil }, set: { if !$0 { coverName = nil } })) {
            TextField("Name", text: Binding(get: { coverName ?? "" }, set: { coverName = $0 }))
            Button("Cancel", role: .cancel) { coverName = nil }
            Button("Save") { if let n = coverName { _ = cover?.controls.shelf.add(n, notebook.current) }; coverName = nil }
        }
        .styDialog(isPresented: $rail.pageSettings) {
            if let c = rail.controller.pageChoice() {
                PageSettingsSheet(choice: c, dark: rail.controller.darkPage, saved: rail.list(\.penSaved),
                                  onChange: { rail.controller.applyPage($0, all: $1) },
                                  onUseForNew: { c in
                                      let s = rail.settings
                                      s.newTemplate = c.template.rawValue
                                      s.newPaper = PageSizes.Paper.allCases.firstIndex(of: c.paper ?? .a4) ?? s.newPaper
                                      s.newLandscape = c.landscape
                                      s.newColor = Int(c.color)
                                      rail.bump()
                                  },
                                  onDismiss: { rail.pageSettings = false },
                                  coverMode: cover != nil,
                                  onEyedropper: {
                                      // As the tablet: the dialog closes, the next touch picks the colour, and the page gets it.
                                      rail.pageSettings = false
                                      rail.eyedrop { c in
                                          guard var ch = rail.controller.pageChoice() else { return }
                                          ch.color = c
                                          rail.controller.applyPage(ch, all: false)
                                          rail.pageSettings = true // back to the dialog, as on the tablet
                                      }
                                  })
            }
        }
        .styDialog(isPresented: $rail.tableDialog) {
            TableSizeSheet(rows: rowsBinding, cols: colsBinding) { rail.tableDialog = false }
        }
        .styDialog(isPresented: Binding(get: { rail.picking != 0 }, set: { if !$0 { rail.picking = 0 } })) {
            let code = rail.picking
            let p = rail.palette(code)
            PaletteSheet(title: p.title, palette: p.colours, chosen: p.chosen, text: p.text, onPick: { c in
                rail.applyColour(code, c)
                rail.picking = 0
            }, onClose: { rail.picking = 0 })
        }
        addAndConvert(screen)
    }

    /// The add card's pickers and the atrium-backed parts (Convert now, the sheet's Note view): split from body so it type-checks in time.
    private func addAndConvert<V: View>(_ content: V) -> some View {
        content
        .photosPicker(isPresented: $pickingImage, selection: $photo, matching: .images)
        .onChange(of: photo) { _, item in
            guard let item else { return }
            photo = nil
            Task {
                let ext = item.supportedContentTypes.first?.preferredFilenameExtension ?? "jpg"
                guard let data = try? await item.loadTransferable(type: Data.self) else { model.notice = "That photo could not be added"; return }
                if !rail.controller.insertPicture(data, ext) { model.notice = "That file could not be read as a picture" }
            }
        }
        .fullScreenCover(isPresented: $camera) {
            CameraPicker { data in
                camera = false
                if let data, !rail.controller.insertPicture(data, "jpg") { model.notice = "That photo could not be added" }
            }
            .ignoresSafeArea()
        }
        .fileImporter(isPresented: $pickingPdf, allowedContentTypes: [.pdf]) { result in
            switch result {
            case .success(let url): model.addPdfPages(url, to: file, rail.controller)
            case .failure(let e): model.notice = e.localizedDescription
            }
        }
        // The reader's progress on this notebook, followed while it is open (ConvertController.poll), off the main thread:
        // it asks the atrium, which can be slow.
        .task {
            if cover != nil { return } // a cover is not converted, synced on its own or related to anything
            let api = core.api, m = model, f = file
            let c = ConvertController(core: { api }, root: m.root ?? URL(fileURLWithPath: "/"), folder: { LibraryModel.disk(f) },
                                      save: { DispatchQueue.main.sync { MainActor.assumeIsolated { m.saveOpen() } } },
                                      notice: { msg in DispatchQueue.main.async { m.notice = msg } })
            convert = c
            rail.shelf = m.clips; rail.controller.with { $0.shelf = m.clips } // one shelf for every note
            cards = FolderCards(folder: { LibraryModel.disk(f) }, written: { DispatchQueue.main.async { m.onWritten() } })
            let r = RelatedController<NoteFile>(core: { api }, root: m.root ?? URL(fileURLWithPath: "/"), folder: { LibraryModel.disk(f) },
                                                files: { DispatchQueue.main.sync { MainActor.assumeIsolated { m.lib?.root.allFiles().map { $0.1 } ?? [] } } },
                                                disk: { LibraryModel.disk($0) },
                                                open: { n in DispatchQueue.main.async { m.show(n) } })
            let v = VersionsController(core: { api }, root: m.root ?? URL(fileURLWithPath: "/"), folder: { LibraryModel.disk(f) })
            let a = AiFlagsController(core: { api }, root: m.root ?? URL(fileURLWithPath: "/"), folder: { LibraryModel.disk(f) })
            related = r; versions = v; aiFlags = a
            if api?.paired() == true { Task.detached { r.load(); v.load(); a.load() } }
            let polling = Task.detached { try? await c.poll { (api?.paired() ?? false) || (api?.convertsHere() ?? false) } }
            await withTaskCancellationHandler { await polling.value } onCancel: { polling.cancel() } // stops when the note is left
        }
        .onChange(of: sheet) { _, h in if h != .closed, let r = related { Task.detached { r.load(asked: true) } } } // as the tablet: asked again when the sheet opens
    }

    private var rowsBinding: Binding<Int> {
        Binding(get: { rail.tRows }, set: { n in rail.tRows = n; rail.controller.with { $0.tableRows = n } })
    }

    private var colsBinding: Binding<Int> {
        Binding(get: { rail.tCols }, set: { n in rail.tCols = n; rail.controller.with { $0.tableCols = n } })
    }

    /// The sheet's "Note" view (ToolRail.kt): a version being read takes its place; otherwise each part that works here, under its heading.
    @ViewBuilder private var noteView: some View {
        let paired = core.api?.paired() ?? false
        ScrollView {
            if let v = versions, v.reading != nil {
                VersionView(c: v) { msg in DispatchQueue.main.async { model.notice = msg } }
            } else {
                VStack(alignment: .leading, spacing: StySize.space2) {
                    if let cards {
                        noteHeading("Sticky notes and to-dos")
                        NoteCardsSection(store: cards, key: file.name, heading: "")
                    }
                    if let r = related, let ui = r.ui, ui != .none {
                        noteHeading(RelatedState.buttonLabel(ui) ?? "Related")
                        RelatedSection(ui: ui, onOpen: { r.open($0) },
                                       onDismiss: { row in Task.detached { r.dismiss(row) { msg in DispatchQueue.main.async { model.notice = msg } } } })
                    }
                    if let v = versions, v.supported, paired {
                        noteHeading(VersionsState.HEADING)
                        VersionsSection(c: v)
                    }
                    if let a = aiFlags, a.supported, paired {
                        noteHeading("AI")
                        AiFlagsPanel(c: a)
                    }
                }
                .frame(maxWidth: .infinity, alignment: .leading)
            }
        }
    }

    private func noteHeading(_ t: String) -> some View {
        Text(t).font(StyType.caption).fontWeight(.medium).foregroundStyle(Sty.inkMuted).padding(.top, StySize.space2)
    }

    /// The bar over the page (ToolRail.kt's NoteHeader): back, the name, the conversion's status, the lock (not built yet), Add,
    /// Full screen, Convert now (the one honey button; when it cannot be used, a tap says why) and the note menu.
    private var header: some View {
        let c = convert?.conv
        let why = ConvertState.whyNot(paired: (core.api?.paired() ?? false) || (core.api?.convertsHere() ?? false), c: c, pdf: file.kind == .pdf, busy: convert?.busy ?? true)
        return NoteHeader(title: file.name, subtitle: "", status: ConvertState.headerStatus(c), convertWhyNot: why,
                          onBack: { rail.keep(file); onBack() }, onAdd: { addOpen.toggle() }, onFull: { rail.open = nil; addOpen = false; full = true },
                          onConvert: { runConvert { $0.convertNow() } }, onConvertBlocked: { model.notice = $0 },
                          phone: width == .compact, onRename: { renaming = file.name }) { noteMenu }
    }

    /// The cover editor's bar (ToolRail.kt's CoverHeaderActions): what is being drawn, Save as template, Full screen, Done
    /// (the one honey button) and the menu with the page settings.
    private func coverHeader(_ c: CoverEdit) -> some View {
        HStack(spacing: 8) {
            IconBtn("Back to the Tabularium", MoreIcons.back) { onBack() }
            VStack(alignment: .leading, spacing: 0) {
                Text("Cover of \(c.note.name)").font(.custom("Marcellus", size: 17, relativeTo: .headline)).foregroundStyle(Sty.ink).lineLimit(1)
                Text("Everything you draw is saved as you go").font(StyType.caption).foregroundStyle(Sty.inkMuted).lineLimit(1)
            }
            .frame(maxWidth: .infinity, alignment: .leading)
            Button("Save as template") { coverName = "" }.buttonStyle(StyButtonStyle())
            if width != .compact { IconBtn("Full screen", "M15 3h6v6M9 21H3v-6M21 3l-7 7M3 21l7-7") { rail.open = nil; full = true } }
            Button("Done") { onBack() }.buttonStyle(StyButtonStyle(primary: true))
            noteMenu
        }
        .padding(.horizontal, 12)
        .frame(height: 48)
        .frame(maxWidth: .infinity)
        .background(Sty.surface)
        .overlay(alignment: .bottom) { Rectangle().fill(Sty.border).frame(height: 1) }
    }

    /// Presses Convert now or Cancel off the main thread: both ask the atrium.
    private func runConvert(_ work: @escaping (ConvertController) -> Void) {
        guard let c = convert else { return }
        Task.detached { work(c) }
    }

    /// The note's menu (ToolRail.kt's page menu): export it as a PDF, or choose the pages to export.
    private var noteMenu: some View {
        Menu {
            if width == .compact { Button("Full screen") { rail.open = nil; addOpen = false; full = true } } // a phone's header has no room for it
            if cover != nil { Button("Page settings...") { rail.open = nil; rail.pageSettings = true } } else {
            Button("Insert a blank page after this one") { rail.controller.insertPageAfter() }
            Button("Page settings...") { rail.open = nil; rail.pageSettings = true }
            Menu("Scrolling") {
                Button("Scrolling: " + (rail.settings.gridScroll ? "grid" : "seamless")) { rail.setGridScroll(!rail.settings.gridScroll) }
                Button("Scroll glide: " + AppSettings.LEVELS[rail.settings.scroll].lowercased()) { rail.nextGlide() }
                Button("Selection outline: " + (rail.settings.solid ? "solid" : "dashed")) { rail.setOutline(!rail.settings.solid) }
            }
            let fingerOn = AppSettingsStore.shared.settings.fingerDraws(phone: UIDevice.current.userInterfaceIdiom == .phone)
            Button("Draw with your finger: " + (fingerOn ? "on" : "off")) { AppSettingsStore.shared.change { $0.fingerDraw = fingerOn ? 2 : 1 }; rail.controller.setFingerDraws(!fingerOn) }
            Button("Export as PDF") { export(nil) }
            if !rail.controller.pdfSources.isEmpty { Button("Make handwriting editable") { rail.open = nil; model.makePdfInkEditable(file, rail.controller) } }
            Button("Export chosen pages as PDF") {
                rail.open = nil
                if rail.controller.canChoosePages { rail.controller.startChoosingPages() }
                else { exportError = "Pages can be chosen only in a note of two or more pages, and not on a canvas" }
            }
            }
        } label: {
            SvgIcon(d: MoreIcons.more).frame(width: StySize.touch, height: StySize.touch).contentShape(Rectangle())
        }
        .accessibilityLabel("Note menu")
    }

    /// Makes the PDF (of the chosen pages, when given) and offers it in the share sheet.
    private func export(_ only: [PageModel]?) {
        if let only, only.isEmpty { exportError = "Choose at least one page to export"; return }
        rail.keep(file)
        do { exported = Exported(url: try PdfOut.write(file, only: only)) } catch { exportError = "Could not export the PDF: \(error.localizedDescription)" }
    }

    /// The open popout, coming out of the button that opened it, over the page; a tap on the page closes it.
    @ViewBuilder private func popout(_ anchors: [String: Anchor<CGRect>], _ g: GeometryProxy) -> some View {
        if let which = rail.open, let pageAnchor = anchors["canvas"] {
            let page = g[pageAnchor]
            let btn = anchors[which].map { g[$0] } ?? page
            let pad: CGFloat = 8
            let w = popSize.width, h = popSize.height
            let x: CGFloat = {
                switch side {
                case .left: return page.minX + pad
                case .right: return page.maxX - w - pad
                default: return min(max(btn.minX, page.minX + pad), max(page.minX + pad, page.maxX - w - pad))
                }
            }()
            let y: CGFloat = {
                switch side {
                case .top: return page.minY + pad
                case .bottom: return page.maxY - h - pad
                default: return min(max(btn.minY, page.minY + pad), max(page.minY + pad, page.maxY - h - pad))
                }
            }()
            ZStack(alignment: .topLeading) {
                Color.clear.contentShape(Rectangle()).frame(width: page.width, height: page.height)
                    .offset(x: page.minX, y: page.minY)
                    .onTapGesture { rail.open = nil }
                    .accessibilityHidden(true)
                card(which, maxHeight: min(760, page.height - 2 * pad), maxWidth: page.width - 2 * pad)
                    .offset(x: x, y: y)
                    .opacity(popSize == .zero ? 0 : 1) // placed once its size is known
            }
            .frame(width: g.size.width, height: g.size.height, alignment: .topLeading)
        }
    }

    private func card(_ which: String, maxHeight: CGFloat, maxWidth: CGFloat) -> some View {
        let body = RailPopout(which: which, rail: rail, controller: rail.controller)
            .padding(.top, 12).padding(.bottom, 8)
            .modifier(PopoutWidth(fixed: popoutWidth(which).map { min($0, maxWidth) }, most: min(340, maxWidth)))
        // A frame with a max height takes all the room offered, so the card (its surface and the size the placing reads)
        // is inside it: a short popout stays as tall as what it holds, a long one scrolls.
        return ViewThatFits(in: .vertical) {
            body
            ScrollView { body }
        }
        .fixedSize(horizontal: true, vertical: false)
        .stySurface(in: StyShape.lg, depth: .card)
        .background { GeometryReader { p in Color.clear.onAppear { popSize = p.size }.onChange(of: p.size) { _, s in popSize = s } } }
        .frame(maxHeight: maxHeight, alignment: .top)
        .id(which) // a new popout starts at its top
    }
}

/// Choosing pages for a PDF: the pages are seen from afar, a tap ticks or unticks one, and Export makes a PDF of the ticked ones.
private struct ChooseBar: View {
    @ObservedObject var controller: CanvasController
    let onExport: ([PageModel]) -> Void

    var body: some View {
        if let n = controller.chosenCount {
            HStack(spacing: StySize.space2) {
                Text(n == 0 ? "Tap the pages to export" : n == 1 ? "1 page chosen" : "\(n) pages chosen").font(StyType.body).foregroundStyle(Sty.ink)
                Button("Cancel") { controller.stopChoosingPages() }.buttonStyle(StyButtonStyle())
                Button("Export") { onExport(controller.takeChosenPages()) }.buttonStyle(StyButtonStyle(primary: true)).disabled(n == 0)
            }
            .padding(.leading, StySize.space5).padding(.trailing, StySize.space2).padding(.vertical, StySize.space1)
            .background(Sty.surface, in: Capsule())
            .overlay { Capsule().strokeBorder(Sty.edge, lineWidth: 1) }
            .styDepth(.card, in: Capsule())
            .padding(StySize.space4)
        }
    }
}

/// The chart and table data windows, over the whole screen while one is open (MainActivity.kt's ChartDialog and TableDialog).
private struct DataWindows: ViewModifier {
    @ObservedObject var controller: CanvasController

    func body(content: Content) -> some View {
        content
            .fullScreenCover(item: $controller.chartEdit) { e in
                ChartDialog(chart: e.chart, live: controller.chartLive,
                            onDone: { controller.commitChart($0, e.isNew) }, onCancel: { controller.cancelChart() })
            }
            .fullScreenCover(item: $controller.tableEdit) { e in
                TableDialog(
                    table: e.table,
                    onDone: { controller.commitTable(e.table.id, $0, $1, $2) },
                    onChart: { controller.chartFromTable(e.table.id, $0, $1, $2, $3, $4, $5, $6, $7) },
                    onCancel: { controller.tableEdit = nil }
                )
            }
    }
}

/// A popout's width: fixed for the small menus, else as wide as it wants between 240 and 340 (MainActivity.kt's popWidth).
private struct PopoutWidth: ViewModifier {
    let fixed: CGFloat?
    let most: CGFloat

    func body(content: Content) -> some View {
        if let fixed { content.frame(width: fixed) } else { content.frame(minWidth: min(240, most), maxWidth: most) }
    }
}

/// The page editor on `note`'s cover (a page of its own, 3:4), saved to the note about once a second while it changes and
/// on the way out (MainActivity.kt's CoverEditor).
struct CoverEditor: View {
    let note: NoteFile
    @EnvironmentObject private var model: LibraryModel
    @State private var page: PageModel
    @State private var stand: NoteFile // the editor shows a note: this one holds just the cover page

    init(note: NoteFile) {
        self.note = note
        let p = note.cover ?? CoverPage.blank()
        _page = State(initialValue: p)
        _stand = State(initialValue: NoteFile("Cover", .ink, Notebook(p), 0, 0))
    }

    var body: some View {
        Group {
            if let nb = stand.notebook {
                InkScreen(file: stand, notebook: nb, settings: model.settings, cover: model.coverControls().map { CoverEdit(note, $0) }) {
                    save()
                    model.editingCover = nil
                    model.changed() // the Tabularium shows the new cover
                }
            }
        }
        .task {
            var seen = page.revision
            while !Task.isCancelled {
                try? await Task.sleep(for: .seconds(1))
                if page.revision != seen { seen = page.revision; save() }
            }
        }
        .onDisappear { save(); model.coverDone(note) }
    }

    private func save() {
        guard let vault = model.vault else { return }
        do { try vault.writeCover(note, page) } catch { model.notice = "The cover was not saved: \(error.localizedDescription)" }
    }
}
