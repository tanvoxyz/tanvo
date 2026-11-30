-- Modify "events" table
ALTER TABLE "events" ADD COLUMN "deleted_at" timestamptz NULL;
