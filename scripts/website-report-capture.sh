#!/usr/bin/env bash
# Record the website's Reports section and the release-note stills from the
# browser workspace, on the fixture from scripts/website-fixture.sh.
#   web/media/report.mp4, web/media/report.jpg        (2720x1700)
#   docs/images/report-builder-organiser.png, -drag.png, -reorder.png  (1360x850)
# Needs Node with playwright@1.55 (PLAYWRIGHT_DIR=<its node_modules>), the
# Playwright Chromium build, ffmpeg, and port 8081 free. Then run
# make website-images for the copies.
# Usage: PLAYWRIGHT_DIR=... scripts/website-report-capture.sh
set -euo pipefail
root="$(git rev-parse --show-toplevel)"
cd "$root"
: "${PLAYWRIGHT_DIR:?set PLAYWRIGHT_DIR to a node_modules folder that holds playwright}"
work="$(mktemp -d "${TMPDIR:-/tmp}/lens-capture.XXXXXX")"
server=""
stop() { [[ -n "$server" ]] && kill "$server" 2>/dev/null || true; }
trap stop EXIT

make wasm
CGO_ENABLED=0 go build -tags nofakecgo -o build/lens-library ./cmd/lens-library

run() { # mode: a fresh fixture and server for each pass
  local mode="$1"
  stop
  scripts/website-fixture.sh "$work/library" >/dev/null
  build/lens-library -repo "$work/library" -assets build/wasm >"$work/server-$mode.log" 2>&1 &
  server=$!
  for _ in $(seq 50); do curl -fsS -o /dev/null http://127.0.0.1:8081/library/ 2>/dev/null && break; sleep 0.2; done
  PLAYWRIGHT_DIR="$PLAYWRIGHT_DIR" node scripts/website-report-capture.mjs "$mode" "$work/$mode"
}

run stills
run video
stop; server=""

ffmpeg -loglevel error -y -f concat -safe 0 -i "$work/video/frames/list.txt" \
  -vf "fps=30,scale=2720:1700:flags=lanczos:in_range=pc:out_range=tv,format=yuv420p" \
  -c:v libx264 -profile:v high -crf 20 -preset slow -an -movflags +faststart web/media/report.mp4
sips -s format jpeg -s formatOptions 90 "$work/stills/report.png" --out web/media/report.jpg >/dev/null
mkdir -p docs/images
for name in organiser drag reorder; do
  sips -Z 1360 -s format png "$work/stills/$name.png" --out "docs/images/report-builder-$name.png" >/dev/null
done
echo "Stills and frames are in $work"
