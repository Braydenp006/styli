package app.styli.ink

import android.annotation.SuppressLint
import android.content.Context
import android.content.Intent
import android.graphics.Color
import android.os.Bundle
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
    private val tick = object : Runnable { // how often the page hears where the recording stands
        override fun run() {
            pushRecording()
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

    private inner class Bridge(private val doc: MarkdownDoc, private val first: String) {
        @JavascriptInterface fun load(): String { ready = true; return first }
        @JavascriptInterface fun title(): String = doc.file.name.removeSuffix(".md").removeSuffix(".MD")
        @JavascriptInterface fun save(text: String, force: Boolean): String = try { doc.save(text, force).also { if (it == MarkdownDoc.OK) SyncCore.current?.rescan() } } catch (e: Exception) { e.message ?: "could not write the file" }
        @JavascriptInterface fun theirs(): String? = try { doc.theirs() } catch (e: Exception) { null }
        @JavascriptInterface fun useTheirs(): String? = try { doc.useTheirs() } catch (e: Exception) { null }
        /** The note's Markdown as safe HTML, from the Go core: the same renderer the atrium's web UI uses. Empty if it fails. */
        @JavascriptInterface fun render(text: String): String = try { app.styli.core.mobile.Mobile.renderMarkdown(text) } catch (e: Exception) { "<p>This note could not be shown: ${android.text.Html.escapeHtml(e.message ?: "error")}</p>" }
        @JavascriptInterface fun close() { runOnUiThread { finish() } }

        // ---- The recording, so the page can show it and put it in this note ----

        @JavascriptInterface fun recording(): String = recordingState()
        @JavascriptInterface fun recPause() { AudireService.pause(this@MarkdownActivity, !AudireLive.paused) }
        @JavascriptInterface fun recStop() { AudireService.stop(this@MarkdownActivity) }
        @JavascriptInterface fun recAttach() {
            val id = noteId ?: return
            AudireService.attach(this@MarkdownActivity, id)
            runOnUiThread { pushRecording(true) }
        }
    }

    @SuppressLint("SetJavaScriptEnabled")
    override fun onWindowFocusChanged(hasFocus: Boolean) {
        super.onWindowFocusChanged(hasFocus)
        if (hasFocus) hideSystemNav()
    }

    override fun onCreate(savedInstanceState: Bundle?) {
        super.onCreate(savedInstanceState)
        val root = Storage.saved(this) ?: Storage.default(this)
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
        frame.addOnLayoutChangeListener { v, _, _, _, _, _, _, _, _ ->
            tab.translationY = (v.height - v.paddingTop - v.paddingBottom) * 0.74f - tab.height / 2f // inside the frame's padding, as the child is
        }
        // The Markdown editor's own tour, when "See the Markdown editor" opened this note (EditorTour.kt).
        EditorTour.startIfExpected(EditorTourKind.MARKDOWN)
        if (EditorTour.running == EditorTourKind.MARKDOWN) frame.addView(androidx.compose.ui.platform.ComposeView(this).apply {
            layoutParams = ViewGroup.LayoutParams(ViewGroup.LayoutParams.MATCH_PARENT, ViewGroup.LayoutParams.MATCH_PARENT)
            setContent { StyliTheme { EditorTourOverlay(EditorTourKind.MARKDOWN) } }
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
        web?.removeCallbacks(tick)
        resumed = false
        // The page saves by itself when it is hidden, but a WebView that is paused may not run that in time: ask now.
        web?.evaluateJavascript("document.dispatchEvent(new Event('visibilitychange'))", null)
        super.onPause()
    }

    override fun onDestroy() {
        web?.removeCallbacks(tick)
        web?.let { (it.parent as? ViewGroup)?.removeView(it); it.destroy() }
        super.onDestroy()
    }

    companion object {
        private const val PATH = "path"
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
