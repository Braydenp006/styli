package speak

import (
	"slices"
	"strings"
	"testing"
	"time"
)

var now = time.Date(2026, 12, 25, 9, 0, 0, 0, time.UTC) // a Friday

func TestTemplatesAreWhole(t *testing.T) {
	ts := Templates()
	if len(ts) != 11 || ts[len(ts)-1].Name != Plain {
		t.Fatal(len(ts))
	}
	for _, x := range ts {
		if x.About == "" || x.Spoken == "" || !strings.HasPrefix(x.Text, "# ") && !x.IsMeeting() {
			t.Errorf("%+v", x)
		}
		if got := Picked(ts, " \""+strings.ToUpper(x.Name)+"\".\n"); got.Name != x.Name {
			t.Errorf("%s picked as %s", x.Name, got.Name)
		}
	}
	if got := Picked(ts, "I think it is a poem"); !got.IsMeeting() {
		t.Error(got.Name)
	}
	if got := Picked(slices.DeleteFunc(slices.Clone(ts), Template.IsMeeting), "a poem"); got.Name != Plain { // into a note
		t.Error(got.Name)
	}
	if ask := WriteAsk(ts[4], "a >>> b", now); !strings.Contains(ask, "# 2026-12-25") || strings.Contains(ask, "a >>>") {
		t.Error(ask)
	}
}

func TestHoursAreAddedUpHere(t *testing.T) {
	got := Finish("```markdown\n# Hours\n\n| Date | Start | End | Break | Job |\n| --- | --- | --- | --- | --- |\n"+
		"| Monday | 8:00 AM | 4:30 PM | 30 min | Smith |\n| today | 7 am | 3 pm | 0 | Smith |\n| yesterday | 9:00 AM | 5:00 PM | 1:00 | Shop |\n| Friday | 10:00 PM | 6:00 AM | ? | ? |\n```", "", now)
	want := "# Hours\n\n| Date | Start | End | Break | Job | Total |\n| --- | --- | --- | --- | --- | --- |\n" +
		"| 2026-12-21 | 8:00 AM | 4:30 PM | 30 min | Smith | 8 |\n| 2026-12-25 | 7 am | 3 pm | 0 | Smith | 8 |\n| 2026-12-24 | 9:00 AM | 5:00 PM | 1:00 | Shop | 7 |\n" +
		"| 2026-12-25 | 10:00 PM | 6:00 AM | ? | ? | 8 |\n\n**Total: 31 hours**\n"
	if got != want {
		t.Fatalf("got:\n%s", got)
	}
}

func TestHoursThatCantBeReadAreNotGuessed(t *testing.T) {
	for _, r := range []string{"| Monday | ? | 4:30 PM | 0 | x |", "| Monday | 8 | 4 | 0 | x |", "| Monday | 8:00 AM | 4:00 AM | 0 | x |", "| Monday | 8:00 AM | 4:00 PM | 1 | x |", "| Monday | 8:00 AM |"} {
		got := Finish("| Date | Start | End | Break | Job |\n|---|---|---|---|---|\n"+r, "", now)
		if !strings.Contains(got, "| ? |\n") || strings.Contains(got, "Total:") {
			t.Errorf("%s gave\n%s", r, got)
		}
	}
}

func TestExpensesAreAddedUp(t *testing.T) {
	head := "| Date | Item | Amount |\n| --- | --- | --- |\n"
	for rows, want := range map[string]string{
		"| today | Gas | $42.50 |\n| today | Wood | 1,118.00 |":              "**Total: $1160.50**",
		"| today | Drive | 36 miles |\n| today | Post | 12 miles |":          "**Total: 48 miles**",
		"| today | Drive | 1 mile |\n| today | Ink | $5 |\n| x | y | 3.10 |": "**Total: 1 mile, $8.10**",
		"| today | Gas | ? |\n| today | Wood | $5 |":                         "",
		"| today | Gas | €4 |\n| today | Wood | $5 |":                        "",
	} {
		got := Finish(head+rows, "", now)
		if want == "" && strings.Contains(got, "Total") || !strings.Contains(got, want) {
			t.Errorf("%s gave\n%s", rows, got)
		}
	}
}

func TestFinishKeepsTheWordsAndDropsMarkup(t *testing.T) {
	if got := Finish(" ```\n``` ", "buy milk", now); got != "buy milk\n" {
		t.Errorf("%q", got)
	}
	if got := Finish("# A\n\n- [ ] Milk\n- [x](javascript:1) <script>", "", now); got != "# A\n\n- [ ] Milk\n- x &lt;script>\n" {
		t.Errorf("%q", got)
	}
}
