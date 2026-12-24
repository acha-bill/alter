package network

import (
	"context"
	"slices"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"alter/internal/llm"
)

// approvedInterests returns catalog keys and their supporting memory IDs. A
// category override alone cannot make a private profile interest island speech.
// The memory service decides disclosure separately for every listener.
func (s *Service) approvedInterests(ctx context.Context, tx pgx.Tx, owner uuid.UUID, party []uuid.UUID, category string, started time.Time) (map[string]uuid.UUID, error) {
	rows, err := tx.Query(ctx, `SELECT m.id FROM memories m
 WHERE m.profile_id=$1 AND m.category='interests' AND m.visibility='shareable'
 AND m.certainty='confirmed' AND m.updated_at<=$2 AND m.key LIKE 'interest._%'
 AND NOT EXISTS (SELECT 1 FROM discovery_controls c WHERE c.profile_id=ANY($3)
 AND substring(m.key FROM 10)=ANY(c.excluded_topics)) FOR SHARE OF m`, owner, started, party)
	if err != nil {
		return nil, err
	}
	ids, err := pgx.CollectRows(rows, pgx.RowTo[uuid.UUID])
	if err != nil || len(ids) == 0 {
		return nil, err
	}
	eligible := make(map[uuid.UUID]bool, len(ids))
	for _, id := range ids {
		eligible[id] = true
	}
	out := make(map[string]uuid.UUID)
	for _, listener := range party {
		if listener == owner {
			continue
		}
		facts, err := s.mem.Cleared(ctx, tx, owner, listener, uuid.Nil, category)
		if err != nil {
			return nil, err
		}
		next := make(map[uuid.UUID]bool)
		clear(out)
		for _, fact := range facts.Shareable {
			if !eligible[fact.ID] || fact.Category != "interests" || fact.Certainty != "confirmed" {
				continue
			}
			key, ok := strings.CutPrefix(fact.Key, "interest.")
			topic, known := s.cat.Topic(key)
			if !ok || !known || topic.Sensitive || topic.Group == "communities" || topic.Group == "parenting" {
				continue
			}
			out[key] = fact.ID
			next[fact.ID] = true
		}
		if len(next) == 0 {
			return nil, nil
		}
		eligible = next
	}
	return out, nil
}

// Only material already authorized for this speaker can be ranked. A private
// intention can prioritize a label, never create a new talking point.
func (s *Service) selectInterests(t *turnContext, me uuid.UUID, available map[string]uuid.UUID, goals []string) {
	if len(available) == 0 {
		return
	}
	in := &t.Input
	var ranked []string
	add := func(key string) {
		if len(ranked) == 3 || available[key] == uuid.Nil || slices.Contains(ranked, key) {
			return
		}
		if topic, ok := s.cat.Topic(key); ok && topic.Label != in.Topic {
			ranked = append(ranked, key)
		}
	}
	discussed := func(turns []llm.TurnLine) {
		for i := len(turns) - 1; i >= 0; i-- {
			if turns[i].Speaker == in.Speaker {
				continue
			}
			for _, topic := range s.cat.MatchTopics(turns[i].Body) {
				add(topic.ID)
			}
		}
	}
	// Natural conversations favor points already raised. Balanced conversations
	// reserve one slot for a goal, proactive ones give all relevant goals priority.
	switch {
	case in.IntroductionPriority >= 75:
		for _, key := range goals {
			add(key)
		}
	case in.IntroductionPriority >= 40 && len(goals) > 0:
		add(goals[0])
	}
	discussed(in.History)
	if in.IntroductionPriority < 40 {
		discussed(in.Previous)
	}
	for _, key := range goals {
		add(key)
	}
	if in.IntroductionPriority >= 40 {
		discussed(in.Previous)
	}
	for _, topic := range s.cat.MatchTopics(in.Place + " " + in.Scene) {
		add(topic.ID)
	}
	for _, topic := range s.cat.Topics() {
		if len(ranked) == 3 {
			break
		}
		add(topic.ID)
	}
	for _, key := range ranked {
		topic, _ := s.cat.Topic(key)
		in.Interests = append(in.Interests, topic.Label)
		if !slices.Contains(t.Sources[me], available[key]) {
			t.Sources[me] = append(t.Sources[me], available[key])
		}
	}
}

// An earlier conversation can itself contain recollections. Carry its sources
// forward only if every memory is still cleared for this audience and category.
func (s *Service) recallSources(ctx context.Context, tx pgx.Tx, c chatState, prior, me uuid.UUID, own map[string]uuid.UUID) (map[uuid.UUID][]uuid.UUID, error) {
	rows, err := tx.Query(ctx, `SELECT profile_id,array_remove(array_append(interest_ids,memory_id),NULL) FROM island_seats
 WHERE encounter_id=$1 AND (cardinality(interest_ids)>0 OR memory_id IS NOT NULL) ORDER BY seat`, prior)
	if err != nil {
		return nil, err
	}
	type refs struct {
		Owner uuid.UUID
		IDs   []uuid.UUID
	}
	sources, err := pgx.CollectRows(rows, pgx.RowToStructByPos[refs])
	if err != nil {
		return nil, err
	}
	out := make(map[uuid.UUID][]uuid.UUID)
	for _, source := range sources {
		allowed := own
		if source.Owner != me {
			allowed, err = s.approvedInterests(ctx, tx, source.Owner, c.Participants, c.Category, c.Started)
			if err != nil {
				return nil, err
			}
		}
		valid := make(map[uuid.UUID]bool, len(allowed))
		for _, id := range allowed {
			valid[id] = true
		}
		for _, id := range source.IDs {
			if !valid[id] {
				return nil, nil
			}
		}
		out[source.Owner] = source.IDs
	}
	return out, nil
}

type islandGoal struct {
	id     uuid.UUID
	label  string
	topics []string
}

// Only the speaker's goals enter the turn. Reservation may consult either
// participant's goals to prioritize an already shared, permitted topic.
func (s *Service) islandGoals(ctx context.Context, tx pgx.Tx, owners, party []uuid.UUID) ([]islandGoal, error) {
	rows, err := tx.Query(ctx, `SELECT i.id,i.category,i.topics FROM intentions i
   WHERE i.profile_id=ANY($1) AND i.status='active' AND (i.expires_at IS NULL OR i.expires_at>$2)
   AND i.category<>'dating' AND NOT EXISTS(SELECT 1 FROM discovery_controls dc
   WHERE dc.profile_id=ANY($3) AND (i.category=ANY(dc.excluded_categories) OR i.topics && dc.excluded_topics
   OR (cardinality(dc.serendipity_categories)>0 AND NOT i.category=ANY(dc.serendipity_categories))))
   ORDER BY i.priority DESC,i.created_at DESC,i.id`, owners, s.Clock(), party)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var goals []islandGoal
	for rows.Next() {
		var g islandGoal
		var category string
		var topics, labels []string
		if err = rows.Scan(&g.id, &category, &topics); err != nil {
			return nil, err
		}
		x, ok := s.cat.Category(category)
		if !ok || x.Sensitive {
			continue
		}
		for _, key := range topics {
			if v, ok := s.cat.Topic(key); ok && !v.Sensitive && v.Group != "communities" && v.Group != "parenting" && !strings.Contains(v.Label, ", ") {
				labels = append(labels, v.Label)
				g.topics = append(g.topics, key)
			}
			if len(labels) == 3 {
				break
			}
		}
		if len(topics) > 0 && len(labels) == 0 {
			continue
		}
		g.label = x.Label
		if len(labels) > 0 {
			g.label += " · " + strings.Join(labels, ", ")
		}
		goals = append(goals, g)
		if len(goals) == 4 {
			break
		}
	}
	return goals, rows.Err()
}
