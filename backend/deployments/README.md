# Fresh AlphaForge deployment

This stack deploys the repository's Go API, React frontend and a new isolated PostgreSQL database. It does not use the legacy Node.js process or its database volume. Prebuilt images are pulled from GitHub Container Registry so the 512 MiB production VPS does not need to compile Go or run the Node/Vite build. The Go API is private to the Docker network; the frontend container is bound to host loopback port 8088 and proxies API requests internally.

## Requirements
- Ubuntu 22.04/24.04 x86_64
- Docker Engine and Docker Compose plugin
- Existing host nginx with HTTPS for `alphaforge.skillsifter.in`
- DNS for the domain pointing to this server

## Images
GitHub Actions publishes:
- `ghcr.io/harishnagaraju/alphaforge-api:latest`
- `ghcr.io/harishnagaraju/alphaforge-web:latest`

After the first successful publish, set both GitHub Container Registry packages to **Public** in the repository owner's Packages settings. This allows the VPS to pull without a personal access token. If you prefer private packages, configure a read-only GHCR token on the server and run `docker login ghcr.io` before deployment.

## Prepare secrets
From the repository root on the server:

```bash
cp backend/deployments/.env.example backend/deployments/.env
openssl rand -hex 32
openssl rand -hex 32
openssl rand -base64 32
nano backend/deployments/.env
chmod 600 backend/deployments/.env
```

Use the first random value for POSTGRES_PASSWORD, second for JWT_SECRET and third for BREEZE_ENCRYPTION_KEY. Use a separate unpredictable value for REGISTRATION_INVITE_CODE. Do not commit .env. Keep a secure backup of BREEZE_ENCRYPTION_KEY: losing it makes stored encrypted Breeze credentials unrecoverable.

Set the WhatsApp variables only after the approved Meta AUTHENTICATION template is ready. Set OPENROUTER_API_KEY to enable AI research. These optional integrations can be configured later.

## Deploy
```bash
bash backend/deployments/deploy.sh
```

The stack creates a new Docker volume named `alphaforge-fresh-postgres-data`; it does not attach or delete any legacy database volume. The Go API applies its schema on startup. No broker order endpoint is enabled; Breeze integration is read-only market data plus paper orders.

## Host nginx upstream
After the container health check passes, update the existing HTTPS server block for `alphaforge.skillsifter.in` to proxy to `http://127.0.0.1:8088`:

```nginx
location / {
    proxy_pass http://127.0.0.1:8088;
    proxy_http_version 1.1;
    proxy_set_header Host $host;
    proxy_set_header X-Real-IP $remote_addr;
    proxy_set_header X-Forwarded-For $proxy_add_x_forwarded_for;
    proxy_set_header X-Forwarded-Proto $scheme;
}
```

Remove conflicting old application proxy locations in that server block so requests reach the new frontend container. Keep the existing TLS certificate directives. Validate before reload:

```bash
sudo nginx -t && sudo systemctl reload nginx
```

## Verify
```bash
curl -fsS http://127.0.0.1:8088/healthz
curl -fsS http://127.0.0.1:8088/health
docker compose --env-file backend/deployments/.env -f backend/deployments/docker-compose.yml ps
docker compose --env-file backend/deployments/.env -f backend/deployments/docker-compose.yml logs --tail=100 api
```

Check `https://alphaforge.skillsifter.in/health` after the host nginx switch. Confirm login, WhatsApp OTP delivery, AI research and Breeze live NSE quotes individually; each depends on the relevant external credentials and provider account configuration.

## Rollback
To roll back the web routing, restore the previous nginx upstream and reload nginx. The previous Node service is not stopped by this deployment script. The new Compose stack can be stopped with:

```bash
docker compose --env-file backend/deployments/.env -f backend/deployments/docker-compose.yml down
```

Do not add `-v` to `down` unless you intentionally want to permanently delete the new PostgreSQL data volume.
