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
        // The web's list (DESIGN.md, iPhone layout): one card, a compact row per note: its title and folder on a line, then
        // "Related:" and the notes it links to most, as links.
        ScrollView {
            LazyVStack(alignment: .leading, spacing: 0) {
                ForEach(0..<m.size, id: \.self) { i in
                    if i > 0 { Rectangle().fill(Sty.border).frame(height: 1) }
                    row(i)
                }
            }
            .padding(.horizontal, StySize.space4)
            .background(Sty.surface, in: StyShape.lg)
            .overlay { StyShape.lg.strokeBorder(Sty.border, lineWidth: 1) }
            .styDepth(.raised, in: StyShape.lg)
            .padding(StySize.space3)
            .padding(.top, StySize.touch)
        }
        .environment(\.openURL, OpenURLAction { url in
            // The related names are links to "nexus:<index>": open that note when this device has it.
            if url.scheme == "nexus", let j = Int(url.absoluteString.dropFirst("nexus:".count)), j >= 0, j < m.size,
               let f = local?[m.ids[j]], f.canOpen { onOpen(f) }
            return .handled
        })
    }

    private func row(_ i: Int) -> some View {
        let file = local?[m.ids[i]]
        let (near, more) = relatedShown(m, i)
        return VStack(alignment: .leading, spacing: 2) {
            HStack(alignment: .firstTextBaseline, spacing: StySize.space3) {
                title(m.titles[i], file)
                if !m.folders[i].isEmpty && m.folders[i] != "." {
                    Text(m.folders[i]).font(StyType.small).foregroundStyle(Sty.inkMuted).lineLimit(1)
                }
            }
            if file == nil {
                Text(local == nil ? "Finding it on this device…" : "Not on this device").font(StyType.small).foregroundStyle(Sty.inkMuted)
            }
            if !near.isEmpty { Text(related(near, more)).font(StyType.small).foregroundStyle(Sty.inkMuted) }
        }
        .frame(maxWidth: .infinity, minHeight: StySize.touch, alignment: .leading)
        .padding(.vertical, StySize.space2)
    }

    /// "Related: A, B, C, +2 more", the names this device can open as links.
    private func related(_ near: [Int], _ more: Int) -> AttributedString {
        var out = AttributedString("Related: ")
        for (k, j) in near.enumerated() {
            if k > 0 { out += AttributedString(", ") }
            var name = AttributedString(m.titles[j])
            if let f = local?[m.ids[j]], f.canOpen {
                name.link = URL(string: "nexus:\(j)")
                name.foregroundColor = Sty.honeyText
            }
            out += name
        }
        if more > 0 { out += AttributedString(", +\(more) more") }
        return out
    }

    /// A note's title: a link when this device can open it.
    @ViewBuilder private func title(_ text: String, _ file: LocalNote?) -> some View {
        if let file, file.canOpen {
            Button(text) { onOpen(file) }.buttonStyle(.plain).font(StyType.bodyStrong).foregroundStyle(Sty.honeyText).lineLimit(2)
        } else {
            Text(text).font(StyType.bodyStrong).foregroundStyle(Sty.ink).lineLimit(2)
        }
    }
}
