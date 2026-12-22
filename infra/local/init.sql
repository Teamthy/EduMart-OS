-- Local development only. Mirrors production's separation of database roles:
--   edumart_api          owns the application tables in `public` (the Go API and worker)
--   supabase_auth_admin  owns the `auth` schema (the auth service)
-- Neither can read the other's tables.
CREATE ROLE edumart_api LOGIN PASSWORD 'local_api_password';
CREATE ROLE supabase_auth_admin LOGIN PASSWORD 'local_auth_password' CREATEROLE;

ALTER DATABASE edumart OWNER TO edumart_api;
ALTER SCHEMA public OWNER TO edumart_api;
REVOKE ALL ON SCHEMA public FROM PUBLIC;

CREATE SCHEMA auth AUTHORIZATION supabase_auth_admin;
ALTER ROLE supabase_auth_admin SET search_path = auth;
