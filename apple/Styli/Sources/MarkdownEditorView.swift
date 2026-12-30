import Stylicore
import SwiftUI
import UIKit
import WebKit

// A Markdown file open in the editor, as MarkdownActivity.kt: the web UI's own editor page (format bar, Document and
// Markdown views, vim keys and its other settings) in a WKWebView that loads only from the app's "editor" folder (copied in
// at build time, see project.yml) and cannot reach the network (a content rule list blocks every web address). The page
// can read and write only the one file it was opened on, through `EditorDoc`, which never overwrites text it has not seen.
//
// The bridge. host.js calls `Styli.load()`, `title()`, `save(text, force)`, `theirs()`, `useTheirs()` and `render(text)`
// and uses their answers at once, as Android's JavaScript interface allows. WebKit's message handlers only answer later,
// so a script injected before the page defines `window.Styli` and asks through `prompt()`, which WebKit hands to the app
// (WKUIDelegate) and which the page waits on. `Styli.close()` needs no answer and is a plain WKScriptMessageHandler
// message. The app calls into the page with evaluateJavaScript: `pagehide` (save), and `window.styliRecording` — the
// state of a recording in flight, for the mic the page's bar carries beside its settings menu (see host.js).
// The page's own back button saves, then closes.

/// Opens `file` (a `.md` inside `root`) in the editor, or says in a sentence why it cannot.
struct MarkdownEditorView: View {
    let onSaved: () -> Void
    let onClose: () -> Void
    let onFolders: () -> Void
    let onRename: () -> Void
    let onRecPause: () -> Void
    let onRecStop: () -> Void
    let onRecAttach: () -> Void
    let noteId: String? // the note shown here, so a recording in flight can be attached to it (nil: no attach offered)
    let core: CoreBridge? // to play the note's recordings from a tapped time (nil: times only say they can't play here)
    @StateObject private var player = AudirePlayer()
    @State private var playerShown = false
    @State private var playingAudio: String?
    @State private var opened: Result<EditorDoc, EditorError>

    /// `onSaved` runs after each write (have the core rescan); `onClose` once the text is safely written and the page asks to
    /// close; `onFolders` when the page's folders arrow asks for the folder panel; `onRecPause`/`onRecStop` when the page's
    /// recording mic (host.js) pauses or stops the recording in flight; `onRecAttach` when that mic's card asks to attach the
    /// recording to this note (`noteId`).
    init(file: URL, root: URL, noteId: String? = nil, core: CoreBridge? = nil, onSaved: @escaping () -> Void = {}, onFolders: @escaping () -> Void = {}, onRename: @escaping () -> Void = {}, onRecPause: @escaping () -> Void = {}, onRecStop: @escaping () -> Void = {}, onRecAttach: @escaping () -> Void = {}, onClose: @escaping () -> Void) {
        self.onSaved = onSaved
        self.onClose = onClose
        self.onFolders = onFolders
        self.onRename = onRename
        self.onRecPause = onRecPause
        self.onRecStop = onRecStop
        self.onRecAttach = onRecAttach
        self.noteId = noteId
        self.core = core
        guard EditorDoc.openable(file, root: root) else {
            _opened = State(initialValue: .failure(EditorError("That file cannot be opened here.")))
            return
        }
        let doc = EditorDoc(file: file)
        do { try doc.load(); _opened = State(initialValue: .success(doc)) } catch {
            _opened = State(initialValue: .failure(error as? EditorError ?? EditorError("Could not open the file.")))
        }
    }

    var body: some View {
        switch opened {
        case .success(let doc):
            EditorWebView(doc: doc, noteId: noteId, core: core, onSaved: onSaved, onClose: onClose, onFolders: onFolders, onRename: onRename,
                          onRecPause: onRecPause, onRecStop: onRecStop, onRecAttach: onRecAttach, onPlayAt: playAt).background(Sty.bg.ignoresSafeArea())
                .overlay(alignment: .bottom) {
                    if playerShown {
                        NoteTimePlayer(player: player) { withAnimation(styMotion(.spring(duration: 0.3))) { playerShown = false }; player.release(); playingAudio = nil }
                            .transition(.move(edge: .bottom).combined(with: .opacity))
                    }
                }
                .onDisappear { player.release() }
                .overlay { MiniTourOverlay(branches: [.markdown]) } // "See the Markdown editor": its tour, over the real page
        case .failure(let e):
            VStack(spacing: StySize.space4) {
                Text(e.message).font(StyType.body).foregroundStyle(Sty.ink).multilineTextAlignment(.center)
                Button("Go back", action: onClose).font(StyType.ui).foregroundStyle(Sty.honeyText)
            }
            .padding(StySize.space6)
            .frame(maxWidth: .infinity, maxHeight: .infinity)
            .background(Sty.bg.ignoresSafeArea())
        }
    }
}

extension MarkdownEditorView {
    /// A time tapped in the note ("[0:44](Dec 21 04.11.opus#t=44)"): plays that recording of this note from there. The same
    /// recording only moves; another one is opened in its place.
    fileprivate func playAt(_ audio: String, _ seconds: Double) {
        let ms = Int64(max(0, seconds) * 1000)
        withAnimation(styMotion(.spring(duration: 0.3))) { playerShown = true }
        if playingAudio == audio, player.ready { player.seek(ms, play: true); return }
        guard let core, let id = noteId, !id.isEmpty else { player.fail("This note's recordings aren't on this device yet."); return }
        playingAudio = audio
        Task { @MainActor in
            await player.load(core, id, audio: audio)
            if player.ready { player.seek(ms, play: true) }
        }
    }
}

/// The bar a tapped time opens at the bottom of the note: the Audire player's controls, and a button to close it.
private struct NoteTimePlayer: View {
    @ObservedObject var player: AudirePlayer
    let close: () -> Void

    var body: some View {
        HStack(spacing: StySize.space2) {
            Group {
                if let why = player.failed {
                    Text(why).font(StyType.small).foregroundStyle(Sty.inkMuted).frame(maxWidth: .infinity, alignment: .leading)
                } else if player.ready {
                    PlayerBar(player: player)
                } else {
                    HStack(spacing: StySize.space2) {
                        ProgressView().tint(Sty.honey)
                        Text("Opening the recording").font(StyType.small).foregroundStyle(Sty.inkMuted)
                    }
                    .frame(maxWidth: .infinity, minHeight: StySize.touch, alignment: .leading)
                }
            }
            Button(action: close) {
                Image(systemName: "xmark").font(.system(.body, weight: .semibold)).foregroundStyle(Sty.inkMuted)
                    .frame(width: StySize.touch, height: StySize.touch).contentShape(Rectangle())
            }
            .buttonStyle(.plain).accessibilityLabel("Close the player")
        }
        .padding(.leading, StySize.space3).padding(.trailing, StySize.space1).padding(.vertical, StySize.space2)
        .styGlass(in: RoundedRectangle(cornerRadius: 28, style: .continuous), tinted: true, interactive: false)
        .frame(maxWidth: 640)
        .padding(.horizontal, StySize.space3).padding(.bottom, StySize.space2)
    }
}

private let scheme = "styli-app" // the editor's files, served from the app (never http, so nothing is fetched)
private let host = "editor"
private let pageURL = URL(string: "\(scheme)://\(host)/static/host/index.html")!

/// The editor's web view. iOS 26 floats the web view's own keyboard accessory over the page above the keyboard, a
/// second pill over the page's format bar: it is turned off (nil accessory), so the page's bar is the one bar there.
final class BarlessWebView: WKWebView {
    override var inputAccessoryView: UIView? { get { nil } set {} }
}

private struct EditorWebView: UIViewRepresentable {
    let doc: EditorDoc
    let noteId: String?
    let core: CoreBridge?
    let onSaved: () -> Void
    let onClose: () -> Void
    let onFolders: () -> Void
    let onRename: () -> Void
    let onRecPause: () -> Void
    let onRecStop: () -> Void
    let onRecAttach: () -> Void
    let onPlayAt: (String, Double) -> Void
    @ObservedObject private var rec = AudireRecorder.shared // the recording's state reaches the page's mic (see updateUIView)

    func makeCoordinator() -> Coordinator {
        Coordinator(doc: doc, noteId: noteId, core: core, onSaved: onSaved, onClose: onClose, onFolders: onFolders, onRename: onRename, onRecPause: onRecPause, onRecStop: onRecStop, onRecAttach: onRecAttach, onPlayAt: onPlayAt)
    }

    func makeUIView(context: Context) -> WKWebView {
        let c = context.coordinator
        let config = WKWebViewConfiguration()
        config.setURLSchemeHandler(c.files, forURLScheme: scheme)
        config.userContentController.add(c, name: "styli")
        config.userContentController.addUserScript(WKUserScript(source: bridgeScript, injectionTime: .atDocumentStart, forMainFrameOnly: true))
        let web = BarlessWebView(frame: .zero, configuration: config)
        web.isOpaque = false
        web.backgroundColor = .clear
        web.navigationDelegate = c
        web.uiDelegate = c
        c.web = web
        rec.editor = c
        if MiniTour.shared.running == .markdown { Task { await c.markSpots() } }
        // Anything that is not the app's own page gets nothing, never a trip to the network: the app's own scheme is answered
        // by `EditorFiles` (an empty 404 for what it does not have), and this list blocks every web address (an image or a
        // script in a note's Markdown included). The page loads only once the list is in place.
        Task { @MainActor [weak web] in
            guard let list = try? await WKContentRuleListStore.default().compileContentRuleList(
                forIdentifier: "styli-editor-offline", encodedContentRuleList: offlineRules), let web else { return }
            web.configuration.userContentController.add(list)
            web.load(URLRequest(url: pageURL))
        }
        return web
    }

    func updateUIView(_ web: WKWebView, context: Context) {
        context.coordinator.noteId = noteId
        context.coordinator.onRecAttach = onRecAttach
        context.coordinator.onPlayAt = onPlayAt
        // The recording reaches the page as one push, only when it truly changed (the clock's ticks do not push): the
        // mic beside the page's settings menu (host.js) shows pause, stop and the words heard, where the recording bar
        // over the editing bar got in the way. The page pulls the state itself as it opens (Styli.recording()).
        let key = "\(rec.note != nil)-\(rec.starting)-\(rec.paused)-\(rec.expanded)-\(rec.liveText)-\(noteId ?? "")-\(rec.note ?? "")-\(rec.working[noteId ?? ""] ?? "")"
        guard key != context.coordinator.pushedRec else { return }
        context.coordinator.pushedRec = key
        // Whether the recording in flight is this note's, and whether it is another note's (so the card offers to attach it here).
        let hasNote = !(noteId ?? "").isEmpty
        let state: [String: Any] = ["on": (rec.note != nil || rec.starting) && !rec.expanded,
                                    "starting": rec.starting, "paused": rec.paused, "live": rec.liveText,
                                    "busy": rec.working[noteId ?? ""] ?? "",
                                    "attached": hasNote && rec.note == noteId,
                                    "canAttach": hasNote && rec.note != nil && !rec.starting && rec.note != noteId]
        if let data = try? JSONSerialization.data(withJSONObject: state), let js = String(data: data, encoding: .utf8) {
            web.evaluateJavaScript("window.styliRecording && window.styliRecording(\(js))")
        }
    }

    static func dismantleUIView(_ web: WKWebView, coordinator: Coordinator) {
        if AudireRecorder.shared.editor === coordinator { AudireRecorder.shared.editor = nil } // what was said goes in the file from here on
        // The page saves on pagehide, answered by the coordinator, which is kept until then. The handler is removed after,
        // so the web view and the coordinator can be let go.
        web.evaluateJavaScript("window.dispatchEvent(new Event('pagehide'))") { _, _ in
            withExtendedLifetime(coordinator) { web.configuration.userContentController.removeScriptMessageHandler(forName: "styli") }
        }
    }

    @MainActor
    final class Coordinator: NSObject, WKScriptMessageHandler, WKNavigationDelegate, WKUIDelegate, SpokenEditor {
        let doc: EditorDoc
        var noteId: String?
        let core: CoreBridge?
        let files = EditorFiles()
        let onSaved: () -> Void
        let onClose: () -> Void
        let onFolders: () -> Void
        let onRename: () -> Void // a tap on the name, after the page saved its text
        let onRecPause: () -> Void
        let onRecStop: () -> Void
        var onRecAttach: () -> Void
        var onPlayAt: (String, Double) -> Void
        weak var web: WKWebView?
        private var observers: [NSObjectProtocol] = []
        var pushedRec = "" // the recording state last pushed into the page (updateUIView)

        init(doc: EditorDoc, noteId: String? = nil, core: CoreBridge? = nil, onSaved: @escaping () -> Void, onClose: @escaping () -> Void, onFolders: @escaping () -> Void, onRename: @escaping () -> Void, onRecPause: @escaping () -> Void = {}, onRecStop: @escaping () -> Void = {}, onRecAttach: @escaping () -> Void = {}, onPlayAt: @escaping (String, Double) -> Void = { _, _ in }) {
            self.onPlayAt = onPlayAt
            self.doc = doc; self.noteId = noteId; self.core = core; self.onSaved = onSaved; self.onClose = onClose; self.onFolders = onFolders; self.onRename = onRename
            self.onRecPause = onRecPause; self.onRecStop = onRecStop; self.onRecAttach = onRecAttach
            super.init()
            // The page saves by itself when it is hidden, but a suspended web view may not run that in time: ask now, and
            // keep the app awake until the page has answered.
            observers.append(NotificationCenter.default.addObserver(forName: UIApplication.willResignActiveNotification, object: nil, queue: .main) { [weak self] _ in
                MainActor.assumeIsolated {
                    guard let web = self?.web else { return }
                    var task = UIBackgroundTaskIdentifier.invalid
                    task = UIApplication.shared.beginBackgroundTask { UIApplication.shared.endBackgroundTask(task) }
                    web.evaluateJavaScript("window.dispatchEvent(new Event('pagehide'))") { _, _ in UIApplication.shared.endBackgroundTask(task) }
                }
            })
        }

        /// Hands the page what was said, to put where the person was. True once it is in the note's file.
        func putSpoken(_ json: String, at place: String) async -> Bool {
            guard let web else { return false }
            return (try? await web.evaluateJavaScript("window.styliSpoken ? window.styliSpoken(\(json), \(place)) : false")) as? Bool ?? false
        }

        /// While the editor's mini tour runs: where the page's own parts are (host.js), in the window, for its spotlight.
        func markSpots() async {
            while MiniTour.shared.running == .markdown {
                if let web, let json = (try? await web.evaluateJavaScript("window.styliSpots ? window.styliSpots() : ''")) as? String,
                   let spots = (try? JSONSerialization.jsonObject(with: Data(json.utf8))) as? [String: [Double]] {
                    let at = web.convert(CGPoint.zero, to: nil), inset = web.scrollView.adjustedContentInset
                    for (id, r) in spots where r.count == 4 {
                        TourState.shared.frames[id] = CGRect(x: at.x + inset.left + r[0], y: at.y + inset.top + r[1], width: r[2], height: r[3])
                    }
                }
                try? await Task.sleep(for: .milliseconds(400)) // the page may still be loading, or turn with the device
            }
        }

        deinit { observers.forEach { NotificationCenter.default.removeObserver($0) } }

        // Styli.close(), Styli.folders(), Styli.recPause(), Styli.recStop(), Styli.recAttach() and Styli.playAt(audio, seconds)
        func userContentController(_ controller: WKUserContentController, didReceive message: WKScriptMessage) {
            guard message.frameInfo.isMainFrame, message.frameInfo.securityOrigin.protocol == scheme else { return }
            switch (message.body as? [String: Any])?["op"] as? String {
            case "close": onClose()
            case "folders": onFolders()
            case "rename": onRename()
            case "recPause": onRecPause()
            case "recStop": onRecStop()
            case "recAttach": onRecAttach()
            case "speak":
                guard let id = noteId, !id.isEmpty, let core, let place = (message.body as? [String: Any])?["place"] as? String else {
                    web?.evaluateJavaScript("window.styliRecording && window.styliRecording({\"on\":false,\"busy\":\"This note isn't ready to speak into yet\"})")
                    return
                }
                AudireRecorder.shared.showStarting()
                Task { await AudireRecorder.shared.start(core, noteId: id, speak: Spoken(place: place)) }
            case "playAt":
                let b = message.body as? [String: Any]
                if let audio = b?["audio"] as? String, let at = (b?["seconds"] as? NSNumber)?.doubleValue, at.isFinite { onPlayAt(audio, at) }
            default: break
            }
        }

        // The answering calls: prompt("styli:" + JSON {op, args}) answers with JSON.
        func webView(_ webView: WKWebView, runJavaScriptTextInputPanelWithPrompt prompt: String, defaultText: String?,
                     initiatedByFrame frame: WKFrameInfo, completionHandler: @escaping (String?) -> Void) {
            guard frame.isMainFrame, frame.securityOrigin.protocol == scheme, prompt.hasPrefix("styli:"),
                  let data = prompt.dropFirst(6).data(using: .utf8),
                  let call = (try? JSONSerialization.jsonObject(with: data)) as? [String: Any],
                  let op = call["op"] as? String else { completionHandler(nil); return }
            let args = call["args"] as? [Any] ?? []
            completionHandler(json(answer(op, args)))
        }

        private func answer(_ op: String, _ args: [Any]) -> Any? {
            switch op {
            case "load": return doc.first
            case "title": return doc.title
            case "save":
                guard let text = args.first as? String else { return "nothing to save" }
                do {
                    let r = try doc.save(text, force: args.count > 1 && (args[1] as? Bool ?? false))
                    if r == EditorDoc.ok { onSaved() }
                    return r
                } catch { return (error as? EditorError)?.message ?? "could not write the file" }
            case "theirs": return try? doc.theirs()
            case "useTheirs": return try? doc.useTheirs()
            case "recording":
                // What the recording mic in the page (host.js) opens on: the state right now, pulled as the page opens.
                let r = AudireRecorder.shared
                let hasNote = !(noteId ?? "").isEmpty
                return ["on": (r.note != nil || r.starting) && !r.expanded, "starting": r.starting, "paused": r.paused, "live": r.liveText,
                        "attached": hasNote && r.note == noteId,
                        "canAttach": hasNote && r.note != nil && !r.starting && r.note != noteId]
            case "addRows": return MobileAddTableRows(args.first as? String ?? "", args.count > 1 ? args[1] as? String ?? "" : "")
            case "render":
                // The note's Markdown as safe HTML, from the Go core: the same renderer the atrium's web UI uses.
                var err: NSError?
                let html = MobileRenderMarkdown(args.first as? String ?? "", &err)
                if let err { return "<p>This note could not be shown: \(escapeHTML(err.localizedDescription))</p>" }
                return html
            default: return nil
            }
        }

        private func json(_ value: Any?) -> String {
            guard let value, let data = try? JSONSerialization.data(withJSONObject: value, options: .fragmentsAllowed) else { return "null" }
            return String(decoding: data, as: UTF8.self)
        }

        // Only the app's own page loads here. A web link tapped in the Read view opens in the browser; anything else does nothing.
        func webView(_ webView: WKWebView, decidePolicyFor action: WKNavigationAction, decisionHandler: @escaping (WKNavigationActionPolicy) -> Void) {
            let url = action.request.url
            if url?.scheme == scheme, url?.host == host { decisionHandler(.allow); return }
            if action.navigationType == .linkActivated, let url, ["http", "https"].contains(url.scheme?.lowercased() ?? "") {
                UIApplication.shared.open(url)
            }
            decisionHandler(.cancel)
        }

        // A page that stops (the web view's process ended) would show nothing: load it again. Unsaved typing in that
        // process is gone, which is why the page saves 1.5 s after typing stops.
        func webViewWebContentProcessDidTerminate(_ webView: WKWebView) { webView.load(URLRequest(url: pageURL)) }
    }
}

/// Blocks every load from the web (WebKit's content blocker rules have no `|`, so one rule a scheme pair).
private let offlineRules = """
[{"trigger":{"url-filter":"^https?://"},"action":{"type":"block"}},
 {"trigger":{"url-filter":"^wss?://"},"action":{"type":"block"}}]
"""

/// The page's `window.Styli`, injected before host.js runs. Every call goes to the app; the page has no other way out.
private let bridgeScript = """
(() => {
  const ask = (op, args) => { const r = window.prompt("styli:" + JSON.stringify({ op, args })); return r === null ? null : JSON.parse(r); };
  window.Styli = Object.freeze({
    load: () => ask("load", []),
    title: () => ask("title", []),
    save: (text, force) => ask("save", [String(text), !!force]),
    theirs: () => ask("theirs", []),
    useTheirs: () => ask("useTheirs", []),
    render: (text) => ask("render", [String(text)]),
    close: () => window.webkit.messageHandlers.styli.postMessage({ op: "close" }),
    rename: () => window.webkit.messageHandlers.styli.postMessage({ op: "rename" }),
    recording: () => ask("recording", []),
    recPause: () => window.webkit.messageHandlers.styli.postMessage({ op: "recPause" }),
    recStop: () => window.webkit.messageHandlers.styli.postMessage({ op: "recStop" }),
    speak: (place) => window.webkit.messageHandlers.styli.postMessage({ op: "speak", place: String(place) }),
    addRows: (block, rows) => ask("addRows", [String(block), String(rows)]),
    recAttach: () => window.webkit.messageHandlers.styli.postMessage({ op: "recAttach" }),
    playAt: (audio, seconds) => window.webkit.messageHandlers.styli.postMessage({ op: "playAt", audio: String(audio), seconds: Number(seconds) }),
  });
})();
"""

private func escapeHTML(_ s: String) -> String {
    s.replacingOccurrences(of: "&", with: "&amp;").replacingOccurrences(of: "<", with: "&lt;")
        .replacingOccurrences(of: ">", with: "&gt;").replacingOccurrences(of: "\"", with: "&quot;")
}

/// Serves the app's "editor" folder at styli-app://editor/static/..., laid out like the web UI's /static/, so the page's
/// absolute URLs work unchanged. Nothing outside that folder can be read.
@MainActor
final class EditorFiles: NSObject, WKURLSchemeHandler {
    private let root = Bundle.main.resourceURL!.appendingPathComponent("editor", isDirectory: true).standardizedFileURL

    func webView(_ webView: WKWebView, start task: WKURLSchemeTask) {
        guard let url = task.request.url, url.host == host, url.path.hasPrefix("/static/") else { return fail(task) }
        let rel = String(url.path.dropFirst("/static/".count))
        let file = root.appendingPathComponent(rel).standardizedFileURL
        guard !rel.split(separator: "/").contains(".."), file.path.hasPrefix(root.path + "/"),
              let data = try? Data(contentsOf: file) else { return fail(task) }
        let response = HTTPURLResponse(url: url, statusCode: 200, httpVersion: "HTTP/1.1",
                                       headerFields: ["Content-Type": mime(file.pathExtension), "Content-Length": String(data.count)])!
        task.didReceive(response)
        task.didReceive(data)
        task.didFinish()
    }

    func webView(_ webView: WKWebView, stop task: WKURLSchemeTask) {}

    /// Anything that is not one of the app's own files: an empty 404 (as MarkdownActivity.kt answers it).
    private func fail(_ task: WKURLSchemeTask) {
        let url = task.request.url ?? pageURL
        task.didReceive(HTTPURLResponse(url: url, statusCode: 404, httpVersion: "HTTP/1.1",
                                        headerFields: ["Content-Type": "text/plain; charset=utf-8", "Content-Length": "0"])!)
        task.didFinish()
    }

    private func mime(_ ext: String) -> String {
        switch ext.lowercased() {
        case "html": return "text/html; charset=utf-8"
        case "js", "mjs": return "text/javascript; charset=utf-8" // module scripts need a JavaScript type
        case "css": return "text/css; charset=utf-8"
        case "woff2": return "font/woff2"
        case "woff": return "font/woff"
        case "ttf": return "font/ttf"
        case "svg": return "image/svg+xml"
        case "png": return "image/png"
        case "json": return "application/json"
        default: return "application/octet-stream"
        }
    }
}

struct EditorError: Error {
    let message: String
    init(_ message: String) { self.message = message }
}

/// One Markdown file open in the editor (MarkdownDoc.kt). The file is plain text and stays exactly what the person typed.
/// This class keeps one promise: it never overwrites text it has not seen. It remembers what the file said when it last
/// read or wrote it; if the file says something else at the next save (another app, a computer, or a sync changed it),
/// `save` refuses until the editor says to go ahead, and then it first keeps the other version beside the file.
/// TODO: StyliKit's MarkdownDoc once ported; keep the rules identical until then.
final class EditorDoc {
    static let ok = "ok"
    static let changed = "changed"
    /// Past this the editor would be too slow to be worth opening (the desktop app's limit too).
    static let maxBytes = 64 * 1024 * 1024

    let file: URL
    private(set) var first = ""
    private var seen: String? // what the file said when we last read or wrote it

    init(file: URL) { self.file = file }

    var title: String {
        let n = file.lastPathComponent
        return n.hasSuffix(".md") || n.hasSuffix(".MD") ? String(n.dropLast(3)) : n
    }

    /// Reads the text, for the editor to show. Throws, in plain words, if the file is too big or is not text.
    func load() throws { first = try Self.read(file); seen = first }

    /// The file as it is on disk now (nil if it is gone), for showing "their version" next to the editor's.
    func theirs() throws -> String? {
        var isDir: ObjCBool = false
        return FileManager.default.fileExists(atPath: file.path, isDirectory: &isDir) && !isDir.boolValue ? try Self.read(file) : nil
    }

    /// Takes what is on disk now as the text the editor has shown, so the next save goes through. Returns it.
    func useTheirs() throws -> String? { let t = try theirs(); seen = t; return t }

    /// Writes `text`. Returns `ok`, or `changed` if the file is not what this last saw (changed or gone) and `force` is not
    /// set. With `force`, the version on disk is kept first as "<name> (other version).md" beside it. Throws if it cannot write.
    func save(_ text: String, force: Bool = false) throws -> String {
        let now = try theirs()
        if !Self.same(now, seen) && !force { return Self.changed }
        if Self.same(now, text) { seen = text; return Self.ok } // already says this
        if let now, !Self.same(now, seen) { try keepBeside(now) } // a forced save over someone else's change: that change is kept
        try FileManager.default.createDirectory(at: file.deletingLastPathComponent(), withIntermediateDirectories: true)
        do { try Data(text.utf8).write(to: file, options: .atomic) } // written beside, then renamed over the file
        catch { throw EditorError("could not replace \(file.lastPathComponent)") }
        seen = text
        return Self.ok
    }

    private func keepBeside(_ text: String) throws {
        let dir = file.deletingLastPathComponent()
        var n = 1
        var copy: URL
        repeat {
            copy = dir.appendingPathComponent("\(title) (other version\(n > 1 ? " \(n)" : "")).md")
            n += 1
        } while FileManager.default.fileExists(atPath: copy.path)
        try Data(text.utf8).write(to: copy, options: .withoutOverwriting)
    }

    /// Exactly the same text. Swift's `==` treats differently written but equivalent Unicode as equal; Kotlin's does not.
    static func same(_ a: String?, _ b: String?) -> Bool {
        guard let a, let b else { return a == nil && b == nil }
        return a.utf8.elementsEqual(b.utf8)
    }

    /// Reads `f` as UTF-8; a file that is not valid text is refused rather than opened, because saving it would damage it.
    static func read(_ f: URL) throws -> String {
        let size = (try? f.resourceValues(forKeys: [.fileSizeKey]))?.fileSize ?? 0
        if size > maxBytes { throw EditorError("This file is too big to open here (over 64 MB).") }
        let data = try Data(contentsOf: f)
        if data.count > maxBytes { throw EditorError("This file is too big to open here (over 64 MB).") }
        guard var s = String(data: data, encoding: .utf8) else { throw EditorError("This file is not plain text, so it is not opened here.") }
        if s.hasPrefix("\u{FEFF}") { s.removeFirst() }
        return s
    }

    /// The file to open: only a `.md` inside the notes folder (so nothing else on the device can be read or written through here).
    static func openable(_ f: URL, root: URL) -> Bool {
        let name = f.lastPathComponent
        guard !name.hasPrefix("."), name.lowercased().hasSuffix(".md") else { return false }
        var isDir: ObjCBool = false
        guard FileManager.default.fileExists(atPath: f.path, isDirectory: &isDir), !isDir.boolValue else { return false }
        let p = f.standardizedFileURL.resolvingSymlinksInPath().path, r = root.standardizedFileURL.resolvingSymlinksInPath().path
        return p.hasPrefix(r.hasSuffix("/") ? r : r + "/")
    }
}
