package app

import (
	"context"
	"testing"

	"github.com/google/uuid"

	"alter/internal/platform/testkit"
)

// One participant supplied this interest. Even an indirect reference to it
// must disappear for the entire group if any participant disallows it.
func TestIslandSpeakerInterestPermissions(t *testing.T) {
	e := testkit.New(t)
	owner := e.MemberWithAgent(t, "Ana", "Quill")
	peer := e.MemberWithAgent(t, "Ben", "Fern")
	guest := e.MemberWithAgent(t, "Cy", "Sky")
	id, fact := uuid.New(), uuid.New()
	e.Exec(t, `INSERT INTO memories (id,profile_id,category,key,body,visibility,source)
		VALUES ($1,$2,'interests','interest.tennis','Tennis','shareable','onboarding')`, fact, owner.ID)
	e.Exec(t, `INSERT INTO island_encounters (live,id,district,category,state,started_at,updated_at,next_at,expires_at)
		VALUES (true,$1,'cafe','community','closed',now(),now(),now(),now())`, id)
	e.Exec(t, `INSERT INTO island_seats (encounter_id,profile_id,seat,active,interest_ids)
		VALUES ($1,$2,0,false,ARRAY[$5::uuid]),($1,$3,1,false,'{}'),($1,$4,2,false,'{}')`, id, owner.ID, peer.ID, guest.ID, fact)
	e.Exec(t, `INSERT INTO island_turns(encounter_id,ordinal,speaker_id,body,published_at)
		VALUES ($1,0,$2,gen_random_uuid()::text,now())`, id, owner.ID)
	check := func(want bool) {
		t.Helper()
		var got bool
		if err := e.Deps.DB.QueryRow(context.Background(), "SELECT EXISTS(SELECT 1 FROM visible_island_encounters WHERE id=$1)", id).Scan(&got); err != nil || got != want {
			t.Fatalf("visible = %v, want %v, err = %v", got, want, err)
		}
	}
	check(true)
	e.Exec(t, `INSERT INTO discovery_controls(profile_id,excluded_topics) VALUES ($1,'{tennis}')
		ON CONFLICT (profile_id) DO UPDATE SET excluded_topics=excluded.excluded_topics`, guest.ID)
	check(false)
	e.Exec(t, `UPDATE discovery_controls SET excluded_topics='{}' WHERE profile_id=$1`, guest.ID)
	check(true)
	e.Exec(t, `INSERT INTO disclosure_overrides(profile_id,intention_category,memory_category,visibility)
		VALUES ($1,'community','interests','ask')`, owner.ID)
	check(false)
	e.Exec(t, `DELETE FROM disclosure_overrides WHERE profile_id=$1`, owner.ID)
	check(true)
	e.Exec(t, `UPDATE memories SET review_after=now() WHERE id=$1`, fact)
	check(false)
	e.Exec(t, `UPDATE memories SET review_after=NULL,updated_at=now() WHERE id=$1`, fact)
	check(false)
	e.Exec(t, `DELETE FROM memories WHERE id=$1`, fact)
	check(false)
}
