-- A link says what its goal says. The words are copied from the goal when its owner
-- creates the link or changes the goal, so they can be as long as a goal.
ALTER TABLE goal_links
    DROP CONSTRAINT goal_links_text_check,
    ADD CONSTRAINT goal_links_text_check CHECK (length(text) BETWEEN 1 AND 200);
