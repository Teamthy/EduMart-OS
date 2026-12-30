-- Run once in the live Supabase project (SQL Editor), before the first release.
-- Replace CHANGE_ME with a long random password and keep it only in Render's DATABASE_URL.

-- The Go API's own role: it owns the application tables and cannot read the auth schema.
CREATE ROLE edumart_api LOGIN PASSWORD 'CHANGE_ME';
GRANT USAGE, CREATE ON SCHEMA public TO edumart_api;
GRANT CREATE ON DATABASE postgres TO edumart_api;
CREATE EXTENSION IF NOT EXISTS citext WITH SCHEMA extensions;
CREATE EXTENSION IF NOT EXISTS pg_trgm WITH SCHEMA extensions;
GRANT USAGE ON SCHEMA extensions TO edumart_api;
ALTER ROLE edumart_api SET search_path = public, extensions;

-- The SQL Editor needs the application's tables when a backup has been restored.
GRANT edumart_api TO postgres;

-- The browser never queries the database: take the Data API roles out of the public schema.
REVOKE ALL ON SCHEMA public FROM anon, authenticated;
