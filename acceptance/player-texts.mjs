import {test} from 'node:test';
import assert from 'node:assert/strict';
import {displayedStats,displayedRequirements,playersSummary} from '../web/encyclopedia-present.js';
import {readFile} from 'node:fs/promises';
const stats=[
 ...['radius','foundationHP','foundationShield','queueSize','hz','autoAggro','specSight','size','equalPoints','refill','maxPlannedOrders','lineHalfWidth'].map(key=>({key,label:key,unit:'кл.'})),
 {key:'hp',label:'Здоровье',unit:'ед.'},{key:'time',label:'Базовое время',unit:'с'},
 {key:'range',label:'Базовая дальность',unit:'кл.'},{key:'speed',label:'Базовая скорость',unit:'кл./с'},
 {key:'sight',label:'Обзор до преград',unit:'кл.'},{key:'stationarySight',label:'Обзор на месте',unit:'кл.'},
 {key:'pulseSight',label:'Импульс',unit:'кл.'},{key:'afterSight',label:'После исследования',unit:'кл.'},
 {key:'afterStationarySight',label:'На месте после',unit:'кл.'},{key:'salvage',label:'Лом',unit:'соли'}
];
test('standalone legacy helper preserves useful-stat projection; no numeric mutation, single overview, meters, time by category, no salvage is Нет',()=>{
 const values=Object.fromEntries(stats.map(s=>[s.key,0]));
 Object.assign(values,{hp:10,time:14,range:1.45,speed:3.43,sight:10,stationarySight:13,pulseSight:14,afterSight:11,afterStationarySight:15});
 const entry=Object.freeze({category:'unit',faction:'prism',stats:Object.freeze(values)});const before=JSON.stringify(entry);
 const rows=displayedStats(entry,stats),by=Object.fromEntries(rows.map(r=>[r.key,r]));
 assert.equal(rows.length,6);
 assert.equal(by.range.value,'1,45 м');assert.equal(by.speed.value,'3,43 м/с');
 assert.equal(by.sight.value,'10 м, на месте 13 м, во время импульса 14 м; после исследования 11 м, на месте 15 м');
 assert.equal(by.time.label,'Время производства');assert.equal(by.salvage.value,'Нет');
 for(const [category,role,faction,label]of [['building','','forge','Время строительства'],['unit','','bastion','Время выращивания'],['research','Эволюция','bastion','Время эволюции'],['research','Исследование','prism','Время исследования']]){
  assert.equal(displayedStats({category,role,faction,stats:{time:18}},stats)[0].label,label);
 }
 assert.equal(JSON.stringify(entry),before);
 assert.deepEqual(displayedStats({category:'research',stats:{afterSight:11,afterStationarySight:15}},stats),[{key:'sight',label:'Обзор после исследования',value:'11 м, на месте 15 м'}]);
});
test('standalone legacy helper projects extra requirements; map player counts honestly reflect supported modes',()=>{
 const entry={producers:['bastion:hq'],requirements:[{entryId:'bastion:hq',text:'Личинка'},{entryId:'bastion:yard',text:'Нужен Яйцеклад'}]};
 assert.deepEqual(displayedRequirements(entry),[entry.requirements[1]]);
 assert.equal(playersSummary([{mode:'teams',players:[2,4] }]),'Игроки: 2 или 4. Только команды');
 assert.equal(playersSummary([{mode:'teams',players:[2,4]},{mode:'ffa',players:[2,3,4]}]),'Игроки: 2–4. Команды: 1×1 или 2×2');
 assert.equal(playersSummary([{mode:'teams',players:[2,4,6,8]},{mode:'ffa',players:[2,3,4,5,6,7,8]}]),'Игроки: 2–8');
});
test('live view and offline build use the same presentation; source guide points to current mechanic',async()=>{
 const js=await readFile(new URL('../web/encyclopedia.js',import.meta.url),'utf8');
 const pack=await readFile(new URL('../packaging/encyclopedia.py',import.meta.url),'utf8');
 const game=await readFile(new URL('../web/game.js',import.meta.url),'utf8');
 const app=await readFile(new URL('../web/app.js',import.meta.url),'utf8');
 assert(js.includes('const shown=presentedStats(entry,data.stats)'));assert(js.includes('const ls=presentedStats(entry,data.stats),rs=presentedStats(target,data.stats)'));
 assert(js.includes('function mapPlayerRows(map)')&&js.includes('function techRequirements(entry)'));
 assert(pack.includes("def module_graph():")&&pack.includes('entry = visit("encyclopedia.js")'));
 assert(pack.includes("modules, js = module_graph()")&&pack.includes("data_url(visit("));
 assert(!/from\s*['"]\.\/encyclopedia-present\.js['"]/.test(js));
 assert(game.includes('Сдавайте груз только в своё готовое главное здание'));
 assert(game.includes('После гибели Матки свободные личинки живут ещё 15 с'));
 assert(game.includes('На паузе новые приказы не принимаются'));
 assert(!app.includes('Склад сокращает путь'));
});
