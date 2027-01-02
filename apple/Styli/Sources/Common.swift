// Untested: written on Linux from PathPanel.kt and NexusScreen.kt (the pieces they share); not compiled until it is built on a Mac.
import SwiftUI
import StyliKit

// What the Nexus, its paths and the settings share on iOS: the notes on this device by their path in the notes folder (the Kotlin
// app's Library and NoteFile, which iOS does not have yet), opening one, the core's blocking calls off the main thread,
// a text button, a wrapping row and the transient notice that stands in for Android's Toast.

/// A note in the notes folder: a Markdown file, or a notebook's folder (Name.ink). `rel` is its path from the top, with slashes.
struct LocalNote: Identifiable, Hashable {
    let rel: String
    let url: URL
    let name: String
    let modified: Date
    var id: String { rel }
    var isMarkdown: Bool { url.pathExtension.lowercased() == "md" }
    /// Markdown files and handwritten notebooks open on iOS: the first in the editor, the second in the canvas.
    var canOpen: Bool {
        let ext = url.pathExtension.lowercased()
        return ext == "md" || ext == "ink"
    }
}

enum LocalNotes {
    /// Every note under `root`, by its path from the top. Reads names and dates only; hidden folders (the vault's own) are skipped.
    static func scan(_ root: URL) -> [String: LocalNote] {
        let keys: [URLResourceKey] = [.isDirectoryKey, .contentModificationDateKey]
        guard let walk = FileManager.default.enumerator(at: root, includingPropertiesForKeys: keys, options: [.skipsHiddenFiles]) else { return [:] }
        let base = root.standardizedFileURL.resolvingSymlinksInPath().path
        var out: [String: LocalNote] = [:]
        for case let u as URL in walk {
            let v = try? u.resourceValues(forKeys: Set(keys))
            let ext = u.pathExtension.lowercased()
            let dir = v?.isDirectory == true
            if dir && ext == "ink" { walk.skipDescendants() } else if dir || ext != "md" { continue }
            let p = u.standardizedFileURL.resolvingSymlinksInPath().path
            guard p.hasPrefix(base + "/") else { continue }
            let rel = String(p.dropFirst(base.count + 1))
            out[rel] = LocalNote(rel: rel, url: u, name: u.deletingPathExtension().lastPathComponent, modified: v?.contentModificationDate ?? .distantPast)
        }
        return out
    }
}

/// Kotlin's withContext(Dispatchers.IO): the core's calls block (disk, network), so they never run on the main thread.
func offMain<T>(_ work: @escaping () throws -> T) async throws -> T {
    try await Task.detached(priority: .userInitiated) { try work() }.value
}

/// Kotlin's `e.message ?: fallback` for an error from the core.
func whyText(_ e: Error, _ fallback: String) -> String { IOException.messageOf(e) ?? fallback }

/// A text button (Compose's TextButton): honey words, no box, a full touch target.
struct StyTextButtonStyle: ButtonStyle {
    var color: Color = Sty.honeyText
    @Environment(\.isEnabled) private var enabled

    func makeBody(configuration: Configuration) -> some View {
        configuration.label
            .font(StyType.ui)
            .foregroundStyle(color)
            .padding(.horizontal, StySize.space2)
            .frame(minHeight: StySize.touch)
            .opacity(enabled ? (configuration.isPressed ? 0.6 : 1) : 0.4)
            .animation(styMotion(configuration.isPressed ? nil : .spring(duration: 0.25)), value: configuration.isPressed) // dims at once, fades back
            .contentShape(Rectangle())
    }
}

/// Compose's FlowRow: children left to right, wrapping onto new lines.
struct FlowRow: Layout {
    var spacing: CGFloat = StySize.space2
    var lineSpacing: CGFloat = StySize.space1

    private func arrange(_ width: CGFloat, _ subviews: Subviews) -> ([CGPoint], CGSize) {
        var points: [CGPoint] = []
        var x: CGFloat = 0, y: CGFloat = 0, rowH: CGFloat = 0, widest: CGFloat = 0
        for s in subviews {
            let size = s.sizeThatFits(.unspecified)
            if x > 0 && x + size.width > width { x = 0; y += rowH + lineSpacing; rowH = 0 }
            points.append(CGPoint(x: x, y: y))
            x += size.width + spacing
            rowH = max(rowH, size.height)
            widest = max(widest, x - spacing)
        }
        return (points, CGSize(width: widest, height: y + rowH))
    }

    func sizeThatFits(proposal: ProposedViewSize, subviews: Subviews, cache: inout ()) -> CGSize {
        arrange(proposal.width ?? .infinity, subviews).1
    }

    func placeSubviews(in bounds: CGRect, proposal: ProposedViewSize, subviews: Subviews, cache: inout ()) {
        let points = arrange(bounds.width, subviews).0
        for (s, p) in zip(subviews, points) { s.place(at: CGPoint(x: bounds.minX + p.x, y: bounds.minY + p.y), proposal: .unspecified) }
    }
}

extension View {
    /// Android's Toast: a short message the person dismisses.
    func notice(_ text: Binding<String?>) -> some View {
        alert(text.wrappedValue ?? "", isPresented: Binding(get: { text.wrappedValue != nil }, set: { if !$0 { text.wrappedValue = nil } })) {
            Button("OK", role: .cancel) {}
        }
    }

    /// Opens a note full screen: a Markdown file in the editor. The core looks at the folder again after a save.
    func opensNote(_ note: Binding<LocalNote?>, root: URL?, core: CoreBridge) -> some View {
        modifier(OpensNoteModifier(note: note, root: root, core: core))
    }
}

/// Opens whichever note was picked: a Markdown file full screen in the editor, a notebook in the library's own viewer.
private struct OpensNoteModifier: ViewModifier {
    @Binding var note: LocalNote?
    let root: URL?
    let core: CoreBridge
    @EnvironmentObject private var model: LibraryModel

    /// The note only while it is a Markdown file, so the editor is not asked to open a notebook's folder.
    private var markdownNote: Binding<LocalNote?> {
        Binding(get: { note?.isMarkdown == true ? note : nil }, set: { note = $0 })
    }

    func body(content: Content) -> some View {
        content
            .fullScreenCover(item: markdownNote) { n in
                if let root {
                    MarkdownEditorView(file: n.url, root: root, core: core, onSaved: { core.rescan() }, onClose: { note = nil })
                }
            }
            .onChange(of: note) { _, next in
                guard let n = next, !n.isMarkdown else { return }
                note = nil
                if let nf = NotePreview.libraryFile(n, model) { model.show(nf) }
            }
    }
}

/// A small pill of text (Compose's StyShapes.Badge).
struct Chip: View {
    let text: String
    var color: Color = Sty.honeyText
    var background: Color = Sty.honeyTint

    var body: some View {
        Text(text).font(StyType.caption).foregroundStyle(color)
            .padding(.horizontal, StySize.space2).padding(.vertical, 2)
            .background(background, in: Capsule())
    }
}

/// A page's own layout standing in for itself while it loads: it pulses quietly and can't be tapped. Words still to come
/// are real words, redacted to grey bars, so each bar is as tall as its text and nothing moves when that arrives.
private struct StySkeleton: ViewModifier {
    let label: String?
    @State private var lit = false

    func body(content: Content) -> some View {
        content
            .allowsHitTesting(false)
            .opacity(lit ? 0.5 : 0.95)
            .onAppear {
                guard !StyA11y.calm else { return }
                withAnimation(.easeInOut(duration: 0.7).repeatForever(autoreverses: true)) { lit = true }
            }
            .accessibilityElement(children: .ignore)
            .accessibilityLabel(label ?? "")
            .accessibilityHidden(label == nil)
    }
}

extension View {
    func stySkeleton(_ label: String? = nil) -> some View { modifier(StySkeleton(label: label)) }
}
