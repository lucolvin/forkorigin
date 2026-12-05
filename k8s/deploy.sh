#!/usr/bin/env bash
# Deploy forkorigin to the k3s cluster. Run on a node with kubectl + this repo.
#
# Required env:
#   IMAGE_TAG         image tag to deploy (e.g. a git sha, or "latest")
#   GHCR_USER         GitHub username for pulling the private GHCR images
#   GHCR_TOKEN        token with read:packages
#   POSTGRES_PASSWORD database password (fresh cluster = pick any)
#   GITHUB_TOKEN      GitHub token the worker/scheduler use for the API
#
# Paths (default to the repo this script lives in):
#   REPO_DIR          forkorigin checkout (holds migrations/ and seeds/)
set -euo pipefail

IMAGE_PREFIX="ghcr.io/lucolvin/forkorigin"
: "${IMAGE_TAG:?set IMAGE_TAG}"
: "${GHCR_USER:?set GHCR_USER}"
: "${GHCR_TOKEN:?set GHCR_TOKEN}"
: "${POSTGRES_PASSWORD:?set POSTGRES_PASSWORD}"
: "${GITHUB_TOKEN:?set GITHUB_TOKEN}"

HERE="$(cd "$(dirname "$0")" && pwd)"
REPO_DIR="${REPO_DIR:-$(cd "$HERE/.." && pwd)}"
K=kubectl

echo "==> namespace + config"
$K apply -f "$HERE/00-namespace-config.yaml"

echo "==> secrets (app + registry)"
DATABASE_URL="postgres://forkorigin:${POSTGRES_PASSWORD}@postgres:5432/forkorigin?sslmode=disable"
$K -n forkorigin create secret generic forkorigin-secrets \
  --from-literal=POSTGRES_PASSWORD="$POSTGRES_PASSWORD" \
  --from-literal=DATABASE_URL="$DATABASE_URL" \
  --from-literal=GITHUB_TOKEN="$GITHUB_TOKEN" \
  --dry-run=client -o yaml | $K apply -f -

$K -n forkorigin create secret docker-registry ghcr \
  --docker-server=ghcr.io \
  --docker-username="$GHCR_USER" \
  --docker-password="$GHCR_TOKEN" \
  --dry-run=client -o yaml | $K apply -f -

# Give every pod in the namespace the registry pull secret via the default SA.
$K -n forkorigin patch serviceaccount default \
  -p '{"imagePullSecrets":[{"name":"ghcr"}]}'

echo "==> config-maps from files (migrations, seeds)"
$K -n forkorigin create configmap forkorigin-migrations \
  --from-file="$REPO_DIR/migrations" \
  --dry-run=client -o yaml | $K apply -f -
$K -n forkorigin create configmap forkorigin-seeds \
  --from-file="$REPO_DIR/seeds" \
  --dry-run=client -o yaml | $K apply -f -

echo "==> data + queue (postgres, redis)"
$K apply -f "$HERE/10-postgres.yaml" -f "$HERE/11-redis.yaml"
$K -n forkorigin rollout status statefulset/postgres --timeout=180s
$K -n forkorigin rollout status deploy/redis --timeout=120s

render() { sed -e "s#IMAGE_PREFIX#${IMAGE_PREFIX}#g" -e "s#IMAGE_TAG#${IMAGE_TAG}#g" "$1"; }

echo "==> licensee"
render "$HERE/20-licensee.yaml" | $K apply -f -

echo "==> migrate (run once)"
$K -n forkorigin delete job migrate --ignore-not-found
$K apply -f "$HERE/30-migrate-job.yaml"
$K -n forkorigin wait --for=condition=complete job/migrate --timeout=180s

echo "==> app (api, worker, scheduler, web)"
for f in 40-api 50-worker 60-scheduler 70-web; do render "$HERE/$f.yaml" | $K apply -f -; done
$K apply -f "$HERE/80-ingress.yaml"

echo "==> wait for rollouts"
for d in api worker scheduler web licensee; do
  $K -n forkorigin rollout status deploy/$d --timeout=240s
done

echo "==> done"
$K -n forkorigin get pods -o wide
