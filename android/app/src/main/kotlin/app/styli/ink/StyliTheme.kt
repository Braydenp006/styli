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
import androidx.compose.material3.Typography
import androidx.compose.ui.text.TextStyle
import androidx.compose.ui.text.font.Font
import androidx.compose.ui.text.font.FontFamily
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.unit.dp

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

/** Material's type scale in Inter. Sizes stay in sp, so text grows with the system font size (DESIGN-SYSTEM.md). */
private val StyTypography: Typography = Typography().run {
    fun TextStyle.inter() = copy(fontFamily = InterFont)
    Typography(
        displayLarge.inter(), displayMedium.inter(), displaySmall.inter(), headlineLarge.inter(), headlineMedium.inter(),
        headlineSmall.inter(), titleLarge.inter(), titleMedium.inter(), titleSmall.inter(), bodyLarge.inter(), bodyMedium.inter(),
        bodySmall.inter(), labelLarge.inter(), labelMedium.inter(), labelSmall.inter(),
    )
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

/** Follows the system light or dark setting. */
@Composable
fun StyliTheme(content: @Composable () -> Unit) {
    val isDark = isSystemInDarkTheme()
    StyA11y.load(androidx.compose.ui.platform.LocalContext.current)
    val system = highContrast()
    val c = (if (isDark) StyDark else StyLight).withContrast(when (StyA11y.outlines) { "on" -> true; "off" -> false; else -> system })
    val scheme = (if (isDark) darkColorScheme() else lightColorScheme()).copy(
        primary = c.honey, onPrimary = c.onHoney, primaryContainer = c.honeyTint, onPrimaryContainer = c.ink,
        secondary = c.honey, onSecondary = c.onHoney, secondaryContainer = c.honeyTint, onSecondaryContainer = c.ink,
        background = c.bg, onBackground = c.ink,
        surface = c.surface, onSurface = c.ink, surfaceVariant = c.sidebar, onSurfaceVariant = c.inkMuted,
        surfaceContainer = c.surface, surfaceContainerHigh = c.surface, surfaceContainerHighest = c.sidebar,
        error = c.danger, outline = c.borderStrong, outlineVariant = c.border,
    )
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
