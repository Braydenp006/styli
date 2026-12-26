import SwiftUI

/// A floating glass card of rows at a button `btn`, its right edge in line with the button's: under it, or over it when
/// there is little room below. Too many rows scroll. A tap anywhere else closes it. `size` is the page's.
struct StyPopout<Rows: View>: View {
    let btn: CGRect
    let size: CGSize
    let close: () -> Void
    @ViewBuilder let rows: () -> Rows

    var body: some View {
        let below = size.height - btn.maxY - StySize.space2 * 2
        let above = btn.minY - StySize.space2 * 2
        let up = below < 260 && above > below
        let card = VStack(alignment: .leading, spacing: 0) { rows() }.padding(.vertical, StySize.space2)
        ZStack(alignment: .topTrailing) {
            Color.clear.contentShape(Rectangle()).ignoresSafeArea().onTapGesture(perform: close).accessibilityHidden(true)
            ViewThatFits(in: .vertical) { card; ScrollView { card } }
                .frame(width: 220, alignment: .leading)
                .styGlass(in: StyShape.lg)
                .frame(height: max(StySize.touch, up ? above : below), alignment: up ? .bottom : .top)
                .padding(.top, up ? StySize.space2 : btn.maxY + StySize.space2)
                .padding(.trailing, max(0, size.width - btn.maxX))
        }
        .frame(width: size.width, height: size.height, alignment: .topTrailing)
        .transition(.opacity)
    }
}

/// One row of a StyPopout. `on` marks the choice in use with a check.
struct StyPopoutRow: View {
    let text: String
    var on = false
    var enabled = true
    let go: () -> Void

    var body: some View {
        Button(action: go) {
            HStack(spacing: StySize.space2) {
                Text(text).font(StyType.body).foregroundStyle(enabled ? Sty.ink : Sty.inkMuted).multilineTextAlignment(.leading)
                Spacer(minLength: 0)
                if on { Image(systemName: "checkmark").font(StyType.ui.weight(.semibold)).foregroundStyle(Sty.honeyText) }
            }
            .padding(.horizontal, StySize.space4).frame(maxWidth: .infinity, minHeight: StySize.touch, alignment: .leading)
            .contentShape(Rectangle())
        }
        .buttonStyle(.plain).disabled(!enabled)
        .accessibilityAddTraits(on ? .isSelected : [])
    }
}
