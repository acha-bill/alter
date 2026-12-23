-- Before city selection, free text and rounded device positions were accepted.
-- Mark only existing locations for the one-time conversion by alter migrate.
ALTER TABLE profiles ADD COLUMN legacy_place boolean NOT NULL DEFAULT false;
UPDATE profiles SET legacy_place = true
WHERE NOT synthetic AND (area_label <> '' OR location IS NOT NULL);

-- The development fixtures used three districts of Toronto as separate towns.
UPDATE profiles SET area_label = 'Toronto', location = ST_SetSRID(ST_MakePoint(-79.384, 43.653), 4326)::geography
WHERE synthetic AND area_label IN ('Etobicoke', 'North York', 'Scarborough');
