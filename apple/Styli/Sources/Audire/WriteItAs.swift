import StyliKit
import SwiftUI

/// "Write it as": every kind of note a recording can become, each a card that shows how it is formatted.
struct WriteItAs: View {
    let kinds: [SpeakKind]
    var recommended = "" // the kind the AI picked for what was said; "" before anything is
    var current = ""     // the kind it is written as now
    let note: String     // a line under the title
    let pick: (String) -> Void // a kind's name, or "" to let Styli choose

    @Environment(\.horizontalSizeClass) private var sizeClass

    var body: some View {
        ScrollView {
            VStack(alignment: .leading, spacing: StySize.space4) {
                Text("Write it as").font(StyType.title).foregroundStyle(Sty.ink)
                Text(note).font(StyType.small).foregroundStyle(Sty.inkMuted)
                cardStack
            }
            .padding(StySize.space4)
            .frame(maxWidth: .infinity, alignment: .leading)
        }
        .background(Sty.bg)
    }

    @ViewBuilder
    private var cardStack: some View {
        if sizeClass == .regular {
            LazyVGrid(columns: [GridItem(.adaptive(minimum: 280), spacing: StySize.space4)], spacing: StySize.space4) {
                cards
            }
        } else {
            VStack(spacing: StySize.space4) {
                cards
            }
        }
    }

    @ViewBuilder
    private var cards: some View {
        WriteCard(
            name: "Let Styli choose",
            recommended: recommended.isEmpty,
            under: Text("Listens to what you say and picks the kind that fits.")
                .font(StyType.small).foregroundStyle(Sty.inkMuted)
        ) { pick("") }

        ForEach(orderedKinds) { kind in
            WriteCard(
                name: kind.name,
                own: kind.own,
                recommended: kind.name == recommended,
                inUse: kind.name == current,
                under: ExamplePreview(markdown: kind.example)
            ) { pick(kind.name) }
        }
    }

    private var orderedKinds: [SpeakKind] {
        guard let first = kinds.first(where: { $0.name == recommended }) else { return kinds }
        return [first] + kinds.filter { $0.name != recommended }
    }
}

/// One card of the "Write it as" sheet: a name, its marks, and whatever sits under the row.
private struct WriteCard<Under: View>: View {
    let name: String
    var own = false
    var recommended = false
    var inUse = false
    let under: Under
    let pick: () -> Void

    private var label: String {
        name + (recommended ? ", recommended" : "") + (inUse ? ", in use now" : "")
    }

    var body: some View {
        Button(action: pick) {
            VStack(alignment: .leading, spacing: StySize.space2) {
                HStack(spacing: StySize.space2) {
                    Text(name).font(StyType.ui.weight(.semibold)).foregroundStyle(Sty.ink)
                    Spacer(minLength: 0)
                    if own { Text("Yours").font(StyType.caption).foregroundStyle(Sty.inkMuted) }
                    if recommended {
                        Text("Recommended").font(StyType.caption).foregroundStyle(Sty.honeyText)
                            .padding(.horizontal, StySize.space2).padding(.vertical, StySize.space1)
                            .background(Sty.honeyTint, in: Capsule())
                    }
                    if inUse { Image(systemName: "checkmark").font(StyType.ui.weight(.semibold)).foregroundStyle(Sty.honeyText) }
                }
                under.frame(maxWidth: .infinity, alignment: .leading)
            }
            .padding(StySize.space4)
            .frame(maxWidth: .infinity, minHeight: StySize.touch, alignment: .leading)
            .stySurface(in: StyShape.lg)
        }
        .buttonStyle(.plain)
        .accessibilityLabel(label)
        .accessibilityInputLabels([name])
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
            ForEach(Array(Self.blocks(markdown).prefix(7).enumerated()), id: \.offset) { _, block in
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
        pick: { _ in }
    )
}
