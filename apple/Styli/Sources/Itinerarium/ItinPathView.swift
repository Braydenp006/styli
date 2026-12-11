// Untested: written on Linux from ItinPath.kt; not compiled until it is built on a Mac.
import SwiftUI
import StyliKit

// One path: its title, what it is for, and the notes it walks through. The rules (links, drag targets, what can be added)
// are StyliKit's (ItinPath.swift); this is the screen.

/// A path as it is open here, and its saves. Every change saves the whole path, one save at a time (the Kotlin's Mutex).
@MainActor
final class ItinPathModel: ObservableObject {
    enum Load: Equatable { case loading, failed(String), ready }

    let id: String
    weak var core: CoreBridge?
    @Published var reload = 0
    @Published var load = Load.loading
    @Published var local: [String: LocalNote] = [:]
    @Published var entries: [SyncCore.PathEntry] = []
    @Published var path = ""
    @Published var title = ""
    @Published var description = ""
    @Published var conflict = false
    var version = ""
    var titleSaved = ""
    var descriptionSaved = ""
    // The board (Arrange). A path that has none stays without one until a card is added, so Read alone never writes one.
    @Published var board: [BoardCard] = []
    var hasBoard = false
    // The ending, kept in the path's file. Nil: none, and saves leave the file's as it is.
    @Published var ending: PathEnding?
    @Published var scoresJson: String?
    // Where this device is on the path: kept on this device only, as the web keeps it in its browser.
    @Published var hereNote: String
    @Published var notice: String?
    private var saving: Task<Void, Never>?

    init(id: String) {
        self.id = id
        hereNote = ItinHere.at(ItinPrefs.store.string(forKey: ItinPrefs.HERE_KEY), id)
        scoresJson = ItinPrefs.store.string(forKey: ItinPrefs.QUIZ_KEY)
    }

    func markHere(_ noteId: String) {
        if noteId.isEmpty { return }
        ItinPrefs.store.set(ItinHere.set(ItinPrefs.store.string(forKey: ItinPrefs.HERE_KEY), id, noteId), forKey: ItinPrefs.HERE_KEY)
        hereNote = noteId
    }

    func lastScore(_ stop: String) -> QuizScore? { ItinScores.last(scoresJson, id, stop) }

    func setScore(_ stop: String, _ right: Int, _ of: Int) {
        let next = ItinScores.set(ItinPrefs.store.string(forKey: ItinPrefs.QUIZ_KEY), id, stop, right, of)
        ItinPrefs.store.set(next, forKey: ItinPrefs.QUIZ_KEY)
        scoresJson = next
    }

    /// The note on this device that `link` (written in the path's file) points at, or nil.
    func fileOf(_ link: String) -> LocalNote? { itinTarget(path, link).flatMap { local[$0] } }

    /// The note an entry opens: one that is here, and that this device can open.
    func openable(_ e: SyncCore.PathEntry) -> LocalNote? {
        guard e.state == "here", let f = fileOf(e.path), f.canOpen else { return nil }
        return f
    }

    func open(root: URL?) async {
        load = .loading
        do {
            guard let api = core?.api else { throw IOException("This path could not be opened.") }
            let id = self.id
            let doc = try await offMain { try api.openPath(id) }
            if Task.isCancelled { return }
            path = doc.path; title = doc.title; description = doc.description; version = doc.version; conflict = doc.conflict
            titleSaved = doc.title; descriptionSaved = doc.description
            entries = doc.entries
            board = doc.board ?? []; hasBoard = doc.board != nil
            ending = doc.ending
            load = .ready
        } catch {
            if Task.isCancelled { return }
            load = .failed(whyText(error, "This path could not be opened."))
        }
        if load == .ready, let root { local = (try? await offMain { LocalNotes.scan(root) }) ?? [:] }
    }

    func save(then: (() -> Void)? = nil) {
        if conflict { return }
        let t = title, d = description, list = entries, end = ending, id = self.id
        let cards: [BoardCard]? = hasBoard || !board.isEmpty ? board : nil
        if cards != nil { hasBoard = true }
        let before = saving
        saving = Task { @MainActor in
            await before?.value
            guard let api = core?.api else { return }
            let base = version
            do {
                version = try await offMain { try api.savePath(id, t, d, list, base, cards, end) }
                then?()
            } catch {
                notice = whyText(error, "This path could not be saved.")
                reload += 1 // opened again, so nothing is overwritten
            }
        }
    }

    func download(_ e: SyncCore.PathEntry) {
        Task { @MainActor in
            let api = core?.api
            let got = try? await offMain { try api?.download(e.id) }
            if got != true { notice = "It comes at the next sync." }
            core?.rescan(); reload += 1
        }
    }

    /// shortcut: iOS has no Trash list yet (the Kotlin's lib.trash), so this always gives the Kotlin's answer for a note it cannot find there.
    func restore(_ e: SyncCore.PathEntry) { notice = "Restore it from the Trash tab." }

    func move(_ from: Int, _ to: Int) { entries = moved(entries, from, to) }
}

/// Which quiz is open: at a stop's index, or on the whole path when `at` is nil.
struct QuizAt: Identifiable { let at: Int?; var id: Int { at ?? -1 } }

/// One path: its title, what it is for, and the notes it walks through, each with a note about that step. Steps are moved,
/// removed and commented here; a step whose note is not on this device says so and can be fetched. Every change saves the
/// whole path, so a path changed on another device is only read here until it is settled in the editor.
struct ItinPathView: View {
    let onBack: () -> Void
    @EnvironmentObject private var core: CoreBridge
    @EnvironmentObject private var folder: NotesFolder
    @StateObject private var m: ItinPathModel
    @State private var arrange = false
    @State private var adding = false
    @State private var quiz: QuizAt?
    @State private var opening: LocalNote?
    @FocusState private var focused: Field?

    private enum Field { case title, description }

    init(id: String, onBack: @escaping () -> Void) {
        self.onBack = onBack
        _m = StateObject(wrappedValue: ItinPathModel(id: id))
    }

    var body: some View {
        Group {
            switch m.load {
            case .loading: ItinMessage(blurb: "Opening the path…")
            case .failed(let why): ItinMessage(blurb: why, onBack: onBack)
            case .ready: ready
            }
        }
        .background(Sty.bg.ignoresSafeArea())
        .task(id: m.reload) { m.core = core; await m.open(root: folder.url) }
        .notice($m.notice)
        .opensNote($opening, root: folder.url, core: core)
        .sheet(item: $quiz) { q in quizSheet(q.at) }
    }

    private func openStop(_ e: SyncCore.PathEntry, _ f: LocalNote) { m.markHere(e.id); opening = f }

    private var ready: some View {
        VStack(alignment: .leading, spacing: 0) {
            HStack(spacing: StySize.space2) {
                Button("Back", action: onBack).buttonStyle(StyTextButtonStyle())
                Spacer()
                // Read is the list of steps; Arrange is the same path as a board.
                Button("Read") { arrange = false }.buttonStyle(StyButtonStyle(primary: !arrange))
                Button("Arrange") { arrange = true }.buttonStyle(StyButtonStyle(primary: arrange))
            }
            .padding(.vertical, StySize.space2)
            if arrange {
                if m.conflict {
                    Text("This path was changed on two devices, so the board is read only until it is settled in the editor.")
                        .font(StyType.small).foregroundStyle(Sty.inkMuted).padding(.bottom, StySize.space2)
                }
                ItinBoardView(m: m, onOpenStop: openStop, onOpen: { opening = $0 }, onQuiz: { quiz = QuizAt(at: $0) }, onShowEnding: { arrange = false })
            } else {
                read
            }
        }
        .padding(.horizontal, StySize.space4)
    }

    private var read: some View {
        ScrollView {
            VStack(alignment: .leading, spacing: 0) {
                TextField("", text: $m.title)
                    .font(StyType.title).foregroundStyle(Sty.ink)
                    .disabled(m.conflict).focused($focused, equals: .title).submitLabel(.done)
                    .padding(StySize.space3).overlay { StyShape.md.strokeBorder(Sty.border, lineWidth: 1) }
                TextField("What this path is for", text: $m.description, axis: .vertical)
                    .font(StyType.body).foregroundStyle(Sty.ink)
                    .disabled(m.conflict).focused($focused, equals: .description)
                    .padding(StySize.space3).overlay { StyShape.md.strokeBorder(Sty.border, lineWidth: 1) }
                    .padding(.top, StySize.space2)
                if !m.conflict {
                    Button("Add a note") { adding = true }.buttonStyle(StyButtonStyle(primary: true)).padding(.top, StySize.space2)
                }
                if m.conflict {
                    Text("This path was changed on two devices. Settle it in the editor first.")
                        .font(StyType.small).foregroundStyle(Sty.inkMuted).padding(.top, StySize.space3)
                    if let f = m.local[m.path], f.canOpen {
                        Button("Open in the editor") { opening = f }.buttonStyle(StyButtonStyle(primary: true)).padding(.top, StySize.space2)
                    }
                }
                if m.entries.isEmpty {
                    Text("No notes on this path yet.").font(StyType.body).foregroundStyle(Sty.inkMuted).padding(.top, StySize.space3)
                } else {
                    VStack(alignment: .leading, spacing: 0) {
                        ForEach(Array(m.entries.enumerated()), id: \.offset) { i, e in
                            let canQuiz = !ItinQuiz.quizNotes(m.entries, i).1.isEmpty
                            ItinRow(
                                m: m, index: i, entry: e, here: !e.id.isEmpty && e.id == m.hereNote, onOpen: { openStop(e, $0) },
                                onQuiz: canQuiz ? { quiz = QuizAt(at: i) } : nil, last: canQuiz ? m.lastScore(e.id) : nil
                            )
                            .id("\(i)\u{0}\(e.path)\u{0}\(e.id)") // a moved step is a new row, so its fields start from what it holds
                        }
                    }
                    .padding(.top, StySize.space2)
                    ItinEndingSection(
                        ending: m.ending, entries: m.entries, conflict: m.conflict, last: m.lastScore(ItinQuiz.END),
                        onChange: { m.ending = $0; m.save() }, onQuiz: { quiz = QuizAt(at: nil) }
                    )
                }
            }
            .padding(.bottom, StySize.space6)
        }
        .onChange(of: focused) { old, _ in
            if old == .title { saveTitle() }
            if old == .description { saveDescription() }
        }
        .onDisappear { saveTitle(); saveDescription() } // leaving while typing keeps what was typed
        .sheet(isPresented: $adding) {
            ItinAddDialog(local: m.local.mapValues(\.name), path: m.path, onDismiss: { adding = false }) { e in
                m.entries.append(e); adding = false
                m.save { m.reload += 1 } // opened again, so the new entry gets its id and state
            }
        }
    }

    private func saveTitle() { if m.title != m.titleSaved { m.titleSaved = m.title; m.save() } }
    private func saveDescription() { if m.description != m.descriptionSaved { m.descriptionSaved = m.description; m.save() } }

    private func quizSheet(_ at: Int?) -> some View {
        let (notes, focus) = ItinQuiz.quizNotes(m.entries, at)
        let entries = m.entries
        let stop = at == nil ? ItinQuiz.END : (at.flatMap { entries.indices.contains($0) ? entries[$0].id : nil } ?? "")
        let titleOf = { (noteId: String) in entries.first { $0.id == noteId }?.title ?? "" }
        return ItinQuizDialog(
            heading: at == nil ? "Quiz on the whole path" : "Quiz up to \(titleOf(stop))", notes: notes, focus: focus, titleOf: titleOf,
            onOpenStop: { noteId in
                guard let e = entries.first(where: { $0.id == noteId && $0.state == "here" }), let f = m.openable(e) else { return }
                quiz = nil
                m.markHere(noteId)
                // shortcut: one sheet cannot be dismissed and another view presented in the same moment; this waits for the sheet to go.
                Task { try? await Task.sleep(for: .milliseconds(400)); opening = f }
            },
            onScore: { m.setScore(stop, $0, $1) },
            onClose: { quiz = nil }
        )
        .environmentObject(core)
    }
}

/// One step of the path: its number, its note, the state of that note, a note about the step, and the buttons that move it.
private struct ItinRow: View {
    @ObservedObject var m: ItinPathModel
    let index: Int
    let entry: SyncCore.PathEntry
    let here: Bool
    let onOpen: (LocalNote) -> Void
    var onQuiz: (() -> Void)?
    var last: QuizScore?
    @State private var offset: CGFloat = 0
    @State private var height: CGFloat = 0
    @State private var comment: String
    @FocusState private var commenting: Bool

    init(m: ItinPathModel, index: Int, entry: SyncCore.PathEntry, here: Bool, onOpen: @escaping (LocalNote) -> Void, onQuiz: (() -> Void)?, last: QuizScore?) {
        self.m = m; self.index = index; self.entry = entry; self.here = here; self.onOpen = onOpen; self.onQuiz = onQuiz; self.last = last
        _comment = State(initialValue: entry.comment)
    }

    private func saveComment() {
        if m.entries.indices.contains(index) && m.entries[index].path == entry.path && comment != m.entries[index].comment {
            m.entries[index].comment = comment; m.save()
        }
    }

    private func end() {
        let to = dragTarget(index, Float(offset), Float(height), m.entries.count)
        offset = 0
        if to != index { m.move(index, to); m.save() }
    }

    var body: some View {
        let file = m.openable(entry)
        VStack(alignment: .leading, spacing: StySize.space1) {
            HStack(alignment: .top, spacing: StySize.space2) {
                if !m.conflict {
                    Image(systemName: "line.3.horizontal").foregroundStyle(Sty.inkMuted)
                        .frame(width: 48, height: 48).contentShape(Rectangle())
                        .accessibilityLabel("Drag to reorder")
                        .highPriorityGesture(
                            DragGesture(minimumDistance: 1, coordinateSpace: .global)
                                .onChanged { offset = $0.translation.height }
                                .onEnded { _ in end() }
                        )
                }
                Text("\(index + 1)").font(StyType.body).foregroundStyle(Sty.inkMuted).padding(.top, StySize.space3)
                Group {
                    if let file {
                        Button(entry.title) { onOpen(file) }.buttonStyle(.plain).foregroundStyle(Sty.honeyText)
                    } else {
                        Text(entry.title).foregroundStyle(Sty.ink)
                    }
                }
                .font(StyType.bodyStrong).frame(maxWidth: .infinity, alignment: .leading).padding(.top, StySize.space3)
                if here { Chip(text: "You are here").padding(.top, StySize.space3) }
            }
            switch entry.state {
            case "not_here":
                HStack {
                    Text("Not on this tablet").font(StyType.small).foregroundStyle(Sty.inkMuted)
                    if !m.conflict { Button("Download") { m.download(entry) }.buttonStyle(StyTextButtonStyle()) }
                }
            case "trash":
                HStack {
                    Text("This note is in the trash").font(StyType.small).foregroundStyle(Sty.inkMuted)
                    if !m.conflict { Button("Restore") { m.restore(entry) }.buttonStyle(StyTextButtonStyle()) }
                }
            case "missing":
                Text("This note could not be found").font(StyType.small).foregroundStyle(Sty.inkMuted)
            default:
                EmptyView()
            }
            TextField("A note about this step", text: $comment, axis: .vertical)
                .font(StyType.body).foregroundStyle(Sty.ink).disabled(m.conflict).focused($commenting)
                .padding(StySize.space3).overlay { StyShape.md.strokeBorder(Sty.border, lineWidth: 1) }
                .onChange(of: commenting) { _, now in if !now { saveComment() } }
                .onDisappear { saveComment() } // leaving while typing keeps what was typed
            // A quiz saves nothing in the path, so it is there while the path is in conflict too.
            if let onQuiz {
                HStack {
                    Button("Quiz me", action: onQuiz).buttonStyle(StyTextButtonStyle())
                    if let last { Text(ItinQuiz.scoreText(last)).font(StyType.small).foregroundStyle(Sty.inkMuted) }
                }
            }
            if !m.conflict {
                HStack(spacing: StySize.space2) {
                    Button("Move up") { m.move(index, index - 1); m.save() }.disabled(index <= 0)
                    Button("Move down") { m.move(index, index + 1); m.save() }.disabled(index >= m.entries.count - 1)
                    Button("Remove") { m.entries.remove(at: index); m.save() }
                }
                .buttonStyle(StyTextButtonStyle())
            }
            Divider().overlay(Sty.border).padding(.top, StySize.space2)
        }
        .padding(.vertical, StySize.space2)
        .background(Sty.bg)
        .background(GeometryReader { g in Color.clear.onAppear { height = g.size.height }.onChange(of: g.size.height) { _, h in height = h } })
        .offset(y: offset)
        .zIndex(offset != 0 ? 1 : 0)
    }
}

/// A message in place of the path, with Back when there is somewhere to go.
struct ItinMessage: View {
    let blurb: String
    var onBack: (() -> Void)?

    var body: some View {
        VStack(alignment: .leading, spacing: StySize.space2) {
            Text(blurb).font(StyType.body).foregroundStyle(Sty.inkMuted)
            if let onBack { Button("Back", action: onBack).buttonStyle(StyTextButtonStyle()) }
        }
        .padding(.horizontal, StySize.space6).padding(.vertical, StySize.space5)
        .frame(maxWidth: .infinity, maxHeight: .infinity, alignment: .topLeading)
    }
}

/// Searching for a note to add to a path: what is on this device first, then what the atrium has.
struct ItinAddDialog: View {
    let local: [String: String]
    let path: String
    let onDismiss: () -> Void
    let onPick: (SyncCore.PathEntry) -> Void
    @EnvironmentObject private var core: CoreBridge
    @State private var q = ""
    @State private var choices: [SyncCore.PathEntry] = []
    @FocusState private var focus: Bool

    var body: some View {
        NavigationStack {
            VStack(alignment: .leading, spacing: StySize.space2) {
                TextField("Search", text: $q).focused($focus).textFieldStyle(.roundedBorder).font(StyType.body)
                if choices.isEmpty && !q.trimmingCharacters(in: .whitespaces).isEmpty {
                    Text("No notes match.").font(StyType.small).foregroundStyle(Sty.inkMuted)
                }
                List(Array(choices.enumerated()), id: \.offset) { _, c in
                    Button { onPick(c) } label: {
                        VStack(alignment: .leading) {
                            Text(c.title).font(StyType.body).foregroundStyle(Sty.ink)
                            if !c.id.isEmpty { Text("Not on this tablet").font(StyType.small).foregroundStyle(Sty.inkMuted) }
                        }
                    }
                }
                .listStyle(.plain)
            }
            .padding(StySize.space4)
            .navigationTitle("Add a note").navigationBarTitleDisplayMode(.inline)
            .toolbar { ToolbarItem(placement: .cancellationAction) { Button("Cancel", action: onDismiss) } }
        }
        .onAppear { focus = true }
        .task(id: q) {
            if q.trimmingCharacters(in: .whitespacesAndNewlines).isEmpty { choices = []; return }
            try? await Task.sleep(for: .milliseconds(250))
            if Task.isCancelled { return }
            let api = core.api, query = q
            let hits = try? await offMain { api?.searchAtrium(query) }
            if Task.isCancelled { return }
            choices = addChoices(query, local, hits, path)
        }
    }
}
