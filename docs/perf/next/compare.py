"""Run on Windows with Python 3.11+, Git and Go, from the repository root."""
import ctypes as ct
import os
from pathlib import Path
import shutil
import subprocess as sp
import tempfile
import time
import zipfile

BASE = "43bff39fcc8955d5aa400e20325c655507677467"
HERE = Path(__file__).resolve().parent
ROOT = HERE.parents[2]
BENCH = ("Workspace.*|StartupPagePaint|ResponsePane5000Lines|HistoryRepaint|"
         "CollectionLoad|CollectionRefresh|NetworkPaint|ResponseFirstPretty|FullBufferAdd")
PACKAGES = ("gui", "netlog", "capture")
PROBES = ("gui/workspace_load_test.go", "gui/network_perf_test.go",
          "netlog/buffer_perf_test.go", "capture/buffer_perf_test.go")


class Memory(ct.Structure):
    _fields_ = [("cb", ct.c_uint32), ("faults", ct.c_uint32)] + [
        (name, ct.c_size_t) for name in
        "peakWS ws peakPaged paged peakNonpaged nonpaged pagefile peakPagefile private".split()
    ]


def first_frame(binary, env, log):
    # Start the timer before CreateProcess. The child blocks after NewDriver
    # returns, so no GC or shutdown is requested before the OS sample.
    start = time.perf_counter_ns()
    with sp.Popen([binary, "-test.run=^TestWorkspaceProcess$", "-test.cpu=4"],
                  env=env, stdin=sp.PIPE, stdout=sp.PIPE) as proc:
        marker = proc.stdout.readline()
        elapsed = time.perf_counter_ns() - start
        if marker.strip() != b"FRAME":
            raise RuntimeError(marker)
        stats = Memory()
        stats.cb = ct.sizeof(stats)
        if not ct.windll.psapi.GetProcessMemoryInfo(
                ct.c_void_p(int(proc._handle)), ct.byref(stats), stats.cb):
            raise ct.WinError()
        proc.communicate(input=b"1", timeout=30)
        if proc.returncode:
            raise RuntimeError(proc.returncode)
        print("frame_ns", elapsed, "working_set", stats.ws, "private_bytes", stats.private,
              file=log, flush=True)


def compare(tmp):
    old = tmp / "before"
    archive = tmp / "base.zip"
    sp.run(["git", "archive", "--format=zip", "-o", archive, BASE], cwd=ROOT, check=True)
    with zipfile.ZipFile(archive) as z:
        z.extractall(old)
    for probe in PROBES:
        shutil.copyfile(ROOT / "internal" / probe, old / "internal" / probe)
    builds = {"before": old, "after": ROOT}
    binary = {}
    env = dict(os.environ, GOMAXPROCS="4", CGO_ENABLED="0")
    for tag, source in builds.items():
        for package in PACKAGES:
            path = tmp / f"{tag}-{package}.exe"
            sp.run(["go", "test", "-c", "-o", path, "./internal/" + package],
                   cwd=source, env=env, check=True)
            binary[tag, package] = path
        exe = tmp / (tag + "-reva.exe")
        sp.run(["go", "build", "-ldflags=-s -w", "-o", exe, "./cmd/reva"],
               cwd=source, env=env, check=True)
        with (HERE / (tag + ".txt")).open("w", encoding="utf8") as log:
            print("stripped_bytes", exe.stat().st_size, file=log)
    fixture = tmp / "launch"
    launch_env = dict(env, REVA_BENCH_FIXTURE=str(fixture))
    sp.run([binary["before", "gui"], "-test.run=^TestSeedLaunchFixture$"],
           env=launch_env, check=True)
    for tag in builds:
        with open(os.devnull, "w") as sink:
            first_frame(binary[tag, "gui"], launch_env, sink)
    for i in range(5):
        for tag in (reversed(builds) if i % 2 else builds):
            print(i + 1, tag, flush=True)
            with (HERE / (tag + ".txt")).open("a", encoding="utf8") as log:
                first_frame(binary[tag, "gui"], launch_env, log)
                for package in PACKAGES:
                    print("suite", package, file=log, flush=True)
                    sp.run([binary[tag, package], "-test.run=^Test(InitialHeap|WorkspaceHeap)$",
                            "-test.v", "-test.bench=^Benchmark(" + BENCH + ")$",
                            "-test.benchmem", "-test.benchtime=400ms", "-test.cpu=4",
                            "-test.count=1"], cwd=ROOT / "internal" / package,
                           env=dict(env, REVA_HOME=str(tmp / "home")), stdout=log, check=True)


if __name__ == "__main__":
    with tempfile.TemporaryDirectory() as scratch:
        compare(Path(scratch))
