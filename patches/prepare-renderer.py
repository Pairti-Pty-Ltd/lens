"""Prepare the pinned native renderer without editing the shared Go module cache."""
import json
import os
from pathlib import Path
import shutil
import subprocess
import sys
import tempfile

root = Path(__file__).resolve().parents[1]
dest, patch = map(Path, sys.argv[1:])
env = dict(os.environ, GOWORK="off", GOFLAGS="")

def go(*args, cwd=root):
    return subprocess.check_output(["go", *args], cwd=cwd, env=env, text=True)

module = "github.com/gogpu/gg"
version = go("list", "-mod=readonly", "-m", "-f", "{{.Version}}", module).strip()
if not patch.name.startswith(f"gg-{version}-"):
    sys.exit(f"Recheck the glyph-page patch for {module} {version}")
source = json.loads(go("mod", "download", "-json", f"{module}@{version}"))["Dir"]
dest.parent.mkdir(parents=True, exist_ok=True)
with tempfile.TemporaryDirectory(dir=dest.parent) as tmp:
    work = Path(tmp) / "workspace"
    work.mkdir()
    # copyfile gives the build its own writable files for patch(1).
    shutil.copytree(source, work / "gg", copy_function=shutil.copyfile)
    for directory, _, _ in os.walk(work / "gg"):
        os.chmod(directory, 0o755)
    subprocess.run(["patch", "-p1", "-F", "0", "-i", str(patch.resolve())],
                   cwd=work / "gg", check=True)
    go("work", "init", str(root), cwd=work)
    subprocess.run(["go", "work", "edit", f"-replace={module}@{version}=./gg"],
                   cwd=work, env=dict(env, GOWORK=str(work / "go.work")), check=True)
    try:
        work.rename(dest)
    except OSError:
        if not (dest / "go.work").is_file():
            raise
