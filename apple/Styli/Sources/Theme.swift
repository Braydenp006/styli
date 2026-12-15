import SwiftUI
import StyliKit
import UIKit

// The tokens of design/tokens.json, as StyliTheme.kt has them for Android. Mirror the tokens, never invent: a value
// here that is not in tokens.json is a bug. Colours follow the system light or dark setting by themselves.

/// One colour token: its light and dark values, written as in tokens.json (#RRGGBB or #RRGGBBAA).
private func token(_ light: UInt32, _ dark: UInt32, alpha: Bool = false) -> Color {
    func ui(_ v: UInt32) -> UIColor {
        // tokens.json writes the alpha last (#RRGGBBAA); an opaque token has no alpha byte.
        let (r, g, b, a) = alpha ? ((v >> 24) & 0xFF, (v >> 16) & 0xFF, (v >> 8) & 0xFF, v & 0xFF) : ((v >> 16) & 0xFF, (v >> 8) & 0xFF, v & 0xFF, 0xFF)
        return UIColor(red: CGFloat(r) / 255, green: CGFloat(g) / 255, blue: CGFloat(b) / 255, alpha: CGFloat(a) / 255)
    }
    let l = ui(light), d = ui(dark)
    return Color(UIColor { $0.userInterfaceStyle == .dark ? d : l })
}

/// Colours (the `color` tokens that screens use).
enum Sty {
    /// `c` only while Increase Contrast is on, clear otherwise: hairline outlines are gone (decided 2026-12-15, the second
    /// time that day), depth comes from the soft shadows, and the outline comes back for those who need the contrast.
    static func contrastOnly(_ c: Color) -> Color {
        let u = UIColor(c)
        return Color(UIColor { StyA11y.outlines($0) ? u.resolvedColor(with: $0) : .clear })
    }
    static let edge = contrastOnly(border)               // a card's or field's outline, with Increase Contrast only
    static let bg = token(0xF6F1E7, 0x1A1713)            // bg
    static let surface = token(0xFFFDF8, 0x24201B)       // surface
    static let raise = token(0xFAF6EE, 0x2D2720)         // raise (button and control faces)
    static let sidebar = token(0xEDE5D5, 0x201C17)       // sidebar
    static let border = token(0xE2D9C6, 0x3A332A)        // border
    static let borderStrong = token(0x857760, 0x7A6E5C)  // border-strong
    static let ink = token(0x1E1B17, 0xF3ECDF)           // ink
    static let inkMuted = token(0x5C5346, 0xB8AD99)      // ink-muted
    static let honey = token(0xF2A20F, 0xF2A20F)         // honey (fill only)
    static let onHoney = token(0x1E1B17, 0x1E1B17)       // on-honey
    static let honeyText = token(0x975500, 0xF2A20F)     // honey-text
    static let honeyTint = token(0xF2A20F33, 0xF2A20F33, alpha: true) // honey-tint
    static let danger = token(0xA63A31, 0xE8695F)        // danger
    static let success = token(0x2E6B45, 0x8FD3A8)       // success
}

/// Spacing (space-1 to space-7), radius (radius-sm, -md, -lg, -pill) and the touch target, in points (CSS px).
enum StySize {
    static let space1: CGFloat = 4   // space-1
    static let space2: CGFloat = 8   // space-2
    static let space3: CGFloat = 12  // space-3
    static let space4: CGFloat = 16  // space-4
    static let space5: CGFloat = 24  // space-5
    static let space6: CGFloat = 32  // space-6
    static let space7: CGFloat = 48  // space-7
    static let radiusSm: CGFloat = 6     // radius-sm
    static let radiusMd: CGFloat = 10    // radius-md
    static let radiusLg: CGFloat = 16    // radius-lg
    static let radiusPill: CGFloat = 999 // radius-pill
    static let touch: CGFloat = 44   // touch targets (DESIGN-SYSTEM.md, Spacing)
}

/// Motion that follows Reduce Motion (DESIGN-SYSTEM.md, motion): with it on, nil, so the change is instant instead of a
/// slide or a spring. Wrap every animation that moves something: `withAnimation(styMotion(.spring(duration: 0.3)))`.
func styMotion(_ animation: Animation?) -> Animation? { StyA11y.calm ? nil : animation }

/// The app's own accessibility settings (Settings, Accessibility), kept on this device. Each follows the system until set.
enum StyA11y {
    static let outlinesKey = "a11yOutlines" // "", "on" or "off"
    static let motionKey = "a11yMotion" // "", "reduce" or "full"

    /// Hairline outlines on buttons, fields and cards: with Increase Contrast, unless set here.
    static func outlines(_ traits: UITraitCollection) -> Bool {
        switch UserDefaults.standard.string(forKey: outlinesKey) {
        case "on": return true
        case "off": return false
        default: return traits.accessibilityContrast == .high
        }
    }

    /// Less motion: with the system's Reduce Motion, unless set here.
    static var calm: Bool {
        switch UserDefaults.standard.string(forKey: motionKey) {
        case "reduce": return true
        case "full": return false
        default: return UIAccessibility.isReduceMotionEnabled
        }
    }
}

/// Squircles: `.continuous` is iOS's corner that eases into the edge (DESIGN-SYSTEM.md, Shape).
enum StyShape {
    static let md = RoundedRectangle(cornerRadius: StySize.radiusMd, style: .continuous)
    static let lg = RoundedRectangle(cornerRadius: StySize.radiusLg, style: .continuous)
}

/// Type styles (the `type` tokens), scaled with the person's text size (Dynamic Type). Marcellus and Inter are bundled in
/// Resources/Fonts and listed under UIAppFonts (project.yml); JetBrains Mono is not, so code falls back to Menlo.
enum StyType {
    static let display = Font.custom("Marcellus", size: 40, relativeTo: .largeTitle)               // display, 40/44
    static let title = Font.custom("Marcellus", size: 32, relativeTo: .title)                      // title, 32/38
    static let heading = Font.custom("Marcellus", size: 22, relativeTo: .title2)                   // heading, 22/28
    static let body = Font.custom("Inter", size: 15, relativeTo: .body)                          // body, 15/24
    static let bodyStrong = Font.custom("Inter", size: 15, relativeTo: .body).weight(.semibold)  // body-strong, 15/24
    static let ui = Font.custom("Inter", size: 14, relativeTo: .callout).weight(.medium)         // ui, 14/20
    static let small = Font.custom("Inter", size: 13, relativeTo: .footnote)                     // small, 13/18
    static let caption = Font.custom("Inter", size: 12, relativeTo: .caption).weight(.medium)    // caption, 12/16
    static let code = Font.custom("Menlo", size: 13, relativeTo: .footnote)                      // code, 13/20
}

// MARK: Shared pieces built only from the tokens (the Kotlin app's Buttons.kt and card styling, in small).

/// A button's words that change (Pause and Resume): it keeps the width of the longest of them, so the button and what
/// sits beside it never shift when the words change.
struct SteadyText: View {
    let text: String
    let all: [String]
    init(_ text: String, all: [String]) { self.text = text; self.all = all }

    var body: some View {
        ZStack {
            ForEach(all, id: \.self) { Text($0).hidden() }
            Text(text)
        }
        .lineLimit(1).fixedSize()
        .accessibilityElement(children: .ignore).accessibilityLabel(text)
    }
}

/// A button: `primary` is the honey one (at most one per screen), otherwise a bordered one on `surface`. Both have depth
/// (DESIGN-SYSTEM.md, Visual foundations): a face lit from above, the raised shadow and a light top edge, so a button
/// reads as something to press; pressing lowers it into the page.
struct StyButtonStyle: ButtonStyle {
    var primary = false
    @Environment(\.isEnabled) private var enabled

    func makeBody(configuration: Configuration) -> some View {
        let pressed = configuration.isPressed
        return configuration.label
            .font(StyType.ui)
            .foregroundStyle(primary ? Sty.onHoney : Sty.ink)
            .padding(.horizontal, StySize.space4)
            .frame(minHeight: StySize.touch)
            .stySoft(in: StyShape.md, fill: primary ? Sty.honey : Sty.raise, edge: primary ? Sty.honeyText : Sty.borderStrong, sunk: pressed)
            .opacity(enabled ? 1 : 0.5)
            .offset(y: pressed ? 1 : 0)
            .animation(styMotion(pressed ? nil : .spring(duration: 0.25)), value: pressed) // down at once under the finger; only the release springs
            .contentShape(StyShape.md)
    }
}

/// The light on Styli's raised things: white that fades down a face, strongest at the top. Light and dark are tuned apart,
/// since white over a dark surface shows far more.
enum StySheen {
    private static func white(_ light: Double, _ dark: Double) -> Color {
        Color(UIColor { $0.userInterfaceStyle == .dark ? UIColor(white: 1, alpha: dark) : UIColor(white: 1, alpha: light) })
    }

    /// A button's or a row's face: lit at the top, gone by the middle; less light while pressed.
    static func face(pressed: Bool = false) -> LinearGradient {
        LinearGradient(colors: [pressed ? white(0.12, 0.03) : white(0.38, 0.08), white(0, 0)], startPoint: .top, endPoint: .center)
    }

    /// A filled button's edge: bright along the top, fading out down the sides.
    static let rim = LinearGradient(colors: [white(0.55, 0.22), white(0, 0)], startPoint: .top, endPoint: .center)
}

/// Soft depth (tokens shadow-soft and shadow-sunk, DESIGN-SYSTEM.md): a flat face lifted by a faint shade straight below
/// (no light glow above-left since 2026-12-15: beside the shade it read as an outline), or sunk in while pressed, on or
/// picked. No gradients.
enum StySoft {
    private static func tone(_ light: UIColor, _ dark: UIColor) -> Color { Color(UIColor { $0.userInterfaceStyle == .dark ? dark : light }) }
    private static let wood = UIColor(red: 0x5A / 255.0, green: 0x3C / 255.0, blue: 0x20 / 255.0, alpha: 1)
    static let near = tone(wood.withAlphaComponent(0.20), UIColor(white: 0, alpha: 0.45))      // 0 1 3, #5A3C2033 / #00000073
    static let far = tone(wood.withAlphaComponent(0.15), UIColor(white: 0, alpha: 0.30))       // 0 4 10, #5A3C2026 / #0000004D
    static let sunkShade = tone(wood.withAlphaComponent(0.25), UIColor(white: 0, alpha: 0.65))
    static let sunkLit = tone(UIColor(white: 1, alpha: 0.91), UIColor(white: 1, alpha: 0.07))
}

extension View {
    /// A control's face: `raise` (or honey for the main button), raised softly with no hairline border (hairline only
    /// when Increase Contrast is on), or sunk in when `sunk`.
    func stySoft<S: InsettableShape>(in shape: S, fill: Color = Sty.raise, edge: Color = Sty.borderStrong, sunk: Bool = false) -> some View {
        self.overlay { shape.strokeBorder(Sty.contrastOnly(edge), lineWidth: 1) }
        .background {
            if sunk {
                shape.fill(fill.shadow(.inner(color: StySoft.sunkShade, radius: 2.5, x: 2, y: 2)).shadow(.inner(color: StySoft.sunkLit, radius: 2.5, x: -2, y: -2)))
            } else {
                shape.fill(fill).shadow(color: StySoft.near, radius: 1.5, x: 0, y: 1).shadow(color: StySoft.far, radius: 5, x: 0, y: 4)
            }
        }
    }

    /// A tile on the page (a row, a list item, a small card): `surface`, its `border` and the raised depth, with no gradient. `styCard` is the same at the large radius with padding.
    /// `depth` is raised for things that rest on the page, card for things that float, focal for a dialog.
    func stySurface<S: InsettableShape>(in shape: S, depth: Depth = .raised, border: Color = Sty.border) -> some View {
        self.background { shape.fill(Sty.surface) }
            .overlay { shape.strokeBorder(Sty.contrastOnly(border), lineWidth: 1) }
            .styDepth(depth, in: shape)
    }

    /// The same for the usual tile shape.
    func stySurface(border: Color = Sty.border) -> some View { stySurface(in: StyShape.md, border: border) }

    /// A resting card: `surface`, its `border` hairline and the raised depth (DESIGN-SYSTEM.md, Visual foundations).
    func styCard(padding: CGFloat = StySize.space5) -> some View {
        self.padding(padding)
            .frame(maxWidth: .infinity, alignment: .leading)
            .stySurface(in: StyShape.lg)
    }
}
