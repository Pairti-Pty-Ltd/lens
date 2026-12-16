# Lens website release

The public page is a draft in `web/`. It is not on Firebase. The Hosting site `pairti-lens` in project `pairti-com-au` has no live release. The addresses reserved for it are https://pairti-lens.web.app and https://pairti-lens.firebaseapp.com.

## What is in the repo

`web/index.html` is the product page. The first screen is the install decision: the Pairti mark, the name, one sentence, the Homebrew command, and the app window (`web/window-files.png`). The next screen is the keymap, a short muted video (`web/window.mp4`) of that window with the file tree held still while the note moves. Three sections then state the tenets in prose, and the command is repeated. There is no feature grid and no second accent. Colour is `#050505`, `#ffffff`, `#a3a3a3`, and one accent `#2979ff`. Type is Inter, self-hosted. The mark is the white Pairti logo. The source is marked `noindex`. `web/site.css` is the only stylesheet. There is no script.

Look at it locally:

```sh
python3 -m http.server -d web 8080
```

Open http://localhost:8080. Port 8080 stays clear of `make wasm-serve`, which uses 8081.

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

The last preview of an earlier layout is https://pairti-lens--stage-j34xho17.web.app. It is `noindex`. This page is not on that channel yet. https://pairti-lens.web.app is still empty. The live release waits for an explicit yes to a named preview of this page. Then `grant-traynor` or `grant-pairti` runs `./scripts/publish` and types `PUBLISH`. Agents do not run `firebase deploy`, do not push a `published-*` tag, and do not type `PUBLISH`.
