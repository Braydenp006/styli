package app.styli.ink

import android.media.AudioFormat
import android.media.MediaCodec
import android.media.MediaExtractor
import android.media.MediaFormat
import android.media.MediaMuxer
import java.io.BufferedInputStream
import java.io.BufferedOutputStream
import java.io.File
import java.io.FileInputStream
import java.io.FileOutputStream
import java.io.IOException
import java.nio.ByteBuffer
import java.nio.ByteOrder

/**
 * A recording's sound files, made with Android's own codecs (nothing bundled): the raw recording (16 kHz, 16-bit, mono)
 * becomes the Opus file in an Ogg container that syncs (20 kbit/s, about 9 MB an hour, the same as every other device),
 * and an Opus file from any device becomes raw audio again for transcribing on this one.
 */
object AudireAudio {
    private const val RATE = 16000
    private const val TIMEOUT_US = 10_000L
    private const val PCM_24 = 21 // AudioFormat.ENCODING_PCM_24BIT_PACKED and _32BIT, named only from Android 12
    private const val PCM_32 = 22

    /** Encodes the raw recording [raw] as Ogg Opus at [out]. Throws IOException if it can't. */
    fun encode(raw: File, out: File) {
        out.delete()
        val fmt = MediaFormat.createAudioFormat(MediaFormat.MIMETYPE_AUDIO_OPUS, RATE, 1)
        fmt.setInteger(MediaFormat.KEY_BIT_RATE, 20_000)
        fmt.setInteger(MediaFormat.KEY_MAX_INPUT_SIZE, 8192)
        val codec = try { MediaCodec.createEncoderByType(MediaFormat.MIMETYPE_AUDIO_OPUS) } catch (e: Exception) { throw IOException("this device has no Opus encoder", e) }
        var muxer: MediaMuxer? = null
        try {
            codec.configure(fmt, null, null, MediaCodec.CONFIGURE_FLAG_ENCODE)
            codec.start()
            val mx = MediaMuxer(out.path, MediaMuxer.OutputFormat.MUXER_OUTPUT_OGG)
            muxer = mx
            var track = -1
            var inDone = false
            var bytesIn = 0L
            val chunk = ByteArray(4096)
            val info = MediaCodec.BufferInfo()
            BufferedInputStream(FileInputStream(raw)).use { input ->
                while (true) {
                    if (!inDone) {
                        val i = codec.dequeueInputBuffer(TIMEOUT_US)
                        if (i >= 0) {
                            val buf = codec.getInputBuffer(i)!!
                            buf.clear()
                            val want = minOf(buf.remaining(), chunk.size) and 1.inv() // whole samples
                            val got = readFully(input, chunk, want) and 1.inv()
                            val pts = bytesIn / 2 * 1_000_000 / RATE
                            if (got <= 0) {
                                codec.queueInputBuffer(i, 0, 0, pts, MediaCodec.BUFFER_FLAG_END_OF_STREAM)
                                inDone = true
                            } else {
                                buf.put(chunk, 0, got)
                                codec.queueInputBuffer(i, 0, got, pts, 0)
                                bytesIn += got
                            }
                        }
                    }
                    val o = codec.dequeueOutputBuffer(info, TIMEOUT_US)
                    if (o == MediaCodec.INFO_OUTPUT_FORMAT_CHANGED) {
                        track = mx.addTrack(codec.outputFormat)
                        mx.start()
                    } else if (o >= 0) {
                        val b = codec.getOutputBuffer(o)!!
                        if (info.flags and MediaCodec.BUFFER_FLAG_CODEC_CONFIG != 0) info.size = 0 // the muxer has it from the format
                        if (info.size > 0 && track >= 0) {
                            b.position(info.offset)
                            b.limit(info.offset + info.size)
                            mx.writeSampleData(track, b, info)
                        }
                        codec.releaseOutputBuffer(o, false)
                        if (info.flags and MediaCodec.BUFFER_FLAG_END_OF_STREAM != 0) break
                    }
                }
            }
            if (track < 0) throw IOException("the Opus encoder wrote nothing")
            mx.stop()
        } catch (e: IOException) {
            out.delete(); throw e
        } catch (e: Exception) {
            out.delete(); throw IOException("the recording couldn't be encoded: ${e.message}", e)
        } finally {
            runCatching { codec.stop() }
            codec.release()
            runCatching { muxer?.release() }
        }
    }

    /** Decodes the Opus file [opus] (from any device) to raw audio at [out], 16 kHz 16-bit mono, as whisper takes it. */
    fun decode(opus: File, out: File, progress: (Int) -> Unit = {}) {
        val ex = MediaExtractor()
        var codec: MediaCodec? = null
        try {
            ex.setDataSource(opus.path)
            val track = (0 until ex.trackCount).firstOrNull { ex.getTrackFormat(it).getString(MediaFormat.KEY_MIME)?.startsWith("audio/") == true }
                ?: throw IOException("that recording has no sound in it")
            ex.selectTrack(track)
            val inFmt = ex.getTrackFormat(track)
            val total = if (inFmt.containsKey(MediaFormat.KEY_DURATION)) inFmt.getLong(MediaFormat.KEY_DURATION) else 0L
            val c = MediaCodec.createDecoderByType(inFmt.getString(MediaFormat.KEY_MIME)!!)
            codec = c
            c.configure(inFmt, null, null, 0)
            c.start()
            var rate = if (inFmt.containsKey(MediaFormat.KEY_SAMPLE_RATE)) inFmt.getInteger(MediaFormat.KEY_SAMPLE_RATE) else 48000
            var channels = if (inFmt.containsKey(MediaFormat.KEY_CHANNEL_COUNT)) inFmt.getInteger(MediaFormat.KEY_CHANNEL_COUNT) else 1
            var resampler = Resampler16k(rate)
            var encoding = AudioFormat.ENCODING_PCM_16BIT // most decoders; an imported WAV or FLAC can come out finer
            val info = MediaCodec.BufferInfo()
            var inDone = false
            BufferedOutputStream(FileOutputStream(out)).use { w ->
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
                                if (total > 0) progress((ex.sampleTime * 100 / total).toInt().coerceIn(0, 99))
                                ex.advance()
                            }
                        }
                    }
                    val o = c.dequeueOutputBuffer(info, TIMEOUT_US)
                    if (o == MediaCodec.INFO_OUTPUT_FORMAT_CHANGED) {
                        val f = c.outputFormat
                        rate = f.getInteger(MediaFormat.KEY_SAMPLE_RATE)
                        channels = f.getInteger(MediaFormat.KEY_CHANNEL_COUNT)
                        resampler = Resampler16k(rate)
                        if (f.containsKey(MediaFormat.KEY_PCM_ENCODING)) encoding = f.getInteger(MediaFormat.KEY_PCM_ENCODING)
                    } else if (o >= 0) {
                        val b = c.getOutputBuffer(o)!!.order(ByteOrder.LITTLE_ENDIAN)
                        val frames = info.size / sampleBytes(encoding) / channels
                        val mono = ShortArray(frames)
                        for (k in 0 until frames) {
                            var sum = 0
                            for (ch in 0 until channels) sum += sampleAt(b, info.offset, k * channels + ch, encoding)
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
            out.delete(); throw e
        } catch (e: Exception) {
            out.delete(); throw IOException("the recording couldn't be read: ${e.message}", e)
        } finally {
            codec?.let { runCatching { it.stop() }; it.release() }
            ex.release()
        }
    }

    private fun sampleBytes(encoding: Int) = when (encoding) {
        AudioFormat.ENCODING_PCM_8BIT -> 1
        PCM_24 -> 3
        AudioFormat.ENCODING_PCM_FLOAT, PCM_32 -> 4
        else -> 2
    }

    /** Sample [i] of the sound in [b] (little-endian, from [at]) as a 16-bit value, whatever [encoding] it is in. */
    internal fun sampleAt(b: ByteBuffer, at: Int, i: Int, encoding: Int): Int = when (encoding) {
        AudioFormat.ENCODING_PCM_8BIT -> ((b.get(at + i).toInt() and 0xff) - 128) shl 8
        PCM_24 -> b.getShort(at + i * 3 + 1).toInt() // the top two of its three bytes
        PCM_32 -> b.getInt(at + i * 4) shr 16
        AudioFormat.ENCODING_PCM_FLOAT -> (b.getFloat(at + i * 4) * 32767f).toInt().coerceIn(-32768, 32767)
        else -> b.getShort(at + i * 2).toInt()
    }

    private fun readFully(input: BufferedInputStream, b: ByteArray, want: Int): Int {
        var got = 0
        while (got < want) {
            val r = input.read(b, got, want - got)
            if (r < 0) break
            got += r
        }
        return got
    }
}
