#!/usr/bin/env bash
# Build a committed shop-service snapshot and switch the isolated shop test release.
set -euo pipefail

root="$(git -C "$(dirname "$0")" rev-parse --show-toplevel)"
if [[ "$(git -C "$root" branch --show-current)" != shop-service ]]; then
  echo "Switch to shop-service before deploying the shop test site." >&2
  exit 1
fi
revision="$(git -C "$root" rev-parse HEAD)"
release="$(date -u +%Y%m%d%H%M%S)-${revision:0:12}-$$"
scratch="$(mktemp -d -t ajo-shop-test-build.XXXXXX)"
trap 'rm -rf -- "$scratch"' EXIT
mkdir "$scratch/source" "$scratch/release"

git -C "$root" archive "$revision" go.work go.work.sum http_service web_new | tar -x -C "$scratch/source"
(
  cd "$scratch/source/http_service"
  GOWORK="$scratch/source/go.work" CGO_ENABLED=0 GOOS=linux GOARCH=amd64 \
    go build -buildvcs=false -o "$scratch/release/ajoliving_server" ./cmd/server
)
(
  cd "$scratch/source/web_new"
  env -u NODE_OPTIONS npm ci --no-audit --no-fund
  VITE_API_BASE_URL=/api/v1 VITE_ENABLE_THEME_PICKER=1 env -u NODE_OPTIONS npm run build
  mv dist "$scratch/release/dist"
)
printf '%s\n' "$revision" > "$scratch/release/REVISION"
tar -czf "$scratch/release.tar.gz" -C "$scratch/release" ajoliving_server dist REVISION
digest="$(sha256sum "$scratch/release.tar.gz" | cut -d ' ' -f 1)"

ssh_options=(-o BatchMode=yes -o StrictHostKeyChecking=yes -o ConnectTimeout=10)
if [[ -n "${SHOP_TEST_SSH_CONFIG:-}" ]]; then
  ssh_options+=(-F "$SHOP_TEST_SSH_CONFIG")
fi
if [[ -n "${SHOP_TEST_KNOWN_HOSTS:-}" ]]; then
  ssh_options+=(-o "UserKnownHostsFile=$SHOP_TEST_KNOWN_HOSTS")
fi
app_server=admin@47.239.117.108
archive="$(ssh "${ssh_options[@]}" "$app_server" 'set -eu; umask 077
  archive=$(mktemp /tmp/ajo-shop-test-release.XXXXXX)
  if cat > "$archive"; then printf "%s\n" "$archive"; else rm -f "$archive"; exit 1; fi' < "$scratch/release.tar.gz")"
[[ "$archive" =~ ^/tmp/ajo-shop-test-release\.[[:alnum:]]+$ ]]

ssh "${ssh_options[@]}" "$app_server" bash -s -- "$archive" "$digest" "$release" "$revision" <<'REMOTE'
set -euo pipefail
archive="$1"
digest="$2"
release="$3"
revision="$4"
root=/home/admin/ajoliving-shop-test
server=ajoliving_shop_test_server
temporary=''
trap 'rm -f -- "$archive"; if [[ -n "$temporary" ]]; then rm -rf -- "$temporary"; fi' EXIT
test -r "$root/private/app.env"
printf '%s  %s\n' "$digest" "$archive" | sha256sum --check --status

exec 9>"$root/private/release.lock"
flock -w 60 9
temporary="$(mktemp -d "$root/releases/.staging.XXXXXX")"
tar -xzf "$archive" --no-same-owner -C "$temporary"
test -s "$temporary/dist/index.html" && test -x "$temporary/ajoliving_server"
test "$(cat "$temporary/REVISION")" = "$revision"
chmod 755 "$temporary"
mv "$temporary" "$root/releases/$release"
temporary=''

previous="$(readlink "$root/current" || true)"
activate() {
  ln -sfn "$1" "$root/.next"
  mv -Tf "$root/.next" "$root/current"
}

activate "releases/$release"
if sudo -n supervisorctl restart "$server"; then
  for attempt in {1..30}; do
    if curl -fsS --max-time 3 http://127.0.0.1:20050/api/v1/health/ready >/dev/null &&
       curl -fsS --max-time 3 http://127.0.0.1:20050/api/v1/shop/products >/dev/null; then
      printf 'Shop test release %s is ready.\n' "$release"
      exit 0
    fi
    sleep 1
  done
fi

if [[ -n "$previous" ]]; then
  activate "$previous"
  sudo -n supervisorctl restart "$server"
else
  sudo -n supervisorctl stop "$server" || true
  rm -f "$root/current"
fi
echo 'Shop test release failed readiness checks.' >&2
exit 1
REMOTE
