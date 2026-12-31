#!/bin/sh
set -eu

git -C "$(dirname -- "$0")/.." config core.hooksPath .githooks
echo 'Git hooks enabled.'
