#!/usr/bin/env python3
"""Set or clear the noindex mark on every page in web/.

preview: a Hosting preview channel must stay noindex.
live: the live release is indexable. scripts/publish and scripts/rollback stage with this mode.
"""

import sys
from pathlib import Path

META = '<meta name="robots" content="noindex">'


def main() -> None:
    if len(sys.argv) != 2 or sys.argv[1] not in {"preview", "live"}:
        raise SystemExit("usage: hosting_robots.py preview|live")
    for page in sorted(Path("web").glob("*.html")):
        text = page.read_text()
        if sys.argv[1] == "preview":
            if META not in text:
                text = text.replace("<head>", "<head>\n  " + META, 1)
        else:
            text = text.replace("  " + META + "\n", "")
            text = text.replace(META + "\n", "")
            text = text.replace(META, "")
        page.write_text(text)




if __name__ == "__main__":
    main()
