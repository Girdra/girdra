#!/bin/sh
set -eu

SCRIPT_DIR=$(CDPATH= cd -- "$(dirname -- "$0")" && pwd)
ROOT_DIR=$(CDPATH= cd -- "${SCRIPT_DIR}/.." && pwd)
MODE=${1:-write}

case "$MODE" in
  write)
    golangci-lint fmt --config "$ROOT_DIR/.golangci.yml"
    golangci-lint run --config "$ROOT_DIR/.golangci.yml" --fix ./...
    pnpm --dir "$ROOT_DIR/frontend" format
    ;;
  check)
    golangci-lint fmt --config "$ROOT_DIR/.golangci.yml" --diff
    golangci-lint run --config "$ROOT_DIR/.golangci.yml" ./...
    pnpm --dir "$ROOT_DIR/frontend" format:check
    ;;
  *)
    printf '%s\n' "Usage: $0 [write|check]" >&2
    exit 2
    ;;
esac
