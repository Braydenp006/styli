import SwiftUI
import UniformTypeIdentifiers
import StyliKit

/// Settings (SettingsScreen.kt, in part): About, Storage (where the notes folder is) and Sync (what the core says).
/// The tablet's other groups (penmanship, pages, toolbar, selection) wait for the canvas; pairing waits for its own screen.
struct SettingsView: View {
    var body: some View {
        ScrollView {
            VStack(alignment: .leading, spacing: StySize.space5) {
                VStack(alignment: .leading, spacing: StySize.space2) {
                    Text("Settings").font(StyType.title).foregroundStyle(Sty.ink)
                    Text("Changes apply at once and are kept for next time.").font(StyType.body).foregroundStyle(Sty.inkMuted)
                }
                AboutCard()
                StorageCard()
                SyncCard()
            }
            .padding(StySize.space5)
            .frame(maxWidth: 720, alignment: .leading)
            .frame(maxWidth: .infinity)
        }
        .background(Sty.bg.ignoresSafeArea())
    }
}

private struct CardHeading: View {
    let text: String
    var body: some View { Text(text).font(StyType.heading).foregroundStyle(Sty.ink) }
}

/// A line of explanation (SettingsScreen.kt's Note).
private struct Note: View {
    let text: String
    var body: some View { Text(text).font(StyType.small).foregroundStyle(Sty.inkMuted).fixedSize(horizontal: false, vertical: true) }
}

private struct AboutCard: View {
    private var appVersion: String { Bundle.main.object(forInfoDictionaryKey: "CFBundleShortVersionString") as? String ?? "" }

    var body: some View {
        VStack(alignment: .leading, spacing: StySize.space3) {
            CardHeading(text: "About")
            Text("Styli \(appVersion)").font(StyType.bodyStrong).foregroundStyle(Sty.ink)
            Note(text: "The Go core inside this app renders Markdown and syncs your notes with your atrium.")
            Text("Core \(CoreBridge.version)").font(StyType.body).foregroundStyle(Sty.ink).textSelection(.enabled)
        }
        .styCard()
    }
}

/// Where the notes are, and choosing another folder. Changing folder asks first, as on the tablet.
private struct StorageCard: View {
    @EnvironmentObject private var folder: NotesFolder
    @EnvironmentObject private var core: CoreBridge
    @State private var picking = false
    @State private var pending: Pending?
    @State private var working = false
    @State private var failure: String?

    /// A folder chosen and waiting for a yes, with what choosing it would do.
    struct Pending { let url: URL; let isDefault: Bool; let decision: NotesFolder.Decision }

    var body: some View {
        VStack(alignment: .leading, spacing: StySize.space3) {
            CardHeading(text: "Storage")
            Note(text: "Your notes are ordinary files in this folder, so any app or computer can open and copy them. The default folder shows in the Files app and is removed with the app; the copy on your atrium is the safe one.")
            Text(folder.shortName).font(StyType.bodyStrong).foregroundStyle(Sty.ink)
            if let problem = folder.problem {
                Text(problem).font(StyType.small).foregroundStyle(Sty.danger)
            } else {
                Text(folder.isDefault ? "This is the default folder." : "This is not the default folder.").font(StyType.small).foregroundStyle(Sty.inkMuted)
            }
            HStack(spacing: StySize.space3) {
                Button("Choose another folder") { picking = true }.buttonStyle(StyButtonStyle())
                Button("Use the default folder") { ask(NotesFolder.defaultFolder(), isDefault: true) }
                    .buttonStyle(StyButtonStyle()).disabled(folder.isDefault)
            }
            .disabled(working)
            Note(text: working ? "Copying your notes…" : "Changing folder asks first, and can move your notes across. The old folder is never deleted.")
        }
        .styCard()
        .fileImporter(isPresented: $picking, allowedContentTypes: [.folder]) { result in
            switch result {
            case .success(let url): ask(url, isDefault: false)
            case .failure(let e): failure = e.localizedDescription
            }
        }
        .alert(title(pending), isPresented: Binding(get: { pending != nil }, set: { if !$0 { pending = nil } }), presenting: pending) { p in
            switch p.decision {
            case .empty:
                Button("Move my notes there") { switchTo(p, copy: true) }
                Button("Start with an empty folder") { switchTo(p, copy: false) }
                Button("Cancel", role: .cancel) {}
            case .hasFiles:
                Button("Open that folder") { switchTo(p, copy: false) }
                Button("Cancel", role: .cancel) {}
            case .cloud, .same, .overlaps:
                Button("OK", role: .cancel) {}
            }
        } message: { p in
            Text(NotesFolder.message(p.decision))
        }
        .alert("Your notes were not moved", isPresented: Binding(get: { failure != nil }, set: { if !$0 { failure = nil } })) {
            Button("OK", role: .cancel) {}
        } message: {
            Text(failure ?? "")
        }
    }

    private func title(_ p: Pending?) -> String {
        guard let p else { return "" }
        switch p.decision {
        case .cloud, .overlaps: return "That folder will not work"
        default: return p.isDefault ? "Use the default folder?" : "Use \(p.url.lastPathComponent)?"
        }
    }

    private func ask(_ url: URL, isDefault: Bool) {
        // A picked folder is readable only inside its security scope.
        let scoped = !isDefault && url.startAccessingSecurityScopedResource()
        defer { if scoped { url.stopAccessingSecurityScopedResource() } }
        pending = Pending(url: url, isDefault: isDefault, decision: NotesFolder.decide(url, current: folder.url))
    }

    /// Moves to the chosen folder: the notes are copied first if asked (the old folder stays as it was), then the app opens it.
    private func switchTo(_ p: Pending, copy: Bool) {
        let old = folder.url
        let finish = {
            if p.isDefault { folder.useDefault() } else {
                do { try folder.use(p.url) } catch { failure = error.localizedDescription; if let old { core.open(notes: old) } }
            }
        }
        guard copy, let from = old else { finish(); return }
        core.close() // nothing writes to the old folder while it is copied
        working = true
        let dest = p.url, isDefault = p.isDefault
        Task { @MainActor in
            let problem = await Task.detached { () -> String? in
                let scoped = !isDefault && dest.startAccessingSecurityScopedResource()
                defer { if scoped { dest.stopAccessingSecurityScopedResource() } }
                return NotesFolder.copy(from: from, to: dest)
            }.value
            working = false
            if let problem { failure = problem; core.open(notes: from) } else { finish() }
        }
    }
}

/// What sync is doing. Pairing this device with an atrium is built later; until then this only shows the core's status.
private struct SyncCard: View {
    @EnvironmentObject private var core: CoreBridge
    @State private var syncError: String?

    var body: some View {
        VStack(alignment: .leading, spacing: StySize.space3) {
            CardHeading(text: "Sync")
            let st = core.status
            if let e = core.openError {
                Note(text: "The sync core could not start: \(e)")
            } else if st.paired {
                Text(st.atrium).font(StyType.bodyStrong).foregroundStyle(Sty.ink)
                Note(text: "This device is called \u{201C}\(st.device)\u{201D} on the atrium.")
                Text(st.lastSync.isEmpty ? "Not synced yet." : "Last synced \(relativeTimeText(st.lastSync)).").font(StyType.body).foregroundStyle(Sty.ink)
                if !st.error.isEmpty { Text("Last attempt failed: \(st.error)").font(StyType.small).foregroundStyle(Sty.danger) }
                if st.waiting > 0 {
                    Note(text: "\(st.waiting) \(st.waiting == 1 ? "note is" : "notes are") waiting; nothing is lost, they sync when the problem clears.")
                    ForEach(Array(st.waitingWhy.prefix(10).enumerated()), id: \.offset) { Text($0.element).font(StyType.caption).foregroundStyle(Sty.inkMuted) }
                }
                if let syncError { Text("Could not sync: \(syncError)").font(StyType.small).foregroundStyle(Sty.danger) }
                Button(core.syncing ? "Syncing…" : "Sync now") {
                    Task { syncError = await core.syncNow() }
                }
                .buttonStyle(StyButtonStyle(primary: true))
                .disabled(core.syncing)
                Note(text: "This device syncs while the app is open.")
            } else {
                Note(text: "This device is not paired with an atrium yet. Pairing from here is coming soon; until then your notes stay on this device.")
            }
        }
        .styCard()
        .task {
            // Asks only while on screen.
            while !Task.isCancelled {
                core.refresh()
                try? await Task.sleep(for: .seconds(3))
            }
        }
    }
}

// relativeTimeText (SettingsScreen.kt) is StyliKit's.
