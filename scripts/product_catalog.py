"""Validate and render the Demiurge product definition. Standard library only."""
import argparse
import csv
import html
import io
import re
from collections import defaultdict
from pathlib import Path

ROOT = Path(__file__).resolve().parents[1]
BASE = ROOT / "docs/product"
P0 = ROOT / "docs/phase-0"


def read(path):
    return path.read_text(encoding="utf-8")


def lines(name):
    for line in read(BASE / name).splitlines():
        if line and not line.startswith("#"):
            yield line.split("|")


def put(mapping, key, value):
    if key in mapping:
        raise ValueError(f"Duplicate {key}")
    mapping[key] = value


def resolve(items, mapping):
    ids = items.split()
    if not ids or len(set(ids)) != len(ids):
        raise ValueError(f"Empty or duplicate references: {items}")
    for key in ids:
        if key not in mapping:
            raise ValueError(f"Missing reference {key}")
    return ids


def inputs():
    sources = {}
    for file, lo, hi in [(P0/"decisions.md", 1, 147),
                         (ROOT/"prototype/README.md", 148, 155),
                         (BASE/"feedback.md", 156, 10**6)]:
        for line in read(file).splitlines():
            if not re.match(r"^\| Q\d+ \|", line):
                continue
            q, text, *rest = [x.strip() for x in line.split("|")[1:-1]]
            if lo <= int(q[1:]) <= hi:
                put(sources, q[1:], (text, " ".join(rest), str(file.relative_to(ROOT))))
    if set(sources) != set(map(str, range(1, 166))):
        raise ValueError("Q1–165 incomplete")
    refs = {"UX":"Phase 1 の操作試験", "NFR-01":"性能目標候補と試験条件"}
    for file in ("acceptance.md", "operations.md"):
        for line in read(P0/file).splitlines():
            if re.match(r"^\| (?:N?FR)-\d+", line):
                key, title, *_ = [x.strip() for x in line.split("|")[1:]]
                put(refs, key, title)
    goals, needs, steps, constraints = {}, {}, {}, {}
    targets = defaultdict(list)
    for fields in lines("catalog.txt"):
        if not all(s.strip() for s in fields):
            raise ValueError(f"Empty field {fields}")
        key, *values = fields
        if re.fullmatch(r"G\d+", key):
            title, question = values
            put(goals, key, (title, question))
        elif re.fullmatch(r"N\d\d", key):
            g, actor, need, ok, how, feature, start, req, basis = values
            resolve(g, goals)
            resolve(basis, refs)
            current = key
            put(needs, key, values)
        elif re.fullmatch(r"C\d\d", key):
            kind, qs, linked, body = values
            resolve(linked, needs)
            put(constraints, key, values)
            for q in resolve(qs, sources):
                targets[q].append(key)
        elif re.fullmatch("[a-z]", key):
            qs, action, response, test = values
            sid = current[1:] + key
            put(steps, sid, (current, qs, action, response, test))
            for q in resolve(qs, sources):
                if q in ("156","157"):
                    raise ValueError("Feedback used as agreement")
                targets[q].append(sid)
        else:
            raise ValueError(key)
    if set(sources) != set(targets):
        raise ValueError(f"Unmapped Qs {set(sources)-set(targets)}")
    if set(goals) != {v[0] for v in needs.values()}:
        raise ValueError("Goal without a need")
    if set(refs) != {ref for v in needs.values() for ref in v[-1].split()}:
        raise ValueError("Unmapped FR or NFR")
    for n in needs:
        if any(n[1:]+k not in steps for k in "ab"):
            raise ValueError(f"Missing flow {n}")
    journey = list(lines("journey.txt"))
    for title, ids, story, out, exception in journey:
        resolve(ids, steps)
        if not all([story, out, exception]):
            raise ValueError(title)
    resolve("19c",steps)
    for key, target, kind, version, location, result, basis in lines("evidence.txt"):
        if not all([key,kind,version,location,result,basis]):
            raise ValueError(f"Incomplete observation {key}")
        if target.startswith("AC-"):
            resolve(target[3:],steps)
        else:
            resolve(target,needs)
    return sources, refs, goals, needs, steps, constraints, targets, journey


def render():
    sources, refs, goals, needs, steps, constraints, targets, journey = inputs()
    evidence = {}
    for key, target, kind, version, location, result, basis in lines("evidence.txt"):
        put(evidence,key,(target,kind,version,location,result,basis))
    def observations(target):
        return " ／ ".join(f"{key} {v[1]}" for key,v in evidence.items() if v[0]==target)
    table = io.StringIO()
    csvout = csv.writer(table)
    csvout.writerow(["ゴールID","製品ゴール","要望ID","利用者","要望","何をもって達成か（案）","成果の観察方法","成果","機能ID","機能","フローID","開始条件","要件ID","要件案","既存基準","手順","操作・事象","仕様ID","応答仕様案","条件ID","検証案","仕様の証拠","出所","横断判断"])
    md = ["# Demiurge 製品定義　レビュー案 v0.1",
          "人間の意図を、検証可能なソフトウェアとして実現する。",
          "判断の要旨と出所は末尾の逆引きに収録。要望の分け方・達成条件・フロー・要件の詳細化・仕様・検証方法は回答から導いた案。実装の達成や利用者の成功を認定する資料ではない。既存のFR、NFR、CHANGE-001の条件を維持する。",
          f"製品ゴール {len(goals)} ／ 要望 {len(needs)} ／ ユーザーフロー {len(needs)} ／ 応答仕様と受入条件 各{len(steps)} ／ 横断判断 {len(constraints)}。全要望の成果は未評価。AC-19cのみ比較版で反例を観測。その他の条件はこの台帳では適合未判定。",
          "## 要望一覧"]
    def grid(head, records):
        rows = [head, ['---']*len(head), *records]
        md.append("\n".join("| "+" | ".join(str(x).replace("|","｜") for x in row)+" |" for row in rows))
    for g,(title,check) in goals.items():
        md.append(f"### {g}　{title}")
        md.append(check)
        grid(["要望","誰が","何をしたいか","何が達成されたらよいか"],[(n,v[1],v[2],v[3]) for n,v in needs.items() if v[0]==g])
    md.extend(["## CHANGE-001　担当者が交代しても、検証漏れを発見できるまで",
               "依頼者が「検証済みを信用できない」と相談し、次の担当が過去の会話を受け取らずに作業を再開する。最後に別の利用者が自力で未確認箇所を発見し、次に必要な試験を決められるかを観察する。以下は計画。E01は別の試作で得た反例。"])
    grid(["区間","手順","場面と判断","次へ渡すもの","例外・保留"],journey)
    md.append("## 要望別の成功ストーリーと仕様")
    for n,(g,actor,need,ok,how,feature,start,req,basis) in needs.items():
        num = n[1:]
        cs = [c for c,v in constraints.items() if n in v[2].split()]
        md.extend([f"### {n}　{need}", f"{g}　{goals[g][0]} ／ F-{num}　{feature} ／ {basis}",
                   f"UF-{num}　利用者　{actor} ／ 開始場面　{start}。",
                   f"達成条件　{ok}。", f"成果の確認　{how}。",f"REQ-{num}　{req}。"])
        block = []
        for sid,(parent,qs,action,response,test) in steps.items():
            if parent != n:
                continue
            src = ' '.join('Q'+q for q in qs.split())
            obs = observations('AC-'+sid) or '未判定'
            block.append([sid,action,'SP-'+sid+'　'+response,'AC-'+sid+'　'+test,src])
            csvout.writerow([g, goals[g][0],n,actor,need,ok,how,'未評価','F-'+num,feature,'UF-'+num,start,'REQ-'+num,req,basis,sid,action,'SP-'+sid,response,'AC-'+sid,test,obs,src,' '.join(cs)])
        grid(["手順","操作・事象","応答仕様","受入条件と検証方法","判断"],block)
        if cs:
            md.append("横断判断　"+" ".join(cs))
        for key,(target,kind,version,location,result,proof) in evidence.items():
            if target==n or target.startswith("AC-"+num):
                md.append(f"{key}　{target} ／ {kind} ／ {version}　{result}")
    md.append("## 横断判断と本人の観察")
    grid(["ID","区分","適用先","判断・留意点","出所"],[(k,v[0],v[2],v[3]," ".join("Q"+q for q in v[1].split())) for k,v in constraints.items()])
    md.append("## 既存基準からの逆引き")
    grid(["ID","基準の要旨","関連要望"],[(r,refs[r]," ".join(n for n,v in needs.items() if r in v[-1].split())) for r in sorted(refs)])
    md.append("## 質問番号からの逆引き")
    md.append("Q1〜147はdocs/phase-0/decisions.md、Q148〜155はprototype/README.md、Q156〜165はdocs/product/feedback.md。Q156・157は自由回答。対象がCで始まる場合は横断判断で適用要望を確認する。対応先は判断を反映する場所で、実装済みの印ではない。")
    grid(["番号","判断・観察","背景","関連要望","手順・横断判断"],[(f'Q{q}',t,w or '左記に含む'," ".join(sorted({n for k in targets[q] for n in (constraints[k][2].split() if k in constraints else [steps[k][0]])}))," ".join(targets[q])) for q,(t,w,doc) in sources.items()])
    md.append("## 観察記録と検査箇所")
    md.append("試作についての観察と旧版の実装は、次期版の証明には使わない。個々の条件に証拠がなければ未判定。")
    grid(["記録","対象","種別","版","検査箇所","観測","根拠"],[(key,*v) for key,v in evidence.items()])
    md.append("## CHANGE-001　既存の判定例")
    md.append("出所　docs/phase-0/change-001.md。Aは5回目の失敗でロック、Bは10分後に解除。以下のAC-01〜07はこの課題内の識別子で、製品定義のAC-19a等から参照する。各例は独立し、実測結果ではない。")
    grid(["条件","与える事実","期待する観測"],[[c.strip() for c in line.strip("|").split("|")] for line in read(P0/"change-001.md").splitlines() if line.startswith("| AC-")])
    return "\n\n".join(md)+"\n", table.getvalue()


def page(md):
    h = html.escape
    parts = ['''<!doctype html><html lang="ja"><meta charset="utf-8"><meta name="viewport" content="width=device-width,initial-scale=1"><title>Demiurge　要望から検証まで</title>
<style>
*{box-sizing:border-box}body{margin:0;color:#182b40;font:15px/1.7 system-ui,"Yu Gothic",sans-serif}header,nav{display:flex;align-items:center;gap:14px;flex-wrap:wrap}header{background:#12273c;color:white;padding:12px 4%;font-weight:bold}header b{color:#77e3c7}nav{position:sticky;top:0;background:#f3f6f8;border-bottom:1px solid #b6c6d2;padding:8px 4%;z-index:5;font-size:14px}nav a{white-space:nowrap}a{color:#005e76;text-decoration:underline;text-underline-offset:3px}input,button,select{border:1px solid #9aafba;padding:6px;background:white;max-width:100%;font:inherit;color:inherit}button,select{cursor:pointer}main{max-width:1340px;margin:auto;padding:12px 4% 70px}h1{font-size:26px}h2{font-size:21px;margin:34px 0 10px;padding:12px 0 0;border-top:3px solid #1b5164}h3{font-size:18px;color:#005b50;background:#eff6f5;padding:8px 13px;margin:26px 0 7px}p{margin:7px 0}div{overflow:auto}table{border-collapse:collapse;width:100%;margin:10px 0;font-size:14px}td,th{padding:8px;border:1px solid #ced9df;vertical-align:top;text-align:left;min-width:85px}th{background:#20384e;color:white}tr:nth-child(even){background:#f5f8fa}td:first-child{font-weight:650}td a{white-space:nowrap}h2,h3,tr{scroll-margin-top:105px}:target{background:#fff0ba!important}mark{background:#ffe490}#matches{position:absolute;top:100%;left:4%;width:min(92%,800px);max-height:55vh;box-shadow:0 5px 18px #0002}#matches a{display:block;background:white;border:1px solid #dee6ee;padding:8px;text-decoration:none}#matches a:hover{background:#e7f2f4}#matches:empty{display:none}
@media(max-width:800px){nav{position:relative;gap:8px}main{padding:8px 14px}table{font-size:13px}td,th{min-width:100px}td:first-child{min-width:68px}h2{font-size:18px}h1{font-size:22px}h2,h3,tr{scroll-margin-top:5px}}
@media print{nav{display:none}div{overflow:visible}td,th{font-size:10px;min-width:0}tr,h3{break-inside:avoid}h3{break-after:avoid}}
</style><header><b>Demiurge</b>　製品定義　/　レビュー案 v0.1</header>
<nav><a href="#s1">要望一覧</a><a href="#s2">通し試験</a><a href="#s3">フロー・仕様</a><a href="#s4">横断判断</a><a href="#s5">基準</a><a href="#s6">Q逆引き</a><a href="#s7">観察</a><input type="search" aria-label="台帳を検索" placeholder="Q43、N19、用語で検索"><button>移動</button><div id="matches"></div></nav><main>''']
    section=0
    for block in md.strip().split("\n\n"):
        if block.startswith("### "):
            ident=block[4:].split()[0]
            parts.append(f'<h3 id="{ident}">{h(block[4:])}</h3>')
        elif block.startswith("## "):
            section+=1
            parts.append(f'<h2 id="s{section}">{h(block[3:])}</h2>')
        elif block.startswith("# "):
            parts.append('<h1>'+h(block[2:])+'</h1>')
        elif block.startswith("|"):
            parts.append('<div><table>')
            for i,line in enumerate(block.splitlines()):
                if i==1:
                    continue
                cells=[h(c.strip()) for c in line.strip('|').split('|')]
                tag='td' if i else 'th'
                attr=f' id="{cells[0]}"' if i and section>=3 else ''
                for j,c in enumerate(cells):
                    if not i:
                        break
                    if (section,j) in [(1,0),(2,1),(3,4),(4,2),(4,4),(5,2),(6,3),(6,4)]:
                        cells[j]=' '.join(f'<a href="#{v}">{v}</a>' for v in c.split())
                parts.append(f'<tr{attr}>'+''.join(f'<{tag}>{v}</{tag}>' for v in cells)+'</tr>')
            parts.append('</table></div>')
        else:
            text=h(block)
            if block.startswith('横断判断　'):
                text=re.sub(r'C\d\d',lambda m:f'<a href="#{m[0]}">{m[0]}</a>',text)
            if re.match(r'^G\d　',block):
                text=re.sub(r'^(G\d)',r'<a href="#\1">\1</a>',text)
                text=re.sub(r'N?FR-\d+|UX',lambda m:f'<a href="#{m[0]}">{m[0]}</a>',text)
            if re.match(r'^E\d\d　',block):
                text=re.sub(r'^(E\d\d)',r'<a href="#\1">\1</a>',text)
            parts.append('<p>'+text+'</p>')
    parts.append('''</main><script>
const field=document.querySelector("input"), list=document.querySelector("#matches");
const items=[...document.querySelectorAll('main [id]')];
function find(){
 const word=field.value.trim().toLowerCase();
 list.replaceChildren();
 if(!word)return;
 const short=word.replace(/^(ac|sp)-/,'').replace(/^(req|uf|f)-/,'n');
 const exact=items.find(e=>e.id.toLowerCase()===word)||items.find(e=>e.id.toLowerCase()===short);
 const results=exact?[exact]:items.filter(e=>e.innerText.toLowerCase().includes(word));
 for(const e of results){
 const a=document.createElement("a");a.href='#'+e.id;a.textContent=e.innerText.replace(/\\s+/g,' ').slice(0,100);list.append(a)
 }
 if(!results.length)list.textContent="該当なし"
}
function openFirst(){list.querySelector('a')?.click()}
field.oninput=find;field.onfocus=find;
field.onkeydown=e=>{if(e.key==='Enter')openFirst();if(e.key==='Escape')list.replaceChildren()};
list.onclick=()=>list.replaceChildren();
document.querySelector('button').onclick=()=>{find();openFirst()};
document.addEventListener('click',e=>{if(e.target!==field)list.replaceChildren()})
</script></html>''')
    return '\n'.join(parts)


def main():
    parser = argparse.ArgumentParser()
    parser.add_argument('--export', type=Path)
    parser.add_argument('--write', action='store_true', help='Refresh the derived Markdown in docs/product')
    args = parser.parse_args()
    md, sheet = render()
    sources, refs, goals, needs, steps, constraints, targets, journey = inputs()
    print(f'{len(sources)} Qs, {len(goals)} goals, {len(needs)} needs, {len(steps)} steps, {len(constraints)} constraints, {len(journey)} stages')
    target = BASE / "definition.md"
    if args.write:
        target.write_text(md, encoding="utf-8")
    elif not target.exists() or read(target) != md:
        raise SystemExit("Stale definition.md. Review the sources, then run with --write.")
    if args.export:
        args.export.mkdir(exist_ok=True, parents=True)
        for ext, body in [('md', md), ('csv', '\ufeff'+sheet), ('html',page(md))]:
            (args.export / ('Demiurge-Requirements.'+ext)).write_bytes(body.encode('utf-8'))


if __name__ == '__main__':
    main()
