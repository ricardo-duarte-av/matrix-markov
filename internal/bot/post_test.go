package bot

import (
	"context"
	"path/filepath"
	"testing"
	"time"

	"maunium.net/go/mautrix/id"

	"matrix-markov/internal/config"
	"matrix-markov/internal/store"
)

func TestPostDelay(t *testing.T) {
	iv, j := time.Hour, 10*time.Minute
	for _, tc := range []struct {
		roll float64
		want time.Duration
	}{{0, 50 * time.Minute}, {0.5, time.Hour}, {0.999999, 70 * time.Minute}} {
		if got := postDelay(iv, j, tc.roll); (got - tc.want).Abs() > time.Second {
			t.Errorf("roll %v: got %v, want %v", tc.roll, got, tc.want)
		}
	}
	if got := postDelay(time.Second, 0, 0); got != time.Second {
		t.Errorf("no jitter: got %v", got)
	}
	if got := postDelay(0, 0, 0); got != time.Second {
		t.Errorf("floor: got %v", got)
	}
}

// TestPostUsesRecentContext checks that timed posts take their topic from
// the room's latest messages, including after a rebuild from the store.
func TestPostUsesRecentContext(t *testing.T) {
	ctx := context.Background()
	st, err := store.Open(filepath.Join(t.TempDir(), "markov.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	room := id.RoomID("!r:example.org")
	rooms := map[id.RoomID]config.RoomSettings{
		room: {Order: 1, MinWords: 1, MaxWords: 10, Learn: true, MinLearnWords: 1},
	}
	brain := must(NewBrain(ctx, st, nil, rooms))
	if got := brain.Post(ctx, room); got != "" {
		t.Fatalf("empty room posted %q", got)
	}
	// Two unrelated topics; the newest messages are all about penguins.
	mustLearn(t, brain, room, "$a", "@u:example.org", "the volcano erupted lava today")
	mustLearn(t, brain, room, "$b", "@u:example.org", "a volcano makes lava rivers")
	for i, s := range []string{"penguins swim in cold water", "penguins waddle on ice", "cold penguins huddle together", "ice keeps penguins happy", "penguins eat fish"} {
		evt := id.EventID("$p" + string(rune('0'+i)))
		mustLearn(t, brain, room, string(evt), "@u:example.org", s)
		brain.Observe(room, s)
	}
	for _, br := range []*Brain{brain, must(NewBrain(ctx, st, nil, rooms))} { // live, then rebuilt
		volcano := 0
		for range 200 {
			if out := br.Post(ctx, room); containsWord(out, "volcano") || containsWord(out, "lava") {
				volcano++
			}
		}
		// Ignoring the context, about a third would be; with it, almost none.
		if volcano > 20 {
			t.Errorf("timed posts ignore recent context: %d/200 about volcanoes", volcano)
		}
	}
}

func TestHeard(t *testing.T) {
	ctx := context.Background()
	st, err := store.Open(filepath.Join(t.TempDir(), "markov.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	room := id.RoomID("!r:example.org")
	brain := must(NewBrain(ctx, st, nil, map[id.RoomID]config.RoomSettings{room: {Order: 1}}))
	if brain.Heard(room) {
		t.Fatal("heard before anyone spoke")
	}
	brain.Observe(room, "https://example.org") // no learnable text, but still someone speaking
	if !brain.Heard(room) {
		t.Fatal("did not hear a message")
	}
	brain.Spoke(room)
	if brain.Heard(room) {
		t.Fatal("still heard after the bot spoke")
	}
	if brain.Heard("!other:example.org") {
		t.Fatal("heard in an unknown room")
	}
}
