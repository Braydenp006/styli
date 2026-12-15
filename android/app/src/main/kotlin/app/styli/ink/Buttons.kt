package app.styli.ink

import androidx.compose.foundation.BorderStroke
import androidx.compose.foundation.interaction.MutableInteractionSource
import androidx.compose.foundation.interaction.collectIsPressedAsState
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.RowScope
import androidx.compose.foundation.layout.offset
import androidx.compose.material3.ButtonColors
import androidx.compose.material3.ButtonDefaults
import androidx.compose.material3.ButtonElevation
import androidx.compose.material3.ExperimentalMaterial3Api
import androidx.compose.material3.LocalMinimumInteractiveComponentSize
import androidx.compose.material3.minimumInteractiveComponentSize
import androidx.compose.runtime.Composable
import androidx.compose.runtime.CompositionLocalProvider
import androidx.compose.runtime.getValue
import androidx.compose.runtime.remember
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.alpha
import androidx.compose.ui.semantics.clearAndSetSemantics
import androidx.compose.ui.draw.clip
import androidx.compose.ui.draw.drawWithContent
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.graphics.Shape
import androidx.compose.ui.unit.Dp
import androidx.compose.ui.unit.dp

// Styli's buttons: Material's, but squircles instead of pills, and with soft depth (DESIGN-SYSTEM.md, Visual foundations,
// decided 2026-12-13): a flat face (`raise`, or honey for the main button), pushed out of the page by a light shadow
// above-left and a dark one below-right, and sunk in while pressed. No gradients.
// Files in this package use these names (do not import Material's), so every button looks the same without each asking.
//
// Material makes a small button's touch area larger than the button it draws, so a shadow drawn around the caller's
// modifier would be the size of the touch area. So the touch area moves out to a box round the button, and the shadow is
// drawn around the button itself.

@OptIn(ExperimentalMaterial3Api::class)
@Composable
private fun Soft(
    modifier: Modifier, shape: Shape, enabled: Boolean,
    button: @Composable (Modifier, MutableInteractionSource) -> Unit,
) {
    val sty = LocalSty.current
    val source = remember { MutableInteractionSource() }
    val pressed by source.collectIsPressedAsState()
    Box(modifier.minimumInteractiveComponentSize(), contentAlignment = Alignment.Center, propagateMinConstraints = true) {
        CompositionLocalProvider(LocalMinimumInteractiveComponentSize provides Dp.Unspecified) {
            val depth = when {
                !enabled -> Modifier
                pressed -> Modifier.offset(y = 1.dp).clip(shape).drawWithContent { drawContent(); sunkOverlay(shape, sty.dark) }
                else -> Modifier.softShadow(shape, sty.dark)
            }
            button(depth, source)
        }
    }
}

private val flat: ButtonElevation @Composable get() = ButtonDefaults.buttonElevation(0.dp, 0.dp, 0.dp, 0.dp, 0.dp)

@Composable
fun Button(
    onClick: () -> Unit, modifier: Modifier = Modifier, enabled: Boolean = true, shape: Shape = StyShapes.Md,
    colors: ButtonColors = ButtonDefaults.buttonColors(), content: @Composable RowScope.() -> Unit,
) = Soft(modifier, shape, enabled) { m, source ->
    // The honey button keeps a honey-text outline, like every raised control (DESIGN-SYSTEM.md, Visual foundations).
    val edge = if (enabled) BorderStroke(1.dp, LocalSty.current.honeyText) else null
    androidx.compose.material3.Button(onClick, m, enabled, shape, colors, flat, edge, interactionSource = source, content = content)
}

/** The quieter button: the `raise` colour (where the caller gave none), raised softly off the page. */
@Composable
fun OutlinedButton(
    onClick: () -> Unit, modifier: Modifier = Modifier, enabled: Boolean = true, shape: Shape = StyShapes.Md,
    colors: ButtonColors = ButtonDefaults.outlinedButtonColors(), content: @Composable RowScope.() -> Unit,
) {
    val sty = LocalSty.current
    val face = if (colors.containerColor == Color.Transparent) colors.copy(containerColor = sty.raise) else colors
    val border = BorderStroke(1.dp, if (enabled) sty.borderStrong else sty.border)
    Soft(modifier, shape, enabled) { m, source ->
        androidx.compose.material3.OutlinedButton(onClick, m, enabled, shape, face, flat, border, interactionSource = source, content = content)
    }
}

/** A switch's colours: an outlined track when off, and a honey track with a honey-text outline when on, so both read without the fill. */
@Composable
fun styleSwitchColors(): androidx.compose.material3.SwitchColors {
    val sty = LocalSty.current
    return androidx.compose.material3.SwitchDefaults.colors(
        checkedTrackColor = sty.honey, checkedBorderColor = sty.honeyText, checkedThumbColor = sty.surface, checkedIconColor = sty.ink,
        uncheckedTrackColor = sty.raise, uncheckedBorderColor = sty.borderStrong, uncheckedThumbColor = sty.inkMuted,
    )
}

@Composable
fun TextButton(
    onClick: () -> Unit, modifier: Modifier = Modifier, enabled: Boolean = true, shape: Shape = StyShapes.Md,
    colors: ButtonColors = ButtonDefaults.textButtonColors(), content: @Composable RowScope.() -> Unit,
) = androidx.compose.material3.TextButton(onClick, modifier, enabled, shape, colors, content = content)

/**
 * A button's words that change (Pause and Resume): it keeps the width of the longest of them, so the button and what sits
 * beside it never shift when the words change (SteadyText in Theme.swift).
 */
@Composable
fun SteadyText(text: String, all: List<String>, color: androidx.compose.ui.graphics.Color = androidx.compose.ui.graphics.Color.Unspecified, fontSize: androidx.compose.ui.unit.TextUnit = androidx.compose.ui.unit.TextUnit.Unspecified) {
    androidx.compose.foundation.layout.Box(contentAlignment = androidx.compose.ui.Alignment.Center) {
        all.forEach { androidx.compose.material3.Text(it, Modifier.alpha(0f).clearAndSetSemantics {}, color = color, fontSize = fontSize, maxLines = 1, softWrap = false) }
        androidx.compose.material3.Text(text, color = color, fontSize = fontSize, maxLines = 1, softWrap = false)
    }
}
