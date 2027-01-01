import ImageIO
import Messages
import StyliKit
import SwiftUI
import UIKit

/// Drives reloads inside the single hosted SwiftUI picker without tearing down the controller on every activation.
private final class PickerReloader: ObservableObject {
    @Published var token = 0
}

/// The extension's root: it hosts the picker inside Messages and does the two things only the extension can do — insert
/// an attachment into the conversation, or hand a deep link back to the Styli app.
@objc(MessagesViewController) final class MessagesViewController: MSMessagesAppViewController {
    private var picker: UIHostingController<MessagesPickerView>?
    private let reloader = PickerReloader()

    override func viewDidLoad() {
        super.viewDidLoad()
        view.backgroundColor = paper
        mountPickerIfNeeded()
    }

    /// The sheet arrives unsized and is resized as the drawer opens, so the picker is pinned to the controller's edges
    /// here rather than framed by hand: Messages lays its hosted views out with constraints, and a subview placed by
    /// frame alone stays at the size it was given — nothing, on the first pass — which reads on screen as the blank
    /// page Messages shows for an app that did not come up.
    override func viewDidLayoutSubviews() {
        super.viewDidLayoutSubviews()
        view.backgroundColor = paper
    }

    override func willBecomeActive(with conversation: MSConversation) {
        super.willBecomeActive(with: conversation)
        mountPickerIfNeeded()
        reloader.token += 1
    }

    /// The sheet's own ground, the paper the picker draws on, so the drawer never shows through grey.
    private var paper: UIColor { StyThemes.palette(dark: traitCollection.userInterfaceStyle == .dark).bg }

    /// Puts the note's file in the conversation. The compact sheet shows it on the message before it is sent.
    func sendFile(_ url: URL, filename: String) {
        guard let conversation = activeConversation else { return }
        conversation.insertAttachment(url, withAlternateFilename: filename) { [weak self] error in
            guard error == nil else { return }
            self?.requestPresentationStyle(.compact)
        }
    }

    /// Sends the user to the app for work only it can do, such as exporting a note it has not mirrored yet.
    func openInApp(_ url: URL) {
        extensionContext?.open(url)
    }

    private func mountPickerIfNeeded() {
        guard picker == nil else { return }
        let root = MessagesPickerView(
            reloader: reloader,
            onSend: { [weak self] url, filename in self?.sendFile(url, filename: filename) },
            onOpen: { [weak self] url in self?.openInApp(url) }
        )
        let host = UIHostingController(rootView: root)
        host.view.backgroundColor = .clear
        host.view.translatesAutoresizingMaskIntoConstraints = false
        addChild(host)
        view.addSubview(host.view)
        NSLayoutConstraint.activate([
            host.view.topAnchor.constraint(equalTo: view.topAnchor),
            host.view.leadingAnchor.constraint(equalTo: view.leadingAnchor),
            host.view.bottomAnchor.constraint(equalTo: view.bottomAnchor),
            host.view.trailingAnchor.constraint(equalTo: view.trailingAnchor),
        ])
        host.didMove(toParent: self)
        picker = host
    }
}

/// The notes the app shares with Messages, shelved the way Tabularium shelves them: the same bound folders and the same
/// note cards (apple/Shared/ShelfCards.swift), from the index and the covers the app mirrors into the app group. A
/// Markdown file or a PDF goes in as it is; a handwritten note is exported to PDF first, so the whole note lands in the
/// conversation rather than a picture of one screen.
struct MessagesPickerView: View {
    /// Bumped whenever the sheet comes back to the front, so the picker loads the index again.
    @ObservedObject fileprivate var reloader: PickerReloader
    let onSend: (URL, String) -> Void
    let onOpen: (URL) -> Void

    @State private var index: SharedNotesIndex?
    @State private var clips: [SharedClipEntry] = [] // Audire recordings the app copied over as .m4a, sent with their notes
    @State private var query = ""
    /// Where the shelf is: empty is the top of the library, the same place Tabularium opens on.
    @State private var currentFolder = ""
    @State private var folderPanelOpen = false
    @State private var drawerPeek: CGFloat? // how far the folders are pulled out while the tab is being dragged
    @State private var drawerFrom: CGFloat?
    /// The cover pictures and the first words read so far, by note path: kept for the life of the sheet so scrolling
    /// costs nothing.
    @State private var covers: [String: UIImage] = [:]
    @State private var prose: [String: String] = [:]
    @State private var pendingInk: SharedNoteEntry?
    @State private var askingToExport = false
    @State private var exporting = false

    /// The card and tile widths, the shelf's small size (LibraryCards.swift, noteWidth and folderWidth).
    private let cardWidth: CGFloat = 96
    private let folderTileWidth: CGFloat = 92

    private var term: String { query.trimmingCharacters(in: .whitespacesAndNewlines) }

    private var searching: Bool { !term.isEmpty }

    private var notes: [SharedNoteEntry] { index?.notes ?? [] }

    private var folders: [SharedFolderEntry] { index?.folders ?? [] }

    /// Catch-up for an index the app has not written folders into yet: their paths come from the notes instead.
    private var shelvedFolders: [SharedFolderEntry] {
        guard folders.isEmpty else { return folders }
        var paths: Set<String> = []
        for note in notes {
            let parts = parent(note).split(separator: "/")
            guard !parts.isEmpty else { continue }
            for depth in 1...parts.count { paths.insert(parts.prefix(depth).joined(separator: "/")) }
        }
        return paths.sorted().map { path in
            SharedFolderEntry(id: path, name: path.split(separator: "/").last.map(String.init) ?? path, color: nil,
                              count: notes.filter { parent($0) == path || parent($0).hasPrefix(path + "/") }.count,
                              pinned: false)
        }
    }

    /// The notes on this shelf, or every note when there is something to search for.
    private var shown: [SharedNoteEntry] {
        guard searching else { return notes.filter { parent($0) == currentFolder } }
        return notes.filter {
            $0.title.localizedCaseInsensitiveContains(term) || $0.relPath.localizedCaseInsensitiveContains(term)
        }
    }

    /// The folders directly under this shelf, each counting every note it holds under it.
    private var childFolders: [SharedFolderEntry] {
        guard !searching else { return [] }
        return shelvedFolders
            .filter { folderParent($0) == currentFolder }
            .sorted { $0.name.localizedStandardCompare($1.name) == .orderedAscending }
    }

    /// Every folder in the library, for the panel: it lists the whole tree, not only this shelf.
    private var allFolders: [SharedFolderEntry] {
        shelvedFolders.sorted { $0.id.localizedStandardCompare($1.id) == .orderedAscending }
    }

    private var shelfKey: String { "\(currentFolder)|\(query)" }

    var body: some View {
        ZStack(alignment: .topLeading) {
            Sty.bg.ignoresSafeArea()
            VStack(spacing: StySize.space2) {
                header
                if notes.isEmpty && clips.isEmpty { empty } else { grid }
            }
            .padding(.horizontal, StySize.space3)
            .padding(.top, StySize.space2)
            drawer
            if exporting {
                exportingCard.frame(maxWidth: .infinity, maxHeight: .infinity)
            }
        }
        // The Tabularium's swipes: in from the left edge opens the folders, back across closes them, and a swipe right
        // anywhere else goes up out of a folder.
        .simultaneousGesture(
            DragGesture(minimumDistance: 20).onEnded { g in
                let dx = g.translation.width, dy = g.translation.height
                guard abs(dx) > abs(dy) * 1.3 else { return }
                if folderPanelOpen {
                    if dx < -60 { setDrawer(false) }
                } else if g.startLocation.x < 28, dx > 50 {
                    setDrawer(true)
                } else if dx > 90, !currentFolder.isEmpty, !searching {
                    up()
                }
            }
        )
        .animation(styMotion(.easeInOut(duration: 0.18)), value: currentFolder)
        .task(id: reloader.token) {
            await load()
            loadPages()
        }
        .task(id: shelfKey) { loadPages() }
        .alert("Export to PDF?", isPresented: $askingToExport, presenting: pendingInk) { note in
            Button("Export to PDF & Send") { exportAndSend(note) }
            Button("Cancel", role: .cancel) { pendingInk = nil }
        } message: { note in
            Text("\"\(note.title)\" is a handwritten ink note. Export it to PDF to send the full file in Messages?")
        }
    }

    private var header: some View {
        HStack(spacing: StySize.space2) {
            if !currentFolder.isEmpty {
                Button { up() } label: {
                    Image(systemName: "chevron.left")
                        .font(StyType.caption)
                        .foregroundStyle(Sty.ink)
                        .frame(width: 32, height: 32)
                        .stySoft(in: StyShape.md, fill: Sty.raise, edge: Sty.borderStrong, sunk: false) // the themed squircle, as everywhere
                }
                .buttonStyle(.plain)
                Text(currentFolder)
                    .font(StyType.caption)
                    .foregroundStyle(Sty.inkMuted)
                    .lineLimit(1)
                    .truncationMode(.head)
                    .frame(maxWidth: 74, alignment: .leading)
            }
            searchField
        }
    }

    private var searchField: some View {
        HStack(spacing: StySize.space2) {
            Image(systemName: "magnifyingglass")
                .font(StyType.caption)
                .foregroundStyle(Sty.inkMuted)
            TextField("Search notes and recordings", text: $query)
                .textInputAutocapitalization(.never)
                .autocorrectionDisabled()
                .font(StyType.small)
                .foregroundStyle(Sty.ink)
        }
        .padding(.horizontal, StySize.space3)
        .padding(.vertical, StySize.space2)
        .background(Capsule().fill(Sty.surface))
        .overlay(Capsule().strokeBorder(Sty.edge, lineWidth: 1))
    }

    /// The recordings on the top shelf, or those whose name matches a search.
    private var shownClips: [SharedClipEntry] {
        guard searching else { return currentFolder.isEmpty ? clips : [] }
        return clips.filter { $0.title.localizedCaseInsensitiveContains(term) }
    }

    private var recordings: some View {
        VStack(alignment: .leading, spacing: StySize.space2) {
            Text("Recordings").font(StyType.caption).foregroundStyle(Sty.inkMuted)
            ScrollView(.horizontal, showsIndicators: false) {
                HStack(spacing: StySize.space2) {
                    ForEach(shownClips) { c in
                        Button { sendClip(c) } label: {
                            HStack(spacing: StySize.space2) {
                                Image(systemName: "waveform").font(StyType.small).foregroundStyle(Sty.honeyText)
                                VStack(alignment: .leading, spacing: 0) {
                                    Text(c.title).font(StyType.small).foregroundStyle(Sty.ink).lineLimit(1)
                                    Text(Audire.clock(c.lengthMs)).font(StyType.caption).foregroundStyle(Sty.inkMuted).monospacedDigit()
                                }
                            }
                            .padding(.horizontal, StySize.space3)
                            .padding(.vertical, StySize.space2)
                            .frame(maxWidth: 200, alignment: .leading)
                            .background(RoundedRectangle(cornerRadius: 12, style: .continuous).fill(Sty.surface))
                            .overlay(RoundedRectangle(cornerRadius: 12, style: .continuous).strokeBorder(Sty.edge, lineWidth: 1))
                        }
                        .buttonStyle(.plain)
                        .accessibilityHint("Sends the recording and its note")
                    }
                }
            }
        }
    }

    /// Sends the recording's audio, then its note when the app has copied the note over too.
    private func sendClip(_ c: SharedClipEntry) {
        guard let group = AppGroup.containerURL else { return }
        let audio = group.appendingPathComponent("shared-audio", isDirectory: true).appendingPathComponent(c.file)
        guard FileManager.default.fileExists(atPath: audio.path) else { return }
        onSend(audio, "\(c.title).m4a")
        let note = c.notePath.split(separator: "/")
            .reduce(group.appendingPathComponent("shared-files", isDirectory: true)) { $0.appendingPathComponent(String($1)) }
        if !c.notePath.isEmpty, FileManager.default.fileExists(atPath: note.path) {
            onSend(note, (c.notePath as NSString).lastPathComponent)
        }
    }

    private var grid: some View {
        ScrollView {
            if !shownClips.isEmpty { recordings.padding(.bottom, StySize.space2) }
            LazyVGrid(columns: [GridItem(.adaptive(minimum: cardWidth), spacing: StySize.space2, alignment: .top)],
                      alignment: .leading, spacing: StySize.space3) {
                ForEach(childFolders) { folder in
                    Button {
                        currentFolder = folder.id
                        setDrawer(false)
                    } label: {
                        ShelfFolderTile(name: folder.name, color: folder.color, total: folder.count,
                                        pinned: folder.pinned, width: folderTileWidth)
                    }
                    .buttonStyle(.plain)
                }
                ForEach(shown, id: \.relPath) { note in
                    Button { tap(note) } label: {
                        ShelfCard(title: note.title, sub: sub(note), width: cardWidth) { page(note) }
                    }
                    .buttonStyle(.plain)
                }
            }
            .padding(.bottom, StySize.space7)
        }
    }

    /// What the shelf writes under a note's name: when it was opened, or its kind for a note with no pages.
    private func sub(_ note: SharedNoteEntry) -> String {
        switch suffix(note) {
        case "md", "markdown": return "Markdown"
        case "pdf": return "PDF"
        default: return agoText(nowMs(), Int(note.updatedMs))
        }
    }

    /// The note's page, as the shelf draws it: the picture the app mirrored, its first words for Markdown, or the paper's
    /// ruling until either is there.
    private func page(_ note: SharedNoteEntry) -> some View {
        let inner = cardWidth - cardInset(cardWidth) * 2
        return ShelfPage(content: content(note), width: inner, height: cardWidth * 1.1 - StySize.space2)
    }

    private func content(_ note: SharedNoteEntry) -> ShelfPage.Content {
        if isScanned(note) {
            if let picture = covers[note.relPath] { return .picture(picture) }
            return .ruling(nil, aspect: 0.75) // not mirrored yet: the grey bars the shelf shows for a page
        }
        return .text(prose[note.relPath] ?? note.snippet)
    }

    /// The folder tree, slid over the shelf: the whole library, wherever the shelf is now.
    private var panel: some View {
        VStack(alignment: .leading, spacing: 0) {
            HStack(spacing: StySize.space2) {
                Text("Folders")
                    .font(StyType.caption)
                    .foregroundStyle(Sty.ink)
                Spacer(minLength: 0)
                Button { setDrawer(false) } label: {
                    Image(systemName: "xmark")
                        .font(StyType.caption)
                        .foregroundStyle(Sty.inkMuted)
                        .frame(width: 18, height: 18)
                }
                .buttonStyle(.plain)
            }
            .padding(.horizontal, StySize.space3)
            .padding(.top, StySize.space2)
            .padding(.bottom, StySize.space1)

            ScrollView {
                VStack(spacing: 1) {
                    panelRow(path: "", name: "Tabularium", color: nil, count: notes.count, depth: 0)
                    ForEach(allFolders) { folder in
                        panelRow(path: folder.id, name: folder.name, color: folder.color, count: folder.count,
                                 depth: max(folder.id.split(separator: "/").count - 1, 0))
                    }
                }
                .padding(.horizontal, StySize.space1)
                .padding(.bottom, StySize.space3)
            }
        }
        .background(Sty.bg.ignoresSafeArea())
        .shadow(color: Color.black.opacity(0.10), radius: 8, x: 2, y: 0)
    }

    /// The folders as a drawer, as in the Tabularium (FolderDrawer): shut, only the narrow tab shows at the left edge, low
    /// down; open, it rides their right edge. Drag the tab and they come out under the finger; past half way they open.
    private var drawer: some View {
        GeometryReader { g in
            let rest: CGFloat = 0, tabW: CGFloat = 26, tabH: CGFloat = 54
            let w = min(230, max(0, g.size.width - tabW - 16))
            let shown = min(w, max(rest, drawerPeek ?? (folderPanelOpen ? w : rest)))
            let turn = (shown - rest) / max(1, w - rest)
            ZStack(alignment: .topLeading) {
                if folderPanelOpen {
                    Color.clear.contentShape(Rectangle()).onTapGesture { setDrawer(false) }.accessibilityHidden(true)
                }
                panel
                    .frame(width: w, height: g.size.height)
                    .allowsHitTesting(folderPanelOpen && drawerPeek == nil)
                    .accessibilityHidden(!folderPanelOpen)
                    .opacity(shown > 0 ? 1 : 0) // shut, its shadow stays off the sheet's edge: only the tab shows
                    .overlay(alignment: .topTrailing) {
                        folderTab(turn: turn, w: tabW, h: tabH)
                            .offset(x: 40, y: g.size.height * 0.74 - tabH / 2) // the tab sits on the drawer's edge (the sheet's, shut), at the left of its 40 point touch target
                            .gesture(
                                DragGesture(minimumDistance: 4, coordinateSpace: .global)
                                    .onChanged { v in
                                        if drawerFrom == nil { drawerFrom = shown }
                                        var t = Transaction(); t.disablesAnimations = true
                                        withTransaction(t) { drawerPeek = min(w, max(rest, (drawerFrom ?? shown) + v.translation.width)) }
                                    }
                                    .onEnded { v in
                                        let from = drawerFrom ?? shown
                                        drawerFrom = nil
                                        setDrawer(from + v.predictedEndTranslation.width > w / 2)
                                    }
                            )
                    }
                    .offset(x: shown - w)
            }
        }
    }

    private func setDrawer(_ open: Bool) {
        withAnimation(styMotion(.spring(response: 0.32, dampingFraction: 0.88))) { folderPanelOpen = open; drawerPeek = nil }
    }

    private func panelRow(path: String, name: String, color: UInt32?, count: Int, depth: Int) -> some View {
        Button {
            currentFolder = path
            setDrawer(false)
        } label: {
            HStack(spacing: StySize.space2) {
                FolderIcon(color: color.map { Color(argb: $0) } ?? Sty.borderStrong)
                    .frame(width: 17, height: 13)
                Text(name)
                    .font(currentFolder == path ? StyType.caption.weight(.semibold) : StyType.caption)
                    .foregroundStyle(Sty.ink)
                    .lineLimit(1)
                Spacer(minLength: StySize.space1)
                Text("\(count)")
                    .font(StyType.caption)
                    .foregroundStyle(Sty.inkMuted)
            }
            .padding(.leading, CGFloat(depth) * 10 + StySize.space1)
            .padding(.trailing, StySize.space2)
            .padding(.vertical, 5)
            .background(
                RoundedRectangle(cornerRadius: StySize.radiusSm, style: .continuous)
                    .fill(currentFolder == path ? Sty.honeyTint : Color.clear)
            )
            .contentShape(Rectangle())
        }
        .buttonStyle(.plain)
    }

    private func folderTab(turn: CGFloat, w: CGFloat, h: CGFloat) -> some View {
        // The app's folder tab (Brayden, Dec 20): on the side of the sheet, square at the edge and rounded on its free side.
        return Image(systemName: "chevron.right")
            .font(StyType.caption.weight(.semibold))
            .foregroundStyle(Sty.ink)
            .rotationEffect(.degrees(180 * turn))
            .frame(width: w, height: h)
            .stySoft(in: StyShape.edgeTab, fill: Sty.raise, edge: Sty.borderStrong, sunk: false)
            .frame(width: 40, height: h, alignment: .leading)
            .contentShape(Rectangle())
            .onTapGesture { setDrawer(!folderPanelOpen) }
            .accessibilityElement()
            .accessibilityLabel(folderPanelOpen ? "Close the folders" : "Folders")
            .accessibilityAddTraits(.isButton)
            .accessibilityAction { setDrawer(!folderPanelOpen) }
    }

    private var empty: some View {
        VStack(spacing: StySize.space2) {
            Text("No notes yet")
                .font(StyType.bodyStrong)
                .foregroundStyle(Sty.ink)
            Text("Tick a note for Messages in Styli and it shows up here.")
                .font(StyType.small)
                .foregroundStyle(Sty.inkMuted)
                .multilineTextAlignment(.center)
        }
        .frame(maxWidth: .infinity, maxHeight: .infinity)
        .padding(.horizontal, StySize.space5)
    }

    private var exportingCard: some View {
        VStack(spacing: StySize.space2) {
            ProgressView().tint(Sty.honey)
            Text("Exporting to PDF")
                .font(StyType.caption)
                .foregroundStyle(Sty.inkMuted)
        }
        .padding(StySize.space4)
        .background(RoundedRectangle(cornerRadius: StySize.radiusLg, style: .continuous).fill(Sty.surface))
        .overlay(
            RoundedRectangle(cornerRadius: StySize.radiusLg, style: .continuous)
                .strokeBorder(Sty.edge, lineWidth: 1)
        )
    }

    /// Reads the shelf off the main thread, so the sheet draws its frame (paper, search, drawer tab) the moment Messages
    /// opens it, and the notes arrive after. A big library read before the first frame can keep the sheet blank.
    private func load() async {
        let read = await Task.detached(priority: .userInitiated) {
            (AppGroupStore.load(SharedNotesIndex.self, filename: AppGroupStore.notesIndexFile),
             AppGroupStore.load(SharedClipsIndex.self, filename: AppGroupStore.clipsIndexFile)?.clips ?? [])
        }.value
        index = read.0
        clips = read.1
    }

    /// Reads only the lightweight things the app already mirrored into the app group: a cover PNG per PDF and handwritten
    /// note (capped to stay well under iMessage's strict memory ceiling, never rendering ink or a PDF here) and the first
    /// words of each Markdown note.
    private func loadPages() {
        let onShelf = shown
        let wantedCovers = onShelf.filter { isScanned($0) && covers[$0.relPath] == nil }.prefix(16).map(\.self)
        let wantedProse = onShelf.filter { !isScanned($0) && prose[$0.relPath] == nil }.prefix(16).map(\.self)
        guard !wantedCovers.isEmpty || !wantedProse.isEmpty else { return }
        Task.detached(priority: .utility) {
            guard let group = AppGroup.containerURL else { return }
            let files = group.appendingPathComponent("shared-files", isDirectory: true)
            let thumbs = group.appendingPathComponent("shared-thumbs", isDirectory: true)
            var foundCovers: [String: UIImage] = [:]
            var foundProse: [String: String] = [:]
            for note in wantedCovers {
                let cached = note.relPath.split(separator: "/")
                    .reduce(thumbs) { $0.appendingPathComponent(String($1)) }
                    .appendingPathExtension("png")
                if let image = smallCover(at: cached) { foundCovers[note.relPath] = image }
            }
            for note in wantedProse {
                let file = note.relPath.split(separator: "/").reduce(files) { $0.appendingPathComponent(String($1)) }
                let text = markdownCoverText(at: file)
                if !text.isEmpty { foundProse[note.relPath] = text }
            }
            let covers = foundCovers, prose = foundProse
            guard !covers.isEmpty || !prose.isEmpty else { return }
            await MainActor.run {
                self.covers.merge(covers) { _, new in new }
                self.prose.merge(prose) { _, new in new }
            }
        }
    }

    /// A card is sent as it is when it is already a file Messages can carry; ink is exported first.
    private func tap(_ note: SharedNoteEntry) {
        switch suffix(note) {
        case "md", "markdown", "pdf":
            guard let url = sharedFile(note) else { return }
            onSend(url, "\(note.title).\(suffix(note) == "markdown" ? "md" : suffix(note))")
        case "ink", "page":
            pendingInk = note
            askingToExport = true
        default:
            break
        }
    }

    private func exportAndSend(_ note: SharedNoteEntry) {
        pendingInk = nil
        guard let pdf = sharedPDF(note) else { return }
        if isCurrent(pdf, of: note) { // an older PDF could still hold what was erased from the note since
            onSend(pdf, "\(note.title).pdf")
            return
        }
        guard let ink = sharedFile(note), FileManager.default.fileExists(atPath: ink.path) else {
            // The app has not mirrored the ink into the shared folder yet: it exports and shares it itself.
            openExport(note)
            return
        }
        exporting = true
        Task {
            do {
                let url = try await Task.detached(priority: .userInitiated) { () throws -> URL in
                    try InkPdfRenderer.export(inkURL: ink, title: note.title, to: pdf)
                    return pdf
                }.value
                exporting = false
                onSend(url, "\(note.title).pdf")
            } catch {
                exporting = false
                openExport(note)
            }
        }
    }

    /// Whether the PDF was made after the note last changed: after the index's date for it, and after every page in its copy.
    private func isCurrent(_ pdf: URL, of note: SharedNoteEntry) -> Bool {
        let fm = FileManager.default
        func modified(_ path: String) -> Date? { (try? fm.attributesOfItem(atPath: path))?[.modificationDate] as? Date }
        guard let made = modified(pdf.path), made >= Date(timeIntervalSince1970: Double(note.updatedMs) / 1000) else { return false }
        guard let ink = sharedFile(note) else { return true }
        let pages = ((try? fm.contentsOfDirectory(atPath: ink.path)) ?? []).map { ink.appendingPathComponent($0).path }
        return ([ink.path] + pages).allSatisfy { (modified($0) ?? .distantPast) <= made }
    }

    private func openExport(_ note: SharedNoteEntry) {
        var allowed = CharacterSet.urlQueryAllowed
        allowed.remove(charactersIn: "&=?#+")
        guard let path = note.relPath.addingPercentEncoding(withAllowedCharacters: allowed),
              let url = URL(string: "styli://export-pdf?path=\(path)") else { return }
        onOpen(url)
    }

    private func sharedFile(_ note: SharedNoteEntry) -> URL? {
        AppGroup.containerURL?
            .appendingPathComponent("shared-files", isDirectory: true)
            .appendingPathComponent(note.relPath)
    }

    private func sharedPDF(_ note: SharedNoteEntry) -> URL? {
        AppGroup.containerURL?
            .appendingPathComponent("shared-pdfs", isDirectory: true)
            .appendingPathComponent(note.relPath)
            .appendingPathExtension("pdf")
    }

    private func suffix(_ note: SharedNoteEntry) -> String {
        (note.relPath as NSString).pathExtension.lowercased()
    }

    /// Ink and PDFs have a page of their own to show; Markdown has only its words.
    private func isScanned(_ note: SharedNoteEntry) -> Bool {
        switch suffix(note) {
        case "pdf", "ink", "page": return true
        default: return false
        }
    }

    /// The note's folder inside the vault, "" for one at the top, which is where the shelf starts.
    private func parent(_ note: SharedNoteEntry) -> String {
        let dir = (note.relPath as NSString).deletingLastPathComponent
        return dir == "." ? "" : dir
    }

    /// The folder a shelved folder sits in, "" for one at the top.
    private func folderParent(_ folder: SharedFolderEntry) -> String {
        let dir = (folder.id as NSString).deletingLastPathComponent
        return dir == "." ? "" : dir
    }

    /// Back up one shelf: the back chevron beside the search field.
    private func up() {
        currentFolder = currentFolder.split(separator: "/").dropLast().joined(separator: "/")
    }
}

/// A cover read at the card's own size rather than the page's, so a shelf of them stays far under the memory iOS gives
/// a Messages extension (a full-size cover decoded is several megabytes; this is a few hundred kilobytes).
private func smallCover(at url: URL) -> UIImage? {
    guard let source = CGImageSourceCreateWithURL(url as CFURL, [kCGImageSourceShouldCache: false] as CFDictionary) else { return nil }
    let options: [CFString: Any] = [
        kCGImageSourceCreateThumbnailFromImageAlways: true,
        kCGImageSourceCreateThumbnailWithTransform: true,
        kCGImageSourceShouldCacheImmediately: true,
        kCGImageSourceThumbnailMaxPixelSize: 360,
    ]
    guard let image = CGImageSourceCreateThumbnailAtIndex(source, 0, options as CFDictionary) else { return nil }
    return UIImage(cgImage: image)
}
