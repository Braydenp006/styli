import Messages
import PDFKit
import StyliKit
import SwiftUI
import UIKit

/// The extension's root: it hosts the picker inside Messages and does the two things only the extension can do —
/// insert an attachment into the conversation, or hand a deep link back to the Styli app.
@objc(MessagesViewController) final class MessagesViewController: MSMessagesAppViewController {
    private var picker: UIHostingController<MessagesPickerView>?
    /// Bumped whenever the sheet comes back to the front, so the picker loads the index again.
    private var reloads = 0

    override func viewDidLoad() {
        super.viewDidLoad()
        view.backgroundColor = .clear
        showPicker()
    }

    override func willBecomeActive(with conversation: MSConversation) {
        super.willBecomeActive(with: conversation)
        showPicker()
    }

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

    private func showPicker() {
        picker?.willMove(toParent: nil)
        picker?.view.removeFromSuperview()
        picker?.removeFromParent()

        reloads += 1
        let root = MessagesPickerView(
            reload: reloads,
            onSend: { [weak self] url, filename in self?.sendFile(url, filename: filename) },
            onOpen: { [weak self] url in self?.openInApp(url) }
        )
        let host = UIHostingController(rootView: root)
        host.view.backgroundColor = .clear
        addChild(host)
        host.view.frame = view.bounds
        host.view.autoresizingMask = [.flexibleWidth, .flexibleHeight]
        view.addSubview(host.view)
        host.didMove(toParent: self)
        picker = host
    }
}

/// The notes the app shares with Messages, shelved the way Tabularium shelves them: bound folders, then each note as its
/// own page. A Markdown file or a PDF goes in as it is; a handwritten note is exported to PDF first, so the whole note
/// lands in the conversation rather than a picture of one screen.
struct MessagesPickerView: View {
    /// Which load this is: the sheet reloading the index when it comes back to the front.
    let reload: Int
    let onSend: (URL, String) -> Void
    let onOpen: (URL) -> Void

    @Environment(\.colorScheme) private var scheme
    @State private var notes: [SharedNoteEntry] = []
    @State private var query = ""
    /// Where the shelf is: empty is the top of the library, the same place Tabularium opens on.
    @State private var currentFolder = ""
    @State private var folderPanelOpen = false
    /// The cover previews read so far, by note path: kept for the life of the sheet so scrolling costs nothing.
    @State private var covers: [String: UIImage] = [:]
    @State private var pendingInk: SharedNoteEntry?
    @State private var askingToExport = false
    @State private var exporting = false

    private var term: String { query.trimmingCharacters(in: .whitespacesAndNewlines) }

    private var searching: Bool { !term.isEmpty }

    /// The notes on this shelf, or every note when there is something to search for.
    private var shown: [SharedNoteEntry] {
        guard searching else { return notes.filter { parent($0) == currentFolder } }
        return notes.filter {
            $0.title.localizedCaseInsensitiveContains(term) || $0.relPath.localizedCaseInsensitiveContains(term)
        }
    }

    /// The folders directly under this shelf, each counting every note it holds under it.
    private var childFolders: [FolderNode] {
        guard !searching else { return [] }
        let prefix = currentFolder.isEmpty ? "" : currentFolder + "/"
        var names: Set<String> = []
        for note in notes {
            let dir = parent(note)
            guard dir.hasPrefix(prefix), dir != currentFolder else { continue }
            guard let first = dir.dropFirst(prefix.count).split(separator: "/").first else { continue }
            names.insert(String(first))
        }
        return names.sorted().map { node(path: prefix + $0) }
    }

    /// Every folder in the library, for the panel: it lists the whole tree, not only this shelf.
    private var allFolders: [FolderNode] {
        var paths: Set<String> = []
        for note in notes {
            let parts = parent(note).split(separator: "/")
            guard !parts.isEmpty else { continue }
            for depth in 1...parts.count {
                paths.insert(parts.prefix(depth).joined(separator: "/"))
            }
        }
        return paths.sorted().map { node(path: $0) }
    }

    private var shelfKey: String { "\(currentFolder)|\(query)" }

    var body: some View {
        ZStack(alignment: .topLeading) {
            Palette.parchment(scheme).ignoresSafeArea()
            VStack(spacing: 8) {
                header
                if notes.isEmpty { empty } else { grid }
            }
            .padding(.horizontal, 12)
            .padding(.top, 8)
            if folderPanelOpen {
                panel
                    .frame(width: 210)
                    .padding(.leading, 8)
                    .padding(.top, 8)
                    .padding(.bottom, 48)
                    .transition(.move(edge: .leading).combined(with: .opacity))
            }
            if exporting {
                exportingCard.frame(maxWidth: .infinity, maxHeight: .infinity)
            }
        }
        .overlay(alignment: .bottomLeading) {
            folderButton
                .padding(.leading, 12)
                .padding(.bottom, 10)
        }
        .animation(.easeInOut(duration: 0.18), value: folderPanelOpen)
        .task(id: reload) {
            load()
            loadCovers()
        }
        .task(id: shelfKey) { loadCovers() }
        .alert("Export to PDF?", isPresented: $askingToExport, presenting: pendingInk) { note in
            Button("Export to PDF & Send") { exportAndSend(note) }
            Button("Cancel", role: .cancel) { pendingInk = nil }
        } message: { note in
            Text("\"\(note.title)\" is a handwritten ink note. Export it to PDF to send the full file in Messages?")
        }
    }

    private var header: some View {
        HStack(spacing: 6) {
            if !currentFolder.isEmpty {
                Button { up() } label: {
                    Image(systemName: "chevron.left")
                        .font(.system(size: 11, weight: .semibold))
                        .foregroundStyle(Palette.honey(scheme))
                        .frame(width: 22, height: 22)
                        .background(Circle().fill(Palette.honeyWash(scheme)))
                }
                .buttonStyle(.plain)
                Text(currentFolder)
                    .font(.system(size: 10, weight: .medium))
                    .foregroundStyle(Palette.caption(scheme))
                    .lineLimit(1)
                    .truncationMode(.head)
                    .frame(maxWidth: 74, alignment: .leading)
            }
            searchField
        }
    }

    private var searchField: some View {
        HStack(spacing: 6) {
            Image(systemName: "magnifyingglass")
                .font(.system(size: 12, weight: .medium))
                .foregroundStyle(Palette.faded(scheme))
            TextField("Search notes", text: $query)
                .textInputAutocapitalization(.never)
                .autocorrectionDisabled()
                .font(.system(size: 13))
                .foregroundStyle(Palette.ink(scheme))
        }
        .padding(.horizontal, 10)
        .padding(.vertical, 7)
        .background(Capsule().fill(Palette.card(scheme)))
        .overlay(Capsule().strokeBorder(Palette.line(scheme), lineWidth: 1))
    }

    private var grid: some View {
        ScrollView {
            LazyVGrid(columns: [GridItem(.adaptive(minimum: 96), spacing: 10)], spacing: 10) {
                ForEach(childFolders) { folder in
                    FolderTile(node: folder, scheme: scheme) {
                        currentFolder = folder.path
                        folderPanelOpen = false
                    }
                }
                ForEach(shown, id: \.relPath) { note in
                    coverCard(note)
                }
            }
            .padding(.bottom, 40)
        }
    }

    private func coverCard(_ note: SharedNoteEntry) -> some View {
        Button { tap(note) } label: {
            VStack(alignment: .leading, spacing: 5) {
                coverPage(note)
                Text(note.title)
                    .font(.system(size: 11, weight: .semibold))
                    .foregroundStyle(Palette.ink(scheme))
                    .lineLimit(2)
                    .multilineTextAlignment(.leading)
                    .frame(maxWidth: .infinity, alignment: .leading)
                Text("\(kind(note)) · \(folder(note))")
                    .font(.system(size: 9))
                    .foregroundStyle(Palette.faded(scheme))
                    .lineLimit(1)
                    .frame(maxWidth: .infinity, alignment: .leading)
            }
            .frame(maxWidth: .infinity, alignment: .topLeading)
        }
        .buttonStyle(.plain)
    }

    /// The note as Tabularium puts it on the shelf: a 3:4 page, its own first page when one can be read.
    private func coverPage(_ note: SharedNoteEntry) -> some View {
        Color.clear
            .aspectRatio(0.75, contentMode: .fit)
            .overlay { coverArt(note) }
            .clipShape(RoundedRectangle(cornerRadius: 10, style: .continuous))
            .background(
                RoundedRectangle(cornerRadius: 10, style: .continuous).fill(Palette.paper(scheme))
            )
            .overlay(
                RoundedRectangle(cornerRadius: 10, style: .continuous)
                    .strokeBorder(Palette.line(scheme), lineWidth: 1)
            )
            .shadow(color: Color.black.opacity(scheme == .dark ? 0.5 : 0.10), radius: 3, x: 0, y: 1)
    }

    @ViewBuilder
    private func coverArt(_ note: SharedNoteEntry) -> some View {
        if isScanned(note) {
            if let image = covers[note.relPath] {
                Image(uiImage: image)
                    .resizable()
                    .scaledToFill()
            } else {
                RuledCover(scheme: scheme)
            }
        } else {
            MiniPageCover(title: note.title, scheme: scheme)
        }
    }

    /// The folder tree, slid over the shelf: the whole library, wherever the shelf is now.
    private var panel: some View {
        VStack(alignment: .leading, spacing: 0) {
            HStack(spacing: 6) {
                Text("Folders")
                    .font(.system(size: 11, weight: .semibold))
                    .foregroundStyle(Palette.ink(scheme))
                Spacer(minLength: 0)
                Button { folderPanelOpen = false } label: {
                    Image(systemName: "xmark")
                        .font(.system(size: 9, weight: .semibold))
                        .foregroundStyle(Palette.faded(scheme))
                        .frame(width: 18, height: 18)
                }
                .buttonStyle(.plain)
            }
            .padding(.horizontal, 10)
            .padding(.top, 9)
            .padding(.bottom, 6)

            ScrollView {
                VStack(spacing: 1) {
                    panelRow(path: "", name: "Tabularium", count: notes.count, depth: 0)
                    ForEach(allFolders) { folder in
                        panelRow(path: folder.path,
                                 name: folder.name,
                                 count: folder.count,
                                 depth: max(folder.path.split(separator: "/").count - 1, 0))
                    }
                }
                .padding(.horizontal, 6)
                .padding(.bottom, 10)
            }
        }
        .background(RoundedRectangle(cornerRadius: 14, style: .continuous).fill(Palette.card(scheme)))
        .overlay(
            RoundedRectangle(cornerRadius: 14, style: .continuous)
                .strokeBorder(Palette.line(scheme), lineWidth: 1)
        )
        .shadow(color: Color.black.opacity(scheme == .dark ? 0.55 : 0.12), radius: 8, x: 0, y: 3)
    }

    private func panelRow(path: String, name: String, count: Int, depth: Int) -> some View {
        Button {
            currentFolder = path
            folderPanelOpen = false
        } label: {
            HStack(spacing: 6) {
                Image(systemName: "folder")
                    .font(.system(size: 9, weight: .medium))
                    .foregroundStyle(currentFolder == path ? Palette.honey(scheme) : Palette.faded(scheme))
                Text(name)
                    .font(.system(size: 11, weight: currentFolder == path ? .semibold : .regular))
                    .foregroundStyle(Palette.ink(scheme))
                    .lineLimit(1)
                Spacer(minLength: 4)
                Text("\(count)")
                    .font(.system(size: 9))
                    .foregroundStyle(Palette.faded(scheme))
            }
            .padding(.leading, CGFloat(depth) * 10 + 6)
            .padding(.trailing, 8)
            .padding(.vertical, 5)
            .background(
                RoundedRectangle(cornerRadius: 8, style: .continuous)
                    .fill(currentFolder == path ? Palette.honeyWash(scheme) : Color.clear)
            )
            .contentShape(Rectangle())
        }
        .buttonStyle(.plain)
    }

    private var folderButton: some View {
        Button { folderPanelOpen.toggle() } label: {
            Image(systemName: "chevron.up")
                .font(.system(size: 13, weight: .semibold))
                .foregroundStyle(Palette.honey(scheme))
                .rotationEffect(.degrees(folderPanelOpen ? 180 : 0))
                .frame(width: 38, height: 38)
                .background(
                    RoundedRectangle(cornerRadius: 12, style: .continuous).fill(Palette.honeyWash(scheme))
                )
                .overlay(
                    RoundedRectangle(cornerRadius: 12, style: .continuous)
                        .strokeBorder(Palette.honey(scheme).opacity(0.55), lineWidth: 1)
                )
        }
        .buttonStyle(.plain)
    }

    private var empty: some View {
        VStack(spacing: 6) {
            Text("No notes yet")
                .font(.system(size: 14, weight: .semibold))
                .foregroundStyle(Palette.ink(scheme))
            Text("Tick a note for Messages in Styli and it shows up here.")
                .font(.system(size: 12))
                .foregroundStyle(Palette.caption(scheme))
                .multilineTextAlignment(.center)
        }
        .frame(maxWidth: .infinity, maxHeight: .infinity)
        .padding(.horizontal, 20)
    }

    private var exportingCard: some View {
        VStack(spacing: 8) {
            ProgressView().tint(Palette.honey(scheme))
            Text("Exporting to PDF")
                .font(.system(size: 11, weight: .medium))
                .foregroundStyle(Palette.caption(scheme))
        }
        .padding(14)
        .background(RoundedRectangle(cornerRadius: 14, style: .continuous).fill(Palette.card(scheme)))
        .overlay(
            RoundedRectangle(cornerRadius: 14, style: .continuous)
                .strokeBorder(Palette.line(scheme), lineWidth: 1)
        )
    }

    private func load() {
        let index = AppGroupStore.load(SharedNotesIndex.self, filename: AppGroupStore.notesIndexFile)
        notes = index?.notes ?? []
    }

    /// Reads each cover off the main thread: the picture the app mirrored, or page 0 of the shared file when it is not
    /// there yet. Notes already read are skipped, so the sheet reads each cover once.
    private func loadCovers() {
        let wanted = shown.filter { isScanned($0) && covers[$0.relPath] == nil }
        guard !wanted.isEmpty else { return }
        let jobs: [(String, String, URL?)] = wanted.map { ($0.relPath, $0.title, sharedFile($0)) }
        Task.detached(priority: .utility) {
            var loaded: [String: UIImage] = [:]
            for (relPath, title, file) in jobs {
                guard let file else { continue }
                if let image = MessagesPickerView.coverImage(relPath: relPath, title: title, file: file) {
                    loaded[relPath] = image
                }
            }
            let found = loaded
            guard !found.isEmpty else { return }
            await MainActor.run { covers.merge(found) { _, new in new } }
        }
    }

    private static let coverSize = CGSize(width: 240, height: 320)

    /// The note's page 0: the PNG the app mirrored into `shared-thumbs`, else rendered here from `shared-files`.
    private static func coverImage(relPath: String, title: String, file: URL) -> UIImage? {
        if let thumbs = AppGroup.containerURL?.appendingPathComponent("shared-thumbs", isDirectory: true) {
            let cached = relPath.split(separator: "/")
                .reduce(thumbs) { $0.appendingPathComponent(String($1)) }
                .appendingPathExtension("png")
            if let image = UIImage(contentsOfFile: cached.path) { return image }
        }
        switch (relPath as NSString).pathExtension.lowercased() {
        case "pdf":
            return PDFDocument(url: file)?.page(at: 0)?.thumbnail(of: coverSize, for: .mediaBox)
        case "ink", "page":
            let made = FileManager.default.temporaryDirectory
                .appendingPathComponent(UUID().uuidString)
                .appendingPathExtension("pdf")
            defer { try? FileManager.default.removeItem(at: made) }
            do {
                try InkPdfRenderer.export(inkURL: file, title: title, to: made)
            } catch {
                return nil
            }
            return PDFDocument(url: made)?.page(at: 0)?.thumbnail(of: coverSize, for: .mediaBox)
        default:
            return nil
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
        if FileManager.default.fileExists(atPath: pdf.path) {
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

    private func kind(_ note: SharedNoteEntry) -> String {
        switch suffix(note) {
        case "pdf": return "PDF"
        case "ink", "page": return "Handwritten"
        default: return "Markdown"
        }
    }

    /// The note's folder inside the vault, "" for one at the top, which is where the shelf starts.
    private func parent(_ note: SharedNoteEntry) -> String {
        let dir = (note.relPath as NSString).deletingLastPathComponent
        return dir == "." ? "" : dir
    }

    /// The note's folder inside the vault, or just "Notes" for one at the top.
    private func folder(_ note: SharedNoteEntry) -> String {
        let dir = parent(note)
        return dir.isEmpty ? "Notes" : dir
    }

    /// A folder at `path` with every note it holds under it, which is what its tile counts.
    private func node(path: String) -> FolderNode {
        let name = path.split(separator: "/").last.map(String.init) ?? path
        let count = notes.filter { parent($0) == path || parent($0).hasPrefix(path + "/") }.count
        return FolderNode(path: path, name: name, count: count)
    }

    /// Back up one shelf: the back chevron beside the search field.
    private func up() {
        currentFolder = currentFolder.split(separator: "/").dropLast().joined(separator: "/")
    }
}

/// A folder in the shelf's grid and in the folder panel: its path from the library root, its name, and its note count.
private struct FolderNode: Identifiable {
    let path: String
    let name: String
    let count: Int

    var id: String { path }
}

/// A bound portfolio as Tabularium draws one on the shelf: honey cloth cover, darker spine, paper peeking out, and a tie.
private struct FolderPortfolioIcon: View {
    let scheme: ColorScheme

    var body: some View {
        Canvas { context, size in
            let w = size.width
            let h = size.height
            let paper = CGRect(x: w * 0.17, y: h * 0.03, width: w * 0.70, height: h * 0.74)
            let cover = CGRect(x: w * 0.08, y: h * 0.13, width: w * 0.84, height: h * 0.72)

            context.fill(Path(roundedRect: paper, cornerRadius: 4), with: .color(sheet))
            context.stroke(Path(roundedRect: paper, cornerRadius: 4), with: .color(edge), lineWidth: 1)

            let coverPath = Path(roundedRect: cover, cornerRadius: 5, style: .continuous)
            context.fill(coverPath, with: .linearGradient(
                Gradient(colors: [coverTop, coverBottom]),
                startPoint: CGPoint(x: cover.minX, y: cover.minY),
                endPoint: CGPoint(x: cover.maxX, y: cover.maxY)))

            context.clip(to: coverPath)
            context.fill(Path(CGRect(x: cover.minX, y: cover.minY, width: w * 0.12, height: cover.height)),
                         with: .color(spine))
            context.fill(Path(CGRect(x: cover.minX + w * 0.12, y: cover.minY, width: 1, height: cover.height)),
                         with: .color(edge))
            // The tie: a band across the cover, knotted on the right.
            context.fill(Path(CGRect(x: cover.minX, y: cover.minY + cover.height * 0.46,
                                     width: cover.width, height: h * 0.05)),
                         with: .color(spine.opacity(0.8)))
            context.fill(Path(ellipseIn: CGRect(x: cover.maxX - w * 0.17, y: cover.minY + cover.height * 0.43,
                                                width: w * 0.11, height: w * 0.11)),
                         with: .color(spine))
            context.fill(Path(ellipseIn: CGRect(x: cover.maxX - w * 0.14, y: cover.minY + cover.height * 0.445,
                                                width: w * 0.05, height: w * 0.05)),
                         with: .color(coverTop.opacity(0.7)))
        }
        .aspectRatio(0.75, contentMode: .fit)
        .padding(.vertical, 2)
        .shadow(color: Color.black.opacity(scheme == .dark ? 0.45 : 0.10), radius: 3, x: 0, y: 1)
    }

    private var coverTop: Color {
        scheme == .dark
            ? Color(red: 0.647, green: 0.478, blue: 0.239)
            : Color(red: 0.878, green: 0.702, blue: 0.373)
    }

    private var coverBottom: Color {
        scheme == .dark
            ? Color(red: 0.478, green: 0.333, blue: 0.133)
            : Color(red: 0.729, green: 0.514, blue: 0.192)
    }

    private var spine: Color {
        scheme == .dark
            ? Color(red: 0.353, green: 0.235, blue: 0.082)
            : Color(red: 0.553, green: 0.361, blue: 0.102)
    }

    private var sheet: Color {
        scheme == .dark
            ? Color(red: 0.831, green: 0.804, blue: 0.753)
            : Color(red: 0.996, green: 0.980, blue: 0.945)
    }

    private var edge: Color {
        scheme == .dark
            ? Color(red: 0.278, green: 0.239, blue: 0.188)
            : Color(red: 0.878, green: 0.835, blue: 0.765)
    }
}

/// A folder as the shelf shows it: its portfolio, its name, and how many notes are inside.
private struct FolderTile: View {
    let node: FolderNode
    let scheme: ColorScheme
    let open: () -> Void

    var body: some View {
        Button(action: open) {
            VStack(alignment: .leading, spacing: 5) {
                FolderPortfolioIcon(scheme: scheme)
                Text(node.name)
                    .font(.system(size: 11, weight: .semibold))
                    .foregroundStyle(Palette.ink(scheme))
                    .lineLimit(1)
                    .frame(maxWidth: .infinity, alignment: .leading)
                Text("\(node.count) note\(node.count == 1 ? "" : "s")")
                    .font(.system(size: 9))
                    .foregroundStyle(Palette.faded(scheme))
                    .lineLimit(1)
                    .frame(maxWidth: .infinity, alignment: .leading)
            }
            .frame(maxWidth: .infinity, alignment: .topLeading)
        }
        .buttonStyle(.plain)
    }
}

/// A Markdown note as a small warm-paper page: its title in serif, a rule under it, and the faint lines of prose below.
private struct MiniPageCover: View {
    let title: String
    let scheme: ColorScheme

    var body: some View {
        ZStack(alignment: .topLeading) {
            Palette.paper(scheme)
            VStack(alignment: .leading, spacing: 5) {
                Text(title)
                    .font(.system(size: 10, weight: .semibold, design: .serif))
                    .foregroundStyle(Palette.ink(scheme))
                    .lineLimit(3)
                    .multilineTextAlignment(.leading)
                Capsule()
                    .fill(Palette.honey(scheme).opacity(0.55))
                    .frame(width: 16, height: 1.5)
                VStack(alignment: .leading, spacing: 4) {
                    ForEach(0..<4, id: \.self) { _ in bodyLine }
                    bodyLine.frame(maxWidth: 24, alignment: .leading)
                }
                Spacer(minLength: 0)
            }
            .padding(9)
        }
    }

    private var bodyLine: some View {
        Capsule()
            .fill(Palette.ink(scheme).opacity(0.13))
            .frame(height: 2)
    }
}

/// A clean ruled page, for a note whose own page has not been read yet: paper, rules, and a margin.
private struct RuledCover: View {
    let scheme: ColorScheme

    var body: some View {
        ZStack(alignment: .topLeading) {
            Palette.paper(scheme)
            VStack(spacing: 9) {
                ForEach(0..<7, id: \.self) { _ in
                    Rectangle().fill(Palette.rule(scheme)).frame(height: 1)
                }
            }
            .padding(.horizontal, 9)
            .padding(.top, 12)
            HStack(spacing: 0) {
                Rectangle().fill(Palette.margin(scheme)).frame(width: 1)
                Spacer(minLength: 0)
            }
            .padding(.leading, 16)
            .padding(.top, 8)
        }
    }
}

/// Styli's own light and dark colours: parchment for the sheet, honey for what can be tapped, ink for the words.
private enum Palette {
    static func parchment(_ scheme: ColorScheme) -> Color {
        scheme == .dark
            ? Color(red: 0.075, green: 0.063, blue: 0.051)
            : Color(red: 0.984, green: 0.965, blue: 0.933)
    }

    static func card(_ scheme: ColorScheme) -> Color {
        scheme == .dark
            ? Color(red: 0.118, green: 0.098, blue: 0.078)
            : Color(red: 1.0, green: 0.996, blue: 0.976)
    }

    static func ink(_ scheme: ColorScheme) -> Color {
        scheme == .dark
            ? Color(red: 0.949, green: 0.925, blue: 0.886)
            : Color(red: 0.161, green: 0.137, blue: 0.110)
    }

    static func caption(_ scheme: ColorScheme) -> Color {
        scheme == .dark
            ? Color(red: 0.741, green: 0.686, blue: 0.612)
            : Color(red: 0.443, green: 0.400, blue: 0.345)
    }

    static func faded(_ scheme: ColorScheme) -> Color {
        scheme == .dark
            ? Color(red: 0.588, green: 0.529, blue: 0.451)
            : Color(red: 0.573, green: 0.514, blue: 0.435)
    }

    static func honey(_ scheme: ColorScheme) -> Color {
        scheme == .dark
            ? Color(red: 0.902, green: 0.694, blue: 0.361)
            : Color(red: 0.741, green: 0.510, blue: 0.157)
    }

    static func honeyWash(_ scheme: ColorScheme) -> Color {
        honey(scheme).opacity(scheme == .dark ? 0.16 : 0.12)
    }

    static func line(_ scheme: ColorScheme) -> Color {
        scheme == .dark
            ? Color(red: 0.204, green: 0.173, blue: 0.137)
            : Color(red: 0.906, green: 0.867, blue: 0.804)
    }

    /// The page itself, a shade warmer than the card, so a cover reads as paper on the parchment sheet.
    static func paper(_ scheme: ColorScheme) -> Color {
        scheme == .dark
            ? Color(red: 0.157, green: 0.133, blue: 0.106)
            : Color(red: 1.0, green: 0.988, blue: 0.961)
    }

    static func rule(_ scheme: ColorScheme) -> Color {
        scheme == .dark
            ? Color(red: 0.267, green: 0.239, blue: 0.196)
            : Color(red: 0.898, green: 0.878, blue: 0.839)
    }

    static func margin(_ scheme: ColorScheme) -> Color {
        scheme == .dark
            ? Color(red: 0.522, green: 0.216, blue: 0.204)
            : Color(red: 0.851, green: 0.678, blue: 0.639)
    }
}
