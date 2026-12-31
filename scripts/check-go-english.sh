#!/bin/sh
# Fail on accented French text in production Go source. The allowlist is limited
# to legacy values that must still match data in existing databases.
set -eu

cd "$(dirname -- "$0")/.."

pattern='[àâäçéèêëîïôöùûüœÀÂÇÉÈÊËÎÏÔÖÙÛŒ]'
allowed=$(mktemp)
found=$(mktemp)
trap 'rm -f "$allowed" "$found"' EXIT
cat >"$allowed" <<'EOF_ALLOWED'
internal/productivity/statuses.go:.*terminé
internal/productivity/statuses.go:.*fermé.*clôturé
internal/productivity/organization.go:.*contrôle\+
internal/starter/list_defaults.go:.*Tâche.*Tâche simple
internal/platform/mongo/list_defaults.go:.*default:todo.*Non commencé
internal/platform/mongo/list_defaults.go:.*default:done.*Clôturé
internal/platform/mongo/list_defaults.go:.*priority_name.*Priorité
EOF_ALLOWED

if grep -R -nE "$pattern" --include='*.go' --exclude='*_test.go' internal >"$found"; then
  if grep -Ev -f "$allowed" "$found"; then
    echo 'Accented French text in production Go source; translate it or document a stored-value exception.' >&2
    exit 1
  fi
fi

# Comments and assertion messages are code; test fixtures may contain legacy or multilingual data.
go run ./scripts/check-go-english-tests.go
