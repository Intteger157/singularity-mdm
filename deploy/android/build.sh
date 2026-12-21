#!/usr/bin/env bash
set -euo pipefail
revision=c4df2a22aa47bbaf02f373a54a654503160fac89
repo=https://github.com/Intteger157/singularity-mdm-agent-android.git
cd "$(mktemp -d)"
git init -q
git fetch --quiet --depth=1 "$repo" "$revision"
git checkout -q --detach FETCH_HEAD
test "$(git rev-parse HEAD)" = "$revision"
./gradlew --no-daemon --max-workers=2 :app:assembleOpensourceRelease
cp app/build/outputs/apk/opensource/release/app-opensource-release-unsigned.apk /out/unsigned.apk
