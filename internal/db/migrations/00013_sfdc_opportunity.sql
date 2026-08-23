-- +goose Up
-- The Salesforce opportunity this engagement supports. Elastic-internal deal
-- metadata: staff-only through the API, never in the customer report, never
-- carried by clone (the clone INSERT lists its columns explicitly).
ALTER TABLE pocs
    ADD COLUMN sfdc_opportunity_id   text NOT NULL DEFAULT '',
    ADD COLUMN sfdc_opportunity_name text NOT NULL DEFAULT '';

-- +goose Down
ALTER TABLE pocs
    DROP COLUMN sfdc_opportunity_id,
    DROP COLUMN sfdc_opportunity_name;
