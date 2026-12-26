"""Embed the reviewed sources without maintaining another catalogue."""
import json
import sys
from pathlib import Path
from hashlib import sha256

root = Path(__file__).resolve().parents[1]
sys.path.insert(0, str(root / "scripts"))
import product_catalog as pc

data = dict(zip("sources refs goals needs steps constraints targets journey".split(), pc.inputs()))
data["evidence"] = list(pc.lines("evidence.txt"))
data["cases"] = [
    [cell.strip() for cell in row.strip("|").split("|")]
    for row in (root/"docs/phase-0/change-001.md").read_text().splitlines()
    if row.startswith("| AC-")
]
assert len(data["cases"]) == 7
data["version"] = sha256(json.dumps(data, sort_keys=True).encode()).hexdigest()[:12]
(root/"prototype/src/integrated/catalog.json").write_text(json.dumps(data, ensure_ascii=False))
