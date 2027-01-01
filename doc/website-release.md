# Lens website release

The public page is in `web/`. The Hosting site is `pairti-lens` in project `pairti-com-au`. It is live at https://lens.pairti.com.au/. The same files are also served at https://pairti-lens.web.app and https://pairti-lens.firebaseapp.com, and the page names lens.pairti.com.au as canonical.

## What is in the repo

`web/index.html` is the product page. The first screen is the install decision: the Pairti mark, the name, one sentence, the Homebrew command, a link to the GitHub release, and the app window (`web/media/hero.jpg`) with two project folders, a note, and its outline. Each statement after that is a sentence followed by a recording of Lens doing it, with the keys pressed listed in order under the recording:

| Statement | Media | What it shows |
| --- | --- | --- |
| Vim keys | `vim.mp4`, `vim.jpg` | `/40` Enter, `cw45` Esc in Formatted, the same cursor in Raw, `u` undoes it in Raw |
| Split the window | `split.mp4`, `split.jpg` | `:vsp`, an edit on the right that appears in the left pane as it is typed, `Ctrl-W h`, `:sp`, a note from the other project in the new pane |
| Several project folders | `proj.mp4`, `proj.jpg` | an unsaved sentence, a note opened from the other project, the draft and cursor kept, undo and redo |
| Reports | `report.mp4`, `report.jpg` | the Reports folder in the file tree opened and the Harbour survey report clicked, with the organiser, the joined reading and the contents side by side; `field-safety.md` dragged in from team-handbook at the blue line between methods and findings, then dragged to the top, with the reading following; Export opening on the report's template, Pairti (pdf). The still is the four columns after the first drop |
| The PDF you preview | `pdf.mp4`, `pdf.jpg`, `word.jpg` | the report exported with the Pairti template and paged in Lens, and the Export panel set to Pairti (docx) |
| You, another person, and an agent | `concurrent.mp4`, `concurrent.jpg` | two browser windows on the same note, recorded at once and stacked: the top one drafts, the bottom one saves 40 → 45, the top one's `:w` is refused with "File changed on the server" and its draft stays. The agent steps are text |
| Everything sits with the note | `history.jpg` | the History diff of one commit |

The command is repeated at the end. The footer says Lens is MIT-licensed, links the source, Pairti, Pairti on LinkedIn, and the Homebrew tap, and credits GoGPU (`gogpu/ui`, `gg`, `wgpu`, `gogpu`). The GitHub and LinkedIn marks are inline SVG in the link colour, the Pairti link uses `mark.svg`, and the GoGPU credit shows GoGPU's own logo (`media/gogpu.png`, their GitHub organisation avatar) unaltered. There is no feature grid and no second accent. Colour is `#050505`, `#ffffff`, `#a3a3a3`, and one accent `#2979ff`, with `#111111` and `#222222` for surfaces and rules. Type is Inter, self-hosted, and the system monospace for keys and the command. The mark is the white Pairti logo. The source is marked `noindex`. `web/site.css` is the only stylesheet. `web/nav.js` and `web/motion.js` are the only scripts. `nav.js`: on screens 90rem and wider it turns the section list in the left margin into a drum that rotates with the scroll, with the current section at a blue tick on the spine and a ruler that moves at a different rate. Clicking a name scrolls to it. Without the script the list is plain links; under `prefers-reduced-motion` it does not turn. It reads the page and sends nothing. Under `prefers-reduced-motion` the recordings are replaced by their stills.

### How the media were made

Every picture is a frame or screencast of the browser editor (`make wasm`, `build/lens-library -repo <fixture> -assets build/wasm`) on a fixture library written for the page: `harbour-survey/` and `team-handbook/`, with a report file and a short Git history. No client document is in a picture. Headless Chrome drove the editor with real key presses through Playwright, recorded with the DevTools screencast at 2× and encoded with ffmpeg. The PDF in `pdf.mp4` is the file that Export produced with the Pairti template, committed to the fixture and opened in Lens. The Word export was checked as a real `.docx`. Nothing is a pan over a still.

The browser editor has no search index, no terminal, and no MCP server, and it does not pick up a change made on disk by another editor, though it refuses a save over one (HTTP 412 from `cmd/lens-library`). Search, the terminal, and the agent therefore have no picture. Capturing them needs the native app in a session with Screen Recording permission.

The Reports recording is repeatable from the repo. `scripts/website-fixture.sh [dir]` writes the fixture: `harbour-survey/` with four notes (one with the long name `04-sediment-and-dredging-recommendations.md`, so the organiser's cut shows), `team-handbook/` with `field-safety.md`, `onboarding.md` and `reviews.md`, and a root `.pairti-reports.json` with two reports, Harbour survey and New starter pack, both `"template": "pairti"`, committed in two commits. `PLAYWRIGHT_DIR=<node_modules with playwright 1.55> scripts/website-report-capture.sh` builds `make wasm` and `lens-library`, serves a fresh fixture on port 8081, and runs `scripts/website-report-capture.mjs` twice: once for the stills and once under the DevTools screencast. It writes `web/media/report.mp4` (H.264, yuv420p, faststart, no audio, 2720×1700), `web/media/report.jpg`, and the release-note stills `docs/images/report-builder-{organiser,drag,reorder}.png` (1360×850). Then run `make website-images`. Playwright launches the full Chromium build (`channel: 'chromium'` with `--enable-unsafe-webgpu --use-angle=metal`), since the headless shell has no WebGPU. The browser builds the report itself: the drag-in and the reorder are real pointer drags, saved through `PUT /api/reports`. Headless Chrome draws no pointer, so the capture page draws one, an arrow at the position of the real pointer events. It takes no input and is hidden in the stills.

Every other recording and still was made before the Reports folder replaced the Reports tab, and still shows the Files | Reports | History tabs: `hero.jpg` (and `og.jpg`, a crop of it), `vim.mp4`/`vim.jpg`, `split.mp4`/`split.jpg`, `proj.mp4`/`proj.jpg`, `pdf.mp4`/`pdf.jpg`, `concurrent.mp4`/`concurrent.jpg` and `history.jpg`. They are stale and should be recorded again with the same capture setup. `word.jpg` shows only the Export panel and is current.

`scripts/check-hosting.sh` checks the page: the command comes before the product, `noindex` is present, the only scripts are `nav.js` and `motion.js` and they make no requests, there is no form, frame or analytics, every file the page names is in `web/`, only the brand colours are used, the tenet sentences are present, and there is no speed number, toolchain version, or pixel-for-pixel Word claim.

Look at it locally:

```sh
make website-serve
```

Open http://127.0.0.1:8090. Port 8090 stays clear of `make wasm-serve`, which uses 8081.

`firebase.json` sets `hosting.site` to `pairti-lens` and `hosting.public` to `web`. The Go module is not part of the upload.

## Loading

- Each still has WebP copies at 720, 1440 and 2160 px (`media/<name>-<width>.webp`) in a `<picture>` with `sizes`, and the JPEG as the fallback. The hero is fetched first (`fetchpriority="high"`); the rest are lazy.
- Each recording has a 1360 px copy (`media/<name>-1360.mp4`) for screens up to 48rem. Recordings do not autoplay. `web/motion.js` loads and plays one when it comes near the screen and pauses it when it leaves; until then its still shows. Without the script, or with reduced motion, the stills stay.
- `scripts/website-images` (needs `cwebp` and `ffmpeg`) makes the copies. `scripts/website-images.lock` records the SHA-256 of each source they were made from, so only a new or changed picture or recording is remade. `make website-preview` and `make website-publish` run it first; if publish makes new copies it stops and asks for them to be committed, so what goes live is always in Git. `scripts/check-hosting.sh` fails if a copy is missing or stale. `make website-images` runs it on its own.
- At deploy, `scripts/hosting_hash.py` renames the fonts, media, `site.css`, `nav.js` and `motion.js` in the staged copy to `<name>.<10 hex>.<ext>` and rewrites every reference. `firebase.json` caches those names for a year as immutable. `og.jpg` and `mark.svg` keep their names because other sites link to them.
- The two Inter files are preloaded.
- On screens 90rem and wider the content keeps 10rem clear on both sides, so the spine never sits over a picture.

## Lighthouse

`scripts/lighthouse URL preview|live` runs Lighthouse 12.8.2 on a phone and a desktop profile and fails if the page misses a budget in `scripts/lighthouse_budget.py`. Performance moves a few points between runs, so each profile gets up to three tries. Reports are written to `build/lighthouse/`.

| | Phone | Desktop |
| --- | --- | --- |
| Performance | ≥ 90 | ≥ 95 |
| Accessibility, Best practices, SEO | 100 | 100 |
| Largest Contentful Paint | ≤ 2.5 s | ≤ 1.2 s |
| Total Blocking Time | ≤ 200 ms | ≤ 100 ms |
| Layout shift | ≤ 0.1 | ≤ 0.1 |
| Page weight on load | ≤ 1.5 MB | ≤ 1.5 MB |

A preview is `noindex` on purpose, so on a preview the "page is blocked from indexing" audit is skipped and every other SEO audit must still pass.

- `make website-preview` runs the budgets on the preview it uploaded.
- `make website-publish` uploads the exact commit to the `release` preview channel and runs the budgets there before it asks for `PUBLISH`. If a budget is missed, nothing is released. After the live release it runs them once more on https://lens.pairti.com.au/ and reports.
- `make website-lighthouse` runs them on the live site, or on `URL=<preview>`.

Raise a budget when the page gets better. Do not lower one to make a release pass.

## Search

The canonical address is https://lens.pairti.com.au/. `pairti-lens.web.app` serves the same files and its page names the custom domain as canonical.

- The head carries the title, a description, the canonical link, Open Graph and Twitter card tags with `media/og.jpg` (1200×630, a crop of `hero.jpg`), and a schema.org `SoftwareApplication` block (free, MIT, macOS, published by Pairti Pty Ltd). The data block does not run, so it is not blocked by the `script-src 'self'` policy. It has no ratings or reviews.
- `web/robots.txt` allows everything and names the sitemap.
- `sitemap.xml` is not in the repo. `scripts/hosting_sitemap.py` writes it into the staged copy at deploy time, with the commit date of `web/` as `lastmod` and the page's own pictures as image entries.
- `web/<32 hex>.txt` is the IndexNow key. It is public by design. `scripts/publish` calls `scripts/indexnow` after a live release, which tells IndexNow (Bing, Yandex, Seznam, Naver and others) that the page changed. `make website-indexnow` sends it again.
- Google does not use IndexNow. The sitemap is submitted once in Google Search Console, and Google reads it again on its own.

## Who can publish

The site is deployed from a Mac by a person signed in with `firebase login`, using their own Google account. No deploy key is stored in the repo or on GitHub, and no GitHub workflow deploys the site. A commit or tag on GitHub does not deploy anything. `scripts/check-hosting.sh` fails if a workflow mentions Firebase.

Anyone who can deploy to `pairti-com-au` Hosting with their own Google account can publish. Today that is the project's owners in Google Cloud IAM.

Each script has a make target that runs the hosting check first: `make website`, `make website-serve`, `make website-preview CHANNEL=<name>`, `make website-publish`, `make website-rollback`, `make website-indexnow`, `make website-images`, and `make website-lighthouse`.

| Script | What it does |
| --- | --- |
| `./scripts/preview <channel>` | Uploads the working tree's `web/` to a 30-day `noindex` preview channel, `https://pairti-lens--<channel>-<hash>.web.app`, and runs the Lighthouse budgets on it. It refuses `live`. |
| `./scripts/publish` | Refuses unless `web/` and `firebase.json` are committed and `HEAD` is on `origin/main`. Runs the hosting check and the Lighthouse budgets on a `release` preview of the commit. Reads `PUBLISH` from the terminal, removes `noindex` in a temporary copy of the committed `web/`, runs `firebase deploy --only hosting:pairti-lens`, then pushes a `published-*` tag that records the commit. |
| `./scripts/rollback` | Lists the `published-*` tags, reads `YES` from the terminal, deploys the chosen tag's `web/` live, and pushes a new `published-*` tag at that commit. |

`publish` and `rollback` read from the terminal, so a pipe or an agent cannot answer them. The shared steps are in `scripts/hosting-lib.sh`. A preview stays `noindex` and the live site does not.

Agents do not run `scripts/publish` or `scripts/rollback`, do not run `firebase deploy`, and do not type `PUBLISH` or `YES`. An agent may run `scripts/preview` when the person asks for a preview.

## The tags

The `published-*` tags are a record of what went live. They no longer trigger a deploy. The tag ruleset `published-tags` (id 29633971) still allows creating `refs/tags/published-*` only for `grant-traynor` and `grant-pairti`.

Repository ruleset `main` (id 29633089) blocks force-pushes and deleting `main`. It does not require a pull request.

## The old GitHub key

The site used to deploy from GitHub Actions with the secret `FIREBASE_SERVICE_ACCOUNT_PAIRTI_COM_AU`, a key for `github-hosting-deploy@pairti-com-au.iam.gserviceaccount.com` with `roles/firebasehosting.admin` on the whole project. The workflows that used it are deleted. On 2026-12-16 the secret was deleted from the repo, the `roles/firebasehosting.admin` binding was removed, and the service account was deleted with its keys. A copy of the old JSON key no longer works. A deleted service account can be restored for 30 days with `gcloud iam service-accounts undelete`.

## Live releases

The site went live on 16 December 2026. Each live release is recorded by a `published-*` tag:

| Tag | Commit | Time (AEDT) |
| --- | --- | --- |
| `published-2026-12-16-132251` | `59beb16` | 13:23 |
| `published-2026-12-16-134415` | `2d91a10` | 13:44 |
| `published-2026-12-16-142008` | `33475c2` | 14:20 |

The newest, `published-2026-12-16-142008`, is the current live release. The live page has no `noindex` mark and names https://lens.pairti.com.au/ as canonical.

To release a later commit, `grant-traynor` or `grant-pairti` runs `./scripts/publish` (or `make website-publish`) in their own terminal and types `PUBLISH`. To put an earlier release back, they run `./scripts/rollback` and type `YES`.

## Release log

The page `web/releases.html`, served at https://lens.pairti.com.au/releases, has one entry for each public versioned GitHub release of Lens, newest first. The latest three are visible and the earlier ones are inside a closed `<details>`. The website's `published-*` records and tags without a GitHub release are not included.

After each Lens release goes public, add its entry at the top of the first list and move the oldest visible entry to the top of the earlier releases. Update the latest-release line in the Install section of `web/index.html` to match. Use the GitHub release's publication time converted to Australia/Sydney, link to that release, and write one to three plain sentences about what people get from it. Read the release notes, and if the GitHub release only links to a changelog, read the changes between the two tags. Leave out minor fixes, build and CI details, client names and unreleased work. Commit and push the change, preview it with `scripts/preview`, then publish the site through the usual process. Nothing updates the log automatically.

`scripts/check-hosting.sh` allows Lens version numbers only in the release log's headings and link labels and in the home page's latest-release line.

Both pages have the same navigation in the header. On screens narrower than 48rem, a Menu button opens and closes it through `web/nav.js`. The content security policy blocks inline scripts, so the menu uses that existing script rather than a separate request.

## Footer

Both pages share the same footer. Beside the Pairti and Homebrew links, a row of inline SVG icons links to Pairti on LinkedIn, Grant Traynor on LinkedIn (marked GT), Lens on GitHub, the Pairti Pty Ltd Facebook Page and Pairti on X. Each icon has an accessible label and a tooltip. Grant's LinkedIn always sits beside the Pairti LinkedIn page.
