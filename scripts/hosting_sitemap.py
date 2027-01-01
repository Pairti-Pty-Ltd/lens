#!/usr/bin/env python3
"""Write web/sitemap.xml into a staged copy of the site.

usage: hosting_sitemap.py YYYY-MM-DD
The date is the last-modified date of the page: the commit date of web/ for
a live release. Run from the staged folder, not the checkout.
"""

import re
import sys
from pathlib import Path

SITE = "https://lens.pairti.com.au/"

# Every page the site serves, and the videos and pictures on it.
PAGES = ["index.html", "releases.html"]


def main() -> None:
    if len(sys.argv) != 2 or not re.fullmatch(r"\d{4}-\d{2}-\d{2}", sys.argv[1]):
        raise SystemExit("usage: hosting_sitemap.py YYYY-MM-DD")
    day = sys.argv[1]
    out = ['<?xml version="1.0" encoding="UTF-8"?>',
           '<urlset xmlns="http://www.sitemaps.org/schemas/sitemap/0.9"'
           ' xmlns:image="http://www.google.com/schemas/sitemap-image/1.1">']
    for page in PAGES:
        html = Path("web", page).read_text()
        loc = SITE if page == "index.html" else SITE + page.removesuffix(".html")
        out += ["  <url>", f"    <loc>{loc}</loc>", f"    <lastmod>{day}</lastmod>"]
        seen = set()
        for src in re.findall(r'<img[^>]*\ssrc="(media/[^"]+)"', html):
            if src not in seen and "gogpu" not in src:
                seen.add(src)
                out += ["    <image:image>", f"      <image:loc>{SITE}{src}</image:loc>", "    </image:image>"]
        out.append("  </url>")
    out.append("</urlset>")
    Path("web/sitemap.xml").write_text("\n".join(out) + "\n")


if __name__ == "__main__":
    main()
