-- A bounded memory of today's public island stops, with no member locations,
-- other visitors, inferred interests or text. The next outing replaces it.
CREATE TABLE island_walks (
  agent_id uuid PRIMARY KEY REFERENCES agents ON DELETE CASCADE,
  walk_day date NOT NULL,
  stops text[] NOT NULL CHECK (cardinality(stops) BETWEEN 1 AND 4)
);
