package app.styli.ink

import androidx.compose.foundation.background
import androidx.compose.foundation.border
import androidx.compose.foundation.clickable
import androidx.compose.foundation.interaction.MutableInteractionSource
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.ColumnScope
import androidx.compose.foundation.layout.PaddingValues
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.heightIn
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.selection.toggleable
import androidx.compose.foundation.text.BasicTextField
import androidx.compose.foundation.text.KeyboardActions
import androidx.compose.foundation.text.KeyboardOptions
import androidx.compose.material3.ExperimentalMaterial3Api
import androidx.compose.material3.LocalContentColor
import androidx.compose.material3.LocalTextStyle
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.runtime.CompositionLocalProvider
import androidx.compose.runtime.remember
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.alpha
import androidx.compose.ui.draw.clip
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.graphics.Shape
import androidx.compose.ui.graphics.SolidColor
import androidx.compose.ui.text.TextStyle
import androidx.compose.ui.text.input.VisualTransformation
import androidx.compose.ui.unit.DpOffset
import androidx.compose.ui.unit.dp

// Styli's form controls, in the design system's colours and squircles, as the iPhone draws them. Files in this package use
// these names (do not import Material's), so every field, slider and menu looks the same without each asking.

/** Text in a colour and style of its own, for a slot the caller fills with a plain Text. */
@Composable
internal fun Styled(style: TextStyle, color: Color, content: @Composable () -> Unit) =
    CompositionLocalProvider(LocalTextStyle provides style.copy(color = color), LocalContentColor provides color, content = content)

/**
 * A text field (NameField in LibraryDialogs.swift): the label above, the field a raised piece of paper with no outline but in
 * high contrast, and what is wrong underneath. [sunk] presses it into the page instead, for a search field.
 */
@Composable
fun OutlinedTextField(
    value: String, onValueChange: (String) -> Unit, modifier: Modifier = Modifier, enabled: Boolean = true, readOnly: Boolean = false,
    textStyle: TextStyle = MaterialTheme.typography.bodyLarge,
    label: (@Composable () -> Unit)? = null, placeholder: (@Composable () -> Unit)? = null,
    leadingIcon: (@Composable () -> Unit)? = null, trailingIcon: (@Composable () -> Unit)? = null,
    supportingText: (@Composable () -> Unit)? = null, isError: Boolean = false,
    visualTransformation: VisualTransformation = VisualTransformation.None,
    keyboardOptions: KeyboardOptions = KeyboardOptions.Default, keyboardActions: KeyboardActions = KeyboardActions.Default,
    singleLine: Boolean = false, minLines: Int = 1, shape: Shape = StyShapes.Md, sunk: Boolean = false,
) {
    val sty = LocalSty.current
    val ink = if (enabled) sty.ink else sty.inkMuted
    BasicTextField(
        value, onValueChange, modifier, enabled = enabled, readOnly = readOnly, textStyle = textStyle.copy(color = ink),
        visualTransformation = visualTransformation, keyboardOptions = keyboardOptions, keyboardActions = keyboardActions,
        singleLine = singleLine, minLines = minLines, cursorBrush = SolidColor(sty.honeyText),
    ) { inner ->
        // Inside the field's own node, so a screen reader hears the label with it and a tap on the label starts typing.
        Column(verticalArrangement = Arrangement.spacedBy(StySize.space1)) {
            label?.let { Styled(MaterialTheme.typography.labelMedium, sty.inkMuted, it) }
            Row(
                Modifier.fillMaxWidth()
                    .then(if (sunk) Modifier.stySoft(shape, sunk = true) else Modifier.styDepth(Depth.Raised, shape).clip(shape).background(if (enabled) sty.surface else sty.sidebar))
                    .border(1.dp, if (isError) sty.danger else sty.edgeStrong, shape)
                    .heightIn(min = StySize.touch).padding(horizontal = StySize.space3),
                verticalAlignment = Alignment.CenterVertically, horizontalArrangement = Arrangement.spacedBy(StySize.space2),
            ) {
                leadingIcon?.invoke()
                Box(Modifier.weight(1f).padding(vertical = StySize.space2)) {
                    if (value.isEmpty() && placeholder != null) Styled(textStyle, sty.inkMuted, placeholder)
                    inner()
                }
                trailingIcon?.invoke()
            }
            supportingText?.let { Styled(MaterialTheme.typography.labelMedium, if (isError) sty.danger else sty.inkMuted, it) }
        }
    }
}

/** A search field: sunk into the page, a magnifier before what is typed and a cross to clear it (NexusView.swift, SettingsView.swift). */
@Composable
fun SearchField(
    query: String, onQuery: (String) -> Unit, hint: String, modifier: Modifier = Modifier,
    keyboardOptions: KeyboardOptions = KeyboardOptions.Default, keyboardActions: KeyboardActions = KeyboardActions.Default,
) {
    val sty = LocalSty.current
    OutlinedTextField(
        query, onQuery, modifier, singleLine = true, sunk = true, placeholder = { Text(hint) }, keyboardOptions = keyboardOptions, keyboardActions = keyboardActions,
        leadingIcon = { SvgIcon(Icons24.SEARCH, sty.inkMuted, 18.dp) },
        trailingIcon = if (query.isEmpty()) null else ({
            Box(
                Modifier.size(28.dp).clip(StyShapes.Md).clickable(onClickLabel = "Clear the search") { onQuery("") },
                contentAlignment = Alignment.Center,
            ) { SvgIcon(Icons24.CLOSE, sty.inkMuted, 16.dp) }
        }),
    )
}

/** A slider as the iPhone draws it: a thin line, honey up to a round white thumb. */
@OptIn(ExperimentalMaterial3Api::class)
@Composable
fun Slider(
    value: Float, onValueChange: (Float) -> Unit, modifier: Modifier = Modifier, enabled: Boolean = true,
    valueRange: ClosedFloatingPointRange<Float> = 0f..1f, onValueChangeFinished: (() -> Unit)? = null,
) {
    val sty = LocalSty.current
    androidx.compose.material3.Slider(
        value, onValueChange, modifier, enabled, valueRange = valueRange, onValueChangeFinished = onValueChangeFinished,
        interactionSource = remember { MutableInteractionSource() },
        thumb = { Box(Modifier.size(24.dp).styDepth(Depth.Raised, androidx.compose.foundation.shape.CircleShape).clip(androidx.compose.foundation.shape.CircleShape).background(Color.White)) },
        track = { state ->
            val span = valueRange.endInclusive - valueRange.start
            val part = if (span > 0f) ((state.value - valueRange.start) / span).coerceIn(0f, 1f) else 0f
            Box(Modifier.fillMaxWidth().height(4.dp).clip(androidx.compose.foundation.shape.CircleShape).background(sty.border)) {
                Box(Modifier.fillMaxWidth(part).height(4.dp).background(sty.honey))
            }
        },
    )
}

/** A menu that opens from what was tapped or held: a floating card in the page's own paper. */
@Composable
fun DropdownMenu(expanded: Boolean, onDismissRequest: () -> Unit, modifier: Modifier = Modifier, offset: DpOffset = DpOffset.Zero, content: @Composable ColumnScope.() -> Unit) {
    val sty = LocalSty.current
    androidx.compose.material3.DropdownMenu(
        expanded, onDismissRequest, modifier, offset, shape = StyShapes.Lg, containerColor = sty.surface, tonalElevation = 0.dp,
        shadowElevation = StyDepth.elevation(Depth.Card), border = androidx.compose.foundation.BorderStroke(1.dp, sty.border), content = content,
    )
}

/** One line of a [DropdownMenu]; one that deletes is in the danger colour. */
@Composable
fun DropdownMenuItem(
    text: @Composable () -> Unit, onClick: () -> Unit, modifier: Modifier = Modifier, enabled: Boolean = true, danger: Boolean = false,
    leadingIcon: (@Composable () -> Unit)? = null, trailingIcon: (@Composable () -> Unit)? = null,
) {
    val sty = LocalSty.current
    val color = if (danger) sty.danger else sty.ink
    androidx.compose.material3.DropdownMenuItem(
        text = { Styled(MaterialTheme.typography.labelLarge, color, text) }, onClick = onClick, modifier = modifier.alpha(if (enabled) 1f else 0.4f), enabled = enabled,
        leadingIcon = leadingIcon, trailingIcon = trailingIcon, contentPadding = PaddingValues(horizontal = StySize.space4),
    )
}

/** A tick box like the ones in the menus (honey when on). */
@Composable
fun Checkbox(checked: Boolean, onCheckedChange: ((Boolean) -> Unit)?, modifier: Modifier = Modifier, enabled: Boolean = true) {
    val sty = LocalSty.current
    Box(
        modifier.size(44.dp).clip(StyShapes.Md).toggleable(checked, enabled = enabled && onCheckedChange != null, role = androidx.compose.ui.semantics.Role.Checkbox) { onCheckedChange?.invoke(it) },
        contentAlignment = Alignment.Center,
    ) {
        Box(
            Modifier.size(22.dp).clip(StyShapes.Sm).background(if (checked) sty.honey else Color.Transparent).border(1.5.dp, if (checked) sty.honeyText else sty.borderStrong, StyShapes.Sm),
            contentAlignment = Alignment.Center,
        ) { if (checked) SvgIcon("M20 6L9 17l-5-5", sty.onHoney, 16.dp) }
    }
}

/** The title of a window, in the heading face. */
@Composable
fun DialogTitle(text: String) {
    Text(text, Modifier.padding(bottom = StySize.space2), color = LocalSty.current.ink, fontFamily = DisplayFont, style = MaterialTheme.typography.headlineSmall)
}
