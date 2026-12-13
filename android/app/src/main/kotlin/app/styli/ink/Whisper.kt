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

    /**
     * Live transcription while recording: what was said in [pcm] (raw 16 kHz, 16-bit, mono), or null. The model stays
     * loaded between calls until [liveDone]. One call at a time.
     */
    fun live(model: String, pcm: ByteArray): String? = synchronized(liveLock) { liveRun(model, pcm, 2) }?.let { String(it, Charsets.UTF_8).trim() }

    @JvmStatic private external fun liveRun(model: String, pcm: ByteArray, threads: Int): ByteArray?

    /** Lets go of live transcription's model. */
    fun liveDone() = synchronized(liveLock) { liveFree() }

    private val liveLock = Any() // the loaded model is one, so a recording's live thread waits for the last one's to let go
    @JvmStatic private external fun liveFree()
}
