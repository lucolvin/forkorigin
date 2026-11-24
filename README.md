# forkorigin

**forkorigin** is a public directory for tracking and searching open-source license changes over time. It indexes curated repositories, traces `LICENSE` file history via git, classifies changes with [Licensee](https://github.com/licensee/licensee), and exposes a searchable timeline at [forkorigin.dev](https://forkorigin.dev).

## Quick start

```bash
cp .env.example .env
# Optional: set GITHUB_TOKEN for higher GitHub API rate limits

docker compose up --build
```

Services:

| Service    | URL                    |
|-----------|------------------------|
| Web UI    | http://localhost:3000  |
| API       | http://localhost:8080  |
| Caddy     | http://localhost:8081  |

On first boot, **migrate** applies schema, **scheduler** enqueues seed repos from [`seeds/curated.yaml`](seeds/curated.yaml), and **worker** clones repos and builds license timelines.

## Architecture

- **scheduler** — expands seed sources and enqueues scan jobs
- **worker** — bare `git clone --filter=blob:none`, `git log --follow` on license files, Licensee classification
- **api** — REST search and timeline endpoints
- **web** — Next.js directory UI
- **postgres** — repository and license event storage
- **redis** — asynq job queue
- **licensee** — Ruby Licensee HTTP sidecar

## Manual scan (development)

Use a real repository slug (not the literal `owner/repo` placeholder):

```bash
docker compose run --rm worker --repo github.com/golang/go
```

`GITHUB_TOKEN` in `.env` is used for GitHub API calls and git clones, which avoids interactive sign-in prompts and raises rate limits. Without a token, only public repos can be cloned.

To backfill star counts for repos already in the index:

```bash
docker compose run --rm worker --refresh-stars
```

Or trigger individual rescans as above (stars are fetched on each scan).

## API

| Method | Path | Description |
|--------|------|-------------|
| GET | `/health` | Health check |
| GET | `/api/v1/repos?q=&spdx=&forge=&page=` | Search repos |
| GET | `/api/v1/repos/{forge}/{owner}/{name}` | Repo detail |
| GET | `/api/v1/repos/{forge}/{owner}/{name}/timeline` | License timeline |
| GET | `/api/v1/stats` | Directory stats |
| GET | `/api/v1/recent?limit=&page=` | Recent license changes (paginated) |

OpenAPI spec: [`api/openapi.yaml`](api/openapi.yaml)

## Seeds

Edit [`seeds/curated.yaml`](seeds/curated.yaml) to add repositories. New entries are picked up within about a minute (no restart required). The worker then clones and indexes each repo, including low-star personal projects.

```yaml
sources:
  - type: static
    repos:
      - github.com/owner/repo
  - type: github_search
    query: "stars:>10000"
    limit: 50
```

To index a repo immediately without waiting for the scheduler:

```bash
docker compose run --rm worker --repo github.com/owner/repo
```

## Configuration

See [`.env.example`](.env.example) for all environment variables.

## Production (forkorigin.dev)

Set `DOMAIN=forkorigin.dev` in `.env`. Caddy obtains TLS certificates automatically.

## License

MIT
