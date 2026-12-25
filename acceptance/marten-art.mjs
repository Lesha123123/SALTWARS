import assert from 'node:assert/strict';
import {Battlefield,irisVisualRise} from '../web/game-world.js';
import {hullSlot} from '../web/faction-visual.js';

// The cold in-game sprite() path, then Normal and Ultra via the real paintHull.
const canvases=[],images=[];
const context=()=>new Proxy({calls:[]},{get(o,k){
 if(k in o)return o[k];
 return (...a)=>{if(a.some(v=>typeof v==='number'&&!Number.isFinite(v)))throw Error('non-finite '+String(k));o.calls.push([k,...a]);};
}});
globalThis.document={createElement(type){
 assert.equal(type,'canvas');const c={ctx:context(),getContext(){return this.ctx}};canvases.push(c);return c;
}};
globalThis.Image=class{
 set src(v){this.url=v;const ultra=v.includes('ultra');this.naturalWidth=ultra?768:448;this.naturalHeight=ultra?576:336;images.push(this)}
 decode(){return Promise.resolve()}
};
const board=Object.create(Battlefield.prototype);board.sprites=new Map();board.ultraSheets=new Map();board.lite=false;
const target=context();
for(const [kind,slot] of Object.entries({heavy:1,scout:4,bulwark:8,suppressor:11})){
 assert.equal(hullSlot('forge',kind),slot);assert.equal(irisVisualRise('forge',kind,.47),0);
 const cold=board.sprite(kind,'forge',false),calls=cold.ctx.calls;
 assert.equal(board.sprite(kind,'forge',false),cold);assert.equal(calls.filter(v=>v[0]==='save').length,calls.filter(v=>v[0]==='restore').length);assert(calls.length>=55);
}
for(const ultra of [false,true]){
 board.ultra=ultra;board.paintHull(target,'heavy','forge',0,0,96,false);
 for(const img of images){img.onload?.()} await Promise.resolve();await Promise.resolve();
 for(const kind of ['heavy','suppressor','bulwark','scout']){
  board.paintHull(target,kind,'forge',0,0,72,false);
  const a=target.calls.at(-1),slot=hullSlot('forge',kind),cell=ultra?192:112;
  assert.equal(a[0],'drawImage');assert(a[1].url.endsWith((ultra?'ultra-':'')+'forge.png'));
  assert.deepEqual(a.slice(2),[slot%4*cell,Math.floor(slot/4)*cell,cell,cell,0,0,72,72]);
 }
}
console.log('PASS Marten cold/Normal/Ultra drawing routes, per-kind slot and zero elevation. Canvas calls only.');
