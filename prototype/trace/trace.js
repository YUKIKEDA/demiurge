const $ = (id) => document.getElementById(id);
const esc = (s) =>
  String(s)
    .replaceAll("&", "&amp;")
    .replaceAll("<", "&lt;")
    .replaceAll(">", "&gt;")
    .replaceAll('"', "&quot;");
const num = (i) => String(i).padStart(3, "0");
const subjects = [
  [
    "要件定義",
    "課題,利用者,目的,制約,代替案,未決事項,要件案,評価方法,成功条件,相談履歴",
    "discovery",
  ],
  [
    "変更・承認",
    "変更案,対象版,影響範囲,承認者,却下理由,代替案,仕様差分,競合,委任範囲,判断履歴",
    "review",
  ],
  [
    "作業再開",
    "作業目的,合意事項,仮説,却下案,対象版,引継ぎ先,残作業,権限,前提条件,参照元",
    "resume",
  ],
  [
    "外部連携",
    "作業ID,合意範囲,変更ファイル,コミット,外部AI,実装計画,接続先,操作権限,作業ログ,差分",
    "bridge",
  ],
  [
    "仕様適合",
    "検証記録,期待結果,実行環境,実行手順,失敗理由,検証対象版,適用条件,検証者,試験結果,証跡",
    "verify",
  ],
  [
    "変更影響",
    "再検証範囲,変更理由,過去の結果,差分,確認者,影響候補,リスク,見送り理由,依存関係,影響経路",
    "impact",
  ],
  [
    "成果評価",
    "観察結果,評価指標,未達理由,改善案,受入記録,観察対象,観察日,評価期限,判定理由,次の行動",
    "outcome",
  ],
  [
    "保全・移行",
    "復元履歴,保存対象,出力先,バックアップ,移行結果,参照権限,文書の版,取り込み元,障害記録,復元手順",
    "archive",
  ],
];
const actions = [
  [
    "を版ごとに比較したい",
    "比較",
    "比較元を選択できる",
    "変更点を並べて表示する",
    "比較元がなければ理由を表示する",
    "Compare",
  ],
  [
    "の根拠を確認したい",
    "出所",
    "出所の一覧を表示する",
    "参照先の版を明記する",
    "権限外の内容を伏せる",
    "Source",
  ],
  [
    "の変更を追いたい",
    "履歴",
    "変更者と日時を記録する",
    "変更前の内容を保持する",
    "競合時に上書きを防ぐ",
    "History",
  ],
];
const designNames = [
  "版の比較規則",
  "参照権限の境界",
  "変更履歴の保存規則",
  "版番号の一意性",
  "出所の追跡規則",
  "競合時の再提案",
];
const states = [
  "全状態",
  "失敗",
  "旧版のみ",
  "未実施",
  "合格",
  "実装未接続",
  "設計未接続",
];
const color = ["", "fail", "old", "unknown", "pass", "missing", "missing"];
const specs = [];
const designs = new Map();
subjects.forEach(([area, words, packageName], g) =>
  words.split(",").forEach((word, w) =>
    actions.forEach((a, j) => {
      const rid = g * 30 + w * 3 + j + 1;
      const request = word + a[0];
      const fr = data.features[g][0];
      const did = g * 6 + j + 1 + (w % 2) * 3;
      const design = "D-" + num(did);
      designs.set(design, designNames[(did - 1) % 6] + " / " + area);
      for (let k = 0; k < 3; k++) {
        const n = (rid - 1) * 3 + k + 1;
        const id = "S-" + num(n);
        const status =
          n % 19 === 0
            ? 5
            : n % 17 === 0
              ? 6
              : n % 11 === 0
                ? 1
                : n % 7 === 0
                  ? 2
                  : n % 5 === 0
                    ? 3
                    : 4;
        const test = "T-" + num(n);
        const impl =
          status === 5 ? "" : packageName + "/" + a[5].toLowerCase() + ".go";
        const ac = [
          word + "の対象版が一致する",
          word + "の変更箇所を識別できる",
          "比較不可の理由が残る",
          word + "の出所を漏れなく列挙する",
          "リンク先の版と表示が一致する",
          "非公開データが応答に含まれない",
          "変更者と記録時刻を再取得できる",
          "更新後も直前の内容を取得できる",
          "同時更新の片方を競合として拒否する",
        ][3 * j + k];
        const result = [4, 1, 2].includes(status)
          ? status === 2
            ? "v2"
            : "v3"
          : "—";
        specs.push({
          id,
          n,
          g,
          area,
          fr,
          rid: "R-" + num(rid),
          request,
          subject: word,
          flow: word + "の" + a[1],
          name: word + "｜" + a[k + 2],
          design:
            status === 6
              ? []
              : k === 2 && w % 2
                ? [design, "D-" + num(did - 3)]
                : [design],
          impl,
          ac,
          test,
          result,
          status,
          k,
        });
      }
    }),
  ),
);
const byId = (id) => specs.find((r) => r.id === id);
const edited = new Set(),
  history = [],
  visits = [];
const original = specs.map((r) => r.design.join());
const fields = [
  ["仕様 ID", "id", 9],
  ["要望", "request", 21],
  ["仕様・振る舞い", "name", 24],
  ["設計", "design", 10],
  ["実装", "impl", 14],
  ["試験", "test", 7],
  ["実行版", "result", 6],
  ["検証・不足", "status", 9],
];
let group = -1,
  filter = 0,
  order = "id",
  asc = true,
  selected = specs[0],
  view = [],
  scope = null;
const links = (r, k) => (k === "design" ? r.design : r[k] ? [r[k]] : []);
const match = (r, k, v) => links(r, k).includes(v);
const issue = (r) => (!r.design.length ? 6 : r.status === 6 ? 3 : r.status);
function searchString(r) {
  return [
    r.id,
    r.fr,
    r.rid,
    r.request,
    r.name,
    r.ac,
    r.impl,
    r.test,
    r.area,
    ...r.design,
    ...r.design.map((d) => designs.get(d)),
  ]
    .join(" ")
    .toLowerCase();
}
function pickGroup(i) {
  group = i;
  scope = null;
  render();
}
function pickFilter(i) {
  filter = i;
  render();
}
function reset() {
  group = -1;
  filter = 0;
  scope = null;
  $("search").value = "";
  render();
}
function selectRow(r, reveal = false) {
  if (!r) return;
  selected = r;
  document.querySelector("tr.sel")?.classList.remove("sel");
  const tr = $(r.id);
  tr?.classList.add("sel");
  if (reveal && tr) {
    const body = $("sheet");
    if (
      tr.offsetTop < body.scrollTop + 32 ||
      tr.getBoundingClientRect().bottom > body.getBoundingClientRect().bottom ||
      tr.getBoundingClientRect().top < body.getBoundingClientRect().top + 32
    )
      body.scrollTop +=
        tr.getBoundingClientRect().top -
        body.getBoundingClientRect().top -
        body.clientHeight / 2;
  }
  graph();
}
function sortBy(k) {
  asc = k === order ? !asc : true;
  order = k;
  render();
}
function render() {
  const words = $("search").value.trim().toLowerCase().split(/\s+/);
  const matches = specs.filter(
    (r) =>
      (!scope || match(r, ...scope)) &&
      words.every((w) => !w || searchString(r).includes(w)),
  );
  const pool = matches.filter((r) => group < 0 || r.g === group);
  view = pool.filter((r) => !filter || issue(r) === filter);
  const val = (r) => (order === "status" ? issue(r) : String(r[order]));
  view.sort(
    (a, b) => (val(a) < val(b) ? -1 : val(a) > val(b) ? 1 : 0) * (asc ? 1 : -1),
  );
  if (!view.includes(selected)) selected = view[0];
  $("tree").innerHTML = ["全要件", ...subjects.map((a) => a[0])]
    .map(
      (label, i) =>
        '<button class="' +
        (group === i - 1 ? "on" : "") +
        '" onclick="pickGroup(' +
        (i - 1) +
        ')" title="' +
        esc(data.features[i - 1]?.[1] ?? label) +
        '">' +
        (i ? "<small>FR-" + num(i).slice(-2) + "</small>" : "") +
        label +
        "<em>" +
        matches.filter((r) => !i || r.g === i - 1).length +
        "</em></button>",
    )
    .join("");
  $("issues").innerHTML = [1, 2, 3, 5, 6]
    .map(
      (i) =>
        '<button onclick="pickFilter(' +
        (filter === i ? 0 : i) +
        ')" class="' +
        (filter === i ? "on" : color[i]) +
        '">' +
        states[i] +
        "<em>" +
        pool.filter((r) => issue(r) === i).length +
        "</em></button>",
    )
    .join("");
  $("state").value = filter;
  $("count").textContent = view.length + " / " + specs.length + " 仕様";
  $("scope").innerHTML =
    (scope ? '<button onclick="back()">' + esc(scope[1]) + " ×</button>" : "") +
    (group < 0
      ? "<b>全 8 要件</b>　240 要望　／　720 仕様　／　48 設計　／　24 実装ファイル　／　720 試験"
      : "<b>" +
        esc(data.features[group][0]) +
        "</b>" +
        esc(data.features[group][1])) +
    '<span style="margin-left:auto">成果未評価</span>';
  $("head").innerHTML =
    "<tr>" +
    fields
      .map(
        ([title, k, w]) =>
          '<th style="width:' +
          w +
          '%" onclick="sortBy(\'' +
          k +
          "')\">" +
          title +
          (order === k ? (asc ? " ↑" : " ↓") : "") +
          "</th>",
      )
      .join("") +
    "</tr>";
  $("rows").innerHTML =
    view
      .map(
        (r) =>
          '<tr id="' +
          r.id +
          '" class="' +
          (selected === r ? "sel" : "") +
          '"><td>' +
          r.id +
          (edited.has(r) ? " *" : "") +
          '</td><td title="' +
          r.request +
          '"><small>' +
          r.rid +
          "</small>" +
          r.request +
          '</td><td title="' +
          r.name +
          '"><strong>' +
          r.name +
          '</strong></td><td class="mono">' +
          (r.design[0] || "—") +
          (r.design.length > 1 ? " +" + (r.design.length - 1) : "") +
          '</td><td class="mono">' +
          (r.impl || "—") +
          '</td><td class="mono">' +
          r.test +
          "</td><td>" +
          r.result +
          '</td><td><span class="status ' +
          color[issue(r)] +
          '">' +
          states[issue(r)] +
          "</span></td></tr>",
      )
      .join("") ||
    '<tr><td colspan="8">該当なし　条件を解除してください</td></tr>';
  $("sheet").scrollTop = 0;
  selectRow(selected, true);
  if (!selected) graph();
}
function snapshot() {
  return { scope, group, filter, selected, query: $("search").value };
}
function reverse(k, v) {
  visits.push(snapshot());
  scope = [k, v];
  group = -1;
  filter = 0;
  $("search").value = "";
  render();
}
function back() {
  const old = visits.pop();
  if (!old) {
    scope = null;
    render();
    return;
  }
  ({ scope, group, filter, selected } = old);
  $("search").value = old.query;
  render();
}
let nodes = [],
  edges = [],
  scale = 1,
  dx = 0,
  dy = 0,
  drag = null;
const world = $("world"),
  canvas = $("canvas");
function graph() {
  const r = selected;
  $("back").disabled = !visits.length;
  $("undo").disabled = !history.length;
  $("edit").disabled = !r;
  $("prev").disabled = !r || view.indexOf(r) === 0;
  $("next").disabled = !r || view.indexOf(r) === view.length - 1;
  $("sel").textContent = r ? r.id + "　" + r.flow : "該当なし";
  nodes = [];
  edges = [];
  world.innerHTML = "";
  $("detail").innerHTML = "";
  if (!r) return;
  function node(col, y, id, text, type, key, active = false, cls = "") {
    const n = { x: col * 221, y: y + 26, id, text, type, key, active, cls };
    nodes.push(n);
    return n;
  }
  function edge(a, b, hot, draft = false) {
    edges.push({ a, b, hot, draft });
  }
  const fr = node(0, 65, r.fr, subjects[r.g][0], "要件", "fr");
  const req = node(1, 65, r.rid, r.request, "要望", "rid");
  edge(fr, req, true);
  const related = specs.filter((s) => s.rid === r.rid);
  const mid = related.map((s, i) => {
    const n = node(2, i * 65, s.id, s.name, "仕様", "id", s === r);
    edge(req, n, s === r);
    return n;
  });
  const ds = [...new Set(related.flatMap((s) => s.design))];
  ds.forEach((d, i) => {
    const used = specs.filter((s) => s.design.includes(d)).length;
    const n = node(
      3,
      ds.length > 3 ? i * 65 : 65 * (i + 1 - (ds.length - 1) / 2),
      d + " · " + used + " 仕様",
      designs.get(d),
      "設計",
      "design",
      false,
    );
    n.value = d;
    related.forEach((s, j) => {
      if (s.design.includes(d))
        edge(
          mid[j],
          n,
          r === s,
          edited.has(s) && !original[s.n - 1].split(",").includes(d),
        );
    });
  });
  const file = node(
    4,
    65,
    r.impl || "未接続",
    r.impl
      ? specs.filter((s) => s.impl === r.impl).length + " 仕様から参照"
      : "実装の関係なし",
    "実装",
    "impl",
  );
  // Implementation and test links are independent of the design assignment.
  const test = node(
    5,
    65,
    r.test + "　" + r.result,
    r.status === 6 ? "未実施" : states[r.status],
    "試験",
    "test",
    false,
    color[r.status],
  );
  test.value = r.test;
  const current = mid[related.indexOf(r)];
  if (r.impl) edges.push({ a: current, b: file, hot: true, lane: 21 });
  edges.push({
    a: current,
    b: test,
    hot: true,
    lane: Math.max(221, ds.length * 65 + 26),
  });
  world.innerHTML =
    '<svg width="1300" height="235"></svg>' +
    ["要件", "要望", "仕様", "設計", "実装", "試験"]
      .map(
        (t, i) =>
          '<div class="caption" style="left:' + i * 221 + 'px">' + t + "</div>",
      )
      .join("") +
    nodes
      .map(
        (n, i) =>
          '<button data-n="' +
          i +
          '" title="' +
          n.text +
          '" class="node ' +
          (n.active ? "active " : "") +
          n.cls +
          '"><strong>' +
          n.id +
          "</strong><span>" +
          n.text +
          "</span></button>",
      )
      .join("");
  draw();
  fit();
  info(current);
}
function info(n) {
  const r = selected;
  const v = n.value || n.id;
  const count = specs.filter((s) => match(s, n.key, v)).length;
  const desc =
    n.key === "fr"
      ? data.features[r.g][1]
      : n.key === "id"
        ? "受入条件　" + byId(v).ac
        : n.key === "test"
          ? "試験対象 " +
            r.id +
            "　" +
            (r.result === "—"
              ? "実行記録なし"
              : r.result === "v2"
                ? "v2 合格。v3 は未確認"
                : r.status === 1
                  ? "v3 期待と不一致"
                  : "v3 期待と一致")
          : n.text;
  $("detail").innerHTML =
    "<b>" +
    n.type +
    "　" +
    v +
    "</b><span>" +
    esc(desc) +
    "</span>" +
    (count > 1
      ? '<button id="reverse">関連 ' + count + " 仕様を表で見る ↗</button>"
      : "") +
    '<button id="evidence">出所・根拠</button>';
  if ($("reverse"))
    $("reverse").onclick = () => {
      reverse(n.key, v);
      if ($("split").className === "network") layout("both");
    };
  $("evidence").onclick = () => showEvidence(r);
}
function draw() {
  world
    .querySelectorAll(".node")
    .forEach(
      (el, i) =>
        (el.style.transform =
          "translate(" + nodes[i].x + "px," + nodes[i].y + "px)"),
    );
  world.querySelector("svg").innerHTML = edges
    .map(({ a, b, hot, draft, lane }) => {
      const x = a.x + 181,
        y = a.y + 25,
        z = b.x,
        w = b.y + 25;
      const d = lane
        ? "M" +
          x +
          " " +
          y +
          " H" +
          (x + 12) +
          " V" +
          lane +
          " H" +
          (z - 12) +
          " V" +
          w +
          " H" +
          z
        : "M" +
          x +
          " " +
          y +
          " C" +
          (x + 27) +
          " " +
          y +
          " " +
          (z - 27) +
          " " +
          w +
          " " +
          z +
          " " +
          w;
      return (
        '<path d="' +
        d +
        '" class="' +
        (draft ? "draft" : hot ? "hot" : "") +
        '"/>'
      );
    })
    .join("");
}
function transform() {
  world.style.transform =
    "translate(" + dx + "px," + dy + "px) scale(" + scale + ")";
}
function fit() {
  const left = Math.min(0, ...nodes.map((n) => n.x)),
    top = Math.min(0, ...nodes.map((n) => n.y));
  const w = Math.max(1286, ...nodes.map((n) => n.x + 181)) - left,
    h =
      Math.max(
        229,
        ...edges.map((e) => (e.lane || 0) + 6),
        ...nodes.map((n) => n.y + 51),
      ) - top;
  scale = Math.max(
    0.25,
    Math.min(
      1.35,
      (canvas.clientWidth - 25) / w,
      (canvas.clientHeight - 10) / h,
    ),
  );
  dx = (canvas.clientWidth - w * scale) / 2 - left * scale;
  dy = (canvas.clientHeight - h * scale) / 2 - top * scale;
  transform();
}
function zoom(f, x = canvas.clientWidth / 2, y = canvas.clientHeight / 2) {
  const ratio = Math.max(0.2, Math.min(3, scale * f)) / scale;
  scale *= ratio;
  dx = x - (x - dx) * ratio;
  dy = y - (y - dy) * ratio;
  transform();
}
canvas.onwheel = (e) => {
  e.preventDefault();
  const box = canvas.getBoundingClientRect();
  zoom(e.deltaY > 0 ? 0.9 : 1.1, e.clientX - box.left, e.clientY - box.top);
};
canvas.onpointerdown = (e) => {
  const el = e.target.closest(".node");
  drag = {
    x: e.clientX,
    y: e.clientY,
    n: el ? nodes[el.dataset.n] : null,
    moved: false,
  };
  canvas.setPointerCapture(e.pointerId);
};
canvas.onpointermove = (e) => {
  if (!drag) return;
  const x = e.clientX - drag.x,
    y = e.clientY - drag.y;
  if (!drag.moved && Math.abs(x) + Math.abs(y) < 4) return;
  drag.moved = true;
  drag.x = e.clientX;
  drag.y = e.clientY;
  if (drag.n) {
    drag.n.x += x / scale;
    drag.n.y += y / scale;
    draw();
  } else {
    dx += x;
    dy += y;
    transform();
  }
};
function activate(n) {
  if (n.key === "id" && n.id !== selected.id) {
    const r = byId(n.id);
    if (!view.includes(r)) {
      visits.push(snapshot());
      scope = ["rid", r.rid];
      group = -1;
      filter = 0;
      $("search").value = "";
      selected = r;
      render();
    } else selectRow(r, true);
  } else info(n);
}
canvas.onpointerup = () => {
  const d = drag;
  drag = null;
  if (d?.n && !d.moved) activate(d.n);
};
canvas.onpointercancel = () => (drag = null);
world.onclick = (e) => {
  const el = e.target.closest(".node");
  if (el && e.detail === 0) activate(nodes[el.dataset.n]);
};
function openModal(title, html) {
  $("content").innerHTML = "<h2>" + title + "</h2>" + html;
  $("modal").showModal();
}
function showEvidence(r) {
  const [id, title, criteria, refs] = data.features[r.g];
  openModal(
    r.id + "　" + r.name,
    "<h3>Phase 0　実際の要件</h3><b>" +
      id +
      "　" +
      esc(title) +
      "</b><p>" +
      esc(criteria) +
      "</p><code>acceptance.md · " +
      data.version +
      " · " +
      refs.join(" / ") +
      "</code><hr><h3>以下は規模試験用データ　v3</h3><p>" +
      r.rid +
      "　" +
      r.request +
      " → " +
      r.flow +
      "</p><p>受入条件　" +
      r.ac +
      "</p><p>設計参照　" +
      (r.design.join(", ") || "未接続") +
      "　" +
      (edited.has(r) ? "変更案・未承認" : "サンプル定義") +
      "</p><p>実装候補　" +
      (r.impl || "未接続") +
      "　静的な関連のみ</p><p>試験　" +
      r.test +
      "　" +
      r.result +
      "　" +
      (r.result === "—"
        ? "実行記録なし"
        : r.result === "v2"
          ? "旧版で合格。対象版は未検証"
          : r.status === 1
            ? "期待結果と不一致"
            : "期待結果と一致") +
      "</p><p>成果　未評価</p>",
  );
}
$("edit").onclick = () => {
  const r = selected;
  openModal(
    "設計との関係を編集　" + r.id,
    "<p>" +
      r.name +
      "</p><ul>" +
      r.design
        .map(
          (d) =>
            "<li>" +
            d +
            "　" +
            designs.get(d) +
            '<button data-remove="' +
            d +
            '">外す</button></li>',
        )
        .join("") +
      '</ul><select id="link">' +
      [...designs]
        .filter(([d]) => !r.design.includes(d))
        .map(
          ([d, t]) => '<option value="' + d + '">' + d + "　" + t + "</option>",
        )
        .join("") +
      '</select><button id="add">この設計に接続</button><p>この画面だけの変更案です。試験結果は変わりません。再読み込みで元に戻ります。</p>',
  );
  function update(list) {
    history.push([r, r.design]);
    r.design = list;
    sync(r);
    $("modal").close();
  }
  $("add").onclick = () => update([...r.design, $("link").value]);
  document
    .querySelectorAll("[data-remove]")
    .forEach(
      (b) =>
        (b.onclick = () =>
          update(r.design.filter((d) => d !== b.dataset.remove))),
    );
};
function sync(r) {
  if (r.design.join() === original[r.n - 1]) edited.delete(r);
  else edited.add(r);
  render();
}
$("undo").onclick = () => {
  const [r, prev] = history.pop();
  r.design = prev;
  selected = r;
  sync(r);
};
$("sources").onclick = () => {
  openModal(
    "判断台帳　147 件",
    "<p>docs/phase-0　" +
      data.version +
      '　要件8件と判断は原文。要望・仕様・設計・実装・試験・関係は一覧性を検討するために生成した例です。</p><input id="query" placeholder="判断番号・選択・背景を検索"><ol id="decisions"></ol>',
  );
  const input = $("query");
  input.oninput = () => {
    $("decisions").innerHTML = data.decisions
      .filter((a) =>
        a.join(" ").toLowerCase().includes(input.value.toLowerCase()),
      )
      .map(
        ([id, t, why]) =>
          "<li><b>" + id + "　" + esc(t) + "</b><br>" + esc(why) + "</li>",
      )
      .join("");
  };
  input.oninput();
  input.focus();
};
$("close").onclick = () => $("modal").close();
$("search").oninput = render;
$("state").innerHTML = states
  .map((s, i) => '<option value="' + i + '">' + s + "</option>")
  .join("");
$("state").onchange = (e) => pickFilter(+e.target.value);
$("clear").onclick = reset;
$("rows").onclick = (e) => selectRow(byId(e.target.closest("tr")?.id));
$("rows").ondblclick = () => {
  if (selected) showEvidence(selected);
};
$("minus").onclick = () => zoom(0.8);
$("plus").onclick = () => zoom(1.25);
$("fit").onclick = fit;
$("back").onclick = back;
$("prev").onclick = () => selectRow(view[view.indexOf(selected) - 1], true);
$("next").onclick = () => selectRow(view[view.indexOf(selected) + 1], true);
function layout(mode) {
  $("split").className = mode;
  document
    .querySelectorAll("[data-mode]")
    .forEach((b) => b.classList.toggle("on", b.dataset.mode === mode));
  selectRow(selected, true);
}
document
  .querySelectorAll("[data-mode]")
  .forEach((b) => (b.onclick = () => layout(b.dataset.mode)));
$("divider").onpointerdown = (e) => $("divider").setPointerCapture(e.pointerId);
$("divider").onpointermove = (e) => {
  if (!$("divider").hasPointerCapture(e.pointerId)) return;
  const box = $("split").getBoundingClientRect();
  $("sheet").style.height =
    Math.max(100, Math.min(box.height - 192, e.clientY - box.top)) + "px";
};
document.onkeydown = (e) => {
  if ($("modal").open || ["INPUT", "SELECT"].includes(e.target.tagName)) return;
  if (e.key === "/") {
    e.preventDefault();
    $("search").focus();
  }
  if (e.key === "ArrowDown" || e.key === "ArrowUp") {
    e.preventDefault();
    selectRow(
      view[view.indexOf(selected) + (e.key === "ArrowDown" ? 1 : -1)],
      true,
    );
  }
};
new ResizeObserver(fit).observe(canvas);
render();
