-- Members already in the old questionnaire or agent picker can keep their
-- profile and any prior result. The new flow continues with their human profile.
ALTER TABLE profiles DROP CONSTRAINT profiles_onboarding_step_check;
UPDATE profiles SET onboarding_step = 'about' WHERE onboarding_step IN ('personality','agent');
ALTER TABLE profiles ADD CONSTRAINT profiles_onboarding_step_check
  CHECK (onboarding_step IN ('eligibility','about','criteria','voice','agent','privacy','intention','done'));
