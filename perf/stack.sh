#!/usr/bin/env bash
# Starts and stops the test stack of the loading measurement:
# PostgreSQL in Docker, the server of this repository with the built web app, and Caddy
# in front of it with the same command as deploy/compose.yaml (HTTPS, HTTP/2, no compression).
#
#   perf/stack.sh up      build, start and fill the test database
#   perf/stack.sh seed    fill the test database again
#   perf/stack.sh down    stop everything and remove the test data
#   perf/stack.sh builds FOLDER
#                         serve every build of the web app in FOLDER (one sub-folder each)
#                         beside each other, to compare a change with the code of today
#
# PERF_DIR holds the binary, the data folder and the logs (default /tmp/zehin-perf).
# With PERF_MEMORY=1 the database keeps its files in memory, so a full disk cannot stop it.

set -euo pipefail

root=$(cd "$(dirname "$0")/.." && pwd)
dir=${PERF_DIR:-/tmp/zehin-perf}
database=postgres://zehin:zehin@127.0.0.1:55432/zehin
target=https://localhost:8443

export PERF_DATABASE_URL=$database
export PERF_DATA=$dir/data

up() {
  mkdir -p "$dir/data"

  docker rm -f zehin-perf-pg zehin-perf-caddy >/dev/null 2>&1 || true
  pkill -f "$dir/zehin" 2>/dev/null || true

  storage=()
  if [ "${PERF_MEMORY:-0}" = 1 ]; then storage=(--tmpfs /var/lib/postgresql:rw,size=800m); fi

  docker run -d --name zehin-perf-pg "${storage[@]}" --shm-size 128mb \
    -e POSTGRES_USER=zehin -e POSTGRES_PASSWORD=zehin -e POSTGRES_DB=zehin \
    -p 127.0.0.1:55432:5432 postgres:19 >/dev/null

  (cd "$root" && pnpm install --frozen-lockfile && pnpm --filter @zehin/web build)
  (cd "$root" && GOPROXY=${GOPROXY:-direct} go build -o "$dir/zehin" ./server)

  until docker exec zehin-perf-pg pg_isready -U zehin -d zehin >/dev/null 2>&1; do sleep 1; done

  serve
  seed

  docker run -d --name zehin-perf-caddy --network host caddy:2.11 \
    caddy reverse-proxy --from localhost:8443 --to 127.0.0.1:8080 >/dev/null

  until curl -sk -o /dev/null "$target/api/session"; do sleep 1; done
  echo "The test stack answers at $target"
}

# The server creates the tables when it starts. No provider is installed, so no step runs.
serve() {
  pkill -f "$dir/zehin" 2>/dev/null || true

  ZEHIN_URL=$target ZEHIN_DATABASE_URL=$database ZEHIN_DATA=$dir/data \
    ZEHIN_ADDR=127.0.0.1:8080 ZEHIN_INTERNAL_ADDR=127.0.0.1:8081 \
    ZEHIN_RUN_IMAGE=buildpack-deps:trixie-scm ZEHIN_ENV_IMAGE=zehin-environment:dev \
    ZEHIN_GATEWAY_URL=http://host.docker.internal:8081 ZEHIN_ENV_RUNTIME=runc \
    nohup "$dir/zehin" >"$dir/server.log" 2>&1 &

  until curl -s -o /dev/null http://127.0.0.1:8080/api/session; do sleep 1; done
}

seed() {
  node "$root/perf/seed.mjs" "$@"
}

# Every sub-folder of the folder is a build of the web app (`vite build --outDir`). Each
# gets its own address from port 8444 on, in the order of the names, with the API of the
# test server behind it, and a second address 100 ports higher that compresses the answers.
# The assets may be kept for a year and the rest not, like the server sends the web app.
builds() {
  local folder port name
  folder=$(cd "$1" && pwd)
  port=8444

  {
    printf '{\n\tadmin off\n\tauto_https disable_redirects\n}\n\n'
    printf '(app) {\n\ttls internal\n\n'
    printf '\t@api path /api/*\n\thandle @api {\n\t\treverse_proxy 127.0.0.1:8080\n\t}\n\n'
    printf '\thandle {\n\t\troot * /builds/{args[0]}\n\n'
    printf '\t\t@assets path /assets/*\n\t\theader @assets Cache-Control "public, max-age=31536000, immutable"\n\n'
    printf '\t\t@pages not path /assets/*\n\t\theader @pages Cache-Control "no-cache"\n\n'
    printf '\t\ttry_files {path} /index.html\n\t\tfile_server\n\t}\n}\n'

    for build in "$folder"/*/; do
      name=$(basename "$build")

      printf '\nlocalhost:%s {\n\timport app %s\n}\n' "$port" "$name"
      printf '\nlocalhost:%s {\n\tencode zstd gzip\n\timport app %s\n}\n' "$((port + 100))" "$name"
      echo "$name: https://localhost:$port, compressed https://localhost:$((port + 100))" >&2
      port=$((port + 1))
    done
  } >"$dir/Caddyfile"

  docker rm -f zehin-perf-builds >/dev/null 2>&1 || true
  docker run -d --name zehin-perf-builds --network host \
    -v "$dir/Caddyfile:/etc/caddy/Caddyfile:ro" -v "$folder:/builds:ro" caddy:2.11 >/dev/null
}

down() {
  pkill -f "$dir/zehin" 2>/dev/null || true
  docker rm -f -v zehin-perf-pg zehin-perf-caddy zehin-perf-builds >/dev/null 2>&1 || true
  rm -rf "$dir/data"
}

case "${1:-}" in
  up) up ;;
  seed) shift; seed "$@" ;;
  serve) serve ;;
  down) down ;;
  builds) builds "${2:?Name the folder that holds the builds}" ;;
  *) echo "Usage: perf/stack.sh up | seed | serve | down | builds FOLDER" >&2; exit 1 ;;
esac
