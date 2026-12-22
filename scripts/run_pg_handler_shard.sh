#!/usr/bin/env bash
set -euo pipefail

scratch=$(mktemp -d)
trap 'rm -rf -- "$scratch"' EXIT
go test -tags integration -list Integration -count=1 -timeout 10m ./internal/handlers > "$scratch/discovery"
selector=$(python3 scripts/select_pg_handler_shard.py "$1" "$2" < "$scratch/discovery")
rm -rf -- "$scratch"
trap - EXIT

# Native test output, status, and runner signal handling: no pipe or reporter.
exec go test -tags integration -run "$selector" -count=1 -timeout 10m ./internal/handlers
