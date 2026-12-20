#!/bin/sh
# SPDX-License-Identifier: MIT
# Starts the built lanpaper binary for the browser tests. The server reads its
# static files and writes data/ relative to the working directory, so it runs
# in a throwaway directory and the repository stays clean.
set -eu
ROOT=$(cd "$(dirname "$0")/../.." && pwd)
BIN=${LANPAPER_BIN:-$ROOT/lanpaper}
WORK=$(mktemp -d)
trap 'rm -rf "$WORK"' EXIT
cp -r "$ROOT/admin.html" "$ROOT/login.html" "$ROOT/static" "$WORK/"
cd "$WORK"
# Every browser project and every spec shares this one server, and so one
# client address: the production default (20 uploads a minute) is exhausted
# by the suite's fixtures alone. The limiter stays on; only its budget grows.
export PORT=${PORT:-18090} ADMIN_USER=e2e-admin
# The server only accepts the Argon2id hash; generate it here so the fixture
# password stays out of the process environment of anything but this shell.
export ADMIN_PASSWORD_HASH=$(printf '%s' 'e2e-test-password-123' | "$BIN" hash-password)
export RATE_UPLOAD_PER_MIN=${RATE_UPLOAD_PER_MIN:-600}
"$BIN"
