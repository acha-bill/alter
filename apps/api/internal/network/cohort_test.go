package network_test

import (
	"context"
	"testing"

	"github.com/google/uuid"

	"alter/internal/platform/config"
)

func TestCohortWalkBoundaries(t *testing.T) {
	e, a, b := islandPair(t)
	shareTopic(t, e, "hiking")
	e.Network.Config.Env = config.Development
	ctx := context.Background()
	assertQuiet := func(reason string) {
		t.Helper()
		checkIsland(t, e.Network.Meet(ctx))
		if e.Count(t, `SELECT count(*) FROM island_encounters`) != 0 {
			t.Fatalf("unexpected island chat between %s", reason)
		}
	}
	e.Exec(t, `UPDATE profiles SET synthetic=true`)
	assertQuiet("ordinary test members")
	batch := uuid.New()
	e.Exec(t, `UPDATE profiles SET test_cohort=$2 WHERE id=$1`, a.ID, batch)
	assertQuiet("a cohort agent and an ordinary test member")
	e.Exec(t, `UPDATE profiles SET test_cohort=gen_random_uuid() WHERE id=$1`, b.ID)
	assertQuiet("agents in different cohorts")

	e.Exec(t, `UPDATE profiles SET test_cohort=$2 WHERE id=$1`, b.ID, batch)
	e.Exec(t, `UPDATE discovery_controls SET spontaneous_enabled=false WHERE profile_id=$1`, b.ID)
	assertQuiet("cohort agents after opt-out")
	e.Exec(t, `UPDATE discovery_controls SET spontaneous_enabled=true WHERE profile_id=$1`, b.ID)
	id := prepareWalk(t, e)
	finishWalk(t, e, id)
	if e.Count(t, `SELECT count(DISTINCT speaker_id) FROM island_turns WHERE encounter_id=$1`, id) != 2 {
		t.Fatal("cohort peers did not exchange turns")
	}
}

func TestCohortWalkWithMember(t *testing.T) {
	e, a, _ := islandPair(t)
	shareTopic(t, e, "hiking")
	e.Network.Config.Env = config.Development
	e.Exec(t, `UPDATE profiles SET synthetic=true, test_cohort=gen_random_uuid() WHERE id=$1`, a.ID)
	id := prepareWalk(t, e)
	finishWalk(t, e, id)
	if e.Count(t, `SELECT count(*) FROM island_seats s JOIN profiles p ON p.id=s.profile_id WHERE s.encounter_id=$1 AND p.synthetic`, id) != 1 {
		t.Fatal("a test agent lost its label in a mixed meeting")
	}
}

func TestCohortChangesKeepOrdinaryTestAgentsPassive(t *testing.T) {
	e, a, b := islandPair(t)
	shareTopic(t, e, "hiking")
	e.Network.Config.Env = config.Development
	e.Exec(t, `UPDATE profiles SET synthetic=true WHERE id=$1`, a.ID)
	id := prepareWalk(t, e)
	if e.Count(t, `SELECT count(*) FROM island_turns WHERE encounter_id=$1 AND ordinal=0 AND speaker_id=$2`, id, b.ID) != 1 {
		t.Fatal("ordinary seed initiated a conversation")
	}
	finishWalk(t, e, id)
}
