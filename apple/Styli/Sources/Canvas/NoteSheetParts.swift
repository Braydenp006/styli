// Untested: written on Linux, not yet built or run.
import StyliKit
import SwiftUI

/// The "Related notes" part of the converted-text sheet: one row per note the atrium's AI found, best first, with its folder and the
/// reason in muted text. A row whose note is on this tablet opens it; one that is not is muted and says so. Nothing shows at all when
/// the atrium has nothing; what is still being looked at is said at the end.
struct RelatedSection: View {
    let ui: RelatedUi
    let onOpen: (RelatedRow) -> Void
    let onDismiss: (RelatedRow) -> Void

    var body: some View {
        switch ui {
        case let .rows(rows, waiting): // a plain stack: it sits in the sheet's scrolling list, and the atrium sends a few rows
            VStack(alignment: .leading, spacing: 0) {
                ForEach(rows, id: \.self) { row in
                    RelatedRowView(row: row, onOpen: onOpen, onDismiss: onDismiss)
                }
                if let waiting {
                    Text(waiting)
                        .font(StyType.caption)
                        .foregroundStyle(Sty.inkMuted)
                        .padding(.vertical, 8)
                }
            }
            .frame(maxWidth: .infinity, alignment: .leading)
        case let .waiting(text):
            Text(text)
                .font(StyType.small)
                .foregroundStyle(Sty.inkMuted)
                .padding(.vertical, 8)
        case let .failed(message):
            Text(message)
                .font(StyType.small)
                .foregroundStyle(Sty.danger)
                .padding(.vertical, 8)
        case RelatedUi.none:
            EmptyView()
        }
    }
}

/// One related note: its title, then its folder and the reason, or that it is not here. "Not related" drops it from the list.
private struct RelatedRowView: View {
    let row: RelatedRow
    let onOpen: (RelatedRow) -> Void
    let onDismiss: (RelatedRow) -> Void

    private var shownTitle: String {
        let t = row.title.trimmingCharacters(in: .whitespacesAndNewlines)
        return t.isEmpty ? "Untitled" : row.title
    }

    var body: some View {
        HStack(spacing: 8) {
            VStack(alignment: .leading, spacing: 2) {
                Text(shownTitle)
                    .font(StyType.body)
                    .foregroundStyle(row.local ? Sty.ink : Sty.inkMuted)
                    .lineLimit(1)
                if row.local {
                    if !row.folder.isEmpty {
                        Text(row.folder)
                            .font(StyType.caption)
                            .foregroundStyle(Sty.inkMuted)
                            .lineLimit(1)
                    }
                    if !row.reason.isEmpty {
                        Text(row.reason)
                            .font(StyType.caption)
                            .foregroundStyle(Sty.inkMuted)
                            .lineLimit(2)
                    }
                } else {
                    Text(RelatedState.NOT_LOCAL)
                        .font(StyType.caption)
                        .foregroundStyle(Sty.inkMuted)
                }
            }
            .frame(maxWidth: .infinity, minHeight: 48, alignment: .leading)
            .padding(.vertical, 6)
            .contentShape(Rectangle())
            .onTapGesture { if row.local { onOpen(row) } }
            .accessibilityElement(children: .combine)
            .accessibilityLabel(row.local ? "Related note: \(shownTitle)" : "Related note: \(shownTitle), \(RelatedState.NOT_LOCAL)")
            .accessibilityAddTraits(row.local ? .isButton : [])

            Button(AiFlagsState.NOT_RELATED) { onDismiss(row) }
                .font(StyType.small)
                .foregroundStyle(Sty.inkMuted)
                .buttonStyle(StyButtonStyle())
                .accessibilityLabel("\(AiFlagsState.NOT_RELATED): \(row.title)")
        }
    }
}

/// The two switches, each with its hint; dimmed, with the reason, while they cannot be flipped.
struct AiFlagsPanel: View {
    let c: AiFlagsController

    var body: some View {
        let why = AiFlagsState.whyNot(c.flags, c.error)
        let f = c.flags ?? AiFlags(locked: false, pinned: false)
        VStack(alignment: .leading, spacing: 0) {
            AiSwitchRow(label: AiFlagsState.LOCK, hint: AiFlagsState.LOCK_HINT, on: f.locked, enabled: why == nil && !c.busy) { on in
                Task.detached { c.set(lock: true, on: on) }
            }
            AiSwitchRow(label: AiFlagsState.PIN, hint: AiFlagsState.PIN_HINT, on: f.pinned, enabled: why == nil && !c.busy) { on in
                Task.detached { c.set(lock: false, on: on) }
            }
            if let why {
                Text(why)
                    .font(StyType.small)
                    .foregroundStyle(c.error != nil ? Sty.danger : Sty.inkMuted)
                    .padding(.top, 6)
            }
        }
        .frame(maxWidth: .infinity, alignment: .leading)
        .padding(.top, 4)
    }
}

/// One switch with its hint; the row is the control, dimmed while it cannot be flipped.
struct AiSwitchRow: View {
    let label: String
    let hint: String?
    let on: Bool
    let enabled: Bool
    let onChange: (Bool) -> Void

    var body: some View {
        HStack(spacing: 12) {
            VStack(alignment: .leading, spacing: 2) {
                Text(label)
                    .font(StyType.body)
                    .foregroundStyle(Sty.ink)
                if let hint {
                    Text(hint)
                        .font(StyType.caption)
                        .foregroundStyle(Sty.inkMuted)
                        .lineLimit(2)
                }
            }
            .frame(maxWidth: .infinity, alignment: .leading)

            Toggle(label, isOn: Binding(get: { on }, set: { onChange($0) }))
                .labelsHidden()
                .toggleStyle(.switch)
                .tint(Sty.honeyText)
                .disabled(!enabled)
        }
        .frame(minHeight: 48)
        .padding(.vertical, 6)
        .opacity(enabled ? 1 : 0.5)
        .accessibilityElement(children: .combine)
    }
}

/// The versions part of the sheet's note view: the switch, then the versions, newest first; a version opens in place.
struct VersionsSection: View {
    let c: VersionsController

    var body: some View {
        VStack(alignment: .leading, spacing: 0) {
            AiSwitchRow(label: VersionsState.KEEP, hint: nil, on: c.info?.keep == true, enabled: c.info != nil && !c.busy) { on in
                Task.detached { c.keep(on) }
            }
            if let info = c.info {
                if info.rows.isEmpty {
                    Text(VersionsState.NONE)
                        .font(StyType.small)
                        .foregroundStyle(Sty.inkMuted)
                        .padding(.vertical, 8)
                } else {
                    ForEach(info.rows, id: \.self) { row in
                        Button { Task.detached { c.read(row) } } label: {
                            Text(VersionsState.label(row))
                                .font(StyType.body)
                                .foregroundStyle(Sty.ink)
                                .frame(maxWidth: .infinity, minHeight: 44, alignment: .leading)
                                .padding(.vertical, 12)
                                .contentShape(Rectangle())
                        }
                        .buttonStyle(.plain)
                    }
                }
            } else if c.error == nil {
                Text("Asking the atrium…")
                    .font(StyType.small)
                    .foregroundStyle(Sty.inkMuted)
                    .padding(.vertical, 8)
            }
            if let error = c.error {
                Text("Needs the atrium: \(error)")
                    .font(StyType.small)
                    .foregroundStyle(Sty.danger)
                    .padding(.vertical, 6)
            }
        }
        .frame(maxWidth: .infinity, alignment: .leading)
    }
}

/// One version, read in place of the note view, with Back and Restore (which asks first).
struct VersionView: View {
    let c: VersionsController
    let notice: (String) -> Void
    @State private var sure = false

    private func restore(_ row: VersionRow) {
        sure = false
        Task.detached { c.restore(notice) }
    }

    var body: some View {
        if let row = c.reading {
            VStack(alignment: .leading, spacing: 0) {
                HStack(spacing: 8) {
                    Button("Back") { c.back() }
                        .font(StyType.body)
                        .foregroundStyle(Sty.ink)
                        .buttonStyle(StyButtonStyle())
                    Text(VersionsState.title(row))
                        .font(StyType.body)
                        .foregroundStyle(Sty.ink)
                        .frame(maxWidth: .infinity, alignment: .leading)
                    Button(VersionsState.RESTORE) { sure = true }
                        .font(StyType.body)
                        .buttonStyle(StyButtonStyle())
                        .disabled(c.readText == nil || c.busy)
                }
                if let error = c.error {
                    Text("Needs the atrium: \(error)")
                        .font(StyType.small)
                        .foregroundStyle(Sty.danger)
                        .padding(.vertical, 6)
                }
                Text(c.readText ?? (c.error == nil ? "Asking the atrium…" : ""))
                    .font(StyType.body)
                    .foregroundStyle(c.readText == nil ? Sty.inkMuted : Sty.ink)
                    .padding(.vertical, 8)
                Spacer(minLength: 8)
            }
            .frame(maxWidth: .infinity, alignment: .leading)
            .styDialog(isPresented: $sure) {
                DialogCard(title: VersionsState.SURE, onDismiss: { sure = false }) {
                    Text(VersionsState.SURE_TEXT)
                        .font(StyType.body)
                        .foregroundStyle(Sty.ink)
                } buttons: {
                    Button("Cancel") { sure = false }
                        .buttonStyle(StyButtonStyle())
                    Button("Restore") { restore(row) }
                        .buttonStyle(StyButtonStyle(primary: true))
                }
            }
        }
    }
}
