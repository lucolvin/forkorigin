# Autodeploy to kalani (GitHub Actions + Tailscale)

On every push to `main`, `.github/workflows/deploy.yml`:

1. Joins the tailnet as an **ephemeral, user-owned** node (via a Tailscale auth
   key stored in the `TS_AUTHKEY` repo secret).
2. `rsync`s the repo to `kalani:/mnt/user/appdata/forkorigin` (excluding `.env`,
   so kalani's secrets are left in place).
3. Runs `docker compose -f docker-compose.yml -f docker-compose.prod.yml up -d --build`.
4. Checks `https://forkorigin.dev/health`.

Until `TS_AUTHKEY` is set, the workflow stays green but skips the deploy.

## How the access works

The runner joins as a normal device owned by the account (the auth key is
**untagged**), so it's covered by the tailnet policy's default rule:

```jsonc
"ssh": [
  { "action": "accept",
    "src": ["autogroup:member"], "dst": ["autogroup:self"],
    "users": ["autogroup:nonroot", "root"] }
]
```

That rule lets the account's own devices SSH to the account's own devices
(kalani included) as root via Tailscale SSH — no SSH key is distributed, and
kalani is **not tagged**, so its own outbound SSH to the other droids is
unaffected.

## Current configuration (already set up)

- **Tailnet policy**: the default allow-all grant plus the self-SSH rule above.
- **Auth key**: reusable + ephemeral + untagged, description
  `github-actions forkorigin deploy`.
  - ⚠️ **Expires ~90 days out (Feb 22, 2027).** Before then, generate a new auth
    key (Tailscale → Settings → Keys) and update the secret:
    `gh secret set TS_AUTHKEY --repo lucolvin/forkorigin`.
- **Repo secret**: `TS_AUTHKEY`.

## Notes

- `kalani:/mnt/user/appdata/forkorigin/.env` holds the secrets (DB password,
  GitHub token) and is **excluded from rsync**, so it's managed only on kalani.
- Caddy is parked under the `unused` compose profile in `docker-compose.prod.yml`
  and never starts; the Cloudflare `manx` tunnel routes straight to the web
  container on the external `cloudflare` docker network.
- Manual deploy from a workstation on the tailnet:
  `rsync` the repo to the app dir, then
  `docker compose -f docker-compose.yml -f docker-compose.prod.yml up -d --build`.
