#!/usr/bin/env bash
# Check the hosting files. This does not deploy and does not push a tag.
set -euo pipefail

root=$(cd "$(dirname "$0")/.." && pwd)
cd "$root"

python3 - <<'PY'
import json
import re
from pathlib import Path

firebase = json.loads(Path("firebase.json").read_text())
hosting = firebase["hosting"]
assert hosting["site"] == "pairti-lens", hosting["site"]
assert hosting["public"] == "web", hosting["public"]
assert "rewrites" not in hosting
csp = hosting["headers"][-1]["headers"][-1]
assert csp["key"] == "Content-Security-Policy"
assert "googletagmanager" not in csp["value"]
assert "google-analytics" not in csp["value"]
assert "script-src 'self'" in csp["value"]

preview = Path(".github/workflows/deploy-preview.yml").read_text()
live = Path(".github/workflows/deploy-live.yml").read_text()
for name, text in (("preview", preview), ("live", live)):
    assert "pull_request_target:" not in text, name
    assert "FIREBASE_SERVICE_ACCOUNT_REGIONAL_FINANCE_SOLUTIONS" not in text, name
    assert "FIREBASE_SERVICE_ACCOUNT_PAIRTI_COM_AU" in text, name
    assert "pairti-com-au" in text, name
assert "channelId: live" not in preview
assert "channelId: live" in live

assert "pull_request:" in preview
assert "github.event.pull_request.head.repo.full_name == github.repository" in preview
assert "expires: 30d" in preview
assert "branches:" not in live.split("jobs:", 1)[0]
assert "published-*" in live
assert 'channel="live"' in live
assert "Refusing channelId live" in live

page = Path("web/index.html").read_text()
css = Path("web/site.css").read_text()
sentence = "Read and publish the Markdown in your Git projects."
command = "brew install --cask pairti-pty-ltd/tap/pairti-lens"
assert page.index("<title>Lens</title>") < page.index("<h1>Lens</h1>") < page.index('<p class="lede">' + sentence) < page.index(command) < page.index("window-files.png") < page.index("several project folders")
assert 'name="robots" content="noindex"' in page
assert "<script" not in page
assert "<form" not in page
assert "mark.svg" in page
assert "window.mp4" in page
assert "window-keys.png" in page
assert "card" not in page.lower()
assert page.count("<h2>") == 3
for token in ("#050505", "#ffffff", "#a3a3a3", "#2979ff", "Inter"):
    assert token in css, token
hexes = set(re.findall(r"#[0-9A-Fa-f]{6}", css))
assert hexes <= {"#050505", "#ffffff", "#a3a3a3", "#2979ff", "#111111", "#222222"}, hexes
for present in (
    "several project folders",
    "Zettlr",
    "Vim keys",
    "another person",
    "an agent",
    "The PDF you preview is the file you download",
    "Word export",
    "Git reviews",
    "terminal",
):
    assert present in page, present
print("hosting files ok")
PY
