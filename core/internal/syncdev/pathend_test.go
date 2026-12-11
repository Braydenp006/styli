package syncdev

import (
	"context"
	"encoding/json"
	"errors"
	"net"
	"reflect"
	"testing"

	"styli/core/internal/aiqueue"
	"styli/core/internal/devicekey"
	"styli/core/internal/syncsrv"
)

type fakeEnds struct {
	got   [][]string
	focus string
	err   error
}

func (f *fakeEnds) Ending(_ context.Context, ids []string) (string, string, []string, error) {
	f.got = append(f.got, ids)
	return "The whole path.", "0123456789abcdef", []string{"x"}, f.err
}

func (f *fakeEnds) Quiz(_ context.Context, ids []string, focus string) ([]aiqueue.QuizQuestion, []string, error) {
	f.got, f.focus = append(f.got, ids), focus
	return []aiqueue.QuizQuestion{{Question: "Q?", Choices: []string{"a", "b", "c", "d"}, Answer: 2, Note: "a"}}, nil, f.err
}

// A device asks the atrium's reader for an ending and a quiz: the stops go in order, with the focus, and what comes
// back is the reader's; a refusal comes back by name, and an atrium with no reader says so.
func TestEndingAndQuizAreAskedOfTheAtrium(t *testing.T) {
	w := newWorld(t)
	serve := func(p syncsrv.PathEnder) *Engine {
		key := must(devicekey.Load(t.TempDir()))
		ln := must(net.Listen("tcp", "127.0.0.1:0"))
		deps := syncsrv.Deps{Vault: w.a.v, Logf: t.Logf}
		if p != nil {
			deps.PathEnds = p
		}
		s := syncsrv.NewServer(deps, key, w.a.devs)
		go s.Serve(ln)
		t.Cleanup(func() { s.Shutdown(context.Background()) })
		return New(w.d1.v, nil, syncsrv.ClientTLS(w.d1.k, key.ID), ln.Addr().String(), t.Logf)
	}
	f := &fakeEnds{}
	b, err := serve(f).Ending(context.Background(), []string{"b", "a"})
	var end struct {
		Text, Made string
		Skip       []string
	}
	if err != nil || json.Unmarshal(b, &end) != nil || end.Text != "The whole path." || end.Made != "0123456789abcdef" || !reflect.DeepEqual(end.Skip, []string{"x"}) {
		t.Fatalf("%s %v", b, err)
	}
	b, err = serve(f).Quiz(context.Background(), []string{"a", "b"}, "b")
	var quiz struct {
		Questions []aiqueue.QuizQuestion
		Skip      []string
	}
	if err != nil || json.Unmarshal(b, &quiz) != nil || len(quiz.Questions) != 1 || quiz.Questions[0].Answer != 2 || quiz.Skip == nil {
		t.Fatalf("%s %v", b, err)
	}
	if !reflect.DeepEqual(f.got, [][]string{{"b", "a"}, {"a", "b"}}) || f.focus != "b" {
		t.Fatalf("asked %v, focus %q", f.got, f.focus)
	}
	f.err = aiqueue.ErrNothingToRead
	if _, err := serve(f).Ending(context.Background(), []string{"a"}); OverviewRefusal(err) != "nothing_to_read" {
		t.Fatalf("nothing to read: %v", err)
	}
	f.err = aiqueue.ErrBadQuiz
	if _, err := serve(f).Quiz(context.Background(), []string{"a"}, ""); OverviewRefusal(err) != "bad_quiz" {
		t.Fatalf("bad quiz: %v", err)
	}
	if _, err := serve(nil).Quiz(context.Background(), []string{"a"}, ""); !errors.Is(err, ErrNoReader) {
		t.Fatalf("no reader: %v", err)
	}
}
