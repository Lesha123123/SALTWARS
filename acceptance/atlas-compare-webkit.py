#!/usr/bin/env python3
"""Targeted native WebKit regression for comparative view UX, not DOM mocks."""
import importlib.util, json, sys
from pathlib import Path
spec=importlib.util.spec_from_file_location('atlas_webkit',Path(__file__).with_name('atlas-webkit-browser.py'))
wx=importlib.util.module_from_spec(spec);spec.loader.exec_module(wx)
out=Path(sys.argv[1]);out.mkdir(parents=True,exist_ok=True)
url=sys.argv[2]
results=[]
def save(b,name,**data):
 results.append({'stage':name,**data});(out/'compare-result.json').write_text(json.dumps(results,ensure_ascii=False,indent=2))
 print(name,json.dumps(data,ensure_ascii=False),flush=True)
def snap(b,name):wx.pump(.65);b.screenshot(out/(name+'.png'))
def route(b,h):
 b.eval(f"location.hash={json.dumps(h)};true");wx.pump(.35)
 b.wait("document.body.classList.contains('is-compare')&&!!document.querySelector('#compare-base')")
def search(b,selector,q):
 b.click(selector)
 b.eval(f"(()=>{{const i=document.querySelector({json.dumps(selector)});i.value={json.dumps(q)};i.dispatchEvent(new Event('input',{{bubbles:true}}));return true}})()")
 wx.pump(.18)
def choose(b,selector,q):
 search(b,selector,q);b.key('Down');b.key('Return')
def pair(b,first,second,name):
 expected=json.dumps([first,second],separators=(',',':'))
 b.wait(f"(()=>{{const p=new URLSearchParams(location.hash.slice(1));return JSON.stringify([p.get('node'),p.get('with')])==={json.dumps(expected)}&&!!document.querySelector('.compare-output table')}})()")
 return save(b,name,**b.eval("""(()=>{
 const g=e=>{const r=e.getBoundingClientRect();return [Math.round(r.left),Math.round(r.top),Math.round(r.width),Math.round(r.height),Math.round(r.bottom)]};
 const table=document.querySelector('.compare-output table');
 return {hash:location.hash,first:document.querySelector('#compare-base').value,second:document.querySelector('#compare-pick').value,headers:[...table.querySelectorAll('th[scope=col]')].map(e=>e.textContent),rows:table.rows.length,viewport:[innerWidth,innerHeight],overflow:document.documentElement.scrollWidth-innerWidth,firstBox:g(document.querySelector('#compare-base')),secondBox:g(document.querySelector('#compare-pick')),firstStat:g(table.tBodies[0].rows[0])}
 })()"""))
b=wx.Browser(1366,768,1)
try:
 b.goto(url);b.wait("!!document.querySelector('.faction-deck')")
 wx.ready_images(b,'.faction-deck .tile-image');b.move(30,75);b.obj.queue_draw();wx.pump(.5);snap(b,'00-actual-first-view')
 b.click('[data-atlas-view="compare"]');b.wait("!!document.querySelector('#compare-base')")
 choose(b,'#compare-base','Геркулес');b.wait("!!document.querySelector('#compare-pick')")
 choose(b,'#compare-pick','Спектр')
 pair(b,'bastion:heavy','prism:guard','desktop-selected')
 b.eval("scrollTo(0,0);true");wx.pump(.2)
 info=b.eval("""(()=>{
 const r=e=>e.getBoundingClientRect(),first=r(document.querySelector('#compare-base')),second=r(document.querySelector('#compare-pick')),rows=[...document.querySelectorAll('.compare-output tbody tr')];
 return {left:first.left,right:second.left,topDelta:Math.abs(first.top-second.top),visibleRows:rows.filter(e=>r(e).bottom<=innerHeight&&r(e).top>=0).length,header:Math.round(r(document.querySelector('.compare-dossier')).height)}
 })()""")
 assert info['right']>info['left'] and info['topDelta']<3 and info['visibleRows']>=3 and info['header']<120,info
 save(b,'desktop-density',**info);snap(b,'01-desktop-pair')
 # Incompatible search returns no options and never changes the committed pair.
 search(b,'#compare-pick','Яйцеклад')
 b.wait("document.querySelector('#compare-options').textContent.includes('ничего не найдено')")
 assert b.eval("document.querySelectorAll('#compare-options button').length===0")
 assert b.eval("new URLSearchParams(location.hash.slice(1)).get('with')==='prism:guard'")
 snap(b,'02-incompatible-search')
 b.key('Escape');b.wait("document.querySelector('#compare-pick').value==='Спектр'&&document.querySelector('#compare-options').hidden")
 pair(b,'bastion:heavy','prism:guard','incompatible-search-restored')
 # Empty query lists only valid unit categories, excluding the pair's base.
 search(b,'#compare-pick','')
 count=b.eval("document.querySelectorAll('#compare-options button').length")
 assert count==32,count
 b.key('Escape')
 # Race name search produces only that faction's valid partners.
 search(b,'#compare-pick','Мартен')
 labels=b.eval("[...document.querySelectorAll('#compare-options button small')].map(e=>e.textContent)")
 assert labels and set(labels)=={'Мартен'},labels
 b.key('Escape')
 # Same category: replacing the base need not force another target search.
 choose(b,'#compare-base','Крушитель');pair(b,'forge:heavy','prism:guard','same-category-base-reuses-target')
 # Keep the active tab from resetting a completed comparison.
 b.click('[data-atlas-view="compare"]');pair(b,'forge:heavy','prism:guard','active-compare-tab-stable')
 # Global catalogue search opens results. Actual back/forward restores pair
 # and the catalogue's own search text/filter.
 search(b,'#query','око');b.wait("!document.body.classList.contains('is-compare')")
 assert b.eval("document.querySelector('#query').value==='око'")
 b.eval("history.back();true");pair(b,'forge:heavy','prism:guard','back-from-filter')
 b.eval("history.forward();true");b.wait("!document.body.classList.contains('is-compare')")
 assert b.eval("document.querySelector('#query').value==='око'")
 b.eval("history.back();true");pair(b,'forge:heavy','prism:guard','forward-back-pair')
 snap(b,'03-restored-pair')
 # Changing category clears an incompatible reference and table.
 choose(b,'#compare-base','Яйцеклад')
 b.wait("new URLSearchParams(location.hash.slice(1)).get('node')==='bastion:yard'&&!new URLSearchParams(location.hash.slice(1)).has('with')")
 assert b.eval("document.querySelector('#compare-pick').value===''&&!document.querySelector('.compare-output table')")
 save(b,'incompatible-base-clears-reference')
 # The unit and the evolution share a Russian name but not an identity.
 search(b,'#compare-base','Носитель')
 names=b.eval("[...document.querySelectorAll('#compare-base-options button')].map(e=>e.textContent)")
 assert 'Носитель · Остов · Юнит' in names and 'Носитель · Остов · Эволюция' in names,names
 snap(b,'04-duplicate-name')
 b.key('Escape');b.wait("document.querySelector('#compare-base').value==='Яйцеклад'")
 # Direct/share URL: first + second loaded on a completely new document.
 b.goto(url+'#view=compare&node=bastion%3Aheavy&with=prism%3Aguard')
 pair(b,'bastion:heavy','prism:guard','direct-url-pair')
 b.eval("location.reload();true")
 b.wait("!!document.querySelector('.compare-output table')")
 pair(b,'bastion:heavy','prism:guard','reload-pair')
 for target in ('bastion%3Aheavy','bastion%3Ayard','removed%3Aunknown'):
  route(b,'#view=compare&node=bastion%3Aheavy&with='+target)
  b.wait("!new URLSearchParams(location.hash.slice(1)).has('with')")
  assert b.eval("document.querySelector('#compare-base').value==='Геркулес'&&document.querySelector('#compare-pick').value===''&&!document.querySelector('.compare-output table')")
 save(b,'bad-pair-url-sanitized',cases=3)
 # Original single-node routes (e.g. from a detail link) remain valid.
 route(b,'#view=compare&node=bastion%3Aheavy')
 assert b.eval("document.querySelector('#compare-base').value==='Геркулес'&&document.querySelector('#compare-pick').value===''")
 choose(b,'#compare-pick','Спектр');pair(b,'bastion:heavy','prism:guard','legacy-base-only')
 b.zoom(1.5);wx.pump(.3)
 assert b.eval("document.documentElement.scrollWidth-innerWidth<=2")
 snap(b,'05-desktop-150')
 # Verify actual error fallback (wait for async load event, not timer guess).
 b.zoom(1)
 b.eval("location.hash='#faction=bastion';true");b.wait("!!document.querySelector('#race-research')")
 wx.jump(b,'race-research')
 n=b.eval("document.querySelector('#race-research img.atlas-research-large').dataset.atlasResearch")
 b.eval("document.querySelector('#race-research img.atlas-research-large').src='./assets/atlas/404-reviewed-glyph.webp';true")
 b.wait("!!document.querySelector('#race-research .atlas-research-glyph.atlas-research-large[data-atlas-research='+JSON.stringify("+json.dumps(n)+")+']')")
 save(b,'native-error-fallback',id=n)
finally:b.close()
for width,height in ((1920,1080),(740,680)):
 b=wx.Browser(width,height,1)
 try:
  b.goto(url+'#view=compare&node=bastion%3Aheavy&with=prism%3Aguard')
  pair(b,'bastion:heavy','prism:guard',str(width)+'-direct')
  assert b.eval("document.documentElement.scrollWidth-innerWidth<=2")
  if width==740:
   # At narrow desktop width the two search controls stack, not overlap.
   direct=b.eval("(()=>{let a=document.querySelector('#compare-base').getBoundingClientRect(),z=document.querySelector('#compare-pick').getBoundingClientRect();return {firstBottom:a.bottom,secondBottom:z.bottom,height:innerHeight,sidebar:getComputedStyle(document.querySelector('#atlas-sidebar')).display}})()")
   assert direct['firstBottom']<direct['height'] and direct['secondBottom']<direct['height'] and direct['sidebar']=='none',direct
   save(b,'narrow-direct-controls-visible',**direct)
   b.eval("document.querySelector('#compare-base').scrollIntoView({block:'start',behavior:'instant'});true")
   r=b.eval("(()=>{let a=document.querySelector('#compare-base').getBoundingClientRect(),z=document.querySelector('#compare-pick').getBoundingClientRect();return{firstY:a.top,secondY:z.top,firstX:a.left,secondX:z.left}})()")
   assert r['secondY']>r['firstY'] and abs(r['firstX']-r['secondX'])<3,r
   save(b,'narrow-stacked',**r)
   search(b,'#compare-pick','Вельты')
   b.wait("!!document.querySelector('#compare-options button')")
   b.key('Down');b.key('Return');b.wait("new URLSearchParams(location.hash.slice(1)).get('with').startsWith('drift:')")
   save(b,'narrow-keyboard',hash=b.eval("location.hash"));snap(b,'740-selected')
   # The narrowed tools still have the real catalogue/tree/race controls.
   b.click('[data-atlas-view="catalog"]');b.wait("!document.body.classList.contains('is-compare')")
   assert b.eval("getComputedStyle(document.querySelector('#atlas-sidebar')).display!=='none'")
   b.eval("history.back();true");b.wait("document.body.classList.contains('is-compare')&&!!document.querySelector('.compare-output table')")
   assert b.eval("getComputedStyle(document.querySelector('#atlas-sidebar')).display==='none'")
   b.click('[data-atlas-view="tree"]');b.wait("document.body.classList.contains('is-tree')")
   b.click('#factions [data-house="bastion"]');b.wait("document.body.classList.contains('is-tree')&&document.body.dataset.house==='bastion'")
   b.eval("scrollTo(0,0);true");wx.pump(.2)
   board=b.eval("(()=>{let a=document.querySelector('.atlas-branch-board').getBoundingClientRect();return {top:a.top,bottom:a.bottom,height:innerHeight,sidebar:getComputedStyle(document.querySelector('#atlas-sidebar')).display}})()")
   assert board['top']<board['height'] and board['sidebar']=='none',board
   b.click('.atlas-branch-tab[data-branch="pair"]');b.wait("document.querySelector('.atlas-branch-board').dataset.branch==='pair'")
   save(b,'narrow-tree-visible',**board);snap(b,'740-tree-pair')
   b.click('[data-atlas-view="catalog"]');b.wait("!document.body.classList.contains('is-tree')")
   assert b.eval("getComputedStyle(document.querySelector('#atlas-sidebar')).display!=='none'")
  else:snap(b,str(width)+'-compare')
 finally:b.close()
print('PASS actual WebKit compare UX and route restoration',flush=True)
