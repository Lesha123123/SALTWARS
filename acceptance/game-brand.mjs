import assert from 'node:assert/strict';
import {readFile} from 'node:fs/promises';
import {TITLE,VERSION} from '../web/lore.js';
assert.equal(TITLE,'SALTWARS');
assert.match(VERSION,/^\d+\.\d+\.\d+$/);
const load=path=>readFile(new URL('../'+path,import.meta.url),'utf8');
const [app,index,mark,atlas,css,composition]=await Promise.all([
 load('web/app.js'),load('web/index.html'),load('web/assets/wordmark.svg'),load('web/encyclopedia.html'),load('web/lobby.css'),load('art/menu/vortex.svg')
]);
assert(index.includes('<title>SALTWARS · Локальная стратегия</title>'));
assert(app.includes('src="/assets/wordmark.svg" alt="${TITLE}"')&&app.includes('class="salt-wordmark">${TITLE}')&&!app.includes('kald-wordmark'));
assert.equal([...mark.matchAll(/<path /g)].length,8);
assert(atlas.includes('src="./assets/wordmark.svg"'));
assert(css.includes('/assets/menu-vortex.webp')&&css.includes('/assets/lite/menu-vortex.webp'));
assert(!composition.includes('<text')&&['drift-heavy-v3','prism-heavy-v7','bastion-guard-v4','forge-heavy-v2'].every(x=>composition.includes(x)));
const start=app.indexOf('function setPhase(phase) {'),end=app.indexOf('// The approved cinematic composition',start);
assert(start>=0&&end>start);
const create=new Function('TITLE',`
 const app={dataset:{phase:'loading'},replaceChildren(){}},guide={open:false};
 const document={documentElement:{}};
 const resetMatchFreshness=()=>{},notice=()=>{},cancelLocalMetricsDefault=()=>{};
 let arenaClock=null,swapPick=null,swapRoster='',gameUI=null,snap={code:'ABC234'},scanner=null,homeGeneration=0;
 ${app.slice(start,end)}
 return {setPhase,document};
`);
const p=create(TITLE);
for(const [phase,suffix] of [['home','Локальная стратегия'],['lobby','Лобби'],['game','Матч'],['over','Итоги'],['replay','Повтор']]){
 p.setPhase(phase);assert.equal(p.document.title,'SALTWARS · '+suffix);
}
console.log('PASS SALTWARS brand, canonical routes and static four-art menu composition without baked text');
