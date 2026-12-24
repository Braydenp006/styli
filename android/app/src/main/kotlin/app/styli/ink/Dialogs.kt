package app.styli.ink

import androidx.compose.animation.core.Animatable
import androidx.compose.animation.core.LinearOutSlowInEasing
import androidx.compose.animation.core.tween
import androidx.compose.foundation.background
import androidx.compose.foundation.border
import androidx.compose.foundation.gestures.detectTapGestures
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.FlowRow
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.safeDrawingPadding
import androidx.compose.foundation.layout.widthIn
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.verticalScroll
import androidx.compose.material3.MaterialTheme
import androidx.compose.runtime.Composable
import androidx.compose.runtime.CompositionLocalProvider
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.SideEffect
import androidx.compose.runtime.remember
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.graphics.graphicsLayer
import androidx.compose.ui.graphics.luminance
import androidx.compose.ui.input.pointer.pointerInput
import androidx.compose.ui.platform.LocalContext
import androidx.compose.ui.platform.LocalView
import androidx.compose.ui.text.style.TextAlign
import androidx.compose.ui.unit.dp
import androidx.compose.ui.window.Dialog
import androidx.compose.ui.window.DialogProperties
import androidx.compose.ui.window.DialogWindowProvider

/**
 * One dialog as a floating card (DialogCard in LibraryDialogs.swift): its title, what it asks and its buttons, all centred,
 * over a light dim, growing in a little as it fades up. What it asks scrolls when it would not fit, unless it has a list of
 * its own that does ([scrolls] off). Files in this package use this name (do not import Material's). A tap on the dim is
 * Cancel, except when [dismissOnTapOutside] is off.
 */
@Composable
fun AlertDialog(
    onDismissRequest: () -> Unit, confirmButton: @Composable () -> Unit, modifier: Modifier = Modifier,
    dismissButton: (@Composable () -> Unit)? = null, title: (@Composable () -> Unit)? = null, text: (@Composable () -> Unit)? = null,
    dismissOnTapOutside: Boolean = true, scrolls: Boolean = true,
) = Dialog(onDismissRequest, DialogProperties(usePlatformDefaultWidth = false, decorFitsSystemWindows = false)) {
    val sty = LocalSty.current
    val calm = StyA11y.calm(LocalContext.current)
    val window = (LocalView.current.parent as? DialogWindowProvider)?.window
    SideEffect { window?.run { setDimAmount(0.3f); barIconsFor(sty.bg.luminance() < 0.4f) } }
    val grow = remember { Animatable(if (calm) 1f else 0f) }
    LaunchedEffect(Unit) { grow.animateTo(1f, tween(200, easing = LinearOutSlowInEasing)) }
    Box(
        Modifier.fillMaxSize().pointerInput(dismissOnTapOutside) { if (dismissOnTapOutside) detectTapGestures { onDismissRequest() } }
            .safeDrawingPadding().padding(StySize.space4),
        contentAlignment = Alignment.Center,
    ) {
        Column(
            modifier.widthIn(max = 420.dp).fillMaxWidth()
                .graphicsLayer { alpha = grow.value; val s = 0.94f + 0.06f * grow.value; scaleX = s; scaleY = s }
                .styDepth(Depth.Focal, StyShapes.Lg).clip(StyShapes.Lg).background(sty.surface).border(1.dp, sty.border, StyShapes.Lg)
                .pointerInput(Unit) { detectTapGestures {} } // a tap on the card is not one on the dim
                .padding(StySize.space5),
            horizontalAlignment = Alignment.CenterHorizontally, verticalArrangement = Arrangement.spacedBy(StySize.space4),
        ) {
            title?.let { Styled(MaterialTheme.typography.headlineSmall.copy(fontFamily = DisplayFont, textAlign = TextAlign.Center), sty.ink, it) }
            text?.let {
                Column(Modifier.fillMaxWidth().weight(1f, fill = false).then(if (scrolls) Modifier.verticalScroll(rememberScrollState()) else Modifier), horizontalAlignment = Alignment.CenterHorizontally) {
                    Styled(MaterialTheme.typography.bodyLarge.copy(textAlign = TextAlign.Center), sty.ink, it)
                }
            }
            FlowRow(
                horizontalArrangement = Arrangement.spacedBy(StySize.space2, Alignment.CenterHorizontally), verticalArrangement = Arrangement.spacedBy(StySize.space1),
            ) {
                dismissButton?.let { CompositionLocalProvider(LocalDialogSlot provides DialogSlot.DISMISS, content = it) }
                CompositionLocalProvider(LocalDialogSlot provides DialogSlot.CONFIRM, content = confirmButton)
            }
        }
    }
}
