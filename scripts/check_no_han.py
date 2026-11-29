#!/usr/bin/env python3
import pathlib, re, sys
han = re.compile("[%s-%s]" % (chr(0x4E00), chr(0x9FFF)))
# AI agent scaffolding is intentionally Chinese (CLAUDE/AGENTS/skills).
SKIP_PARTS = {".claude", ".agents", ".cursor", ".git", "examples"}
SKIP_NAMES = {"CLAUDE.md", "AGENTS.md"}
bad = []
for p in pathlib.Path(".").rglob("*"):
    if p.is_dir() or any(part in SKIP_PARTS for part in p.parts):
        continue
    if p.name in SKIP_NAMES:
        continue
    if p.suffix not in {".go", ".md", ".yml", ".yaml"}:
        continue
    try:
        text = p.read_text(encoding="utf-8")
    except Exception:
        continue
    if han.search(text):
        bad.append(str(p))
if bad:
    print("Han characters in:", *bad, sep="\n  ", file=sys.stderr)
    sys.exit(1)
