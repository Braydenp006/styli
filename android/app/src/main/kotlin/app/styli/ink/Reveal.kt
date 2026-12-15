package app.styli.ink

import androidx.compose.animation.AnimatedVisibility
import androidx.compose.animation.core.FastOutSlowInEasing
import androidx.compose.animation.core.tween
import androidx.compose.animation.expandVertically
import androidx.compose.animation.fadeIn
import androidx.compose.animation.fadeOut
import androidx.compose.animation.shrinkVertically
import androidx.compose.foundation.layout.Column
import androidx.compose.runtime.Composable

/**
 * What every accordion (a section or folder that folds open and shut) uses, so they all move the same way: the
 * content grows down from its heading while fading in, and folds back up a little faster.
 */
@Composable
fun Reveal(open: Boolean, content: @Composable () -> Unit) {
    AnimatedVisibility(
        open,
        enter = expandVertically(androidx.compose.animation.core.spring(dampingRatio = 1f, stiffness = androidx.compose.animation.core.Spring.StiffnessMedium)) + fadeIn(tween(140, 20)),
        exit = shrinkVertically(androidx.compose.animation.core.spring(dampingRatio = 1f, stiffness = androidx.compose.animation.core.Spring.StiffnessMedium)) + fadeOut(tween(100)),
    ) { Column { content() } }
}
