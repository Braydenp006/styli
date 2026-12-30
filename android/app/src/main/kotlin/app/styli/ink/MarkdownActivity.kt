package app.styli.ink

import android.annotation.SuppressLint
import android.content.Context
import android.content.Intent
import android.graphics.Color
import android.media.MediaPlayer
import android.os.Bundle
import android.view.Gravity
import android.view.ViewGroup
import android.webkit.JavascriptInterface
import android.webkit.WebResourceRequest
import android.webkit.WebResourceResponse
import android.webkit.WebView
import android.webkit.WebViewClient
import android.widget.FrameLayout
import android.widget.Toast
import androidx.activity.ComponentActivity
import androidx.activity.OnBackPressedCallback
import androidx.compose.foundation.clickable
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.layout.widthIn
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.semantics.contentDescription
import androidx.compose.ui.semantics.semantics
import androidx.compose.ui.unit.dp
import androidx.core.view.ViewCompat
import androidx.core.view.WindowInsetsCompat
import androidx.webkit.WebViewAssetLoader
import org.json.JSONObject
import java.io.File

/**
 * A Markdown file open in the editor: the web UI's own editor page (format bar, Document and Markdown views, vim keys and
 * the rest of its settings), shown in a WebView that loads from the app's files and cannot reach the network. The page
 * can read and write only the one file it was opened on, through [Bridge] and [MarkdownDoc], which never overwrites text
 * it has not seen. The page's own back button, and the system's, save first and then close. While a note is open a
 * recording can be attached to it from the page, without stopping it.
 */
class MarkdownActivity : ComponentActivity() {
    private var web: WebView? = null
    private var ready = false
    @Volatile private var noteId: String? = null // this note's id here, once the core has answered
    private var resumed = false
    private var pushed = "" // the recording state last sent to the page
    // A time tapped in the note plays its recording here, from that moment, in a small bar at the bottom.
    private var player by mutableStateOf<Player?>(null)
    private var playerNote by mutableStateOf<String?>(null) // why the recording could not be played, in place of the bar
    private var playingAudio: String? = null
    private var renaming by mutableStateOf(false)
    private val tick = object : Runnable { // how often the page hears where the recording stands
        override fun run() {
            pushRecording()
            if (MiniTour.running == StartBranch.MARKDOWN) markSpots()
            web?.postDelayed(this, REC_EVERY_MS)
        }
    }

    /** The recording as the page reads it: whether one is on, where it goes, and whether it goes into this note. */
    private fun recordingState(): String {
        val id = noteId
        val live = AudireLive.note
        return try {
            JSONObject().put("on", live != null).put("starting", AudireLive.starting).put("paused", AudireLive.paused)
                .put("live", AudireLive.liveText)
                .put("attached", id != null && live == id)
                .put("canAttach", id != null && live != null && live != id)
                .toString()
        } catch (e: Exception) { "{}" }
    }

    /** Tells the page where the recording stands, when that changed (or when [force]): `window.styliRecording(...)`. */
    private fun pushRecording(force: Boolean = false) {
        if (!resumed) return
        val state = recordingState()
        if (!force && state == pushed) return
        pushed = state
        web?.evaluateJavascript("window.styliRecording && window.styliRecording($state)", null)
    }

    /** Where the page's own parts are (host.js), for the mini tour's spotlight, whose layer lies over the page. */
    private fun markSpots() {
        web?.evaluateJavascript("window.styliSpots ? window.styliSpots() : ''") { quoted ->
            val d = resources.displayMetrics.density
            runCatching {
                val o = JSONObject(org.json.JSONTokener(quoted).nextValue() as String)
                for (id in o.keys()) o.getJSONArray(id).let { r ->
                    fun px(i: Int) = r.getDouble(i).toFloat() * d
                    TourState.frames[id] = androidx.compose.ui.geometry.Rect(px(0), px(1), px(0) + px(2), px(1) + px(3))
                }
            } // the page is still loading: asked again in a moment
        }
    }

    private inner class Bridge(private val doc: MarkdownDoc, private val first: String) {
        @JavascriptInterface fun load(): String { ready = true; return first }
        @JavascriptInterface fun title(): String = doc.file.name.removeSuffix(".md").removeSuffix(".MD")
        @JavascriptInterface fun save(text: String, force: Boolean): String = try { doc.save(text, force).also { if (it == MarkdownDoc.OK) SyncCore.current?.rescan() } } catch (e: Exception) { e.message ?: "could not write the file" }
        @JavascriptInterface fun theirs(): String? = try { doc.theirs() } catch (e: Exception) { null }
        @JavascriptInterface fun useTheirs(): String? = try { doc.useTheirs() } catch (e: Exception) { null }
        /** The note's Markdown as safe HTML, from the Go core: the same renderer the atrium's web UI uses. Empty if it fails. */
        @JavascriptInterface fun render(text: String): String = try { app.styli.core.mobile.Mobile.renderMarkdown(text) } catch (e: Exception) { "<p>This note could not be shown: ${android.text.Html.escapeHtml(e.message ?: "error")}</p>" }
        @JavascriptInterface fun close() { runOnUiThread { finish() } }
        /** A tap on the note's name; the page has saved its text by now. */
        @JavascriptInterface fun rename() { runOnUiThread { renaming = true } }

        // ---- The recording, so the page can show it and put it in this note ----

        @JavascriptInterface fun recording(): String = recordingState()
        @JavascriptInterface fun recPause() { AudireService.pause(this@MarkdownActivity, !AudireLive.paused) }
        @JavascriptInterface fun playAt(audio: String, seconds: Double) {
            val ms = (seconds.coerceAtLeast(0.0) * 1000).toLong()
            runOnUiThread { playAt(audio, ms) }
        }
        @JavascriptInterface fun recStop() { AudireService.stop(this@MarkdownActivity) }
        @JavascriptInterface fun recAttach() {
            val id = noteId ?: return
            AudireService.attach(this@MarkdownActivity, id)
            runOnUiThread { pushRecording(true) }
        }
    }

    /** Plays [audio], this note's recording, from [ms]. The same recording only moves; another one is opened in its place. */
    private fun playAt(audio: String, ms: Long) {
        val p = player
        if (p != null && playingAudio == audio) { p.seek(ms, play = true); return }
        Thread {
            val made = runCatching {
                val id = noteId ?: throw IllegalStateException("This note's recordings aren't on this device yet.")
                val sync = SyncCore.current ?: throw IllegalStateException("Sync is still starting. Try again in a moment.")
                val mp = MediaPlayer().apply { setDataSource(sync.recordingFile(id, audio).path); prepare() }
                Player(mp, mp.duration.toLong().coerceAtLeast(0L))
            }
            runOnUiThread {
                val np = made.getOrNull()
                if (isDestroyed) { np?.mp?.release(); return@runOnUiThread }
                if (np == null) {
                    playerNote = made.exceptionOrNull()?.message?.replaceFirstChar { it.uppercase() } ?: "This recording can't be played here."
                    return@runOnUiThread
                }
                player?.mp?.release()
                np.mp.setOnCompletionListener { np.playing = false }
                player = np; playingAudio = audio; playerNote = null
                np.seek(ms, play = true)
            }
        }.start()
    }

    private fun closePlayer() { player?.mp?.release(); player = null; playingAudio = null; playerNote = null }

    /** The bar a tapped time opens: play and pause, where it is, and a close button. */
    @Composable
    private fun NotePlayer() {
        val p = player
        val note = playerNote
        if (p == null && note == null) return
        val sty = LocalSty.current
        LaunchedEffect(p, p?.playing) { while (p != null && p.playing) { p.positionMs = p.mp.currentPosition.toLong(); kotlinx.coroutines.delay(200) } }
        Box(Modifier.fillMaxWidth().padding(StySize.space3), contentAlignment = Alignment.BottomCenter) {
            Row(
                Modifier.widthIn(max = 640.dp).fillMaxWidth().styGlass(StyShapes.Xl, tinted = true).clip(StyShapes.Xl)
                    .padding(start = StySize.space3, end = StySize.space2, top = StySize.space2, bottom = StySize.space2),
                verticalAlignment = Alignment.CenterVertically,
            ) {
                Box(Modifier.weight(1f)) {
                    if (p != null) PlayerBar(p) else Text(note ?: "", color = sty.inkMuted)
                }
                Box(
                    Modifier.size(44.dp).clip(StyShapes.Md).clickable(role = androidx.compose.ui.semantics.Role.Button) { closePlayer() }
                        .semantics { contentDescription = "Close the player" },
                    contentAlignment = Alignment.Center,
                ) { SvgIcon(Icons24.CLOSE, sty.inkMuted) }
            }
        }
    }

    @SuppressLint("SetJavaScriptEnabled")
    override fun onWindowFocusChanged(hasFocus: Boolean) {
        super.onWindowFocusChanged(hasFocus)
        if (hasFocus) hideSystemNav()
    }

    override fun onCreate(savedInstanceState: Bundle?) {
        super.onCreate(savedInstanceState)
        // The mini tour's practice note is outside the notes folder, and goes with the tour.
        val practice = intent.getBooleanExtra(PRACTICE, false)
        if (practice && MiniTour.running != StartBranch.MARKDOWN) { finish(); return }
        val root = if (practice) practiceDir(this) else Storage.saved(this) ?: Storage.default(this)
        val file = openable(intent.getStringExtra(PATH), root)
        if (file == null) { Toast.makeText(this, "That file cannot be opened here.", Toast.LENGTH_LONG).show(); finish(); return }
        val doc = MarkdownDoc(file)
        val first = try { doc.load() } catch (e: Exception) { Toast.makeText(this, e.message ?: "Could not open the file.", Toast.LENGTH_LONG).show(); finish(); return }

        // The note's id here, so a recording can be attached to it. Asking the core looks through all the notes.
        Thread {
            val rel = ConvertState.relPath(root, file)
            noteId = rel?.let { r -> runCatching { SyncCore.current?.idHere(r) }.getOrNull() }
            runOnUiThread { pushRecording(true) }
        }.start()

        val loader = WebViewAssetLoader.Builder().addPathHandler("/static/", WebViewAssetLoader.AssetsPathHandler(this)).build()
        val page = WebView(this).apply {
            layoutParams = ViewGroup.LayoutParams(ViewGroup.LayoutParams.MATCH_PARENT, ViewGroup.LayoutParams.MATCH_PARENT)
            setBackgroundColor(Color.TRANSPARENT)
            settings.javaScriptEnabled = true
            settings.allowFileAccess = false
            settings.allowContentAccess = false
            addJavascriptInterface(Bridge(doc, first), "Styli")
            webViewClient = object : WebViewClient() {
                // Anything that is not the app's own page gets an empty 404, never a trip to the network.
                override fun shouldInterceptRequest(view: WebView, request: WebResourceRequest): WebResourceResponse? =
                    loader.shouldInterceptRequest(request.url)
                        ?: WebResourceResponse("text/plain", "utf-8", 404, "Not Found", emptyMap(), java.io.ByteArrayInputStream(ByteArray(0)))
                // Only the app's own page loads here. A web link tapped in the Read view opens in the browser; anything else does nothing.
                override fun shouldOverrideUrlLoading(view: WebView, request: WebResourceRequest): Boolean {
                    if (request.url.host == WebViewAssetLoader.DEFAULT_DOMAIN) return false
                    if (request.hasGesture() && request.url.scheme in listOf("http", "https")) runCatching { startActivity(Intent(Intent.ACTION_VIEW, request.url)) }
                    return true
                }
            }
            loadUrl("https://${WebViewAssetLoader.DEFAULT_DOMAIN}/static/host/index.html")
        }
        web = page
        // The padding goes on a frame around the page (a WebView ignores its own), so it stays inside the system bars and above the keyboard.
        val frame = FrameLayout(this).apply { addView(page) }
        setContentView(frame)
        // The folder tab, as in the Tabularium, low on the left edge: it saves the note and goes back to the folders.
        val tab = androidx.compose.ui.platform.ComposeView(this).apply {
            layoutParams = FrameLayout.LayoutParams((50 * resources.displayMetrics.density).toInt(), (60 * resources.displayMetrics.density).toInt())
            setContent { StyliTheme { FolderTabButton { FolderAsk.open = true; if (ready) page.evaluateJavascript("window.styliLeave && window.styliLeave()", null) else finish() } } }
        }
        frame.addView(tab)
        frame.addView(androidx.compose.ui.platform.ComposeView(this).apply {
            layoutParams = FrameLayout.LayoutParams(ViewGroup.LayoutParams.MATCH_PARENT, ViewGroup.LayoutParams.WRAP_CONTENT, Gravity.BOTTOM)
            setContent { StyliTheme { NotePlayer() } }
        })
        // Renamed closed, as from the Tabularium, which does it and opens the note again (see [renameTo]).
        frame.addView(androidx.compose.ui.platform.ComposeView(this).apply {
            layoutParams = FrameLayout.LayoutParams(0, 0)
            setContent { StyliTheme {
                val was = file.name.dropLast(3)
                if (renaming) NameDialog("Rename note", was, { renaming = false }) { n -> renaming = false; if (n.trim() != was) { renameTo = n; finish() } }
            } }
        })
        frame.addOnLayoutChangeListener { v, _, _, _, _, _, _, _, _ ->
            tab.translationY = (v.height - v.paddingTop - v.paddingBottom) * 0.74f - tab.height / 2f // inside the frame's padding, as the child is
        }
        if (practice) frame.addView(androidx.compose.ui.platform.ComposeView(this).apply {
            layoutParams = ViewGroup.LayoutParams(ViewGroup.LayoutParams.MATCH_PARENT, ViewGroup.LayoutParams.MATCH_PARENT)
            setContent {
                StyliTheme { MiniTourOverlay { it == StartBranch.MARKDOWN } }
                LaunchedEffect(MiniTour.running) { if (MiniTour.running == null) finish() }
            }
        })
        hideSystemNav()
        ViewCompat.setOnApplyWindowInsetsListener(frame) { v, insets ->
            val i = insets.getInsets(WindowInsetsCompat.Type.systemBars() or WindowInsetsCompat.Type.ime())
            v.setPadding(i.left, i.top, i.right, i.bottom)
            WindowInsetsCompat.CONSUMED
        }
        // Back saves first; the page closes the screen once the text is safely written, and stays if it could not be.
        onBackPressedDispatcher.addCallback(this, object : OnBackPressedCallback(true) {
            override fun handleOnBackPressed() { if (ready) page.evaluateJavascript("window.styliLeave && window.styliLeave()", null) else finish() }
        })
    }

    override fun onStart() { super.onStart(); SyncCore.current?.let { s -> Thread { s.enter() }.start() } } // the editor is part of the app: sync goes on while it is in front
    override fun onStop() { SyncCore.current?.leave(); super.onStop() }

    override fun onResume() {
        super.onResume()
        resumed = true
        pushRecording(force = true)
        val page = web ?: return
        page.removeCallbacks(tick)
        page.postDelayed(tick, REC_EVERY_MS)
    }

    override fun onPause() {
        player?.let { if (it.playing) it.toggle() }
        web?.removeCallbacks(tick)
        resumed = false
        // The page saves by itself when it is hidden, but a WebView that is paused may not run that in time: ask now.
        web?.evaluateJavascript("document.dispatchEvent(new Event('visibilitychange'))", null)
        super.onPause()
    }

    override fun onDestroy() {
        player?.mp?.release(); player = null
        web?.removeCallbacks(tick)
        web?.let { (it.parent as? ViewGroup)?.removeView(it); it.destroy() }
        super.onDestroy()
    }

    companion object {
        /** The new name asked for the note that just closed; the Tabularium takes it when it is back in front. */
        internal var renameTo: String? = null
        private const val PATH = "path"
        private const val PRACTICE = "practice"

        private fun practiceDir(context: Context) = File(context.cacheDir, "practice")

        /** The editor on the mini tour's practice note, written afresh. */
        fun practice(context: Context): Intent {
            val f = File(practiceDir(context).apply { mkdirs() }, "Practice note.md").apply { writeText(PRACTICE_NOTE) }
            return intent(context, f).putExtra(PRACTICE, true)
        }

        private const val REC_EVERY_MS = 800L // how often the page is told where the recording stands, at most

        fun intent(context: Context, file: File) = Intent(context, MarkdownActivity::class.java).putExtra(PATH, file.path)

        /** The file to open: only a `.md` inside the notes folder (the one chosen in Settings), so nothing else on the device can be read or written through here. */
        internal fun openable(path: String?, root: File): File? {
            val f = path?.let(::File)?.takeIf { Vault.isMd(it) } ?: return null
            val inside = try { f.canonicalFile.toPath().startsWith(root.canonicalFile.toPath()) } catch (_: Exception) { false }
            return f.takeIf { inside }
        }
    }
}
