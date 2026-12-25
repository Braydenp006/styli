package app.styli.ink

import android.content.Context
import android.media.MediaCodec
import android.media.MediaExtractor
import android.media.MediaFormat
import android.net.Uri
import com.google.android.gms.wearable.ChannelClient
import com.google.android.gms.wearable.Wearable
import com.google.android.gms.wearable.WearableListenerService
import java.io.BufferedOutputStream
import java.io.File
import java.io.FileOutputStream
import java.io.IOException
import java.nio.ByteBuffer
import java.nio.ByteOrder
import kotlin.math.floor
import kotlin.math.roundToInt

/**
 * Takes the recording the watch sends over the Wear OS channel, leaves it in the inbox, and once the watch has closed
 * the channel hands every finished file to Audire. The watch sends M4A; [decodeToRaw] turns it into the raw audio that
 * transcribing takes.
 */
class WatchReceiverService : WearableListenerService() {
    override fun onChannelOpened(channel: ChannelClient.Channel) {
        if (channel.path != WATCH_PATH) return
        val dst = File(inboxDir(this), "${System.currentTimeMillis()}.m4a")
        Wearable.getChannelClient(this).receiveFile(channel, Uri.fromFile(dst), false)
    }

    override fun onInputClosed(channel: ChannelClient.Channel, closeReason: Int, appSpecificErrorCode: Int) {
        if (channel.path != WATCH_PATH) return
        // Android may refuse to start the recorder while the app is away: the file then waits in the inbox for the next start.
        if (closeReason == ChannelClient.ChannelCallback.CLOSE_REASON_NORMAL) runCatching { drainInbox(this) }
    }

    companion object {
        const val WATCH_PATH = "/styli/watch-recording"
        private const val RATE = 16000
        private const val TIMEOUT_US = 10_000L

        /** Where the watch's recordings wait until Audire reads them. */
        fun inboxDir(c: Context): File = File(c.filesDir, "audire/watch-inbox").apply { mkdirs() }

        /** Hands every recording already downloaded, oldest name first, to Audire. Files still arriving are empty. */
        fun drainInbox(c: Context) {
            val files = inboxDir(c).listFiles { f -> f.isFile && f.name.endsWith(".m4a") } ?: return
            for (f in files.sortedBy { it.name }) {
                if (f.length() <= 0L) continue
                AudireService.ingestWatchFile(c, f.path)
            }
        }

        /** Decodes the watch's recording [src] to raw audio at [dst], 16 kHz 16-bit mono, as whisper takes it. */
        fun decodeToRaw(src: File, dst: File) {
            val ex = MediaExtractor()
            var codec: MediaCodec? = null
            try {
                ex.setDataSource(src.path)
                val track = (0 until ex.trackCount).firstOrNull { ex.getTrackFormat(it).getString(MediaFormat.KEY_MIME)?.startsWith("audio/") == true }
                    ?: throw IOException("that recording has no sound in it")
                ex.selectTrack(track)
                val inFmt = ex.getTrackFormat(track)
                val c = MediaCodec.createDecoderByType(inFmt.getString(MediaFormat.KEY_MIME)!!)
                codec = c
                c.configure(inFmt, null, null, 0)
                c.start()
                var rate = if (inFmt.containsKey(MediaFormat.KEY_SAMPLE_RATE)) inFmt.getInteger(MediaFormat.KEY_SAMPLE_RATE) else 44100
                var channels = if (inFmt.containsKey(MediaFormat.KEY_CHANNEL_COUNT)) inFmt.getInteger(MediaFormat.KEY_CHANNEL_COUNT) else 1
                var resampler = Linear16k(rate)
                val info = MediaCodec.BufferInfo()
                var inDone = false
                BufferedOutputStream(FileOutputStream(dst)).use { w ->
                    val bytes = ByteBuffer.allocate(16384).order(ByteOrder.LITTLE_ENDIAN)
                    while (true) {
                        if (!inDone) {
                            val i = c.dequeueInputBuffer(TIMEOUT_US)
                            if (i >= 0) {
                                val buf = c.getInputBuffer(i)!!
                                val n = ex.readSampleData(buf, 0)
                                if (n < 0) {
                                    c.queueInputBuffer(i, 0, 0, 0, MediaCodec.BUFFER_FLAG_END_OF_STREAM)
                                    inDone = true
                                } else {
                                    c.queueInputBuffer(i, 0, n, ex.sampleTime, 0)
                                    ex.advance()
                                }
                            }
                        }
                        val o = c.dequeueOutputBuffer(info, TIMEOUT_US)
                        if (o == MediaCodec.INFO_OUTPUT_FORMAT_CHANGED) {
                            val f = c.outputFormat
                            rate = f.getInteger(MediaFormat.KEY_SAMPLE_RATE)
                            channels = f.getInteger(MediaFormat.KEY_CHANNEL_COUNT)
                            resampler = Linear16k(rate)
                        } else if (o >= 0) {
                            val b = c.getOutputBuffer(o)!!.order(ByteOrder.LITTLE_ENDIAN)
                            b.position(info.offset)
                            b.limit(info.offset + info.size)
                            val frames = info.size / 2 / channels
                            val mono = ShortArray(frames)
                            val sb = b.asShortBuffer()
                            for (k in 0 until frames) {
                                var sum = 0
                                for (ch in 0 until channels) sum += sb.get(k * channels + ch)
                                mono[k] = (sum / channels).toShort()
                            }
                            c.releaseOutputBuffer(o, false)
                            for (v in resampler.push(mono, frames)) {
                                if (bytes.remaining() < 2) { w.write(bytes.array(), 0, bytes.position()); bytes.clear() }
                                bytes.putShort(v)
                            }
                            if (info.flags and MediaCodec.BUFFER_FLAG_END_OF_STREAM != 0) break
                        }
                    }
                    w.write(bytes.array(), 0, bytes.position())
                }
            } catch (e: IOException) {
                dst.delete(); throw e
            } catch (e: Exception) {
                dst.delete(); throw IOException("the recording couldn't be read: ${e.message}", e)
            } finally {
                codec?.let { runCatching { it.stop() }; it.release() }
                ex.release()
            }
        }

        /** Linear resampling to [RATE], keeping the last sample of a chunk so the seam between chunks isn't a click. */
        private class Linear16k(rate: Int) {
            private val step = (if (rate > 0) rate else RATE).toDouble() / RATE
            private var tail = ShortArray(0)
            private var pos = 0.0

            fun push(input: ShortArray, n: Int): ShortArray {
                if (n <= 0) return ShortArray(0)
                val all = ShortArray(tail.size + n)
                tail.copyInto(all)
                input.copyInto(all, tail.size, 0, n)
                val out = ShortArray((((all.size - pos) / step).toInt() + 2).coerceAtLeast(0))
                var m = 0
                while (pos + 1.0 < all.size && m < out.size) {
                    val i = floor(pos).toInt()
                    val f = pos - i
                    val v = all[i].toDouble() * (1 - f) + all[i + 1].toDouble() * f
                    out[m++] = v.roundToInt().coerceIn(-32768, 32767).toShort()
                    pos += step
                }
                val keep = floor(pos).toInt().coerceIn(0, all.size)
                tail = all.copyOfRange(keep, all.size)
                pos -= keep
                return out.copyOf(m)
            }
        }
    }
}
