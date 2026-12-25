// Real browser acceptance; no browser/package is downloaded by this test.
// Usage: node acceptance/atlas-navigation-browser.mjs http://127.0.0.1:3000 [screenshots-dir]
// If Playwright or executable is missing, exit 77 (HOLD) rather than claim PASS.
import assert from 'node:assert/strict';
import {mkdirSync} from 'node:fs';
import {resolve,join} from 'node:path';
import {createRequire} from 'node:module';
let playwright;
const require=createRequire(import.meta.url);
try{playwright=require('playwright');}catch{
 if(process.env.SALTWARS_PLAYWRIGHT_MODULE){
  try{playwright=require(process.env.SALTWARS_PLAYWRIGHT_MODULE)}catch{}
 }
}
if(!playwright){console.warn('HOLD: Playwright is not installed; no download attempted.');process.exit(77)}
const url=(process.argv[2]||'http://127.0.0.1:3000').replace(/\/$/,'')+'/encyclopedia';
const out=resolve(process.argv[3]||'./atlas-browser-checks');mkdirSync(out,{recursive:true});
let browser;
try{
 browser=await playwright.chromium.launch({headless:true,args:['--no-sandbox','--disable-dev-shm-usage'],...(process.env.SALTWARS_CHROMIUM?{executablePath:process.env.SALTWARS_CHROMIUM}:{})});
}catch(e){
 console.warn('HOLD: Chromium cannot start:',String(e.message).slice(0,300));process.exit(77);
}
const ids=['forge','drift','prism','bastion'],sections=['race-units','race-buildings','race-research'];
const names={'forge':'Мартен','drift':'Вельты','prism':'Ирис','bastion':'Остов'};
let visits=0,jumps=0;
try{
 for(const viewport of [{width:1366,height:768},{width:1920,height:1080}]){
  const p=await browser.newPage({viewport,deviceScaleFactor:1,reducedMotion:'reduce'});
  const errors=[];p.on('pageerror',e=>errors.push(e.message));p.on('response',r=>{if(r.url().startsWith(url.split('/encyclopedia')[0])&&r.status()>=400)errors.push(r.status()+' '+r.url());});
  try{
   await p.goto(url);await p.locator('#atlas:not([hidden])').waitFor({timeout:20000});
   const title=viewport.width+'x'+viewport.height,screen=(name)=>p.screenshot({path:join(out,title+'-'+name+'.png'),fullPage:false});
   const bounds=()=>p.evaluate(()=>{
    const side=document.querySelector('.workspace>.catalog').getBoundingClientRect(),main=document.querySelector('.workspace>.detail').getBoundingClientRect(),tools=document.getElementById('tools').getBoundingClientRect();
    return {gap:main.left-side.right,overflow:document.documentElement.scrollWidth-innerWidth,sidebarTop:side.top,toolsBottom:tools.bottom};
   });
   for(const id of ids){
    await p.locator('#factions [data-house="'+id+'"]').click();
    await p.waitForFunction(expected=>document.body.dataset.house===expected,id);
    await p.locator('.race-feature-card').first().waitFor();
    assert.equal(await p.locator('.race-feature-card').count(),3,id);
    assert(await p.locator('#race-features').count(),id);
    assert.equal(await p.locator('.chapter-index').count(),0,id+' old duplicate cards');
    await screen(id+'-overview');visits++;
    for(const anchor of sections){
     await p.locator('#catalog [data-section="'+anchor+'"]').click();
     await p.waitForFunction(id=>document.querySelector('#catalog [data-section="'+id+'"]')?.getAttribute('aria-current')==='location',anchor);
     const info=await bounds();assert(info.overflow<=2,JSON.stringify(info));assert(info.gap>=6,JSON.stringify(info));
     assert(info.sidebarTop>=info.toolsBottom-2,JSON.stringify(info));
     const target=p.locator('#'+anchor);
     const visible=await target.evaluate(e=>({top:e.getBoundingClientRect().top,bottom:e.getBoundingClientRect().bottom,sticky:document.getElementById('tools').getBoundingClientRect().bottom,h:innerHeight}));
     assert(visible.top>=visible.sticky-2,JSON.stringify(visible));
     assert(visible.top<visible.h,JSON.stringify(visible));
     // Actual hit-testing (not screenshot inference): card centre must belong
     // to the card, never be covered by a sticky panel or decoration.
     const card=target.locator('.race-catalog-card').first();
     if(await card.count()){
      await card.scrollIntoViewIfNeeded();
      assert(await card.evaluate(a=>{const r=a.getBoundingClientRect();const e=document.elementFromPoint(r.x+r.width/2,r.y+r.height/2);return !!e&&a.contains(e)||e===a;}),id+' '+anchor+' blocked card click');
     }
     jumps++;
    }
    await screen(id+'-catalog');
   }
   // Search from All must stay All, with exact prior list state and scroll.
   await p.locator('#factions [data-house=""]').click();
   await p.locator('#query').fill('Трутень');await p.locator('#category').selectOption('unit');
   const card=p.locator('.race-catalog-card[data-entry="bastion:nurse"]');await card.scrollIntoViewIfNeeded();
   const y=await p.evaluate(()=>scrollY);await card.click();await p.waitForFunction(()=>document.body.classList.contains('is-entry'));
   assert.equal(await p.locator('#query').inputValue(),'Трутень');
   assert.equal(await p.locator('#category').inputValue(),'unit');
   assert(await p.locator('#factions [data-house=""][data-active]').count());
   await p.locator('.back-catalog').click();await p.waitForFunction(()=>!document.body.classList.contains('is-entry'));
   assert.equal(await p.locator('#query').inputValue(),'Трутень');assert.equal(await p.locator('#category').inputValue(),'unit');
   assert(await p.locator('#factions [data-house=""][data-active]').count());
   assert(Math.abs((await p.evaluate(()=>scrollY))-y)<=4,'Back lost position');
   await p.locator('#query').fill('Стриж');assert(await p.locator('.race-catalog-card[data-entry="drift:scout"]').count());
   await p.locator('#reset-search').click();assert.equal(await p.locator('#query').inputValue(),'');assert.equal(await p.locator('#category').inputValue(),'all');
   // Separate compare page, two actual choices via keyboard.
   await p.locator('[data-atlas-view="compare"]').click();
   await p.locator('#compare-base').fill('Стриж');await p.locator('#compare-base').press('ArrowDown');await p.locator('#compare-base').press('Enter');
   await p.locator('#compare-pick').fill('Искра');await p.locator('#compare-pick').press('ArrowDown');await p.locator('#compare-pick').press('Enter');
   assert.equal(await p.locator('.compare-output table').count(),1);await screen('compare');
   // Ensure no runaway extra scroll from absolute theme decorations.
   await p.locator('[data-atlas-view="catalog"]').click();
   await p.evaluate(()=>scrollTo(0,1e8));
   const bottom=await p.evaluate(()=>({actual:scrollY+innerHeight,height:document.documentElement.scrollHeight,last:document.querySelector('.detail').getBoundingClientRect().bottom}));
   assert(Math.abs(bottom.actual-bottom.height)<=3,JSON.stringify(bottom));
   assert(bottom.last>=0&&bottom.last<=viewport.height+4,JSON.stringify(bottom));
   assert.deepEqual(errors,[],'browser/page errors');
  }finally{await p.close()}
 }
 console.log('PASS real browser:',visits,'race pages,',jumps,'section jumps, search/back/compare, click hit-tests and scroll end at both desktop sizes. Screenshots: '+out);
}finally{await browser.close()}
