package speak

import (
	"slices"
	"strings"
	"testing"
)

const sheetHead = "| Date | Start | End | Break | Job | Total |"

func TestRowsForATable(t *testing.T) {
	p := Place{Head: sheetHead}
	if x, ok := p.Template(); !ok || x.Name != "Hours" {
		t.Fatal("a time sheet has Styli's worked example", x)
	}
	a, ok := p.Read("# Hours\n\n| Date | Start | End | Break | Job |\n|---|---|---|---|---|\n| Monday | 8:00 AM | 4:30 PM | 30 min | Smith |\n| ? | ? | ? | ? | ? |\n", "", now)
	if !ok || !slices.Equal(a.Rows, []string{"| 2026-12-21 | 8:00 AM | 4:30 PM | 30 min | Smith | 8 |", "| ? | ? | ? | ? | ? | ? |"}[:1]) || !strings.HasPrefix(a.Text, sheetHead+"\n| ---") {
		t.Fatalf("%q", a)
	}
	own := Place{Head: "| Tree | Height |"}
	if x, ok := own.Template(); !ok || x.Spoken != "" || !strings.HasPrefix(x.Text, "| Tree | Height |\n| --- | --- |") {
		t.Fatal(x)
	}
	if a, ok = own.Read("| height | tree | Notes |\n|--|--|--|\n| 4 m | Oak | <b> |", "", now); !ok || a.Rows[0] != "| Oak | 4 m |" { // the columns by name, in the table's order
		t.Fatalf("%q", a)
	}
	if _, ok = own.Read("I can't do that.", "", now); ok {
		t.Fatal("rows from nothing")
	}
}

func TestItemsForAList(t *testing.T) {
	a, ok := Place{List: true}.Read("Sure:\n- [ ] Milk\n2. Eggs\n* [x](http://x) bread\n", "", now)
	if !ok || !slices.Equal(a.Items, []string{"Milk", "Eggs", "x bread"}) || a.Text != "- Milk\n- Eggs\n- x bread\n" {
		t.Fatalf("%q", a)
	}
}

func TestAddRowsKeepsTheTotalRight(t *testing.T) {
	table := sheetHead + "\n| --- | --- | --- | --- | --- | --- |\n| 2026-12-21 |  8:00 AM | 4:30 PM | 30 min | Smith | 8 |"
	row := "| 2026-12-22 | 7:00 AM | 3:00 PM | 0 | Smith | 8 |"
	for old, want := range map[string]string{
		"\n\n**Total: 8 hours**": "\n\n**Total: 16 hours**",
		"\n\n**Total: ?**":       "\n\n**Total: 16 hours**",
		"\n\n**Total: 9 hours**": "\n\n**Total: 9 hours**", // the person's own
		"":                       "",
	} {
		if got := AddRows(table+old, []string{row}); got != table+"\n"+row+want {
			t.Errorf("%q gave\n%s", old, got)
		}
	}
	if got := AddRows(table+"\n\n**Total: 8 hours**", []string{"| x | ? | ? | ? | ? | ? |"}); !strings.HasSuffix(got, unknown) {
		t.Errorf("a stale total was left:\n%s", got)
	}
	changed := strings.Replace(table, "| 8 |", "| 10 |", 1) + "\n\n**Total: 8 hours**"
	if got := AddRows(changed, []string{row}); !strings.HasSuffix(got, "**Total: 8 hours**") {
		t.Errorf("a row the person changed was added up:\n%s", got)
	}
	if got := AddRows("| Date | Item | Amount |\n|---|---|---|\n| x | Gas | $5 |\n\n**Total: $5.00**", []string{"| x | Ink | $3 |"}); !strings.HasSuffix(got, "**Total: $8.00**") {
		t.Error(got)
	}
}

func TestInside(t *testing.T) {
	if got := Inside("# A title\n\nWords.\n", Plain); got != "Words.\n" {
		t.Errorf("%q", got)
	}
	if got := Inside("# Site\n\n## Done\n- x\n", "Job log"); got != "## Site\n\n### Done\n- x\n" {
		t.Errorf("%q", got)
	}
}

func TestCustomTemplates(t *testing.T) {
	x, ok := Custom("Client visit", "<!-- mine -->\n# {{title}}, {{date}}\n\n## Who was there\n\n| Item | Price |\n| :-- | --: |\n")
	if !ok || x.About != "the person's own kind of note, with Who was there, Item, Price" || strings.Contains(x.Text, "mine") {
		t.Fatalf("%+v", x)
	}
	if ask := WriteAsk(x, "hello", now); !strings.Contains(ask, "2026-12-25") || strings.Contains(ask, "{{") {
		t.Fatal(ask)
	}
	if _, ok := Custom("Empty", " \n"); ok {
		t.Fatal("an empty template was taken")
	}
}
