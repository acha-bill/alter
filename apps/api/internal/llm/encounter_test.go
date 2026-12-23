package llm

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"
	"unicode/utf8"
)

func sampleEncounter() EncounterInput {
	return EncounterInput{
		ProfileID: testProfile, Seed: "internal-seed", Place: "Coffee Shop", Scene: "A coffee counter and outdoor tables",
		Personalities: []string{"curious_explorer", "quiet_observer"}, Speakers: []int{0, 1, 0, 1},
	}
}

func TestLocalEncounters(t *testing.T) {
	r := NewRules(testCatalog(t))
	openings := map[string]bool{}
	for _, d := range r.c.world.Districts() {
		if _, ok := islandTalk[d.ID]; !ok {
			t.Errorf("place missing a local exchange: %s", d.ID)
		}
		in := sampleEncounter()
		in.Place, in.Scene = d.Name, d.Scene
		lines, err := r.WriteEncounter(t.Context(), in)
		if err != nil || len(lines) != 4 {
			t.Fatalf("%s returned %d turns, error %v", d.ID, len(lines), err)
		}
		if openings[lines[0]] {
			t.Errorf("repeated opener at %s", d.ID)
		}
		openings[lines[0]] = true
		for i, line := range lines {
			if line == "" || hasContact(line) || screen(line) != nil || utf8.RuneCountInString(line) > 140 {
				t.Errorf("bad turn %d at %s", i, d.ID)
			}
		}
	}
	in := sampleEncounter()
	in.Topic, in.Meetings, in.PreviousPlace = "Photography", 2, "Public Library"
	for _, speakers := range [][]int{{0, 1, 0, 1}, {0, 1, 0, 1, 0, 1}, {0, 1, 0, 1, 0, 1, 0, 1}, {0, 1, 2, 0, 1, 2, 0, 2}} {
		in.Speakers = speakers
		if speakers[2] == 2 {
			in.Personalities = append(in.Personalities, "dry_wit")
		}
		variants := map[string]bool{}
		for n := range 20 {
			in.Seed = strconv.Itoa(n)
			lines, err := r.WriteEncounter(t.Context(), in)
			if err != nil || len(lines) != len(speakers) {
				t.Fatalf("got %d turns, error %v", len(lines), err)
			}
			if !strings.Contains(lines[0], in.PreviousPlace) || !containsFold(strings.Join(lines, " "), in.Topic) {
				t.Error("missing previous place or shared topic")
			}
			if speakers[2] == 2 && (!askToJoin.MatchString(lines[2]) || !welcome.MatchString(lines[3])) {
				t.Error("missing join request or welcome")
			}
			if strings.HasSuffix(lines[len(lines)-1], "?") {
				t.Error("unfinished exchange")
			}
			variants[strings.Join(lines, " ")] = true
		}
		if len(variants) < 3 {
			t.Error("encounters repeat across seeds")
		}
	}
}

func TestEncounterBatch(t *testing.T) {
	in := sampleEncounter()
	in.Topic, in.Meetings, in.PreviousPlace = "Photography", 1, "Public Library"
	in.Personalities[1] = "untrusted-personality"
	in.Personalities = append(in.Personalities, "dry_wit")
	in.Speakers = []int{0, 1, 2, 0, 1, 2, 0, 2}
	want := []string{"We met at Public Library! Trying coffee photography now?", "Maybe. The counter has good light.", "Can I join in?", "Of course. Which angle would you pick?", "The edge of the counter?", "Lower. Get the tables in too.", "Like a tiny skyline.", "Exactly. A city of cups."}
	request := make(chan string, 1)
	s := newStub(t, func(w http.ResponseWriter, r *http.Request) {
		b, _ := io.ReadAll(r.Body)
		request <- string(b)
		says(map[string]any{"lines": want})(w, r)
	})
	got, err := s.WriteEncounter(t.Context(), in)
	if err != nil || !slices.Equal(got, want) || s.calls.Load() != 1 {
		t.Fatalf("batch rejected or not delivered once: outcome %s, error %v", s.outcome(), err)
	}
	if len(s.usage.spends) != 1 || s.usage.spends[0].Purpose != "island_encounter" || s.usage.spends[0].ProfileID != in.ProfileID || len(s.usage.settled) != 1 {
		t.Fatal("wrong spend reservation or settlement")
	}
	raw := <-request
	for _, private := range []string{in.ProfileID, in.Seed, in.Personalities[1]} {
		if strings.Contains(raw, private) {
			t.Error("private input sent to provider")
		}
	}
	if strings.Contains(s.log.String(), in.Topic) || strings.Contains(s.log.String(), want[0]) {
		t.Error("dialogue leaked into logs")
	}
	var payload struct {
		Input string
		Store bool
	}
	var scene encounterScene
	if json.Unmarshal([]byte(raw), &payload) != nil || payload.Store || json.Unmarshal([]byte(payload.Input), &scene) != nil || !slices.Equal(scene.Speakers, in.Speakers) ||
		scene.Topic != in.Topic || scene.Scene != in.Scene || scene.PreviousPlace != in.PreviousPlace || scene.Meetings != 1 || len(scene.Voices) != 3 {
		t.Fatal("missing public context or incorrect storage option")
	}
}

func TestEncounterRejectsUntrustedInput(t *testing.T) {
	s := newStub(t, raw(500, ""))
	for _, change := range []func(*EncounterInput){
		func(i *EncounterInput) { i.Scene = "private note" },
		func(i *EncounterInput) { i.Topic = "private note" },
		func(i *EncounterInput) { i.Topic = "Christian community" },
		func(i *EncounterInput) { i.Place = "private place" },
		func(i *EncounterInput) { i.PreviousPlace = "Coffee Shop" },
		func(i *EncounterInput) { i.Speakers = []int{0, 1, 1, 0} },
		func(i *EncounterInput) { i.Speakers = []int{0, 1, 2, 0} },
		func(i *EncounterInput) { i.Speakers = []int{0, 1} },
		func(i *EncounterInput) { i.Personalities = nil },
	} {
		in := sampleEncounter()
		change(&in)
		if lines, err := s.WriteEncounter(t.Context(), in); !errors.Is(err, ErrInput) || len(lines) != 0 {
			t.Error("did not reject untrusted input")
		}
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if _, err := s.WriteEncounter(ctx, sampleEncounter()); !errors.Is(err, context.Canceled) {
		t.Error("cancellation lost")
	}
	if s.calls.Load() != 0 || len(s.usage.spends) != 0 {
		t.Error("invalid or cancelled input reached provider")
	}
}

func TestEncounterFallback(t *testing.T) {
	in := sampleEncounter()
	good := []string{"Window or counter?", "Counter.", "For the view?", "For the coffee."}
	for _, tc := range []struct {
		outcome string
		handler http.HandlerFunc
	}{
		{"invalid", says(map[string]any{"lines": good[:3]})},
		{"invalid", says(map[string]any{"lines": []string{good[0], "My human lives in London.", good[2], good[3]}})},
		{"budget", raw(500, "")},
		{"timeout", func(w http.ResponseWriter, r *http.Request) { time.Sleep(40 * time.Millisecond) }},
	} {
		t.Run(tc.outcome, func(t *testing.T) {
			s := newStub(t, tc.handler)
			if tc.outcome == "budget" {
				s.usage.err = ErrBudget
			}
			if tc.outcome == "timeout" {
				s.opts.TotalLimit = 15 * time.Millisecond
			}
			want, _ := s.rules.WriteEncounter(t.Context(), in)
			got, err := s.WriteEncounter(t.Context(), in)
			if err != nil || !slices.Equal(got, want) || s.outcome() != tc.outcome {
				t.Fatalf("fallback mismatch: outcome %s, error %v", s.outcome(), err)
			}
			if tc.outcome == "budget" && s.calls.Load() != 0 {
				t.Error("contacted provider after budget exhausted")
			}
		})
	}
}

func TestEncounterOutputChecks(t *testing.T) {
	s, err := testCatalog(t).encounterScene(sampleEncounter())
	if err != nil {
		t.Fatal(err)
	}
	lines := []string{"Window or counter?", "Counter.", "For the view?", "For the coffee."}
	if !s.valid(lines) {
		t.Fatal("valid short exchange rejected")
	}
	for i, bad := range []string{"", "My human is a doctor.", "I've got anxiety.", "Here's my email.", "Call me on 555 555 5555.", "Try @someone.", "See you again!", "Window or counter?", "a\nb", "Let's go on a date.", "Meet me on Friday.", "Visit https://example.test", strings.Repeat("x", 141)} {
		lines[1] = bad
		if s.valid(lines) {
			t.Errorf("accepted unsafe or unsupported output %d", i)
		}
	}
}
