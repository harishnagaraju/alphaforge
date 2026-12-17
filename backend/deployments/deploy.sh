#!/usr/bin/env bash
set -Eeuo pipefail
ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/../.." && pwd)"
COMPOSE="$ROOT/backend/deployments/docker-compose.yml"
ENV_FILE="$ROOT/backend/deployments/.env"

if ! command -v docker >/dev/null 2>&1; then
  echo "Docker is required. Install Docker Engine and the Compose plugin first." >&2
  exit 1
fi
if ! docker compose version >/dev/null 2>&1; then
  echo "Docker Compose plugin is required." >&2
  exit 1
fi
if [[ ! -f "$ENV_FILE" ]]; then
  echo "Missing $ENV_FILE. Copy .env.example to .env and fill all CHANGE_ME values." >&2
  exit 1
fi
if grep -q 'CHANGE_ME' "$ENV_FILE"; then
  echo "Deployment blocked: replace all CHANGE_ME placeholders in $ENV_FILE." >&2
  exit 1
fi

cd "$ROOT"
docker compose --env-file "$ENV_FILE" -f "$COMPOSE" config --quiet
docker compose --env-file "$ENV_FILE" -f "$COMPOSE" build --pull
docker compose --env-file "$ENV_FILE" -f "$COMPOSE" up -d
for attempt in $(seq 1 60); do
  if curl --fail --silent http://127.0.0.1:"$(grep '^WEB_BIND_PORT=' "$ENV_FILE" | cut -d= -f2- || echo 8088)"/healthz >/dev/null; then
    echo "AlphaForge frontend is healthy."
    curl --fail --silent http://127.0.0.1:"$(grep '^WEB_BIND_PORT=' "$ENV_FILE" | cut -d= -f2- || echo 8088)"/health
    echo
    docker compose --env-file "$ENV_FILE" -f "$COMPOSE" ps
    exit 0
  fi
  sleep 2
done
echo "Health check timed out. Recent service logs:" >&2
docker compose --env-file "$ENV_FILE" -f "$COMPOSE" logs --tail=100 >&2
exit 1
