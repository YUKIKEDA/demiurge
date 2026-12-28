"""Pack the exploration mock without external runtime dependencies."""
from pathlib import Path
import json
import re
import subprocess

here = Path(__file__).resolve().parent
docs = here.parents[1] / "docs/phase-0"
decisions = re.findall(r'^\| (Q\d+) \| (.*?) \| (.*?) \|', (docs/'decisions.md').read_text(),re.M)
features = []
for line in (docs/'acceptance.md').read_text().splitlines():
    if line.startswith('| FR-'):
        key, title, criteria, refs = map(str.strip,line.split('|')[1:5])
        features.append([key,title,criteria,re.findall(r'\[(.*?)\]',refs)])
assert len(features)==8 and len(decisions)==147
version = subprocess.check_output(['git','rev-parse','--short','HEAD:docs/phase-0'],cwd=here,text=True).strip()
data=json.dumps(dict(features=features,decisions=decisions,version=version),ensure_ascii=False).replace('<',r'\u003c')
html=(here/'index.html').read_text().replace('/*CSS*/',(here/'style.css').read_text()).replace('/*DATA*/',data).replace('/*JS*/',(here/'trace.js').read_text())
out = here.parent/'dist'/'Demiurge-Trace.html'
out.parent.mkdir(exist_ok=True)
out.write_text(html)
print(out)
