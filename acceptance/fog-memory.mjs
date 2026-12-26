import assert from 'node:assert/strict';
import {buildCells,buildPlacement,publicDepositMarker,depositMemoryText} from '../web/game.js';
import {applyDelta,validFogMemory} from '../web/net.js';
import {displayTerrain,fogOpacity,rememberedOreMarker} from '../web/game-world.js';
const w=154,n=w*w, at=(x,y)=>y*w+x;
const fill=(s,i,c)=>s.slice(0,i)+c+s.slice(i+1),open='.'.repeat(n);
const publicTerrain=fill(open,at(61,60),'#');
const unknown='?'.repeat(n), dark='0'.repeat(n);
const blank={w,h:w,terrain:unknown,publicTerrain,fog:dark,entities:[],events:[],scores:[],tick:1,deposits:[{x:45.5,y:46.5},{x:49.5,y:46.5}],oreMemory:[-1,0],baseSites:[{x:50.5,y:50.5}]};
assert(validFogMemory(blank));
assert.equal(displayTerrain(blank),publicTerrain);
const z={...blank,terrain:fill(unknown,at(61,60),'.'),fog:fill(dark,at(61,60),'1')};
assert.equal(displayTerrain(z)[at(61,60)],'.','remembered dynamic terrain overrides static');
assert.equal(fogOpacity(48,true),112);assert(fogOpacity(49,true)<fogOpacity(48,true));assert.equal(fogOpacity(50,true),0);assert.equal(fogOpacity(48,false),255);
assert.equal(rememberedOreMarker(blank.oreMemory,0,false,false),'remembered');
assert.equal(rememberedOreMarker(blank.oreMemory,1,false,false),'spent');
assert.equal(rememberedOreMarker(blank.oreMemory,1,true,true),'live');
assert.match(depositMemoryText(blank,0),/неизвестен/);assert.match(depositMemoryText(blank,1),/последней разведке.*исчерпана/);
assert.equal(publicDepositMarker(blank,{x:45.5,y:46.5},1),0);
assert.equal(publicDepositMarker(blank,{x:45.5,y:50.5},1),-1);
const rules={kinds:{depot:{radius:.69},ore:{radius:.71},relay:{radius:.59}}};
assert.equal(buildPlacement(blank,60.5,60.5,'depot',rules,[],1),'blocked','static rock blocks even before sight');
assert.equal(buildPlacement(blank,55.5,55.5,'depot',rules,[],1),'open','unknown clear static terrain allows preliminary plan');
assert(buildCells(blank,55.5,55.5,'depot',rules,[],1).every(c=>c.unknown&&!c.blocked));
assert.equal(buildPlacement({...blank,buildBlocked:at(55,55)+',1;'},55.5,55.5,'depot',rules,[],1),'blocked');
const memory={x:51.5,y:52.5,kind:'depot',owner:2};
const snap={phase:'game',round:1,viewRev:0,you:1,game:blank,players:[]};
const b=applyDelta(snap,1,{base:1,seq:2,t:2,om:[15,0],rb:[memory]},true,true,true);
assert.deepEqual(b.game.rememberedBuildings,[memory]);assert.deepEqual(b.game.oreMemory,[15,0]);assert.equal(b.game.publicTerrain,blank.publicTerrain);
const c=applyDelta(b,2,{base:2,seq:3,t:3},true,true,true);assert.deepEqual(c.game.rememberedBuildings,[memory]);assert.deepEqual(c.game.oreMemory,[15,0]);
const d=applyDelta(c,3,{base:3,seq:4,t:4,rb:[],om:[0,0]},true,true,true);assert.equal(d.game.rememberedBuildings,undefined);assert.deepEqual(d.game.oreMemory,[0,0]);
for(const g of [{...blank,publicTerrain:'?'},{...blank,oreMemory:[-2,0]},{...blank,oreMemory:[0]},{...blank,rememberedBuildings:[{...memory,id:3}]},{...blank,fog:fill(dark,at(51,52),'2'),rememberedBuildings:[memory]}])assert(!validFogMemory(g));
assert.throws(()=>applyDelta(c,3,{base:3,seq:4,t:4,rb:[{...memory,hp:1}]},true,true,true));
const legacy={...blank};delete legacy.publicTerrain;delete legacy.oreMemory;assert(validFogMemory(legacy));
assert.equal(buildPlacement(legacy,55.5,55.5,'depot',rules,[],1),'unseenSite','old replay stays old');

// Actual renderer loaded with an instrumented Canvas implementation. Verify
// no model is placed in displayed/selection, no old HQ pad strokes, and the
// exact same veil and memory in both quality editions.
const strokes=[],images=[],loads=[],ghosts=[];
const grad=()=>({addColorStop(){}});
class Canvas{
 constructor(){this.width=400;this.height=300; const self=this;
  this.ctx=new Proxy({canvas:self,createLinearGradient:grad,createRadialGradient:grad,createImageData:(w,h)=>({width:w,height:h,data:new Uint8ClampedArray(w*h*4)}),getImageData(x,y,w,h){return this.createImageData(w,h)},strokeRect(...a){strokes.push([this.strokeStyle,...a])},drawImage(...a){images.push(a)}},{get:(t,k)=>k in t?t[k]:()=>{}});
 }
 getContext(){return this.ctx}
}
class ImageMock{decode(){return Promise.resolve()}set src(url){this.url=url;this.naturalWidth=this.naturalHeight=1024;loads.push(this)}}
globalThis.Image=globalThis.HTMLImageElement=ImageMock;globalThis.document={createElement(){return new Canvas()}};
const {Battlefield}=await import('../web/game-world.js');
const board=new Battlefield(new Canvas(),new Canvas(),()=> '#97a8cc',()=> 'forge');
const actualDraw=board.drawBuilding;
board.drawBuilding=function(ctx,e,...args){if(e?.owner&&e.id===undefined)ghosts.push({owner:e.owner,kind:args[0],alpha:ctx.globalAlpha});return actualDraw.call(this,ctx,e,...args)};
const opts={now:1000,camera:{x:49,y:49,z:30},W:900,H:600,dpr:1,selected:new Set(),rules,you:1,effects:[],relation:()=>0,quality:'normal'};
const mini={W:200,H:200,dpr:1,camera:opts.camera,rules,you:1,relation:()=>0,selected:new Set(),effects:[],now:0,sceneW:900,sceneH:600};
for(const lite of [false,true]){
 board.setEdition(lite); board.set({...b.game,oreMemory:[15,0]},'dams',[],1000);
 for(const im of loads.splice(0))im.onload?.();
 ghosts.length=0;strokes.length=0;images.length=0;
 board.draw(opts);board.drawMini(mini);
 assert.equal(board.fogImage.data[4*at(50,50)+3],112);
 assert.equal(board.prevTerrain[at(61,60)],'#');
 assert.equal(board.displayed.size,0,'remembered structures/veins must stay outside actual actor registry');
 assert(ghosts.some(v=>v.owner===2&&v.kind==='depot'&&v.alpha<.6),'expected dark static enemy silhouette');
 assert(!strokes.some(v=>v[0]==='#e7e2ca'),'white base rectangle returned');
}
console.log('PASS public map and old fallback, preliminary build, hidden memory delta/validation, stock text, spent marker, Full/Lite renderer Canvas witness and no fake actors.');
