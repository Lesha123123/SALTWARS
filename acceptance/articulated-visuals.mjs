import assert from 'node:assert/strict';
import {readFileSync} from 'node:fs';
import {makeCombat} from '../web/combat.js';
import {gunKind,towerHeading,towerMuzzles,heavyMuzzles,walkFrame,movingPartPhase} from '../web/articulated-visual.js';
const calls=[];
const context=new Proxy({}, {get:(o,k)=>k in o?o[k]:(...v)=>{assert(v.every(Number.isFinite),String(k));calls.push([k,...v]);}});
const scene=(kind,house='forge',mod=undefined)=>{
 const src={e:{id:1,owner:1,kind,mod,x:10,y:15,hp:100,build:1},rx:10,ry:15,rendered:1,turn:.3};
 const dst={e:{id:2,owner:2,kind:'guard',x:12,y:15},rx:12,ry:15,rendered:1};
 const r=kind==='tower'?.75:.57, frame={x:10,y:15-.08*r,size:r*2.41};
 return {src,dst,frame,r,world:{displayed:new Map([[1,src],[2,dst]]),renderEpoch:1,actors:[src,dst],faction:()=>house,
  visualRadius:()=>r,mountedFrame:()=>frame,articulatedReady:()=>true,rules:{}}};
};
for(const low of [false,true]){
 for(const kind of ['tower','heavy'])for(let d=0;d<8;d++){
  const {world,src,dst,frame,r}=scene(kind),engine=makeCombat(context);
  const a=d*Math.PI/4,fx={kind:'shot',from:1,target:2,at:100,ms:700,x:10+4*Math.cos(a),y:15+4*Math.sin(a)};
  engine.prepare(world,[fx],100,low);
  assert.equal(fx.articulated,kind);assert.equal(src.turn,.3,'stationary chassis heading unchanged');
  assert.equal(towerHeading(src.visualGunAngle),d);
  const want=kind==='tower'?towerMuzzles(frame,d):heavyMuzzles(10,15,r,a);
  assert.equal(fx.muzzles.length,2);
  for(let j=0;j<2;j++){
   assert(Math.abs(fx.muzzles[j].x-want[j].x)<1e-8);
   assert(Math.abs(fx.muzzles[j].y-want[j].y)<1e-8);
  }
  // First rendered outgoing ray begins at the same projected muzzle, even
  // if the visible victim has since moved. Cheap mode preserves origins.
  dst.rx=35;dst.ry=71;
  calls.length=0;engine.shots(world,[fx],100,0,0,100,100,true);
  assert(calls.some(([k,x,y])=>k==='moveTo'&&x===want[0].x&&y===want[0].y));
  src.rendered=0;calls.length=0;engine.shots(world,[fx],160,0,0,100,100,low);
  assert(!calls.some(([k])=>k==='lineTo'||k==='rotate'||k==='translate'),'hidden shooter direction');
  assert(calls.some(([k])=>k==='arc'));
  const hidden={kind:'shot',from:1,target:2,at:200,ms:700,x:18,y:21,hiddenOrigin:true};
  src.rendered=1;const orig=src.visualGunAngle;engine.prepare(world,[hidden],200,low);
  assert.equal(hidden.articulated,undefined);assert.equal(src.visualGunAngle,orig);
 }
 // Stinger single needle never uses the ridge wave code or follows a moving victim.
 const {world,dst}=scene('tower','bastion','stinger'),engine=makeCombat(context);
 const fx={kind:'shot',from:1,target:2,at:100,ms:700,x:14,y:15};
 engine.prepare(world,[fx],100,low);assert(fx.stinger&&!fx.ridge);dst.rx=50;dst.ry=40;
 calls.length=0;engine.shots(world,[fx],240,0,0,100,100,low);
 assert(calls.some(([k,x,y])=>k==='translate'&&x>10&&x<14&&y===15));
 assert(calls.some(([k])=>k==='closePath'));
}
assert.equal(gunKind('forge','guard'),'','Strelok model/weapon stays unchanged');
assert.deepEqual([0,135,270,405].map(n=>walkFrame(n,true,0)),[0,1,2,3]);
assert.equal(walkFrame(1000,false,1),-1);
assert.notEqual(movingPartPhase(100,1),movingPartPhase(220,1));
for(const f of ['articulated','ostov-walk','evolution-organs']){
 const b=readFileSync(new URL('../web/assets/visual/'+f+'.webp',import.meta.url));
 assert(b.subarray(0,4).toString()==='RIFF'&&b.subarray(8,12).toString()==='WEBP');
 assert(b.length<200000, f+' reasonably sized shared asset');
}
console.log('PASS 8 headings × both weapons × Full/Lite; exact two visible muzzle origins, frozen impact, no hidden direction, Strelok untouched, distinct Stinger, 4-phase walking, bounded shared illustrations.');
