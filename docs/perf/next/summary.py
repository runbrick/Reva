"""Summarize completed compare.py output without rounding the input samples."""
from collections import defaultdict
from pathlib import Path
import re
from statistics import median

HERE = Path(__file__).resolve().parent
NAMES = {
    "WorkspaceStart": "工作区首帧与关闭",
    "CollectionLoad": "磁盘加载、校验",
    "CollectionRefresh": "集合树刷新",
    "WorkspacePaint": "集合工作区重绘",
    "WorkspaceRequestPaint": "打开请求后重绘",
    "WorkspaceHistoryFilter": "历史筛选",
    "HistoryRepaint": "历史页重绘",
    "NetworkPaint/Log": "网络日志重绘",
    "NetworkPaint/Capture": "抓包页重绘",
    "ResponseFirstPretty": "JSON 首次美化与编辑器初始化",
    "ResponsePane5000Lines": "5000 行响应重绘",
    "StartupPagePaint": "空启动页重绘",
    "netlog": "网络日志满载追加",
    "capture": "抓包满载追加",
}


def samples(tag):
    result = defaultdict(list)
    for line in (HERE / (tag + ".txt")).read_text(encoding="utf8").splitlines():
        if line.startswith("suite "):
            suite = line.split()[1]
        if line.startswith(("frame_ns", "stripped_bytes")):
            fields = line.split()
            for name, value in zip(fields[::2], fields[1::2]):
                result[name].append((int(value),))
        if "heap " in line and "bytes" in line:
            result["live" if "delta" in line else "initial"].append((int(line.split()[-2]),))
        match = re.match(r"Benchmark(.+?)-4\s+\d+\s+([\d.]+) ns/op\s+(\d+) B/op\s+(\d+) allocs/op", line)
        if match:
            key, ns, size, count = match.groups()
            result[suite if key == "FullBufferAdd" else key].append((float(ns), int(size), int(count)))
    for name in [*NAMES, "frame_ns", "working_set", "private_bytes", "initial", "live"]:
        if len(result[name]) != 5:
            raise ValueError(f"{tag} {name} needs five samples")
    return result


def summarize():
    before, after = samples("before"), samples("after")
    for key in ("frame_ns", "working_set", "private_bytes", "initial", "live", "stripped_bytes"):
        a, b = ([r[0] for r in source[key]] for source in (before, after))
        print(key, median(a), median(b), f"{median(b)/median(a)-1:+.2%}", min(a), max(a), min(b), max(b))
    for key, title in NAMES.items():
        (a, b, c), (x, y, z) = ([median(v) for v in zip(*source[key])] for source in (before, after))
        print(f"| {title} | {a/1000:,.3f} | {x/1000:,.3f} | {x/a-1:+.1%} | {a/x:.2f}× | {b:,} → {y:,} | {c:,} → {z:,} |")


if __name__ == "__main__":
    summarize()
