import {test,expect} from '@playwright/test';
test.use({viewport:{width:1750,height:980},permissions:['clipboard-read','clipboard-write']});
test('Q211 表の範囲コピー・複数行貼付と一括取消',async({page})=>{
 await page.goto('/?page=specifications_list&mode=grid');
 const cells=page.locator('.ag-cell[col-id=title]');
 await cells.first().click();
 await page.keyboard.press('Shift+ArrowDown');
 await expect(page.locator('.range-label')).toHaveText('2行 × 1列');
 await page.keyboard.press('Control+c');
 const original=await page.evaluate(()=>navigator.clipboard.readText());
 expect(original).toEqual((await cells.allTextContents()).slice(0,2).join('\n'));
 await page.screenshot({path:'evidence/37-grid.png'});
 await page.evaluate(()=>navigator.clipboard.writeText('修正案A\n修正案B'));
 await page.keyboard.press('Control+v');
 await expect(cells.nth(1)).toHaveText('修正案B');
 await expect(cells.first()).toHaveText('修正案A');
 await page.getByRole('button',{name:'編集を取り消す'}).click();
 await expect(cells.first()).toHaveText(original.split('\n')[0]);
 await expect(cells.nth(1)).toHaveText(original.split('\n')[1]);
});
test('対象別の下書き、定型照合、Grillingに引き継ぐ',async({page})=>{
 await page.goto('/?page=product_map');
 await page.locator('[data-key=G1]').click();
 const pick=(id:string)=>page.locator('[data-key="'+id+'"]').click();
 await pick('SP-01a');
 await page.getByRole('button',{name:'AI相談',exact:true}).click();
 const pane=page.locator('.ai-panel'),input=pane.locator('textarea');
 await input.fill('この条件の証拠は？');
 await pick('SP-01b');await expect(input).toHaveValue('');
 await pick('SP-01a');await expect(input).toHaveValue('この条件の証拠は？');
 await pane.getByText('不足・乖離を点検').click();
 await expect(input).toHaveValue('この条件の証拠は？');
 await expect(pane.getByRole('log')).toContainText('受入条件');
 await page.screenshot({path:'evidence/37-ai.png'});
 await pane.getByText('Grilling を開く').click();
 const src=page.locator('.discussion-source');
 await expect(src).toContainText('この条件の証拠は？');
 await expect(src).toContainText('不足点を確認して');
 await src.getByRole('button',{name:/派生論点/}).click();
 await page.getByRole('button',{name:'派生論点を作成'}).click();
 await expect(page.locator('.demi-branch-item').last()).toContainText('SP-01a');
});
test('二往復目の外部送信に直前の質問と回答を含む（モック）',async({page})=>{
 const calls:string[][]=[];
 await page.route('https://example.invalid/**',r=>{
  calls.push(r.request().postDataJSON().messages.map((m:{content:string})=>m.content));
  return r.fulfill({json:{choices:[{message:{content:'テスト応答'}}]}});
 });
 await page.goto('/?page=ai_provider_settings');
 const fields=page.locator('.demi-main-canvas input');
 for(const [i,v] of ['https://example.invalid/mock','dummy','test-only'].entries())await fields.nth(i).fill(v);
 await page.getByRole('button',{name:'AI相談',exact:true}).click();
 const input=page.locator('.ai-panel textarea');
 for(const msg of ['合言葉は紫','合言葉は？']){await input.fill(msg);await input.press('Enter');await expect(input).toBeEnabled()}
 await expect.poll(()=>calls.length).toBe(2);
 expect(calls[1].slice(1)).toEqual(['合言葉は紫','テスト応答','合言葉は？']);
});
test('概要から成果未達の絞り込みと根拠へ',async({page})=>{
 await page.goto('/?page=product_overview');
 await page.locator('.overview-goals [aria-expanded]').nth(1).click();
 await expect(page.locator('.overview-path').first()).toBeVisible();
 await page.screenshot({path:'evidence/37-overview.png'});
 await page.locator('.overview-total button').click();
 await expect(page.locator('.demi-aggrid-ActionBar')).toContainText('7行');
 await page.locator('.ag-cell[col-id=title]').first().click();
 await expect(page.locator('.demi-right-pane')).toContainText('受入確認方法');
});
test('要旨を台帳から検索する',async({page})=>{
 await page.goto('/?page=decision_ledger');
 await page.getByPlaceholder('Q番号・見出し・SP番号で検索...').fill('Q385');
 await expect(page.locator('.ant-table-tbody')).toContainText('合意要旨');
});
test('マップから概要、要望、仕様、共有要件への逆引き',async({page})=>{
 await page.goto('/?page=product_map');
 await page.getByRole('button',{name:'プロダクト概要へ',exact:true}).click();
 await page.locator('.overview-goals [aria-expanded]').first().click();
 await page.locator('.overview-path button').filter({hasText:'SP-01a'}).click();
 const pane=page.locator('.demi-right-pane');
 await pane.getByRole('button',{name:'FR-01',exact:true}).click();
 await expect(pane).toContainText('共有しているゴールと要望');
 await expect(pane.locator('.shared-path')).not.toHaveCount(0);
 await page.screenshot({path:'evidence/37-path.png'});
});
