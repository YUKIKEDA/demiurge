"""Build the offline UX review from the same validated catalog as the product definition."""
import json
import sys
from pathlib import Path

here = Path(__file__).resolve().parent
sys.path.insert(0, str(here.parents[1] / "scripts"))
from product_catalog import inputs, lines

sources, _, goals, requests, steps, constraints, *_ = inputs()
needs = []
for key, (goal, who, want, win, measure, name, start, req, _) in requests.items():
    flow = [
        dict(id="SP-" + sid, q=" ".join("Q" + i for i in qs.split()),
             act=act, spec=spec, test=test)
        for sid, (parent, qs, act, spec, test) in steps.items() if parent == key
    ]
    links = {f"Q{i}": cid for cid, (_, qs, ids, _) in constraints.items()
             if key in ids.split() for i in qs.split()}
    needs.append(dict(id=key, g=goal, who=who, want=want, win=win, measure=measure,
                      name=name, start=start, req=req, flow=flow, links=links))

catalog = [goals, needs, list(lines("evidence.txt")), sources, constraints]
data = json.dumps(catalog, ensure_ascii=False).replace("</", "<\\/")
html = (here / "template.html").read_text().replace("INLINE_CSS", (here / "design.css").read_text())
(here / "Demiurge-22C.html").write_text(html.replace("CATALOG_DATA", data))
