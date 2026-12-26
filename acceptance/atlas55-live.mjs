// Narrow non-browser regression checks for actual presentation functions and canonical export.
import assert from 'node:assert/strict';
import {readFileSync,statSync} from 'node:fs';
import {join,dirname} from 'node:path';
import {fileURLToPath} from 'node:url';
import vm from 'node:vm';
import {atlasCatalogMatches} from '../web/atlas-nav.js';
const root=join(dirname(fileURLToPath(import.meta.url)),'..');
const canonical=JSON.parse(readFileSync(process.argv[2],'utf8'));
const js=readFileSync(join(root,'web/encyclopedia.js'),'utf8');
const media=readFileSync(join(root,'web/atlas-media.js'),'utf8');
const entries=new Map(canonical.entries.map(e=>[e.id,e])),factions=new Map(canonical.factions.map(f=>[f.id,f]));
function between(a,b){const i=js.indexOf(a),j=js.indexOf(b,i);assert(i>=0&&j>i);return js.slice(i,j);}
const context=vm.createContext({URLSearchParams,entries,factions,location:{hash:''},route:{},history:{state:null,replaceState(next,_,hash){this.state=next;if(hash)context.location.hash=hash;}},data:canonical,Intl,document:{getElementById(){return null;}}});
vm.runInContext(between('function href(', 'const isEvolution')+between('const isEvolution','const catalogType')+between('const visibleUnitStats','function showStats')+between('function atlasTreeGraph','function atlasOverview'),context);
const getRoute=()=>vm.runInContext('parseRoute()',context);
context.location.hash='#entry=bastion%3Anurse&scope=all';let route=getRoute();assert.equal(route.item.id,'bastion:nurse');assert.equal(route.faction,undefined);
context.route={faction:factions.get('bastion')};context.location.hash=vm.runInContext("href('', 'bastion:nurse')",context);assert.equal(getRoute().faction.id,'bastion');
context.route={};context.location.hash='#entry=bastion%3Anurse&scope=all';assert.equal(getRoute().faction,undefined);
context.location.hash='#entry=deleted&scope=bastion';route=getRoute();assert.equal(route.faction.id,'bastion');assert.equal(route.item,null);assert.equal(route.removed,true);
const stats=(id)=>vm.runInContext(`publicStats(entries.get(${JSON.stringify(id)}),data.stats)`,context);
const larva=stats('bastion:bastion_larva'),cocoon=stats('bastion:bastion_cocoon');
assert.equal(larva.find(x=>x.key==='hp').value,24);assert.equal(larva.find(x=>x.key==='armor').value,14);assert.equal(larva.find(x=>x.key==='orphanLifetime').value,15);
assert.equal(cocoon.find(x=>x.key==='hp').value,36);assert.equal(cocoon.find(x=>x.key==='armor').value,16);
for(const body of [larva,cocoon])assert(!body.some(x=>['cost','time','pop','foundationHP','radius','damage'].includes(x.key)));
// New bodies appear in the existing generic tree, not duplicate manual nodes.
const edges=vm.runInContext("atlasTreeGraph(data.entries.filter(x=>x.faction==='bastion'))",context);
assert(edges.some(x=>x.from==='bastion:hq'&&x.to==='bastion:bastion_larva'));
assert(edges.some(x=>x.from==='bastion:bastion_larva'&&x.to==='bastion:bastion_cocoon'));
assert.equal(new Set(edges.map(x=>x.from+'|'+x.to)).size,edges.length);
const index=vm.runInContext(media.replace('export const atlasMedia','const atlasMedia')+';atlasMedia;',context);
// All desktop Atlas modes must resolve the approved art index, no Lite mobile
// aliasing. Execute the actual selector from live source against all modes.
for(const lite of [false,true])for(const staticMode of [false,true]){
 const ctx=vm.createContext({originalAtlasMedia:index,lite,staticMode});
 const chosen=vm.runInContext(between('const atlasMedia=', '// Presentation-only prototypes')+';atlasMedia;',ctx);
 assert.equal(chosen,index,'Atlas must use full original art in every mode');
}
const sceneCSS=readFileSync(join(root,'web/atlas-scene.css'),'utf8');
assert(/@media\(prefers-reduced-motion:reduce\)[\s\S]*?race-scene-front-light[^{}]*\{animation:none!important/.test(sceneCSS));
assert(/html\.lite :is\(\.race-scene-light,\.race-scene-front-light\)[^{}]*\{animation:none!important/.test(sceneCSS));
assert.equal(Object.keys(index).length,71);assert.equal(new Set(Object.values(index).map(x=>x.poster)).size,70);assert(index['bastion:bastion_larva']&&index['bastion:bastion_cocoon']);
// Ten exact current evolution stable IDs. Nine new posters and the shared
// already-approved carrier; no stale legacy glut/stomach aliases.
const evolutions=['mother','queen','hatch','flesh','carrier','uterus','ridge','stinger','tumors','overgrowth'];
for(const key of evolutions){const id='bastion:'+key;assert.equal(entries.get(id).category,'research');assert.equal(entries.get(id).role,'Эволюция');
 const revisions={queen:2,hatch:3,flesh:3,ridge:4,stinger:2};
 const filename=key==='carrier'?'cinematic-bastion-bastion_carrier-v1.webp':`cinematic-bastion-${key}-evolution-v${revisions[key]||1}.webp`;
 assert.equal(index[id].poster,'./assets/atlas/'+filename);assert.equal(index[id].views.length,0);
}
assert.equal(index['bastion:carrier'].poster,index['bastion:bastion_carrier'].poster);
const duplicatePosters=new Map();for(const [id,m] of Object.entries(index)){const previous=duplicatePosters.get(m.poster)||[];duplicatePosters.set(m.poster,[...previous,id]);}
assert.deepEqual([...duplicatePosters.values()].filter(ids=>ids.length>1).map(ids=>ids.sort()),[['bastion:bastion_carrier','bastion:carrier']]);
for(const [id,value] of Object.entries(index)){assert(entries.has(id));assert(/^\.\/assets\/atlas\/[-a-z0-9_]+\.webp$/.test(value.poster));assert(statSync(join(root,'web',value.poster)).isFile());}
assert(js.includes("fetch(catalogURL)")&&js.includes("staticMode&&embedded")&&js.includes("'/api/encyclopedia'"));
const filters=canonical.entries.map(entry=>({entry,haystack:[entry.name,entry.role].join(' ').toLocaleLowerCase('ru').replaceAll('ё','е')}));
assert(atlasCatalogMatches(filters,{scope:'bastion',query:'Трутень',category:'unit'}).some(e=>e.id==='bastion:nurse'));
assert(atlasCatalogMatches(filters,{scope:'forge',query:'Трутень',category:'unit'}).every(e=>e.faction==='forge'));
assert(atlasCatalogMatches(filters,{scope:'',query:'Трутень',category:'all'}).some(e=>e.id==='bastion:nurse'));
assert(js.includes('function compareEntry(')&&js.includes('atlasCatalogMatches(searchIndex'));
// Player display gate against current canonical text/values; same displayed rows
// function is used by cards, highlights, modes and comparisons.
const project=(fn,item)=>{context.testItem=item;return vm.runInContext(`${fn}(testItem,data.stats)`,context);};
const hidden=new Set(['autoAggro','specSight','foundationHP','foundationShield','radius','queueSize','maxPlannedOrders','hz','size','equalPoints','refill','lineHalfWidth','stationarySight','pulseSight','afterSight','afterStationarySight']);
const sightFields=['sight','stationarySight','pulseSight','afterSight','afterStationarySight'];
for(const entry of [...canonical.entries,...canonical.modes,...canonical.maps]){
 const raw=project('publicStats',entry),shown=project('presentedStats',entry);
 assert.equal(raw.every(r=>Object.is(r.value,entry.stats[r.key])),true,entry.id+' raw mutation');
 assert.equal(shown.every(r=>!hidden.has(r.key)),true,entry.id+' technical row leaked');
 assert.equal(shown.filter(r=>r.key==='sight').length,sightFields.some(k=>entry.stats[k]!=null)?1:0,entry.id+' sight row count');
 assert.equal(shown.filter(r=>r.key!=='sight').every(r=>Object.is(r.value,entry.stats[r.key])),true,entry.id+' numeric projection mutation');
}
const row=(id,key)=>project('presentedStats',entries.get(id)).find(r=>r.key===key);
assert.equal(row('prism:observer','sight').value,'В движении 10 м, на месте 13 м; после исследования: в движении 11 м, на месте 15 м');
assert.equal(row('drift:lab','sight').value,'10 м, во время импульса 13 м');
assert.equal(row('prism:deep_sight','sight').value,'После исследования: в движении 11 м, на месте 15 м');
assert.equal(row('bastion:worker','time').label,'Время выращивания');
assert.equal(row('bastion:bastion_pair','time').label,'Время выращивания');
assert.equal(row('forge:worker','time').label,'Время производства');
assert.equal(row('prism:siphon','time').label,'Время строительства');
assert(!row('prism:gate','time'));
assert.equal(vm.runInContext("statText({key:'salvage',value:0,unit:'соли'})",context),'Нет');
assert.equal(vm.runInContext('statText(undefined)',context),'—');
for(const entry of [...canonical.entries,...canonical.factions,...canonical.modes,...canonical.maps]){
 for(const [fn,key] of [['publicDescription','desc'],['publicAvailability','availability'],['publicRole','role']]){
  assert.equal(project(fn,entry),(entry[key]||'').trim(),entry.id+' stale rewrite '+key);
 }
 const present=project('visibleMechanics',entry);
 const source=(entry.mechanics||[]).filter(m=>!(entry.formats&&/^Размер от\s/i.test(m.title))&&!(m.title==='Условия'&&m.desc&&m.desc===entry.availability));
 assert.equal(JSON.stringify(present),JSON.stringify(source),entry.id+' mechanic rewrite');
}

for(const id of ['bastion:mother','bastion:queen','bastion:ridge','bastion:stinger']){
 const e=entries.get(id),display=project('displayAvailability',e);
 assert(display.includes('70%')&&display.includes('необратим'),'essential evolution condition '+id);
 assert(!display.includes('Требуется готовый Мутатор.'),'linked requirement duplicated '+id);
}
assert(project('publicDescription',entries.get('bastion:mother')).includes('до шести личинок'),'mother capacity');
assert(project('visibleMechanics',factions.get('bastion')).some(m=>m.desc.includes('Уже оплаченные проекты Матки продолжаются во время её эволюции.')),'paid projects remain during evolution');
const repair=project('publicDescription',entries.get('forge:field_repair'));
assert(repair.includes('7 здоровья')&&repair.includes('вместо 4')&&repair.includes('Залп'),'field repair exact effect and unlock');
assert(project('displayMechanics',entries.get('prism:deep_sight')).some(m=>m.desc.includes('Скалы по-прежнему перекрывают видимость.')),'keep unique sight exception');
assert(project('displayMechanics',entries.get('forge:node')).some(m=>m.desc.includes('3 здоровья в секунду')&&m.desc.includes('4 м')&&m.desc.includes('не складывается')),'automatic repair rate, range and no stacking');

const siphon=entries.get('prism:siphon');const sip=project('publicAvailability',siphon);
for(const part of ['свой готовый Исток','неистощённую видимую жилу','Площадка вокруг жилы тоже должна быть видна и свободна','бесплатно строит один Сифон','Повторный Исток'])assert(sip.includes(part),part);
for(const id of ['bastion:queen','bastion:mother'])assert(project('publicAvailability',entries.get(id)).includes('70%'));
const orphanReq=project('techRequirements',entries.get('bastion:worker'));
assert(orphanReq.some(r=>r.text.includes('15 с')&&r.entryId==='bastion:hq'));
assert(project('techRequirements',entries.get('bastion:bastion_pair')).some(r=>r.entryId==='bastion:bastion_symbiosis'));
assert(project('techRequirements',entries.get('forge:heavy')).some(r=>r.entryId==='forge:lab'&&r.text.includes('Военкомат')));
assert.equal(project('techRequirements',entries.get('forge:hq')).length,0);
for(const map of canonical.maps){const rows=project('mapPlayerRows',map);assert.equal(rows.length,1);assert(rows[0].startsWith('Игроки: '));}
assert(!js.includes('atlasLegacyMechanics')&&!js.includes('Пузо оставляет соль')&&!js.includes('Муравей тратит часть здоровья'));
assert(js.includes('const shown=presentedStats(entry,data.stats)')&&js.includes('const ls=presentedStats(entry,data.stats),rs=presentedStats(target,data.stats)'));
console.log('PASS actual pure functions: explicit race scope, removed route, physical body stats, unique tree edges, exact-ID media, lazy paths, canonical text/mechanics, complete Siphon/evolution/orphan rules, one sight row (including distinct ranges), hidden technical fields, factual map player counts. No DOM/browser rendering claimed.');
