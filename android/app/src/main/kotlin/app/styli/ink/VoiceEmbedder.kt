package app.styli.ink

import app.styli.core.mobile.SpeakerEmbedder
import com.k2fsa.sherpa.onnx.SpeakerEmbeddingExtractor
import com.k2fsa.sherpa.onnx.SpeakerEmbeddingExtractorConfig
import org.json.JSONArray
import java.io.RandomAccessFile

/**
 * Audire's voice model runner for the core (core/mobile/voiceprint.go): sherpa-onnx with the downloaded CAM++ model
 * turns stretches of a raw recording (16 kHz, 16-bit, mono, as the app records) into voice vectors. The model is loaded
 * for one call and freed after it.
 */
class VoiceEmbedder : SpeakerEmbedder {
    override fun embedSlices(modelPath: String, rawPath: String, slicesJSON: String): String {
        val slices = JSONArray(slicesJSON)
        val out = JSONArray()
        val extractor = SpeakerEmbeddingExtractor(config = SpeakerEmbeddingExtractorConfig(model = modelPath, numThreads = 2, debug = false, provider = "cpu"))
        try {
            RandomAccessFile(rawPath, "r").use { raw ->
                for (i in 0 until slices.length()) {
                    val s = slices.getJSONArray(i)
                    out.put(JSONArray(embed(extractor, samples(raw, s.getLong(0), s.getLong(1))).map { it.toDouble() }))
                }
            }
        } finally {
            extractor.release()
        }
        return out.toString()
    }

    private fun embed(extractor: SpeakerEmbeddingExtractor, samples: FloatArray): FloatArray {
        if (samples.size < MIN_SAMPLES) return FloatArray(0)
        val stream = extractor.createStream()
        try {
            stream.acceptWaveform(samples, RATE)
            stream.inputFinished()
            return if (extractor.isReady(stream)) extractor.compute(stream) else FloatArray(0)
        } finally {
            stream.release()
        }
    }

    /** The samples from [startMs] to [endMs] ([0, 0] for all of it), cut to what the file has. */
    private fun samples(raw: RandomAccessFile, startMs: Long, endMs: Long): FloatArray {
        val len = raw.length() / 2 * 2
        val from = if (startMs == 0L && endMs == 0L) 0L else (startMs * BYTES_PER_MS).coerceIn(0, len)
        val to = if (startMs == 0L && endMs == 0L) len else (endMs * BYTES_PER_MS).coerceIn(from, len)
        val bytes = ByteArray((to - from).toInt())
        raw.seek(from)
        raw.readFully(bytes)
        return FloatArray(bytes.size / 2) { i -> ((bytes[2 * i].toInt() and 0xFF) or (bytes[2 * i + 1].toInt() shl 8)).toShort() / 32768f }
    }

    private companion object {
        const val RATE = 16000
        const val BYTES_PER_MS = 32L // 16 samples of 2 bytes
        const val MIN_SAMPLES = RATE / 2 // under half a second there is too little of a voice
    }
}
