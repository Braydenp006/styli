import SwiftUI
import StyliKit
import UIKit

// The tokens of design/tokens.json, as StyliTheme.kt has them for Android. Mirror the tokens, never invent: a value
// here that is not in tokens.json is a bug. Colours follow the system light or dark setting by themselves.

/// Build a UIColor from #RRGGBB (or #RRGGBBAA when `alpha` is true).
private func rgb(_ v: UInt32, alpha: Bool = false) -> UIColor {
    let (r, g, b, a) = alpha ? ((v >> 24) & 0xFF, (v >> 16) & 0xFF, (v >> 8) & 0xFF, v & 0xFF) : ((v >> 16) & 0xFF, (v >> 8) & 0xFF, v & 0xFF, 0xFF)
    return UIColor(red: CGFloat(r) / 255, green: CGFloat(g) / 255, blue: CGFloat(b) / 255, alpha: CGFloat(a) / 255)
}

/// One colour token: its light and dark values, written as in tokens.json (#RRGGBB or #RRGGBBAA).
private func token(_ light: UInt32, _ dark: UInt32, alpha: Bool = false) -> Color {
    let l = rgb(light, alpha: alpha), d = rgb(dark, alpha: alpha)
    return Color(UIColor { $0.userInterfaceStyle == .dark ? d : l })
}

/// One complete light or dark palette (mirrors StyliTheme.kt's StyColors).
struct StyPalette {
    let bg, surface, raise, sidebar, border, borderStrong: UIColor
    let ink, inkMuted, honey, onHoney, honeyText, honeyTint: UIColor
    let danger: UIColor
}

/// One selectable colour scheme with hand-crafted light and dark palettes.
struct StyScheme: Identifiable {
    let id: String
    let name: String
    let light: StyPalette
    let dark: StyPalette
}

/// All built-in Roman-named colour schemes plus a user-customisable "Make your own" theme (Look and feel in Settings).
enum StyThemes {
    static let lightKey = "styliThemeLight"
    static let darkKey = "styliThemeDark"
    static let customRevKey = "styliThemeCustomRev"
    static let customId = "custom"

    static let all: [StyScheme] = [
        StyScheme(
            id: "honey", name: "Mel",
            light: StyPalette(
                bg: rgb(0xF6F1E7), surface: rgb(0xFFFDF8), raise: rgb(0xFAF6EE), sidebar: rgb(0xEDE5D5),
                border: rgb(0xE2D9C6), borderStrong: rgb(0x857760), ink: rgb(0x1E1B17), inkMuted: rgb(0x5C5346),
                honey: rgb(0xF2A20F), onHoney: rgb(0x1E1B17), honeyText: rgb(0x975500), honeyTint: rgb(0xF2A20F33, alpha: true),
                danger: rgb(0xA63A31)
            ),
            dark: StyPalette(
                bg: rgb(0x1A1713), surface: rgb(0x24201B), raise: rgb(0x2D2720), sidebar: rgb(0x201C17),
                border: rgb(0x3A332A), borderStrong: rgb(0x7A6E5C), ink: rgb(0xF3ECDF), inkMuted: rgb(0xB8AD99),
                honey: rgb(0xF2A20F), onHoney: rgb(0x1E1B17), honeyText: rgb(0xF2A20F), honeyTint: rgb(0xF2A20F33, alpha: true),
                danger: rgb(0xE8695F)
            )
        ),
        StyScheme(
            id: "monochrome", name: "Atramentum",
            light: StyPalette(
                bg: rgb(0xF7F5F0), surface: rgb(0xFFFFFF), raise: rgb(0xF3F0E9), sidebar: rgb(0xECE9E2),
                border: rgb(0xDDD8CE), borderStrong: rgb(0x7D776D), ink: rgb(0x1A1816), inkMuted: rgb(0x5D5850),
                honey: rgb(0x2B2620), onHoney: rgb(0xF7F5F0), honeyText: rgb(0x2B2620), honeyTint: rgb(0x1A181622, alpha: true),
                danger: rgb(0xA63A31)
            ),
            dark: StyPalette(
                bg: rgb(0x141311), surface: rgb(0x1E1C19), raise: rgb(0x282521), sidebar: rgb(0x1A1816),
                border: rgb(0x33302B), borderStrong: rgb(0x777168), ink: rgb(0xF4F1EB), inkMuted: rgb(0xAFA99E),
                honey: rgb(0xEAE3D5), onHoney: rgb(0x141311), honeyText: rgb(0xEAE3D5), honeyTint: rgb(0xEAE3D528, alpha: true),
                danger: rgb(0xE8695F)
            )
        ),
        StyScheme(
            id: "sage", name: "Oliva",
            light: StyPalette(
                bg: rgb(0xF2F6F1), surface: rgb(0xFCFEFB), raise: rgb(0xEDF3EC), sidebar: rgb(0xE5EDE3),
                border: rgb(0xD3DFD0), borderStrong: rgb(0x6B8068), ink: rgb(0x19221B), inkMuted: rgb(0x4F6052),
                honey: rgb(0x4E7A5B), onHoney: rgb(0xFFFFFF), honeyText: rgb(0x335C3F), honeyTint: rgb(0x4E7A5B29, alpha: true),
                danger: rgb(0xA63A31)
            ),
            dark: StyPalette(
                bg: rgb(0x111613), surface: rgb(0x1A211C), raise: rgb(0x222C25), sidebar: rgb(0x161C18),
                border: rgb(0x2C3830), borderStrong: rgb(0x627568), ink: rgb(0xEBF2EC), inkMuted: rgb(0xA4B5A7),
                honey: rgb(0x7FB68E), onHoney: rgb(0x0E1811), honeyText: rgb(0x8EC59D), honeyTint: rgb(0x7FB68E30, alpha: true),
                danger: rgb(0xE8695F)
            )
        ),
        StyScheme(
            id: "aegean", name: "Mare Nostrum",
            light: StyPalette(
                bg: rgb(0xF2F5FA), surface: rgb(0xFCFDFF), raise: rgb(0xECF1F8), sidebar: rgb(0xE4ECF5),
                border: rgb(0xD1DCEB), borderStrong: rgb(0x657992), ink: rgb(0x161E29), inkMuted: rgb(0x4D5D73),
                honey: rgb(0x2E6699), onHoney: rgb(0xFFFFFF), honeyText: rgb(0x1E4E7A), honeyTint: rgb(0x2E669926, alpha: true),
                danger: rgb(0xA63A31)
            ),
            dark: StyPalette(
                bg: rgb(0x0F141B), surface: rgb(0x18202A), raise: rgb(0x202A37), sidebar: rgb(0x141B24),
                border: rgb(0x293545), borderStrong: rgb(0x5F728A), ink: rgb(0xEAF0F7), inkMuted: rgb(0xA1B1C4),
                honey: rgb(0x64A3DB), onHoney: rgb(0x0B1622), honeyText: rgb(0x7BB5E8), honeyTint: rgb(0x64A3DB30, alpha: true),
                danger: rgb(0xE8695F)
            )
        ),
        StyScheme(
            id: "terracotta", name: "Terracotta",
            light: StyPalette(
                bg: rgb(0xFAF3EE), surface: rgb(0xFFFCF9), raise: rgb(0xF7ECE4), sidebar: rgb(0xF2E4DA),
                border: rgb(0xE5D2C5), borderStrong: rgb(0x8C6E5D), ink: rgb(0x241814), inkMuted: rgb(0x695046),
                honey: rgb(0xC45A3B), onHoney: rgb(0xFFFFFF), honeyText: rgb(0x963D22), honeyTint: rgb(0xC45A3B28, alpha: true),
                danger: rgb(0xA63A31)
            ),
            dark: StyPalette(
                bg: rgb(0x181210), surface: rgb(0x231A17), raise: rgb(0x2D211D), sidebar: rgb(0x1E1613),
                border: rgb(0x3A2B26), borderStrong: rgb(0x7D6359), ink: rgb(0xF6ECE7), inkMuted: rgb(0xBFA99E),
                honey: rgb(0xE37C5D), onHoney: rgb(0x210F09), honeyText: rgb(0xEC8F73), honeyTint: rgb(0xE37C5D30, alpha: true),
                danger: rgb(0xE8695F)
            )
        ),
        StyScheme(
            id: "lavender", name: "Purpura",
            light: StyPalette(
                bg: rgb(0xF6F3FA), surface: rgb(0xFDFCFF), raise: rgb(0xF1ECF8), sidebar: rgb(0xEBE4F4),
                border: rgb(0xDCD2EA), borderStrong: rgb(0x7A6A94), ink: rgb(0x1E1829), inkMuted: rgb(0x5A4E6E),
                honey: rgb(0x7554A8), onHoney: rgb(0xFFFFFF), honeyText: rgb(0x58388A), honeyTint: rgb(0x7554A826, alpha: true),
                danger: rgb(0xA63A31)
            ),
            dark: StyPalette(
                bg: rgb(0x15121A), surface: rgb(0x1F1B27), raise: rgb(0x282233), sidebar: rgb(0x1A1621),
                border: rgb(0x332B40), borderStrong: rgb(0x6F6185), ink: rgb(0xF2EEF8), inkMuted: rgb(0xB0A3C4),
                honey: rgb(0xA78BFA), onHoney: rgb(0x170F29), honeyText: rgb(0xB9A2FC), honeyTint: rgb(0xA78BFA30, alpha: true),
                danger: rgb(0xE8695F)
            )
        ),
        StyScheme(
            id: "sakura", name: "Rosa",
            light: StyPalette(
                bg: rgb(0xFAF3F5), surface: rgb(0xFFFCFD), raise: rgb(0xF7EBF0), sidebar: rgb(0xF3E4E8),
                border: rgb(0xE6D1D7), borderStrong: rgb(0x8C6B75), ink: rgb(0x24171B), inkMuted: rgb(0x694E56),
                honey: rgb(0xC45374), onHoney: rgb(0xFFFFFF), honeyText: rgb(0x963653), honeyTint: rgb(0xC4537426, alpha: true),
                danger: rgb(0xA63A31)
            ),
            dark: StyPalette(
                bg: rgb(0x181114), surface: rgb(0x23191D), raise: rgb(0x2D2025), sidebar: rgb(0x1E1518),
                border: rgb(0x3B2930), borderStrong: rgb(0x7E606B), ink: rgb(0xF7ECEF), inkMuted: rgb(0xC0A5AE),
                honey: rgb(0xE57A98), onHoney: rgb(0x240D15), honeyText: rgb(0xED90AA), honeyTint: rgb(0xE57A9830, alpha: true),
                danger: rgb(0xE8695F)
            )
        ),
        StyScheme(
            id: "pine", name: "Silva",
            light: StyPalette(
                bg: rgb(0xF1F6F5), surface: rgb(0xFCFFFE), raise: rgb(0xEAF2F0), sidebar: rgb(0xE2ECEA),
                border: rgb(0xCEDFDA), borderStrong: rgb(0x607D78), ink: rgb(0x14211F), inkMuted: rgb(0x49615D),
                honey: rgb(0x2B6E68), onHoney: rgb(0xFFFFFF), honeyText: rgb(0x1B524D), honeyTint: rgb(0x2B6E6826, alpha: true),
                danger: rgb(0xA63A31)
            ),
            dark: StyPalette(
                bg: rgb(0x0E1514), surface: rgb(0x16201F), raise: rgb(0x1E2B2A), sidebar: rgb(0x121B1A),
                border: rgb(0x263836), borderStrong: rgb(0x5A7572), ink: rgb(0xEAF3F2), inkMuted: rgb(0x9EB5B2),
                honey: rgb(0x52B2A8), onHoney: rgb(0x0A1B19), honeyText: rgb(0x6AC4BA), honeyTint: rgb(0x52B2A830, alpha: true),
                danger: rgb(0xE8695F)
            )
        ),
    ]

    static func customKey(_ slot: String, dark: Bool) -> String {
        "styliThemeCustom_\(dark ? "d" : "l")_\(slot)"
    }

    static func customRGB(_ slot: String, dark: Bool, fallback: UInt32) -> UInt32 {
        let key = customKey(slot, dark: dark)
        guard UserDefaults.standard.object(forKey: key) != nil else { return fallback }
        return UInt32(bitPattern: Int32(truncatingIfNeeded: UserDefaults.standard.integer(forKey: key))) & 0xFFFFFF
    }

    static func setCustomColor(_ slot: String, dark: Bool, color: Color) {
        let ui = UIColor(color)
        var r: CGFloat = 0, g: CGFloat = 0, b: CGFloat = 0, a: CGFloat = 0
        ui.getRed(&r, green: &g, blue: &b, alpha: &a)
        let val = (Int(round(min(max(r, 0), 1) * 255)) << 16)
            | (Int(round(min(max(g, 0), 1) * 255)) << 8)
            | Int(round(min(max(b, 0), 1) * 255))
        UserDefaults.standard.set(val, forKey: customKey(slot, dark: dark))
        UserDefaults.standard.set(customId, forKey: dark ? darkKey : lightKey)
        let rev = UserDefaults.standard.integer(forKey: customRevKey) + 1
        UserDefaults.standard.set(rev, forKey: customRevKey)
    }

    static func resetCustom(dark: Bool) {
        for slot in ["bg", "surface", "accent", "ink", "muted"] {
            UserDefaults.standard.removeObject(forKey: customKey(slot, dark: dark))
        }
        let rev = UserDefaults.standard.integer(forKey: customRevKey) + 1
        UserDefaults.standard.set(rev, forKey: customRevKey)
    }

    private static func mix(_ a: UIColor, _ b: UIColor, _ t: CGFloat) -> UIColor {
        var r1: CGFloat = 0, g1: CGFloat = 0, b1: CGFloat = 0, a1: CGFloat = 0
        var r2: CGFloat = 0, g2: CGFloat = 0, b2: CGFloat = 0, a2: CGFloat = 0
        a.getRed(&r1, green: &g1, blue: &b1, alpha: &a1)
        b.getRed(&r2, green: &g2, blue: &b2, alpha: &a2)
        return UIColor(red: r1 + (r2 - r1) * t, green: g1 + (g2 - g1) * t, blue: b1 + (b2 - b1) * t, alpha: 1)
    }

    private static func luma(_ c: UIColor) -> CGFloat {
        var r: CGFloat = 0, g: CGFloat = 0, b: CGFloat = 0, a: CGFloat = 0
        c.getRed(&r, green: &g, blue: &b, alpha: &a)
        return 0.299 * r + 0.587 * g + 0.114 * b
    }

    static func customPalette(dark: Bool) -> StyPalette {
        let bg = rgb(customRGB("bg", dark: dark, fallback: dark ? 0x1A1713 : 0xF6F1E7))
        let surface = rgb(customRGB("surface", dark: dark, fallback: dark ? 0x24201B : 0xFFFDF8))
        let accent = rgb(customRGB("accent", dark: dark, fallback: 0xF2A20F))
        let ink = rgb(customRGB("ink", dark: dark, fallback: dark ? 0xF3ECDF : 0x1E1B17))
        let muted = rgb(customRGB("muted", dark: dark, fallback: dark ? 0xB8AD99 : 0x5C5346))
        let sidebar = mix(bg, ink, dark ? 0.06 : 0.05)
        let border = mix(bg, ink, dark ? 0.16 : 0.14)
        let borderStrong = mix(bg, ink, 0.45)
        let raise = mix(surface, dark ? .white : bg, dark ? 0.06 : 0.35)
        let onAccent = luma(accent) > 0.54 ? rgb(0x1A1713) : .white
        let accentText = dark ? mix(accent, .white, 0.15) : mix(accent, .black, 0.24)
        let accentTint = accent.withAlphaComponent(dark ? 0.22 : 0.18)
        let danger = rgb(dark ? 0xE8695F : 0xA63A31)
        return StyPalette(bg: bg, surface: surface, raise: raise, sidebar: sidebar, border: border, borderStrong: borderStrong,
                          ink: ink, inkMuted: muted, honey: accent, onHoney: onAccent, honeyText: accentText, honeyTint: accentTint, danger: danger)
    }

    static func palette(dark: Bool) -> StyPalette {
        let id = UserDefaults.standard.string(forKey: dark ? darkKey : lightKey) ?? "honey"
        if id == customId { return customPalette(dark: dark) }
        let scheme = all.first { $0.id == id } ?? all[0]
        return dark ? scheme.dark : scheme.light
    }

    static func color(_ keyPath: KeyPath<StyPalette, UIColor>) -> Color {
        Color(UIColor { traits in
            palette(dark: traits.userInterfaceStyle == .dark)[keyPath: keyPath]
        })
    }
}

/// Colours (the `color` tokens that screens use). Resolved dynamically from the chosen Light and Dark colour schemes.
enum Sty {
    /// `c` only while Increase Contrast is on, clear otherwise: hairline outlines are gone (decided 2026-12-15, the second
    /// time that day), depth comes from the soft shadows, and the outline comes back for those who need the contrast.
    static func contrastOnly(_ c: Color) -> Color {
        let u = UIColor(c)
        return Color(UIColor { StyA11y.outlines($0) ? u.resolvedColor(with: $0) : .clear })
    }
    static let edge = contrastOnly(border)               // a card's or field's outline, with Increase Contrast only
    static let bg = StyThemes.color(\.bg)
    static let surface = StyThemes.color(\.surface)
    static let raise = StyThemes.color(\.raise)
    static let sidebar = StyThemes.color(\.sidebar)
    static let border = StyThemes.color(\.border)
    static let borderStrong = StyThemes.color(\.borderStrong)
    static let ink = StyThemes.color(\.ink)
    static let inkMuted = StyThemes.color(\.inkMuted)
    static let honey = StyThemes.color(\.honey)
    static let onHoney = StyThemes.color(\.onHoney)
    static let honeyText = StyThemes.color(\.honeyText)
    static let honeyTint = StyThemes.color(\.honeyTint)
    static let danger = StyThemes.color(\.danger)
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
    /// The folder tab: square where it meets the screen's left edge (or the open folders' edge), rounded on its free side.
    static let edgeTab = UnevenRoundedRectangle(topLeadingRadius: 0, bottomLeadingRadius: 0, bottomTrailingRadius: StySize.radiusMd, topTrailingRadius: StySize.radiusMd, style: .continuous)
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
    /// Dark mode only: a one-point white line along a raised control's top edge, as light catching it (Brayden's trial,
    /// Dec 20). Clear in light mode.
    static let topLight = tone(UIColor(white: 1, alpha: 0), UIColor(white: 1, alpha: 0.25))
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
        .overlay {
            // The top-edge light: the shape's own one-point outline, kept only along the top and fading down the corners.
            if !sunk {
                shape.strokeBorder(StySoft.topLight, lineWidth: 1)
                    .mask(LinearGradient(stops: [.init(color: .white, location: 0), .init(color: .white, location: 0.08), .init(color: .clear, location: 0.3)], startPoint: .top, endPoint: .bottom))
                    .allowsHitTesting(false)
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
