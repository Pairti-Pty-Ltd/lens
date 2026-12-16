# Shared by scripts/publish, scripts/rollback and scripts/preview. Not run on its own.
# Deploys use the Firebase CLI signed in as the person running the script
# (`firebase login`). No deploy key is stored in the repo or on GitHub.

SITE=pairti-lens
PROJECT=pairti-com-au
root="$(git rev-parse --show-toplevel)"
cd "$root"

need_firebase() {
  if ! command -v firebase > /dev/null; then
    echo "firebase is not on PATH. Install firebase-tools, then run firebase login." >&2
    exit 1
  fi
}

need_tty() {
  if [[ ! -r /dev/tty ]]; then
    echo "Refusing: there is no terminal. Run this yourself and answer the prompt." >&2
    exit 1
  fi
}

# ask WORD PROMPT: read WORD from the terminal, not from a pipe.
ask() {
  local word
  printf '%s' "$2"
  if ! IFS= read -r word < /dev/tty || [[ "$word" != "$1" ]]; then
    echo "Cancelled." >&2
    exit 1
  fi
}

# stage_commit COMMIT MODE: copy web/ and firebase.json at COMMIT to a temp
# folder and set indexing for MODE (live or preview). Prints the folder.
stage_commit() {
  local dir day
  dir="$(mktemp -d)"
  day="$(git log -1 --format=%cs "$1" -- web)"
  git archive "$1" web firebase.json | tar -x -C "$dir"
  (cd "$dir" && python3 "$root/scripts/hosting_robots.py" "$2" &&
    python3 "$root/scripts/hosting_hash.py" &&
    python3 "$root/scripts/hosting_sitemap.py" "$day")
  echo "$dir"
}

# stage_tree MODE: the same, from the working tree.
stage_tree() {
  local dir
  dir="$(mktemp -d)"
  cp -R web firebase.json "$dir/"
  (cd "$dir" && python3 "$root/scripts/hosting_robots.py" "$1" &&
    python3 "$root/scripts/hosting_hash.py" &&
    python3 "$root/scripts/hosting_sitemap.py" "$(TZ=Australia/Sydney date +%F)")
  echo "$dir"
}

deploy_live() {
  (cd "$1" && firebase deploy --only "hosting:$SITE" --project "$PROJECT" --non-interactive --message "$2")
}

new_tag() {
  echo "published-$(TZ=Australia/Sydney date +%Y-%m-%d-%H%M%S)"
}

# deploy_channel DIR CHANNEL: upload a staged folder to a 30-day preview
# channel and print its URL.
deploy_channel() {
  (cd "$1" && firebase hosting:channel:deploy "$2" --only "$SITE" --project "$PROJECT" --expires 30d --non-interactive --json) |
    python3 -c 'import json, sys; r = json.load(sys.stdin); assert r["status"] == "success", r; print(r["result"]["'"$SITE"'"]["url"])'
}
