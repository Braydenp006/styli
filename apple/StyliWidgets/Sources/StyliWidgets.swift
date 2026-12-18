import Foundation
import SwiftUI
import WidgetKit
import StyliKit

// The widget extension: today's daily note and the Nexus map, read from the App Group the tablet app writes.
// The extension links neither Theme.swift nor the bundled fonts, so the palette and the type mirror
// design/tokens.json by hand and the text falls back to the system faces: serif for headings, default for body.

// MARK: - Tokens

/// One colour token from Theme.swift, its light and dark values picked by the widget's colour scheme.
struct StyliPalette {
    let dark: Bool

    init(_ scheme: ColorScheme) { dark = scheme == .dark }

    var bg: Color { tone(0xF6F1E7, 0x1A1713) }        // bg
    var surface: Color { tone(0xFFFDF8, 0x24201B) }   // surface
    var border: Color { tone(0xE2D9C6, 0x3A332A) }    // border
    var ink: Color { tone(0x1E1B17, 0xF3ECDF) }       // ink
    var inkMuted: Color { tone(0x5C5346, 0xB8AD99) }  // ink-muted
    var honey: Color { Color(styliHex: 0xF2A20F) }    // honey, the same in both schemes

    private func tone(_ light: UInt32, _ shade: UInt32) -> Color { Color(styliHex: dark ? shade : light) }
}

extension Color {
    /// A token written as in tokens.json, #RRGGBB.
    init(styliHex value: UInt32) {
        self.init(.sRGB,
                  red: Double((value >> 16) & 0xFF) / 255,
                  green: Double((value >> 8) & 0xFF) / 255,
                  blue: Double(value & 0xFF) / 255,
                  opacity: 1)
    }
}

/// Spacing and radius tokens, in points.
enum StyliSpace {
    static let x1: CGFloat = 4      // space-1
    static let x2: CGFloat = 8      // space-2
    static let x3: CGFloat = 12     // space-3
    static let x4: CGFloat = 16     // space-4
    static let radiusSm: CGFloat = 6   // radius-sm
    static let radiusMd: CGFloat = 10  // radius-md
}

/// Type tokens as the system faces stand in for Marcellus and Inter.
enum StyliType {
    static let date = Font.system(size: 13, weight: .semibold, design: .serif) // heading 22, smaller for a widget
    static let body = Font.system(size: 13)                                    // small 13
    static let lead = Font.system(size: 14, weight: .medium)                   // ui 14
    static let caption = Font.system(size: 11, weight: .semibold)              // caption 12, tightened for the pill
    static let badge = Font.system(size: 10, weight: .medium)                  // caption 12, tightened for the map badge
    static let hub = Font.system(size: 9, weight: .semibold)                   // hub labels on the map
}

// MARK: - Entry and provider

/// What a widget shows: when it was asked for, and the snapshot the app last shared.
struct StyliWidgetEntry: TimelineEntry {
    let date: Date
    let snapshot: WidgetSnapshot?
}

/// Reads the App Group's widget file, and asks to be read again in half an hour so a missed write never
/// leaves a widget stale for long. The app reloads the timelines itself whenever a note changes.
struct StyliWidgetProvider: TimelineProvider {
    private static let refreshInterval: TimeInterval = 30 * 60

    func placeholder(in context: Context) -> StyliWidgetEntry {
        StyliWidgetEntry(date: .now, snapshot: loaded() ?? .styliSample)
    }

    func getSnapshot(in context: Context, completion: @escaping (StyliWidgetEntry) -> Void) {
        completion(StyliWidgetEntry(date: .now, snapshot: loaded() ?? .styliSample))
    }

    func getTimeline(in context: Context, completion: @escaping (Timeline<StyliWidgetEntry>) -> Void) {
        let entry = StyliWidgetEntry(date: .now, snapshot: loaded())
        let next = Date.now.addingTimeInterval(Self.refreshInterval)
        completion(Timeline(entries: [entry], policy: .after(next)))
    }

    /// The snapshot the app last wrote, nil until the app has written one.
    private func loaded() -> WidgetSnapshot? {
        AppGroupStore.load(WidgetSnapshot.self, filename: AppGroupStore.widgetFile)
    }
}

extension WidgetSnapshot {
    /// Sample data for the gallery, the placeholder and the first snapshot before the app has written a file.
    static var styliSample: WidgetSnapshot {
        WidgetSnapshot(
            updatedAt: .now,
            daily: DailySnapshot(
                dateTitle: Date.now.formatted(.dateTime.weekday(.wide).month(.wide).day()),
                exists: true,
                isInk: false,
                previewLines: ["Morning pages on the porch, then the library index.",
                               "The atrium backup should run after the reading list."],
                openTasks: ["Send the reading list to Vera",
                            "Book the atrium backup drive",
                            "Sketch the Nexus hub layout",
                            "Rewrite the templates section"],
                doneTasksCount: 2
            ),
            nexus: NexusSnapshot(
                noteCount: 42,
                linkCount: 96,
                nodes: [
                    NexusNodeSnapshot(title: "Nexus map", x: 0.46, y: 0.46, degree: 9, topicIndex: 0),
                    NexusNodeSnapshot(title: "Daily note", x: 0.22, y: 0.30, degree: 6, topicIndex: 0),
                    NexusNodeSnapshot(title: "Design tokens", x: 0.70, y: 0.24, degree: 5, topicIndex: 1),
                    NexusNodeSnapshot(title: "Atrium sync", x: 0.80, y: 0.58, degree: 5, topicIndex: 1),
                    NexusNodeSnapshot(title: "Ink rendering", x: 0.30, y: 0.70, degree: 4, topicIndex: 2),
                    NexusNodeSnapshot(title: "Widgets", x: 0.58, y: 0.74, degree: 3, topicIndex: 2),
                    NexusNodeSnapshot(title: "Search", x: 0.14, y: 0.52, degree: 3, topicIndex: -1),
                    NexusNodeSnapshot(title: "Templates", x: 0.62, y: 0.12, degree: 2, topicIndex: 1),
                    NexusNodeSnapshot(title: "AI reading", x: 0.86, y: 0.34, degree: 2, topicIndex: 2),
                    NexusNodeSnapshot(title: "Trash", x: 0.12, y: 0.86, degree: 1, topicIndex: -1),
                    NexusNodeSnapshot(title: "Charts", x: 0.74, y: 0.86, degree: 1, topicIndex: -1),
                    NexusNodeSnapshot(title: "Pairing", x: 0.90, y: 0.78, degree: 1, topicIndex: 2),
                    NexusNodeSnapshot(title: "Folder panel", x: 0.40, y: 0.16, degree: 1, topicIndex: 0),
                    NexusNodeSnapshot(title: "Keyboard bar", x: 0.50, y: 0.88, degree: 1, topicIndex: -1)
                ],
                edges: [[0, 1], [0, 2], [0, 3], [0, 4], [0, 5], [0, 6], [0, 7], [0, 8], [0, 12],
                        [1, 4], [1, 6], [1, 7], [1, 13],
                        [2, 5], [2, 7], [2, 8],
                        [3, 8], [3, 10], [3, 11],
                        [4, 9], [4, 13],
                        [5, 10], [5, 12],
                        [6, 9],
                        [7, 12]]
            )
        )
    }
}

// MARK: - Bundle

@main
struct StyliWidgetsBundle: WidgetBundle {
    var body: some Widget {
        DailyNoteWidget()
        NexusChartWidget()
    }
}

// MARK: - Daily note

/// Today's daily note: the date, how many tasks are open, and the first of them.
struct DailyNoteWidget: Widget {
    private static let kind = "DailyNoteWidget"

    var body: some WidgetConfiguration {
        StaticConfiguration(kind: Self.kind, provider: StyliWidgetProvider()) { entry in
            DailyNoteView(entry: entry)
        }
        .configurationDisplayName("Daily Note")
        .description("See today's daily note and open tasks at a glance.")
        .supportedFamilies([.systemSmall, .systemMedium])
    }
}

/// One row under the header: an open task with its circle, or a line of the note on the medium family.
private struct DailyRow: Identifiable {
    let id: Int
    let bullet: Bool
    let text: String
}

private struct DailyNoteView: View {
    let entry: StyliWidgetEntry

    @Environment(\.colorScheme) private var scheme
    @Environment(\.widgetFamily) private var family

    private var palette: StyliPalette { StyliPalette(scheme) }
    private var daily: DailySnapshot? { entry.snapshot?.daily }
    private var isMedium: Bool { family == .systemMedium }

    /// Small fits three rows, medium four.
    private var rowBudget: Int { isMedium ? 4 : 3 }

    /// Open tasks first, then the note's first lines on medium, up to the family's rows.
    private var rows: [DailyRow] {
        guard let daily, daily.exists else { return [] }
        var out: [DailyRow] = []
        for task in daily.openTasks.prefix(rowBudget) {
            out.append(DailyRow(id: out.count, bullet: true, text: task))
        }
        let room = rowBudget - out.count
        if isMedium, room > 0 {
            for line in daily.previewLines.prefix(room) {
                out.append(DailyRow(id: out.count, bullet: false, text: line))
            }
        }
        return out
    }

    private var hasOpenTasks: Bool { !(daily?.openTasks.isEmpty ?? true) }

    /// The pill: the open count, or the note's own state when there is nothing to tick off.
    private var status: String {
        guard let daily, daily.exists else { return "Start today's note" }
        if !daily.openTasks.isEmpty { return "\(daily.openTasks.count) open" }
        if daily.isInk { return "Handwritten" }
        if daily.doneTasksCount > 0 { return "\(daily.doneTasksCount) done" }
        return "No open tasks"
    }

    private var dateTitle: String {
        daily?.dateTitle ?? Date.now.formatted(.dateTime.weekday(.wide).month(.wide).day())
    }

    var body: some View {
        VStack(alignment: .leading, spacing: StyliSpace.x2) {
            header
            if rows.isEmpty { emptyBody } else { rowList }
            Spacer(minLength: 0)
        }
        .frame(maxWidth: .infinity, maxHeight: .infinity, alignment: .topLeading)
        .containerBackground(palette.bg, for: .widget)
        .widgetURL(URL(string: "styli://daily")!)
    }

    private var header: some View {
        VStack(alignment: .leading, spacing: StyliSpace.x1) {
            Text(dateTitle)
                .font(StyliType.date)
                .foregroundStyle(palette.ink)
                .lineLimit(1)
                .minimumScaleFactor(0.8)
            Text(status)
                .font(StyliType.caption)
                .foregroundStyle(hasOpenTasks ? palette.ink : palette.inkMuted)
                .lineLimit(1)
                .padding(.horizontal, 7)
                .padding(.vertical, 2)
                .background(Capsule().fill(hasOpenTasks ? palette.honey.opacity(0.22) : palette.surface))
                .overlay { Capsule().strokeBorder(palette.border, lineWidth: 0.5) }
        }
    }

    private var rowList: some View {
        VStack(alignment: .leading, spacing: isMedium ? 5 : 4) {
            ForEach(rows) { row in
                HStack(spacing: 6) {
                    if row.bullet {
                        Circle()
                            .strokeBorder(palette.inkMuted.opacity(0.7), lineWidth: 1.2)
                            .frame(width: 9, height: 9)
                    }
                    Text(row.text)
                        .font(StyliType.body)
                        .foregroundStyle(row.bullet ? palette.ink : palette.inkMuted)
                        .lineLimit(1)
                }
            }
        }
    }

    private var emptyBody: some View {
        VStack(alignment: .leading, spacing: StyliSpace.x1) {
            Text("No note for today yet.")
                .font(StyliType.lead)
                .foregroundStyle(palette.ink)
            Text("Tasks you add to today's note show here.")
                .font(StyliType.body)
                .foregroundStyle(palette.inkMuted)
                .lineLimit(2)
        }
    }
}

// MARK: - Nexus map

/// The Nexus: the best connected notes, their links, and the hubs named.
struct NexusChartWidget: Widget {
    private static let kind = "NexusChartWidget"

    var body: some WidgetConfiguration {
        StaticConfiguration(kind: Self.kind, provider: StyliWidgetProvider()) { entry in
            NexusChartView(entry: entry)
        }
        .configurationDisplayName("Nexus Map")
        .description("A live view of your note connections in the Nexus.")
        .supportedFamilies([.systemSmall, .systemMedium, .systemLarge])
    }
}

private struct NexusChartView: View {
    let entry: StyliWidgetEntry

    @Environment(\.colorScheme) private var scheme
    @Environment(\.widgetFamily) private var family

    private var palette: StyliPalette { StyliPalette(scheme) }
    private var nexus: NexusSnapshot? { entry.snapshot?.nexus }

    /// How many hubs get a name: fewer where the map is small, more where it is large.
    private var labelLimit: Int {
        switch family {
        case .systemSmall: return 3
        case .systemLarge: return 6
        default: return 4
        }
    }

    var body: some View {
        let palette = self.palette
        let nexus = self.nexus
        let labels = labelLimit
        ZStack {
            Canvas { context, size in
                drawMap(nexus, labels: labels, palette: palette, in: &context, size: size)
            }
            if nexus?.nodes.isEmpty ?? true { emptyMap }
        }
        .overlay(alignment: .topLeading) { title }
        .overlay(alignment: .bottomTrailing) { badge }
        .containerBackground(palette.bg, for: .widget)
        .widgetURL(URL(string: "styli://nexus")!)
    }

    /// Encapsulates the entire Nexus circle cleanly inside a square celestial ring, using Nexus topic colours.
    private func drawMap(_ nexus: NexusSnapshot?, labels: Int, palette: StyliPalette,
                         in context: inout GraphicsContext, size: CGSize) {
        let dark = scheme == .dark
        let skyBg = dark ? Color(red: 0.075, green: 0.067, blue: 0.055) : palette.surface
        let ringColor = dark ? Color(red: 0.953, green: 0.925, blue: 0.875) : palette.ink
        let pad: CGFloat = family == .systemSmall ? 8 : 10
        let diameter = max(24, min(size.width, size.height) - pad * 2)
        let r = diameter / 2
        let cx = size.width / 2
        let cy = size.height / 2
        let skyRect = CGRect(x: cx - r, y: cy - r, width: diameter, height: diameter)

        // Encapsulating Nexus circle: deep sky fill, subtle inner orbit, and celestial rim.
        context.fill(Path(ellipseIn: skyRect), with: .color(skyBg))
        context.stroke(Path(ellipseIn: skyRect), with: .color(ringColor.opacity(dark ? 0.22 : 0.16)), lineWidth: 1)
        let innerR = r * 0.56
        let innerRect = CGRect(x: cx - innerR, y: cy - innerR, width: innerR * 2, height: innerR * 2)
        context.stroke(Path(ellipseIn: innerRect), with: .color(ringColor.opacity(dark ? 0.09 : 0.08)),
                       style: StrokeStyle(lineWidth: 0.7, dash: [3, 4]))

        guard let nexus, !nexus.nodes.isEmpty else { return }

        // Fit the full node cloud uniformly inside the circle (never clipped or stretched).
        let xs = nexus.nodes.map(\.x), ys = nexus.nodes.map(\.y)
        let midX = ((xs.min() ?? 0.5) + (xs.max() ?? 0.5)) / 2
        let midY = ((ys.min() ?? 0.5) + (ys.max() ?? 0.5)) / 2
        let maxDist = max(0.05, nexus.nodes.map { hypot($0.x - midX, $0.y - midY) }.max() ?? 0.45)
        let usableR = r * 0.80

        func point(_ node: NexusNodeSnapshot) -> CGPoint {
            let nx = (node.x - midX) / maxDist
            let ny = (node.y - midY) / maxDist
            return CGPoint(x: cx + CGFloat(nx) * usableR, y: cy + CGFloat(ny) * usableR)
        }

        let topicColors: [Color] = [
            Color(red: 0.549, green: 0.753, blue: 0.733), // Teal #8CC0BB
            Color(red: 0.663, green: 0.761, blue: 0.580), // Sage #A9C294
            Color(red: 0.839, green: 0.561, blue: 0.525), // Rose #D68F86
            Color(red: 0.851, green: 0.604, blue: 0.447), // Terra #D99A72
            palette.honey,
            Color(red: 0.690, green: 0.612, blue: 0.847), // Lavender
        ]

        for edge in nexus.edges where edge.count >= 2 {
            guard nexus.nodes.indices.contains(edge[0]), nexus.nodes.indices.contains(edge[1]) else { continue }
            var path = Path()
            path.move(to: point(nexus.nodes[edge[0]]))
            path.addLine(to: point(nexus.nodes[edge[1]]))
            context.stroke(path, with: .color(ringColor.opacity(dark ? 0.24 : 0.18)), lineWidth: 0.8)
        }

        let topDegree = CGFloat(max(1, nexus.nodes.map(\.degree).max() ?? 1))
        for node in nexus.nodes {
            let weight = (CGFloat(max(node.degree, 0)) / topDegree).squareRoot()
            let center = point(node)
            let radius = 1.8 + 4.0 * weight
            let baseColor = node.topicIndex >= 0
                ? topicColors[node.topicIndex % topicColors.count]
                : (dark ? Color(red: 0.953, green: 0.925, blue: 0.875) : palette.inkMuted)
            if weight > 0.5 {
                let halo = CGRect(x: center.x - radius * 2.1, y: center.y - radius * 2.1,
                                  width: radius * 4.2, height: radius * 4.2)
                context.fill(Path(ellipseIn: halo), with: .color(baseColor.opacity(dark ? 0.22 : 0.16)))
            }
            let dot = CGRect(x: center.x - radius, y: center.y - radius, width: radius * 2, height: radius * 2)
            context.fill(Path(ellipseIn: dot), with: .color(baseColor.opacity(0.65 + 0.35 * weight)))
        }

        let hubs = nexus.nodes.sorted { $0.degree > $1.degree }.prefix(labels)
        for node in hubs {
            let center = point(node)
            let flip = center.x > cx
            let label = context.resolve(Text(node.title)
                .font(StyliType.hub)
                .foregroundStyle(ringColor.opacity(0.92)))
            let x = flip ? center.x - 6 : center.x + 6
            let y = min(max(center.y, skyRect.minY + 10), skyRect.maxY - 10)
            context.draw(label, at: CGPoint(x: x, y: y), anchor: flip ? .trailing : .leading)
        }
    }

    private var title: some View {
        Text("Nexus")
            .font(StyliType.date)
            .foregroundStyle(palette.ink.opacity(0.75))
            .padding(.leading, 4)
            .padding(.top, 3)
    }

    private var badge: some View {
        Text(badgeText)
            .font(StyliType.badge)
            .foregroundStyle(palette.inkMuted)
            .lineLimit(1)
            .padding(.horizontal, 6)
            .padding(.vertical, 2)
            .background(Capsule().fill(palette.surface))
            .overlay { Capsule().strokeBorder(palette.border, lineWidth: 0.5) }
            .padding(3)
    }

    private var badgeText: String {
        guard let nexus else { return "No links yet" }
        let notes = nexus.noteCount == 1 ? "1 note" : "\(nexus.noteCount) notes"
        let links = nexus.linkCount == 1 ? "1 link" : "\(nexus.linkCount) links"
        return "\(notes) · \(links)"
    }

    private var emptyMap: some View {
        Text("Your Nexus map appears here.")
            .font(StyliType.body)
            .foregroundStyle(palette.inkMuted)
            .multilineTextAlignment(.center)
            .padding(StyliSpace.x4)
    }
}
