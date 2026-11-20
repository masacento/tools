#!/usr/bin/env python3
import argparse
import re
from pathlib import Path


TIME_RE = re.compile(r"^(?:(\d+):)?(\d{1,2}):(\d{2})(?:\.(\d{1,3}))?$")


def parse_time(value: str) -> float:
    value = value.strip()
    m = TIME_RE.match(value)
    if not m:
        raise ValueError(f"Invalid time format: {value}")
    hours = int(m.group(1) or 0)
    minutes = int(m.group(2))
    seconds = int(m.group(3))
    ms = m.group(4) or "0"
    ms = int(ms.ljust(3, "0")[:3])
    return hours * 3600 + minutes * 60 + seconds + ms / 1000.0


def parse_times_arg(value: str) -> list[float]:
    parts = [p for p in re.split(r"[,\s]+", value) if p]
    times = [parse_time(p) for p in parts]
    return sorted(set(times))


def srt_blocks(text: str):
    parts = re.split(r"\n\s*\n", text.strip())
    for part in parts:
        lines = [l.strip("\ufeff") for l in part.splitlines()]
        if len(lines) < 3:
            continue
        time_line = lines[1].strip()
        payload = " ".join(l.strip() for l in lines[2:]).strip()
        m = re.match(
            r"(\d\d):(\d\d):(\d\d),(\d\d\d)\s+-->\s+(\d\d):(\d\d):(\d\d),(\d\d\d)",
            time_line,
        )
        if not m:
            continue

        def to_seconds(h, mn, s, ms):
            return int(h) * 3600 + int(mn) * 60 + int(s) + int(ms) / 1000.0

        start = to_seconds(m.group(1), m.group(2), m.group(3), m.group(4))
        end = to_seconds(m.group(5), m.group(6), m.group(7), m.group(8))
        yield {"start": start, "end": end, "text": payload, "time": time_line}


def label_for(idx: int) -> str:
    label = ""
    n = idx
    while True:
        n, rem = divmod(n, 26)
        label = chr(ord("A") + rem) + label
        if n == 0:
            break
        n -= 1
    return label


def fmt_time(sec: float) -> str:
    h = int(sec // 3600)
    m = int((sec % 3600) // 60)
    s = sec % 60
    return f"{h:02d}:{m:02d}:{s:06.3f}"


def main():
    parser = argparse.ArgumentParser(
        description="Split SRT transcript into timeline segments by custom times."
    )
    parser.add_argument("srt_path", type=Path, help="Path to SRT file")
    parser.add_argument(
        "--times",
        required=True,
        help="Comma or space separated times, e.g. '1:30,2:00,5:00'",
    )
    parser.add_argument(
        "--out-dir",
        default="timeline_segments_custom",
        help="Output directory for segment text files",
    )
    args = parser.parse_args()

    times = parse_times_arg(args.times)
    if not times:
        raise SystemExit("No valid times provided.")

    raw = args.srt_path.read_text(encoding="utf-8")
    blocks = list(srt_blocks(raw))
    if not blocks:
        raise SystemExit("No SRT blocks found.")

    start_time = blocks[0]["start"]
    end_time = blocks[-1]["end"]
    boundaries = [start_time] + [t for t in times if start_time < t < end_time] + [end_time]

    out_dir = Path(args.out_dir)
    out_dir.mkdir(parents=True, exist_ok=True)
    index_path = out_dir / "index.txt"

    with index_path.open("w", encoding="utf-8") as idx:
        for i in range(len(boundaries) - 1):
            seg_start = boundaries[i]
            seg_end = boundaries[i + 1]
            label = label_for(i)
            fname = f"{label}_{fmt_time(seg_start).replace(':','-')}_{fmt_time(seg_end).replace(':','-')}.txt"
            path = out_dir / fname

            with path.open("w", encoding="utf-8") as f:
                f.write(f"[{label}] {fmt_time(seg_start)} --> {fmt_time(seg_end)}\n")
                for blk in blocks:
                    if blk["end"] <= seg_start:
                        continue
                    if blk["start"] >= seg_end:
                        break
                    f.write(blk["text"].strip())
                    f.write("\n")

            idx.write(f"{label}\t{fmt_time(seg_start)}\t{fmt_time(seg_end)}\t{fname}\n")


if __name__ == "__main__":
    main()
