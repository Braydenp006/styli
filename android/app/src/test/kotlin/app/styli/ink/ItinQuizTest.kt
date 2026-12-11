package app.styli.ink

import org.junit.Assert.assertEquals
import org.junit.Assert.assertNull
import org.junit.Assert.assertTrue
import org.junit.Test

/** A path's ending and quizzes on the tablet; the same cases as the web's itinquiz tests. */
class ItinQuizTest {
    private val entries = listOf(
        SyncCore.PathEntry("A", "a.md", "a", "", "here"),
        SyncCore.PathEntry("Typed by hand", "x.md", "", "", "missing"),
        SyncCore.PathEntry("B", "b.md", "b", "", "not_here"),
        SyncCore.PathEntry("C", "c.md", "c", "", "trash"),
        SyncCore.PathEntry("D", "d.md", "d", "", "here"),
    )

    @Test fun aQuizAtAStopIsOnThatStopAndTheOnesBeforeIt() {
        assertEquals(listOf("a") to "a", ItinQuiz.quizNotes(entries, 0))
        assertEquals(listOf("a", "b") to "b", ItinQuiz.quizNotes(entries, 2))
        assertEquals(listOf("a", "b", "d") to "d", ItinQuiz.quizNotes(entries, 4))
        assertEquals(listOf("a", "b") to "", ItinQuiz.quizNotes(entries, 3)) // a stop in the trash is no focus
        assertEquals(listOf("a", "b", "d") to "", ItinQuiz.quizNotes(entries, null)) // the whole path
        assertEquals(listOf("a", "b", "d"), ItinQuiz.endingNotes(entries))
        assertEquals(listOf("A", "D"), ItinQuiz.skippedTitles(entries, listOf("d", "a")))
    }

    @Test fun aQuizDeepInALongPathKeepsTheNearestStops() {
        val long = (0 until 80).map { SyncCore.PathEntry("N$it", "n$it.md", "n$it", "", "here") }
        val (notes, focus) = ItinQuiz.quizNotes(long, 70)
        assertEquals(ItinQuiz.MAX_PATH_NOTES, notes.size)
        assertEquals("n70", notes.last())
        assertEquals("n70", focus)
    }

    @Test fun theCoresQuizIsReadAndBadQuestionsAreDropped() {
        val json = """{"questions":[
            {"question":"What rises?","choices":["Dough","Salt","Pan","Oven"],"answer":0,"why":"Yeast.","note":"a"},
            {"question":"No choices","choices":[],"answer":0},
            {"question":"Answer out of range","choices":["x","y"],"answer":5},
            {"question":"Second","choices":["p","q","r","s"],"answer":3}
        ],"skip":["c"]}"""
        val (qs, skip) = ItinQuiz.parse(json)
        assertEquals(2, qs.size)
        assertEquals(QuizQuestion("What rises?", listOf("Dough", "Salt", "Pan", "Oven"), 0, "Yeast.", "a"), qs[0])
        assertEquals("", qs[1].note)
        assertEquals(listOf("c"), skip)
    }

    @Test fun scoresAreKeptPerPathAndStopNewestPathsFirst() {
        var js: String? = null
        assertNull(ItinScores.last(js, "p1", "a"))
        js = ItinScores.set(js, "p1", "a", 3, 5, 1000)
        js = ItinScores.set(js, "p1", ItinQuiz.END, 5, 5, 2000)
        js = ItinScores.set(js, "p2", "a", 1, 5, 3000)
        assertEquals(QuizScore(3, 5, 1000), ItinScores.last(js, "p1", "a"))
        assertEquals(QuizScore(5, 5, 2000), ItinScores.last(js, "p1", ItinQuiz.END))
        assertNull(ItinScores.last(js, "p2", ItinQuiz.END))
        assertEquals("Last quiz: 3 of 5", ItinQuiz.scoreText(QuizScore(3, 5, 0)))
        assertNull(ItinScores.last("{not json", "p1", "a"))
        repeat(60) { js = ItinScores.set(js, "q$it", "a", 1, 5) }
        assertNull(ItinScores.last(js, "p1", "a")) // only the 50 most recent paths are kept
        assertTrue(ItinScores.last(js, "q59", "a") != null)
    }
}
