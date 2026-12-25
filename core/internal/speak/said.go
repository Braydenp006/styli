package speak

import (
	"regexp"
	"strconv"
	"strings"
)

// The reader sometimes writes a time nobody said ("seven to three thirty" as 7:30 to 3:30), and a time sheet would then
// be wrong with nothing to show it. So the times said are worked out here too, and one that is not among them is "?".

var numberWords = map[string]int{"oh": 0, "o": 0, "zero": 0, "one": 1, "two": 2, "three": 3, "four": 4, "five": 5, "six": 6, "seven": 7, "eight": 8, "nine": 9,
	"ten": 10, "eleven": 11, "twelve": 12, "thirteen": 13, "fourteen": 14, "fifteen": 15, "sixteen": 16, "seventeen": 17, "eighteen": 18, "nineteen": 19,
	"twenty": 20, "thirty": 30, "forty": 40, "fourty": 40, "fifty": 50, "noon": 12, "midday": 12, "midnight": 12, "quarter": 15, "half": 30}

var wordRe = regexp.MustCompile(`\d+|\p{L}+`)

// timesSaid is every time of day words may hold, in minutes on a 12-hour clock: where they can be heard two ways ("ten
// to six"), both. It is nil when it finds none, as in a language it doesn't know, and then nothing is checked.
func timesSaid(words string) map[int]bool {
	var toks []string
	var nums []int // each token's number, or -1
	for _, t := range wordRe.FindAllString(strings.ToLower(words), -1) {
		n, ok := numberWords[t]
		if d, err := strconv.Atoi(t); err == nil {
			n, ok = d, true
		}
		if !ok {
			n = -1
		}
		if k := len(nums) - 1; k >= 0 && n >= 0 && n < 10 && nums[k] >= 20 && nums[k] <= 50 && nums[k]%10 == 0 && toks[k][0] > '9' && t[0] > '9' {
			nums[k] += n // "forty five"
			continue
		}
		toks, nums = append(toks, t), append(nums, n)
	}
	out := map[int]bool{}
	add := func(h, m int) {
		if h >= 0 && h <= 24 && m >= 0 && m < 60 {
			out[(h*60+m)%720] = true
		}
	}
	at := func(i int) int {
		if i < len(nums) {
			return nums[i]
		}
		return -1
	}
	for i, n := range nums {
		if n < 0 {
			continue
		}
		add(n, 0)
		if n >= 100 { // "730", "0800"
			add(n/100, n%100)
		}
		next := at(i + 1)
		add(n, next) // "seven thirty", "7:30"
		if next == 0 {
			add(n, at(i+2)) // "eight oh five"
		}
		if n >= 60 {
			continue
		}
		j := i + 1
		if j < len(toks) && strings.HasPrefix(toks[j], "min") {
			j++
		}
		if j < len(toks) && at(j+1) >= 0 {
			switch toks[j] {
			case "past", "after":
				add(at(j+1), n)
			case "to", "of", "before", "till", "til":
				add((at(j+1)+11)%12, 60-n)
			}
		}
		if toks[i] == "half" {
			add(next, 30) // "half eight"
		}
	}
	if len(out) == 0 {
		return nil
	}
	return out
}
