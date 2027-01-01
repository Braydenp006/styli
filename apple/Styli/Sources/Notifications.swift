// Untested: written on Linux from Notifications.kt; not compiled until it is built on a Mac.
import BackgroundTasks
import Foundation
import Stylicore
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
        Kind(id: "aiaddress", title: "AI address changed", many: "AI addresses changed", on: true),
        Kind(id: "device", title: "Devices", many: "device events", on: false),
        Kind(id: "ai", title: "AI reading", many: "readings finished", on: false),
        Kind(id: "zombie", title: "Zombie files", many: "deleted files came back", on: false),
        Kind(id: "maid", title: "Cleanup", many: "cleanup events", on: false),
    ]
    static let task = "app.styli.notify" // also in project.yml, BGTaskSchedulerPermittedIdentifiers
    private static let defaults = UserDefaults.standard

    enum Mode: String { case local, cloud }

    /// Cloud stays hidden until the app registers for remote notifications, so it would only fall back to local.
    static let cloudReady = false

    static var mode: Mode {
        guard cloudReady else { return .local }
        return Mode(rawValue: defaults.string(forKey: "notify.mode") ?? "local") ?? .local
    }
    static var cloudFallback: Bool {
        get { defaults.bool(forKey: "notify.cloudFallback") }
        set { defaults.set(newValue, forKey: "notify.cloudFallback") }
    }

    static func setMode(_ m: Mode, onUpdated: (() -> Void)? = nil) {
        defaults.set(m.rawValue, forKey: "notify.mode")
        if m == .local {
            cloudFallback = false
            Task.detached {
                if let notes = defaults.string(forKey: "notify.notes"), let config = try? CoreBridge.configDir() {
                    var err: NSError?
                    _ = MobileRegisterPush(notes, config.path, "ios", "", &err)
                }
                if let onUpdated { await MainActor.run { onUpdated() } }
            }
        } else {
            refreshCloudStatus(onUpdated: onUpdated)
        }
    }

    /// Registers an APNs device token with the paired atrium when Cloud mode is enabled.
    static func registerDeviceToken(_ tokenHex: String) {
        defaults.set(tokenHex, forKey: "notify.apnsToken")
        guard mode == .cloud else { return }
        Task.detached {
            guard let notes = defaults.string(forKey: "notify.notes"), let config = try? CoreBridge.configDir() else { return }
            var err: NSError?
            let json = MobileRegisterPush(notes, config.path, "ios", tokenHex, &err)
            let ok = parseRelayAvailable(json, err: err)
            await MainActor.run { cloudFallback = !ok }
        }
    }

    /// Checks whether the atrium's push relay is reachable; falls back to local if not.
    static func refreshCloudStatus(onUpdated: (() -> Void)? = nil) {
        guard mode == .cloud else {
            cloudFallback = false
            onUpdated?()
            return
        }
        Task.detached {
            var ok = false
            if let notes = defaults.string(forKey: "notify.notes"), let config = try? CoreBridge.configDir() {
                var err: NSError?
                if let tok = defaults.string(forKey: "notify.apnsToken"), !tok.isEmpty {
                    let json = MobileRegisterPush(notes, config.path, "ios", tok, &err)
                    ok = parseRelayAvailable(json, err: err)
                } else {
                    let json = MobilePushStatus(notes, config.path, &err)
                    ok = parseRelayAvailable(json, err: err)
                }
            }
            await MainActor.run {
                cloudFallback = !ok
                onUpdated?()
            }
        }
    }

    private static func parseRelayAvailable(_ json: String, err: NSError?) -> Bool {
        guard err == nil, let data = json.data(using: .utf8),
              let out = try? JSONSerialization.jsonObject(with: data) as? [String: Any] else { return false }
        return (out["relay"] as? Bool ?? false) && !(out["offline"] as? Bool ?? true)
    }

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
