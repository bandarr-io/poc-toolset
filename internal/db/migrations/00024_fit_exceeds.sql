-- +goose Up
-- "Exceeds": Elastic goes beyond what the requirement asks. It is a stronger
-- form of "meets", so every "Elastic meets" count includes it (scorecard,
-- report, insights); fit stays independent of demonstrated and confirmed.
ALTER TABLE requirements DROP CONSTRAINT requirements_fit_check;
ALTER TABLE requirements ADD CONSTRAINT requirements_fit_check
    CHECK (fit IN ('unknown', 'exceeds', 'meets', 'partial', 'no'));
ALTER TABLE catalog_entries DROP CONSTRAINT catalog_entries_fit_check;
ALTER TABLE catalog_entries ADD CONSTRAINT catalog_entries_fit_check
    CHECK (fit IN ('unknown', 'exceeds', 'meets', 'partial', 'no'));

-- +goose Down
UPDATE requirements SET fit = 'meets' WHERE fit = 'exceeds';
UPDATE catalog_entries SET fit = 'meets' WHERE fit = 'exceeds';
ALTER TABLE requirements DROP CONSTRAINT requirements_fit_check;
ALTER TABLE requirements ADD CONSTRAINT requirements_fit_check
    CHECK (fit IN ('unknown', 'meets', 'partial', 'no'));
ALTER TABLE catalog_entries DROP CONSTRAINT catalog_entries_fit_check;
ALTER TABLE catalog_entries ADD CONSTRAINT catalog_entries_fit_check
    CHECK (fit IN ('unknown', 'meets', 'partial', 'no'));
