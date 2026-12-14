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
                InkScreen(file: file, notebook: nb, settings: model.settings) { model.closeNote() }.id(ObjectIdentifier(file))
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
    @State private var highlights: [HighlightRow] = []

    init(file: NoteFile, notebook: Notebook, settings: AppSettings, onBack: @escaping () -> Void) {
        self.file = file
        self.notebook = notebook
        self.onBack = onBack
        _rail = StateObject(wrappedValue: RailState(settings: settings, file: file))
    }

    private var side: RailSide {
        RailSide(rawValue: width == .compact ? phoneRail : rail.settings.rail) ?? (width == .compact ? .bottom : .left)
    }

    var body: some View {
        let canvas = NoteCanvas(notebook: notebook, controller: rail.controller)
            .anchorPreference(key: RailAnchors.self, value: .bounds) { ["canvas": $0] }
            // A phone: the folder panel's arrow in the page's bottom left corner, just above the tool bar.
            .overlay(alignment: .bottomLeading) { if width == .compact { FolderArrowButton().padding(StySize.space3) } }
            .overlay { SelectionBar(rail: rail, controller: rail.controller) }
        let bar = ToolRail(rail: rail, controller: rail.controller, side: side)
        // The page with its page bar underneath and the zoom pill over its bottom (a phone has no page bar).
        // Over the page's bottom, as on the tablet: the zoom pill, then the page bar and the converted-text sheet (not on a phone).
        let page = GeometryReader { g in
            canvas.overlay(alignment: .bottom) {
                VStack(spacing: 0) {
                    ZoomPill(controller: rail.controller)
                    if width != .compact {
                        PageBar(controller: rail.controller)
                        ConvertedSheet(height: $sheet, highlights: highlights, text: converted, ended: false, hasNote: cards != nil,
                                       onOpenNote: { if let r = related { Task.detached { r.load() } } },
                                       onGo: { h in rail.controller.with { $0.showPage(h.page) } },
                                       note: { noteView }, screenHeight: g.size.height, bottomInset: g.safeAreaInsets.bottom)
                    }
                }
            }
        }
        let screen = VStack(spacing: 0) {
            if width != .compact && !full { header }
            Group {
                if full { canvas } else {
                switch side {
                case .left: HStack(spacing: 0) { bar; page }
                case .right: HStack(spacing: 0) { page; bar }
                case .top: VStack(spacing: 0) { bar; page }
                case .bottom: VStack(spacing: 0) { page; bar }
                }
                }
            }
            // A phone with the toolbar on top: it goes under the floating back button and name.
            .padding(.top, width == .compact && side == .top && !full ? StySize.touch + StySize.space3 : 0)
            // On an iPad the page and its sheet reach the bottom edge (the sheet keeps its text clear of the home bar),
            // unless the toolbar sits there.
            .ignoresSafeArea(.container, edges: width != .compact && (side != .bottom || full) ? .bottom : [])
            .overlayPreferenceValue(RailAnchors.self) { anchors in
                GeometryReader { g in popout(anchors, g) }
            }
        }
        .overlay(alignment: .top) { if width == .compact && !full { floatingHeader } } // a phone: glass buttons over the page
        // Over the page, under the header, while the reader converts this notebook; drawing stays possible around it.
        .overlay(alignment: .top) {
            if let c = convert?.conv, c.converting, !full, width != .compact {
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
            ChooseBar(controller: rail.controller) { export($0) }.padding(.top, width == .compact ? StySize.touch + StySize.space3 : 60)
        }
        .sheet(item: $exported) { e in ShareSheet(items: [e.url]) }
        .modifier(DataWindows(controller: rail.controller))
        .alert(exportError ?? "", isPresented: Binding(get: { exportError != nil }, set: { if !$0 { exportError = nil } })) { Button("OK") { exportError = nil } }
        .background(Sty.bg.ignoresSafeArea())
        .onChange(of: rail.open) { popSize = .zero }
        .task { while !Task.isCancelled { try? await Task.sleep(for: .seconds(1)); rail.keep(file) } } // the pens are changed from the menus: keep them
        // The converted text and the highlights, looked at every 2 s (a stat and a small file, off the main thread).
        .task {
            while !Task.isCancelled {
                if sheet != .closed, let dir = LibraryModel.disk(file) { converted = await Task.detached { ConvertState.readText(dir) }.value }
                let h = rail.controller.read { $0.highlightList() } ?? []
                if h != highlights { highlights = h }
                try? await Task.sleep(for: .seconds(2))
            }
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
                                  onDismiss: { rail.pageSettings = false })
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
            let api = core.api, m = model, f = file
            let c = ConvertController(core: { api }, root: m.root ?? URL(fileURLWithPath: "/"), folder: { LibraryModel.disk(f) },
                                      save: { DispatchQueue.main.sync { MainActor.assumeIsolated { m.saveOpen() } } },
                                      notice: { msg in DispatchQueue.main.async { m.notice = msg } })
            convert = c
            cards = FolderCards(folder: { LibraryModel.disk(f) }, written: { DispatchQueue.main.async { m.onWritten() } })
            let r = RelatedController<NoteFile>(core: { api }, root: m.root ?? URL(fileURLWithPath: "/"), folder: { LibraryModel.disk(f) },
                                                files: { DispatchQueue.main.sync { MainActor.assumeIsolated { m.lib?.root.allFiles().map { $0.1 } ?? [] } } },
                                                disk: { LibraryModel.disk($0) },
                                                open: { n in DispatchQueue.main.async { m.show(n) } })
            let v = VersionsController(core: { api }, root: m.root ?? URL(fileURLWithPath: "/"), folder: { LibraryModel.disk(f) })
            let a = AiFlagsController(core: { api }, root: m.root ?? URL(fileURLWithPath: "/"), folder: { LibraryModel.disk(f) })
            related = r; versions = v; aiFlags = a
            if api?.paired() == true { Task.detached { r.load(); v.load(); a.load() } }
            let polling = Task.detached { try? await c.poll { api?.paired() ?? false } }
            await withTaskCancellationHandler { await polling.value } onCancel: { polling.cancel() } // stops when the note is left
        }
        .onChange(of: sheet) { _, h in if h != .closed, let r = related { Task.detached { r.load() } } } // as the tablet: asked again when the sheet opens
    }

    private var rowsBinding: Binding<Int> {
        Binding(get: { rail.tRows }, set: { n in rail.tRows = n; rail.controller.with { $0.tableRows = n } })
    }

    private var colsBinding: Binding<Int> {
        Binding(get: { rail.tCols }, set: { n in rail.tCols = n; rail.controller.with { $0.tableCols = n } })
    }

    /// A phone's header (DESIGN.md, iPhone layout): back, the name and the folder panel, floating in glass over the page.
    private var floatingHeader: some View {
        HStack(spacing: StySize.space2) {
            IconBtn("Back to the Tabularium", MoreIcons.back) { rail.keep(file); onBack() }.styGlass(in: Circle())
            Text(file.name).font(.custom("Georgia", size: 17, relativeTo: .headline)).foregroundStyle(Sty.ink).lineLimit(1)
                .padding(.horizontal, StySize.space3).frame(height: StySize.touch).styGlass(in: Capsule())
            Spacer(minLength: 0)
            noteMenu.styGlass(in: Circle())
        }
        .padding(.horizontal, StySize.space3).padding(.top, StySize.space2)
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
        let why = ConvertState.whyNot(paired: core.api?.paired() ?? false, c: c, pdf: file.kind == .pdf, busy: convert?.busy ?? true)
        return NoteHeader(title: file.name, subtitle: "", status: ConvertState.headerStatus(c), convertWhyNot: why,
                          onBack: { rail.keep(file); onBack() }, onAdd: { addOpen.toggle() }, onFull: { rail.open = nil; addOpen = false; full = true },
                          onConvert: { runConvert { $0.convertNow() } }, onConvertBlocked: { model.notice = $0 }) { noteMenu }
    }

    /// Presses Convert now or Cancel off the main thread: both ask the atrium.
    private func runConvert(_ work: @escaping (ConvertController) -> Void) {
        guard let c = convert else { return }
        Task.detached { work(c) }
    }

    /// The note's menu (ToolRail.kt's page menu): export it as a PDF, or choose the pages to export.
    private var noteMenu: some View {
        Menu {
            Button("Insert a blank page after this one") { rail.controller.insertPageAfter() }
            Button("Page settings...") { rail.open = nil; rail.pageSettings = true }
            Menu("Scrolling") {
                Button("Scrolling: " + (rail.settings.gridScroll ? "grid" : "seamless")) { rail.setGridScroll(!rail.settings.gridScroll) }
                Button("Scroll glide: " + AppSettings.LEVELS[rail.settings.scroll].lowercased()) { rail.nextGlide() }
                Button("Selection outline: " + (rail.settings.solid ? "solid" : "dashed")) { rail.setOutline(!rail.settings.solid) }
            }
            Button("Export as PDF") { export(nil) }
            Button("Export chosen pages as PDF") {
                rail.open = nil
                if rail.controller.canChoosePages { rail.controller.startChoosingPages() }
                else { exportError = "Pages can be chosen only in a note of two or more pages, and not on a canvas" }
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
                    .background { GeometryReader { p in Color.clear.onAppear { popSize = p.size }.onChange(of: p.size) { _, s in popSize = s } } }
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
        return ViewThatFits(in: .vertical) {
            body.fixedSize(horizontal: false, vertical: true) // its own height when it fits: a short popout stays short
            ScrollView { body }
        }
        .frame(maxHeight: maxHeight)
        .fixedSize(horizontal: true, vertical: false)
        .stySurface(in: StyShape.lg, depth: .card)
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
            .overlay { Capsule().strokeBorder(Sty.border, lineWidth: 1) }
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
