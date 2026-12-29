# Deploy runbook

Production runs on one VPS (2 vCPU, 2 GB RAM, Ubuntu 26.04) under `/opt/levireg`, with Docker Compose. Postgres is Neon (see `docs/adr/0008-neon-for-production-postgres.md`); nothing on the VPS stores data except Caddy's TLS certificates.

```
/opt/levireg/
├── compose.yaml   # copied by CI from deploy/compose.yaml
├── Caddyfile      # copied by CI from deploy/Caddyfile
├── .env           # secrets, edited by hand only (chmod 600)
├── migrations/    # copied by CI from db/migrations/
└── console/       # console SPA build, rsynced by the console repo's CI
```

Every push to `main` runs `.github/workflows/deploy.yml`: `make check` against a throwaway Postgres, build and push `ghcr.io/lev1reg/levireg-core:sha-<commit>` (and `latest`), copy the files above, set `IMAGE_TAG` in `.env`, `docker compose pull api && docker compose up -d`. The one-shot `migrate` service applies pending migrations first; if it fails, `api` is not recreated and the previous version keeps serving. The job then keeps the 3 newest backend images on the VPS and the 10 newest versions in GHCR, and deletes the rest.

## One-time setup

Run as a sudo user on the VPS unless noted.

1. Install Docker Engine and the compose plugin (docs.docker.com/engine/install/ubuntu), then `sudo systemctl enable --now docker`.
2. Firewall:
   ```bash
   sudo ufw allow OpenSSH && sudo ufw allow 80/tcp && sudo ufw allow 443/tcp && sudo ufw allow 443/udp && sudo ufw enable
   ```
   Docker-published ports bypass ufw; only Caddy publishes ports, so this is fine.
3. Swap (2 GB RAM leaves little headroom for image pulls):
   ```bash
   sudo fallocate -l 2G /swapfile && sudo chmod 600 /swapfile && sudo mkswap /swapfile && sudo swapon /swapfile
   echo '/swapfile none swap sw 0 0' | sudo tee -a /etc/fstab
   ```
4. Directory, owned by `deploy`:
   ```bash
   sudo mkdir -p /opt/levireg/console /opt/levireg/migrations && sudo chown -R deploy:deploy /opt/levireg
   ```
5. `.env`: copy `deploy/.env.example` to `/opt/levireg/.env`, fill in the Neon **direct** connection string (host without `-pooler`, region `ap-southeast-1`), also set `NETLIFY_BUILD_HOOK_URL` (Netlify site settings → Build hooks; a secret, anyone with the URL can trigger a build; empty makes Publish answer `publish_failed`), then `chmod 600 /opt/levireg/.env`.
6. DNS: A (and AAAA if any) records for `api.levireg.dev` and `console.levireg.dev` pointing at the VPS. Caddy gets certificates on first start; it needs both records live and ports 80/443 open.
7. CI SSH key, on your laptop:
   ```bash
   ssh-keygen -t ed25519 -N '' -C levireg-ci -f levireg-ci
   ssh-copy-id -i levireg-ci.pub deploy@<VPS_IP>
   ssh-keyscan -t ed25519 <VPS_IP> > known_hosts
   ```
   Then disable SSH password login (`PasswordAuthentication no` in `/etc/ssh/sshd_config.d/`, `sudo systemctl reload ssh`).

   **Security:** `deploy` is in the `docker` and `sudo` groups, so this key is effectively root on the VPS. Use it only for CI, delete the local copy after adding it to GitHub, and rotate it if it leaks.
8. GitHub repo secrets (Settings → Secrets and variables → Actions):

   | Secret | Value |
   |---|---|
   | `VPS_HOST` | VPS IP or hostname |
   | `VPS_USER` | `deploy` |
   | `VPS_SSH_KEY` | contents of `levireg-ci` (private key) |
   | `VPS_KNOWN_HOSTS` | contents of `known_hosts` |

   `GITHUB_TOKEN` covers GHCR; no extra secret needed.
9. Push to `main` (or run the workflow manually) for the first deploy, then check `curl https://api.levireg.dev/readyz`.
10. Attachments (Cloudflare R2, `docs/adr/0010-attachments-in-r2-with-delayed-cleanup.md`); can be done later, only upload fails without it:
    1. Move the `levireg.dev` nameservers from name.com to Cloudflare. Copy **every** existing DNS record first (website, `api`, `console`, email).
    2. R2 → create a bucket (use a separate one for development).
    3. Bucket → Settings → Custom domains → connect `assets.levireg.dev`. For a development bucket, enable its `r2.dev` URL instead.
    4. R2 → Manage API tokens → create one with **Object Read & Write**, limited to that bucket.
    5. Put `R2_ENDPOINT`, `R2_BUCKET`, `R2_ACCESS_KEY_ID`, `R2_SECRET_ACCESS_KEY` and `R2_PUBLIC_BASE_URL=https://assets.levireg.dev` in `.env` (see `deploy/.env.example`), then `docker compose up -d api`.
11. First Superadmin, on the VPS:
    ```bash
    cd /opt/levireg && docker compose run --rm -i api create-superadmin -username u -email e -name n
    ```
    It reads the password from stdin.

## Operations

All commands run in `/opt/levireg` as `deploy`.

- Logs: `docker compose logs -f api` (also `caddy`, `migrate`).
- Status: `docker compose ps`.
- Rollback: list local versions with `docker images ghcr.io/lev1reg/levireg-core`, set `IMAGE_TAG=sha-<older>` in `.env`, then `docker compose up -d api`. Only the 3 newest are on disk; older ones need `docker login ghcr.io` (a GitHub PAT with `read:packages`) before `up`. Migrations are not rolled back: run the matching down migration by hand first if the older code needs the old schema.
- Pulling by hand: GHCR credentials are removed after every deploy, so `docker compose pull` needs `docker login ghcr.io` first, unless the package is made public.
- Config change: edit `.env`, then `docker compose up -d api`.

## Console deploy (lives in the console repo)

The console repo's workflow builds `dist/` and syncs it to `console/` with a key restricted to that folder; Caddy serves the files directly, so no restart is needed. Setup (restricted key, secrets) and rollback are in that repo's `docs/deploy.md`.
