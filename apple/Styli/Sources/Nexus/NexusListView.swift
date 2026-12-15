// Untested: written on Linux; not compiled until it is built on a Mac.
import SwiftUI
import StyliKit

/// The Nexus as a list (DESIGN.md, Nexus list): one folding group per topic, biggest first, each with the icon the atrium's
/// AI picked, its name and how many notes it holds, then the notes with no link. An open topic shows its notes as a grid of
/// small cards, each showing it on the map with its card, as tapping it there does; a topic's "Show only this topic on the
/// map" dims the rest of the chart.
struct NexusListView: View {
    let m: NexusMap
    let onPick: (Int) -> Void
    @Binding var open: Set<Int> // the groups open, by topic (-1 for the loose notes); kept by the screen across a switch
    let local: [String: LocalNote]? // the notes on this device, by the atrium's id
    let onOnlyTopic: (Int) -> Void // show one topic on the map, with the rest stepped back
    @EnvironmentObject private var model: LibraryModel

    var body: some View {
        let groups = m.groups()
        ScrollView {
            LazyVStack(alignment: .leading, spacing: 0) {
                ForEach(Array(groups.enumerated()), id: \.element.topic) { k, g in
                    if k > 0 { Rectangle().fill(Sty.border).frame(height: 1) }
                    header(g.topic, g.notes.count)
                    if open.contains(g.topic) {
                        if g.topic >= 0 {
                            Button("Show only this topic on the map") { onOnlyTopic(g.topic) }
                                .buttonStyle(StyButtonStyle())
                                .padding(.horizontal, StySize.space4).padding(.bottom, StySize.space2)
                        }
                        LazyVGrid(columns: Array(repeating: GridItem(.flexible(), spacing: StySize.space2, alignment: .top), count: 5), spacing: StySize.space3) {
                            ForEach(g.notes, id: \.self) { i in tile(i) }
                        }
                        .padding(.horizontal, StySize.space4)
                        Spacer().frame(height: StySize.space2)
                    }
                }
            }
            .padding(.vertical, StySize.space1)
            .stySurface(in: StyShape.lg)
            .padding(StySize.space3)
            .padding(.top, StySize.touch)
        }
    }

    private func header(_ t: Int, _ count: Int) -> some View {
        let shown = open.contains(t)
        let name = t < 0 ? "Not linked yet" : m.topicName[t].isEmpty ? "Topic \(t + 1)" : m.topicName[t]
        return Button {
            withAnimation(.easeInOut(duration: 0.2)) { if shown { open.remove(t) } else { open.insert(t) } }
        } label: {
            HStack(spacing: StySize.space3) {
                if t >= 0, !m.topicIcon[t].isEmpty { SvgIcon(d: m.topicIcon[t], color: Sty.inkMuted) } else { StyIcon(ic: .nexus, color: Sty.inkMuted, size: 20) }
                Text(name).font(StyType.bodyStrong).foregroundStyle(Sty.ink).lineLimit(1).frame(maxWidth: .infinity, alignment: .leading)
                Text("\(count)").font(StyType.small).foregroundStyle(Sty.inkMuted)
                StyIcon(ic: .chevron, color: Sty.inkMuted, size: 16).rotationEffect(.degrees(shown ? 90 : 0))
            }
            .padding(.horizontal, StySize.space4).frame(minHeight: StySize.touch).contentShape(Rectangle())
        }
        .buttonStyle(.plain)
        .accessibilityLabel("\(name), \(count) \(count == 1 ? "note" : "notes")")
        .accessibilityValue(shown ? "Open" : "Closed")
    }

    /// A note as a small card: its cover when this device has it, else the Nexus mark, with its title under it.
    private func tile(_ i: Int) -> some View {
        Button { onPick(i) } label: {
            VStack(spacing: StySize.space1) {
                cover(i)
                Text(m.titles[i]).font(StyType.caption).foregroundStyle(Sty.ink).lineLimit(2).multilineTextAlignment(.center)
            }
        }
        .buttonStyle(.plain)
        .accessibilityLabel(m.titles[i])
    }

    private func cover(_ i: Int) -> some View {
        Color.clear
            .aspectRatio(0.75, contentMode: .fit)
            .overlay {
                GeometryReader { g in
                    if let nf = noteFile(i) {
                        CoverView(file: nf, width: g.size.width, height: g.size.height, refresh: model.version)
                    } else {
                        StyShape.md.fill(Sty.bg)
                            .overlay { StyIcon(ic: .nexus, color: Sty.inkMuted, size: 16) }
                    }
                }
            }
            .clipShape(StyShape.md)
            .overlay { StyShape.md.strokeBorder(Sty.border, lineWidth: 1) }
    }

    /// The note in the library, when this device has it: the same match the Nexus card's preview makes.
    private func noteFile(_ i: Int) -> NoteFile? {
        guard let file = local?[m.ids[i]], let lib = model.lib else { return nil }
        return lib.root.allFiles().first(where: { (lib.path($0.0) + [$0.1.name + "." + file.url.pathExtension]).joined(separator: "/") == file.rel })?.1
    }
}
