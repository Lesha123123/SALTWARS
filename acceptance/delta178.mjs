import assert from 'node:assert/strict';
import {readFile} from 'node:fs/promises';
import {routeSeatLimit,routeRosterHint,routeStartProblem} from '../web/lore.js';
import {Battlefield,miniBounds} from '../web/game-world.js';
const map={id:'delta',name:'Разлом',size:178,formats:[{mode:'teams',players:[2,4,6,8]},{mode:'ffa',players:[2,3,4,5,6,7,8]}]};
assert.equal(routeSeatLimit('delta',map),8);
assert.equal(routeSeatLimit('delta'),0); // historic server had the generic radial lobby
for(const mode of ['teams','ffa'])for(let n=2;n<=8;n++){
 const seats=Array.from({length:n},(_,i)=>({team:i%2+1})),ok=mode==='ffa'||n%2===0;
 assert.equal(!routeRosterHint('delta',mode,n,true,map),ok);
 assert.equal(!routeStartProblem('delta',mode,'elimination',seats,map),ok);
}
assert(routeStartProblem('delta','teams','control',[{team:1},{team:1}],map));
const net=await readFile(new URL('../web/net.js',import.meta.url),'utf8');
const decoder=net.replace(/^import[^\n]*\n/,'const takeMetric=()=>{},takeMetrics=()=>{},delay=()=>{};\n')+'\nexport {applyDelta,validBaseSites};';
const {validBaseSites,applyDelta}=await import('data:text/javascript;base64,'+Buffer.from(decoder).toString('base64'));
const oldGame={w:178,h:178,tick:24,fog:'0000',terrain:'????',entities:[],events:[],scores:[]};
const pairs=[[88.5,19.5,88.5,37.5],[138.5,39.5,125.5,52.5],[158.5,88.5,140.5,88.5],[138.5,138.5,125.5,125.5],[89.5,158.5,89.5,140.5],[39.5,138.5,52.5,125.5],[19.5,89.5,37.5,89.5],[39.5,39.5,52.5,52.5]];
const sites=[...pairs.map(([x,y])=>({x,y})),...pairs.map(([a,b,x,y])=>({x,y}))];
assert(validBaseSites(oldGame));assert(validBaseSites({...oldGame,baseSites:sites}));
assert(!validBaseSites({...oldGame,baseSites:[{...sites[0],owner:2}]}));
const snap={phase:'game',viewRev:0,players:[],host:1,game:{...oldGame,baseSites:sites}};
assert.deepEqual(applyDelta(snap,1,{base:1,seq:2,t:25},false,false,false).game.baseSites,sites);
const rects=[],no=()=>{};
const ctx={setTransform:no,fillRect:no,drawImage:no,save:no,restore:no,beginPath:no,rect:no,clip:no,strokeRect(...args){assert(args.every(Number.isFinite));rects.push({args,ink:this.strokeStyle});}};
const b=Object.create(Battlefield.prototype);Object.assign(b,{mc:ctx,w:178,h:178,theme:{mini:'#000'},overview:{},fogPixels:{},baseSites:sites,deposits:[],objectives:[],prevFog:'0'.repeat(178*178),displayed:new Map(),color:()=>{throw new Error('marker attempted owner lookup')}});
const opts={W:200,H:200,dpr:1,camera:{x:89,y:89,z:26},rules:{},you:1,relation:()=>0,selected:new Set(),effects:[],now:0,sceneW:1000,sceneH:700};
b.drawMini(opts);
const a=miniBounds(200,200,178,178);
for(const p of sites)assert(rects.some(v=>v.ink==='#e7e2ca'&&Math.abs(v.args[0]-(a.x+a.s*p.x-3.1))<1e-8&&Math.abs(v.args[1]-(a.y+a.s*p.y-3.1))<1e-8));
rects.length=0;b.baseSites=undefined;b.drawMini(opts);assert(!rects.some(v=>v.ink==='#e7e2ca'),'old replay gained invented markers');
console.log('PASS Delta178 authoritative catalogue, all 16 map markers during complete fog with no owner lookup; old optional field + delta preservation. Node mock only.');
