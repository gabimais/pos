#!/usr/bin/env python3
"""Gera índices de conteúdo para documentos Markdown."""

import argparse
import re
import sys
from pathlib import Path

START = "<!-- TOC -->"
END = "<!-- /TOC -->"
HEADING = re.compile(r"^(#{1,6})\s+(.+?)\s*$")
FENCE = re.compile(r"^\s*(`{3,}|~{3,})")


def anchor(text):
    text = re.sub(r"<[^>]+>", "", text).strip().lower()
    text = re.sub(r"[^\w\- ]", "", text, flags=re.UNICODE)
    text = re.sub(r"\s+", "-", text)
    text = re.sub(r"-+", "-", text)
    return text


def extract(path):
    headings = []
    in_fence = False
    in_toc = False
    counts = {}
    for line in path.read_text(encoding="utf-8").splitlines():
        if line.strip() == START:
            in_toc = True
            continue
        if line.strip() == END:
            in_toc = False
            continue
        if FENCE.match(line):
            in_fence = not in_fence
            continue
        if in_fence or in_toc:
            continue
        match = HEADING.match(line)
        if not match:
            continue
        level = len(match.group(1))
        if level == 1:
            continue
        title = match.group(2).strip()
        base = anchor(title)
        count = counts.get(base, 0)
        counts[base] = count + 1
        final_anchor = base if count == 0 else f"{base}-{count}"
        headings.append((level, title, final_anchor))
    return headings


def render(headings):
    if not headings:
        return ""
    return "\n".join("  " * (level - 2) + f"- [{title}](#{slug})" for level, title, slug in headings)


def update(path):
    text = path.read_text(encoding="utf-8")
    if text.count(START) != text.count(END):
        raise ValueError("marcadores TOC incompletos")
    if START not in text:
        return False
    before, rest = text.split(START, 1)
    _, after = rest.split(END, 1)
    generated = render(extract(path))
    new = before + START + "\n" + (generated + "\n" if generated else "") + END + after
    if new == text:
        return False
    path.write_text(new, encoding="utf-8")
    return True


def main():
    parser = argparse.ArgumentParser()
    parser.add_argument("--check", action="store_true")
    args = parser.parse_args()
    changed = []
    malformed = []
    for path in sorted(Path(".").rglob("*.md")):
        if any(part in {".git", "node_modules"} for part in path.parts):
            continue
        text = path.read_text(encoding="utf-8")
        if START not in text:
            continue
        try:
            if update(path):
                changed.append(str(path))
        except ValueError as error:
            malformed.append(f"{path}: {error}")
    if malformed:
        print("\n".join(malformed), file=sys.stderr)
        return 1
    if args.check and changed:
        print("TOCs desatualizados:", file=sys.stderr)
        print("\n".join(changed), file=sys.stderr)
        return 1
    for path in changed:
        print(path)
    return 0


if __name__ == "__main__":
    raise SystemExit(main())
