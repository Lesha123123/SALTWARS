import assert from 'node:assert/strict';
import {readFile} from 'node:fs/promises';
import {TITLE,VERSION} from '../web/lore.js';

assert.equal(TITLE,'Кальд');
assert.equal(VERSION,'4.0.0');
const load=path=>readFile(new URL('../'+path,import.meta.url),'utf8');
const [app,index,mark,atlas]=await Promise.all([
 load('web/app.js'),load('web/index.html'),load('web/assets/kald-wordmark.svg'),load('web/encyclopedia.html')
]);
assert(index.includes('<title>Кальд · Локальная стратегия</title>'));
assert.equal([...app.matchAll(/src="\/assets\/kald-wordmark\.svg" alt="\$\{TITLE\}"/g)].length,2);
assert(!app.includes('src="/assets/wordmark.svg"'));
assert(mark.includes('viewBox="0 0 354 96"')&&mark.includes('<title>Kald</title>'));
assert.deepEqual([...mark.matchAll(/<path id="([A-Z])"/g)].map(m=>m[1]),['K','A','L','D']);
assert(atlas.includes('src="./assets/wordmark.svg"')); // legacy atlas remains independently controlled
// Exercise the exact title-setting code for every ordinary app route.
const start=app.indexOf('function setPhase(phase) {'),end=app.indexOf('// Pick once per page load.',start);
assert(start>=0&&end>start);
const create=new Function('TITLE',`
 const app={dataset:{phase:'loading'},replaceChildren(){}},guide={open:false};
 const document={documentElement:{}};
 const resetMatchFreshness=()=>{},notice=()=>{},cancelLocalMetricsDefault=()=>{};
 let arenaClock=null,swapPick=null,swapRoster='',gameUI=null,snap={code:'ABC234'};
 ${app.slice(start,end)}
 return {setPhase,document};
`);
const p=create(TITLE);
for(const [phase,suffix] of [['home','Локальная стратегия'],['room','Комната ABC234'],['game','Матч'],['over','Итоги'],['replay','Повтор']]){
 p.setPhase(phase);assert.equal(p.document.title,'Кальд · '+suffix);
}
console.log('PASS game branding: home, room, match, results, replay; Russian titles, KALD vector; legacy atlas untouched.');
