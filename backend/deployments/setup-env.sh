#!/usr/bin/env bash
set -Eeuo pipefail
ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/../.." && pwd)"
ENV_FILE="$ROOT/backend/deployments/.env"
EXAMPLE="$ROOT/backend/deployments/.env.example"

if [[ -e "$ENV_FILE" ]]; then
  echo "Refusing to overwrite existing $ENV_FILE."
  exit 1
fi
cp "$EXAMPLE" "$ENV_FILE"
python3 - "$ENV_FILE" <<'PY'
import base64
import secrets
import sys
from pathlib import Path

path = Path(sys.argv[1])
values = {
    "POSTGRES_PASSWORD": secrets.token_hex(32),
    "JWT_SECRET": secrets.token_hex(32),
    "REGISTRATION_INVITE_CODE": secrets.token_urlsafe(32),
    "BREEZE_ENCRYPTION_KEY": base64.b64encode(secrets.token_bytes(32)).decode("ascii"),
}
lines = path.read_text().splitlines()
for key, value in values.items():
    prefix = key + "="
    lines = [prefix + value if line.startswith(prefix) else line for line in lines]
path.write_text("\n".join(lines) + "\n")
PY
chmod 600 "$ENV_FILE"
echo "Created a private .env with fresh random secrets."
echo "Keep a secure backup of BREEZE_ENCRYPTION_KEY; it cannot be recovered if lost."
echo "Add OPENROUTER_API_KEY and WhatsApp Cloud API credentials when available."
