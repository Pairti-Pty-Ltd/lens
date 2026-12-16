# Lens website release

The public page is a draft in `web/`. It is not on Firebase. The Hosting site `pairti-lens` in project `pairti-com-au` has no live release. The addresses reserved for it are https://pairti-lens.web.app and https://pairti-lens.firebaseapp.com.

## What is in the repo

`web/index.html` is the product page. The first screen is the install decision: the Pairti mark, the name, one sentence, the Homebrew command, a link to the GitHub release, and the app window (`web/media/hero.jpg`) with two project folders, a note, and its outline. Each statement after that is a sentence followed by a recording of Lens doing it, with the keys pressed listed in order under the recording:

| Statement | Media | What it shows |
| --- | --- | --- |
| Vim keys | `vim.mp4`, `vim.jpg` | `/40` Enter, `cw45` Esc in Formatted, the same cursor in Raw, `u` undoes it in Raw |
| Split the window | `split.mp4`, `split.jpg` | `:vsp`, an edit on the right that appears in the left pane as it is typed, `Ctrl-W h`, `:sp`, a note from the other project in the new pane |
| Several project folders | `proj.mp4`, `proj.jpg` | an unsaved sentence, a note opened from the other project, the draft and cursor kept, undo and redo |
| Reports | `report.mp4`, `report.jpg` | the Harbour survey report in the Reports tab with overview.md and methods.md, each opened from the report, and Export Report… opening on the report's template, Pairti (pdf) |
| The PDF you preview | `pdf.mp4`, `pdf.jpg`, `word.jpg` | the report exported with the Pairti template and paged in Lens, and the Export panel set to Pairti (docx) |
| You, another person, and an agent | `concurrent.mp4`, `concurrent.jpg` | two browser windows on the same note, recorded at once and stacked: the top one drafts, the bottom one saves 40 → 45, the top one's `:w` is refused with "File changed on the server" and its draft stays. The agent steps are text |
| Everything sits with the note | `history.jpg` | the History diff of one commit, full width |

The command is repeated at the end. The footer says Lens is MIT-licensed, links the source, Pairti, Pairti on LinkedIn, and the Homebrew tap, and credits GoGPU (`gogpu/ui`, `gg`, `wgpu`, `gogpu`). The GitHub and LinkedIn marks are inline SVG in the link colour, the Pairti link uses `mark.svg`, and the GoGPU credit shows GoGPU's own logo (`media/gogpu.png`, their GitHub organisation avatar) unaltered. There is no feature grid and no second accent. Colour is `#050505`, `#ffffff`, `#a3a3a3`, and one accent `#2979ff`, with `#111111` and `#222222` for surfaces and rules. Type is Inter, self-hosted, and the system monospace for keys and the command. The mark is the white Pairti logo. The source is marked `noindex`. `web/site.css` is the only stylesheet. `web/nav.js` is the only script: on screens 90rem and wider it turns the section list in the left margin into a drum that rotates with the scroll, with the current section at a blue tick on the spine and a ruler that moves at a different rate. Clicking a name scrolls to it. Without the script the list is plain links; under `prefers-reduced-motion` it does not turn. It reads the page and sends nothing. Under `prefers-reduced-motion` the recordings are replaced by their stills.

### How the media were made

Every picture is a frame or screencast of the browser editor (`make wasm`, `build/lens-library -repo <fixture> -assets build/wasm`) on a fixture library written for the page: `harbour-survey/` and `team-handbook/`, with a report file and a short Git history. No client document is in a picture. Headless Chrome drove the editor with real key presses through Playwright, recorded with the DevTools screencast at 2× and encoded with ffmpeg. The PDF in `pdf.mp4` is the file that Export produced with the Pairti template, committed to the fixture and opened in Lens. The Word export was checked as a real `.docx`. Nothing is a pan over a still.

The browser editor has no search index, no terminal, and no MCP server, and it does not pick up a change made on disk by another editor, though it refuses a save over one (HTTP 412 from `cmd/lens-library`). It cannot add a file to a report, so the report was defined in the fixture's `.pairti-reports.json` with `"template": "pairti"`. Search, the terminal, and the agent therefore have no picture. Capturing them needs the native app in a session with Screen Recording permission.

`scripts/check-hosting.sh` checks the page: the command comes before the product, `noindex` is present, the only script is `nav.js` and it makes no requests, there is no form, frame or analytics, every file the page names is in `web/`, only the brand colours are used, the tenet sentences are present, and there is no speed number, toolchain version, or pixel-for-pixel Word claim.

Look at it locally:

```sh
python3 -m http.server -b 127.0.0.1 -d web 8090
```

Open http://127.0.0.1:8090. Port 8090 stays clear of `make wasm-serve`, which uses 8081.

`firebase.json` sets `hosting.site` to `pairti-lens` and `hosting.public` to `web`. The Go module is not part of the upload.

## Who can publish

A commit to `main`, including app work, does not deploy. The preview workflow runs on `pull_request` for `web/`, `firebase.json`, and the two hosting workflow files. It does not run on `pull_request_target`. A fork pull request fails the job condition `github.event.pull_request.head.repo.full_name == github.repository`, so the Firebase secret is not used. A same-repo pull request uploads a 30-day noindex preview and does not set `channelId` to `live`.

The Actions button uploads a preview channel and refuses `channelId` `live`. A `published-*` tag is the live release. The live upload removes `noindex`. A preview stays `noindex`. https://pairti-lens.web.app stays empty until that tag exists.

`./scripts/publish` reads the word `PUBLISH` from the terminal and then pushes a `published-*` tag. A pipe cannot answer it. `./scripts/rollback` reads `YES` from the terminal and pushes a new `published-*` tag at an older published commit. Neither script runs `firebase deploy`.

## The key

The GitHub Actions secret is `FIREBASE_SERVICE_ACCOUNT_PAIRTI_COM_AU`. It is a key for `github-hosting-deploy@pairti-com-au.iam.gserviceaccount.com`, which has `roles/firebasehosting.admin` on project `pairti-com-au`. That role can replace every Hosting site in the project, not only `pairti-lens`. It is not `FIREBASE_SERVICE_ACCOUNT_REGIONAL_FINANCE_SOLUTIONS`. The key is not in the repo.

## Who can tag

Protecting `main` does not restrict tags.

The tag ruleset `published-tags` (id 29633971) allows creation of `refs/tags/published-*` only by `grant-traynor` and `grant-pairti`. `David-RegFin` and `DebbieT68` cannot create one.

## The main branch

Repository ruleset `main` (id 29633089) is active. It blocks force-pushes and blocks deleting `main`. It does not require a pull request. Nobody can bypass it, including the admins. Those two rules do not restrict tags.

## Not done yet

The preview of this page is https://pairti-lens--landing-gloex3ew.web.app (channel `landing`, from commit `f23c070`). It is `noindex`. https://pairti-lens.web.app is still empty. The live release waits for an explicit yes to that preview URL. Then `grant-traynor` or `grant-pairti` runs `./scripts/publish` and types `PUBLISH`. Agents do not run `firebase deploy`, do not push a `published-*` tag, and do not type `PUBLISH`.
