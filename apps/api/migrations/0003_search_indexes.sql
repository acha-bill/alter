-- Finding everything a member's agent is or was talking about, and searches that are due.
CREATE INDEX investigations_seeker_idx ON investigations (seeker_id);
CREATE INDEX investigations_candidate_idx ON investigations (candidate_id);
CREATE INDEX intentions_due_idx ON intentions (next_explore_at) WHERE status = 'active';
