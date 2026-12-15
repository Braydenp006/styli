// Untested: written on Linux from Notifications.kt; not compiled until it is built on a Mac.
import BackgroundTasks
import Foundation
import UserNotifications

/// Notifications from the atrium (docs/NOTIFICATIONS.md, local mode): when Styli comes to the front and when iOS grants
/// it a background refresh, the core is asked what happened on the atrium since the last look, and one notification is
/// shown per kind the person left on. Nothing goes through Apple: the phone asks its own atrium over the paired connection.
enum Notify {
    /// The atrium's event kinds, what a notification of each is called, and whether it starts on (as Notify.KINDS on Android).
    struct Kind { let id: String; let title: String; let many: String; let on: Bool }
    static let KINDS = [
        Kind(id: "conflict", title: "Conflict", many: "notes need settling", on: true),
        Kind(id: "failed", title: "Failed change", many: "changes failed", on: true),
        Kind(id: "rollback", title: "Rollback", many: "rollback events", on: true),
        Kind(id: "device", title: "Devices", many: "device events", on: false),
        Kind(id: "ai", title: "AI reading", many: "readings finished", on: false),
        Kind(id: "zombie", title: "Zombie files", many: "deleted files came back", on: false),
        Kind(id: "maid", title: "Cleanup", many: "cleanup events", on: false),
    ]
    static let task = "app.styli.notify" // also in project.yml, BGTaskSchedulerPermittedIdentifiers
    private static let defaults = UserDefaults.standard

    static func isOn(_ k: Kind) -> Bool { defaults.object(forKey: "notify." + k.id) as? Bool ?? k.on }
    static func setOn(_ k: Kind, _ on: Bool) {
        defaults.set(on, forKey: "notify." + k.id)
        if on { UNUserNotificationCenter.current().requestAuthorization(options: [.alert, .sound, .badge]) { _, _ in } }
    }

    /// The notes folder, kept so a background refresh can find this device's settings.
    static func rememberNotes(_ url: URL) { defaults.set(url.path, forKey: "notify.notes") }

    /// Called once at launch, before the app finishes starting, as BGTaskScheduler requires.
    static func register() {
        BGTaskScheduler.shared.register(forTaskWithIdentifier: task, using: nil) { t in
            Notify.schedule()
            let work = Task.detached { Notify.check() }
            t.expirationHandler = { work.cancel() }
            Task { await work.value; t.setTaskCompleted(success: true) }
        }
    }

    /// Asks iOS for the next background refresh; it decides when, if at all.
    static func schedule() {
        let r = BGAppRefreshTaskRequest(identifier: task)
        r.earliestBeginDate = Date(timeIntervalSinceNow: 15 * 60)
        try? BGTaskScheduler.shared.submit(r)
    }

    /// Asks the atrium and shows what is new. Off the main thread.
    static func check() {
        guard let notes = defaults.string(forKey: "notify.notes"), let config = try? CoreBridge.configDir() else { return }
        var err: NSError?
        let json = MobileNewEvents(notes, config.path, &err) // a C function: the error comes back through the pointer
        guard err == nil, let data = json.data(using: .utf8),
              let out = try? JSONSerialization.jsonObject(with: data) as? [String: Any],
              let groups = out["groups"] as? [[String: Any]] else { return }
        for g in groups {
            guard let k = KINDS.first(where: { $0.id == g["kind"] as? String }), isOn(k) else { continue }
            let count = g["count"] as? Int ?? 1, text = g["text"] as? String ?? ""
            let c = UNMutableNotificationContent()
            c.title = k.title
            c.body = count > 1 ? "\(count) \(k.many). The newest: \(text)" : text
            c.sound = .default
            UNUserNotificationCenter.current().add(UNNotificationRequest(identifier: k.id, content: c, trigger: nil))
        }
    }
}
