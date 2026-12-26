// Untested: written on Linux from TrashScreen.kt; not compiled until it is built on a Mac.
import StyliKit
import SwiftUI

/// The Trash tab: files deleted on this device, newest first, as cards like the Tabularium's. Select picks several to
/// restore at once. A file goes back to the folder it came from (made again if it is gone); deleting for good always asks first.
struct TrashView: View {
    var emptyTrash: Binding<Bool> = .constant(false)
    let onSettings: () -> Void
    @EnvironmentObject private var model: LibraryModel
    @Environment(\.statusColumn) private var statusColumn
    @Environment(\.horizontalSizeClass) private var width
    @State private var selecting = false
    @State private var picked: [Trashed] = []
    @State private var ask: [Trashed]? // what a delete-for-good dialog is about

    var body: some View {
        _ = model.version
        let compact = width == .compact
        let items = (model.lib?.trash ?? []).sorted { $0.at > $1.at }
        let now = nowMs()
        return VStack(alignment: .leading, spacing: 0) {
            if items.isEmpty && !selecting {
                // Nothing in the trash: Brayden's empty page, the broken column, with only the help button over it.
                HStack { Spacer(minLength: 0); HelpButton(section: .trash) }
                    .frame(minHeight: StySize.touch)
                    .padding(.trailing, statusColumn)
                EmptyPage(kind: .trash)
            } else {
            bar(items, compact)
            Text(items.isEmpty ? "Nothing in the trash." : "Deleted files stay here until you bring them back or delete them for good. Hold one for more.")
                .font(StyType.body).foregroundStyle(Sty.inkMuted).padding(.top, StySize.space2)
            ScrollView {
                // The library's gap and margins, so as many fit to a row as there (four small on a phone; it showed three).
                FlowLayout(spacing: gridGap(model.ui.noteSize), lineSpacing: gridGap(model.ui.noteSize)) {
                    ForEach(items.indices, id: \.self) { i in card(items[i], now) }
                }
                .tourTarget("trash.items")
                .frame(maxWidth: .infinity, alignment: .leading)
                .padding(.top, StySize.space4).padding(.bottom, StySize.space6)
            }
            .styTrackScrollMinimize()
            }
        }
        .padding(.horizontal, compact ? StySize.space3 : StySize.space6)
        .padding(.top, StySize.space2)
        .frame(maxWidth: .infinity, maxHeight: .infinity, alignment: .topLeading)
        .background(Sty.bg.ignoresSafeArea())
        .styDialog(isPresented: Binding(get: { ask != nil }, set: { if !$0 { ask = nil } })) {
            if let list = ask { purgeDialog(list) }
        }
        .onChange(of: emptyTrash.wrappedValue, initial: true) { _, on in
            guard on else { return }
            emptyTrash.wrappedValue = false
            if !items.isEmpty { ask = items }
        }
    }

    @ViewBuilder private func bar(_ items: [Trashed], _ compact: Bool) -> some View {
        if selecting {
            ScrollView(.horizontal, showsIndicators: false) {
                HStack(spacing: StySize.space2) {
                    Button("Done") { stop() }.buttonStyle(StyButtonStyle(primary: true))
                    Text("\(picked.count) selected").font(StyType.heading).foregroundStyle(Sty.ink).padding(.horizontal, StySize.space2)
                    Button("Restore") { restore(picked) }.buttonStyle(StyButtonStyle()).disabled(picked.isEmpty)
                    Button("Delete for good") { ask = picked }.buttonStyle(StyButtonStyle()).disabled(picked.isEmpty)
                }
                .frame(minHeight: StySize.touch)
            }.scrollClipDisabled()
        } else {
            // Select and Empty trash on the header's line; Trash settings below as an underlined honey link (DESIGN.md, iPhone layout).
            VStack(alignment: .leading, spacing: StySize.space1) {
                HStack(spacing: StySize.space2) {
                    Text("Trash").font(StyType.title).foregroundStyle(Sty.ink).lineLimit(1).frame(maxWidth: .infinity, alignment: .leading)
                    Button("Select") { selecting = true }.buttonStyle(StyButtonStyle()).disabled(items.isEmpty)
                    Button("Empty trash") { ask = items }.buttonStyle(StyButtonStyle()).disabled(items.isEmpty)
                    HelpButton(section: .trash)
                }
                .frame(minHeight: StySize.touch)
                .padding(.trailing, statusColumn) // clear of the Duo's status icons
                Button(action: onSettings) { Text("Trash settings").underline().font(StyType.ui).foregroundStyle(Sty.honeyText) }
                    .buttonStyle(.plain).frame(minHeight: StySize.touch)
            }
        }
    }

    private func card(_ t: Trashed, _ now: Int) -> some View {
        let from = "From " + (t.from.last ?? "Tabularium")
        let ago = agoText(now, t.at)
        let deleted = ago.hasPrefix("Edited") ? "Deleted" + ago.dropFirst("Edited".count) : ago // Kotlin's replaceFirst on a text that starts with it
        let isPicked = picked.contains { $0 === t }
        return CardFace(color: nil, file: t.file, width: noteWidth(model.ui.noteSize),
                        sub: from + "\n" + deleted + (t.stillOnAtrium ? "\nStill on the atrium" : ""),
                        picked: selecting ? isPicked : nil, refresh: model.version)
            .onTapGesture {
                guard selecting else { return }
                if isPicked { picked.removeAll { $0 === t } } else { picked.append(t) }
            }
            .contextMenu {
                if !selecting {
                    Button("Restore") { restore([t]) }
                    Button("Select") { selecting = true; picked.append(t) }
                    Button("Delete for good", role: .destructive) { ask = [t] }
                }
            }
            .accessibilityElement(children: .combine)
    }

    private func stop() { selecting = false; picked.removeAll() }

    private func restore(_ list: [Trashed]) {
        stop()
        model.restore(list, offerUndo: true)
    }

    private func purgeDialog(_ list: [Trashed]) -> some View {
        let close = { ask = nil }
        let extra = list.contains { $0.stillOnAtrium } ? " What is marked \"Still on the atrium\" stays there."
            : list.contains { $0.coreId != nil } ? " The atrium keeps its own copy in its trash until it is emptied there." : ""
        return DialogCard(title: list.count == 1 ? "Delete \"\(list[0].file.name)\" for good?" : "Delete \(list.count) files for good?", onDismiss: close) {
            Text("This removes \(list.count == 1 ? "it" : "them") from this device and cannot be undone." + extra).font(StyType.body).foregroundStyle(Sty.ink)
        } buttons: {
            Button("Cancel", action: close).buttonStyle(StyButtonStyle())
            Button("Delete for good") {
                close(); stop()
                guard let lib = model.lib else { return }
                Task { @MainActor in
                    let got = await model.trashWork { lock, onUI in try purgeItems(lib, list, lock, onUI: onUI) }
                    let why: String?
                    do { why = try got.get() } catch { why = LibraryModel.message(error) }
                    if let why { model.notice = "Could not delete for good: \(why)" }
                    model.changed()
                }
            }.buttonStyle(DangerButtonStyle())
        }
    }
}
