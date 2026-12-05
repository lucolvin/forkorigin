# forkorigin on Kubernetes (optional)

> **This is an optional, advanced deployment path. You do not need Kubernetes to
> run forkorigin.** The simple, supported way is Docker Compose from the repo
> root (`docker compose up`) - start there. This directory is for running the
> stack on a multi-node **k3s** cluster with HA Postgres, HA web/api, and a
> Cloudflare tunnel, for people who specifically want that. The topology below
> (node names, IPs) is the author's reference setup; adapt it to your own.

A full HA deployment of the forkorigin stack on a small **k3s** cluster.

## Cluster

Three VMs on Chopper (Proxmox), all on the LAN bridge:

| Node | Role | Size |
| --- | --- | --- |
| `k3s-server` | control plane + etcd + a worker | 2 vCPU / 2.5 GB |
| `k3s-agent-1` | worker | 4 vCPU / 4 GB |
| `k3s-agent-2` | worker | 4 vCPU / 4 GB |

k3s ships Traefik (ingress) and local-path (storage) out of the box, so there's
nothing else to install. Tailscale/offsite nodes are deliberately left for later.

## What runs

| Workload | Kind | Notes |
| --- | --- | --- |
| postgres | StatefulSet + PVC | 8Gi local-path volume |
| redis | Deployment + PVC | AOF-persisted asynq broker |
| licensee | Deployment | Ruby detection service |
| migrate | Job | golang-migrate, run once per deploy |
| api | Deployment + Service | `/api/v1/*`, `/health` |
| worker | Deployment (2 replicas) | the scalable scan consumer |
| scheduler | Deployment (1, Recreate) | singleton enqueuer |
| web | Deployment + Service | Next.js front end |
| forkorigin | Ingress (Traefik) | `/` → web, `/api` + `/health` → api |

## Deploy

`deploy.sh` creates the namespace, secrets, file-based ConfigMaps (migrations +
seeds) and applies everything in order. Nothing secret is committed - the DB
password, GitHub token and GHCR pull credential are passed in as env vars and
created imperatively.

```bash
# on a node with kubectl + this repo checked out
export IMAGE_TAG=<git-sha>          # tag pushed to GHCR by the deploy workflow
export GHCR_USER=lucolvin
export GHCR_TOKEN=<token with read:packages>
export POSTGRES_PASSWORD=<any>      # fresh cluster, pick one
export GITHUB_TOKEN=<token for the crawler's GitHub API calls>
./k8s/deploy.sh
```

The images are **private** on GHCR, so `GHCR_TOKEN` must have `read:packages`.
`deploy.sh` stores it as a `docker-registry` secret and attaches it to the
namespace's default ServiceAccount so every pod can pull.

## Access

Traefik answers on every node's LAN IP (port 80), no DNS needed:

```
http://<node-ip>/            # the site
http://<node-ip>/api/v1/...  # the API
http://<node-ip>/health      # API health
```

## Scaling the worker (the point of all this)

```bash
kubectl -n forkorigin scale deploy/worker --replicas=6
kubectl -n forkorigin get pods -l app=worker -o wide   # spread across nodes
```

Watch the asynq pending queue drain faster on the Grafana dashboard as replicas
go up - same metrics as the Compose deploy.

## Fresh vs. prod data

This is a **fresh, empty database**: the migrate Job builds the schema and the
scheduler seeds + discovers from scratch. It shares nothing with the production
Postgres on kalani. To load a copy of prod data later, `pg_dump` from kalani and
restore into this cluster's `postgres` pod.
