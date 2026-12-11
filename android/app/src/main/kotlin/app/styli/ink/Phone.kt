package app.styli.ink

import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.ExperimentalLayoutApi
import androidx.compose.foundation.layout.FlowRow
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.RowScope
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.runtime.Composable
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.platform.LocalConfiguration

/**
 * Phone or tablet, decided in this one place by the screen's width (docs/DESIGN.md, 2026-12-11: Android phones get the tablet app
 * with a phone layout, chosen by screen width). A narrow split-screen window on a tablet gets the phone layout too.
 */
object Phone {
    /** Under this many dp wide is a phone: Material's compact window width class. */
    const val COMPACT_DP = 600

    /** Is a screen [widthDp] wide a phone? 0 is Android's "not known yet", which keeps the tablet layout. */
    fun isCompact(widthDp: Int): Boolean = widthDp in 1 until COMPACT_DP
}

/** True on a phone-sized screen: a bottom tool bar, one column, buttons that wrap. */
@Composable
fun isPhone(): Boolean = Phone.isCompact(LocalConfiguration.current.screenWidthDp)

/**
 * A screen's title line and its buttons: one row on a wide screen, as before; on a phone the buttons wrap on lines of their
 * own under the title, so none is pushed off the screen.
 */
@OptIn(ExperimentalLayoutApi::class)
@Composable
fun TitleBar(title: @Composable RowScope.() -> Unit, buttons: @Composable () -> Unit) {
    if (isPhone()) Column(verticalArrangement = Arrangement.spacedBy(StySize.space2)) {
        Row(Modifier.fillMaxWidth(), verticalAlignment = Alignment.CenterVertically, horizontalArrangement = Arrangement.spacedBy(StySize.space2)) { title() }
        FlowRow(horizontalArrangement = Arrangement.spacedBy(StySize.space2), verticalArrangement = Arrangement.spacedBy(StySize.space1)) { buttons() }
    } else Row(verticalAlignment = Alignment.CenterVertically, horizontalArrangement = Arrangement.spacedBy(StySize.space2)) { title(); buttons() }
}
