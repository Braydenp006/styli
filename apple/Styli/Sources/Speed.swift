import QuartzCore
import StyliKit
import UIKit

/// Measuring branch only: times opening each page and starting a recording on made-up notes (-styliSpeed main, nexus or audire).
@MainActor final class Speed: NSObject {
    static let mode = UserDefaults.standard.string(forKey: "styliSpeed") ?? ""
    static let shared = Speed()
    private var link: CADisplayLink?, last = 0.0, worst = 0.0
    private var pending: [String] = [], at: [String: Double] = [:] // what was marked, and the frame after it

    /// Something is ready to show; its time is the next frame's.
    nonisolated static func mark(_ what: String) {
        guard UserDefaults.standard.string(forKey: "styliSpeed") != nil else { return }
        let t = CACurrentMediaTime()
        DispatchQueue.main.async { shared.got(what, t) }
    }
    private func got(_ what: String, _ t: Double) { if what.hasPrefix("mic") { if at[what] == nil { at[what] = t } } else { pending.append(what) } }

    @objc private func tick() {
        let now = CACurrentMediaTime()
        if last > 0 { worst = max(worst, now - last) }
        last = now
        for p in pending where at[p] == nil { at[p] = now }
        pending = []
    }

    static func sinceLaunch() -> Double {
        var info = kinfo_proc(), size = MemoryLayout<kinfo_proc>.stride
        var mib: [Int32] = [CTL_KERN, KERN_PROC, KERN_PROC_PID, getpid()]
        sysctl(&mib, 4, &info, &size, nil, 0)
        let t = info.kp_proc.p_starttime
        return Date().timeIntervalSince1970 - (Double(t.tv_sec) + Double(t.tv_usec) / 1e6)
    }

    private func say(_ s: String) { print("SPEED \(Self.mode) \(s)"); fflush(stdout) }

    private func time(_ name: String, _ marks: [String], limit: Double = 15, _ act: () -> Void) async {
        at = [:]; pending = []; worst = 0; last = CACurrentMediaTime()
        let start = last
        act()
        while CACurrentMediaTime() - start < limit, !marks.allSatisfy({ at[$0] != nil }) { try? await Task.sleep(for: .milliseconds(20)) }
        try? await Task.sleep(for: .milliseconds(600))
        say("\(name): " + marks.map { m in "\(m) " + (at[m].map { String(format: "%.0f ms", ($0 - start) * 1000) } ?? "not within \(Int(limit)) s") }.joined(separator: ", ") + String(format: ", longest freeze %.0f ms", worst * 1000))
    }

    private var ran = false
    func run(_ core: CoreBridge, _ root: URL?, _ go: @escaping (AppSection) -> Void) async {
        guard !Self.mode.isEmpty, !ran else { return }
        ran = true
        link = CADisplayLink(target: self, selector: #selector(tick)); link?.add(to: .main, forMode: .common)
        let up = Self.sinceLaunch(), t0 = CACurrentMediaTime()
        if Self.mode == "mic" { // the microphone taken and let go over and over
            while core.api == nil { try? await Task.sleep(for: .milliseconds(50)) }
            for i in 1...60 {
                let rec = AudireRecorder.shared
                await rec.start(core)
                try? await Task.sleep(for: .milliseconds(i % 5 * 150))
                let t = CACurrentMediaTime(), on = rec.note != nil
                rec.discard(core)
                say("mic \(i) on \(on), let go in \(Int((CACurrentMediaTime() - t) * 1000)) ms \(rec.problem ?? "")"); rec.problem = nil
                try? await Task.sleep(for: .milliseconds(300))
            }
            say("done"); return
        }
        if Self.mode != "main" {
            let s: AppSection = Self.mode == "nexus" ? .nexus : .audire
            await time("tapped as the app opens (\(Int(up * 1000)) ms after launch)", [Self.mode]) { go(s) }
            say("done"); return
        }
        while CACurrentMediaTime() - t0 < 12, at["tab"] == nil || at["elsewhere"] == nil || core.api == nil { try? await Task.sleep(for: .milliseconds(10)); if core.api != nil, at["core"] == nil { at["core"] = CACurrentMediaTime() } }
        say("start: " + ["tab", "core", "elsewhere"].map { k in "\(k) " + (at[k].map { String(format: "%.0f ms", (up + $0 - t0) * 1000) } ?? "none") }.joined(separator: ", ") + String(format: ", longest freeze %.0f ms", worst * 1000))
        try? await Task.sleep(for: .seconds(4))
        await time("Audire, first look", ["audire"]) { go(.audire) }
        await time("Tabularium, back again", ["tab", "elsewhere"]) { go(.tabularium) }
        await time("Nexus, first look", ["nexus"]) { go(.nexus) }
        await time("Audire, again", ["audire"]) { go(.audire) }
        await time("Nexus, again", ["nexus"]) { go(.nexus) }
        await record("Record", core, nil)
        await record("Record in a folder", core, "Audire/Work")
        // As while a sync brings notes in: one is written every 0.7 s.
        let note = root?.appendingPathComponent("Subject 01/Note 001.md")
        let writing = Task.detached { while !Task.isCancelled { if let note { try? Date().description.write(to: note, atomically: false, encoding: .utf8) }; try? await Task.sleep(for: .milliseconds(700)) } }
        go(.tabularium)
        try? await Task.sleep(for: .seconds(1.5))
        await time("Audire, notes arriving", ["audire"]) { go(.audire) }
        await time("Tabularium, notes arriving", ["tab", "elsewhere"]) { go(.tabularium) }
        await record("Record, notes arriving", core, nil)
        writing.cancel()
        say("done")
    }

    private func record(_ name: String, _ core: CoreBridge, _ into: String?) async {
        let rec = AudireRecorder.shared
        await time(name, ["mic asked", "mic heard"], limit: 12) { Task { await rec.start(core, into: into) } }
        if let p = rec.problem { say("  \(p)"); rec.problem = nil }
        for _ in 0..<100 where rec.starting { try? await Task.sleep(for: .milliseconds(100)) }
        rec.discard(core)
        try? await Task.sleep(for: .seconds(2.5))
    }
}
