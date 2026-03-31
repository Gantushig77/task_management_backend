\set ON_ERROR_STOP on

-- Admin bootstrap (idempotent).
-- Values are provided by docker-compose via psql -v.

INSERT INTO users (email, name, password_hash, role)
VALUES (
  :'admin_email',
  :'admin_name',
  crypt(:'admin_password', gen_salt('bf')),
  'admin'
)
ON CONFLICT (email) DO UPDATE
  SET
    name = EXCLUDED.name,
    role = 'admin',
    updated_at = now();

