package app.styli.ink

import androidx.compose.foundation.isSystemInDarkTheme
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.darkColorScheme
import androidx.compose.material3.lightColorScheme
import androidx.compose.runtime.Composable
import androidx.compose.runtime.getValue
import androidx.compose.runtime.setValue
import androidx.compose.runtime.staticCompositionLocalOf
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.graphics.luminance
import androidx.compose.material3.Typography
import androidx.compose.ui.text.TextStyle
import androidx.compose.ui.text.font.Font
import androidx.compose.ui.text.font.FontFamily
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp

/** The colours of `design/tokens.json` that screens use beyond Material's own slots. Mirror the tokens, never invent. */
class StyColors(
    val bg: Color, val surface: Color, val sidebar: Color, val border: Color, val borderStrong: Color,
    val ink: Color, val inkMuted: Color, val honey: Color, val onHoney: Color, val honeyText: Color, val honeyTint: Color,
    val danger: Color,
    /** `raise`: button and control faces, a shade lighter and browner than the page. */
    val raise: Color,
    val dark: Boolean = false,
    /** The system's high contrast is on: hairline outlines come back (see [edge]). */
    val contrast: Boolean = false,
) {
    /** A card's or field's outline: only with high contrast on. Otherwise depth comes from the soft shadows (DESIGN-SYSTEM.md, 2026-12-15). */
    val edge: Color get() = if (contrast) border else Color.Transparent
    /** A control's outline, the same way. */
    val edgeStrong: Color get() = if (contrast) borderStrong else Color.Transparent

    fun withContrast(on: Boolean) = StyColors(bg, surface, sidebar, border, borderStrong, ink, inkMuted, honey, onHoney, honeyText, honeyTint, danger, raise, dark, on)
}

internal val StyLight = StyColors(
    Color(0xFFF6F1E7), Color(0xFFFFFDF8), Color(0xFFEDE5D5), Color(0xFFE2D9C6), Color(0xFF857760),
    Color(0xFF1E1B17), Color(0xFF5C5346), Color(0xFFF2A20F), Color(0xFF1E1B17), Color(0xFF975500), Color(0x33F2A20F),
    Color(0xFFA63A31), Color(0xFFFAF6EE),
)
internal val StyDark = StyColors(
    Color(0xFF1A1713), Color(0xFF24201B), Color(0xFF201C17), Color(0xFF3A332A), Color(0xFF7A6E5C),
    Color(0xFFF3ECDF), Color(0xFFB8AD99), Color(0xFFF2A20F), Color(0xFF1E1B17), Color(0xFFF2A20F), Color(0x33F2A20F),
    Color(0xFFE8695F), Color(0xFF2D2720), dark = true,
)

/** One selectable colour scheme with hand-crafted light and dark palettes. */
class StyScheme(val id: String, val name: String, val light: StyColors, val dark: StyColors)

/** Custom user-picked colours for one mode (light or dark); supporting shades are derived automatically. */
data class CustomThemeSpec(
    val bg: Int,
    val surface: Int,
    val accent: Int,
    val ink: Int,
    val inkMuted: Int,
)

/** All built-in Roman-named colour schemes plus a user-customisable "Make your own" theme (Look and feel in Settings). */
object StyThemes {
    const val CUSTOM_ID = "custom"

    val ALL: List<StyScheme> = listOf(
        StyScheme(
            "honey", "Mel",
            light = StyLight,
            dark = StyDark,
        ),
        StyScheme(
            "monochrome", "Atramentum",
            light = StyColors(
                Color(0xFFF7F5F0), Color(0xFFFFFFFF), Color(0xFFECE9E2), Color(0xFFDDD8CE), Color(0xFF7D776D),
                Color(0xFF1A1816), Color(0xFF5D5850), Color(0xFF2B2620), Color(0xFFF7F5F0), Color(0xFF2B2620), Color(0x221A1816),
                Color(0xFFA63A31), Color(0xFFF3F0E9),
            ),
            dark = StyColors(
                Color(0xFF141311), Color(0xFF1E1C19), Color(0xFF1A1816), Color(0xFF33302B), Color(0xFF777168),
                Color(0xFFF4F1EB), Color(0xFFAFA99E), Color(0xFFEAE3D5), Color(0xFF141311), Color(0xFFEAE3D5), Color(0x28EAE3D5),
                Color(0xFFE8695F), Color(0xFF282521), dark = true,
            ),
        ),
        StyScheme(
            "sage", "Oliva",
            light = StyColors(
                Color(0xFFF2F6F1), Color(0xFFFCFEFB), Color(0xFFE5EDE3), Color(0xFFD3DFD0), Color(0xFF6B8068),
                Color(0xFF19221B), Color(0xFF4F6052), Color(0xFF4E7A5B), Color(0xFFFFFFFF), Color(0xFF335C3F), Color(0x294E7A5B),
                Color(0xFFA63A31), Color(0xFFEDF3EC),
            ),
            dark = StyColors(
                Color(0xFF111613), Color(0xFF1A211C), Color(0xFF161C18), Color(0xFF2C3830), Color(0xFF627568),
                Color(0xFFEBF2EC), Color(0xFFA4B5A7), Color(0xFF7FB68E), Color(0xFF0E1811), Color(0xFF8EC59D), Color(0x307FB68E),
                Color(0xFFE8695F), Color(0xFF222C25), dark = true,
            ),
        ),
        StyScheme(
            "aegean", "Mare Nostrum",
            light = StyColors(
                Color(0xFFF2F5FA), Color(0xFFFCFDFF), Color(0xFFE4ECF5), Color(0xFFD1DCEB), Color(0xFF657992),
                Color(0xFF161E29), Color(0xFF4D5D73), Color(0xFF2E6699), Color(0xFFFFFFFF), Color(0xFF1E4E7A), Color(0x262E6699),
                Color(0xFFA63A31), Color(0xFFECF1F8),
            ),
            dark = StyColors(
                Color(0xFF0F141B), Color(0xFF18202A), Color(0xFF141B24), Color(0xFF293545), Color(0xFF5F728A),
                Color(0xFFEAF0F7), Color(0xFFA1B1C4), Color(0xFF64A3DB), Color(0xFF0B1622), Color(0xFF7BB5E8), Color(0x3064A3DB),
                Color(0xFFE8695F), Color(0xFF202A37), dark = true,
            ),
        ),
        StyScheme(
            "terracotta", "Terracotta",
            light = StyColors(
                Color(0xFFFAF3EE), Color(0xFFFFFCF9), Color(0xFFF2E4DA), Color(0xFFE5D2C5), Color(0xFF8C6E5D),
                Color(0xFF241814), Color(0xFF695046), Color(0xFFC45A3B), Color(0xFFFFFFFF), Color(0xFF963D22), Color(0x28C45A3B),
                Color(0xFFA63A31), Color(0xFFF7ECE4),
            ),
            dark = StyColors(
                Color(0xFF181210), Color(0xFF231A17), Color(0xFF1E1613), Color(0xFF3A2B26), Color(0xFF7D6359),
                Color(0xFFF6ECE7), Color(0xFFBFA99E), Color(0xFFE37C5D), Color(0xFF210F09), Color(0xFFEC8F73), Color(0x30E37C5D),
                Color(0xFFE8695F), Color(0xFF2D211D), dark = true,
            ),
        ),
        StyScheme(
            "lavender", "Purpura",
            light = StyColors(
                Color(0xFFF6F3FA), Color(0xFFFDFCFF), Color(0xFFEBE4F4), Color(0xFFDCD2EA), Color(0xFF7A6A94),
                Color(0xFF1E1829), Color(0xFF5A4E6E), Color(0xFF7554A8), Color(0xFFFFFFFF), Color(0xFF58388A), Color(0x267554A8),
                Color(0xFFA63A31), Color(0xFFF1ECF8),
            ),
            dark = StyColors(
                Color(0xFF15121A), Color(0xFF1F1B27), Color(0xFF1A1621), Color(0xFF332B40), Color(0xFF6F6185),
                Color(0xFFF2EEF8), Color(0xFFB0A3C4), Color(0xFFA78BFA), Color(0xFF170F29), Color(0xFFB9A2FC), Color(0x30A78BFA),
                Color(0xFFE8695F), Color(0xFF282233), dark = true,
            ),
        ),
        StyScheme(
            "sakura", "Rosa",
            light = StyColors(
                Color(0xFFFAF3F5), Color(0xFFFFFCFD), Color(0xFFF3E4E8), Color(0xFFE6D1D7), Color(0xFF8C6B75),
                Color(0xFF24171B), Color(0xFF694E56), Color(0xFFC45374), Color(0xFFFFFFFF), Color(0xFF963653), Color(0x26C45374),
                Color(0xFFA63A31), Color(0xFFF7EBF0),
            ),
            dark = StyColors(
                Color(0xFF181114), Color(0xFF23191D), Color(0xFF1E1518), Color(0xFF3B2930), Color(0xFF7E606B),
                Color(0xFFF7ECEF), Color(0xFFC0A5AE), Color(0xFFE57A98), Color(0xFF240D15), Color(0xFFED90AA), Color(0x30E57A98),
                Color(0xFFE8695F), Color(0xFF2D2025), dark = true,
            ),
        ),
        StyScheme(
            "pine", "Silva",
            light = StyColors(
                Color(0xFFF1F6F5), Color(0xFFFCFFFE), Color(0xFFE2ECEA), Color(0xFFCEDFDA), Color(0xFF607D78),
                Color(0xFF14211F), Color(0xFF49615D), Color(0xFF2B6E68), Color(0xFFFFFFFF), Color(0xFF1B524D), Color(0x262B6E68),
                Color(0xFFA63A31), Color(0xFFEAF2F0),
            ),
            dark = StyColors(
                Color(0xFF0E1514), Color(0xFF16201F), Color(0xFF121B1A), Color(0xFF263836), Color(0xFF5A7572),
                Color(0xFFEAF3F2), Color(0xFF9EB5B2), Color(0xFF52B2A8), Color(0xFF0A1B19), Color(0xFF6AC4BA), Color(0x3052B2A8),
                Color(0xFFE8695F), Color(0xFF1E2B2A), dark = true,
            ),
        ),
    )

    val DEFAULT_CUSTOM_LIGHT = CustomThemeSpec(0xFFF6F1E7.toInt(), 0xFFFFFDF8.toInt(), 0xFFF2A20F.toInt(), 0xFF1E1B17.toInt(), 0xFF5C5346.toInt())
    val DEFAULT_CUSTOM_DARK = CustomThemeSpec(0xFF1A1713.toInt(), 0xFF24201B.toInt(), 0xFFF2A20F.toInt(), 0xFFF3ECDF.toInt(), 0xFFB8AD99.toInt())

    private const val PREFS = "styli_theme"
    var lightId by androidx.compose.runtime.mutableStateOf("honey")
        private set
    var darkId by androidx.compose.runtime.mutableStateOf("honey")
        private set
    var customLight by androidx.compose.runtime.mutableStateOf(DEFAULT_CUSTOM_LIGHT)
        private set
    var customDark by androidx.compose.runtime.mutableStateOf(DEFAULT_CUSTOM_DARK)
        private set
    private var loaded = false

    fun load(context: android.content.Context) {
        if (loaded) return
        loaded = true
        val p = context.getSharedPreferences(PREFS, android.content.Context.MODE_PRIVATE)
        lightId = p.getString("light", "honey") ?: "honey"
        darkId = p.getString("dark", "honey") ?: "honey"
        customLight = readCustom(p, "cl", DEFAULT_CUSTOM_LIGHT)
        customDark = readCustom(p, "cd", DEFAULT_CUSTOM_DARK)
    }

    private fun readCustom(p: android.content.SharedPreferences, prefix: String, def: CustomThemeSpec) = CustomThemeSpec(
        bg = p.getInt("${prefix}_bg", def.bg),
        surface = p.getInt("${prefix}_surface", def.surface),
        accent = p.getInt("${prefix}_accent", def.accent),
        ink = p.getInt("${prefix}_ink", def.ink),
        inkMuted = p.getInt("${prefix}_muted", def.inkMuted),
    )

    fun setLight(context: android.content.Context, id: String) {
        lightId = id
        context.getSharedPreferences(PREFS, android.content.Context.MODE_PRIVATE).edit().putString("light", id).apply()
    }

    fun setDark(context: android.content.Context, id: String) {
        darkId = id
        context.getSharedPreferences(PREFS, android.content.Context.MODE_PRIVATE).edit().putString("dark", id).apply()
    }

    fun setCustom(context: android.content.Context, dark: Boolean, spec: CustomThemeSpec) {
        if (dark) {
            customDark = spec
            darkId = CUSTOM_ID
        } else {
            customLight = spec
            lightId = CUSTOM_ID
        }
        val prefix = if (dark) "cd" else "cl"
        context.getSharedPreferences(PREFS, android.content.Context.MODE_PRIVATE).edit()
            .putString(if (dark) "dark" else "light", CUSTOM_ID)
            .putInt("${prefix}_bg", spec.bg)
            .putInt("${prefix}_surface", spec.surface)
            .putInt("${prefix}_accent", spec.accent)
            .putInt("${prefix}_ink", spec.ink)
            .putInt("${prefix}_muted", spec.inkMuted)
            .apply()
    }

    private fun mix(a: Color, b: Color, t: Float): Color = Color(
        red = a.red + (b.red - a.red) * t,
        green = a.green + (b.green - a.green) * t,
        blue = a.blue + (b.blue - a.blue) * t,
        alpha = 1f,
    )

    private fun luma(c: Color): Float = 0.299f * c.red + 0.587f * c.green + 0.114f * c.blue

    fun buildCustomColors(spec: CustomThemeSpec, dark: Boolean): StyColors {
        val bg = Color(spec.bg or (0xFF shl 24))
        val surface = Color(spec.surface or (0xFF shl 24))
        val accent = Color(spec.accent or (0xFF shl 24))
        val ink = Color(spec.ink or (0xFF shl 24))
        val inkMuted = Color(spec.inkMuted or (0xFF shl 24))
        val sidebar = mix(bg, ink, if (dark) 0.06f else 0.05f)
        val border = mix(bg, ink, if (dark) 0.16f else 0.14f)
        val borderStrong = mix(bg, ink, 0.45f)
        val raise = mix(surface, if (dark) Color.White else bg, if (dark) 0.06f else 0.35f)
        val onAccent = if (luma(accent) > 0.54f) Color(0xFF1A1713) else Color.White
        val accentText = if (dark) mix(accent, Color.White, 0.15f) else mix(accent, Color.Black, 0.24f)
        val accentTint = accent.copy(alpha = if (dark) 0.22f else 0.18f)
        val danger = if (dark) Color(0xFFE8695F) else Color(0xFFA63A31)
        return StyColors(bg, surface, sidebar, border, borderStrong, ink, inkMuted, accent, onAccent, accentText, accentTint, danger, raise, dark = dark)
    }

    fun colors(dark: Boolean): StyColors {
        val id = if (dark) darkId else lightId
        if (id == CUSTOM_ID) return buildCustomColors(if (dark) customDark else customLight, dark)
        val scheme = ALL.firstOrNull { it.id == id } ?: ALL.first()
        return if (dark) scheme.dark else scheme.light
    }
}

val LocalSty = staticCompositionLocalOf { StyLight }

/** Spacing and radius tokens (space-1..7, radius-md, radius-lg). */
object StySize {
    val space1 = 4.dp; val space2 = 8.dp; val space3 = 12.dp; val space4 = 16.dp; val space5 = 24.dp; val space6 = 32.dp
    val radiusMd = 10.dp; val radiusLg = 16.dp
    val touch = 44.dp
}

/** Marcellus, the display face (note titles and headings); bundled in res/font. It has one weight: never fake bold. */
val DisplayFont: FontFamily = FontFamily(Font(R.font.marcellus_regular))

/** Inter, the face for body text and all UI (400, 500, 600); bundled in res/font. */
val InterFont: FontFamily = FontFamily(
    Font(R.font.inter_regular, FontWeight.Normal), Font(R.font.inter_medium, FontWeight.Medium), Font(R.font.inter_semibold, FontWeight.SemiBold),
)

/**
 * Material's type scale in Inter, at the sizes the iPhone uses (Tokens.swift StyType: display 40, title 32, heading 22, body
 * 15, ui 14, small 13, caption 12) and with no letter spacing. Sizes stay in sp, so text grows with the system font size.
 */
private val StyTypography: Typography = Typography().run {
    fun TextStyle.inter(size: Int, line: Int, weight: FontWeight = FontWeight.Normal) =
        copy(fontFamily = InterFont, fontSize = size.sp, lineHeight = line.sp, letterSpacing = 0.sp, fontWeight = weight)
    val medium = FontWeight.Medium
    Typography(
        displayLarge.inter(40, 46), displayMedium.inter(40, 46), displaySmall.inter(40, 46),
        headlineLarge.inter(32, 38), headlineMedium.inter(32, 38), headlineSmall.inter(22, 28),
        titleLarge.inter(22, 28), titleMedium.inter(15, 20, FontWeight.SemiBold), titleSmall.inter(14, 18, medium),
        bodyLarge.inter(15, 21), bodyMedium.inter(14, 19), bodySmall.inter(13, 18),
        labelLarge.inter(14, 18, medium), labelMedium.inter(12, 16, medium), labelSmall.inter(11, 14, medium),
    )
}

/** Dark status and navigation bar icons on a light page, and light ones on a dark page. */
internal fun android.view.Window.barIconsFor(dark: Boolean) =
    androidx.core.view.WindowCompat.getInsetsController(this, decorView).run {
        isAppearanceLightStatusBars = !dark
        isAppearanceLightNavigationBars = !dark
    }

/** Whether the person asked for more contrast: Android 14's contrast level, or the older high-contrast text switch. */
@Composable
private fun highContrast(): Boolean {
    val context = androidx.compose.ui.platform.LocalContext.current
    androidx.compose.ui.platform.LocalConfiguration.current // read again when the configuration changes
    val level = if (android.os.Build.VERSION.SDK_INT >= 34) context.getSystemService(android.app.UiModeManager::class.java)?.contrast ?: 0f else 0f
    val text = android.provider.Settings.Secure.getInt(context.contentResolver, "high_text_contrast_enabled", 0) == 1
    return level >= 0.5f || text
}

/** This device's own accessibility settings (Settings, Accessibility), kept in its preferences. Each follows the system until set. */
object StyA11y {
    private const val PREFS = "styli_a11y"
    /** Outlines on buttons, fields and cards: "" with the system's high contrast, "on" or "off". */
    var outlines by androidx.compose.runtime.mutableStateOf("")
        private set
    /** "" with the system's Remove animations, "reduce" or "full". */
    var motion by androidx.compose.runtime.mutableStateOf("")
        private set
    private var loaded = false

    fun load(context: android.content.Context) {
        if (loaded) return
        loaded = true
        val p = context.getSharedPreferences(PREFS, android.content.Context.MODE_PRIVATE)
        outlines = p.getString("outlines", "") ?: ""
        motion = p.getString("motion", "") ?: ""
    }

    fun setOutlines(context: android.content.Context, v: String) {
        outlines = v
        context.getSharedPreferences(PREFS, android.content.Context.MODE_PRIVATE).edit().putString("outlines", v).apply()
    }

    fun setMotion(context: android.content.Context, v: String) {
        motion = v
        context.getSharedPreferences(PREFS, android.content.Context.MODE_PRIVATE).edit().putString("motion", v).apply()
    }

    /** Less motion: when set here, or else when the system's animations are off. */
    fun calm(context: android.content.Context): Boolean = when (motion) {
        "reduce" -> true
        "full" -> false
        else -> runCatching { android.provider.Settings.Global.getFloat(context.contentResolver, android.provider.Settings.Global.ANIMATOR_DURATION_SCALE, 1f) == 0f }.getOrDefault(false)
    }
}

/** The activity a composable is shown in, through any wrapped contexts. */
private tailrec fun android.content.Context.hostActivity(): android.app.Activity? = when (this) {
    is android.app.Activity -> this
    is android.content.ContextWrapper -> baseContext.hostActivity()
    else -> null
}

/** Follows the system light or dark setting. */
@Composable
fun StyliTheme(content: @Composable () -> Unit) {
    val isDark = isSystemInDarkTheme()
    val ctx = androidx.compose.ui.platform.LocalContext.current
    StyA11y.load(ctx)
    StyThemes.load(ctx)
    val system = highContrast()
    val c = StyThemes.colors(isDark).withContrast(when (StyA11y.outlines) { "on" -> true; "off" -> false; else -> system })
    val scheme = (if (isDark) darkColorScheme() else lightColorScheme()).copy(
        primary = c.honey, onPrimary = c.onHoney, primaryContainer = c.honeyTint, onPrimaryContainer = c.ink,
        secondary = c.honey, onSecondary = c.onHoney, secondaryContainer = c.honeyTint, onSecondaryContainer = c.ink,
        background = c.bg, onBackground = c.ink,
        surface = c.surface, onSurface = c.ink, surfaceVariant = c.sidebar, onSurfaceVariant = c.inkMuted,
        surfaceContainer = c.surface, surfaceContainerHigh = c.surface, surfaceContainerHighest = c.sidebar,
        error = c.danger, outline = c.borderStrong, outlineVariant = c.border,
    )
    // The page's own colour decides: a custom light theme can be a dark page.
    val darkPage = c.bg.luminance() < 0.4f
    androidx.compose.runtime.LaunchedEffect(darkPage) { ctx.hostActivity()?.window?.barIconsFor(darkPage) }
    androidx.compose.runtime.CompositionLocalProvider(LocalSty provides c) {
        MaterialTheme(
            colorScheme = scheme, typography = StyTypography, content = content,
            // Buttons, chips, menus and dialogs are squircles too, not Material's rounded corners.
            shapes = androidx.compose.material3.Shapes(
                extraSmall = StyShapes.Xs, small = StyShapes.Md, medium = StyShapes.Md,
                large = StyShapes.Lg, extraLarge = StyShapes.Xl,
            ),
        )
    }
}
