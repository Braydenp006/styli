import Foundation
import Stylicore

/// In-app llama.cpp Metal bridge for iOS and iPadOS (docs/LOCAL-AI.md).
/// Enforces a strict load -> run -> unload lifecycle on every on-click job.
final class LocalLlamaEngine: NSObject, MobileNativeAIRunnerProtocol {
    private let lock = NSLock()

    func complete(
        _ modelPath: String?,
        mmprojPath: String?,
        systemPrompt: String?,
        userPrompt: String?,
        imageBase64: String?,
        error: NSErrorPointer
    ) -> String {
        lock.lock()
        defer { lock.unlock() }
        error?.pointee = NSError(
            domain: "styli.localai",
            code: 1,
            userInfo: [NSLocalizedDescriptionKey: "In-app llama.cpp Metal framework is not bundled in this build yet."]
        )
        return ""
    }

    func embed(_ modelPath: String?, text: String?, error: NSErrorPointer) -> String {
        lock.lock()
        defer { lock.unlock() }
        error?.pointee = NSError(
            domain: "styli.localai",
            code: 1,
            userInfo: [NSLocalizedDescriptionKey: "In-app llama.cpp Metal framework is not bundled in this build yet."]
        )
        return ""
    }

    static var deviceRamMB: Int64 {
        Int64(ProcessInfo.processInfo.physicalMemory / (1024 * 1024))
    }

    static var freeStorageBytes: Int64 {
        let url = FileManager.default.urls(for: .applicationSupportDirectory, in: .userDomainMask).first
            ?? FileManager.default.temporaryDirectory
        let vals = try? url.resourceValues(forKeys: [.volumeAvailableCapacityForImportantUsageKey])
        return vals?.volumeAvailableCapacityForImportantUsage ?? 0
    }

    static func copyCustomModel(from url: URL, task: String) throws -> URL {
        let accessed = url.startAccessingSecurityScopedResource()
        defer { if accessed { url.stopAccessingSecurityScopedResource() } }
        let base = try FileManager.default.url(for: .applicationSupportDirectory, in: .userDomainMask, appropriateFor: nil, create: true)
            .appendingPathComponent("styli-custom-models", isDirectory: true)
        try FileManager.default.createDirectory(at: base, withIntermediateDirectories: true)
        let dst = base.appendingPathComponent("\(task)-custom.gguf")
        if FileManager.default.fileExists(atPath: dst.path) {
            try FileManager.default.removeItem(at: dst)
        }
        try FileManager.default.copyItem(at: url, to: dst)
        return dst
    }
}
