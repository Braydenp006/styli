package speak

import (
	"strings"
	"testing"
)

func TestTimesNobodySaidAreNotWritten(t *testing.T) {
	sheet := func(start, end string) string {
		return "| Date | Start | End | Break | Job |\n|--|--|--|--|--|\n| Tuesday | " + start + " | " + end + " | 0 | x |"
	}
	for _, c := range []struct{ words, start, end, want string }{
		{"seven to three thirty", "7:30 AM", "3:30 PM", "| ? | 3:30 PM |"},
		{"7 to 3:30", "7:30 AM", "3:30 PM", "| ? | 3:30 PM |"},
		{"seven to three thirty", "7:00 AM", "3:30 PM", "| 7:00 AM | 3:30 PM |"},
		{"quarter past eight til noon", "8:15 AM", "12:00 PM", "| 8:15 AM | 12:00 PM |"},
		{"quarter to nine to half past five", "8:45 AM", "5:30 PM", "| 8:45 AM | 5:30 PM |"},
		{"ten minutes to nine until eight oh five", "8:50 AM", "8:05 PM", "| 8:50 AM | 8:05 PM |"},
		{"six forty five to 1530", "6:45 AM", "15:30", "| 6:45 AM | 15:30 |"},
		{"ten to, no wait, nine to six", "9:00 AM", "6:00 PM", "| 9:00 AM | 6:00 PM |"},
		{"de huit heures à midi", "8:00 AM", "12:00 PM", "| 8:00 AM | 12:00 PM |"}, // no number it knows: not checked
	} {
		if got := Finish(sheet(c.start, c.end), c.words, now); !strings.Contains(got, c.want) {
			t.Errorf("%s gave\n%s", c.words, got)
		}
	}
}
