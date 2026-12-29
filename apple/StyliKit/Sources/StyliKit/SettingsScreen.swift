import Foundation

// From SettingsScreen.kt (the screen itself lives in the app).

/// "5 min ago" for an RFC 3339 time.
public func relativeTimeText(_ rfc3339: String) -> String {
    guard let at = VersionsState.parseOffsetDateTime(rfc3339) else { return rfc3339 }
    let t = Int(at.timeIntervalSince1970 * 1000)
    let m = (Int(Date().timeIntervalSince1970 * 1000) - t) / 60000
    if m < 1 { return "just now" }
    if m < 60 { return "\(m) min ago" }
    if m < 1440 { return "\(m / 60) h ago" }
    return "\(m / 1440) days ago"
}

/// The groups on the Settings sidebar. New settings go in a group (or a new one); the list can keep growing. (From SettingsScreen.kt.)
public enum SettingsSection: CaseIterable {
    case lookAndFeel, penmanship, pages, tabularium, sidebar, trash, `import`, storage, sync, atrium, localAI, notifications, nexus, accessibility, help, about, later, developers // selection is in penmanship (2026-12-13)

    /// Settings' groups, in order, as Brayden drew them (2026-12-19): each a card under its gold heading. Help and About
    /// sit together at the end, and For developers is a row of its own after them, shown only to developers.
    public static func groups(developer: Bool) -> [(title: String, sections: [SettingsSection])] {
        var groups: [(title: String, sections: [SettingsSection])] = [
            ("Appearance & Writing", [.lookAndFeel, .penmanship, .pages, .sidebar]),
            ("Workspace", [.tabularium, .nexus, .atrium, .trash]),
            ("Data & Storage", [.import, .storage, .sync]),
            ("System & AI", [.localAI, .notifications, .accessibility]),
            ("Help & About", [.help, .about]),
        ]
        if developer { groups.append(("", [.developers])) }
        return groups
    }

    /// The groups everyone sees: Coming later is hidden until it ships, and For developers only in a debug or TestFlight build.
    public static var groups: [(title: String, sections: [SettingsSection])] { groups(developer: false) }

    /// The sections shown, in the groups' order (On-device AI came back on 2026-12-15, once llama.cpp was in the app).
    public static func shown(developer: Bool) -> [SettingsSection] { groups(developer: developer).flatMap(\.sections) }

    /// The sections everyone sees, in the same order.
    public static var shown: [SettingsSection] { shown(developer: false) }

    /// Words a search in Settings finds this section by, beyond its name: the settings on its page.
    public var keywords: String {
        switch self {
        case .lookAndFeel: return "theme dark light colour color appearance app you came from goodnotes notability onenote"
        case .penmanship: return "pen lines shapes level hold selection lasso button double tap scribble erase stylus pencil handwriting"
        case .pages: return "paper template size orientation scroll grid fit page new note"
        case .tabularium: return "daily note today templates template"
        case .sidebar: return "toolbar rail tools position top bottom left right ink colours"
        case .trash: return "deleted empty keep days"
        case .import: return "notability goodnotes samsung notes evernote notion obsidian apple notes zip pdf"
        case .storage: return "folder files location space"
        case .sync: return "pair devices wifi vpn magic words"
        case .atrium: return "server home computer backup ai readers filing linking version history time handover move"
        case .localAI: return "model llama handwriting conversion offline"
        case .notifications: return "alerts reminders"
        case .nexus: return "map palette paths fade suggested suggestions order graph"
        case .accessibility: return "motion contrast outlines buttons fields voiceover reduce animation"
        case .help: return "tour help buttons getting started replay"
        case .about: return "version licences privacy legal"
        case .later: return "coming soon planned"
        case .developers: return "developer preview cards update review milestone crash getting started"
        }
    }

    public var label: String {
        switch self {
        case .lookAndFeel: return "Look and feel"
        case .penmanship: return "Penmanship"; case .pages: return "Pages and scrolling"; case .tabularium: return "Tabularium"; case .sidebar: return "Toolbar"
        case .trash: return "Trash"; case .import: return "Import notes"; case .storage: return "Storage"; case .sync: return "Sync"; case .atrium: return "Atrium"; case .localAI: return "On-device AI"; case .notifications: return "Notifications"
        case .nexus: return "Nexus"; case .accessibility: return "Accessibility"; case .help: return "Help"; case .about: return "About"; case .later: return "Coming later"; case .developers: return "For developers"
        }
    }

    /// Each row's gold line icon, on the 24 grid (1.5 stroke, round caps and joins). The same paths are in SettingsScreen.kt.
    public var icon: String {
        switch self {
        case .lookAndFeel: return "M12 3a9 9 0 100 18c1.1 0 1.5-.8 1.5-1.6 0-.9-.7-1.3-.7-2.1 0-.9.7-1.5 1.6-1.5H17a4 4 0 004-4c0-4.4-4-8.8-9-8.8zM7.5 11.5h.01M9.5 7.5h.01M14.5 7h.01M17 10.5h.01"
        case .penmanship: return "M14 4l6 6-8.5 8.5a3 3 0 01-4.2 0l-1.8-1.8a3 3 0 010-4.2zM5.5 18.5L3 21"
        case .pages: return "M5 4h11a3 3 0 013 3v13H8a3 3 0 01-3-3zM5 17a3 3 0 013-3h11"
        case .sidebar: return "M4 5h16v14H4zM8.5 5v14M5.8 9h1M5.8 12h1M5.8 15h1"
        case .tabularium: return "M3 20h18M5 20V5h3v15M9.5 20V7h3v13M14 8.2l3-.7 3 12-3 .7z"
        case .nexus: return "M10.8 8.2L7.2 15M13.2 8.2l3.6 6.8M8.5 17.5h7M14.5 6a2.5 2.5 0 11-5 0 2.5 2.5 0 015 0zM8.5 17.5a2.5 2.5 0 11-5 0 2.5 2.5 0 015 0zM20.5 17.5a2.5 2.5 0 11-5 0 2.5 2.5 0 015 0z"
        case .atrium: return "M3 9l9-5 9 5zM5.5 9v9M9.8 9v9M14.2 9v9M18.5 9v9M3 20.5h18"
        case .trash: return "M4 7h16M9 7V4h6v3M6 7l1 13h10l1-13M10 11v6M14 11v6"
        case .import: return "M12 4v11M7 10l5 5 5-5M5 20h14"
        case .storage: return "M3 13l3-7h12l3 7v5H3zM3 13h18M7 15.5h.01"
        case .sync: return "M4.5 11a7.5 7.5 0 0113.4-4.2L20 9M20 4v5h-5M19.5 13a7.5 7.5 0 01-13.4 4.2L4 15M4 20v-5h5"
        case .localAI: return "M10 3l1.6 4.4L16 9l-4.4 1.6L10 15l-1.6-4.4L4 9l4.4-1.6zM18 13l.8 2.2L21 16l-2.2.8L18 19l-.8-2.2L15 16l2.2-.8z"
        case .notifications: return "M6 16v-5a6 6 0 0112 0v5l2 2H4zM10 20.5a2 2 0 004 0"
        case .accessibility: return "M12 4.5h.01M5 8.5l7 1.5 7-1.5M12 10v4.5M12 14.5L9 20M12 14.5l3 5.5"
        case .help: return "M21 12a9 9 0 11-18 0 9 9 0 0118 0zM9.5 9.5a2.5 2.5 0 114 2c-.9.6-1.5 1.1-1.5 2.2M12 17h.01"
        case .about: return "M21 12a9 9 0 11-18 0 9 9 0 0118 0zM12 11v6M12 7.5h.01"
        case .later: return "M21 12a9 9 0 11-18 0 9 9 0 0118 0zM12 7v5l3.5 2"
        case .developers: return "M8 7l-5 5 5 5M16 7l5 5-5 5M14 4l-4 16"
        }
    }
}

/// What the Storage settings show and do (the folder picker lives with the app's start-up code). (From SettingsScreen.kt.)
public final class StorageControls {
    public let path: String
    public let isDefault: Bool
    public let onChoose: () -> Void
    public let onDefault: () -> Void
    public let onImport: () -> Void
    public init(_ path: String, _ isDefault: Bool, _ onChoose: @escaping () -> Void, _ onDefault: @escaping () -> Void, _ onImport: @escaping () -> Void = {}) {
        self.path = path; self.isDefault = isDefault; self.onChoose = onChoose; self.onDefault = onDefault; self.onImport = onImport
    }
}
