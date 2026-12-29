// Untested: written on Linux; not compiled until it is built on a Mac.
import StyliKit
import SwiftUI

/// The first things to try, offered after the tour and under every help button until each is done.
enum StartBranch: String, CaseIterable, Identifiable {
    case markdown, ink, folder, daily, importNotes, record, pair

    var id: String { rawValue }

    var title: String {
        switch self {
        case .markdown: return "See the Markdown editor"
        case .ink: return "See the ink editor"
        case .folder: return "Make your first folder"
        case .daily: return "Open today's daily note"
        case .importNotes: return "Import notes from another app"
        case .record: return "Record your first meeting"
        case .pair: return "Link another device"
        }
    }

    var icon: String {
        switch self {
        case .markdown: return "text.alignleft"; case .ink: return "pencil.tip"; case .folder: return "folder"
        case .daily: return "calendar"; case .importNotes: return "square.and.arrow.down"; case .record: return "mic"
        case .pair: return "link"
        }
    }
}

/// Which branches are done (kept on this device), and the one asked for now: AppShell carries it out.
@MainActor
final class GettingStarted: ObservableObject {
    static let shared = GettingStarted()
    private static let doneKey = "styli.start.done"

    @Published private(set) var done: Set<String> = Set(UserDefaults.standard.stringArray(forKey: doneKey) ?? [])
    @Published var request: StartBranch?
    @Published var showing = false // the list as a card over the app, after the tour

    var open: [StartBranch] { StartBranch.allCases.filter { !done.contains($0.rawValue) } }

    func go(_ b: StartBranch) {
        showing = false
        // Each is ticked where the thing itself is done: the editors once their own tour has run (EditorTour.end). Today's
        // note is there as soon as it is asked for.
        switch b {
        case .ink: EditorTour.shared.expect(.ink)
        case .markdown: EditorTour.shared.expect(.markdown)
        case .daily: complete(b)
        default: break
        }
        request = b
    }

    func complete(_ b: StartBranch) {
        guard !done.contains(b.rawValue) else { return }
        done.insert(b.rawValue)
        UserDefaults.standard.set(Array(done), forKey: Self.doneKey)
    }

    func reset() {
        done = []
        UserDefaults.standard.removeObject(forKey: Self.doneKey)
    }
}

/// The app someone used before Styli: the tour asks, and Styli's defaults are set to feel like it.
enum ComingFrom: String, CaseIterable, Identifiable {
    case notability, goodnotes, samsung, oneNote, appleNotes, obsidian, notion, evernote, other

    static let key = "styli.comingFrom"
    var id: String { rawValue }

    var label: String {
        switch self {
        case .notability: return "Notability"; case .goodnotes: return "GoodNotes"; case .samsung: return "Samsung Notes"
        case .oneNote: return "OneNote"; case .appleNotes: return "Apple Notes"; case .obsidian: return "Obsidian"
        case .notion: return "Notion"; case .evernote: return "Evernote"; case .other: return "Something else"
        }
    }

    static var chosen: ComingFrom? { UserDefaults.standard.string(forKey: key).flatMap(ComingFrom.init(rawValue:)) }

    /// Handwriting apps: pages scroll on without stopping at each one, the tools sit along the top, and today's note
    /// is handwritten. Typing apps: today's note is Markdown. Apple Notes keeps its tools at the bottom.
    func apply() {
        UserDefaults.standard.set(rawValue, forKey: Self.key)
        let store = AppSettingsStore.shared
        switch self {
        case .notability, .goodnotes, .samsung:
            store.change { $0.gridScroll = false; $0.rail = RailSide.top.rawValue; $0.dailyKind = 1; $0.scribbleErase = true }
            UserDefaults.standard.set(RailSide.top.rawValue, forKey: "phoneRail")
        case .oneNote:
            store.change { $0.gridScroll = false; $0.rail = RailSide.top.rawValue; $0.dailyKind = 2 }
            UserDefaults.standard.set(RailSide.top.rawValue, forKey: "phoneRail")
        case .appleNotes:
            store.change { $0.rail = RailSide.bottom.rawValue; $0.dailyKind = 2 }
            UserDefaults.standard.set(RailSide.bottom.rawValue, forKey: "phoneRail")
        case .obsidian, .notion, .evernote:
            store.change { $0.dailyKind = 2; $0.dailyNotes = true }
        case .other:
            break
        }
    }

    /// Notes from these can be brought in by Import notes.
    var canImport: Bool { self != .oneNote && self != .other }
}

/// The getting-started list: each branch a row, done ones ticked.
struct GettingStartedList: View {
    @ObservedObject private var start = GettingStarted.shared
    var showDone = true
    var trial: (() -> Void)? = nil // For developers' trial of the tour: every row, none done, and a tap only does this

    var body: some View {
        VStack(spacing: 0) {
            ForEach(Array(StartBranch.allCases.filter { showDone || trial != nil || !start.done.contains($0.rawValue) }.enumerated()), id: \.element) { i, b in
                if i > 0 { Rectangle().fill(Sty.border).frame(height: 1) }
                let isDone = trial == nil && start.done.contains(b.rawValue)
                Button { if let trial { trial() } else { start.go(b) } } label: {
                    HStack(spacing: StySize.space3) {
                        Image(systemName: isDone ? "checkmark.circle.fill" : b.icon)
                            .font(.system(size: 17, weight: .medium))
                            .foregroundStyle(isDone ? Sty.honeyText : Sty.ink)
                            .frame(width: 24)
                        Text(b.title).font(StyType.body).foregroundStyle(isDone ? Sty.inkMuted : Sty.ink)
                        Spacer(minLength: 0)
                        StyIcon(ic: .chevron, color: Sty.inkMuted, size: 16)
                    }
                    .frame(minHeight: StySize.touch).contentShape(Rectangle())
                }
                .buttonStyle(.plain)
            }
        }
    }
}

/// After the tour: what to try first.
struct GettingStartedCard: View {
    @ObservedObject private var start = GettingStarted.shared

    var body: some View {
        DialogCard(title: "Where to next?", onDismiss: { start.showing = false }) {
            Text("Pick one to try. The help buttons keep this list until each is done.").font(StyType.body).foregroundStyle(Sty.inkMuted)
            GettingStartedList(showDone: false).multilineTextAlignment(.leading)
        } buttons: {
            Button("Later") { start.showing = false }.buttonStyle(StyButtonStyle())
        }
        .padding(StySize.space4)
    }
}

/// The welcome step's question: which app they used before.
struct ComingFromPicker: View {
    var trial = false // For developers' trial of the tour: picking one changes no setting
    @State private var picked: ComingFrom?

    init(trial: Bool = false) {
        self.trial = trial
        _picked = State(initialValue: trial ? nil : ComingFrom.chosen)
    }

    var body: some View {
        VStack(alignment: .leading, spacing: StySize.space2) {
            Text("Which app are you coming from?").font(StyType.bodyStrong).foregroundStyle(Sty.ink)
            FlowLayout(spacing: StySize.space2, lineSpacing: StySize.space2) {
                ForEach(ComingFrom.allCases) { c in
                    let on = picked == c
                    Button { picked = c; if !trial { c.apply() } } label: {
                        Text(c.label).font(StyType.ui).foregroundStyle(on ? Sty.honeyText : Sty.ink)
                            .padding(.horizontal, StySize.space3).frame(minHeight: 36)
                            .background(on ? Sty.honeyTint : Sty.raise, in: Capsule())
                            .overlay { Capsule().strokeBorder(on ? Sty.honey.opacity(0.5) : Sty.border, lineWidth: 1) }
                            .contentShape(Capsule())
                    }
                    .buttonStyle(.plain)
                    .accessibilityAddTraits(on ? .isSelected : [])
                }
            }
            if let p = picked, p != .other {
                Text(p.canImport ? "Styli's settings now feel like \(p.label). You can bring your notes in from Import notes in Settings."
                                 : "Styli's settings now feel like \(p.label). You can change any of them in Settings.")
                    .font(StyType.small).foregroundStyle(Sty.inkMuted).fixedSize(horizontal: false, vertical: true)
            }
        }
    }
}
