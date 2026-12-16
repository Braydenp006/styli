import Foundation
import SherpaOnnxC
import StyliKit
import Stylicore

/// Audire's voice model runner for the core (core/mobile/voiceprint.go): sherpa-onnx with the downloaded CAM++ model
/// turns stretches of a raw recording (16 kHz, 16-bit, mono, as the app records) into voice vectors. The model is loaded
/// for one call and freed after it. As VoiceEmbedder.kt on the tablet.
final class VoiceEmbedder: NSObject, MobileSpeakerEmbedderProtocol {
    private static let rate = 16000, bytesPerMs = 32, minSamples = 8000 // under half a second there is too little of a voice

    func embedSlices(_ modelPath: String?, rawPath: String?, slicesJSON: String?, error: NSErrorPointer) -> String {
        do {
            guard let modelPath, let rawPath, let data = slicesJSON?.data(using: .utf8),
                  let slices = try JSONSerialization.jsonObject(with: data) as? [[Int64]] else { throw IOException("Nothing to listen to.") }
            let raw = try Data(contentsOf: URL(fileURLWithPath: rawPath), options: .alwaysMapped)
            let ex: OpaquePointer? = modelPath.withCString { m in
                "cpu".withCString { p in
                    var cfg = SherpaOnnxSpeakerEmbeddingExtractorConfig(model: m, num_threads: 2, debug: 0, provider: p)
                    return SherpaOnnxCreateSpeakerEmbeddingExtractor(&cfg)
                }
            }
            guard let ex else { throw IOException("The voice model could not be loaded. Remove it and download it again.") }
            defer { SherpaOnnxDestroySpeakerEmbeddingExtractor(ex) }
            let out = slices.map { s in Self.embed(ex, Self.samples(raw, s.first ?? 0, s.count > 1 ? s[1] : 0)) }
            return String(decoding: try JSONSerialization.data(withJSONObject: out), as: UTF8.self)
        } catch let e {
            error?.pointee = e as NSError
            return ""
        }
    }

    private static func embed(_ ex: OpaquePointer, _ samples: [Float]) -> [Double] {
        guard samples.count >= minSamples, let stream = SherpaOnnxSpeakerEmbeddingExtractorCreateStream(ex) else { return [] }
        defer { SherpaOnnxDestroyOnlineStream(stream) }
        samples.withUnsafeBufferPointer { SherpaOnnxOnlineStreamAcceptWaveform(stream, Int32(rate), $0.baseAddress, Int32($0.count)) }
        SherpaOnnxOnlineStreamInputFinished(stream)
        guard SherpaOnnxSpeakerEmbeddingExtractorIsReady(ex, stream) != 0,
              let v = SherpaOnnxSpeakerEmbeddingExtractorComputeEmbedding(ex, stream) else { return [] }
        defer { SherpaOnnxSpeakerEmbeddingExtractorDestroyEmbedding(v) }
        return (0..<Int(SherpaOnnxSpeakerEmbeddingExtractorDim(ex))).map { Double(v[$0]) }
    }

    /// The samples from startMs to endMs ([0, 0] for all of it), cut to what the file has.
    private static func samples(_ raw: Data, _ startMs: Int64, _ endMs: Int64) -> [Float] {
        let len = raw.count / 2 * 2
        let whole = startMs == 0 && endMs == 0
        let from = whole ? 0 : min(max(Int(startMs) * bytesPerMs, 0), len)
        let to = whole ? len : min(max(Int(endMs) * bytesPerMs, from), len)
        return raw[raw.startIndex + from ..< raw.startIndex + to].withUnsafeBytes { b in
            b.bindMemory(to: Int16.self).map { Float(Int16(littleEndian: $0)) / 32768 }
        }
    }
}
