// Untested: written on Linux; not compiled until it is built on a Mac.
import SwiftUI

// What floats over content (DESIGN.md, iPhone layout): liquid glass on iOS 26, frosted glass with a shadow before it; and
// pop-ups as centred cards with a shadow, no bigger than what they hold.

extension View {
    /// Liquid glass in `shape` on iOS 26; before it, frosted glass with a hairline and the card's shadow. `tinted` washes
    /// the glass with the surface colour, so what it holds stays readable over any page; `interactive` lets the glass bend
    /// toward a finger, as a button's does — a container that is not one button (the section bar) passes false, so the
    /// glass does not warp the icons it carries.
    @ViewBuilder func styGlass<S: InsettableShape>(in shape: S, tinted: Bool = false, interactive: Bool = true) -> some View {
        if #available(iOS 26, *) {
            let glass: Glass = tinted ? .regular.tint(Sty.surface.opacity(0.45)) : .regular
            self.glassEffect(interactive ? glass.interactive() : glass, in: shape)
        } else {
            self.background(.ultraThinMaterial, in: shape)
                .background { shape.fill(Sty.surface.opacity(tinted ? 0.72 : 0.35)) }
                .overlay { shape.fill(StySheen.face()).allowsHitTesting(false) } // light across the top, like glass
                .overlay { shape.strokeBorder(Sty.edge, lineWidth: 1) }
                .overlay { shape.strokeBorder(StySheen.rim, lineWidth: 1).allowsHitTesting(false) }
                .styDepth(.card, in: shape)
        }
    }

    /// What was the round glass button: now the themed squircle like every other icon button (Brayden, Dec 19).
    func styGlassButton() -> some View { styThemedButton() }

    /// The app's themed squircle icon button (the bordered button's look): the touch size, raised paper with a firm edge.
    func styThemedButton() -> some View {
        frame(width: StySize.touch, height: StySize.touch)
            .stySoft(in: StyShape.md, fill: Sty.raise, edge: Sty.borderStrong, sunk: false)
            .contentShape(StyShape.md)
    }

    /// The honey button at a page's bottom right (a new note, a recording).
    func styHoneyFab() -> some View {
        let shape = RoundedRectangle(cornerRadius: 18, style: .continuous)
        return frame(width: 60, height: 60).background(Sty.honey, in: shape).styDepth(.card, in: shape)
    }

    /// Shows `content` as a floating dialog (usually a DialogCard) while `item` is set, centred over a dimmed screen.
    func styDialog<Item: Identifiable, C: View>(item: Binding<Item?>, @ViewBuilder content: @escaping (Item) -> C) -> some View {
        modifier(DialogHost(item: item, content: content))
    }

    /// The same for a yes-or-no state.
    func styDialog<C: View>(isPresented: Binding<Bool>, @ViewBuilder content: @escaping () -> C) -> some View {
        styDialog(item: Binding(get: { isPresented.wrappedValue ? ShownDialog() : nil }, set: { if $0 == nil { isPresented.wrappedValue = false } })) { _ in content() }
    }
}

private struct ShownDialog: Identifiable { var id: Int { 0 } }

/// Presents over everything (a full-screen cover, so the tab bar is covered too) with no slide: the cover's own animation
/// is turned off and the dim and the card fade and scale in instead.
private struct DialogHost<Item: Identifiable, C: View>: ViewModifier {
    @Binding var item: Item?
    let content: (Item) -> C
    @State private var shown: Item?

    func body(content base: Content) -> some View {
        base
            .onAppear { if item != nil { show(item) } }
            .onChange(of: item?.id) { show(item) }
            .fullScreenCover(item: Binding(get: { shown }, set: { if $0 == nil { show(nil); item = nil } })) { it in
                FloatingDialog(onCancel: { show(nil); item = nil }) { content(it) }
                    .presentationBackground(.clear)
            }
    }

    private func show(_ to: Item?) {
        var t = Transaction()
        t.disablesAnimations = true
        withTransaction(t) { shown = to }
    }
}

/// The dim behind a dialog and the dialog in the middle; a tap on the dim is Cancel.
private struct FloatingDialog<C: View>: View {
    let onCancel: () -> Void
    @ViewBuilder let content: () -> C
    @State private var on = false
    private var still: Bool { StyA11y.calm }

    var body: some View {
        ZStack {
            Color.black.opacity(on ? 0.3 : 0).ignoresSafeArea()
                .onTapGesture(perform: onCancel)
                .accessibilityAddTraits(.isButton).accessibilityLabel("Cancel")
            content()
                .padding(StySize.space4)
                .scaleEffect(on || still ? 1 : 0.94).opacity(on ? 1 : 0)
        }
        .onAppear { withAnimation(styMotion(.easeOut(duration: still ? 0.1 : 0.2))) { on = true } }
    }
}

/// A bottom card, sheet or control bar that merges into the bottom pill menu bar when the bar sits along the bottom.
/// Equality compares `id` only so SwiftUI's preference pass stays stable and does not reset child `@State` on every redraw.
struct BottomDockItem: Equatable {
    let id: String
    let slot: String
    let tinted: Bool
    let build: () -> AnyView

    init(id: String, slot: String = "", tinted: Bool = false, build: @escaping () -> AnyView) {
        self.id = id
        self.slot = slot.isEmpty ? id : slot
        self.tinted = tinted
        self.build = build
    }

    static func == (lhs: BottomDockItem, rhs: BottomDockItem) -> Bool { lhs.id == rhs.id }
}

struct BottomDockKey: PreferenceKey {
    static let defaultValue: BottomDockItem? = nil

    static func reduce(value: inout BottomDockItem?, nextValue: () -> BottomDockItem?) {
        if let next = nextValue() { value = next }
    }
}

private struct BottomBarDockedKey: EnvironmentKey { static let defaultValue = false }

extension EnvironmentValues {
    /// True while the section bar sits along the bottom (iPhone and iPad portrait), so bottom cards merge into its pill.
    var bottomBarDocked: Bool {
        get { self[BottomBarDockedKey.self] }
        set { self[BottomBarDockedKey.self] = newValue }
    }
}

private struct SideBarRoomKey: EnvironmentKey { static let defaultValue: CGFloat = 0 }

extension EnvironmentValues {
    /// The width the section bar takes while it stands at the left (landscape on a wide screen), 0 otherwise. A page that
    /// runs under the bar (the Nexus map) keeps its own head clear of it with this.
    var sideBarRoom: CGFloat {
        get { self[SideBarRoomKey.self] }
        set { self[SideBarRoomKey.self] = newValue }
    }
}

private struct StatusColumnKey: EnvironmentKey { static let defaultValue: CGFloat = 0 }

extension EnvironmentValues {
    /// The iPhone Duo keeps its clock and status icons in a column down the right edge of both screens, and the system
    /// keeps that whole edge out of the safe area. The app runs its pages under the column (AppShell) so the room below the
    /// icons is used; this is the column's width, which a page keeps its top rows (title, search, kinds) clear of. 0 on
    /// every other device, so nothing changes there.
    var statusColumn: CGFloat {
        get { self[StatusColumnKey.self] }
        set { self[StatusColumnKey.self] = newValue }
    }
}

/// The margin a corner button keeps from the screen's edges: the usual 16, and 24 on the Duo, whose screens have rounder
/// corners and run the page to the very edge.
func cornerMargin(_ statusColumn: CGFloat) -> CGFloat { statusColumn > 0 ? StySize.space5 : StySize.space4 }

private struct ScrollMinimizeKey: EnvironmentKey { static let defaultValue: (Bool) -> Void = { _ in } }

extension EnvironmentValues {
    /// Called while scrolling: true to tuck the bottom bars away, false to bring them back.
    var onScrollMinimize: (Bool) -> Void {
        get { self[ScrollMinimizeKey.self] }
        set { self[ScrollMinimizeKey.self] = newValue }
    }
}

extension View {
    /// Reports scroll direction on the view holding the scroll view, through `onScrollMinimize`.
    func styTrackScrollMinimize() -> some View {
        modifier(ScrollMinimizeTracker())
    }
}

/// Reads the scroll offset and reports tucking at the top, after going down past a margin, and back after coming up.
private struct ScrollMinimizeTracker: ViewModifier {
    @Environment(\.onScrollMinimize) private var onMinimize
    @State private var anchorY: CGFloat = 0

    @ViewBuilder func body(content: Content) -> some View {
        if #available(iOS 18, *) {
            content.onScrollGeometryChange(for: CGFloat.self, of: { geo in
                guard geo.containerSize.height > 0 else { return 0 }
                // Clamp to the scrollable range so rubber-band bounce at the bottom (or pulling on a short page)
                // never looks like scrolling down and then bouncing back up.
                let maxY = max(0, geo.contentSize.height + geo.contentInsets.top + geo.contentInsets.bottom - geo.containerSize.height)
                return min(max(geo.contentOffset.y + geo.contentInsets.top, 0), maxY)
            }) { oldY, newY in
                if newY <= 8 {
                    anchorY = newY; onMinimize(false)
                } else if newY - anchorY > 28 {
                    anchorY = newY; onMinimize(true)
                } else if anchorY - newY > 24 {
                    anchorY = newY; onMinimize(false)
                } else if (newY - oldY > 0 && newY < anchorY) || (newY - oldY < 0 && newY > anchorY) {
                    anchorY = oldY
                }
            }
        } else {
            content
        }
    }
}
