# Autodeploy to kalani (GitHub Actions → GHCR → kalani pull)

On every push to `main`, `.github/workflows/deploy.yml`:

1. **build** job (matrix, parallel): builds each image on GitHub's runners and
   pushes to GHCR as `ghcr.io/lucolvin/forkorigin-<service>:latest` and
   `:<sha>`. Images: `api`, `worker`, `scheduler`, `web`, `licensee`.
   Attestations are disabled (`provenance: false`, `sbom: false`) and layers
   are cached via `type=gha`.
2. **deploy** job: joins the tailnet (ephemeral, user-owned node via
   `TS_AUTHKEY`), rsyncs the repo to `kalani:/mnt/user/appdata/forkorigin`
   (for the compose files and the `migrations/` + `seeds/` bind mounts — `.env`
   is excluded), then on kalani runs `docker compose pull` + `up -d --no-build`
   for the just-built `:<sha>` images, and health-checks the site.

**kalani never builds** — it only pulls. This keeps the slow image export off
kalani's HDD-backed containerd store (that was the ~16 min of the old deploy).

## Why this is fast

The old flow ran `up -d --build` on kalani: even with cached layers, BuildKit
re-exported every image into the containerd store on the 4 TB HDD (~4-5 min per
Go image) plus provenance attestations. Now that work happens on GitHub runners;
kalani does a quick pull.

## How registry access works

- **Push** (build job): `docker/login-action` with `${{ github.actor }}` and the
  built-in `GITHUB_TOKEN` (`packages: write`). The packages are private and
  linked to this repo.
- **Pull** (deploy job): the same run's `GITHUB_TOKEN` (`packages: read`) is
  piped over SSH to kalani for a one-shot `docker login ghcr.io … && … && docker
  logout`. No durable registry credential is stored on kalani.

## Secrets / config

- `TS_AUTHKEY` — reusable, ephemeral, untagged Tailscale auth key.
  - ⚠️ **Expires ~Feb 22, 2027.** Regenerate (Tailscale → Settings → Keys) and
    `gh secret set TS_AUTHKEY --repo lucolvin/forkorigin`.
- `GITHUB_TOKEN` — automatic; no setup.
- `kalani:…/forkorigin/.env` — DB password + GitHub token; managed only on
  kalani (excluded from rsync).

## Local development

`image:` + `build:` coexist in `docker-compose.yml`, so locally
`docker compose up -d --build` still builds from source (tagged `:latest` since
`IMAGE_TAG` is unset). Caddy stays parked under the `unused` profile.
