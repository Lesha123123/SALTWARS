import assert from 'node:assert/strict';
import {makeCombat} from '../web/combat.js';
const calls=[];
const c=new Proxy({}, {get(o,k){
 if(k in o)return o[k];
 return (...a)=>{assert(a.every(Number.isFinite),String(k));calls.push([k,...a]);};
}});
const scene=()=>{
 const src={e:{id:1,owner:4,kind:'tower',mod:'ridge',x:10,y:15},rendered:1,rx:10,ry:15};
 const dst={e:{id:2,owner:1,kind:'guard',x:12,y:15},rendered:1,rx:12,ry:15};
 return {renderEpoch:1,displayed:new Map([[1,src],[2,dst]]),actors:[src,dst],rules:{},faction:id=>id===4?'bastion':'forge'};
};
for(const minimal of [false,true]){
 const w=scene(),r=makeCombat(c);
 const fx={kind:'shot',from:1,target:2,at:100,ms:700,x:14,y:15};
 r.prepare(w,[fx],100,minimal);
 assert.equal(fx.ridge,true);
 // Last victim has left the lane before the next interpolation: spikes still
 // rise along the line delivered by the shot, not toward the unit's new pose.
 w.displayed.get(2).rx=12;w.displayed.get(2).ry=19;
 const pts=[];
 for(const at of [212,322,478,534]){
  calls.length=0;r.shots(w,[fx],at,0,0,100,100,minimal);
  assert(calls.some(([k,a,b])=>k==='translate'&&a===10&&b===15));
  assert(calls.some(([k,a])=>k==='rotate'&&a===0));
  assert(!calls.some(([k])=>k==='arc'||k==='drawImage'));
  const lineEnds=calls.filter(([k,x,y])=>k==='lineTo'&&y===0);
  assert(lineEnds.length);pts.push(Math.max(...lineEnds.map(p=>p[1])));
 }
 assert(pts[0]<pts[1]&&pts[1]<pts[2]&&pts[2]<=pts[3]&&pts[3]===4);
 const hidden={...fx,origin:undefined,hiddenOrigin:true};
 calls.length=0;r.prepare(w,[hidden],100,minimal);r.shots(w,[hidden],200,0,0,100,100,minimal);
 assert(!calls.some(([k])=>k==='translate'||k==='rotate'||k==='lineTo'));
 assert(calls.some(([k])=>k==='arc'));
}
console.log('PASS Full/Lite Ridge: one growing straight spine wave; actual endpoint stays fixed after enemy moves; hidden shooter never draws a line.');
