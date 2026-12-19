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
    static let date = Font.system(size: 17, weight: .semibold)                              // heading, set in the system face for a widget
    static let body = Font.system(size: 13)                                                 // small 13
    static let lead = Font.system(size: 14, weight: .medium)                                // ui 14
    static let caption = Font.system(size: 11, weight: .semibold)                           // caption 12, tightened
    static let badge = Font.system(size: 10, weight: .medium)                               // caption 12, tightened for the map line
    static let count = Font.system(size: 26, weight: .semibold, design: .rounded).monospacedDigit() // the open count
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
                    NexusNodeSnapshot(title: "Design tokens", x: 0.70, y: 0.24, degree: 5, topicIndex: 1, notebook: true),
                    NexusNodeSnapshot(title: "Atrium sync", x: 0.80, y: 0.58, degree: 5, topicIndex: 1),
                    NexusNodeSnapshot(title: "Ink rendering", x: 0.30, y: 0.70, degree: 4, topicIndex: 2, notebook: true),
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
                        [7, 12]],
                edgeStrengths: [0.95, 0.90, 0.86, 0.80, 0.74, 0.70, 0.55, 0.42, 0.36,
                                0.72, 0.50, 0.44, 0.30,
                                0.62, 0.48, 0.40,
                                0.58, 0.34, 0.30,
                                0.52, 0.32,
                                0.46, 0.38,
                                0.30,
                                0.34],
                topicTones: [0.15, 0.55, 0.90]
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
            Rectangle().fill(palette.border).frame(height: 0.5)
            if rows.isEmpty { emptyBody } else { rowList }
            Spacer(minLength: 0)
        }
        .frame(maxWidth: .infinity, maxHeight: .infinity, alignment: .topLeading)
        .containerBackground(palette.surface, for: .widget)
        .widgetURL(URL(string: "styli://daily")!)
    }

    /// A quiet label, the date, and on the right the open count: plain type and one honey mark, no pills.
    private var header: some View {
        HStack(alignment: .firstTextBaseline, spacing: StyliSpace.x2) {
            VStack(alignment: .leading, spacing: 2) {
                HStack(spacing: 5) {
                    RoundedRectangle(cornerRadius: 1.5).fill(palette.honey).frame(width: 3, height: 10)
                    Text("Daily note")
                        .font(StyliType.caption)
                        .foregroundStyle(palette.inkMuted)
                }
                Text(dateTitle)
                    .font(StyliType.date)
                    .foregroundStyle(palette.ink)
                    .lineLimit(1)
                    .minimumScaleFactor(0.75)
            }
            Spacer(minLength: 0)
            if hasOpenTasks, let n = daily?.openTasks.count {
                VStack(alignment: .trailing, spacing: 0) {
                    Text("\(n)").font(StyliType.count).foregroundStyle(palette.ink)
                    Text("open").font(StyliType.badge).foregroundStyle(palette.inkMuted)
                }
            } else {
                Text(status)
                    .font(StyliType.badge)
                    .foregroundStyle(palette.inkMuted)
                    .lineLimit(1)
            }
        }
    }

    private var rowList: some View {
        VStack(alignment: .leading, spacing: isMedium ? 6 : 5) {
            ForEach(rows) { row in
                HStack(spacing: 7) {
                    if row.bullet {
                        RoundedRectangle(cornerRadius: 2.5, style: .continuous)
                            .strokeBorder(palette.inkMuted.opacity(0.8), lineWidth: 1)
                            .frame(width: 10, height: 10)
                    } else {
                        Rectangle().fill(palette.border).frame(width: 10, height: 1)
                    }
                    Text(row.text)
                        .font(StyliType.body)
                        .foregroundStyle(row.bullet ? palette.ink : palette.inkMuted)
                        .lineLimit(1)
                        .privacySensitive() // the note's own words: hidden in StandBy and on the lock screen while locked
                }
            }
        }
    }

    private var emptyBody: some View {
        VStack(alignment: .leading, spacing: StyliSpace.x1) {
            Text("Nothing planned yet")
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

/// The Nexus: the notes and their links on the plate, unworded — the map is the picture, the count pill the only text.
struct NexusChartWidget: Widget {
    private static let kind = "NexusChartWidget"

    var body: some WidgetConfiguration {
        StaticConfiguration(kind: Self.kind, provider: StyliWidgetProvider()) { entry in
            NexusChartView(entry: entry)
        }
        .configurationDisplayName("Nexus Map")
        .description("A live view of your note connections in the Nexus.")
        .supportedFamilies([.systemSmall, .systemMedium, .systemLarge])
        .contentMarginsDisabled() // the map runs to the widget's edges, with no margin or frame round it
    }
}

private struct NexusChartView: View {
    let entry: StyliWidgetEntry

    @Environment(\.colorScheme) private var scheme
    @Environment(\.widgetFamily) private var family

    private var palette: StyliPalette { StyliPalette(scheme) }
    private var nexus: NexusSnapshot? { entry.snapshot?.nexus }

    var body: some View {
        ZStack {
            // The Nexus's own chart (apple/Shared/NexusSkyChart.swift): the app's engraved plate, its rings, its links and
            // its dots, from the snapshot the app shares. The widget asks for the plate without its rim and without any
            // names: at this size the border would be half the map and the words would sit on top of the notes.
            NexusSkyChart(snapshot: nexus ?? NexusSnapshot(noteCount: 0, linkCount: 0, nodes: [], edges: []),
                          labels: 0, rim: false, framed: false)
            if nexus?.nodes.isEmpty ?? true { emptyMap }
        }
        .overlay(alignment: .bottom) { if family != .systemSmall { badge } } // the small widget is the map alone
        .containerBackground(palette.bg, for: .widget)
        .widgetURL(URL(string: "styli://nexus")!)
    }

    /// One plain line along the bottom, over a soft fade so it reads on the map: no pill.
    private var badge: some View {
        HStack(spacing: 5) {
            RoundedRectangle(cornerRadius: 1.5).fill(palette.honey).frame(width: 3, height: 9)
            Text(badgeText)
                .font(StyliType.badge)
                .foregroundStyle(palette.inkMuted)
                .lineLimit(1)
        }
        .padding(.horizontal, 8)
        .padding(.vertical, 5)
        .frame(maxWidth: .infinity, alignment: .leading)
        .background(LinearGradient(colors: [palette.bg.opacity(0), palette.bg.opacity(0.9)], startPoint: .top, endPoint: .bottom))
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
