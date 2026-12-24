import Foundation
import StyliKit
import WidgetKit

/// Keeps the widgets' snapshots in step with this device: today's daily note, and the Nexus map as it last read. The app
/// writes them into the shared app group, where a widget's timeline reads them (apple/StyliWidgets); the widgets never touch
/// the notes folder themselves.
@MainActor
enum WidgetSync {
    /// Today's daily note, as a widget shows it: its first lines and its to-dos, or the line saying it is handwritten, or
    /// nothing yet. Asked afresh whenever the notes folder changes, so a note written in the app shows on the home screen.
    static func refreshDaily(root: URL?) {
        let name = isoDate(Int(Date().timeIntervalSince1970 * 1000))
        var daily = DailySnapshot(dateTitle: name, exists: false, isInk: false, previewLines: [], openTasks: [], doneTasksCount: 0)
        if let folder = root?.appendingPathComponent(DAILY_FOLDER, isDirectory: true) {
            if let md = markdown(folder, name) {
                let text = (try? String(contentsOf: md, encoding: .utf8)) ?? ""
                daily = DailySnapshot.fromMarkdown(dateTitle: name, text: text)
            } else if FileManager.default.fileExists(atPath: folder.appendingPathComponent("\(name).ink").path) {
                daily = DailySnapshot(dateTitle: name, exists: true, isInk: true, previewLines: ["Handwritten daily note"], openTasks: [], doneTasksCount: 0)
            }
        }
        let prev = AppGroupStore.load(WidgetSnapshot.self, filename: AppGroupStore.widgetFile)
        if let prev, prev.daily == daily { return } // the widgets show it already
        let snapshot = WidgetSnapshot(updatedAt: Date(), daily: daily, nexus: prev?.nexus)
        try? AppGroupStore.save(snapshot, filename: AppGroupStore.widgetFile)
        WidgetCenter.shared.reloadAllTimelines()
    }

    /// The Nexus map as the atrium last gave it, for the widget's small chart. The daily note's snapshot stays as it was:
    /// a map read is not the day changing.
    static func refreshNexus(_ map: NexusMap) {
        let prev = AppGroupStore.load(WidgetSnapshot.self, filename: AppGroupStore.widgetFile)
        let snapshot = WidgetSnapshot(updatedAt: Date(), daily: prev?.daily, nexus: NexusSnapshot.fromMap(map))
        try? AppGroupStore.save(snapshot, filename: AppGroupStore.widgetFile)
        WidgetCenter.shared.reloadAllTimelines()
    }

    /// Today's daily note as Markdown: the file at `folder/<name>.md`, or the Markdown file inside a folder named `name`
    /// (a notebook's page), as the Tabularium reads one.
    private static func markdown(_ folder: URL, _ name: String) -> URL? {
        let fm = FileManager.default
        let file = folder.appendingPathComponent("\(name).md")
        var dir: ObjCBool = false
        if fm.fileExists(atPath: file.path, isDirectory: &dir), !dir.boolValue { return file }
        let inside = folder.appendingPathComponent(name, isDirectory: true)
        guard fm.fileExists(atPath: inside.path, isDirectory: &dir), dir.boolValue else { return nil }
        let pages = (try? fm.contentsOfDirectory(at: inside, includingPropertiesForKeys: nil)) ?? []
        return pages.sorted { $0.lastPathComponent < $1.lastPathComponent }.first(where: Vault.isMd)
    }
}
