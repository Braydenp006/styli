// Untested: written on Linux from NexusList.kt; not compiled until it is built on a Mac.
import SwiftUI
import StyliKit

/// The Nexus as a list, for reading it rather than seeing it: every note in map order, its folder, and the few notes it
/// links to most strongly. A note this device has opens from here; one it does not is named but not tappable.
struct NexusListView: View {
    let m: NexusMap
    let local: [String: LocalNote]?
    let onOpen: (LocalNote) -> Void

    var body: some View {
        ScrollView {
            LazyVStack(alignment: .leading, spacing: 0) {
                ForEach(0..<m.size, id: \.self) { i in row(i) }
            }
            .padding(StySize.space4)
            .padding(.top, StySize.touch)
        }
    }

    private func row(_ i: Int) -> some View {
        let file = local?[m.ids[i]]
        let (near, more) = relatedShown(m, i)
        return VStack(alignment: .leading, spacing: 0) {
            title(m.titles[i], file, font: StyType.bodyStrong, plain: Sty.ink)
            if file == nil {
                Text(local == nil ? "Finding it on this tablet…" : "Not on this tablet").font(StyType.small).foregroundStyle(Sty.inkMuted)
            }
            if !m.folders[i].isEmpty && m.folders[i] != "." { Text(m.folders[i]).font(StyType.small).foregroundStyle(Sty.inkMuted) }
            if !near.isEmpty {
                Text("Related").font(StyType.caption).foregroundStyle(Sty.inkMuted).padding(.top, StySize.space1)
                FlowRow(spacing: StySize.space3, lineSpacing: StySize.space3) {
                    ForEach(near, id: \.self) { j in
                        title(m.titles[j], local?[m.ids[j]], font: StyType.body, plain: Sty.inkMuted).frame(minHeight: 28)
                    }
                    if more > 0 { Text("+\(more) more").font(StyType.body).foregroundStyle(Sty.inkMuted).frame(minHeight: 28) }
                }
            }
            Divider().overlay(Sty.border).padding(.top, StySize.space3)
        }
        .padding(.vertical, StySize.space2)
    }

    /// A note's title: a link when this device can open it.
    @ViewBuilder private func title(_ text: String, _ file: LocalNote?, font: Font, plain: Color) -> some View {
        if let file, file.canOpen {
            Button(text) { onOpen(file) }.buttonStyle(.plain).font(font).foregroundStyle(Sty.honeyText)
        } else {
            Text(text).font(font).foregroundStyle(plain)
        }
    }
}
