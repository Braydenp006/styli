// Untested: written on Linux from NoteCards.kt (NoteCardsSection); not compiled until it is built on a Mac.
import SwiftUI
import StyliKit

// A note's sticky notes and to-dos (DESIGN.md, Nexus paths): cards that belong to the note and show wherever it is. The model
// and the rules are StyliKit's NoteCards; the core reads and writes them (core/mobile/cards.go). This is the part of a screen
// that shows them, on the Nexus card and a path stop's card.
// shortcut: iOS has no note sheet yet (Android's ConvertedSheet), so the open notebook's cards (Android's FolderCards) wait for it.

/// The cards of the note `noteId`, through the core: `api` is taken now, on the main thread, as the calls run off it.
func coreCards(_ noteId: String, _ api: CoreAPI?) -> CoreCards {
    CoreCards(noteId) {
        guard let api else { throw IOException("sync is still starting; try again in a moment") }
        return api
    }
}

/// Every place that shows a note's cards reloads when this moves, so a change in one shows in the others.
@MainActor
final class CardsSeen: ObservableObject {
    static let shared = CardsSeen()
    @Published var version = 0
}

/// A note's sticky notes and to-dos, with "Add a sticky note" and "Add a to-do". Each change is saved at once; a removal offers
/// Undo for a few seconds.
struct NoteCardsSection: View {
    let store: CardStore
    let key: String
    var heading = "Sticky notes and to-dos"
    @ObservedObject private var seen = CardsSeen.shared
    @State private var loaded: NoteCardsLoaded?
    @State private var problem = ""
    @State private var undo: (card: NoteCard, at: Int)?
    @State private var focusId = "" // a card just added, so its text field opens ready to type
    @State private var saving: Task<Void, Never>?

    private func change(_ work: @escaping (CardStore) throws -> NoteCardsLoaded, then: ((NoteCardsLoaded) -> Void)? = nil) {
        let before = saving, store = self.store
        saving = Task { @MainActor in
            await before?.value
            do {
                let next = try await offMain { try work(store) }
                loaded = next; problem = ""; then?(next)
                seen.version += 1
            } catch {
                problem = whyText(error, "That could not be saved.")
            }
        }
    }

    private func put(_ card: NoteCard) { change { try $0.put(card, at: -1) } }
    private func add(_ kind: String) { change({ try $0.put(NoteCard("", kind), at: -1) }) { next in focusId = next.cards.last?.id ?? "" } }
    private func remove(_ card: NoteCard, _ at: Int) { change({ try $0.remove(card.id) }) { _ in undo = (card, at) } }

    var body: some View {
        VStack(alignment: .leading, spacing: StySize.space2) {
            if !heading.isEmpty { Text(heading).font(StyType.caption).foregroundStyle(Sty.inkMuted) }
            let locked = loaded?.readonly == true
            if locked {
                Text("This note was changed on two devices. Settle it in the editor first.").font(StyType.small).foregroundStyle(Sty.inkMuted)
            }
            ForEach(Array((loaded?.cards ?? []).enumerated()), id: \.element.id) { i, card in
                switch card.kind {
                case NoteCards.STICKY:
                    StickyCard(card: card, locked: locked, focus: card.id == focusId, save: put) { remove(card, i) }
                case NoteCards.TODO:
                    TodoCard(card: card, locked: locked, focus: card.id == focusId, save: put) { remove(card, i) }
                default:
                    Text(card.text.isEmpty ? "A card this version can't show" : card.text).font(StyType.small).foregroundStyle(Sty.inkMuted)
                }
            }
            if let u = undo {
                HStack {
                    Text(u.card.kind == NoteCards.TODO ? "To-do removed." : "Sticky note removed.").font(StyType.small).foregroundStyle(Sty.inkMuted)
                        .frame(maxWidth: .infinity, alignment: .leading)
                    Button("Undo") { undo = nil; change { try $0.put(u.card, at: u.at) } }.buttonStyle(StyTextButtonStyle())
                }
            }
            if !problem.isEmpty { Text(problem).font(StyType.small).foregroundStyle(Sty.danger) }
            if loaded != nil && !locked {
                FlowRow {
                    Button("Add a sticky note") { add(NoteCards.STICKY) }.buttonStyle(StyButtonStyle())
                    Button("Add a to-do") { add(NoteCards.TODO) }.buttonStyle(StyButtonStyle())
                }
            }
        }
        .frame(maxWidth: .infinity, alignment: .leading)
        .task(id: "\(key)-\(seen.version)") {
            let store = self.store
            do { loaded = try await offMain { try store.load() }; problem = "" } catch {
                if !Task.isCancelled { problem = whyText(error, "The sticky notes and to-dos could not be read.") }
            }
        }
        .task(id: undo?.card.id) {
            guard undo != nil else { return }
            try? await Task.sleep(for: .seconds(6))
            if !Task.isCancelled { undo = nil }
        }
        .onChange(of: key) { _, _ in loaded = nil; problem = ""; undo = nil; focusId = "" }
    }
}

/// A field with the cards' look: a bordered box on the page.
private struct CardField: ViewModifier {
    func body(content: Content) -> some View {
        content.font(StyType.body).foregroundStyle(Sty.ink)
            .padding(StySize.space2)
            .background(Sty.bg, in: StyShape.md)
            .overlay { StyShape.md.strokeBorder(Sty.border, lineWidth: 1) }
    }
}

private struct StickyCard: View {
    let card: NoteCard
    let locked: Bool
    let focus: Bool
    let save: (NoteCard) -> Void
    let onRemove: () -> Void
    @State private var text = ""
    @FocusState private var focused: Bool

    var body: some View {
        VStack(alignment: .trailing, spacing: 0) {
            TextField("Sticky note", text: $text, axis: .vertical)
                .lineLimit(2...)
                .focused($focused).disabled(locked)
                .modifier(CardField())
            if !locked { Button("Remove", action: onRemove).buttonStyle(StyTextButtonStyle()) }
        }
        .padding(.vertical, StySize.space1)
        .onAppear { text = card.text; if focus { focused = true } }
        .onChange(of: card.text) { _, t in text = t }
        .onChange(of: focused) { _, on in
            var c = card
            if !on && text != card.text { c.text = text; save(c) }
        }
    }
}

private struct TodoCard: View {
    let card: NoteCard
    let locked: Bool
    let focus: Bool
    let save: (NoteCard) -> Void
    let onRemove: () -> Void
    @State private var title = ""
    @State private var adding = ""
    @FocusState private var titleFocused: Bool
    @FocusState private var addFocused: Bool

    private func with(_ items: [CardItem]) -> NoteCard { var c = card; c.text = title; c.items = items; return c }

    private func addItem() {
        let t = adding.trimmingCharacters(in: .whitespacesAndNewlines)
        if t.isEmpty { return }
        adding = ""
        save(with(card.items + [CardItem(false, t)]))
    }

    var body: some View {
        VStack(alignment: .leading, spacing: StySize.space1) {
            TextField("To-do list", text: $title)
                .font(StyType.bodyStrong).focused($titleFocused).disabled(locked)
                .modifier(CardField())
            ForEach(Array(card.items.enumerated()), id: \.offset) { i, item in
                TodoLine(item: item, locked: locked,
                         onTick: { on in var items = card.items; items[i].done = on; save(with(items)) },
                         onText: { t in var items = card.items; items[i].text = t; save(with(items)) },
                         onRemove: { var items = card.items; items.remove(at: i); save(with(items)) })
            }
            if !locked {
                TextField("Add an item", text: $adding)
                    .focused($addFocused).submitLabel(.done).onSubmit(addItem)
                    .modifier(CardField())
                    .padding(.top, StySize.space1)
                HStack { Spacer(); Button("Remove to-do", action: onRemove).buttonStyle(StyTextButtonStyle()) }
            }
        }
        .padding(.vertical, StySize.space1)
        .onAppear { title = card.text; if focus { addFocused = true } }
        .onChange(of: card.text) { _, t in title = t }
        .onChange(of: titleFocused) { _, on in if !on && title != card.text { save(with(card.items)) } }
    }
}

private struct TodoLine: View {
    let item: CardItem
    let locked: Bool
    let onTick: (Bool) -> Void
    let onText: (String) -> Void
    let onRemove: () -> Void
    @State private var line = ""
    @FocusState private var focused: Bool

    var body: some View {
        HStack(spacing: StySize.space2) {
            Button { onTick(!item.done) } label: {
                Image(systemName: item.done ? "checkmark.square.fill" : "square")
                    .foregroundStyle(item.done ? Sty.honeyText : Sty.inkMuted)
                    .frame(width: StySize.touch, height: StySize.touch)
            }
            .buttonStyle(.plain).disabled(locked)
            .accessibilityLabel(item.done ? "Done: \(item.text)" : "Not done: \(item.text)")
            TextField("", text: $line).focused($focused).disabled(locked).modifier(CardField())
            if !locked { Button("Remove", action: onRemove).buttonStyle(StyTextButtonStyle()) }
        }
        .onAppear { line = item.text }
        .onChange(of: item.text) { _, t in line = t }
        .onChange(of: focused) { _, on in if !on && line != item.text { onText(line) } }
    }
}
