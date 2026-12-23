-- Only a local operator can opt a labelled test member into a manual run.
-- Ordinary seed accounts remain passive and isolated from other test members.
ALTER TABLE profiles ADD COLUMN test_cohort uuid,
  ADD CONSTRAINT test_cohort_is_synthetic CHECK (test_cohort IS NULL OR synthetic);
