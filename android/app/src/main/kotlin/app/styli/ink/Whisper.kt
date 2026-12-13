package app.styli.ink

/**
 * whisper.cpp on this device (src/main/cpp/whisper_jni.c): transcribes a recording's raw audio (16 kHz, 16-bit, mono)
 * with a speech model file. Slow, so it runs on a background thread; nothing leaves the device.
 */
object Whisper {
    init { System.loadLibrary("styli_whisper") }

    /** Hears how far a transcription is, 0 to 100. */
    fun interface Listener { fun onProgress(percent: Int) }

    /** Transcribes [raw] with [model] and returns its lines. Throws IOException with the reason, or "stopped" after [stop]. */
    fun transcribe(model: String, raw: String, listener: Listener?): List<AudireCue> {
        val threads = Runtime.getRuntime().availableProcessors().coerceIn(2, 6) // the big cores; more only slows a phone
        return (run(model, raw, threads, listener) ?: emptyArray()).mapNotNull { Audire.parseSegment(String(it, Charsets.UTF_8)) }
    }

    @JvmStatic private external fun run(model: String, raw: String, threads: Int, listener: Listener?): Array<ByteArray>?

    /** Asks a transcription in progress to stop. */
    @JvmStatic external fun stop()
}
