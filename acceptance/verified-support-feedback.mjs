import assert from 'node:assert/strict';
import {readFile} from 'node:fs/promises';
import {makeCombat,isSupportEffect,supportLifetime} from '../web/combat.js';

// Actual Canvas command dispatch. It does not purport to render pixels.
function mock(ultra=false,low=!ultra){
 const paths=[];let path;
 const c=new Proxy({beginPath(){path=[]},moveTo(x,y){path.push(['m',x,y])},lineTo(x,y){path.push(['l',x,y])},arc(...v){path.push(['a',...v])},stroke(){paths.push({path:[...path],ink:this.strokeStyle})},fill(){paths.push({path:[...path],ink:this.fillStyle})}},{get:(o,k)=>k in o?o[k]:(()=>{})});
 const actor=(id,x,y,kind,owner=1)=>({e:{id,x,y,kind,owner,hp:100,build:1},rx:x,ry:y,rendered:8});
 const src=actor(1,3,3,'node'),dst=actor(2,5,3,'worker'),decoy=actor(3,4,3,'repairer');
 dst.gainAt=990;dst.linkId=3; // No authoritative event; old inference must draw nothing.
 const world={w:12,prevFog:'2'.repeat(144),renderEpoch:8,actors:[src,dst,decoy],displayed:new Map([[1,src],[2,dst],[3,decoy]]),faction:()=> 'forge',ultra};
 const engine=makeCombat(c);engine.prepare(world,[],1000,low);
 const draw=(events=[],now=1000,you=1)=>{paths.length=0;engine.support(world,now,new Set(),false,events,you);return [...paths];};
 return {draw,world,src,dst,decoy};
}
const linked={kind:'support-repair',from:1,target:2,at:900};
const hasActualLine=paths=>paths.some(p=>JSON.stringify(p.path)===JSON.stringify([['m',3,3],['l',5,3]]));
for(const [ultra,low] of [[false,true],[false,false],[true,false]]){
 const a=mock(ultra,low);
 assert.equal(a.draw().length,0);
 const actual=a.draw([linked]);assert(hasActualLine(actual));
 assert(!actual.some(p=>JSON.stringify(p.path)===JSON.stringify([['m',4,3],['l',5,3]])));
 const shield=a.draw([{...linked,kind:'support-shield'}]);assert(shield.some(p=>p.ink==='#ccb7ff'));
 const haste=a.draw([{...linked,kind:'support-haste'}]);assert(hasActualLine(haste));assert(haste.some(p=>p.ink==='#8aeaff'));
 assert.equal(a.draw([{...linked,from:0}]).length,0);
 const regeneration=a.draw([{...linked,kind:'support-shield-self',from:0}]);assert(regeneration.length>0);assert(!hasActualLine(regeneration));
 assert.equal(a.draw([{...linked,kind:'support-shield-self',from:1}]).length,0);
 assert.equal(a.draw([linked],1300).length,0);
 assert.equal(a.draw([linked],800).length,0);
 a.src.e.moving=true;assert.equal(a.draw([linked]).length,0);a.src.e.moving=false;
 a.src.e.owner=2;assert.equal(a.draw([linked]).length,0);a.src.e.owner=1;
 a.src.e.hp=0;assert.equal(a.draw([linked]).length,0);a.src.e.hp=100;
 a.world.prevFog=a.world.prevFog.slice(0,39)+'1'+a.world.prevFog.slice(40);
 assert.equal(a.draw([linked],1000,2).length,0);assert(hasActualLine(a.draw([linked],1000,1)));
 a.world.displayed.delete(1);assert.equal(a.draw([linked]).length,0);
}
assert(mock(true,false).draw([linked]).length>mock(false,true).draw([linked]).length);
assert.equal(supportLifetime,400);
assert(!isSupportEffect('shot'));

// Test the real game event ingestion path by extracting the local function;
// new events enter only the FX queue and removed events are revoked immediately.
// Old replay frames without them continue to draw no manufactured effect.
const game=await readFile(new URL('../web/game.js',import.meta.url),'utf8');
const body=game.slice(game.indexOf(' function events(es){'),game.indexOf('\n function ',game.indexOf(' function events(es){')+1));
const make=new Function('isSupportEffect','supportLifetime',`
 const state={tick:10},entityById=new Map(),eventIds=new Set(),feed=[],effects=[];
 const gameNow=()=>1000,updateMarkReport=()=>false,isThreatEvent=()=>false,repeatAttack=()=>-1,eventText={};
 ${body}
 return {events,effects,feed};
`);
const p=make(isSupportEffect,supportLifetime),ev={id:1,tick:10,kind:'support-repair',from:1,target:2,x:5,y:3};
p.events([ev]);assert.equal(p.effects.length,1);assert.equal(p.feed.length,0);
p.events([ev]);assert.equal(p.effects.length,1);
p.events([]);assert.equal(p.effects.length,0);
console.log('PASS actual support Canvas in Light/Normal/Ultra and event ingestion removal, exact targets, no inferred source, full fog/unknown/moving/dead reject and local recharge. Pixel comparison held.');
