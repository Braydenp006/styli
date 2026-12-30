import StyliKit
import SwiftUI

// The mini tours (docs/TOUR.md): one behind each row of "Where to next?", a few short points told on the real screen, with
// the thing itself offered at the end. The editors open on a practice note of their own, which goes when the tour ends.
// Parts are spotlit where the screens mark them with .tourTarget (the Markdown page says where its own parts are, see
// MarkdownEditorView). In a trial, from For developers, the Tabularium and Audire show the sample, and nothing is recorded,
// imported, paired or ticked off.

@MainActor
final class MiniTour: ObservableObject {
    static let shared = MiniTour()

    /// The editors' practice note: never in the notes folder.
    enum Practice {
        case markdown(URL)
        case ink(LibraryModel, NoteFile)
    }

    @Published private(set) var running: StartBranch?
    @Published var step = 0
    private(set) var trial = false
    private(set) var feed: TourFeed? // what a trial's sections show in place of the notes folder
    private(set) var practice: Practice?

    func start(_ b: StartBranch, trial: Bool = false) {
        guard running == nil else { return }
        self.trial = trial
        feed = trial ? TourFeed.make() : nil
        practice = b == .markdown ? Self.markdownPractice() : b == .ink ? Self.inkPractice() : nil
        step = 0
        withAnimation(styMotion(.easeInOut(duration: 0.25))) { running = b }
    }

    /// Ends it; `act` goes on to the thing itself (AppShell's startBranch).
    func end(act: Bool = false) {
        guard let b = running else { return }
        let editor = practice != nil
        if !trial && editor { GettingStarted.shared.complete(b) } // the other rows are ticked where the thing itself is done
        withAnimation(styMotion(.easeInOut(duration: 0.2))) { running = nil }
        feed = nil; practice = nil
        guard act, !trial else { return }
        // The practice note's screen has to be gone before another can come up.
        Task { if editor { try? await Task.sleep(for: .milliseconds(700)) }; GettingStarted.shared.request = b }
    }

    private static func markdownPractice() -> Practice? {
        let dir = FileManager.default.temporaryDirectory.appendingPathComponent("practice", isDirectory: true)
        let file = dir.appendingPathComponent("Practice note.md")
        do {
            try FileManager.default.createDirectory(at: dir, withIntermediateDirectories: true)
            try Data(PRACTICE_NOTE.utf8).write(to: file)
        } catch { return nil }
        return .markdown(file)
    }

    private static func inkPractice() -> Practice? {
        let l = LibraryModel.tourSample([("", [("Practice page", .ink)])], [])
        return l.lib?.root.files.first.map { .ink(l, $0) }
    }
}

private let PRACTICE_NOTE = """
# Practice note

A Markdown note is **plain text** with a few marks in it, so any app can read it.

## What goes in one

- Lists, and to-dos you can tick
- [ ] Try the format bar
- [x] Open a note

> A quote stands out like this.

| Day | Plan |
| --- | --- |
| Friday | The tile museum |

"""

private struct MiniPoint { let target: String?; let title: String; let text: String }

private struct MiniSteps {
    let name: String // over each point's title
    var act: String? // the button for the thing itself, on the last point
    let points: [MiniPoint]
}

private extension StartBranch {
    var tour: MiniSteps {
        switch self {
        case .markdown: return MiniSteps(name: "The Markdown editor", act: "New note", points: [
            MiniPoint(target: nil, title: "A Markdown note",
                      text: "This is a practice note, and it goes when the tour ends. In your own notes, type as you would anywhere. Styli saves as you go."),
            MiniPoint(target: "md.modes", title: "Three ways to see it",
                      text: "Document shows the note formatted as you type, Markdown shows the plain text, and Read shows it finished. Pick one here."),
            MiniPoint(target: "md.format", title: "The format bar",
                      text: "It sets headings, bold, lists, tables, code blocks and dividers. On a phone it sits over the keyboard while you type."),
            MiniPoint(target: "md.back", title: "Back to your notes",
                      text: "This takes you back to the Tabularium. Your note is already saved."),
        ])
        case .ink: return MiniSteps(name: "The ink editor", act: "New page", points: [
            MiniPoint(target: "ink.rail", title: "Your tools",
                      text: "Pens, highlighter, eraser, lasso, shapes, text boxes and more. Tap the tool in use again for its colours and widths. Settings, Toolbar sets which tools sit here."),
            MiniPoint(target: nil, title: "Two pen gestures",
                      text: "Hold the pen still at the end of a line or shape to draw it clean. Scribble back and forth over ink to erase it. Settings, Penmanship turns either off."),
            MiniPoint(target: "ink.rail", title: "Pick up what you wrote",
                      text: "Choose the lasso and draw a loop round some ink. Drag it to move it, or copy, duplicate or delete it from the bar that comes up."),
            MiniPoint(target: "ink.add", title: "Add to the page",
                      text: "Bring in a picture, a photo from the camera or a PDF."),
            MiniPoint(target: "ink.convert", title: "Your handwriting as text",
                      text: "Convert reads what you wrote into Markdown, on your atrium or on this device."),
            MiniPoint(target: nil, title: "Zoom",
                      text: "Pinch to zoom. Fit to screen, in the bar that comes up, fills the screen with the page, edge to edge."),
            MiniPoint(target: "ink.pages", title: "Pages",
                      text: "Once a note has more than one page, a bar down here steps through them or shows them all at once."),
            MiniPoint(target: "ink.converted", title: "Converted text",
                      text: "What your handwriting says, your highlights and this note's details. Drag it up to read more. The arrow tucks this bar away, and one arrow stays to bring it back."),
        ])
        case .folder: return MiniSteps(name: "Your first folder", act: "Make a folder", points: [
            MiniPoint(target: "tab.folders", title: "What folders are for",
                      text: "Folders keep related notes together, with folders inside them as deep as you like. Swipe right to see them all."),
            MiniPoint(target: "tab.add", title: "Making one", text: "Tap plus, then New folder. Give it a name and a colour."),
            MiniPoint(target: "tab.recent", title: "Putting notes in it",
                      text: "Drag a note onto the folder, or hold the note and choose Move to folder."),
        ])
        case .daily: return MiniSteps(name: "Today's daily note", act: "Today's note", points: [
            MiniPoint(target: "tab.add", title: "One note a day",
                      text: "Tap plus, then Today's note. It's named for the date and kept in a folder called Daily."),
            MiniPoint(target: "tab.quick", title: "The quick way", text: "You can also hold Quick note to get to it."),
            MiniPoint(target: nil, title: "Make it yours",
                      text: "Settings, under Tabularium, says whether it's handwritten or Markdown. A note called Daily in a folder called Templates becomes the start of every new one."),
        ])
        case .importNotes: return MiniSteps(name: "Importing notes", act: "Choose files", points: [
            MiniPoint(target: "import.files", title: "From another notes app",
                      text: "Choose files brings in what other apps export: Notability, GoodNotes, Samsung Notes, Evernote, Notion and PDFs, or a zip of them."),
            MiniPoint(target: "import.folder", title: "A whole folder",
                      text: "Choose a folder is for Obsidian and other apps that keep notes as files. The folders inside it are kept as they are."),
            MiniPoint(target: nil, title: "Where they go",
                      text: "What you bring in from files goes in a folder called Imported. Your own files are only read, never changed."),
        ])
        case .record: return MiniSteps(name: "Your first recording", points: [
            MiniPoint(target: "audire.record", title: "Starting one",
                      text: "Tap Record. The first time, Styli asks for the microphone and reminds you to let people know."),
            MiniPoint(target: "bar.audire", title: "While it runs",
                      text: "The recording sits in this bar on every screen. Tap it there to pause, stop or read along."),
            MiniPoint(target: "audire.list", title: "When you stop",
                      text: "The recording is kept here with its transcript and who said what. With an AI of your own set up, Styli writes up a note from it too."),
        ])
        case .pair: return MiniSteps(name: "Linking another device", points: [
            MiniPoint(target: "settings.pair", title: "Find your atrium",
                      text: "The atrium is the computer or server that holds every note. Set Styli up there first. On the same Wi-Fi this device finds it by itself, or you can type its address."),
            MiniPoint(target: nil, title: "Four magic words",
                      text: "On the atrium, open File, then Pair new device. It shows four words: type them here."),
            MiniPoint(target: nil, title: "Six symbols",
                      text: "Both screens then show six symbols. If they're the same, tap They match here and approve it on the atrium. Your notes start to sync."),
        ])
        }
    }

    /// The section its tour is told on; the editors have a screen of their own.
    var section: AppSection? {
        switch self {
        case .markdown, .ink: return nil
        case .folder, .daily: return .tabularium
        case .record: return .audire
        case .importNotes, .pair: return .settings
        }
    }
}

/// The mini tours told over a section, on the app's shell: each opens its section, and a trial goes back where it began.
struct MiniTourHost: ViewModifier {
    @ObservedObject private var tour = MiniTour.shared
    let onShow: (AppSection?) -> Void // nil for an editor, which has a screen of its own
    let onTrialOver: () -> Void

    func body(content: Content) -> some View {
        content
            .overlay { MiniTourOverlay(branches: [.folder, .daily, .importNotes, .record, .pair]) }
            .onChange(of: tour.running) { _, b in
                guard let b else { if tour.trial { onTrialOver() }; return }
                if b == .importNotes { AppSettingsStore.shared.open(.import) }
                if b == .pair { AppSettingsStore.shared.open(.sync) }
                onShow(b.section)
            }
    }
}

/// A mini tour's layer over the screen it is about: the dim (with a hole round the part), the card, Back, Next and Skip.
struct MiniTourOverlay: View {
    let branches: Set<StartBranch> // the ones told on this screen
    @ObservedObject private var tour = MiniTour.shared
    @ObservedObject private var marks = TourState.shared

    var body: some View {
        if let b = tour.running, branches.contains(b), b.tour.points.indices.contains(tour.step) {
            let p = b.tour.points[tour.step]
            GeometryReader { g in
                let origin = g.frame(in: .global).origin
                let safe = TabBarSpots.safeInsets() // the reader ignores the safe area, so it has none of its own
                let hole = p.target.flatMap { marks.frames[$0] }.flatMap { $0.isEmpty ? nil : $0 }
                    .map { $0.offsetBy(dx: -origin.x, dy: -origin.y).insetBy(dx: -6, dy: -6) }
                    .flatMap { $0.intersects(CGRect(origin: .zero, size: g.size)) ? $0 : nil }
                let cardOnTop = (hole?.midY ?? g.size.height) > g.size.height * 0.55
                ZStack {
                    Path { path in
                        path.addRect(CGRect(origin: .zero, size: g.size))
                        if let hole { path.addRoundedRect(in: hole, cornerSize: CGSize(width: 14, height: 14)) }
                    }
                    .fill(Color.black.opacity(hole == nil ? 0.28 : 0.5), style: FillStyle(eoFill: true))
                    .animation(styMotion(.spring(duration: 0.4)), value: hole)
                    if let hole {
                        RoundedRectangle(cornerRadius: 14, style: .continuous).stroke(Sty.honey, lineWidth: 2)
                            .frame(width: hole.width, height: hole.height).position(x: hole.midX, y: hole.midY)
                            .allowsHitTesting(false)
                            .animation(styMotion(.spring(duration: 0.4)), value: hole)
                    }
                    card(b.tour, p)
                        .padding(.horizontal, StySize.space4)
                        .padding(.top, max(g.safeAreaInsets.top, safe.top) + StySize.space3)
                        .padding(.bottom, max(g.safeAreaInsets.bottom, safe.bottom) + StySize.space4)
                        .frame(maxWidth: .infinity, maxHeight: .infinity, alignment: cardOnTop ? .top : .bottom)
                        .animation(styMotion(.spring(duration: 0.4)), value: cardOnTop)
                }
                .contentShape(Rectangle())
                .onTapGesture {} // the screen under the tour takes no touches while it runs
            }
            .ignoresSafeArea()
            .transition(.opacity)
        }
    }

    private func card(_ t: MiniSteps, _ p: MiniPoint) -> some View {
        VStack(alignment: .leading, spacing: StySize.space2) {
            Text(t.name).font(StyType.caption).foregroundStyle(Sty.inkMuted)
            Text(p.title).font(StyType.heading).foregroundStyle(Sty.ink).accessibilityAddTraits(.isHeader)
            Text(p.text).font(StyType.body).foregroundStyle(Sty.inkMuted).fixedSize(horizontal: false, vertical: true)
            // The dots go where they and the buttons don't fit on a phone.
            ViewThatFits(in: .horizontal) { actions(t, dots: true); actions(t, dots: false) }
            .padding(.top, StySize.space2)
        }
        .padding(StySize.space5)
        .frame(maxWidth: 480, alignment: .leading)
        .stySurface(in: StyShape.lg, depth: .card)
        .animation(styMotion(.easeInOut(duration: 0.2)), value: tour.step)
        .accessibilityElement(children: .contain)
    }

    private func actions(_ t: MiniSteps, dots: Bool) -> some View {
        let step = tour.step, last = step == t.points.count - 1
        let act = last && !tour.trial ? t.act : nil
        return HStack(spacing: 6) {
            if dots {
                ForEach(t.points.indices, id: \.self) { i in
                    Capsule().fill(i == step ? Sty.honey : (i < step ? Sty.borderStrong : Sty.border)).frame(width: i == step ? 18 : 6, height: 6)
                }
            }
            Spacer(minLength: StySize.space2)
            if !last { plain("Skip", Sty.inkMuted) { tour.end() } }
            if act != nil { plain("Done", Sty.inkMuted) { tour.end() } }
            if step > 0 { plain("Back", Sty.ink) { go(to: step - 1) } }
            Button(act ?? (last ? "Done" : "Next")) { if last { tour.end(act: act != nil) } else { go(to: step + 1) } }
                .buttonStyle(StyButtonStyle(primary: true)).fixedSize()
        }
    }

    private func plain(_ text: String, _ colour: Color, _ act: @escaping () -> Void) -> some View {
        Button(action: act) { // the room round the word is inside the button, so all of it takes the tap
            Text(text).font(StyType.ui).foregroundStyle(colour).lineLimit(1).fixedSize()
                .frame(minHeight: StySize.touch).padding(.horizontal, StySize.space2).contentShape(Rectangle())
        }
    }

    private func go(to step: Int) { withAnimation(styMotion(.easeInOut(duration: 0.2))) { tour.step = step } }
}
