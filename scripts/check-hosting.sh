#!/usr/bin/env bash
# Check the hosting files. This does not deploy and does not push a tag.
set -euo pipefail

root=$(cd "$(dirname "$0")/.." && pwd)
cd "$root"

# Every picture and recording has its smaller copies, made from the current file.
./scripts/website-images --check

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
assert "website-images" in publish and "website-images" in preview
assert "ask PUBLISH" in publish and "merge-base --is-ancestor HEAD origin/main" in publish
assert '"$channel" == "live"' in preview and "stage_tree preview" in preview and "deploy_channel" in preview
assert "--expires 30d" in lib and "hosting:channel:deploy" in lib
# Lighthouse gates both: a preview reports, and publish stops before PUBLISH if a budget is missed.
assert 'scripts/lighthouse" "$url/" preview' in preview
gate = publish.index('scripts/lighthouse" "$url/" preview')
assert gate < publish.index("ask PUBLISH") < publish.index('deploy_live "$dir"')
assert 'stage_commit "$commit" live' in publish and 'stage_commit "$commit" preview' in publish
budget = Path("scripts/lighthouse_budget.py").read_text()
assert '"accessibility": 100, "best-practices": 100, "seo": 100' in budget
assert "deploy_live" not in preview and "firebase deploy" not in preview

page = Path("web/index.html").read_text()
releases_page = Path("web/releases.html").read_text()
css = Path("web/site.css").read_text()
sentence = "Read and publish the Markdown in your Git projects."
command = "brew install --cask pairti-pty-ltd/tap/pairti-lens"
text = re.sub(r"<[^>]+>", "", page)

# The first screen is the install decision: name, sentence, command, then the product.
first_command = page.index('<pre class="command">')
assert page.index("<title>Lens: a Markdown editor for your Git projects</title>") < page.index("<h1 id=\"lens\">Lens</h1>") < page.index('<p class="lede">' + sentence) < first_command
assert first_command < page.index('src="media/hero.jpg"') < page.index("Several project folders")
assert text.count(command) == 2, "the command appears in the first screen and once at the end"
assert "mark.svg" in page

# Preview stays noindex until a published-* tag. No script, form, frame, or analytics.
assert 'name="robots" content="noindex"' in page
# One self-hosted script, the section spine. It reads the page and sends nothing.
# Two script tags: nav.js, and the schema.org data block, which never runs.
assert re.findall(r"<script[^>]*>", page) == ['<script type="application/ld+json">', '<script src="nav.js" defer>', '<script src="motion.js" defer>'], re.findall(r"<script[^>]*>", page)
ld = json.loads(re.search(r'<script type="application/ld\+json">(.*?)</script>', page, re.S).group(1))
assert ld["@type"] == "SoftwareApplication" and ld["name"] == "Lens" and ld["url"] == "https://lens.pairti.com.au/"
assert "aggregateRating" not in ld and "review" not in ld

# Search and sharing. The live domain is canonical; pairti-lens.web.app is a copy.
site = "https://lens.pairti.com.au/"
assert f'<link rel="canonical" href="{site}">' in page
assert f'<meta property="og:url" content="{site}">' in page
for meta in re.findall(r'<meta property="og:image" content="([^"]+)">', page):
    assert meta.startswith(site) and Path("web", meta[len(site):]).is_file(), meta
assert 'name="twitter:card" content="summary_large_image"' in page
assert 140 <= len(re.search(r'<meta name="description" content="([^"]+)">', page).group(1)) <= 200
robots = Path("web/robots.txt").read_text()
assert "Disallow: /\n" not in robots and f"Sitemap: {site}sitemap.xml" in robots
keys = [f for f in Path("web").iterdir() if re.fullmatch(r"[0-9a-f]{32}\.txt", f.name)]
assert len(keys) == 1 and keys[0].read_text() == keys[0].stem, "IndexNow key file"
assert not Path("web/sitemap.xml").exists(), "sitemap.xml is built at deploy time"
nav = Path("web/nav.js").read_text() + Path("web/motion.js").read_text()
for banned in ("http", "fetch(", "XMLHttpRequest", "sendBeacon", "WebSocket", "localStorage", "sessionStorage", "document.cookie", "eval(", "import("):
    assert banned not in nav, "nav.js: " + banned
for banned in ("<form", "<iframe", "<embed", "<object", "gtag", "googletagmanager", "google-analytics", "plausible", "analytics"):
    assert banned not in page.lower(), banned

# Every resource is self-hosted and present.
# Recordings load when they come near the screen; nothing autoplays on load.
assert " autoplay" not in page and "poster=" not in page
assert page.count('fetchpriority="high"') == 1 and 'src="media/hero.jpg" width="2720" height="1700" alt=' in page
def check_refs(current):
    refs = re.findall(r'(?:src|poster|href)="([^"]+)"', current)
    for srcset in re.findall(r'srcset="([^"]+)"', current):
        refs += [part.split()[0] for part in srcset.split(",")]
    for ref in refs:
        if ref.startswith(("https://", "mailto:")):
            if f'<link rel="canonical" href="{ref}">' in current:
                continue
            assert re.search(r'<a [^>]*href="' + re.escape(ref) + '"', current), "external URL outside a link: " + ref
            continue
        assert not ref.startswith(("http:", "//")), ref
        path, sep, fragment = ref.partition("#")
        if not path:
            target = None
            target_page = current
        elif path in ("./", "/"):
            target = Path("web/index.html")
        elif path == "releases":
            target = Path("web/releases.html")
        else:
            target = Path("web", path)
        if target is not None:
            assert target.is_file(), "missing " + ref
            target_page = target.read_text() if fragment else ""
        if fragment:
            assert 'id="' + fragment + '"' in target_page, "no anchor " + ref

check_refs(page)
check_refs(releases_page)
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
# Lens release versions are allowed only in the release log and the latest-release line.
# Toolchain versions and other version numbers elsewhere remain forbidden.
release_match = re.search(r'<section class="releases releases-page wrap" aria-labelledby="releases">(.*?)</section>', releases_page, re.S)
assert release_match, "release log missing"
release_log = release_match.group(1)
assert '<li class="release"' not in page, "release entries belong on the releases page"
release_items = re.findall(r'<li class="release" id="([^"]+)">(.*?)</li>', release_log, re.S)
assert release_items, "release log is empty"
versions = []
dates = []
for release_id, item in release_items:
    found = re.search(r'<h2 class="release-version">Lens (\d+\.\d+\.\d+)</h2>', item)
    assert found, release_id
    version = found.group(1)
    assert release_id == "lens-" + version.replace(".", "-"), release_id
    assert f'href="https://github.com/Pairti-Pty-Ltd/lens/releases/tag/v{version}"' in item, version
    dated = re.search(r'<time datetime="(\d{4}-\d{2}-\d{2})">(.*?)</time>', item)
    assert dated, version
    versions.append(tuple(map(int, version.split("."))))
    dates.append(dated.group(1))
    desc = re.search(r'<p class="release-text">(.*?)</p>', item, re.S)
    assert desc and desc.group(1).strip(), version
assert versions == sorted(set(versions), reverse=True), "release log must be newest first, without duplicates"
assert dates == sorted(dates, reverse=True), "release dates must be newest first"
checked_log = re.sub(r'<h2 class="release-version">Lens \d+\.\d+\.\d+</h2>', '<h2>Lens</h2>', release_log)
checked_log = re.sub(r'<span class="sr-only">: Lens \d+\.\d+\.\d+</span>', '<span></span>', checked_log)
before, after = releases_page.split(release_match.group(0), 1)
releases_version_text = re.sub(r"<[^>]+>", "", before + checked_log + after)

latest_version = ".".join(map(str, versions[0]))
first_date = re.search(r'<time datetime="\d{4}-\d{2}-\d{2}">.*?</time>', release_items[0][1]).group(0)
latest = f'<p class="aside latest-release" id="releases">Latest: <a href="releases">Lens {latest_version}, {first_date}</a></p>'
assert page.count(latest) == 1, "home page latest-release line does not match the newest release"
version_text = re.sub(r"<[^>]+>", "", page.replace(latest, ""))
for candidate in (version_text, releases_version_text):
    assert not re.search(r"\bv?\d+\.\d+\.\d+\b", candidate), "version number"

# Both pages share the site navigation, and the releases page has its own metadata.
assert sorted(p.name for p in Path("web").glob("*.html")) == ["index.html", "releases.html"]
release_url = site + "releases"
assert f'<link rel="canonical" href="{release_url}">' in releases_page
assert f'<meta property="og:url" content="{release_url}">' in releases_page
assert 'name="robots" content="noindex"' in releases_page
releases_text = re.sub(r"<[^>]+>", "", releases_page)
release_description = re.search(r'<meta name="description" content="([^"]+)">', releases_page).group(1)
assert 140 <= len(release_description) <= 200
release_title = re.search(r"<title>(.*?)</title>", releases_page).group(1)
for prop, value in (("og:title", release_title), ("og:description", release_description), ("og:image", site + "media/og.jpg"), ("og:site_name", "Lens by Pairti")):
    assert f'<meta property="{prop}" content="{value}">' in releases_page, prop
assert releases_page.count("<h1 ") == 1
assert re.findall(r"<script[^>]*>", releases_page) == ['<script src="nav.js" defer>']
assert 'name="twitter:card" content="summary_large_image"' in releases_page
for banned in ("<form", "<iframe", "<embed", "<object", "gtag", "googletagmanager", "google-analytics", "plausible", "analytics"):
    assert banned not in releases_page.lower(), banned
for banned in ("pixel", "Typst", "Pandoc", "faster", "instant", "blazing"):
    assert banned.lower() not in releases_text.lower(), banned
assert not re.search(r"\b\d+(\.\d+)?\s*(ms|fps)\b", releases_text), "speed number"

for banned in (chr(0x2013), chr(0x2014), "SAVA-P", "Refer Assure", "Knox", "Ethos"):
    assert banned.lower() not in releases_page.lower(), banned
for current in (page, releases_page):
    assert banned.lower() not in current.lower(), banned
    assert '<button class="menu-toggle" type="button" aria-expanded="false" aria-controls="site-menu">' in current
    assert current.count('<nav class="site-nav" id="site-menu" aria-label="Main">') == 1
    menu = current.split('<nav class="site-nav" id="site-menu" aria-label="Main">', 1)[1].split("</nav>", 1)[0]
    for href in ("./", "releases", "https://github.com/Pairti-Pty-Ltd/lens", "https://pairti.com.au/"):
        assert f'href="{href}"' in menu, href
    current_links = re.findall(r'<a href="([^"]+)" aria-current="page">', menu)
    assert current_links == (["./"] if current == page else ["releases"]), current_links

# Open source, the company, and the GoGPU credit link out.
for link in (
    "https://github.com/Pairti-Pty-Ltd/lens",
    "https://pairti.com.au/",
    "https://www.linkedin.com/company/pairti",
    "https://github.com/gogpu",
):
    assert 'href="' + link + '"' in page, link
assert "MIT licence" in text
# Footer social links on every page. Grant's LinkedIn sits beside Pairti's.
expected_social = [
    "https://www.linkedin.com/company/pairti",
    "https://www.linkedin.com/in/grant-traynor-636b095/",
    "https://github.com/Pairti-Pty-Ltd/lens",
    "https://www.facebook.com/profile.php?id=61591564157783",
    "https://x.com/PairtiAu",
]
footers = []
for current in (page, releases_page):
    footer = current.split('<footer class="foot wrap">', 1)[1].split("</footer>", 1)[0]
    footers.append(footer)
    social_links = re.findall(r'<a class="social-link[^"]*" href="([^"]+)" aria-label="([^"]+)" title="([^"]+)">(.*?)</a>', footer, re.S)
    assert [link[0] for link in social_links] == expected_social, "footer social links"
    for href, label, title, content in social_links:
        assert label and label == title and "<svg " in content and 'aria-hidden="true"' in content, href
    assert ">GT</span>" in social_links[1][3], "Grant's LinkedIn badge"
assert footers[0] == footers[1], "page footers differ"
for link in ("https://x.com/PairtiAu", "https://www.facebook.com/profile.php?id=61591564157783", "https://www.linkedin.com/company/pairti"):
    assert link in ld["publisher"]["sameAs"], link

print("hosting files ok")
PY
