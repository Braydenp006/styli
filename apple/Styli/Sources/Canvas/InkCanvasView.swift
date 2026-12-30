// Untested: written on Linux from InkCanvasView.kt; not compiled or run until it is built on a Mac.
import UIKit
import StyliKit

/// The model's stroke tool (pen, highlighter, dotted); InkCanvasView.Tool is the pen in your hand.

/// The drawing surface: every page of [notebook] on one scrolling, zooming surface. The pen (Apple Pencil) draws and edits with
/// [tool]; fingers scroll and zoom. Split by concern over CanvasDrawing, CanvasInput, CanvasSelection, CanvasGestures and CanvasText.
final class InkCanvasView: UIView {
    /// What the pen in your hand does.
    enum Tool { case pen, highlighter, eraserStroke, eraserPart, lasso, line, lineHighlighter, dotted, lineDotted, laser, text, table, shape, bucket, connector, chart }

    let notebook: Notebook

    // The view shows [notebook]'s current page (in memory only for now).

    /// The page the drawing and editing code is working on: the one being drawn, or the one under the pen.
    var active: PageModel
    var model: PageModel { active }

    /// The page the pen last went down on; every gesture belongs to it until the pen goes down on another.
    var work: PageModel

    /// The paper and orientation last chosen: empty cells are shown in it, and a page added or dropped there gets it.
    var emptyLook: PageSet

    /// The page being worked on.
    var page: PageSet { work.page }

    /// Called when the page being worked on changes (the pen went down on another, or one was added or taken back).
    var onPageChanged: (() -> Void)?

    /// Called with the zoom as a percentage of a page fitted to the screen (100 is fitted) whenever it changes.
    var onZoom: ((Int) -> Void)?
    var shownZoom = -1

    /// Called when the canvas changes the tool itself (a picture tapped selects it with the lasso).
    var onToolChanged: ((Tool) -> Void)?

    /// Called after anything on a page changed (for undo and redo buttons, and saving).
    var onChanged: (() -> Void)?

    /// Apple Pencil double-tap, as the S Pen's side button (PenButton.kt): the tool rail does the action the Settings chose
    /// and returns true, or returns false to leave the tap to the canvas's own handling below.
    var onPencilTap: (() -> Bool)?

    /// A double-tap on the page, in page coordinates, for the action Settings's Gestures chose.
    var onDoubleTap: ((Float, Float) -> Void)?
    var lastTapAt: TimeInterval = 0
    var lastTapX: CGFloat = 0
    var lastTapY: CGFloat = 0

    /// A scribble with the pen rubs out the strokes it crosses instead of being added (Settings's Gestures).
    var scribbleErase = true

    var previousTool: Tool = .pen
    var tool: Tool = .pen {
        didSet {
            if tool != oldValue { previousTool = oldValue }
            if tool != .text { finishText() }
            tabling = false
            charting = false
            addingBend = false
            selection.removeAll() // a selection only lives while the lasso is the tool
            cellSel = nil
            invalidate()
        }
    }

    var penColor: UInt32 = 0xFF00_0000
    var penWidth = 40 // 0.4 mm, in page units
    var highlighterColor: UInt32 = 0x99FF_EB3B // a see-through yellow, so the writing shows through
    var highlighterWidth = 400 // 4 mm

    /// The highlighter takes in the words of a PDF page instead of drawing over them (see CanvasPdfText.swift).
    var snapToText = true
    /// Where a text drag is, while one is going.
    let textSnap = PdfTextDrag()

    /// Hold the pen still at the end of a pen stroke and a line or shape is drawn clean (see [ShapeGeometry.Settings]).
    var penmanship = ShapeGeometry.Settings()
    var autoStraighten: Bool { penmanship.lines > 0 || penmanship.shapes > 0 }

    /// What the erasers may touch (all, ink only, highlights only or straight lines only).
    var eraseOnly: Set<EraseOnly> = [] // which kinds the erasers may touch (none ticked = everything)

    /// The eraser's reach on screen, so it feels the same at any zoom.
    let eraserPx = 10 * InkCanvasView.PX

    /// Points per page unit when a page is shown at its real size.
    // shortcut: UIKit gives no physical points-per-inch; 132 is every current iPad but the mini (163).
    let pxPerUnit = InkCanvasView.POINTS_PER_INCH / 2540.0

    // All the pages are on one scrolling surface. [vp] is the surface (scroll, zoom, edges); [geometry] is the
    // page being drawn or worked on seen through it, so the code that works on a page needs no idea where it is.
    var vp: PageGeometry
    var layout: NotebookLayout? // nil while a notebook holds an infinite canvas: that page alone
    var geometry: PageView
    var shownKey: [[Int]] = []

    // ---- Seen from afar (CanvasOverview.swift) ----
    /// The empty cell whose plus is showing: a tap on that plus adds a page there. Nil when no cell shows one.
    var plusCell: (Int, Int)?
    /// The pages ticked, while pages are being chosen for a PDF; nil otherwise.
    var choosing: [PageModel]?
    var chooseWhenSized = false
    /// Called whenever a page is ticked or unticked, or choosing starts or stops, so the screen can show how many are chosen.
    var onChosenChanged: (() -> Void)?

    /// Locks scrolling and zooming (fingers do nothing).
    var viewLocked = false

    /// Where the note should open (set before the view is first laid out); it is used once.
    var startView: ViewState?

    /// False on a cover, which is one file with no room for pictures.
    var allowPictures = true

    // The two layers, as on Android: the pages, and above them the stroke being drawn (so a pen move redraws only that).
    let pageLayer = PageLayerView()
    let liveLayer = LiveStrokeView()

    // ---- Caches, each keyed by ID and checked against the object it was made for (a change makes a new object) ----
    var placed: [String: Placed] = [:]
    var layouts: [String: (TextBox, TextRender.Layout)] = [:]
    var shapeLayouts: [String: (StyliKit.Shape, TextRender.Layout)] = [:]
    var cellLayouts: [String: TextRender.Layout] = [:]
    var fillPaths: [String: (Fill, CGPath)] = [:]
    var dottedPaths: [String: (Item, CGPath, CGRect)] = [:]
    let pictureImages: NSCache<NSString, UIImage> = { // decoded, a photo is tens of MB: the oldest go first, and iOS empties it when memory is short
        let c = NSCache<NSString, UIImage>()
        c.totalCostLimit = 256 << 20
        return c
    }()
    var toneSeen: [ObjectIdentifier: Bool] = [:] // how each page was last drawn: the caches above hold colours made for that
    var pageShots: [ObjectIdentifier: PageShot] = [:] // a small picture of each page seen from afar (CanvasDrawing.swift)
    var shotTick = 0 // counts uses of those pictures, so the least recently used goes first

    /// True when the app is in dark mode: the page is dark and black ink is drawn white (see [TextRender.tone]); stored colours never change.
    var darkPage = false {
        didSet {
            if darkPage == oldValue { return }
            clearCaches() // all drawn with the old colours
            invalidate()
        }
    }

    // ---- The pen ----
    var penTouch: UITouch? // shortcut: tracks one pen only, so a second pencil touch is ignored, as on Android
    var fingerDraws = false // a finger draws as the pen does, and two fingers move the page (Settings, Penmanship)
    var fingerPen: UITouch? // the finger that is drawing now, while fingerDraws
    var penSeenAt: TimeInterval = 0
    var eraserEnd = false // Android's S Pen eraser end; an Apple Pencil has none, so the double-tap switches tools instead
    var erasing = false
    var lassoing = false
    var lining = false
    var shaping = false
    var tabling = false
    var charting = false
    var textTapping = false
    var dotting = false
    var stroking = false // a pen or highlighter stroke is live (strokeId on Android)

    // What the stroke being drawn was made with, in case the tool is changed before the pen lifts.
    var strokePage: PageModel?
    var liveTool: StrokeTool = .pen
    var liveColor: UInt32 = 0xFF00_0000
    var liveWidth = 40

    // Auto-straightening. The pen's path so far (page units), and where it is being held still. After the hold
    // the live stroke is cancelled and [snapped], the clean line or shape, is drawn on the page layer instead;
    // it follows the pen if it moves on, and becomes the stroke when the pen lifts.
    var drawn: [Pt] = []
    var predicted: [Pt] = []
    var liveDirtyRect: CGRect = .null // screen-space dirty tile for the live stroke so 120Hz moves only repaint the active area
    var drawStartMs: TimeInterval = 0
    let hold = ShapeGeometry.HoldTracker()
    var snapped: [Pt]?
    var holdCheck: DispatchWorkItem?

    // ---- Lines ----
    var lineStartX: Float = 0
    var lineStartY: Float = 0
    var lineStartMs: TimeInterval = 0
    var lineEnd: (Float, Float) = (0, 0)
    var lineHl = false
    var lineDotted = false
    var lineAngle = false

    // ---- Shapes: pick a premade shape, drag out its box; the lasso then moves, resizes, turns and styles it, and the text tool types inside it. ----
    var shapePreset = ShapePreset.rectangle
    var shapeFromX: Float = 0, shapeFromY: Float = 0, shapeToX: Float = 0, shapeToY: Float = 0
    var editShape: StyliKit.Shape? // the shape whose text is being typed
    /// The shape being reshaped by a handle, as it would be now (saved when the pen lifts), and as it was when the drag began.
    var shapePreview: StyliKit.Shape?
    var shapeBase: StyliKit.Shape?
    var geoIndex = 0 // which corner a drag has hold of
    /// Lines to draw while something snaps (page units); empty otherwise.
    var guides: [ShapeEdit.Guide] = []

    // ---- Laser, ruler, paint bucket and connectors (CanvasTools.swift) ----
    var lasering = false
    let laserTrail = LaserTrail()
    /// The ruler, or nil when it is hidden. It is not saved and not synced.
    var ruler: Ruler?
    /// What the ruler's edges measure.
    var rulerUnits = RulerUnits.metric { didSet { invalidate() } }
    var rulerFingers: [UITouch] = [] // the fingers holding the ruler (up to two)
    var rulerLast: [ObjectIdentifier: CGPoint] = [:]
    var ruling = false // a line is being drawn along the ruler's edge...
    var rulerSide = 0 // ...this one
    /// The colour poured; zero alpha empties what is tapped.
    var bucketColor: UInt32 = 0x99FF_EB3B
    /// Gaps up to this big (page units, 1 mm) in the lines round an area do not let the paint out.
    var bucketGap: Float = 100
    var bucketing = false
    var bucketX: Float = 0, bucketY: Float = 0
    var connecting = false
    var connectFrom: (Float, Float) = (0, 0)
    var connectTo: (Float, Float) = (0, 0)
    /// The heads and route of the next connector, and whether its ends stick to an exact spot on a shape (false) or aim at the other end (true).
    var connectorFromHead = Arrowhead.none
    var connectorToHead = Arrowhead.filled
    var connectorRoute = Route.straight
    var connectAuto = false
    /// The connector being reshaped by a handle, as it would be now (saved when the pen lifts), and as it was when the drag began.
    var connPreview: Connector?
    var connBase: Connector?
    var connViaIndex = 0 // which bend point a drag has hold of
    var lastVia = 0 // the bend point last touched or added, which "remove" takes away
    /// Is the next tap on the connector (selected on its own) going to add a bend point there?
    var addingBend = false

    // ---- Tables ----
    /// How many rows and columns the next table has (1 to [Table.MAX_LINES]).
    var tableRows = 3 { didSet { tableRows = min(max(tableRows, 1), StyliKit.Table.MAX_LINES) } }
    var tableCols = 3 { didSet { tableCols = min(max(tableCols, 1), StyliKit.Table.MAX_LINES) } }
    var tableFromX: Float = 0, tableFromY: Float = 0, tableToX: Float = 0, tableToY: Float = 0
    /// Asks for the table's data window (not ported yet: the screen gets the table).
    var onTableEdit: ((StyliKit.Table) -> Void)?

    // ---- Charts: drag out a box with the Chart tool, then type the data in a grid (the screen shows it). ----
    var chartFromX: Float = 0, chartFromY: Float = 0, chartToX: Float = 0, chartToY: Float = 0
    var chartPage: PageModel // the page the box was dragged on
    /// Asks for the data grid: the chart to edit, and whether it is new (not on the page yet, so Cancel leaves nothing behind).
    var onChartEdit: ((Chart, Bool) -> Void)?
    /// Told after every change to the pages, so an open chart window can follow its chart (see [chartNow]).
    var onModelChanged: (() -> Void)?
    /// Told after each time the pages are drawn (the selection may have moved on the screen).
    var onDrawn: (() -> Void)?

    // ---- Text ----
    /// What the next new box gets, and what the picker changes. Zero alpha: ordinary ink, no highlight.
    var textColor: UInt32 = 0
    var textHighlight: UInt32 = 0
    var editor: UITextView?
    var editBox: TextBox? // the box as edited; its ID is empty until it is added
    var editScale = 1.0 // the page's scale when the editor was made; it is zoomed by the ratio since
    var editIsNew = false
    var editFixedHeight: Float? // a shape's text: the editor keeps the shape's height
    var textHit: TextBox?
    var shapeHit: StyliKit.Shape?
    var tableHit: StyliKit.Table?
    var textDragging = false
    var textFromX: Float = 0, textFromY: Float = 0, textToX: Float = 0, textToY: Float = 0

    // ---- Lasso: draw a loop round strokes, then drag inside the box to move or a corner to resize. ----
    enum Drag { case loop, move, resize, rotate, line, shapeVertex, shapeCorner, chartSize, connFrom, connTo, connBend, connVia, add, crop }
    var selection = Set<String>()
    var drag = Drag.loop
    var loop: [Float] = [] // page units: x0, y0, x1, y1, ...
    var dragStartX = 0.0
    var dragStartY = 0.0
    var dragCorner = 0
    // Stretching a chart on its own by a corner: its width and height change apart and its text keeps its size (see Chart.stretched).
    var chartBase: Chart? // as it was when the drag began
    var chartPreview: Chart? // as it would be now
    var chartCorner = 0 // the chart's own corner being dragged (0 top left, 1 top right, 2 bottom left, 3 bottom right)
    var dragBox: Quad? // the selection's frame when the drag began
    var dragMap: Affine? // the move or resize so far; the strokes are only changed when the pen lifts
    var lineBase: StyliKit.Table? // the table whose line is being dragged, as it was when the drag began
    var linePreview: StyliKit.Table? // and as it would be now (it is only saved when the pen lifts)
    var lineVertical = false
    var lineIndex = 0
    /// The cell last tapped on a table that is selected on its own: (row, column).
    var cellSel: (Int, Int)?
    /// Draw the selection's outline, the lasso loop and the text box being dragged out as solid lines, not dashed.
    var solidOutline = false { didSet { invalidate() } }

    // ---- Fingers: scroll and zoom ----
    // The pen draws and fingers move the page. A finger that lands while the pen is near, or that is as wide as a
    // palm, is ignored until every finger lifts; see [PalmGuard] for the rules.
    var fingers: [UITouch] = []
    var gestureActive = false
    let palm = PalmGuard(PalmGuard.palmPx(Float(InkCanvasView.POINTS_PER_INCH))) // touch sizes are in points here
    var palmHeld = false // a palm landed: no finger moves the page until every finger lifts (gestureActive stays off on Android)
    var palmLifted = false // a finger of the gesture was cancelled (taken for a palm): no tap, no glide
    // Where the view was when the finger gesture began, so a palm's slide can be put back.
    var palmView: PageGeometry?
    var palmScale = 0.0
    var palmTx = 0.0
    var palmTy = 0.0
    var lastX: CGFloat = 0
    var lastY: CGFloat = 0
    var lastSpan: CGFloat = 0
    var slid = 0.0
    var moveTotal = 0.0
    var pinched = false
    var velocity: [(TimeInterval, CGFloat, CGFloat)] = [] // recent (time, x, y) of the fingers' middle: VelocityTracker
    var glide: Fling?
    var glideLanded = false
    var animator: CanvasAnimator? // a settle or a fly (snapAnim on Android)
    var glideLink: CADisplayLink?
    var glideAt: CFTimeInterval = 0
    var flyTarget: PageModel?
    // The edge scroll while the pen drags a selection: where the pen last was on the screen, and when it last pushed (lassoScroll on Android).
    var lassoLink: CADisplayLink?
    var lassoTick: CFTimeInterval = 0
    var lassoX: CGFloat = 0
    var lassoY: CGFloat = 0
    // Locked scrolling: the grid holds the scroll to one cell's row or column (ScrollMode on Android).
    var scrollMode: ScrollMode = .grid { didSet { stopGlide(); gridCell = nil; settle(); invalidate() } }
    var scrollIntensity = 1.0
    var gridCell: PageModel? // the cell the scroll is locked to: nil when it is free
    var gridAxis: GridAxis? // which way the finger went first: the scroll keeps to it
    var gridDx = 0.0 // the move so far, before the axis is known
    var gridDy = 0.0
    // Pulling past the end of the row or column: the finger's pull (screen points), and how far the surface is shown shifted.
    var pullX = 0.0
    var pullY = 0.0
    var pullDrawX = 0.0
    var pullDrawY = 0.0
    var pullReachedAt: CFTimeInterval = 0 // when the pull first reached a page's worth: 0 when unset
    var pullAnim: CanvasAnimator? // easing the surface back, or peeking the new page in
    let drop = DropState() // the eyedropper (CanvasEyedropper.swift)
    let crop = CropState() // cropping a picture (CanvasCrop.swift)
    let carrying = CarryState() // a page lifted from afar (CanvasCarry.swift)
    let clipPlacing = ClipPlacing() // a clip waiting for a tap (CanvasClip.swift)
    /// The saved clips. The screen gives every canvas the same shelf, so a clip made in one file can be put down in another.
    var shelf = ClipShelf()

    lazy var pencilInteraction = UIPencilInteraction()

    init(notebook: Notebook) {
        self.notebook = notebook
        active = notebook.current
        work = notebook.current
        emptyLook = notebook.current.page
        chartPage = notebook.current
        vp = PageGeometry(21000, 29700, false, pxPerUnit)
        geometry = PageView(vp, 0.0, 0.0, 21000, 29700, false)
        super.init(frame: .zero)
        isMultipleTouchEnabled = true
        backgroundColor = .clear
        pageLayer.owner = self
        liveLayer.owner = self
        for v in [pageLayer, liveLayer] as [UIView] {
            v.frame = bounds
            v.autoresizingMask = [.flexibleWidth, .flexibleHeight]
            v.isUserInteractionEnabled = false
            addSubview(v)
        }
        pencilInteraction.delegate = self
        addInteraction(pencilInteraction)
        // The pen in hover range (Apple Pencil hover, iPadOS 16.1 and later) tells [palm] that a finger landing now is the hand holding it.
        let hover = UIHoverGestureRecognizer(target: self, action: #selector(penHovered(_:)))
        hover.allowedTouchTypes = [NSNumber(value: UITouch.TouchType.pencil.rawValue)] // not a mouse or trackpad pointer
        hover.cancelsTouchesInView = false
        addGestureRecognizer(hover)
        NotificationCenter.default.addObserver(self, selector: #selector(appLeaves), name: Self.leaving, object: nil)
        rebuildLayout(true)
    }

    /// Posted just before everything is saved because the app goes to the background.
    static let leaving = Notification.Name("styli.leaving")
    @objc private func appLeaves() { finishText() }

    @available(*, unavailable)
    required init?(coder: NSCoder) { fatalError("init(coder:) is not used") }

    /// pageLayer.invalidate() on Android.
    func invalidate() { pageLayer.setNeedsDisplay() }

    /// Draws again only where the stroke [item], just added to [p] or rubbed out of it, is: the rest of a full page is not drawn over again each time the pen lifts.
    func invalidate(_ item: Item, on p: PageModel) {
        guard p === active, pullDrawX == 0, pullDrawY == 0 else { invalidate(); return }
        let b = item.box, w = Float(item.width)
        let l = sx(Double(b[0] - w)), t = sy(Double(b[1] - w)), r = sx(Double(b[2] + w)), btm = sy(Double(b[3] + w))
        pageLayer.setNeedsDisplay(CGRect(x: l, y: t, width: r - l, height: btm - t).insetBy(dx: -2, dy: -2))
    }

    func clearCaches() {
        placed.removeAll(); layouts.removeAll(); shapeLayouts.removeAll(); cellLayouts.removeAll(); dottedPaths.removeAll()
    }

    /// Tells the screen the zoom (Android throttled this to every 150 ms; SwiftUI copes with every frame's value).
    func tellZoom() { onZoom?(shownZoom) }

    func readingOrder() -> [PageModel] { notebook.readingOrder() }
    func highlightList() -> [HighlightRow] { notebook.highlightList() }

    /// Shows [p] fitted to the screen, making it the working page.
    func showPage(_ p: PageModel) { zoomIntoPage(p) }

    // ---- Pages and the surface ----

    /// The colour of [p]'s paper: the one set in its page settings, or white (the dark page in dark mode).
    func paperFill(_ p: PageModel) -> UInt32 { Paper.fill(p.page.color, darkPage) }

    /// Whether black ink is drawn white on [p]: when its paper is dark. A PDF page is a white picture whatever the paper says.
    func darkFor(_ p: PageModel) -> Bool { p.page.pdfPage == 0 && Paper.isDark(paperFill(p)) }

    /// [darkFor] the page being drawn.
    var inkDark: Bool { darkFor(active) }

    func tone(_ c: UInt32) -> UInt32 { TextRender.tone(c, inkDark) }

    /// Changes the working page's size, template or fixed-or-infinite (one undo step).
    func setPage(_ page: PageSet) {
        // A page's place in the grid is not part of its size and look: keep it.
        var p = page
        p.col = work.page.col; p.row = work.page.row; p.pdfPage = work.page.pdfPage
        _ = work.setPage(p)
        if !page.infinite { emptyLook = page }
        rebuildLayout(false)
        onChanged?()
    }

    /// The PDFs of this note that pages are drawn on (0 is source.pdf).
    func pdfSources() -> Set<Int> { Set(notebook.pages.filter { $0.page.pdfPage > 0 }.map { Int($0.page.pdfSource) }) }

    /// The pages (from 1) of this note's PDF number `source` that some page is drawn on.
    func pdfPagesOf(_ source: Int) -> Set<Int> { Set(notebook.pages.filter { $0.page.pdfPage > 0 && Int($0.page.pdfSource) == source }.map { Int($0.page.pdfPage) }) }

    /// InkCanvasView.kt's liftPdfInk (E3): every page drawn on PDF `source` whose PDF page has handwriting (`found`, one entry per
    /// PDF page) is drawn on PDF `clean` from now on, with the strokes added, sized to the page. One undo step per page. Returns
    /// how many pages changed.
    func liftPdfInk(_ source: Int, _ clean: Int, _ found: [(size: (Int, Int), strokes: [LiftedStroke])]) -> Int {
        var n = 0
        for p in notebook.pages {
            let k = Int(p.page.pdfPage)
            guard k > 0, Int(p.page.pdfSource) == source, k <= found.count else { continue }
            let (size, strokes) = found[k - 1]
            if strokes.isEmpty { continue }
            // The PDF page is drawn to fill the page: its strokes are stretched the same way.
            let sx: Float = size.0 > 0 ? Float(p.page.width) / Float(size.0) : 1
            let sy: Float = size.1 > 0 ? Float(p.page.height) / Float(size.1) : 1
            let sw = (sx * sy).squareRoot()
            let fitted = strokes.map { s in LiftedStroke(s.tool, s.color, max(1, Int((Float(s.width) * sw).rounded())), s.pts.map { Pt($0.x * sx, $0.y * sy, $0.t, $0.p) }) }
            var to = p.page
            to.pdfSource = UInt32(clean)
            if p.liftInk(to, fitted) { n += 1 }
        }
        if n > 0 { changed(true) }
        return n
    }

    /// Gives every page of the notebook the paper and, unless it is a PDF page (which keeps its own size), the [page]'s size.
    func setAllPages(_ page: PageSet) {
        for p in notebook.pages {
            var b = page
            b.col = p.page.col; b.row = p.page.row; b.pdfPage = p.page.pdfPage; b.pdfSource = p.page.pdfSource
            if p.page.pdfPage > 0 { b.width = p.page.width; b.height = p.page.height; b.infinite = p.page.infinite }
            _ = p.setPage(b)
        }
        if !page.infinite { emptyLook = page }
        rebuildLayout(false)
        onChanged?()
    }

    func layoutKey() -> [[Int]] { notebook.pages.map { [Int($0.page.col), Int($0.page.row), Int($0.page.width), Int($0.page.height), $0.page.infinite ? 1 : 0] } }

    /// Makes [p] the page the code works on, with its place on the surface.
    func activate(_ p: PageModel) {
        active = p
        let (ox, oy) = layout?.origin(p) ?? (0.0, 0.0)
        geometry = PageView(vp, ox, oy, Int(p.page.width), Int(p.page.height), p.page.infinite)
    }

    /// Lays the pages out again (a page was added, taken back, or changed size). The view stays where it was
    /// unless [reset] (the screen's size changed): then the working page is fitted to the width.
    func rebuildLayout(_ reset: Bool) {
        stopGlide()
        let old = vp
        let pages = notebook.pages
        if pages.contains(where: { $0.page.infinite }) {
            // An infinite canvas has no edges to lay pages beside: it is shown alone.
            layout = nil
            vp = PageGeometry(Int(work.page.width), Int(work.page.height), work.page.infinite, pxPerUnit)
        } else {
            let l = NotebookLayout(pages, refW: Int(emptyLook.width), refH: Int(emptyLook.height))
            layout = l
            vp = PageGeometry(l.worldW, l.worldH, false, pxPerUnit, startW: l.firstColW, endW: l.lastColW, startH: l.firstRowH, endH: l.lastRowH)
        }
        vp.fit(Int(bounds.width), Int(bounds.height), fitW: max(1, Int(work.page.width)))
        if !reset && old.infinite == vp.infinite { vp.restore(old) }
        shownKey = layoutKey()
        activate(work)
        invalidate()
    }

    private var laidOutSize = CGSize.zero

    /// onSizeChanged on Android.
    override func layoutSubviews() {
        super.layoutSubviews()
        if bounds.size == laidOutSize { return }
        laidOutSize = bounds.size
        rebuildLayout(true)
        if bounds.width > 0 && bounds.height > 0 {
            if let v = startView { applyView(v); startView = nil } // the first real size: go where the note was left
            showWorkPageIfLost()
            if chooseWhenSized { chooseWhenSized = false; if choosing != nil { overview() } } // choosing started before the view had a size
        }
    }

    /// A note must not open on bare surface: when nothing is under the middle of the screen the view is put on the page being worked on, fitted.
    func showWorkPageIfLost() {
        guard let l = layout else { return }
        if l.pageAt(vp.toPageX(Double(bounds.width) / 2), vp.toPageY(Double(bounds.height) / 2)) != nil { return }
        let s = vp.fitScale(max(1, Int(work.page.width)))
        let (ox, oy) = l.origin(work)
        func place(_ size: Double, _ view: Double, _ origin: Double) -> Double {
            size * s + 2 * PageGeometry.MARGIN <= view ? (view - size * s) / 2 - origin * s : PageGeometry.MARGIN - origin * s
        }
        vp.viewTo(s, place(Double(work.page.width), Double(bounds.width), ox), place(Double(work.page.height), Double(bounds.height), oy))
        invalidate()
    }

    /// How the note is zoomed and scrolled now, to be kept. Nil before the view has a size.
    func viewState() -> ViewState? {
        if bounds.width <= 0 || bounds.height <= 0 { return nil }
        let fit = vp.fitScale(max(1, Int(work.page.width)))
        if fit <= 0.0 { return nil }
        if let l = layout, l.pageAt(vp.toPageX(Double(bounds.width) / 2), vp.toPageY(Double(bounds.height) / 2)) == nil { return nil } // on bare surface: not worth keeping
        return ViewState(vp.scale / fit, vp.toPageX(0.0), vp.toPageY(0.0))
    }

    func applyView(_ v: ViewState) {
        stopGlide()
        let s = vp.fitScale(max(1, Int(work.page.width))) * v.zoom
        vp.viewTo(s, -v.left * s, -v.top * s)
        invalidate()
    }

    /// The pen went down on [p]: it is the working page now, and what belonged to the last one is let go.
    func becomeWork(_ p: PageModel) {
        selection.removeAll()
        cellSel = nil
        loop.removeAll()
        dragMap = nil
        work = p
        try? notebook.go(p)
        if layoutKey() != shownKey { rebuildLayout(false) } else { activate(p) } // a page was added or taken back
        onPageChanged?()
    }

    /// The page under the pen (or the closest one, in a gap) becomes the working page.
    func pickPage(_ sx: CGFloat, _ sy: CGFloat) {
        guard let l = layout else { return }
        let wx = vp.toPageX(Double(sx)), wy = vp.toPageY(Double(sy))
        let p = l.pageAt(wx, wy) ?? l.nearest(wx, wy)
        if p !== work { becomeWork(p) }
    }

    /// The page in the middle of the screen.
    func centrePage() -> PageModel? { layout?.nearest(vp.toPageX(Double(bounds.width) / 2), vp.toPageY(Double(bounds.height) / 2)) }

    // ---- Undo ----

    var canUndo: Bool { work.canUndo }
    var canRedo: Bool { work.canRedo }

    func undo() {
        finishText()
        // A page added and left untouched goes away with the undo; anything else undoes a step.
        if !model.canUndo && notebook.removeMade() {
            if !notebook.pages.contains(where: { $0 === work }) { becomeWork(notebook.current) } else { try? notebook.go(work); rebuildLayout(false) }
            invalidate()
            onChanged?()
        } else { changed(model.undo()) }
    }

    func redo() { finishText(); changed(model.redo()) }

    func changed(_ did: Bool) {
        if !did { return }
        let all = notebook.pages
        // The paths of strokes that are gone are let go once there are more paths than strokes: looking up every stroke of a long notebook takes a while.
        if placed.count + dottedPaths.count > all.reduce(0, { $0 + $1.items.count }) {
            let itemIds = Set(all.flatMap { p in p.items.map { $0.id } })
            placed = placed.filter { itemIds.contains($0.key) }
            dottedPaths = dottedPaths.filter { itemIds.contains($0.key) }
        }
        let textIds = Set(all.flatMap { p in p.texts.map { $0.id } })
        layouts = layouts.filter { textIds.contains($0.key) }
        if !selection.isEmpty { selection.formIntersection(model.order + model.highlights.map { $0.id }) }
        let fillIds = Set(all.flatMap { p in p.fills.map { $0.id } })
        fillPaths = fillPaths.filter { fillIds.contains($0.key) }
        let shapeIds = Set(all.flatMap { p in p.shapes.map { $0.id } })
        shapeLayouts = shapeLayouts.filter { shapeIds.contains($0.key) }
        if let cell = cellSel, !(lineTable().map { cell.0 < $0.rows && cell.1 < $0.cols } ?? false) { cellSel = nil }
        if layoutKey() != shownKey { rebuildLayout(false) } // an undo or redo of a size change
        invalidate()
        onChanged?()
        onModelChanged?()
    }

    // ---- Pictures: the file's bytes are in the notebook's store ----

    /// The drawable picture for a file; decoded again if it is not cached. Nil if the file is gone or unreadable.
    func pictureImage(_ sha: String) -> UIImage? {
        if let i = pictureImages.object(forKey: sha as NSString) { return i }
        guard let data = notebook.pictureFiles.get(sha), let img = UIImage(data: data) else { return nil }
        keepPicture(sha, img)
        return img
    }

    private func keepPicture(_ sha: String, _ img: UIImage) {
        pictureImages.setObject(img, forKey: sha as NSString, cost: (img.cgImage?.width ?? 0) * (img.cgImage?.height ?? 0) * 4)
    }

    /// Puts a picture on the working page from the bytes of a picked file ([ext] names its kind): 60% of the page's
    /// width across, centred on the part of the page in view. One undo step. False if the bytes are not a picture or too big.
    @discardableResult
    func insertPicture(_ data: Data, _ ext: String) -> Bool {
        if !allowPictures || data.count > PictureStore.MAX_BYTES { return false }
        guard let img = UIImage(data: data), let cg = img.cgImage else { return false }
        finishText()
        let sha = notebook.pictureFiles.put(data)
        keepPicture(sha, img)
        let pw = Float(work.page.width), ph = Float(work.page.height)
        // The middle of the screen, kept on the page: where the picture lands when the page is only partly in view.
        let cx = min(max(Float(geometry.toPageX(Double(bounds.width) / 2)), 0), pw)
        let cy = min(max(Float(geometry.toPageY(Double(bounds.height) / 2)), 0), ph)
        let pic = work.addPicture { id in
            var p = Picture.placed(id, "\(sha).\(ext)", sha, cg.width, cg.height, pw, ph)
            p.x = cx - p.width / 2; p.y = cy - p.height / 2
            return p
        }
        changed(true)
        selectOnly(pic.id) // so it can be moved at once
        return true
    }

    /// Puts a chart made in the data grid on the page it was dragged on ([isNew]), or replaces the one with its ID. One undo step.
    func commitChart(_ chart: Chart, _ isNew: Bool) {
        finishText()
        let made: Chart? = isNew ? chartPage.addChart { id in var c = chart; c.id = id; return c } : nil
        if made == nil {
            // A chart that follows a table takes the table's numbers as they are now, not as they were when its window opened.
            let page = notebook.pages.first { $0.chartOf(chart.id) != nil } ?? model
            let src = chart.source
            let table = src.flatMap { s in page.tables.first { $0.id == s.table } }
            if let src, let table { _ = page.setChart(TableChart.fill(chart, table, src)) } else { _ = page.setChart(chart) }
        }
        changed(true)
        if let m = made, chartPage === work { selectOnly(m.id) } // so it can be moved at once
    }

    /// Asks for the data window of the table selected (or whose line is being edited). False if there is none.
    @discardableResult
    func editTableData() -> Bool {
        guard let t = lineTable() ?? (selection.count == 1 ? model.tableOf(selection.first!) : nil) else { return false }
        onTableEdit?(t)
        return true
    }

    /// Replaces the typed text, header row and alignments of table `id` on the working page: one undo step, and the charts
    /// that follow it change in it.
    func commitTableData(_ id: String, _ grid: [[String]], _ header: Bool, _ align: [Int]) {
        finishText()
        guard let t = model.tableOf(id) else { return }
        if model.setTable(t.withData(grid, header, align)) { changed(true) }
    }

    /// A new chart (not on the page yet: give it to the data window, then `commitChart`) that follows a block of table
    /// `id`'s cells, below the table. Nil if the block is under 2 by 2.
    func chartFromTable(_ id: String, _ row: Int, _ col: Int, _ rows: Int, _ cols: Int, _ seriesInRows: Bool) -> Chart? {
        guard let t = model.tableOf(id) else { return nil }
        var w = max(t.width, 6000)
        if !geometry.infinite { w = min(w, max(3000, Float(geometry.pageW) - t.x - 200)) }
        let base = Chart("", .bar, t.x, t.y + t.height + 800, w, w * 0.62)
        let chart = TableChart.fill(base, t, ChartSource(id, row, col, rows, cols, seriesInRows))
        if chart.source == nil { return nil }
        chartPage = work
        return chart
    }

    /// The chart with this ID as it is now, on whichever page it is.
    func chartNow(_ id: String) -> Chart? { notebook.pages.lazy.compactMap { $0.chartOf(id) }.first }

    /// Asks for the data grid for the chart selected on its own. False if there is none.
    func editChart() -> Bool {
        guard selection.count == 1, let chart = model.chartOf(selection.first!) else { return false }
        onChartEdit?(chart, false)
        return true
    }

    func selectOnly(_ id: String) {
        tool = .lasso // a selection only lives while the lasso is the tool, and setting it clears the old one
        onToolChanged?(.lasso)
        selection.insert(id)
        invalidate()
    }

    // ---- Constants (the companion object). Android sizes in pixels are SM-P620 pixels; [PX] turns one into points. ----

    /// One Android pixel on the SM-P620 (density 1.5) in iOS points. shortcut: one fixed ratio, not measured per device.
    static let PX: CGFloat = 1 / 1.5
    static let POINTS_PER_INCH = 132.0
    static let HANDLE_PX: CGFloat = 36 * PX
    static let ROTATE_STEM_PX: CGFloat = 56 * PX
    static let FINGER_TWO = 0.25 // seconds: a second finger this soon after the first makes the two a pan or pinch, not a line
    static let PEN_QUIET_MS = 1.5 // seconds: a finger tap this soon after the pen is taken for a palm
    static let MIN_CHART_W: Float = 3000 // a chart box at least 30 mm by 20 mm
    static let MIN_CHART_H: Float = 2000
    static let TAP_PX: CGFloat = 10 * PX // a touch that moved less than this on screen is a tap
    static let GRID_MIN_PERCENT = 90
    static let GRID_MAX_PERCENT = 105 // above this the scroll is free again
    static let PULL_SHIFT = 0.4 // the share of a pull past an end that the surface follows
    static let PULL_HOLD = 0.4 // seconds a pull past an end is held before letting go adds a page
    static let PEEK = 0.12 // the share of the screen the new page peeks in from the edge
    static let AXIS_SLOP_PX: Double = 6 * Double(PX) // a move shorter than this does not yet say which way the finger goes
    static let ZOOMED_OUT_PERCENT = 90 // below this the pages are seen from afar, and a tap on one zooms into it
    static let SLIDE_MIN_PX: CGFloat = 8 * PX // a finger gesture that moved sideways less than this does not settle onto a page
    static let TEXT_MIN_WIDTH: Float = 1000 // a dragged box narrower than 10 mm is not a box
    static let TEXT_SIZE: Float = 400 // text 4 mm high
    static let CORNER_INSET_PX: CGFloat = 26 * PX // a rectangle's corner-radius handle sits this far in from the corner
    static let SNAP_PX: CGFloat = 24 * PX
    static let BEND_REACH_PX: CGFloat = 80 * PX // a tap this close (on screen) to a connector's line adds a bend point on it
    static let SHAPE_MIN: Float = 300 // a dragged shape smaller than 3 mm either way is not one
    static let SHAPE_PAD: Float = 200 // room between a shape's edge and its text, 2 mm
}

/// Which way a locked scroll goes: along a row ([h]) or a column ([v]).
enum GridAxis { case h, v }

/// The pages' layer: everything but the live stroke. Its draw is [InkCanvasView.drawPageLayer].
final class PageLayerView: UIView {
    weak var owner: InkCanvasView?
    override init(frame: CGRect) { super.init(frame: frame); isOpaque = true; contentMode = .redraw }
    @available(*, unavailable)
    required init?(coder: NSCoder) { fatalError("init(coder:) is not used") }
    override func draw(_ rect: CGRect) {
        guard let ctx = UIGraphicsGetCurrentContext(), let o = owner else { return }
        o.drawPageLayer(ctx, rect)
    }
}

/// The stroke being drawn, on its own layer so a pen move redraws only it (InProgressStrokesView on Android).
final class LiveStrokeView: UIView {
    weak var owner: InkCanvasView?
    override init(frame: CGRect) { super.init(frame: frame); isOpaque = false; backgroundColor = .clear; contentMode = .redraw }
    @available(*, unavailable)
    required init?(coder: NSCoder) { fatalError("init(coder:) is not used") }
    override func draw(_ rect: CGRect) {
        guard let ctx = UIGraphicsGetCurrentContext(), let o = owner else { return }
        o.drawLiveStroke(ctx)
    }
}
