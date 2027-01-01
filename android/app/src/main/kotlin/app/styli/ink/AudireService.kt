package app.styli.ink

import android.Manifest
import android.annotation.SuppressLint
import android.app.Notification
import android.app.NotificationChannel
import android.app.NotificationManager
import android.app.PendingIntent
import android.app.Service
import android.content.Context
import android.content.Intent
import android.content.pm.PackageManager
import android.content.pm.ServiceInfo
import android.media.AudioFormat
import android.media.AudioRecord
import android.media.MediaRecorder
import android.os.Build
import android.os.Handler
import android.os.IBinder
import android.os.Looper
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableFloatStateOf
import androidx.compose.runtime.mutableIntStateOf
import androidx.compose.runtime.mutableLongStateOf
import androidx.compose.runtime.mutableStateListOf
import androidx.compose.runtime.mutableStateMapOf
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.setValue
import java.io.BufferedOutputStream
import java.io.File
import java.io.FileOutputStream
import java.util.concurrent.Executors
import java.util.concurrent.atomic.AtomicBoolean

/** Where Audire stands on this device, for the screens: the recording in progress, and the recordings being saved and transcribed. */
object AudireLive {
    /** The note being recorded into: null when not recording, "" while its note is still being made. */
    var note by mutableStateOf<String?>(null)
    /** Whether that note was made for the recording: only then does Discard take the note away too. */
    var madeNote by mutableStateOf(false)
    /** Makes the note of the recording in hand. */
    @Volatile var making: Thread? = null
    /** True from the moment Record is tapped until the service is really recording: the pill shows a skeleton meanwhile. */
    var starting by mutableStateOf(false)
    var elapsedMs by mutableLongStateOf(0L)
    var level by mutableFloatStateOf(0f)
    var paused by mutableStateOf(false)
    /** The recording shown full screen (RecordingFullView) rather than as the bar. */
    var expanded by mutableStateOf(false)
    /**
     * Live transcription while recording, all of it so far (up to 20,000 characters): a guide for the recording bar and its
     * full-screen view ("" until heard). The transcript kept is made from the whole recording at Stop.
     */
    var liveText by mutableStateOf("")
    /** What went wrong last, in words, until shown. */
    var problem by mutableStateOf<String?>(null)
    /** Notes being saved or transcribed here, with how far: "Saving", "Transcribing 40%"... */
    val working = mutableStateMapOf<String, String>()
    /** Bumped when a recording was saved or transcribed, so the lists read again. */
    var changes by mutableIntStateOf(0)
    /** Notes whose recording has stopped and is being saved: the list shows a skeleton row for each until the note is in it. */
    val finishing = mutableStateListOf<String>()

    private val main = Handler(Looper.getMainLooper())
    internal fun onMain(f: () -> Unit) { if (Looper.myLooper() == Looper.getMainLooper()) f() else main.post(f) }
}

/**
 * Records with the screen off, then saves and transcribes, as a foreground service: of the microphone type while
 * recording (Android 14 asks for the type), and of the data sync type while saving and transcribing. A recording goes to
 * raw audio in the app's own storage first (filesDir/audire/<time>/), one folder per recording. The microphone waits for
 * nothing else: the note is made while it already records. The folder is removed
 * only once the Opus file is in the note and the transcript is saved, so a recording cut off by a crash or a kill is
 * finished the next time the app opens ([leftovers]), never lost.
 */
class AudireService : Service() {
    private val worker = Executors.newSingleThreadExecutor() // saving and transcribing, one recording at a time
    private var capture: Thread? = null
    private var live: Thread? = null // live transcription while recording
    private val tail = AudioTail(LIVE_WINDOW_BYTES)
    private val stopCapture = AtomicBoolean(false)
    private val startingCapture = AtomicBoolean(false) // a start is on its way, off the main thread: no second one, and Stop lets go of it
    private val pausedFlag = AtomicBoolean(false)
    private val unheard = java.util.concurrent.atomic.AtomicLong(0) // bytes recorded since the live text last kept a piece for good
    private var currentDir: File? = null // the folder being recorded into
    private var pending = 0 // jobs queued or running on [worker]; touched on the main thread only
    private var autoCreatedNote: String? = null // the note made for this recording at the start, to trash if it is attached elsewhere

    override fun onBind(intent: Intent?): IBinder? = null

    override fun onStartCommand(intent: Intent?, flags: Int, startId: Int): Int {
        // Started with startForegroundService (record, save, transcribe): Android wants startForeground at once, whatever follows.
        if (intent?.action in FOREGROUND_ACTIONS && capture == null) foreground(recording = false)
        when (intent?.action) {
            START -> startRecording(Session("", intent.getStringExtra(FOLDER).orEmpty(), intent.getStringExtra(KIND).orEmpty()), intent.getStringExtra(FIND))
            ATTACH -> intent.getStringExtra(NOTE)?.let { attachRecording(it) }
            PAUSE -> { pausedFlag.set(true); AudireLive.paused = true; notifyNow() }
            RESUME -> { pausedFlag.set(false); AudireLive.paused = false; notifyNow() }
            STOP -> stopRecording()
            DISCARD -> discardRecording()
            FINISH -> intent.getStringExtra(DIR)?.let { d -> if (File(d) != currentDir) queue { finish(File(d)) } }
            AGAIN -> {
                val note = intent.getStringExtra(NOTE); val audio = intent.getStringExtra(AUDIO)
                if (note != null && audio != null) queue { transcribeAgain(note, audio) }
            }
            INGEST_WATCH -> intent.getStringExtra(WATCH_FILE)?.let { path -> queue { ingestWatch(File(path)) } }
            IMPORT -> intent.getStringExtra(WATCH_FILE)?.let { path ->
                val folder = intent.getStringExtra(FOLDER)
                if (path !in AudireLive.finishing) AudireLive.finishing.add(path) // its skeleton row, until its note is made
                queue { try { ingestImport(File(path), folder) } finally { AudireLive.onMain { AudireLive.finishing.remove(path) } } }
            }
        }
        // A start on its way counts as busy: the capture isn't made yet, and the service has to stay for it.
        if (capture == null && pending == 0 && !startingCapture.get()) stopSelf()
        return START_NOT_STICKY
    }

    override fun onDestroy() {
        startingCapture.set(false) // a start still on its way lets go of the microphone rather than opening it after this
        stopCapture.set(true)
        capture?.join(2000)
        live?.interrupt()
        worker.shutdownNow()
        super.onDestroy()
    }

    // ---- Recording ----

    @SuppressLint("MissingPermission") // checked just before
    private fun startRecording(session: Session, find: String?) {
        if (capture != null) return
        if (checkSelfPermission(Manifest.permission.RECORD_AUDIO) != PackageManager.PERMISSION_GRANTED) {
            AudireLive.problem = "Styli needs the microphone to record. Allow it in the system's settings for Styli."
            AudireLive.starting = false
            return
        }
        if (!startingCapture.compareAndSet(false, true)) return // a start is already on its way
        // The notification at once, on the main thread: opening the microphone can take a while, and the person is waiting on
        // a recording bar that must not hold up the screen. All the rest of the start happens on audire-start.
        foreground(recording = true)
        Thread({ startCapture(session, find) }, "audire-start").apply { isDaemon = true }.start()
    }

    /**
     * Makes the recording's folder, opens the microphone and starts reading it. Runs on audire-start: mkdirs, the write and
     * the AudioRecord constructor are slow on some devices.
     */
    private fun startCapture(session: Session, find: String?) {
        val dir = File(root(this), System.currentTimeMillis().toString()).apply { mkdirs() }
        val min = AudioRecord.getMinBufferSize(RATE, AudioFormat.CHANNEL_IN_MONO, AudioFormat.ENCODING_PCM_16BIT)
        val rec = try {
            session.write(dir) // no note yet: a recording cut off now still gets one, from [finish]
            AudioRecord(MediaRecorder.AudioSource.MIC, RATE, AudioFormat.CHANNEL_IN_MONO, AudioFormat.ENCODING_PCM_16BIT, maxOf(min, RATE))
        } catch (e: Exception) { null }
        if (rec == null || rec.state != AudioRecord.STATE_INITIALIZED) {
            rec?.release()
            dir.deleteRecursively()
            startingCapture.set(false)
            AudireLive.onMain {
                AudireLive.problem = "The microphone couldn't be opened. Another app may be using it."
                AudireLive.starting = false
                stopForeground(STOP_FOREGROUND_REMOVE)
            }
            return
        }
        // On the main thread, where the service's own state is touched. A Stop or Discard that came while starting has
        // cleared startingCapture: the microphone is let go without a recording.
        AudireLive.onMain {
            if (!startingCapture.get()) {
                runCatching { rec.release() }
                dir.deleteRecursively()
                AudireLive.starting = false
                stopForeground(STOP_FOREGROUND_REMOVE)
                return@onMain
            }
            startingCapture.set(false)
            stopCapture.set(false)
            pausedFlag.set(false)
            unheard.set(0)
            AudireLive.starting = false
            GettingStarted.complete(this, StartBranch.RECORD)
            AudireLive.note = ""; AudireLive.elapsedMs = 0; AudireLive.paused = false; AudireLive.level = 0f; AudireLive.liveText = ""
            AudireLive.madeNote = find == null
            autoCreatedNote = null
            currentDir = dir
            AudireLive.making = Thread({ makeNote(dir, find) }, "audire-note").also { it.start() }
            tail.clear()
            capture = Thread({ captureLoop(rec, dir) }, "audire-capture").also { it.start() }
            live = Thread(::liveLoop, "audire-live").also { it.priority = Thread.MIN_PRIORITY; it.start() }
        }
    }

    /**
     * Finds the note at [find] (a path in the notes folder), or makes one, for the recording in [dir], which already runs. If
     * it can't be done now, [finish] makes one.
     */
    private fun makeNote(dir: File, find: String?) {
        val sync = SyncCore.current ?: return
        val session = Session.read(dir) ?: return
        val found = find?.let { runCatching { sync.noteId(it) }.getOrDefault("") }.orEmpty()
        val made = found.isEmpty()
        val id = found.ifEmpty { runCatching { sync.newRecording(session.kind, session.folder) }.getOrDefault("") }.ifEmpty { return }
        val ours = Session.give(dir, id)
        AudireLive.onMain {
            if (find != null && made && dir == currentDir) AudireLive.problem = "That note isn't ready to record into yet, so this recording gets a note of its own."
            when {
                ours -> if (dir == currentDir) { AudireLive.note = id; AudireLive.madeNote = made; autoCreatedNote = if (made) id else null }
                made -> queue { SyncCore.current?.deleteRecordingNote(id) } // attached to another note, or thrown away, meanwhile
            }
        }
    }

    private fun captureLoop(rec: AudioRecord, dir: File) {
        val raw = File(dir, RAW)
        val buf = ByteArray(RATE / 5) // a tenth of a second
        var written = 0L
        var lastFlush = System.currentTimeMillis()
        try {
            rec.startRecording()
            BufferedOutputStream(FileOutputStream(raw, true)).use { out ->
                while (!stopCapture.get()) {
                    val n = rec.read(buf, 0, buf.size)
                    if (n <= 0) { if (n < 0) break else continue }
                    if (pausedFlag.get()) { AudireLive.onMain { AudireLive.level = 0f }; continue }
                    out.write(buf, 0, n)
                    tail.add(buf, n)
                    unheard.addAndGet(n.toLong())
                    written += n
                    val lvl = Audire.level(buf, n)
                    val ms = Audire.rawMs(written)
                    AudireLive.onMain { AudireLive.level = lvl; AudireLive.elapsedMs = ms }
                    val now = System.currentTimeMillis()
                    if (now - lastFlush > 1000) { out.flush(); lastFlush = now } // at most a second lost to a crash
                }
            }
        } catch (e: Exception) {
            AudireLive.onMain { AudireLive.problem = "Recording stopped: ${e.message}" }
        } finally {
            runCatching { rec.stop() }
            rec.release()
        }
    }

    /**
     * Transcribes what was recorded since the last piece kept, again and again while recording, with the smallest speech
     * model here, for the recording bar and its full-screen view. Every [LIVE_KEEP_BYTES] the piece is kept for good and
     * the next starts, so the text grows into the whole recording (each piece is heard once, never twice). Only a guide:
     * the transcript kept is made from the whole recording at Stop.
     */
    private fun liveLoop() {
        var kept = "" // the pieces kept for good, in order
        try {
            val me = Thread.currentThread() // stopped by interrupting it, so a quick new recording doesn't keep this one going
            while (!stopCapture.get() && !me.isInterrupted) {
                Thread.sleep(LIVE_EVERY_MS)
                if (stopCapture.get()) break
                if (pausedFlag.get()) continue
                val model = runCatching { SyncCore.current?.speech()?.liveModel }.getOrNull().orEmpty()
                if (model.isEmpty()) continue // a model may be downloaded while recording
                val since = unheard.get() // read before the copy: what comes after it is newer, and stays for the next piece
                val take = (minOf(since, LIVE_WINDOW_BYTES.toLong()).toInt()) and 1.inv() // whole 16-bit samples
                if (take < Audire.MIN_RAW_BYTES) continue
                val all = tail.snapshot()
                val pcm = if (all.size > take) all.copyOfRange(all.size - take, all.size) else all
                val heard = runCatching { Whisper.live(model, pcm) }.getOrNull()?.let(Audire::said) ?: continue
                val keep = since >= LIVE_KEEP_BYTES
                // shortcut: a device too slow to keep up loses what is older than the window, when that shows, hear in larger steps
                if (keep) { kept = "$kept $heard".trim(); unheard.addAndGet(-since) }
                val text = Audire.lastWords(if (keep) kept else "$kept $heard".trim(), 20000)
                if (!stopCapture.get() && !me.isInterrupted) AudireLive.onMain { AudireLive.liveText = text }
            }
        } catch (_: InterruptedException) {
        } finally {
            Whisper.liveDone()
        }
    }

    private fun stopRecording() {
        // Stopped before it began: the start on its way lets go of the microphone, and the skeleton goes too.
        val making = AudireLive.making
        val (note, dir) = halt() ?: run { startingCapture.set(false); AudireLive.starting = false; return }
        if (note != null && dir != null) {
            val row = note.ifEmpty { dir.path } // its skeleton row, until the note is known
            AudireLive.finishing.add(0, row)
            queue {
                making?.join()
                val id = Session.read(dir)?.note.orEmpty().ifEmpty { row }
                if (id != row) AudireLive.onMain { AudireLive.finishing.remove(row); AudireLive.finishing.add(0, id) }
                try { finish(dir) } finally { AudireLive.onMain { AudireLive.finishing.remove(id) } }
            }
        } else stopForeground(STOP_FOREGROUND_REMOVE)
    }

    /**
     * Stops recording and throws it away, once the person has said so: the sound, never put in the note, is deleted, and the
     * note made for it at the start goes to the trash everywhere (as Delete everywhere), where it can be brought back. One
     * still being made goes too, once it is ([makeNote]). A note that was there before the recording stays.
     */
    private fun discardRecording() {
        val note = autoCreatedNote
        val (_, dir) = halt() ?: run { startingCapture.set(false); AudireLive.starting = false; return } // thrown away before it began
        dir?.let(Session::drop) // only this recording's own folder; [leftovers] would otherwise save it
        if (note != null) queue { SyncCore.current?.deleteRecordingNote(note) } else stopForeground(STOP_FOREGROUND_REMOVE)
    }

    /** Lets go of the microphone; the note and folder it was recording into, or null when not recording. */
    private fun halt(): Pair<String?, File?>? {
        val t = capture ?: return null
        stopCapture.set(true)
        t.join(3000)
        capture = null
        live?.interrupt(); live = null // it lets go of its model once the transcription in hand ends
        val note = AudireLive.note
        AudireLive.note = null; AudireLive.making = null; AudireLive.level = 0f; AudireLive.paused = false; AudireLive.liveText = ""; AudireLive.expanded = false
        autoCreatedNote = null // Stop and Discard both come through here: nothing is left to attach afterwards
        val dir = currentDir
        currentDir = null
        return note to dir
    }

    /**
     * Points the recording in progress at [noteId], on the person's ask: the same sound and transcript go on into that note
     * at Stop. The note made for this recording at the start, if it was recording into that one, goes to the trash everywhere.
     */
    private fun attachRecording(noteId: String) {
        val dir = currentDir ?: return
        val previous = AudireLive.note ?: return
        if (noteId.isBlank() || noteId == previous) return
        if (runCatching { Session(noteId).write(dir) }.isFailure) {
            AudireLive.problem = "The recording could not be attached to that note."
            return
        }
        AudireLive.note = noteId; AudireLive.madeNote = false
        if (autoCreatedNote == previous) {
            autoCreatedNote = null
            queue { SyncCore.current?.deleteRecordingNote(previous) }
        }
    }

    // ---- Saving and transcribing ----

    private fun queue(job: () -> Unit) {
        pending++
        foreground(recording = capture != null)
        worker.execute {
            try { job() } catch (e: Exception) { AudireLive.onMain { AudireLive.problem = e.message ?: "Something went wrong with the recording" } }
            AudireLive.onMain {
                pending--
                AudireLive.changes++
                if (pending == 0 && capture == null) { stopForeground(STOP_FOREGROUND_REMOVE); stopSelf() }
            }
        }
    }

    private fun working(note: String, what: String?) = AudireLive.onMain { if (what == null) AudireLive.working.remove(note) else AudireLive.working[note] = what }

    /** Saves the recording in [dir] into its note and transcribes it, then removes [dir]. Runs on [worker]. */
    private fun finish(dir: File) {
        val sync = SyncCore.current ?: return // the app isn't open: the folder waits for the next start
        val session = Session.read(dir) ?: return
        var note = session.note
        val raw = File(dir, RAW)
        if (!raw.isFile || raw.length() < Audire.MIN_RAW_BYTES) { dir.deleteRecursively(); return } // nothing was said
        val added = File(dir, ADDED)
        var audio: String
        if (added.isFile) {
            val lines = added.readLines()
            note = lines.getOrNull(0) ?: note
            audio = lines.getOrNull(1) ?: return
        } else {
            if (note.isEmpty()) { // its note couldn't be made while it was recorded
                note = sync.newRecording(session.kind, session.folder)
                session.copy(note = note).write(dir)
            }
            working(note, "Saving")
            val opus = File(dir, OPUS)
            AudireAudio.encode(raw, opus)
            audio = try {
                sync.addRecording(note, opus)
            } catch (e: Exception) {
                // The note was deleted or became a notebook meanwhile: a new note in the Audire folder, so the recording is kept.
                note = sync.newRecording(session.kind, session.folder)
                sync.addRecording(note, opus)
            }
            added.writeText("$note\n$audio\n")
            opus.delete()
            AudireLive.onMain { AudireLive.changes++ } // in the note now: the list reads it, and its row keeps the skeleton while it is transcribed
        }
        try {
            val model = sync.speech().model
            if (model.isEmpty()) { dir.deleteRecursively(); return } // transcribed once a speech model is here (Transcribe)
            working(note, "Transcribing")
            val cues = Whisper.transcribe(model, raw.path) { p -> working(note, "Transcribing $p%") }
            if (sync.voiceModelHere()) working(note, "Telling speakers apart")
            sync.putTranscript(note, audio, cues, raw.path)
            dir.deleteRecursively()
        } finally {
            working(note, null)
        }
    }

    /** Decodes a Wear OS recording into raw 16 kHz PCM, creates a recording note, and runs [finish]. Runs on [worker]. */
    private fun ingestWatch(file: File) {
        if (!file.isFile || file.length() <= 0L) return
        val sync = SyncCore.current ?: return
        val dir = File(root(this), System.currentTimeMillis().toString()).apply { mkdirs() }
        val raw = File(dir, RAW)
        try {
            WatchReceiverService.decodeToRaw(file, raw)
            Session(sync.newRecording()).write(dir)
            file.delete()
            finish(dir)
        } catch (e: Exception) {
            if (!File(dir, SESSION).isFile) dir.deleteRecursively()
            throw e
        }
    }

    /**
     * Makes a recording of an imported audio file (a copy, in a folder of its own): its note is named after the file, and
     * goes into [folder] inside Audire when one was open. A copy that can't be read is let go of; the person has the original.
     */
    private fun ingestImport(file: File, folder: String?) {
        if (!file.isFile) return
        val sync = SyncCore.current ?: return // the app isn't open: the copy waits for the next start
        val dir = File(root(this), System.currentTimeMillis().toString()).apply { mkdirs() }
        val raw = File(dir, RAW)
        try {
            AudireAudio.decode(file, raw)
            if (raw.length() < Audire.MIN_RAW_BYTES) throw java.io.IOException("there is no sound in it")
        } catch (e: Exception) {
            dir.deleteRecursively()
            file.parentFile?.deleteRecursively()
            throw java.io.IOException("“${file.name}” couldn't be imported: ${e.message}", e)
        }
        try {
            val note = sync.newRecording(folder = folder.orEmpty())
            // Named before its sound goes in, which takes the note's name; a name that can't be used keeps the date.
            val name = file.nameWithoutExtension
            (1..19).firstOrNull { n -> runCatching { sync.renameNote(note, if (n == 1) name else "$name $n") }.isSuccess }
            Session(note).write(dir)
        } catch (e: Exception) {
            dir.deleteRecursively() // the copy stays, and is tried again at the next start
            throw e
        }
        file.parentFile?.deleteRecursively()
        finish(dir)
    }

    /** Transcribes a recording already in a note (made elsewhere, or before a speech model was here). Runs on [worker]. */
    private fun transcribeAgain(note: String, audio: String) {
        val sync = SyncCore.current ?: return
        val model = sync.speech().model
        if (model.isEmpty()) throw java.io.IOException("Download a speech model in Audire's settings first")
        val tmp = File(cacheDir, "audire-again.raw")
        try {
            working(note, "Reading the recording")
            AudireAudio.decode(sync.recordingFile(note, audio), tmp) { p -> working(note, "Reading the recording $p%") }
            working(note, "Transcribing")
            val cues = Whisper.transcribe(model, tmp.path) { p -> working(note, "Transcribing $p%") }
            if (sync.voiceModelHere()) working(note, "Telling speakers apart")
            sync.putTranscript(note, audio, cues, tmp.path)
        } finally {
            tmp.delete()
            working(note, null)
        }
    }

    // ---- The notification a foreground service must show ----

    private fun notification(recording: Boolean): Notification {
        val nm = getSystemService(NotificationManager::class.java)
        if (nm.getNotificationChannel(CHANNEL) == null) nm.createNotificationChannel(NotificationChannel(CHANNEL, "Audire", NotificationManager.IMPORTANCE_LOW))
        val open = PendingIntent.getActivity(this, 0, Intent(this, MainActivity::class.java).addFlags(Intent.FLAG_ACTIVITY_SINGLE_TOP), PendingIntent.FLAG_IMMUTABLE)
        val b = Notification.Builder(this, CHANNEL).setSmallIcon(android.R.drawable.ic_btn_speak_now).setContentIntent(open).setOngoing(true)
        return if (recording) {
            val stop = PendingIntent.getService(this, 1, Intent(this, AudireService::class.java).setAction(STOP), PendingIntent.FLAG_IMMUTABLE)
            b.setContentTitle(if (AudireLive.paused) "Recording paused" else "Recording").setContentText("Styli is recording with the microphone")
                .addAction(Notification.Action.Builder(null as android.graphics.drawable.Icon?, "Stop", stop).build()).build()
        } else b.setContentTitle("Saving a recording").setContentText("Styli is saving and transcribing on this device").build()
    }

    private fun foreground(recording: Boolean) {
        val type = if (recording) ServiceInfo.FOREGROUND_SERVICE_TYPE_MICROPHONE else ServiceInfo.FOREGROUND_SERVICE_TYPE_DATA_SYNC
        startForeground(NOTIFICATION, notification(recording), type)
    }

    private fun notifyNow() { if (capture != null) getSystemService(NotificationManager::class.java).notify(NOTIFICATION, notification(true)) }

    companion object {
        private const val RATE = 16000
        private const val LIVE_EVERY_MS = 3000L
        private const val LIVE_WINDOW_BYTES = RATE * 2 * 8 // the last eight seconds
        private const val LIVE_KEEP_BYTES = RATE * 2 * 6 // a live piece is kept for good at six seconds, inside the window
        private const val START = "app.styli.audire.START"; private const val PAUSE = "app.styli.audire.PAUSE"; private const val RESUME = "app.styli.audire.RESUME"
        private const val STOP = "app.styli.audire.STOP"; private const val DISCARD = "app.styli.audire.DISCARD"; private const val FINISH = "app.styli.audire.FINISH"; private const val AGAIN = "app.styli.audire.AGAIN"
        private const val ATTACH = "app.styli.audire.ATTACH"; private const val INGEST_WATCH = "app.styli.audire.INGEST_WATCH"; private const val IMPORT = "app.styli.audire.IMPORT"
        private const val NOTE = "note"; private const val FIND = "find"; private const val KIND = "kind"; private const val AUDIO = "audio"; private const val DIR = "dir"; private const val WATCH_FILE = "watch_file"; private const val FOLDER = "folder"
        private const val COPYING = ".copying"
        internal const val SESSION = "note.txt"; private const val RAW = "mic.raw"; private const val OPUS = "audio.opus"; private const val ADDED = "added.txt"
        private const val CHANNEL = "audire"; private const val NOTIFICATION = 3141

        private fun root(c: Context) = File(c.filesDir, "audire").apply { mkdirs() }
        private val FOREGROUND_ACTIONS = setOf(START, FINISH, AGAIN, INGEST_WATCH, IMPORT)
        private fun send(c: Context, i: Intent) {
            i.setClass(c, AudireService::class.java)
            // Pause and Stop reach a service already in front (they come from the app or its notification while recording).
            if (i.action in FOREGROUND_ACTIONS) c.startForegroundService(i) else c.startService(i)
        }

        /**
         * Starts recording into the note at [find] (its path in the notes folder), or a new one in [folder] ("Audire/Work"; ""
         * is Audire) to be written up as [kind]. The app must be in front, with the microphone allowed.
         */
        fun start(c: Context, find: String? = null, kind: String = "", folder: String = "") = send(c, Intent(START).putExtra(FIND, find).putExtra(KIND, kind).putExtra(FOLDER, folder))
        /** Points the recording in progress at another note, without stopping it. */
        fun attach(c: Context, note: String) = send(c, Intent(ATTACH).putExtra(NOTE, note))
        fun pause(c: Context, paused: Boolean) = send(c, Intent(if (paused) PAUSE else RESUME))
        fun stop(c: Context) = send(c, Intent(STOP))
        fun discard(c: Context) = send(c, Intent(DISCARD))
        /** Transcribes a recording already in a note on this device. */
        fun transcribeAgain(c: Context, note: String, audio: String) = send(c, Intent(AGAIN).putExtra(NOTE, note).putExtra(AUDIO, audio))
        /** Ingests a recording transferred from Wear OS into a new Audire note and transcribes it. */
        fun ingestWatchFile(c: Context, path: String) = send(c, Intent(INGEST_WATCH).putExtra(WATCH_FILE, path))

        /** Where the files being imported are copied first, each in a folder of its own. */
        private fun imports(c: Context) = File(root(c), "imports").apply { mkdirs() }

        /** Import audio files: copies each picked file into the app (it is only read), then makes a recording of it. Not on the UI thread. */
        fun importFiles(c: Context, uris: List<android.net.Uri>, folder: String?) {
            for (uri in uris) {
                val name = displayName(c, uri).orEmpty().replace('/', ' ').ifBlank { "Audio" }
                val dir = File(imports(c), java.util.UUID.randomUUID().toString()).apply { mkdirs() }
                val part = File(dir, COPYING) // renamed once it is whole, so half a file is never taken for a recording
                val copy = File(dir, name)
                try {
                    (c.contentResolver.openInputStream(uri) ?: throw java.io.IOException("it couldn't be opened")).use { i -> part.outputStream().use { i.copyTo(it) } }
                    if (!part.renameTo(copy)) throw java.io.IOException("it couldn't be copied")
                    AudireLive.onMain { send(c, Intent(IMPORT).putExtra(WATCH_FILE, copy.path).putExtra(FOLDER, folder)) }
                } catch (e: Exception) {
                    dir.deleteRecursively()
                    AudireLive.onMain { AudireLive.problem = "“$name” couldn't be imported: ${e.message}" }
                }
            }
        }

        /** Finishes recordings an earlier run left (cut off by a crash, or saved while the app was closed). Call once the core is open. */
        fun leftovers(c: Context) {
            WatchReceiverService.drainInbox(c)
            for (d in imports(c).listFiles().orEmpty()) {
                val f = d.listFiles()?.firstOrNull() ?: continue
                if (f.name == COPYING) { if (System.currentTimeMillis() - f.lastModified() > 86_400_000L) d.deleteRecursively(); continue } // cut off, or still coming in
                if (f.path !in AudireLive.finishing) send(c, Intent(IMPORT).putExtra(WATCH_FILE, f.path))
            }
            if (AudireLive.note != null) return
            // Only the folders named by their time are recordings: the watch's inbox and the imports wait beside them.
            val dirs = root(c).listFiles()?.filter { it.isDirectory && it.name.toLongOrNull() != null }?.sortedBy { it.name }.orEmpty()
            for (d in dirs) {
                if (!File(d, SESSION).isFile) { d.deleteRecursively(); continue }
                send(c, Intent(FINISH).putExtra(DIR, d.path))
            }
        }
    }
}

/**
 * What is written beside a recording (note.txt): the note it goes in, "" until that is found or made, and for a new one the
 * folder it goes in and what to write it up as. The service, its worker and the thread that makes the note all touch it.
 */
internal data class Session(val note: String, val folder: String = "", val kind: String = "") {
    fun write(dir: File) = synchronized(Session) {
        val tmp = File(dir, "${AudireService.SESSION}.tmp")
        tmp.writeText("$note\n$folder\n$kind")
        if (!tmp.renameTo(File(dir, AudireService.SESSION))) { tmp.delete(); throw java.io.IOException("the recording's note could not be written down") }
    }

    companion object {
        fun read(dir: File): Session? = synchronized(this) {
            val l = File(dir, AudireService.SESSION).takeIf { it.isFile }?.readText()?.split('\n')?.map { it.trim() } ?: return null
            Session(l[0], l.getOrElse(1) { "" }, l.getOrElse(2) { "" })
        }

        /** Gives the recording in [dir] the note [id], unless it has one or was thrown away meanwhile: then false. */
        fun give(dir: File, id: String): Boolean = synchronized(this) {
            val s = read(dir)?.takeIf { it.note.isEmpty() } ?: return false
            runCatching { s.copy(note = id).write(dir) }.isSuccess
        }

        /** Throws the recording in [dir] away. */
        fun drop(dir: File) { synchronized(this) { dir.deleteRecursively() } }
    }
}
