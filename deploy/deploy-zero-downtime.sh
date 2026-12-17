#!/usr/bin/env bash
set -euo pipefail

SERVICE="${1:-}"
if [ "$SERVICE" != "crm-backend" ] && [ "$SERVICE" != "crm-frontend" ]; then
  echo "Usage: $0 <crm-backend|crm-frontend>" >&2
  exit 1
fi

if [ "${DEPLOY_LOCKED:-}" != "1" ]; then
  exec env DEPLOY_LOCKED=1 flock /tmp/crm-deploy.lock "$0" "$@"
fi

cd /opt

HEALTH_TIMEOUT="${HEALTH_TIMEOUT:-90}"
FE_IMAGE="sihiy1/crm-lilly-fe:latest"

reload_npm() {
  if docker ps --format '{{.Names}}' | grep -qx 'nginx-proxy-manager'; then
    docker exec nginx-proxy-manager nginx -s reload
  else
    echo "[deploy] warning: container nginx-proxy-manager is not running, skipping nginx reload"
  fi
}

OLD_IDS="$(docker compose ps -q "$SERVICE" | tr '\n' ' ' | xargs || true)"
echo "[deploy] pulling latest image for $SERVICE..."
docker compose pull "$SERVICE"

if [ "$SERVICE" = "crm-frontend" ]; then
  echo "[deploy] copying static frontend assets to /opt/frontend-public/ before container swap..."
  mkdir -p /opt/frontend-public
  TMP_CID="$(docker create "$FE_IMAGE")"
  trap 'docker rm -f "$TMP_CID" >/dev/null 2>&1 || true' EXIT
  docker cp "$TMP_CID:/app/.output/public/." /opt/frontend-public/
  docker rm -f "$TMP_CID" >/dev/null 2>&1 || true
  trap - EXIT
fi

if [ -z "$OLD_IDS" ]; then
  echo "[deploy] no existing $SERVICE container found; starting fresh..."
  docker compose up -d --no-deps "$SERVICE"
  NEW_ID="$(docker compose ps -q "$SERVICE" | head -n 1 || true)"
else
  OLD_COUNT="$(echo "$OLD_IDS" | wc -w | tr -d ' ')"
  TARGET_SCALE=$((OLD_COUNT + 1))

  echo "[deploy] scaling $SERVICE to $TARGET_SCALE alongside existing container(s): $OLD_IDS"
  set +e
  SCALE_OUT="$(docker compose up -d --no-deps --scale "$SERVICE=$TARGET_SCALE" --no-recreate "$SERVICE" 2>&1)"
  SCALE_RC=$?
  set -e

  if [ "$SCALE_RC" -ne 0 ]; then
    if echo "$SCALE_OUT" | grep -qiE 'container_name|cannot be scaled|is already in use|Conflict'; then
      echo "[deploy] WARNING: $SERVICE cannot scale because container_name is still set in /opt/docker-compose.yml."
      echo "[deploy] Remove 'container_name: $SERVICE' in /opt/docker-compose.yml to enable true zero-downtime rolling deploy."
      echo "[deploy] Falling back to standard recreate..."
      docker compose up -d --no-deps "$SERVICE"
      sleep 3
      reload_npm
      docker compose logs --tail=30 "$SERVICE" || true
      echo "[deploy] fallback deploy complete for $SERVICE."
      exit 0
    fi
    echo "$SCALE_OUT" >&2
    exit "$SCALE_RC"
  fi

  NEW_ID=""
  for cid in $(docker compose ps -q "$SERVICE"); do
    is_old=0
    for old_cid in $OLD_IDS; do
      if [ "$cid" = "$old_cid" ]; then
        is_old=1
        break
      fi
    done
    if [ "$is_old" -eq 0 ]; then
      NEW_ID="$cid"
      break
    fi
  done

  if [ -z "$NEW_ID" ]; then
    echo "[deploy] no new container created for $SERVICE; reloading nginx..."
    reload_npm
    exit 0
  fi
fi

echo "[deploy] waiting up to ${HEALTH_TIMEOUT}s for new container $NEW_ID ($SERVICE) to become healthy..."
ELAPSED=0
IS_HEALTHY=0

while [ "$ELAPSED" -lt "$HEALTH_TIMEOUT" ]; do
  STATUS="$(docker inspect -f '{{.State.Status}}' "$NEW_ID" 2>/dev/null || echo "missing")"
  if [ "$STATUS" = "exited" ] || [ "$STATUS" = "dead" ] || [ "$STATUS" = "missing" ]; then
    echo "[deploy] ERROR: new container $NEW_ID entered state '$STATUS'. Triggering auto-rollback (keeping old container)..." >&2
    docker logs --tail=80 "$NEW_ID" >&2 || true
    docker rm -f "$NEW_ID" >/dev/null 2>&1 || true
    exit 1
  fi

  HEALTH="$(docker inspect -f '{{if .State.Health}}{{.State.Health.Status}}{{else}}none{{end}}' "$NEW_ID" 2>/dev/null || echo "none")"
  if [ "$HEALTH" = "healthy" ]; then
    IS_HEALTHY=1
    break
  fi

  if [ "$HEALTH" = "none" ] && [ "$STATUS" = "running" ]; then
    if [ "$SERVICE" = "crm-backend" ]; then
      if docker exec "$NEW_ID" wget -qO- http://127.0.0.1:3001/api/health >/dev/null 2>&1; then
        IS_HEALTHY=1
        break
      fi
    else
      if docker exec "$NEW_ID" node -e "fetch('http://127.0.0.1:3000/').then(r=>process.exit(r.status<500?0:1)).catch(()=>process.exit(1))" >/dev/null 2>&1; then
        IS_HEALTHY=1
        break
      fi
    fi
  fi

  sleep 2
  ELAPSED=$((ELAPSED + 2))
done

if [ "$IS_HEALTHY" -ne 1 ]; then
  echo "[deploy] ERROR: new container $NEW_ID failed healthcheck within ${HEALTH_TIMEOUT}s. Triggering auto-rollback (keeping old container)..." >&2
  docker logs --tail=80 "$NEW_ID" >&2 || true
  docker rm -f "$NEW_ID" >/dev/null 2>&1 || true
  exit 1
fi

echo "[deploy] new container $NEW_ID is healthy! Reloading nginx to include new upstream..."
reload_npm
sleep 2

if [ -n "$OLD_IDS" ]; then
  echo "[deploy] gracefully stopping and removing old container(s): $OLD_IDS"
  for old_cid in $OLD_IDS; do
    docker stop -t 15 "$old_cid" >/dev/null 2>&1 || true
    docker rm -f "$old_cid" >/dev/null 2>&1 || true
  done
  echo "[deploy] reloading nginx to remove stale upstream IP(s)..."
  reload_npm
fi

echo "[deploy] recent logs from $NEW_ID:"
docker logs --tail=30 "$NEW_ID" || true
echo "[deploy] zero-downtime deploy of $SERVICE complete!"
