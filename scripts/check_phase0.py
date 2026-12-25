"""Check Phase 0 traceability and local Markdown references with the standard library."""

import re
from pathlib import Path

ROOT = Path(__file__).resolve().parents[1]
DOCS = ROOT / "docs" / "phase-0"
ROUND_ENDS = (7, 16, 29, 41, 55, 71, 87, 102, 117, 135, 147)
errors = []


def read(path):
  return path.read_text(encoding="utf-8")


ledger = read(DOCS / "decisions.md")
sections = re.split(r"^## DEC-(\d+)$", ledger, flags=re.M)
if len(sections) != 1 + 2 * len(ROUND_ENDS):
  errors.append("Expected 11 decision sections")
start = 1
for number, end in enumerate(ROUND_ENDS, 1):
  label = f"{number:02d}"
  if sections[2 * number - 1:2 * number] != [label]:
    errors.append(f"Missing or misplaced DEC-{label}")
    break
  rows = re.findall(r"^\| Q(\d+) \| ([^|\n]+) \| ([^|\n]+) \|$",
                    sections[2 * number], flags=re.M)
  if [int(q) for q, _, _ in rows] != list(range(start, end + 1)):
    errors.append(f"DEC-{label}: expected Q{start} to Q{end} once each in order")
  start = end + 1

legacy = re.findall(r"^\| \[(SPEC-\d+)\]", read(DOCS / "legacy.md"), flags=re.M)
expected = [f"SPEC-{n:03d}" for n in range(1, 24)]
if sorted(legacy) != expected:
  errors.append("Expected one assessment for each original SPEC-001 to SPEC-023")

for path in sorted(DOCS.glob("*.md")) + [ROOT / "AGENTS.md", ROOT / "README.md"]:
  for line_number, line in enumerate(read(path).splitlines(), 1):
    if path == ROOT / "README.md" and "docs/phase-0/" not in line:
      continue
    for link in re.findall(r"\]\(([^)]+)\)", line):
      if "://" in link:
        continue
      name, _, anchor = link.partition("#")
      target = path.parent / name if name else path
      valid = target.exists()
      if valid and anchor:
        if re.fullmatch(r"L\d+", anchor):
          valid = 1 <= int(anchor[1:]) <= len(read(target).splitlines())
        else:
          valid = f"## {anchor.upper()}" in read(target).splitlines()
      if not valid:
        errors.append(f"{path.relative_to(ROOT)}:{line_number}: {link}")

if errors:
  raise SystemExit("\n".join(errors))
print("Phase 0 OK: 11 rounds, 147 decisions, 23 legacy SPEC entries, local links")
