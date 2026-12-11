package app.styli.ink

import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.ExperimentalLayoutApi
import androidx.compose.foundation.layout.FlowRow
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.verticalScroll
import androidx.compose.material3.AlertDialog
import androidx.compose.material3.ButtonDefaults
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.OutlinedTextField
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableIntStateOf
import androidx.compose.runtime.mutableStateListOf
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.rememberCoroutineScope
import androidx.compose.runtime.setValue
import androidx.compose.ui.Modifier
import androidx.compose.ui.text.font.FontWeight
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.launch
import kotlinx.coroutines.withContext

private val LETTERS = listOf("A", "B", "C", "D")

/** Where a quiz dialog is at: asking the reader, failed, a question, or done. */
private sealed interface QuizStep {
    data object Writing : QuizStep
    data class Failed(val why: String) : QuizStep
    data class Asking(val questions: List<QuizQuestion>, val skip: List<String>) : QuizStep
}

/**
 * A quiz on [notes] (a stop's and the ones before it, or the whole path), one question at a time. A new set each time;
 * [onScore] keeps the last score. [titleOf] names a stop; [onOpenStop] opens it, when it is on this tablet.
 */
@Composable
fun ItinQuizDialog(
    heading: String, notes: List<String>, focus: String, titleOf: (String) -> String,
    onOpenStop: ((String) -> Unit)?, onScore: (Int, Int) -> Unit, onClose: () -> Unit,
) {
    val sty = LocalSty.current
    var round by remember { mutableIntStateOf(0) } // a new round asks for new questions
    var step by remember { mutableStateOf<QuizStep>(QuizStep.Writing) }
    LaunchedEffect(round) {
        step = QuizStep.Writing
        step = try {
            val (qs, skip) = withContext(Dispatchers.IO) { SyncCore.current?.quiz(notes, focus) } ?: throw java.io.IOException("Pair with the atrium to take quizzes.")
            if (qs.isEmpty()) QuizStep.Failed("The reader wrote no questions. Try again.") else QuizStep.Asking(qs, skip)
        } catch (e: kotlinx.coroutines.CancellationException) { throw e } catch (e: Exception) {
            QuizStep.Failed(e.message ?: "Something went wrong.")
        }
    }
    AlertDialog(
        onDismissRequest = onClose,
        title = { Text(heading, fontFamily = DisplayFont) },
        text = {
            Column(Modifier.fillMaxWidth().verticalScroll(rememberScrollState())) {
                when (val s = step) {
                    QuizStep.Writing -> Text("Writing your questions…", color = sty.inkMuted)
                    is QuizStep.Failed -> {
                        Text(s.why, color = sty.danger)
                        OutlinedButton({ round++ }, Modifier.padding(top = StySize.space2)) { Text("Try again") }
                    }
                    is QuizStep.Asking -> QuizRun(s, round, titleOf, onOpenStop, onScore) { round++ }
                }
            }
        },
        confirmButton = {},
        dismissButton = { TextButton(onClose) { Text("Close") } },
    )
}

@Composable
private fun QuizRun(
    s: QuizStep.Asking, round: Int, titleOf: (String) -> String, onOpenStop: ((String) -> Unit)?,
    onScore: (Int, Int) -> Unit, again: () -> Unit,
) {
    val sty = LocalSty.current
    var at by remember(round, s) { mutableIntStateOf(0) }
    val picked = remember(round, s) { mutableStateListOf<Int>().apply { repeat(s.questions.size) { add(-1) } } }
    val right = s.questions.indices.count { picked[it] == s.questions[it].answer }
    if (at >= s.questions.size) {
        LaunchedEffect(round, s) { onScore(right, s.questions.size) }
        Text("You got $right of ${s.questions.size}.", style = MaterialTheme.typography.headlineSmall, fontFamily = DisplayFont, color = sty.ink)
        val left = s.skip.map(titleOf).filter { it.isNotEmpty() }
        if (left.isNotEmpty()) Text(
            "Left out because they are locked or empty: ${left.joinToString(", ")}.",
            Modifier.padding(top = StySize.space2), color = sty.inkMuted, style = MaterialTheme.typography.bodySmall,
        )
        OutlinedButton(again, Modifier.padding(top = StySize.space3)) { Text("New questions") }
        return
    }
    val q = s.questions[at]
    val pick = picked[at]
    Text("Question ${at + 1} of ${s.questions.size}", color = sty.inkMuted, style = MaterialTheme.typography.bodySmall)
    Text(q.question, Modifier.padding(top = StySize.space1), color = sty.ink, style = MaterialTheme.typography.titleMedium)
    Column(Modifier.padding(top = StySize.space2), verticalArrangement = Arrangement.spacedBy(StySize.space2)) {
        q.choices.forEachIndexed { c, text ->
            // After a pick, the right choice is shaded in honey and a wrong pick is in red.
            val ink = when {
                pick < 0 -> sty.ink
                c == q.answer -> sty.honeyText
                c == pick -> sty.danger
                else -> sty.inkMuted
            }
            OutlinedButton(
                { if (picked[at] < 0) picked[at] = c }, Modifier.fillMaxWidth(),
                colors = if (pick >= 0 && c == q.answer) ButtonDefaults.outlinedButtonColors(containerColor = sty.honeyTint) else ButtonDefaults.outlinedButtonColors(),
            ) { Text("${LETTERS.getOrElse(c) { "" }}  $text", Modifier.fillMaxWidth(), color = ink) }
        }
    }
    if (pick >= 0) {
        Text(
            if (pick == q.answer) "Right." else "Not quite. The answer is ${LETTERS.getOrElse(q.answer) { "" }}.",
            Modifier.padding(top = StySize.space3), fontWeight = FontWeight.SemiBold,
            color = if (pick == q.answer) sty.honeyText else sty.danger,
        )
        if (q.why.isNotEmpty()) Text(q.why, Modifier.padding(top = StySize.space1), color = sty.ink, style = MaterialTheme.typography.bodyMedium)
        val title = if (q.note.isNotEmpty()) titleOf(q.note) else ""
        if (title.isNotEmpty() && onOpenStop != null) TextButton({ onOpenStop(q.note) }) { Text("Read $title") }
        Button({ at++ }, Modifier.padding(top = StySize.space2)) { Text(if (at == s.questions.size - 1) "See my score" else "Next question") }
    }
}

/**
 * The ending of a path in Read: its text (with a notice when the stops changed since), the stops it left out, and the
 * buttons to write it, edit it, remove it and take a quiz on the whole path. [onChange] saves a new ending; one with no
 * text removes it. Writing and editing are off while the path is in conflict; the quiz is not, as it saves nothing.
 */
@OptIn(ExperimentalLayoutApi::class)
@Composable
fun ItinEndingSection(
    ending: PathEnding?, entries: List<SyncCore.PathEntry>, conflict: Boolean, last: QuizScore?,
    onChange: (PathEnding) -> Unit, onQuiz: () -> Unit,
) {
    val sty = LocalSty.current
    val scope = rememberCoroutineScope()
    val shown = ending?.takeIf { it.text.isNotBlank() }
    val ids = ItinQuiz.endingNotes(entries)
    val tooMany = ids.size > ItinQuiz.MAX_PATH_NOTES
    var writing by remember { mutableStateOf(false) }
    var problem by remember { mutableStateOf("") }
    var editing by remember { mutableStateOf(false) }
    Column(Modifier.fillMaxWidth().padding(vertical = StySize.space4)) {
        Text("Ending", style = MaterialTheme.typography.headlineSmall, fontFamily = DisplayFont, color = sty.ink)
        if (editing) {
            var text by remember { mutableStateOf(shown?.text.orEmpty()) }
            OutlinedTextField(
                text, { text = it }, Modifier.fillMaxWidth().padding(top = StySize.space2), minLines = 4,
                textStyle = MaterialTheme.typography.bodyMedium.copy(color = sty.ink),
            )
            FlowRow(Modifier.padding(top = StySize.space2), horizontalArrangement = Arrangement.spacedBy(StySize.space2)) {
                Button({
                    editing = false
                    onChange(if (text.isBlank()) PathEnding("") else (shown ?: PathEnding("")).copy(text = text.trim()))
                }) { Text("Save") }
                TextButton({ editing = false }) { Text("Cancel") }
            }
            return@Column
        }
        if (shown != null) {
            shown.text.lines().filter { it.isNotBlank() }.forEach {
                Text(it, Modifier.padding(top = StySize.space2), color = sty.ink, style = MaterialTheme.typography.bodyMedium)
            }
            if (shown.stale) Text("Stops changed since this was written", Modifier.padding(top = StySize.space2), color = sty.honeyText, style = MaterialTheme.typography.labelMedium)
            val left = ItinQuiz.skippedTitles(entries, shown.skip)
            if (left.isNotEmpty()) Text(
                "Left out because they are locked or empty: ${left.joinToString(", ")}.",
                Modifier.padding(top = StySize.space2), color = sty.inkMuted, style = MaterialTheme.typography.bodySmall,
            )
        } else Text(
            "A few lines that sum up the whole path, written by your reader when you ask.",
            Modifier.padding(top = StySize.space2), color = sty.inkMuted, style = MaterialTheme.typography.bodySmall,
        )
        if (tooMany) Text("An ending takes up to ${ItinQuiz.MAX_PATH_NOTES} stops.", color = sty.inkMuted, style = MaterialTheme.typography.bodySmall)
        if (problem.isNotEmpty()) Text(problem, Modifier.padding(top = StySize.space2), color = sty.danger, style = MaterialTheme.typography.bodySmall)
        FlowRow(Modifier.padding(top = StySize.space2), horizontalArrangement = Arrangement.spacedBy(StySize.space2)) {
            val label = if (writing) "Writing…" else if (shown != null) "Write it again" else "Write the ending"
            OutlinedButton({
                writing = true; problem = ""
                scope.launch {
                    try {
                        val e = withContext(Dispatchers.IO) { SyncCore.current?.ending(ids) } ?: throw java.io.IOException("Pair with the atrium to write endings.")
                        onChange(e.copy(extra = ending?.extra.orEmpty()))
                    } catch (e: kotlinx.coroutines.CancellationException) { throw e } catch (e: Exception) {
                        problem = e.message ?: "Something went wrong."
                    } finally { writing = false }
                }
            }, enabled = !conflict && !tooMany && ids.isNotEmpty() && !writing) { Text(label) }
            if (shown != null && !conflict) {
                TextButton({ editing = true }) { Text("Edit") }
                TextButton({ onChange(PathEnding("")) }) { Text("Remove") }
            }
            if (ids.isNotEmpty()) Button(onQuiz) { Text("Quiz me on the whole path") }
        }
        last?.let { Text(ItinQuiz.scoreText(it), Modifier.padding(top = StySize.space1), color = sty.inkMuted, style = MaterialTheme.typography.bodySmall) }
    }
}
