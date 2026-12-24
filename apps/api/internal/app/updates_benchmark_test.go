package app

import (
	"encoding/json"
	"testing"

	"alter/internal/platform/testkit"
)

// Regular walks can produce a long history with the same partner. Measure
// the full request including permissions, counts and previous meeting lookup.
func BenchmarkAgentUpdates(b *testing.B) {
	e := testkit.New(b)
	e.Use(Modules(e.Deps)...)
	me, peer := e.MemberWithAgent(b, "Ana", "Milo"), e.MemberWithAgent(b, "Ben", "Fern")
	e.Exec(b, `WITH chats AS (
		INSERT INTO island_encounters(live,district,category,state,started_at,updated_at,next_at,expires_at)
		SELECT true,'cafe','community','closed',at,at,at,at FROM (
		  SELECT now() - n * interval '1 hour' AS at FROM generate_series(1,1000) n
		) times RETURNING id,started_at
	), seats AS (
		INSERT INTO island_seats(encounter_id,profile_id,seat,active)
		SELECT id,$1::uuid,0,false FROM chats UNION ALL SELECT id,$2::uuid,1,false FROM chats
		RETURNING encounter_id,profile_id,seat
	)
	INSERT INTO island_turns(encounter_id,ordinal,speaker_id,body,published_at)
	SELECT id,0,profile_id,gen_random_uuid()::text,started_at FROM seats JOIN chats ON id=encounter_id WHERE seat=0`, me.ID, peer.ID)
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		r := e.Do(b, me, "GET", "/v1/world/conversations?limit=8&q=fern", nil)
		var page struct {
			Items  []json.RawMessage
			Counts struct{ All int }
		}
		if r.Status != 200 || json.Unmarshal(r.Body, &page) != nil || page.Counts.All != 1000 || len(page.Items) != 8 {
			b.Fatal("expected eight visible updates and an accurate total")
		}
	}
}
