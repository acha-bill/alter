-- Runs once, on an empty volume. The auth server owns schema "auth" and cannot
-- read application tables. The password is a local development default.
CREATE ROLE supabase_auth_admin LOGIN NOINHERIT PASSWORD 'dev-only-auth-db';
CREATE SCHEMA auth AUTHORIZATION supabase_auth_admin;
ALTER ROLE supabase_auth_admin SET search_path = auth;
-- The auth server's migrations grant to a role with this name. It cannot sign in.
CREATE ROLE postgres NOLOGIN;
