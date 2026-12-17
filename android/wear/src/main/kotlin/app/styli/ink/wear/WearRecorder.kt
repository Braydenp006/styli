package app.styli.ink.wear

import android.content.Context
import android.media.MediaRecorder
import android.os.Build
import android.os.SystemClock
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableFloatStateOf
import androidx.compose.runtime.mutableLongStateOf
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.setValue
import java.io.File
import kotlinx.coroutines.CoroutineScope
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.Job
import kotlinx.coroutines.SupervisorJob
import kotlinx.coroutines.delay
import kotlinx.coroutines.isActive
import kotlinx.coroutines.launch

/**
 * Records a meeting on the watch: 16 kHz mono AAC at 24 kbps, small enough to send to the phone in
 * one channel transfer and good enough for the local AI to turn into notes.
 *
 * [level] (0f..1f) and [elapsedMs] are Compose state, polled every 150 ms while recording.
 */
class WearRecorder(private val context: Context) {
    var level by mutableFloatStateOf(0f)
        private set

    var elapsedMs by mutableLongStateOf(0L)
        private set

    var recording by mutableStateOf(false)
        private set

    var paused by mutableStateOf(false)
        private set

    private var recorder: MediaRecorder? = null
    private var file: File? = null
    private var ticker: Job? = null
    private val scope = CoroutineScope(SupervisorJob() + Dispatchers.Main.immediate)
    private var startedAt = 0L
    private var pausedAt = 0L
    private var pausedTotal = 0L

    fun start() {
        if (recorder != null) return
        val dir = File(context.filesDir, "watch-recordings").apply { mkdirs() }
        val target = File(dir, "${System.currentTimeMillis()}.m4a")
        val media = if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.S) {
            MediaRecorder(context)
        } else {
            @Suppress("DEPRECATION") MediaRecorder()
        }
        try {
            media.setAudioSource(MediaRecorder.AudioSource.MIC)
            media.setOutputFormat(MediaRecorder.OutputFormat.MPEG_4)
            media.setAudioEncoder(MediaRecorder.AudioEncoder.AAC)
            media.setAudioChannels(1)
            media.setAudioSamplingRate(SAMPLE_RATE)
            media.setAudioEncodingBitRate(BIT_RATE)
            media.setOutputFile(target.absolutePath)
            media.prepare()
            media.start()
        } catch (e: Exception) {
            runCatching { media.release() }
            target.delete()
            return
        }
        recorder = media
        file = target
        WearTransfer.recordingInProgress = target
        startedAt = SystemClock.elapsedRealtime()
        pausedAt = 0L
        pausedTotal = 0L
        level = 0f
        elapsedMs = 0L
        paused = false
        recording = true
        ticker = scope.launch {
            while (isActive) {
                delay(POLL_MS)
                poll()
            }
        }
    }

    fun pause(paused: Boolean) {
        val media = recorder ?: return
        if (paused == this.paused) return
        if (paused) {
            runCatching { media.pause() }
            pausedAt = SystemClock.elapsedRealtime()
            level = 0f
        } else {
            runCatching { media.resume() }
            if (pausedAt > 0L) pausedTotal += SystemClock.elapsedRealtime() - pausedAt
            pausedAt = 0L
        }
        this.paused = paused
    }

    /** Stops and hands the file to the phone; the watch keeps it until the phone has taken it. */
    fun stop() {
        val media = recorder ?: return
        recorder = null
        ticker?.cancel()
        ticker = null
        val target = file
        file = null
        WearTransfer.recordingInProgress = null
        // stop() throws when the encoder never wrote a sound; the file is then empty or unplayable.
        runCatching { media.stop() }
        runCatching { media.release() }
        recording = false
        paused = false
        pausedAt = 0L
        pausedTotal = 0L
        level = 0f
        if (target != null) {
            if (target.length() > 0L) WearTransfer.send(context, target) else target.delete()
        }
    }

    /** Throws the recording away: nothing is sent, the file is deleted. */
    fun discard() {
        val media = recorder
        recorder = null
        ticker?.cancel()
        ticker = null
        if (media != null) {
            runCatching { media.stop() }
            runCatching { media.release() }
        }
        file?.delete()
        file = null
        WearTransfer.recordingInProgress = null
        recording = false
        paused = false
        pausedAt = 0L
        pausedTotal = 0L
        level = 0f
        elapsedMs = 0L
    }

    /**
     * Screenshot hook, debug builds only: puts the screen in the state a Play Store picture needs,
     * with no microphone and no real meeting. [WearRecordActivity] refuses to call it in release.
     */
    fun applyShotState(state: String) {
        when (state) {
            "recording" -> {
                recording = true
                paused = false
                elapsedMs = 84_000L
                level = 0.72f
            }
            "ready", "synced" -> {
                recording = false
                paused = false
                elapsedMs = 0L
                level = 0f
            }
        }
    }

    private fun poll() {
        val media = recorder ?: return
        if (!paused) {
            val amplitude = runCatching { media.maxAmplitude }.getOrDefault(0)
            level = (amplitude / MAX_AMPLITUDE).coerceIn(0f, 1f)
        }
        val until = if (paused && pausedAt > 0L) pausedAt else SystemClock.elapsedRealtime()
        elapsedMs = (until - startedAt - pausedTotal).coerceAtLeast(0L)
    }

    private companion object {
        const val SAMPLE_RATE = 16_000
        const val BIT_RATE = 24_000
        const val MAX_AMPLITUDE = 32_767f
        const val POLL_MS = 150L
    }
}
