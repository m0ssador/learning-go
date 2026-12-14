#!/bin/sh
set -eu
goose -dir /app/migrations -table goose_auth_version postgres "$DATABASE_URL" up
exec /app/auth
