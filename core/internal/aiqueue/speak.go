package aiqueue

import (
	"context"
	"time"

	"styli/core/internal/speak"
)

// WriteSpoken has a reader write what a person said as a note, and answers it with the name of the template used.
// template is that name when the person chose one; "" lets the reader pick. Speech too long for the reader comes back
// as it was said. askFn is a reader or an on-device runner, as in FillOutWith.
func WriteSpoken(ctx context.Context, askFn func(ctx context.Context, system, user string) (string, error), words, template string, now time.Time) (note, used string, err error) {
	if askFn == nil {
		return "", "", ErrNoReader
	}
	if len(words) > speak.MaxWords { // shortcut: not written up; split it as audire.Asks does if people speak this long
		return speak.Finish("", words, now), speak.Plain, nil
	}
	ts := speak.Templates()
	pick := template
	if pick == "" {
		if pick, err = askFn(ctx, promptFor("speakpick"), speak.PickAsk(ts, words)); err != nil {
			return "", "", err
		}
	}
	t := speak.Picked(ts, pick)
	answer, err := askFn(ctx, promptFor("speak"), speak.WriteAsk(t, words, now))
	if err != nil {
		return "", "", err
	}
	return speak.Finish(answer, words, now), t.Name, nil
}
