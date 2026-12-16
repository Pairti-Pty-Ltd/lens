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

# Deploys run from a Mac with the person's own firebase login. GitHub holds no
# deploy key and no workflow deploys the site.
for wf in Path(".github/workflows").glob("*.y*ml"):
    text = wf.read_text().lower()
    for banned in ("firebase", "action-hosting-deploy", "hosting:channel"):
        assert banned not in text, f"{wf}: {banned}"
lib = Path("scripts/hosting-lib.sh").read_text()
assert "SITE=pairti-lens" in lib and "PROJECT=pairti-com-au" in lib
assert 'hosting_robots.py" "$2"' in lib
publish = Path("scripts/publish").read_text()
rollback = Path("scripts/rollback").read_text()
preview = Path("scripts/preview").read_text()
for name, text in (("publish", publish), ("rollback", rollback)):
    assert "need_tty" in text and "ask " in text and "stage_commit" in text and " live)" in text, name
    assert "deploy_live" in text and "published-" in text or "new_tag" in text, name
assert "ask PUBLISH" in publish and "merge-base --is-ancestor HEAD origin/main" in publish
assert '"$channel" == "live"' in preview and "stage_tree preview" in preview and "--expires 30d" in preview
assert "deploy_live" not in preview and "firebase deploy" not in preview

page = Path("web/index.html").read_text()
css = Path("web/site.css").read_text()
sentence = "Read and publish the Markdown in your Git projects."
command = "brew install --cask pairti-pty-ltd/tap/pairti-lens"
text = re.sub(r"<[^>]+>", "", page)

# The first screen is the install decision: name, sentence, command, then the product.
first_command = page.index('<pre class="command">')
assert page.index("<title>Lens</title>") < page.index("<h1 id=\"lens\">Lens</h1>") < page.index('<p class="lede">' + sentence) < first_command
assert first_command < page.index("media/hero.jpg") < page.index("Several project folders")
assert text.count(command) == 2, "the command appears in the first screen and once at the end"
assert "mark.svg" in page

# Preview stays noindex until a published-* tag. No script, form, frame, or analytics.
assert 'name="robots" content="noindex"' in page
# One self-hosted script, the section spine. It reads the page and sends nothing.
assert re.findall(r"<script[^>]*>", page) == ['<script src="nav.js" defer>'], re.findall(r"<script[^>]*>", page)
assert "</script>" in page and page.count("<script") == 1
nav = Path("web/nav.js").read_text()
for banned in ("http", "fetch(", "XMLHttpRequest", "sendBeacon", "WebSocket", "localStorage", "sessionStorage", "document.cookie", "eval(", "import("):
    assert banned not in nav, "nav.js: " + banned
for banned in ("<form", "<iframe", "<embed", "<object", "gtag", "googletagmanager", "google-analytics", "plausible", "analytics"):
    assert banned not in page.lower(), banned

# Every resource is self-hosted and present.
for ref in re.findall(r'(?:src|poster|href)="([^"]+)"', page):
    if ref.startswith("#"):
        assert 'id="' + ref[1:] + '"' in page, "no anchor " + ref
        continue
    if ref.startswith(("https://", "mailto:")):
        assert re.search(r'<a [^>]*href="' + re.escape(ref) + '"', page), "external URL outside a link: " + ref
        continue
    assert not ref.startswith(("http:", "//")), ref
    assert Path("web", ref).is_file(), "missing " + ref
assert "@import" not in css and "url(http" not in css

# Brand colours only.
for token in ("#050505", "#ffffff", "#a3a3a3", "#2979ff", "Inter"):
    assert token in css, token
hexes = {h.lower() for h in re.findall(r"#[0-9A-Fa-f]{3,8}\b", css)}
assert hexes <= {"#050505", "#ffffff", "#a3a3a3", "#2979ff", "#111111", "#222222"}, hexes
assert "rgb(" not in css and "hsl(" not in css

# The tenets, in the page's words.
for present in (
    "Several project folders",
    "keeps the first draft, its cursor, and its undo history",
    "Zettlr",
    "the template that project selected",
    "Vim keys",
    "View is Normal mode and Edit is Insert",
    "one buffer, one cursor, and one undo history",
    "does not recognise stays in the file",
    ":vsp splits the pane to the right and :sp splits it down",
    "Two panes on the same note share its buffer",
    "another person uses their own editor",
    "an agent edits a file beside you",
    "including text you have not saved",
    "its edit is refused",
    "You decide when to save",
    "The Markdown on disk is what Git reviews",
    "The PDF you preview is the file you download",
    "Word export uses the same report and that template",
    "Check pagination in Word",
    "Search, the outline, Git history, and a terminal sit with the note",
    "Reports combine several notes into one document",
    "one consolidated PDF or Word document",
    "is refused because the file changed",
):
    assert present in text, present

# No speed claims, no toolchain versions, no pixel-perfect Word claim.
for banned in ("pixel", "Typst", "Pandoc", "faster", "instant", "blazing"):
    assert banned.lower() not in text.lower(), banned
assert not re.search(r"\b\d+(\.\d+)?\s*(ms|fps)\b", text), "speed number"
assert not re.search(r"\bv?\d+\.\d+\.\d+\b", text), "version number"

# Open source, the company, and the GoGPU credit link out.
for link in (
    "https://github.com/Pairti-Pty-Ltd/lens",
    "https://pairti.com.au/",
    "https://www.linkedin.com/company/pairti",
    "https://github.com/gogpu",
):
    assert 'href="' + link + '"' in page, link
assert "MIT licence" in text
print("hosting files ok")
PY
