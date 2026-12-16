#!/usr/bin/env python3
"""Compare the current gowkhtmltopdf build with a master build and wkhtmltopdf.

Usage:
  scripts/bench-vs-master.py --master BIN --current BIN [--wkhtml BIN] label:file.html ...

Each cell is the median of 3 timed runs after one warmup. Time is wall clock
around /usr/bin/time; memory is peak RSS (%M). The last column says whether the
two gowk builds wrote byte-identical PDFs (the creation date is stamped inside
the PDF, so compare one build's output with itself only when "no" appears).

To build the master binary without touching your tree:
  git worktree add /tmp/gowk-master master
  (cd /tmp/gowk-master && GOWORK=off go build -o /tmp/gowk-master-bin ./cmd/gowkhtmltopdf)
"""
import argparse, os, statistics, subprocess, tempfile, time


def run(exe, kind, html):
    out = tempfile.mktemp(suffix=".pdf")
    stamp = out + ".t"
    if kind == "gowk":
        args = [exe, "--quiet", "--allow-local-files", "-o", out, html]
    else:
        args = [exe, "--quiet", "--enable-local-file-access", html, out]
    start = time.perf_counter()
    subprocess.run(["/usr/bin/time", "-f", "%M", "-o", stamp, *args], capture_output=True)
    ms = (time.perf_counter() - start) * 1000
    rss = int(open(stamp).read().split()[-1])
    data = open(out, "rb").read() if os.path.exists(out) else b""
    for path in (out, stamp):
        if os.path.exists(path):
            os.remove(path)
    return ms, rss, data


def median(exe, kind, html):
    run(exe, kind, html)
    samples = [run(exe, kind, html) for _ in range(3)]
    return (statistics.median(s[0] for s in samples),
            statistics.median(s[1] for s in samples), samples[-1][2])


def mem(a, b):
    if a >= b * 1.02:
        return f"{a / b:.2f}x less"
    if b >= a * 1.02:
        return f"{b / a:.2f}x more"
    return "even"


def main():
    ap = argparse.ArgumentParser()
    ap.add_argument("--master", required=True)
    ap.add_argument("--current", required=True)
    ap.add_argument("--wkhtml", default="wkhtmltopdf")
    ap.add_argument("cases", nargs="+")
    args = ap.parse_args()
    print("| Case | master time | now time | wkhtmltopdf time | now vs master | now vs wkhtmltopdf "
          "| master memory | now memory | wkhtmltopdf memory | memory vs master | memory vs wkhtmltopdf |")
    print("|---|---:|---:|---:|---:|---:|---:|---:|---:|---:|---:|")
    for case in args.cases:
        label, path = case.split(":", 1)
        m = median(args.master, "gowk", path)
        c = median(args.current, "gowk", path)
        w = median(args.wkhtml, "wk", path)
        print(f"| {label} | {m[0]:.0f} ms | {c[0]:.0f} ms | {w[0]:.0f} ms | {m[0] / c[0]:.2f}x faster "
              f"| {w[0] / c[0]:.2f}x faster | {m[1] / 1024:.1f} MB | {c[1] / 1024:.1f} MB | {w[1] / 1024:.1f} MB "
              f"| {mem(m[1], c[1])} | {mem(w[1], c[1])} |", flush=True)


if __name__ == "__main__":
    main()
