#!/usr/bin/env python3
"""Give the site's files content-hashed names in a staged copy.

Run from the staged folder, not the checkout. media/hero.jpg becomes
media/hero.<10 hex>.jpg and every reference in index.html and site.css is
rewritten, so firebase.json can cache those files for a year. og.jpg and
mark.svg keep their names because other sites link to them.
"""

import hashlib
import re
from pathlib import Path

WEB = Path("web")
KEEP = {"media/og.jpg", "mark.svg"}
HASHED = re.compile(r"\.[0-9a-f]{10}\.[a-z0-9]+$")


def digest(path: Path) -> str:
    return hashlib.sha256(path.read_bytes()).hexdigest()[:10]


def rename(rel: str) -> str:
    path = WEB / rel
    new = f"{path.stem}.{digest(path)}{path.suffix}"
    path.rename(path.with_name(new))
    return str(Path(rel).with_name(new))


def rewrite(text: str, moves: dict[str, str]) -> str:
    # Longest names first, and only whole paths: a quote, slash, paren, comma or space on each side.
    for old in sorted(moves, key=len, reverse=True):
        text = re.sub(r'(?<=["/( ,])' + re.escape(old) + r'(?=["\) ,])', moves[old], text)
    return text


def main() -> None:
    moves = {}
    for folder in ("fonts", "media"):
        for path in sorted((WEB / folder).iterdir()):
            rel = str(path.relative_to(WEB))
            if path.is_file() and rel not in KEEP and not HASHED.search(rel) and path.suffix != ".txt":
                moves[rel] = None
    for rel in list(moves):
        moves[rel] = rename(rel)

    css = WEB / "site.css"
    css.write_text(rewrite(css.read_text(), moves))
    for rel in ("site.css", "nav.js", "motion.js"):
        moves[rel] = rename(rel)

    for page in sorted(WEB.glob("*.html")):
        text = rewrite(page.read_text(), moves)
        for old in moves:
            assert not re.search(r'["/( ,]' + re.escape(old) + r'["\) ,]', text), old
        page.write_text(text)


if __name__ == "__main__":
    main()
