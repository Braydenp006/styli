import Messages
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

/// The notes the app shares with Messages, as preview cards: what each note is, where it keeps, and its first lines.
/// A Markdown file or a PDF goes in as it is; a handwritten note is exported to PDF first, so the whole note lands
/// in the conversation rather than a picture of one screen.
struct MessagesPickerView: View {
    /// Which load this is: the sheet reloading the index when it comes back to the front.
    let reload: Int
    let onSend: (URL, String) -> Void
    let onOpen: (URL) -> Void

    @Environment(\.colorScheme) private var scheme
    @State private var notes: [SharedNoteEntry] = []
    @State private var query = ""
    @State private var pendingInk: SharedNoteEntry?
    @State private var askingToExport = false
    @State private var exporting = false

    private var shown: [SharedNoteEntry] {
        let term = query.trimmingCharacters(in: .whitespacesAndNewlines)
        guard !term.isEmpty else { return notes }
        return notes.filter {
            $0.title.localizedCaseInsensitiveContains(term) || $0.relPath.localizedCaseInsensitiveContains(term)
        }
    }

    var body: some View {
        ZStack {
            Palette.parchment(scheme).ignoresSafeArea()
            VStack(spacing: 8) {
                searchField
                if notes.isEmpty { empty } else { grid }
            }
            .padding(.horizontal, 12)
            .padding(.top, 8)
            if exporting { exportingCard }
        }
        .task(id: reload) { load() }
        .alert("Export to PDF?", isPresented: $askingToExport, presenting: pendingInk) { note in
            Button("Export to PDF & Send") { exportAndSend(note) }
            Button("Cancel", role: .cancel) { pendingInk = nil }
        } message: { note in
            Text("\"\(note.title)\" is a handwritten ink note. Export it to PDF to send the full file in Messages?")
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
            LazyVGrid(columns: Array(repeating: GridItem(.flexible(), spacing: 10), count: 2), spacing: 10) {
                ForEach(shown, id: \.relPath) { note in
                    card(note)
                }
            }
            .padding(.bottom, 12)
        }
    }

    private func card(_ note: SharedNoteEntry) -> some View {
        Button { tap(note) } label: {
            VStack(alignment: .leading, spacing: 5) {
                Text(kind(note))
                    .font(.system(size: 10, weight: .semibold))
                    .tracking(0.4)
                    .foregroundStyle(Palette.honey(scheme))
                    .padding(.horizontal, 7)
                    .padding(.vertical, 3)
                    .background(Capsule().fill(Palette.honeyWash(scheme)))
                Text(note.title)
                    .font(.system(size: 14, weight: .semibold))
                    .foregroundStyle(Palette.ink(scheme))
                    .lineLimit(2)
                    .multilineTextAlignment(.leading)
                Text(folder(note))
                    .font(.system(size: 10))
                    .foregroundStyle(Palette.faded(scheme))
                    .lineLimit(1)
                Text(note.snippet)
                    .font(.system(size: 11))
                    .foregroundStyle(Palette.caption(scheme))
                    .lineLimit(3)
                    .multilineTextAlignment(.leading)
                Spacer(minLength: 0)
            }
            .frame(maxWidth: .infinity, minHeight: 128, alignment: .topLeading)
            .padding(10)
            .background(
                RoundedRectangle(cornerRadius: 14, style: .continuous).fill(Palette.card(scheme))
            )
            .overlay(
                RoundedRectangle(cornerRadius: 14, style: .continuous)
                    .strokeBorder(Palette.line(scheme), lineWidth: 1)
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

    private func kind(_ note: SharedNoteEntry) -> String {
        switch suffix(note) {
        case "pdf": return "PDF"
        case "ink", "page": return "Handwritten"
        default: return "Markdown"
        }
    }

    /// The note's folder inside the vault, or just "Notes" for one at the top.
    private func folder(_ note: SharedNoteEntry) -> String {
        let folder = (note.relPath as NSString).deletingLastPathComponent
        return folder.isEmpty || folder == "." ? "Notes" : folder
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
}
