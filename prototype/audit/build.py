from collections import Counter
import csv
from html import escape as h
from pathlib import Path
import re

here = Path(__file__).resolve().parent
repo = here.parents[1]
texts = {}
section = ''
for line in (repo/'docs/phase-0/decisions.md').read_text().splitlines():
    if line.startswith('### Round'):
        section = line[4:]
    if re.match(r'^\| Q\d+ ', line):
        ident, title, why = map(str.strip, line.split('|')[1:4])
        texts[int(ident[1:])] = (section, title, why, 'docs/phase-0/decisions.md')
assert list(texts)==list(range(1,148))
for line in (repo/'prototype/README.md').read_text().splitlines():
    if re.match(r'^\| Q(14[89]|15[0-5]) ', line):
        ident, title = map(str.strip,line.split('|')[1:3])
        texts[int(ident[1:])] = ('Round 12　製品と壁打ち',title,'方針と理由は左記の要約を参照','prototype/README.md 第12ラウンド')
late=[
('何も頭に入らない理由を聞く','利用者の自由回答'),
('開きたくなる瞬間を聞く','利用者の自由回答'),
('最初にツリー、全体マップ、概要を見せる','全体像から詳細まで連続してたどる'),
('目的・機能・フロー・仕様・条件・実装・検証を結ぶ','利用者向けに階層表示し、多対多の関係を保持する'),
('各階層から実現状況を把握する','条件の合格と目的達成を分ける'),
('ユーザーフローを独立して扱う','操作・応答・例外と検証結果の関係を調べる'),
('同じ情報を目的・機能・利用者・フロー・実装・検証から探索する','複製せずに見方を変える'),
('構造・範囲・状態・経路を使って検索する','名前が分からなくても到達する'),
('選択中の対象を文脈としてAIに相談する','対象を毎回説明し直す負担を減らす'),
('画面を再構成し、全体把握・詳細・検証・逆引き・相談に集中する','会話をしなくても製品が理解できることを試す')]
for i,(title,why) in enumerate(late,156):
    texts[i]=('自由回答' if i<158 else 'Round 13　構造と探索', title,why,'会話 Q156・157' if i<158 else '会話＋prototype/README.md 第13ラウンド')
status={'A':'操作可','P':'一部','M':'未搭載','X':'矛盾','V':'未検証','B':'方針・工程','N':'自由回答'}
basis={
'T':'Trace index.html + trace.js 全体（画面・操作の有無）',
'D':'Trace trace.js 1–192（生成データと状態）',
'G':'Trace trace.js 193–691, 816–末尾（表・図・探索）',
'E':'Trace trace.js 735–794（編集・取り消し）＋ observed.txt',
'X':'Trace trace.js 192, 251–364, 696–734 ＋ observed.txt S-011',
'H':'Trace trace.js 507–546, 696–734（詳細と根拠）',
'L':'Trace build.py, trace.js 795–815 ＋ observed.txt',
'R':'docs/phase-0/roadmap.md, architecture.md, legacy.md ＋ prototype/README.md',
'F':'docs/phase-0/acceptance.md ＋ Trace index.html, trace.js',
'C':'docs/phase-0/change-001.md ＋ Trace trace.js 95–170'}
old={'':'','W':'1・1.1　App / Workspace（ux.spec.ts）','S':'1.1　Studio（studio.spec.ts）','V':'1・1.1　Evidence / model の比較例','A':'1.2　Atlas（atlas.spec.ts）'}
records=[]
for line in (here/'review.txt').read_text().splitlines():
    i,code,src,body=line.split(' ',3)
    i=int(i)
    assert i==len(records)+1 and (code=='N')==(i in (156,157))
    obs,_,prev=body.partition('|')
    group,title,why,doc=texts[i]
    records.append([f'Q{i}',group,title,why,status[code],obs,old[prev],doc,basis[src]])
assert len(records)==len(texts)==165
header=['番号','領域','合意・問い','背景・補足','比較版の判定','確認できたことと不足','旧試作の関連箇所（部分的・模擬を含む）','合意の出所','照合箇所']
with (here/'Demiurge-Audit.csv').open('w',encoding='utf-8-sig',newline='') as f:
    w=csv.writer(f)
    w.writerow(header)
    w.writerows(records)

def counts(rows):
    c=Counter(row[4] for row in rows)
    return [c[v] for v in list(status.values())[:-1]]
def table(lines):
    return '<table><thead><tr>'+''.join(f'<th>{h(str(c))}</th>' for c in lines[0])+'</tr></thead><tbody>'+''.join('<tr>'+''.join(f'<td>{h(str(c))}</td>' for c in row)+'</tr>' for row in lines[1:])+'</tbody></table>'
groups=list(dict.fromkeys(r[1] for r in records if r[4]!='自由回答'))
rollup=[['領域','項目数',*list(status.values())[:-1]]]
for g in groups:
    group=[r for r in records if r[1]==g]
    rollup.append([g,len(group),*counts(group)])
rollup.append(['合意の合計',163,*counts(records)])
assert sum(counts(records))==163
print(rollup[-1])
html=['''<!doctype html><html lang="ja"><meta charset="utf-8"><meta name="viewport" content="width=device-width,initial-scale=1"><title>Demiurge｜合意と配布版の照合</title>
<style>
*{box-sizing:border-box}body{margin:0;background:white;color:#172b3b;font:15px/1.75 system-ui,"Yu Gothic",sans-serif}main{max-width:1150px;margin:auto;padding:24px}header{background:#152d40;color:white;padding:12px 4vw;display:flex;flex-wrap:wrap;gap:20px}a{color:inherit}h1{font-size:26px}h2{font-size:20px;margin:36px 0 10px;border-top:2px solid #26495d;padding-top:14px}p{margin:10px 0}strong,b{color:#065d54}li{margin:6px 0}table{width:100%;border-collapse:collapse;font-size:14px;line-height:1.6;margin:14px 0}th,td{border:1px solid #d6dfe4;text-align:left;vertical-align:top;padding:8px}th{background:#203f52;color:white}td:first-child{font-weight:600;min-width:100px}tr:nth-child(even){background:#f6f8fa}#stats td:not(:first-child){text-align:right}#stats tr:last-child,.summary{background:#e4f4ef;font-weight:600}.summary{padding:12px}section{padding:12px 3vw}section table{min-width:950px}section td:first-child{min-width:74px}small{display:block;font-size:12px;color:#506578;margin-top:6px}label{font-size:13px}input,select,button{padding:9px;border:1px solid #98acb9;background:white;color:#16354a;border-radius:3px;font-size:14px;max-width:100%}button{cursor:pointer}form{display:flex;flex-wrap:wrap;align-items:center;gap:10px;background:#edf3f6;padding:10px;position:sticky;top:0;z-index:1}code{overflow-wrap:anywhere}.scroll,#stats{overflow:auto}.矛盾{color:#ac2222}.一部{color:#9c5700}.操作可{color:#00665f}.未搭載{color:#303e54}summary{cursor:pointer}pre{white-space:pre-wrap;overflow-wrap:anywhere}p{overflow-wrap:anywhere}
@media(max-width:700px){main{padding:10px}form{position:static}h1{font-size:20px}h2{font-size:17px}table{font-size:12px}}
@media print{header,form{display:none}section table{min-width:0;font-size:10px}tr{break-inside:avoid}}
</style>
<header>DEMIURGE　/　TRACE　<a href="#stats">領域別集計</a><a href="#ux">6操作</a><a href="#fr">FR-01〜08</a><a href="#cases">CHANGE-001</a><a href="#all">全165問を検索</a></header><main>''']
lines=(here/'summary.md').read_text().splitlines()
i=0
while i<len(lines):
    s=lines[i]; i+=1
    if not s:continue
    if s.startswith('# '):html.append('<h1>'+h(s[2:])+'</h1>')
    elif s.startswith('## '):
        n=int(s[3])
        anchor={3:'ux',5:'fr',6:'cases'}.get(n,str(n))
        html.append(f'<h2 id="{anchor}">'+h(s[3:])+'</h2>')
    elif s.startswith('|'):
        rows=[s];i+=1
        while i<len(lines) and lines[i].startswith('|'):
            rows.append(lines[i]);i+=1
        html.append('<div class="scroll">'+table([[v.strip() for v in row.strip('|').split('|')] for row in rows])+'</div>')
    else:
        html.append('<p>'+re.sub(r'\*\*(.*?)\*\*',r'<strong>\1</strong>',h(s))+'</p>')
        if s.startswith('Phase 1 の目的'):
            html.append('<div class="summary">合意163項目　'+'　'.join(f'{v} {n}' for v,n in zip(list(status.values()),counts(records)))+'　／　自由回答2問は集計外</div>')
            html.append('<p>操作可は当該の操作ができること。一部は表示例や限定操作のみ。未搭載は今回の配布版に経路なし。矛盾3項目は同じ不具合に関する指摘。未検証は効果や性能の証拠不足。方針・工程は画面だけでは合否を付けない。開発進捗率ではない。</p><div id="stats">'+table(rollup)+'</div>')
html.append('<details><summary>追加観察ログを開く</summary><pre>'+h((here/'observed.txt').read_text())+'</pre></details></main>')
html.append('''<section id="all"><h2>全165問の対応表</h2><p>Q番号は完全一致。複数語は空白区切り。Traceの参照先は prototype/trace、旧版の部品は prototype/src、観察記録は prototype/audit。旧版欄の空白は対応例を挙げていないことを表す。</p><form><input type="search" placeholder="Q番号・語句・根拠" aria-label="検索"><select aria-label="判定"><option value="">全判定</option>''')
for label in status.values():html.append(f'<option>{label}</option>')
html.append('</select><select aria-label="領域"><option value="">全領域</option>')
for g in groups+['自由回答']:html.append(f'<option>{g}</option>')
html.append('''</select><button type="reset">解除</button><output>165 件</output><a href="#">先頭へ</a></form><div class="scroll"><table><thead><tr><th>番号</th><th style="width:30%">合意と背景</th><th>判定</th><th style="width:34%">比較版での観察・不足</th><th>根拠・関連する旧試作</th></tr></thead><tbody>''')
for row in records:
    q,g,t,w,st,n,prev,doc,src=map(h,row)
    prev='過去　'+prev if prev else ''
    html.append(f'<tr id="{q}" data-group="{g}" data-status="{st}"><td>{q}</td><td>{t}<small>{w}</small><small>{g} ／ {doc}</small></td><td><b class="{st}">{st}</b></td><td>{n}</td><td>{src}<small>{prev}</small></td></tr>')
html.append('''</tbody></table></div></section>
<script>
const f=document.querySelector("form"),[query,state,group]=f.elements,rows=[...document.querySelectorAll("#all tbody tr")];
function draw(){
const words=query.value.trim().toLowerCase().split(/\\s+/);
let n=0;
for(const row of rows){
row.hidden=!!((state.value&&row.dataset.status!==state.value)||(group.value&&row.dataset.group!==group.value)||!words.every(w=>/^q\\d+$/.test(w)?row.id.toLowerCase()===w:row.textContent.toLowerCase().includes(w)));
if(!row.hidden)n++
}
document.querySelector('output').textContent=n+' 件'
}
f.oninput=draw;f.onreset=()=>setTimeout(draw);f.onsubmit=e=>e.preventDefault()
</script></html>''')
(here/'Demiurge-Audit.html').write_text('\n'.join(html))
