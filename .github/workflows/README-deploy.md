# Autodeploy to kalani (GitHub Actions + Tailscale)

On every push to `main`, `.github/workflows/deploy.yml` joins the tailnet as an
ephemeral node, rsyncs the repo to `kalani:/mnt/user/appdata/forkorigin`, and
runs `docker compose … up -d --build`. Until the two secrets below are set, the
workflow stays green but skips the deploy (it prints a warning).

## One-time setup

### 1. Tailscale OAuth client

Tailscale admin console → **Settings → OAuth clients → Generate client**:

- Scopes: **Devices → Core** (write), enough for `tailscale up`.
- Tags: **`tag:ci`**.

Copy the client ID and secret.

### 2. Tailnet policy (ACL)

In the tailnet policy file, make sure `tag:ci` exists and may SSH to kalani as
root. kalani already has Tailscale SSH enabled. Example additions:

```jsonc
"tagOwners": {
  "tag:ci": ["autogroup:admin"]
},
"ssh": [
  {
    "action": "accept",
    "src":    ["tag:ci"],
    "dst":    ["tag:ci-targets"],   // tag kalani with tag:ci-targets, or use the node's tag
    "users":  ["root"]
  }
]
```

If kalani isn't tagged, give it a tag (e.g. `tag:ci-targets`) from the
**Machines** list and reference it in the `dst` above. The runner authenticates
by tailnet identity via Tailscale SSH — no SSH key is needed.

### 3. GitHub repo secrets

```bash
gh secret set TS_OAUTH_CLIENT_ID --repo lucolvin/forkorigin
gh secret set TS_OAUTH_SECRET    --repo lucolvin/forkorigin
```

Once both are set, the next push (or a manual **Run workflow**) deploys.

## Notes

- `kalani:/mnt/user/appdata/forkorigin/.env` holds the secrets (DB password,
  GitHub token) and is **excluded from rsync**, so it is managed only on kalani.
- Caddy is parked under the `unused` compose profile in `docker-compose.prod.yml`
  and never starts; the Cloudflare `manx` tunnel routes straight to the web
  container on the external `cloudflare` docker network.
- Manual deploy from a workstation on the tailnet:
  `rsync` the repo to the app dir, then
  `docker compose -f docker-compose.yml -f docker-compose.prod.yml up -d --build`.
