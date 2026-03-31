-- Down migration for the baseline.
-- For dev environments, it's safest to drop everything in the public schema.

DROP SCHEMA IF EXISTS public CASCADE;
CREATE SCHEMA public;

