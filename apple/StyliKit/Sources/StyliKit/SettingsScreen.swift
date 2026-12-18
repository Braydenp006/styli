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
    case lookAndFeel, penmanship, pages, tabularium, sidebar, trash, `import`, storage, sync, atrium, localAI, notifications, nexus, accessibility, help, about, later // selection is in penmanship (2026-12-13)

    /// The sections shown: all of them (On-device AI came back on 2026-12-15, once llama.cpp was in the app).
    public static var shown: [SettingsSection] { allCases }

    /// Words a search in Settings finds this section by, beyond its name: the settings on its page.
    public var keywords: String {
        switch self {
        case .lookAndFeel: return "theme dark light colour color outlines font appearance"
        case .penmanship: return "pen lines shapes level hold selection lasso button double tap scribble erase stylus pencil"
        case .pages: return "paper template size orientation scroll grid fit page new note daily"
        case .tabularium: return "library folders view sort daily note quick note"
        case .sidebar: return "toolbar rail tools position top bottom left right ink colours"
        case .trash: return "deleted restore empty"
        case .import: return "notability goodnotes samsung notes evernote notion obsidian apple notes zip pdf"
        case .storage: return "folder files location space"
        case .sync: return "pair devices wifi vpn magic words"
        case .atrium: return "server home computer backup ai handover move"
        case .localAI: return "model llama handwriting conversion offline"
        case .notifications: return "alerts reminders"
        case .nexus: return "map palette paths fade suggestions graph"
        case .accessibility: return "motion contrast text size voiceover reduce"
        case .help: return "tour help buttons getting started update what's new"
        case .about: return "version licences privacy legal"
        case .later: return "coming soon planned"
        }
    }

    public var label: String {
        switch self {
        case .lookAndFeel: return "Look and feel"
        case .penmanship: return "Penmanship"; case .pages: return "Pages and scrolling"; case .tabularium: return "Tabularium"; case .sidebar: return "Toolbar"
        case .trash: return "Trash"; case .import: return "Import notes"; case .storage: return "Storage"; case .sync: return "Sync"; case .atrium: return "Atrium"; case .localAI: return "On-device AI"; case .notifications: return "Notifications"
        case .nexus: return "Nexus"; case .accessibility: return "Accessibility"; case .help: return "Help"; case .about: return "About"; case .later: return "Coming later"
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
