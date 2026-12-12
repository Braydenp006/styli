// Untested: written on Linux; not compiled until it is built on a Mac.
import SwiftUI
import StyliKit

/// The Nexus as a list (DESIGN.md, Nexus list): one folding group per topic, biggest first, each with the icon the atrium's
/// AI picked, its name and how many notes it holds, then the notes with no link. A note's row shows it on the map with
/// its card, as tapping it there does.
struct NexusListView: View {
    let m: NexusMap
    let onPick: (Int) -> Void
    @Binding var open: Set<Int> // the groups open, by topic (-1 for the loose notes); kept by the screen across a switch

    var body: some View {
        let groups = m.groups()
        ScrollView {
            LazyVStack(alignment: .leading, spacing: 0) {
                ForEach(Array(groups.enumerated()), id: \.element.topic) { k, g in
                    if k > 0 { Rectangle().fill(Sty.border).frame(height: 1) }
                    header(g.topic, g.notes.count)
                    if open.contains(g.topic) {
                        ForEach(g.notes, id: \.self) { i in row(i) }
                        Spacer().frame(height: StySize.space2)
                    }
                }
            }
            .padding(.vertical, StySize.space1)
            .background(Sty.surface, in: StyShape.lg)
            .overlay { StyShape.lg.strokeBorder(Sty.border, lineWidth: 1) }
            .styDepth(.raised, in: StyShape.lg)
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

    private func row(_ i: Int) -> some View {
        Button { onPick(i) } label: {
            HStack(alignment: .firstTextBaseline, spacing: StySize.space2) {
                Text(m.titles[i]).font(StyType.body).foregroundStyle(Sty.ink).lineLimit(1)
                if !m.folders[i].isEmpty && m.folders[i] != "." {
                    Text(m.folders[i]).font(StyType.small).foregroundStyle(Sty.inkMuted).lineLimit(1)
                }
                Spacer(minLength: 0)
            }
            .padding(.leading, StySize.space4 + 20 + StySize.space3).padding(.trailing, StySize.space4)
            .frame(minHeight: 36).contentShape(Rectangle())
        }
        .buttonStyle(.plain)
    }
}
