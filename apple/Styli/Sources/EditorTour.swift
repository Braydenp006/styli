import StyliKit
import SwiftUI

// The editors' own tours, a branch of the first-run tour (Where to next?): choosing "See the ink editor" or "See the
// Markdown editor" makes a note and opens it, and the editor walks through its parts on the real screen. Parts are
// spotlit where the screen marks them with .tourTarget; the Markdown editor is a web page, so its points are told
// over a light dim instead.

enum EditorTourKind { case ink, markdown }

@MainActor
final class EditorTour: ObservableObject {
    static let shared = EditorTour()
    @Published private(set) var running: EditorTourKind?
    @Published var step = 0
    private var pending: (kind: EditorTourKind, at: Date)?

    /// The next editor of this kind to open (within a few minutes, so a cancelled New note dialog leaves nothing behind)
    /// starts its tour.
    func expect(_ k: EditorTourKind) { pending = (k, Date()) }

    func startIfExpected(_ k: EditorTourKind) {
        guard let p = pending, p.kind == k, Date().timeIntervalSince(p.at) < 300 else { return }
        pending = nil
        step = 0
        withAnimation(styMotion(.easeInOut(duration: 0.25))) { running = k }
    }

    func end() {
        if let k = running { GettingStarted.shared.complete(k == .ink ? .ink : .markdown) }
        withAnimation(styMotion(.easeInOut(duration: 0.2))) { running = nil }
    }
}

private struct EditorTourPoint { let target: String?; let title: String; let text: String }

private let INK_TOUR: [EditorTourPoint] = [
    EditorTourPoint(target: "ink.rail", title: "Your tools",
                    text: "Pens, highlighter, eraser, lasso, shapes, text boxes and more. Tap the tool in use again for its colours and widths. Settings, Toolbar sets which tools sit here."),
    EditorTourPoint(target: nil, title: "Two pen gestures",
                    text: "Hold the pen still at the end of a line or shape to draw it clean. Scribble back and forth over ink to erase it. Settings, Penmanship turns either off."),
    EditorTourPoint(target: "ink.rail", title: "Pick up what you wrote",
                    text: "Choose the lasso and draw a loop round some ink. Drag it to move it, or copy, duplicate or delete it from the bar that comes up."),
    EditorTourPoint(target: "ink.add", title: "Add to the page",
                    text: "Bring in a picture, a photo from the camera or a PDF."),
    EditorTourPoint(target: "ink.convert", title: "Your handwriting as text",
                    text: "Convert reads what you wrote into Markdown, on your atrium or on this device."),
    EditorTourPoint(target: "ink.zoom", title: "Zoom",
                    text: "Pinch, or use these. Fit to screen fills the screen with the page, edge to edge."),
    EditorTourPoint(target: "ink.pages", title: "Pages",
                    text: "Step through the pages, or see them all at once to move between them."),
    EditorTourPoint(target: "ink.converted", title: "Converted text",
                    text: "What your handwriting says, your highlights and this note's details. Drag it up to read more. The arrow tucks this bar away, and one arrow stays to bring it back."),
]

private let MARKDOWN_TOUR: [EditorTourPoint] = [
    EditorTourPoint(target: nil, title: "A Markdown note",
                    text: "Type as you would anywhere. Styli saves as you go, so there is nothing to save by hand."),
    EditorTourPoint(target: nil, title: "Three ways to see it",
                    text: "Document shows it formatted as you type, Markdown shows the plain text, and Read shows it finished. Pick one from the bar at the top, or from the menu on a phone."),
    EditorTourPoint(target: nil, title: "The format bar",
                    text: "While you type, the bar above the keyboard sets bold, italics, headings, lists, tables, code blocks and dividers. The square button above it puts the keyboard away."),
    EditorTourPoint(target: nil, title: "Recordings and folders",
                    text: "While you record, the mic at the top shows the live transcript and can attach the recording to this note. Back takes you to the Tabularium, and on a phone the arrow at the bottom left opens your folders."),
]

/// The tour's layer over an editor: the dim (with a hole round the part it is about), the card, Back, Next and Skip.
struct EditorTourOverlay: View {
    let kind: EditorTourKind
    @ObservedObject private var tour = EditorTour.shared
    @ObservedObject private var marks = TourState.shared

    private var points: [EditorTourPoint] { kind == .ink ? INK_TOUR : MARKDOWN_TOUR }

    var body: some View {
        if tour.running == kind, points.indices.contains(tour.step) {
            let p = points[tour.step]
            GeometryReader { g in
                let origin = g.frame(in: .global).origin
                let hole = p.target.flatMap { marks.frames[$0] }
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
                    card(p)
                        .padding(.horizontal, StySize.space4)
                        .padding(.top, g.safeAreaInsets.top + StySize.space3)
                        .padding(.bottom, g.safeAreaInsets.bottom + StySize.space4)
                        .frame(maxWidth: .infinity, maxHeight: .infinity, alignment: cardOnTop ? .top : .bottom)
                        .animation(styMotion(.spring(duration: 0.4)), value: cardOnTop)
                }
                .contentShape(Rectangle())
                .onTapGesture {} // the editor under the tour takes no touches while it runs
            }
            .ignoresSafeArea()
            .transition(.opacity)
        }
    }

    private func card(_ p: EditorTourPoint) -> some View {
        let last = tour.step == points.count - 1
        return VStack(alignment: .leading, spacing: StySize.space2) {
            Text(kind == .ink ? "The ink editor" : "The Markdown editor").font(StyType.caption).foregroundStyle(Sty.inkMuted)
            Text(p.title).font(StyType.heading).foregroundStyle(Sty.ink).accessibilityAddTraits(.isHeader)
            Text(p.text).font(StyType.body).foregroundStyle(Sty.inkMuted).fixedSize(horizontal: false, vertical: true)
            HStack(spacing: 6) {
                ForEach(points.indices, id: \.self) { i in
                    Capsule().fill(i == tour.step ? Sty.honey : (i < tour.step ? Sty.borderStrong : Sty.border))
                        .frame(width: i == tour.step ? 18 : 6, height: 6)
                }
                Spacer(minLength: StySize.space2)
                if !last {
                    Button("Skip") { tour.end() }
                        .font(StyType.ui).foregroundStyle(Sty.inkMuted).frame(minHeight: StySize.touch).padding(.horizontal, StySize.space2)
                }
                if tour.step > 0 {
                    Button("Back") { withAnimation(styMotion(.easeInOut(duration: 0.2))) { tour.step -= 1 } }
                        .font(StyType.ui).foregroundStyle(Sty.ink).frame(minHeight: StySize.touch).padding(.horizontal, StySize.space2)
                }
                Button(last ? "Done" : "Next") {
                    if last { tour.end() } else { withAnimation(styMotion(.easeInOut(duration: 0.2))) { tour.step += 1 } }
                }
                .buttonStyle(StyButtonStyle(primary: true))
            }
            .padding(.top, StySize.space2)
        }
        .padding(StySize.space5)
        .frame(maxWidth: 480, alignment: .leading)
        .stySurface(in: StyShape.lg, depth: .card)
        .animation(styMotion(.easeInOut(duration: 0.2)), value: tour.step)
        .accessibilityElement(children: .contain)
    }
}
