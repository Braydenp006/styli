import StyliKit
import SwiftUI

/// Styli for iPad and iPhone. One notes folder and one Go core for the whole app; the core runs while the app is in
/// front and stops when it leaves, as on the Android tablet.
@main
struct StyliApp: App {
    @StateObject private var folder = NotesFolder()
    @StateObject private var core = CoreBridge()

    init() {
        // A phone's screen is narrow: "Fit to screen" leaves only a thin edge round the page.
        if UIDevice.current.userInterfaceIdiom == .phone { PageGeometry.MARGIN = 6 }
        Notify.register()
        CrashWatch.shared.start() // a crash in the last run offers the crash page on this one (ArtCards.swift)
        // CI's iMessage pictures (-styliMessagesSample YES): a sample shelf in the app group for the Messages picker.
        if UserDefaults.standard.bool(forKey: "styliMessagesSample") { SharedNotesSync.writeSample() }
    }

    var body: some Scene {
        WindowGroup {
            Root().environmentObject(folder).environmentObject(core)
        }
    }
}

private struct Root: View {
    @EnvironmentObject private var folder: NotesFolder
    @EnvironmentObject private var core: CoreBridge
    @Environment(\.scenePhase) private var phase

    var body: some View {
        AppShell()
            .onChange(of: folder.url, initial: true) { _, url in
                if let url { core.open(notes: url) } else { core.close() }
            }
            .onChange(of: core.api != nil) { _, open in
                if open {
                    AudireRecorder.shared.leftovers(core) // recordings an earlier run left unfinished
                    WatchReceiver.shared.start(core: core) // the Apple Watch's recordings, and listening for more
                }
            }
            .onChange(of: phase, initial: true) { _, p in
                switch p {
                case .active: core.start(); Task.detached { Notify.check() }
                case .background: core.stop(); Notify.schedule()
                default: break
                }
            }
    }
}
