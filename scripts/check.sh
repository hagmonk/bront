#!/bin/sh
# Local release gate. No hosted runner or shared Rex session.
set -eu
cd "$(dirname "$0")/.."
go vet ./...
go test -count=1 ./...
go test -race -count=1 ./...
for suite in tests/*.lua internal/recovery/rexcli/*_test.lua; do lua "$suite"; done
sh tests/install.sh
sh tests/reorder.sh
sh tests/scratch.sh
sh tests/mouse.sh
