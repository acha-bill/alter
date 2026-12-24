package world_test

import (
	"context"
	"testing"
	"time"

	"alter/internal/platform/testkit"
)

func TestAmbientSceneryIsSeparateFromSocialActivity(t *testing.T) {
	e, s := publicIsland(t)
	me := e.MemberWithAgent(t, "Ana", "Pip")
	now := e.Clock.Now()
	s.Clock = func() time.Time { return now }
	social := func() [9]int {
		t.Helper()
		var counts [9]int
		err := s.DB.QueryRow(context.Background(), `SELECT ARRAY[
            (SELECT count(*) FROM profiles), (SELECT count(*) FROM agents),
            (SELECT count(*) FROM agent_runtime), (SELECT count(*) FROM investigations),
            (SELECT count(*) FROM introductions), (SELECT count(*) FROM conversations),
            (SELECT count(*) FROM messages), (SELECT count(*) FROM notifications),
            (SELECT count(*) FROM world_events)]`).Scan(&counts)
		if err != nil {
			t.Fatal(err)
		}
		return counts
	}
	before := social()
	type snapshot struct {
		Walkers, Neighbours []any
		LastSeq             int64 `json:"last_seq"`
		Ambient             *struct {
			Revision   int64
			ServerTime time.Time `json:"server_time"`
			Residents  []map[string]any
			Settings   map[string]any
		}
	}
	read := func() snapshot {
		t.Helper()
		return testkit.Call[snapshot](t, e, me, "GET", "/v1/world", nil, 200)
	}
	e.Exec(t, `UPDATE admin_residents SET config=config || '{"private_note":"hidden"}'`)
	e.Exec(t, `UPDATE admin_world SET config=config || '{"private_note":"hidden"}'`)
	first := read()
	if len(first.Walkers)+len(first.Neighbours) != 0 || first.LastSeq != 0 || first.Ambient == nil ||
		len(first.Ambient.Residents) != 10 || !first.Ambient.ServerTime.Equal(now) {
		t.Fatal("expected only the ten seeded decorations, with server time")
	}
	if _, present := first.Ambient.Settings["private_note"]; present {
		t.Fatal("private setting leaked")
	}
	for _, r := range first.Ambient.Residents {
		if r["id"] == nil || r["avatar_id"] == nil || r["name"] != nil || r["active"] != nil || r["private_note"] != nil {
			t.Fatal("expected only public rendering data")
		}
	}
	hidden := first.Ambient.Residents[0]["id"]
	e.Exec(t, `UPDATE admin_residents SET config=config || '{"active":false}' WHERE id=$1::text::uuid`, hidden)
	e.Exec(t, `UPDATE admin_world SET revision=revision+1,config=config || '{"maximum":2}'`)
	next := read()
	if next.Ambient == nil || next.Ambient.Revision != first.Ambient.Revision+1 || len(next.Ambient.Residents) != 2 || next.Ambient.Residents[0]["id"] == hidden {
		t.Fatal("changed cap and inactive residents must take effect on next poll")
	}
	e.Exec(t, `UPDATE admin_residents SET config=config || '{"active":false}'`)
	if read().Ambient != nil {
		t.Fatal("empty roster exposed")
	}
	e.Exec(t, `UPDATE admin_residents SET config=config || '{"active":true}'`)
	e.Exec(t, `UPDATE admin_world SET config=config || '{"enabled":false}'`)
	if read().Ambient != nil {
		t.Fatal("disabled scenery exposed")
	}
	e.Exec(t, `UPDATE admin_world SET config=config || '{"enabled":true}'`)
	e.Exec(t, `ALTER TABLE admin_residents RENAME TO unavailable`)
	if read().Ambient != nil {
		t.Fatal("missing table should leave the map available")
	}
	if after := social(); after != before {
		t.Fatalf("polling affected member records: %v -> %v", before, after)
	}
}
