\set ON_ERROR_STOP on

SELECT format('CREATE ROLE teslamate_ro LOGIN PASSWORD %L', :'ro_password')
WHERE NOT EXISTS (SELECT 1 FROM pg_roles WHERE rolname = 'teslamate_ro')
\gexec

SELECT format('ALTER ROLE teslamate_ro PASSWORD %L', :'ro_password')
\gexec

GRANT CONNECT ON DATABASE teslamate TO teslamate_ro;
GRANT USAGE ON SCHEMA public TO teslamate_ro;

GRANT SELECT ON TABLE
  cars,
  car_settings,
  positions,
  drives,
  states,
  charging_processes,
  charges,
  addresses,
  geofences
TO teslamate_ro;

ALTER DEFAULT PRIVILEGES IN SCHEMA public
  GRANT SELECT ON TABLES TO teslamate_ro;
