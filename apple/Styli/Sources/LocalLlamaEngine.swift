import Foundation
import Stylicore
#if canImport(StyliLlama)
import StyliLlama
#else
// The simulator build leaves llama.cpp out (its released xcframework has no simulator library; see apple.yml), so
// on-device AI says it is not there.
private let notHere = "On-device AI is not in simulator builds."
private func styli_llama_complete(_: String, _: String, _: String, _: String, _: UnsafePointer<UInt8>?, _: Int,
                                  _ err: UnsafeMutablePointer<UnsafeMutablePointer<CChar>?>) -> UnsafeMutablePointer<CChar>? {
    err.pointee = strdup(notHere); return nil
}
private func styli_llama_embed(_: String, _: String, _: UnsafeMutablePointer<Int32>,
                               _ err: UnsafeMutablePointer<UnsafeMutablePointer<CChar>?>) -> UnsafeMutablePointer<Float>? {
    err.pointee = strdup(notHere); return nil
}
private func styli_llama_free(_ p: UnsafeMutableRawPointer?) { free(p) }
#endif

/// On-device AI for iOS and iPadOS: native/llama/styli_llama.cpp over llama.cpp's Metal framework (docs/LOCAL-AI.md).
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
        let image = imageBase64.flatMap { $0.isEmpty ? nil : Data(base64Encoded: $0) } ?? Data()
        var err: UnsafeMutablePointer<CChar>?
        let out = image.withUnsafeBytes { img in
            styli_llama_complete(modelPath ?? "", mmprojPath ?? "", systemPrompt ?? "", userPrompt ?? "",
                                 img.bindMemory(to: UInt8.self).baseAddress, img.count, &err)
        }
        guard let out else { error?.pointee = Self.failure(err); return "" }
        defer { styli_llama_free(out) }
        return String(cString: out)
    }

    func embed(_ modelPath: String?, text: String?, error: NSErrorPointer) -> String {
        lock.lock()
        defer { lock.unlock() }
        var err: UnsafeMutablePointer<CChar>?
        var n: Int32 = 0
        guard let v = styli_llama_embed(modelPath ?? "", text ?? "", &n, &err) else { error?.pointee = Self.failure(err); return "" }
        defer { styli_llama_free(v) }
        return "[" + UnsafeBufferPointer(start: v, count: Int(n)).map { String($0) }.joined(separator: ",") + "]" // the core reads a JSON array
    }

    /// The reason styli_llama gave, as an error the core passes on to the person.
    private static func failure(_ err: UnsafeMutablePointer<CChar>?) -> NSError {
        let why = err.map { String(cString: $0) } ?? "On-device AI failed."
        styli_llama_free(err)
        return NSError(domain: "styli.localai", code: 1, userInfo: [NSLocalizedDescriptionKey: why])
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
