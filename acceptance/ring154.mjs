import assert from 'node:assert/strict';
import {readFile} from 'node:fs/promises';
import {routeSeatLimit,routeRosterHint,routeStartProblem,displayCatalog} from '../web/lore.js';
import {Battlefield,miniBounds} from '../web/game-world.js';
// Browser lobby consumes the true server catalogue descriptor: a fixed-size
// Ring has no extra hidden client gate. Legacy server hint remains valid.
const map={id:'ring',name:'Перевал',size:154,desc:'Авторитетное описание новых баз',formats:[{mode:'teams',players:[2,4,6,8]},{mode:'ffa',players:[2,3,4,5,6,7,8]}]};
assert.equal(routeSeatLimit('ring',map),8);assert.equal(routeSeatLimit('ring'),0);assert.equal(routeSeatLimit('quarry'),4);
for(const mode of ['teams','ffa'])for(let n=2;n<=8;n++){
 const seats=Array.from({length:n},(_,i)=>({team:i%2+1})),ok=mode==='ffa'||n%2===0;
 assert.equal(!routeRosterHint('ring',mode,n,true,map),ok);
 assert.equal(!routeStartProblem('ring',mode,'elimination',seats,map),ok);
}
assert(routeStartProblem('ring','teams','control',[{team:1},{team:1}],map));
assert.equal(routeStartProblem('ring','ffa','elimination',[{team:1},{team:2}]),'');
const mockCatalog={maps:[map],factions:[],kinds:{suppressor:{desc:''},observer:{desc:''},shield:{desc:''},relay:{desc:''}}};
assert.equal(displayCatalog(mockCatalog).maps[0].desc,map.desc);
assert.notEqual(displayCatalog({...mockCatalog,maps:[{...map,formats:undefined}]}).maps[0].desc,map.desc);
// Exercise actual optional marker validation and static same-tick delta
// preservation; missing field in every old Replay snapshot remains valid.
const net=await readFile(new URL('../web/net.js',import.meta.url),'utf8');
const decoder=net.replace(/^import[^\n]*\n/,'const takeMetric=()=>{},takeMetrics=()=>{},delay=()=>{};\n')+'\nexport {applyDelta,validBaseSites};';
const {validBaseSites,applyDelta}=await import('data:text/javascript;base64,'+Buffer.from(decoder).toString('base64'));
const oldGame={w:154,h:154,tick:24,fog:'0000',terrain:'????',entities:[],events:[],scores:[]};
const sites=[{x:76.5,y:17.5},{x:71.5,y:38.5}];
assert(validBaseSites(oldGame));assert(validBaseSites({...oldGame,baseSites:sites}));
assert(!validBaseSites({...oldGame,baseSites:[{...sites[0],owner:2}]}));
assert(!validBaseSites({...oldGame,baseSites:[{x:154,y:40}]}));
const snap={phase:'game',viewRev:0,players:[],host:1,game:{...oldGame,baseSites:sites}};
const delta=applyDelta(snap,1,{base:1,seq:2,t:25},false,false,false);
assert.deepEqual(delta.game.baseSites,sites);
// Invoke actual radar renderer with all unseen terrain and zero entities.
// A neutral HQ marker is just the same static outline, never an entity.
const rects=[],no=()=>{};
const ctx={setTransform:no,fillRect:no,drawImage:no,save:no,restore:no,beginPath:no,rect:no,clip:no,strokeRect(...args){assert(args.every(Number.isFinite));rects.push({args,ink:this.strokeStyle});}};
const b=Object.create(Battlefield.prototype);Object.assign(b,{mc:ctx,w:154,h:154,theme:{mini:'#000'},overview:{},fogPixels:{},baseSites:sites,deposits:[],objectives:[],prevFog:'0'.repeat(154*154),displayed:new Map(),color:()=>{throw new Error('marker attempted owner lookup')}});
const opts={W:200,H:200,dpr:1,camera:{x:77,y:77,z:26},rules:{},you:1,relation:()=>0,selected:new Set(),effects:[],now:0,sceneW:1000,sceneH:700};
b.drawMini(opts);
const a=miniBounds(200,200,154,154);
for(const p of sites)assert(rects.some(v=>v.ink==='#e7e2ca'&&Math.abs(v.args[0]-(a.x+a.s*p.x-3.1))<1e-8&&Math.abs(v.args[1]-(a.y+a.s*p.y-3.1))<1e-8));
rects.length=0;b.baseSites=undefined;b.drawMini(opts);assert(!rects.some(v=>v.ink==='#e7e2ca'),'old replay gained invented markers');
console.log('PASS Ring154 catalogue admission, static neutral radar marker under fog, optional old replay and same-tick delta; mock only.');
