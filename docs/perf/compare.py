"""Run from the repository root. Requires Python 3, Git and Go 1.26."""
import json
from pathlib import Path
import subprocess
import tempfile

BASE = "0edcf8f115c84c0ddbf05a1c47e69b240a796d69"
OUT = Path(__file__).resolve().parent
ROOT = Path.cwd()
with tempfile.TemporaryDirectory() as scratch:
    tmp = Path(scratch)
    replacements = {}
    paths = subprocess.check_output(["git", "diff", "--name-only", BASE, "--", "*.go"], text=True)
    for name in paths.splitlines():
        if name.endswith("_test.go"):
            continue
        copy = tmp / name
        copy.parent.mkdir(exist_ok=True, parents=True)
        copy.write_bytes(subprocess.check_output(["git", "show", BASE + ":" + name]))
        replacements[str(ROOT / name)] = str(copy)
    replacements[str(ROOT / "internal/gui/workspace_cache_test.go")] = ""
    overlay = tmp / "base.json"
    overlay.write_text(json.dumps({"Replace": replacements}), encoding="utf8")
    builds = {"original": ["-overlay", str(overlay)], "final": []}
    for name, args in builds.items():
        subprocess.run(["go", "test", "-c", *args, "-o", str(tmp / (name + ".exe")), "./internal/gui"], check=True)
    for i in range(5):
        for name in (list(builds) if i % 2 == 0 else list(reversed(builds))):
            print(i + 1, name, flush=True)
            with (OUT / (name + ".txt")).open("ab" if i else "wb") as log:
                subprocess.run([str(tmp / (name + ".exe")), "-test.run=^TestWorkspaceHeap$", "-test.v",
                                "-test.bench=^(BenchmarkWorkspace.*|BenchmarkStartupPagePaint|BenchmarkResponseRepaint5000Lines|BenchmarkHistoryRepaint)$",
                                "-test.benchmem", "-test.benchtime=400ms", "-test.cpu=4", "-test.count=1"],
                               cwd=ROOT / "internal/gui", stdout=log, check=True)
