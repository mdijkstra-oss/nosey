-- Runs once, on an empty data volume. Mirrors production: nosey_owner owns the
-- schema (migration at start), nosey_app serves requests with table grants only.
-- infra/database.tf creates the same users and database in production.
-- Passwords match backend/.env.example and are for local use only.
CREATE ROLE nosey_owner LOGIN CREATEDB PASSWORD 'owner-local-pw';
CREATE ROLE nosey_app LOGIN PASSWORD 'app-local-pw';

CREATE DATABASE nosey OWNER nosey_owner;
-- Integration tests (NOSEY_TEST_DATABASE_URL) use their own database, so they do not mix with dev data.
CREATE DATABASE nosey_test OWNER nosey_owner;
