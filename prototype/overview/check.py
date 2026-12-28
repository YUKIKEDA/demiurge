from playwright.sync_api import sync_playwright
from pathlib import Path
import os
import shutil
with sync_playwright() as w:
    browser_path = os.environ.get('CHROMIUM_PATH') or shutil.which('chromium')
    b = w.chromium.launch(executable_path=browser_path)
    t=b.new_page(viewport={'width':1440,'height':880})
    errors=[]
    t.on('pageerror',lambda e: errors.append(str(e)))
    t.set_default_timeout(2200)
    t.route('https://example.test/**',lambda r:r.fulfill(path=str(Path(__file__).with_name('Demiurge-22C.html')),content_type='text/html'))
    t.goto('https://example.test/')
    assert t.locator('#scale').evaluate('e=>e.selectedIndex')==1
    t.screenshot(path='definition.png')
    t.select_option('#scale',index=0)
    t.screenshot(path='overview.png')
    print(t.inner_text('#scope'),errors,t.locator('.nodes button').count())
    t.click('#b')
    assert t.locator('[data-id]').count()==520
    t.select_option('#filter',index=3)
    print(t.inner_text('#hits'))
    t.locator('[data-id]').nth(2).click()
    t.get_by_text('仕様と根拠',exact=True).click()
    t.screenshot(path='review.png')
    t.get_by_text('次の確認内容を記録 →').click()
    t.fill('#memo','   ')
    t.get_by_text('保存して全体に戻る').click()
    assert t.inner_text('#error') and t.locator('#memo').evaluate('e=>document.activeElement===e')
    t.fill('#memo','test')
    t.get_by_text('保存して全体に戻る').click()
    t.click('#resume')
    assert t.input_value('#memo')=='test'
    t.reload()
    t.click('#journal')
    assert not t.locator('dialog .flow').count()
    t.keyboard.press('Escape')
    t.select_option('#scale',index=0)
    t.click('#journal')
    t.click('dialog .flow')
    assert '利用課題を完遂できず' in t.inner_text('#detail')
    t.select_option('#scale',index=1)
    t.click('#b')
    assert t.locator('[data-id]').count()==65
    t.fill('#query','Q43')
    t.click('[data-id=SP-19b]')
    t.get_by_text('仕様と根拠',exact=True).click()
    t.fill('#query','SP-19c')
    t.click('[data-id=SP-19c]')
    t.get_by_text('仕様と根拠',exact=True).click()
    assert 'E01' in t.inner_text('#detail')
    assert not errors,errors
    t.select_option('#scale',index=0)
    t.click('#home')
    t.select_option('#filter',index=3)
    t.locator('.nodes button').first.click()
    assert t.locator('[data-id]').count()>0
    assert t.locator('#filter').input_value()=='適合・成果未達'
    t.click('#home')
    t.locator('.nodes button').filter(has_text='引き継ぎ').click()
    assert t.locator('[data-id=SP-15b]').count()==1
    t.click('[data-id=SP-15b]')
    t.click('#home')
    t.click('#resume')
    assert 'SP-15b' in t.inner_text('aside')
    assert t.input_value('#query')==''
    assert t.inner_text('#path').endswith('開発活動の引き継ぎ')
    t.keyboard.press('Escape')
    assert not t.locator('aside').is_visible()
    t.click('#release')
    t.click('#clear')
    assert t.locator('[data-id]').count()==520
    for width in [375,768,1024,1280,1440,1920]:
        t.set_viewport_size({'width':width,'height':800})
        t.click('#home')
        for target in ['#a','#b','[data-id=SP-05a]']:
            t.click(target)
            assert t.evaluate('document.documentElement.scrollWidth<=innerWidth'), (width,target)
            assert t.evaluate('[...document.querySelectorAll("aside,main,nav,header")].every(e=>e.scrollWidth<=e.clientWidth+1)'),(width,target)
    assert not errors,errors

    t.set_viewport_size({'width':1280,'height':720})
    t.reload()
    t.fill('#query','Q156')
    t.click('[data-id=SP-05a]')
    t.click('.sources')
    assert '自由回答' in t.inner_text('dialog .box')
    t.keyboard.press('Escape')
    assert t.locator('aside').is_visible()
    t.get_by_text('仕様と根拠', exact=True).click()
    assert 'E04' in t.inner_text('#detail')
    t.screenshot(path='evidence.png')
    t.fill('#query','Q157')
    assert t.locator('[data-id=SP-05a]').is_visible()
    t.fill('#query','SP-05a')
    t.get_by_text('目的とフロー',exact=True).click()
    t.locator('aside .flow').nth(1).click()
    assert t.locator('[data-id=SP-05b].sel').count()==1 and 'SP-05b' in t.inner_text('aside')
    t.click('#home')
    t.locator('.nodes button').filter(has_text='引き継ぎ').click()
    t.click('[data-id=SP-15b]')
    t.click('.sources')
    assert 'Q56' in t.inner_text('dialog') and '内蔵AI' in t.inner_text('dialog')
    t.keyboard.press('Escape')
    t.get_by_text('次の確認メモ').click()
    t.fill('#memo','確認内容 <実測> & 照合')
    t.get_by_text('保存して全体に戻る').click()
    t.click('#recent')
    t.locator('dialog .flow').filter(has_text='SP-05b').click()
    assert 'SP-05b' in t.inner_text('aside')
    t.reload()
    assert '別範囲' in t.inner_text('#journal')
    t.click('#journal')
    t.locator('dialog .flow').filter(has_text='SP-15b').click()
    assert '確認内容 <実測> & 照合' in t.inner_text('#detail')
    assert t.locator('[data-id]').count()==3
    assert t.locator('[data-id=SP-15b].sel').count()==1
    t.click('#home')
    t.locator('.band').filter(has_text='G2').locator('.link').click()
    assert 'E04' in t.inner_text('#detail')
    t.click('#clear')
    for i in range(1,166):
        t.fill('#query',f'Q{i}')
        assert t.locator('[data-id]').count()>0,i
    assert not errors,errors
    t.fill('#query','初参加者')
    t.click('[data-id=SP-05a]')
    t.get_by_text('仕様と根拠',exact=True).click()
    t.click('[data-id=SP-05b]')
    assert t.inner_text('.tab.sel')=='仕様と根拠'
    assert 'SP-05b' in t.inner_text('#detail')
    t.click('.sources')
    t.locator('dialog .box').last.scroll_into_view_if_needed()
    assert t.locator('.dialogHead button').bounding_box()['y']>=0
    t.keyboard.press('Escape')
    t.click('#home')
    t.select_option('#scale',index=0)
    t.fill('#query','SIM-069')
    t.click('[data-id=SIM-069]')
    t.get_by_text('仕様と根拠',exact=True).click()
    assert '模擬の観察例' in t.inner_text('#detail')
    assert not errors,errors
    print('OK')
