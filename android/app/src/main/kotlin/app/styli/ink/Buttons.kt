package app.styli.ink

import androidx.compose.foundation.BorderStroke
import androidx.compose.foundation.layout.RowScope
import androidx.compose.material3.ButtonColors
import androidx.compose.material3.ButtonDefaults
import androidx.compose.runtime.Composable
import androidx.compose.ui.Modifier
import androidx.compose.ui.graphics.Brush
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.graphics.Shape
import androidx.compose.ui.unit.dp

// Styli's buttons: Material's, but squircles instead of pills, and with depth (DESIGN-SYSTEM.md, Visual foundations): a
// filled face, the raised shadow, and a rim lit from above, so a button reads as something to press. Pressing lowers it.
// Files in this package use these names (do not import Material's), so every button looks the same without each asking.
//
// The shadow is Android's own (the button's elevation), not Modifier.styDepth: Material makes a small button's touch
// area larger than the button it draws, so a shadow drawn around the modifier would be the size of the touch area.

/** The rim: a 1 dp line, light along the top and fading out by the middle (a filled button), or a border darker below. */
@Composable
private fun litRim(filled: Boolean): BorderStroke {
    val sty = LocalSty.current
    val light = Color.White.copy(alpha = if (sty.dark) 0.18f else 0.55f)
    return if (filled) BorderStroke(1.dp, Brush.verticalGradient(0f to light, 0.5f to Color.Transparent))
    else BorderStroke(1.dp, Brush.verticalGradient(0f to (if (sty.dark) sty.borderStrong.copy(alpha = 0.7f) else sty.border), 1f to sty.borderStrong))
}

@Composable
private fun raised() = ButtonDefaults.buttonElevation(
    defaultElevation = StyDepth.elevation(Depth.Raised), pressedElevation = 0.dp, focusedElevation = StyDepth.elevation(Depth.Raised),
    hoveredElevation = StyDepth.elevation(Depth.Raised) + 2.dp, disabledElevation = 0.dp,
)

@Composable
fun Button(
    onClick: () -> Unit, modifier: Modifier = Modifier, enabled: Boolean = true, shape: Shape = StyShapes.Md,
    colors: ButtonColors = ButtonDefaults.buttonColors(), content: @Composable RowScope.() -> Unit,
) = androidx.compose.material3.Button(onClick, modifier, enabled, shape, colors, raised(), if (enabled) litRim(true) else null, content = content)

/** The quieter button: the surface colour (where the caller gave none) with a border, still raised off the page. */
@Composable
fun OutlinedButton(
    onClick: () -> Unit, modifier: Modifier = Modifier, enabled: Boolean = true, shape: Shape = StyShapes.Md,
    colors: ButtonColors = ButtonDefaults.outlinedButtonColors(), content: @Composable RowScope.() -> Unit,
) {
    val sty = LocalSty.current
    val face = if (colors.containerColor == Color.Transparent) colors.copy(containerColor = sty.surface) else colors
    androidx.compose.material3.OutlinedButton(onClick, modifier, enabled, shape, face, raised(), litRim(false), content = content)
}

@Composable
fun TextButton(
    onClick: () -> Unit, modifier: Modifier = Modifier, enabled: Boolean = true, shape: Shape = StyShapes.Md,
    colors: ButtonColors = ButtonDefaults.textButtonColors(), content: @Composable RowScope.() -> Unit,
) = androidx.compose.material3.TextButton(onClick, modifier, enabled, shape, colors, content = content)
