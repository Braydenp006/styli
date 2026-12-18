// Untested: written on Linux, not yet built or run.
import StyliKit
import SwiftUI

/// The bar under the page: back a page, the map of the pages, next a page, and all the pages (PageBar.kt).
struct PageBar: View {
    @ObservedObject var controller: CanvasController

    var body: some View {
        // The container is always there so the pages are read even while the bar shows nothing.
        VStack(spacing: 0) {
            if controller.cells.count > 1 { bar }
        }
        .frame(maxWidth: .infinity)
        .background(Sty.bg)
        .task {
            while !Task.isCancelled {
                controller.refreshPages()
                try? await Task.sleep(for: .milliseconds(200))
            }
        }
    }

    private var bar: some View {
        HStack(spacing: 0) {
            IconBtn("Previous page", "M15 18l-6-6 6-6", enabled: controller.here > 0) { controller.showPage(controller.here - 1) }
            map
            IconBtn("Next page", "M9 18l6-6-6-6", enabled: controller.here < controller.cells.count - 1) { controller.showPage(controller.here + 1) }
            IconBtn("All pages", "M4 3h5a1 1 0 011 1v7a1 1 0 01-1 1H4a1 1 0 01-1-1V4a1 1 0 011-1zM15 3h5a1 1 0 011 1v7a1 1 0 01-1 1h-5a1 1 0 01-1-1V4a1 1 0 011-1zM4 15h5a1 1 0 011 1v4a1 1 0 01-1 1H4a1 1 0 01-1-1v-4a1 1 0 011-1zM15 15h5a1 1 0 011 1v4a1 1 0 01-1 1h-5a1 1 0 01-1-1v-4a1 1 0 011-1z") { controller.overview() }
        }
        .frame(maxWidth: .infinity)
        .frame(height: 44)
        .background(Sty.bg)
    }

    /// The pages seen as small pages on the grid; a tap goes to one.
    private var map: some View {
        let cells = controller.cells
        let minC = cells.map(\.col).min() ?? 0
        let maxC = cells.map(\.col).max() ?? 0
        let minR = cells.map(\.row).min() ?? 0
        let maxR = cells.map(\.row).max() ?? 0
        let cols = maxC - minC + 1
        let rows = maxR - minR + 1
        let slot: CGFloat = 28
        let k = min(1, 36 / (slot * CGFloat(rows)), 240 / (slot * CGFloat(cols)))
        let w = slot * CGFloat(cols) * k
        let h = slot * CGFloat(rows) * k
        let sw = w / CGFloat(cols)
        let sh = h / CGFloat(rows)
        return Canvas { ctx, _ in
            for (i, c) in cells.enumerated() {
                let pw = (c.landscape ? 0.9 : 0.68) * sw
                let ph = (c.landscape ? 0.68 : 0.9) * sh
                let x = CGFloat(c.col - minC) * sw + (sw - pw) / 2
                let y = CGFloat(c.row - minR) * sh + (sh - ph) / 2
                let path = Path(roundedRect: CGRect(x: x, y: y, width: pw, height: ph), cornerRadius: 3)
                ctx.fill(path, with: .color(i == controller.here ? Sty.honey : Sty.surface))
                ctx.stroke(path, with: .color(i == controller.here ? Sty.honeyText : Sty.borderStrong), lineWidth: 2)
            }
        }
        .frame(width: w, height: h)
        .contentShape(Rectangle())
        .onTapGesture(coordinateSpace: .local) { at in
            let col = Int(at.x / sw) + minC
            let row = Int(at.y / sh) + minR
            if let i = cells.firstIndex(where: { $0.col == col && $0.row == row }) { controller.showPage(i) }
        }
        .accessibilityLabel("Pages on the grid, \(controller.cells.count) pages")
        .padding(.horizontal, 12)
    }
}

/// How big the page is drawn, with the way back to the page fitting the screen or to all the pages (ZoomPill.kt).
/// It shows when the zoom is changed, and stays while the page is not at 100%.
struct ZoomPill: View {
    @ObservedObject var controller: CanvasController
    var onFull: (() -> Void)? = nil // full screen, offered while zoomed; nil when already full screen
    @State private var shown = false
    @State private var first = true
    @State private var hide: Task<Void, Never>?

    var body: some View {
        Group {
            if shown || controller.zoom != 100 {
                // Liquid glass with rounded-square corners, like the folders arrow; the labels shorten on a narrow page.
                ViewThatFits(in: .horizontal) { bar(fit: "Fit to screen", all: "Overview"); bar(fit: "Fit", all: "All") }
            }
        }
        .padding(16)
        .onChange(of: controller.zoom) { _, _ in
            // The first value is the one the canvas starts at, not a change.
            if first { first = false; return }
            shown = true
            hide?.cancel()
            hide = Task {
                try? await Task.sleep(for: .seconds(2.5))
                if !Task.isCancelled { shown = false }
            }
        }
    }

    private static let outer = RoundedRectangle(cornerRadius: 14, style: .continuous)
    private static let inner = RoundedRectangle(cornerRadius: 10, style: .continuous) // 14 less the 4 around it

    private func bar(fit: String, all: String) -> some View {
        HStack(spacing: 4) {
            Text("\(controller.zoom)%").font(StyType.ui).foregroundStyle(Sty.ink).monospacedDigit().padding(.trailing, 4).fixedSize()
            pill(fit, label: "Fit to screen") { controller.fitToScreen() }
            pill(all, label: "Overview") { controller.overview() }
            if let onFull {
                Button(action: onFull) {
                    SvgIcon(d: "M15 3h6v6M9 21H3v-6M21 3l-7 7M3 21l7-7").frame(width: 36, height: 36)
                        .background(Sty.surface.opacity(0.55), in: Self.inner).contentShape(Self.inner)
                }
                .buttonStyle(.plain).accessibilityLabel("Full screen")
            }
        }
        .padding(.leading, 16).padding(.trailing, 4).padding(.vertical, 4)
        .styGlass(in: Self.outer)
    }

    /// A button in the bar, rounded like the bar so the two corners run in step.
    private func pill(_ title: String, label: String, _ action: @escaping () -> Void) -> some View {
        Button(action: action) {
            Text(title).font(StyType.ui).foregroundStyle(Sty.ink).fixedSize()
                .padding(.horizontal, StySize.space3).frame(minHeight: 36)
                .background(Sty.surface.opacity(0.55), in: Self.inner)
                .contentShape(Self.inner)
        }
        .buttonStyle(.plain).accessibilityLabel(label)
    }
}
