#!/bin/sh
# Full validation. Independent checks run side by side; each writes its own log.
# SKIP_E2E=1 skips Playwright, SKIP_MONGO=1 skips the MongoDB integration tests,
# SKIP_NGINX=1 skips the web container tests (Docker).
# With arguments, it runs only the named checks, which is how the CI splits the work into jobs:
#   scripts/quality.sh repo_checks go_lint go_tests frontend_unit frontend_app frontend_e2e nginx_tests script_tests
# GO_SHARD=1/4, VITEST_SHARD=1/4 and E2E_SHARD=1/2 run one part of a check.
set -eu

ROOT_DIR=$(CDPATH= cd -- "$(dirname -- "$0")/.." && pwd)
LINT_VERSION=${GOLANGCI_LINT_VERSION:-v2.15.0}
LINT_BIN_DIR="${XDG_CACHE_HOME:-$HOME/.cache}/tools/golangci-lint-${LINT_VERSION}"
LOG_DIR=$(mktemp -d)
trap 'rm -rf "$LOG_DIR"' EXIT

if [ ! -x "${LINT_BIN_DIR}/golangci-lint" ]; then
  GOBIN="$LINT_BIN_DIR" go install "github.com/golangci/golangci-lint/v2/cmd/golangci-lint@${LINT_VERSION}"
fi
export PATH="${LINT_BIN_DIR}:${PATH}"

go_lint() {
  cd "$ROOT_DIR"
  golangci-lint fmt --config .golangci.yml --diff
  # Wait for a lint started from another checkout instead of failing.
  golangci-lint run --allow-serial-runners --config .golangci.yml ./...
}

go_tests() {
  cd "$ROOT_DIR"
  packages=./...
  if [ -n "${GO_SHARD:-}" ]; then
    # GO_SHARD=K/N: the packages whose position is K modulo N.
    packages=$(go list ./... | awk -v k="${GO_SHARD%/*}" -v n="${GO_SHARD#*/}" 'NR % n == k % n')
  fi
  if [ "${SKIP_MONGO:-0}" = 1 ]; then
    # shellcheck disable=SC2086 # one word per package
    go test -count=1 $packages
  else
    # shellcheck disable=SC2086
    scripts/test-mongo.sh $packages
  fi
}

frontend_unit() {
  cd "$ROOT_DIR/frontend"
  pnpm test:ci ${VITEST_SHARD:+--shard="$VITEST_SHARD"}
}

script_tests() {
  cd "$ROOT_DIR/frontend"
  node --test ../site/
  ../scripts/update.test.sh
  ../scripts/update-agent.test.sh
  ../scripts/setup-updates.test.sh
}

frontend_app() {
  cd "$ROOT_DIR/frontend"
  pnpm format:check
  pnpm typecheck
  pnpm build
}

frontend_e2e() {
  [ "${SKIP_E2E:-0}" != 1 ] || return 0
  cd "$ROOT_DIR/frontend"
  pnpm exec playwright install chromium
  # A free port lets several checkouts run their checks at the same time.
  E2E_PORT=$(node -e 's=require("net").createServer().listen(0,"127.0.0.1",()=>{console.log(s.address().port);s.close()})')
  export E2E_PORT
  E2E_MOCK_API=1 pnpm test:e2e ${E2E_SHARD:+--shard="$E2E_SHARD"}
}

repo_checks() {
  "$ROOT_DIR/scripts/check-private-references.sh"
  "$ROOT_DIR/scripts/check-go-english.sh"
  node "$ROOT_DIR/scripts/check-doc-links.mjs"
}

nginx_tests() {
  "$ROOT_DIR/frontend/realip-config.test.sh"
  [ "${SKIP_NGINX:-0}" != 1 ] || return 0
  "$ROOT_DIR/frontend/nginx-gzip.test.sh"
  "$ROOT_DIR/frontend/nginx-proxy.test.sh"
  "$ROOT_DIR/frontend/nginx-dns.test.sh"
  "$ROOT_DIR/frontend/nginx-metrics.test.sh"
  "$ROOT_DIR/frontend/image.test.sh"
  "$ROOT_DIR/scripts/check-swarm.sh"
  # Only reads the files. scripts/test-install.mjs tests the installation itself.
  GRAFANA_ADMIN_PASSWORD=check docker compose --env-file /dev/null --profile '*' \
    -f "$ROOT_DIR/compose.yaml" -f "$ROOT_DIR/compose.observability.yaml" config --quiet
}

# Some checks read the dependencies of the frontend.
install_frontend() { (cd "$ROOT_DIR/frontend" && pnpm install --frozen-lockfile); }

if [ "$#" -gt 0 ]; then
  for check in "$@"; do
    case "$check" in frontend_* | script_tests) install_frontend ;; esac
    (set -e; "$check")
  done
  echo 'All checks passed.'
  exit 0
fi

repo_checks
install_frontend

checks="go_lint go_tests nginx_tests script_tests frontend_unit frontend_app frontend_e2e"
for check in $checks; do
  (set -e; "$check") >"$LOG_DIR/$check" 2>&1 &
  eval "${check}_pid=$!"
done

failed=0
for check in $checks; do
  eval "pid=\$${check}_pid"
  wait "$pid" || { failed=1; echo "== $check failed =="; cat "$LOG_DIR/$check"; }
done
[ "$failed" = 0 ] || exit 1

echo 'All checks passed.'
