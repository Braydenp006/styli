import StyliKit
import SwiftUI

/// "Write it as": let Styli choose, or pick a kind from a list, with a picture of how the picked kind is formatted.
struct WriteItAs: View {
    let kinds: [SpeakKind]
    var recommended = "" // the kind the AI picked for what was said; "" before anything is
    var current = ""     // the kind it is written as now
    let note: String     // a line under the title
    let action: String   // the bottom button's words
    let pick: (String) -> Void // a kind's name, or "" to let Styli choose

    @State private var selected: String // the kind picked here: "" is Let Styli choose
    @State private var open = false     // whether the list of kinds is showing
    @State private var chosen = false   // the person picked a kind themselves, so the start stops following what arrives

    @Environment(\.accessibilityReduceMotion) private var reduceMotion

    init(kinds: [SpeakKind], recommended: String = "", current: String = "", note: String, action: String, pick: @escaping (String) -> Void) {
        self.kinds = kinds
        self.recommended = recommended
        self.current = current
        self.note = note
        self.action = action
        self.pick = pick
        _selected = State(initialValue: kinds.contains { $0.name == recommended } ? recommended : "")
    }

    var body: some View {
        ScrollView {
            VStack(alignment: .leading, spacing: StySize.space4) {
                Text("Write it as").font(StyType.title).foregroundStyle(Sty.ink)
                Text(note).font(StyType.small).foregroundStyle(Sty.inkMuted)
                letStyliChoose
                Text("Pick yourself").font(StyType.heading).foregroundStyle(Sty.ink)
                    .accessibilityAddTraits(.isHeader)
                accordion
                if let kind = orderedKinds.first(where: { $0.name == selected }) {
                    ExamplePreview(markdown: kind.example)
                }
            }
            .padding(StySize.space4)
            .frame(maxWidth: .infinity, alignment: .leading)
        }
        .background(Sty.bg)
        .safeAreaInset(edge: .bottom) {
            Button { pick(selected) } label: { Text(action).frame(maxWidth: .infinity) }
                .buttonStyle(StyButtonStyle(primary: true))
                .padding(StySize.space4)
                .background(Sty.bg)
        }
        .onChange(of: kinds) { _, arrived in startSelection(arrived) }
    }

    /// The card that hands the choice back to Styli.
    private var letStyliChoose: some View {
        Button { select("") } label: {
            VStack(alignment: .leading, spacing: StySize.space2) {
                HStack(spacing: StySize.space2) {
                    Text("Let Styli choose").font(StyType.ui.weight(.semibold)).foregroundStyle(Sty.ink)
                    Spacer(minLength: 0)
                    if recommended.isEmpty {
                        Text("Recommended").font(StyType.caption).foregroundStyle(Sty.honeyText)
                            .padding(.horizontal, StySize.space2).padding(.vertical, StySize.space1)
                            .background(Sty.honeyTint, in: Capsule())
                    }
                    if selected.isEmpty { Image(systemName: "checkmark").font(StyType.ui.weight(.semibold)).foregroundStyle(Sty.honeyText) }
                }
                Text("Listens to what you say and picks the kind that fits.")
                    .font(StyType.small).foregroundStyle(Sty.inkMuted)
            }
            .padding(StySize.space4)
            .frame(maxWidth: .infinity, minHeight: StySize.touch, alignment: .leading)
            .background(selected.isEmpty ? Sty.honeyTint : Color.clear, in: StyShape.lg)
            .stySurface(in: StyShape.lg)
            .overlay { if selected.isEmpty { StyShape.lg.strokeBorder(Sty.honeyText, lineWidth: 1) } }
        }
        .buttonStyle(.plain)
        .accessibilityAddTraits(selected.isEmpty ? .isSelected : [])
    }

    /// One card whose top row opens the kinds inside it.
    private var accordion: some View {
        VStack(spacing: 0) {
            Button(action: toggle) {
                HStack(spacing: StySize.space2) {
                    Text(selected.isEmpty ? "Choose a kind" : selected)
                        .font(StyType.ui.weight(.semibold))
                        .foregroundStyle(selected.isEmpty ? Sty.inkMuted : Sty.ink)
                    Spacer(minLength: 0)
                    Image(systemName: "chevron.down")
                        .font(StyType.small).foregroundStyle(Sty.inkMuted)
                        .rotationEffect(.degrees(open ? 180 : 0))
                }
                .padding(StySize.space4)
                .frame(maxWidth: .infinity, minHeight: StySize.touch, alignment: .leading)
                .contentShape(Rectangle())
            }
            .buttonStyle(.plain)
            .accessibilityLabel("Pick yourself")
            .accessibilityValue(selected.isEmpty ? "Choose a kind" : selected)
            .accessibilityHint(open ? "Closes the list of kinds" : "Opens the list of kinds")

            if open {
                ForEach(Array(orderedKinds.enumerated()), id: \.offset) { item in
                    if item.offset > 0 { Rectangle().fill(Sty.border).frame(height: 0.5) }
                    row(item.element)
                }
            }
        }
        .stySurface(in: StyShape.lg)
    }

    private func row(_ kind: SpeakKind) -> some View {
        Button {
            withAnimation(reduceMotion ? nil : .snappy) {
                select(kind.name)
                open = false
            }
        } label: {
            HStack(spacing: StySize.space2) {
                Text(kind.name).font(StyType.ui).foregroundStyle(Sty.ink)
                if kind.own { Text("Yours").font(StyType.caption).foregroundStyle(Sty.inkMuted) }
                if kind.name == recommended {
                    Text("Recommended").font(StyType.caption).foregroundStyle(Sty.honeyText)
                        .padding(.horizontal, StySize.space2).padding(.vertical, StySize.space1)
                        .background(Sty.honeyTint, in: Capsule())
                }
                if kind.name == current { Text("In use now").font(StyType.caption).foregroundStyle(Sty.inkMuted) }
                Spacer(minLength: 0)
                if kind.name == selected { Image(systemName: "checkmark").font(StyType.ui.weight(.semibold)).foregroundStyle(Sty.honeyText) }
            }
            .padding(.horizontal, StySize.space4)
            .padding(.vertical, StySize.space3)
            .frame(maxWidth: .infinity, minHeight: StySize.touch, alignment: .leading)
            .contentShape(Rectangle())
        }
        .buttonStyle(.plain)
        .accessibilityLabel(kind.name + (kind.name == recommended ? ", recommended" : "") + (kind.name == current ? ", in use now" : ""))
        .accessibilityAddTraits(kind.name == selected ? .isSelected : [])
    }

    private func toggle() {
        withAnimation(reduceMotion ? nil : .snappy) { open.toggle() }
    }

    /// A kind picked by hand: the start stops following the kinds that arrive later.
    private func select(_ name: String) {
        chosen = true
        selected = name
    }

    /// Before anything is picked: `recommended` when it is one of the kinds, else Let Styli choose.
    private func startSelection(_ arrived: [SpeakKind]) {
        guard !chosen else { return }
        selected = arrived.contains { $0.name == recommended } ? recommended : ""
    }

    private var orderedKinds: [SpeakKind] {
        guard let first = kinds.first(where: { $0.name == recommended }) else { return kinds }
        return [first] + kinds.filter { $0.name != recommended }
    }
}

/// A small picture of the formatted note, not editable text.
private struct ExamplePreview: View {
    let markdown: String

    enum Block {
        case heading(String), task(String, Bool), bullet(String), number(String, String), table([[String]]), text(String)
    }

    static func blocks(_ markdown: String) -> [Block] {
        var parsed: [Block] = []
        var rows: [[String]] = []
        func closeTable() {
            guard let first = rows.first else { return }
            parsed.append(.table(rows.map { $0 + Array(repeating: "", count: max(0, first.count - $0.count)) }))
            rows = []
        }
        for line in markdown.components(separatedBy: "\n") {
            let trimmed = line.trimmingCharacters(in: .whitespaces)
            if trimmed.isEmpty { closeTable(); continue }
            if trimmed.hasPrefix("<!--") && trimmed.hasSuffix("-->") { continue }
            if trimmed.hasPrefix("|") {
                var inner = trimmed
                if inner.hasPrefix("|") { inner.removeFirst() }
                if inner.hasSuffix("|") { inner.removeLast() }
                if inner.allSatisfy({ $0 == "-" || $0 == ":" || $0 == "|" || $0 == " " }) { continue }
                rows.append(inner.components(separatedBy: "|").map { clean($0.trimmingCharacters(in: .whitespaces)) })
                continue
            }
            closeTable()
            let hashes = trimmed.prefix { $0 == "#" }
            if !hashes.isEmpty, trimmed.dropFirst(hashes.count).hasPrefix(" ") {
                parsed.append(.heading(clean(String(trimmed.dropFirst(hashes.count + 1)))))
                continue
            }
            if trimmed.hasPrefix("- [ ]") {
                parsed.append(.task(clean(String(trimmed.dropFirst("- [ ]".count)).trimmingCharacters(in: .whitespaces)), false))
                continue
            }
            if trimmed.hasPrefix("- [x]") || trimmed.hasPrefix("- [X]") {
                parsed.append(.task(clean(String(trimmed.dropFirst("- [x]".count)).trimmingCharacters(in: .whitespaces)), true))
                continue
            }
            if trimmed.hasPrefix("- ") || trimmed.hasPrefix("* ") {
                parsed.append(.bullet(clean(String(trimmed.dropFirst(2)))))
                continue
            }
            let digits = trimmed.prefix { $0.isNumber }
            if !digits.isEmpty, trimmed.dropFirst(digits.count).hasPrefix(". ") {
                parsed.append(.number(String(digits) + ".", clean(String(trimmed.dropFirst(digits.count + 2)))))
                continue
            }
            parsed.append(.text(clean(trimmed)))
        }
        closeTable()
        return parsed
    }

    private static func clean(_ text: String) -> String {
        text.replacingOccurrences(of: "**", with: "").replacingOccurrences(of: "`", with: "")
    }

    var body: some View {
        VStack(alignment: .leading, spacing: StySize.space3) {
            ForEach(Array(Self.blocks(markdown).enumerated()), id: \.offset) { _, block in
                Self.view(block)
            }
        }
        .padding(StySize.space3)
        .frame(maxWidth: .infinity, alignment: .leading)
        .background(Sty.bg, in: StyShape.md)
        .accessibilityHidden(true)
    }

    @ViewBuilder
    private static func view(_ block: Block) -> some View {
        switch block {
        case .heading(let text):
            Text(text).font(StyType.ui.weight(.semibold)).foregroundStyle(Sty.ink)
        case .text(let text):
            Text(text).font(StyType.small).foregroundStyle(Sty.ink)
        case .task(let text, let done):
            HStack(alignment: .top, spacing: StySize.space2) {
                Image(systemName: done ? "checkmark.square" : "square").font(StyType.small).foregroundStyle(Sty.honeyText)
                Text(text).font(StyType.small).foregroundStyle(Sty.ink)
            }
        case .bullet(let text):
            HStack(alignment: .top, spacing: StySize.space2) {
                Text("•").font(StyType.small).foregroundStyle(Sty.inkMuted)
                Text(text).font(StyType.small).foregroundStyle(Sty.ink)
            }
        case .number(let num, let text):
            HStack(alignment: .top, spacing: StySize.space2) {
                Text(num).font(StyType.small).foregroundStyle(Sty.inkMuted)
                Text(text).font(StyType.small).foregroundStyle(Sty.ink)
            }
        case .table(let rows):
            ScrollView(.horizontal, showsIndicators: false) {
                Grid(alignment: .leading, horizontalSpacing: StySize.space3, verticalSpacing: StySize.space2) {
                    ForEach(Array(rows.enumerated()), id: \.offset) { index, row in
                        GridRow {
                            ForEach(Array(row.enumerated()), id: \.offset) { _, cell in
                                Text(cell)
                                    .font(index == 0 ? StyType.caption.weight(.semibold) : StyType.caption)
                                    .foregroundStyle(index == 0 ? Sty.inkMuted : Sty.ink)
                                    .lineLimit(1)
                            }
                        }
                        if index < rows.count - 1 { Rectangle().fill(Sty.border).frame(height: 0.5).gridCellUnsizedAxes(.horizontal) }
                    }
                }
            }
            .allowsHitTesting(false)
        }
    }
}

#Preview {
    WriteItAs(
        kinds: [
            SpeakKind(name: "Chores", example: "## This week\n\n| Task | When |\n| --- | --- |\n| Honey run | Today |\n| Tidy the desk | Tonight |", own: false),
            SpeakKind(name: "To do", example: "## Today\n- [ ] Record the walk\n- [x] Put the bins out\n- Call Mum about Sunday\n1. Book the vet", own: true),
        ],
        recommended: "Chores",
        current: "To do",
        note: "Say it however you like; Styli writes it up.",
        action: "Write it up",
        pick: { _ in }
    )
}
