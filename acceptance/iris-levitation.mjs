import assert from 'node:assert/strict';

// The real Canvas renderer is dispatched with a strict numeric context.
// This does NOT paint pixels or measure a browser. It detects missing body
// coordinates (including atlas loading/fallback and rotation cache paths).
let activeTag=null,serial=0;
const images=[],calls=[];
class MockContext {
 constructor(canvas){this.canvas=canvas;this.globalAlpha=1;this.stack=[];}
 record(name,args){
  for(const v of args)assert(Number.isFinite(v),`${activeTag??'world'} ${name}: non-finite argument ${v}`);
  if(this.canvas.main||this.canvas.mini)calls.push({tag:activeTag,name,args:[...args],target:this.canvas.main?'main':'mini'});
 }
 drawImage(img,...args){assert(img&&[2,4,8].includes(args.length),'invalid image draw');this.record('drawImage',args);if(this.canvas.main||this.canvas.mini)calls.at(-1).img=img;}
 createImageData(w,h){this.record('imageData',[w,h]);return {data:new Uint8ClampedArray(w*h*4),width:w,height:h};}
 getImageData(x,y,w,h){this.record('getImageData',[x,y,w,h]);return this.createImageData(w,h);}
 putImageData(img,x,y){this.record('putImageData',[x,y]);}
 createRadialGradient(...args){this.record('gradient',args);return {addColorStop(n){assert(Number.isFinite(n))}};}
 createLinearGradient(...args){return this.createRadialGradient(...args);}
 save(){this.stack.push(this.globalAlpha);}
 restore(){assert(this.stack.length>0,'unbalanced restore');this.globalAlpha=this.stack.pop();}
 beginPath(){this.lastEllipse=null;} closePath(){} fill(){} stroke(){if(this.lastEllipse){this.record('ellipseStroke',this.lastEllipse);if(this.canvas.main||this.canvas.mini)Object.assign(calls.at(-1),{ink:this.strokeStyle,width:this.lineWidth});}} clip(){} resetTransform(){}
 setLineDash(a){this.record('dash',a);}
 ellipse(x,y,rx,ry,angle,start,end){assert(rx>=0&&ry>=0);this.lastEllipse=[x,y,rx,ry,angle,start,end];this.record('ellipse',this.lastEllipse);}
 arc(x,y,r,start,end){assert(r>=0);this.record('arc',[x,y,r,start,end]);}
}
for(const method of ['setTransform','transform','translate','rotate','scale','moveTo','lineTo','quadraticCurveTo','bezierCurveTo','rect','fillRect','clearRect','strokeRect'])MockContext.prototype[method]=function(...args){this.record(method,args);};
class MockCanvas {
 constructor(){this.id=++serial;this.width=300;this.height=150;this.ctx=new MockContext(this);}
 getContext(){return this.ctx;}
}
class MockImage {
 set src(v){this.url=v;const name=v.split('/').at(-1);[this.naturalWidth,this.naturalHeight]=name.startsWith('ultra-')?(name.includes('neutral')?[384,192]:[768,576]):name==='sites.png'?[120,80]:name==='growth.png'?[80,80]:name==='neutral.png'?[224,112]:[448,336];images.push(this);}
 decode(){return Promise.resolve();}
}
globalThis.Image=MockImage;globalThis.HTMLImageElement=MockImage;
globalThis.document={createElement(type){assert.equal(type,'canvas');return new MockCanvas();}};
async function loaded(){for(const img of images.splice(0))img.onload?.();await Promise.resolve();await Promise.resolve();}
const {Battlefield,buildings,mobiles,irisVisualRise,miniBounds}=await import('../web/game-world.js');
// Radii from the accepted Iris roster; actual draw dispatch uses Rules radius.
const kinds={hq:1.25,yard:.87,depot:.69,tower:.66,node:.77,lab:.81,siphon:.71,worker:.26,scout:.30,guard:.35,heavy:.47,pulse:.29,observer:.28,star:.33};
const rules={kinds:Object.fromEntries(Object.entries(kinds).map(([k,radius])=>[k,{radius}])),sites:{prism:{siphon:{radius:.71}}}};
const roster=Object.keys(kinds).map((kind,i)=>({id:i+1,kind,x:3.5+(i%7)*4,y:4.5+Math.floor(i/7)*4,owner:1,hp:100,maxHp:100,shield:10,maxShield:10,build:1,action:'idle'}));
assert.equal(roster.length,14);
for(const e of roster){const r=kinds[e.kind],h=irisVisualRise('prism',e.kind,r);assert(h>=.5*r&&h<r,`reasonable low rise: ${e.kind}`);for(const f of ['forge','drift','bastion',null])assert.equal(irisVisualRise(f,e.kind,r),0);}
assert.equal(irisVisualRise('prism','ore',.71),0);assert.equal(irisVisualRise('prism','relay',.59),0);assert.equal(irisVisualRise('prism','worker',undefined),0);
const surface=new MockCanvas(),mini=new MockCanvas();surface.main=true;surface.width=1260;surface.height=940;mini.mini=true;
const board=new Battlefield(surface,mini,()=> '#94b0cf',id=>id===1||id===3?'prism':id===4?'bastion':'forge');board.rules=rules;
// No unrelated terrain image/performance test. The actual set/actor draw,
// including preview, footprint clip, body caches and radar, remains in use.
board.drawGround=()=>{};
const dispatch=[],cached=[];
const drawDrone=board.drawDrone.bind(board),drawBuilding=board.drawBuilding.bind(board),cache=board.cachedBody.bind(board);
board.drawDrone=(c,m,x,y,r,...tail)=>{dispatch.push([m.e.id,m.e.kind,x,y,r]);activeTag=m.e.id;try{return drawDrone(c,m,x,y,r,...tail)}finally{activeTag=null;}};
board.drawBuilding=(c,e,k,x,y,r,...tail)=>{const label=e?.id??'ghost';dispatch.push([label,k,x,y,r]);activeTag=label;try{return drawBuilding(c,e,k,x,y,r,...tail)}finally{activeTag=null;}};
board.cachedBody=(c,m,k,x,y,...tail)=>{const result=cache(c,m,k,x,y,...tail);if(result)cached.push([m.e.id,x,y]);return result;};
const camera={x:16,y:16,z:26},selected=new Set(roster.map(e=>e.id));
const options={now:1000,camera,W:1260,H:940,dpr:1,selected,hover:null,drag:null,effects:[],mode:null,rules,you:1,relation:id=>id===1?0:2,quality:'normal'};
const ground='.'.repeat(32*32),fog='2'.repeat(32*32);
const dense=Array.from({length:42},(_,i)=>({id:100+i,kind:'guard',owner:2,x:3.5+(i%7)*4,y:12.5+Math.floor(i/7)*3,hp:100,maxHp:100,build:1,action:'idle'}));
function put(entities,terrain=ground,f=fog,tick=1){board.set({w:32,h:32,tick,terrain,fog:f,entities,stations:[],deposits:[],field:''},'ring',[],options.now);}
const close=(a,b)=>Math.abs(a-b)<1e-6;
function draw(quality){dispatch.length=0;calls.length=0;cached.length=0;options.quality=quality;board.draw(options);}
function verify(e,quality){
 const r=kinds[e.kind],h=irisVisualRise('prism',e.kind,r),rec=dispatch.find(v=>v[0]===e.id);
 assert(rec&&close(rec[2],e.x)&&close(rec[3],e.y)&&close(rec[4],r),`wrong dispatcher ${quality} ${e.kind}`);
 const m=board.displayed.get(e.id);assert(close(m.rx,e.x)&&close(m.ry,e.y),`anchor drift ${e.kind}`);
 const actorCalls=calls.filter(v=>v.target==='main'&&v.tag===e.id);
 assert(actorCalls.some(v=>v.name==='ellipse'&&close(v.args[0],e.x)&&close(v.args[1],e.y+r*(buildings.has(e.kind)?.41:.30))),`no ground contact ${quality} ${e.kind}`);
 const ring=calls.filter(v=>v.target==='main'&&v.tag===null&&v.name==='ellipseStroke'&&v.ink==='#d5fff1'&&close(v.args[0],e.x)&&close(v.args[1],e.y+r*.25));
 assert.equal(ring.length,2,`selection shifted or missing ${e.kind}`);
 assert(ring.every(v=>close(v.args[2],Math.max(r*1.24,6.6/camera.z))&&close(v.args[3],Math.max(r*.83,4.7/camera.z))&&v.width*camera.z>=3.2-1e-8),`selection scale ${e.kind}`);
 assert(ring.some(v=>close(v.args[5],Math.PI))&&ring.some(v=>close(v.args[5],0)),`missing front/back ring ${e.kind}`);
 const translated=actorCalls.some(v=>v.name==='translate'&&close(v.args[0],e.x)&&close(v.args[1],e.y-h));
 if(mobiles.has(e.kind)||e.kind==='siphon'){
  const fast=cached.some(v=>v[0]===e.id&&close(v[1],e.x)&&close(v[2],e.y-h));
  assert(translated||fast,`raised body not drawn ${quality} ${e.kind}`);
 }else{
  const body=actorCalls.some(v=>{
   if(v.name!=='drawImage')return false;
   const [x,y,w,z]=v.args.slice(-4);
   // Regular body centre lifts; a fast composite starts above the square
   // ground tile using top padding but preserves its lower edge.
   return close(x+w/2,e.x)&&(close(y+z/2,e.y-h)||(v.img instanceof MockCanvas&&v.img.height>v.img.width&&close(y+z-w/2,e.y)&&Math.abs((z-w)-h)<1/26));
  });
  assert(body,`raised structure not drawn ${quality} ${e.kind}`);
 }
}
put(roster);draw('normal');for(const e of roster)verify(e,'cold fallback');
await loaded();options.now+=100;draw('normal');for(const e of roster)verify(e,'normal atlas');
options.now+=100;draw('ultra');await loaded();options.now+=100;draw('ultra');for(const e of roster)verify(e,'ultra atlas');
// Over 48 visible objects exercises the existing cached mobile dispatch.
options.now+=100;put([...roster,...dense],ground,fog,2);draw('light');await loaded();options.now+=100;draw('light');for(const e of roster)verify(e,'light cache');
assert(cached.some(v=>v[0]===roster.find(e=>e.kind==='guard').id),'rotation cache not exercised');
assert(dispatch.some(v=>v[0]===dense[0].id)&&calls.some(v=>v.tag===dense[0].id&&v.name==='drawImage'),'non-Iris render absent');
assert(cached.some(v=>v[0]===dense[0].id&&close(v[1],dense[0].x)&&close(v[2],dense[0].y)),'non-Iris cached body moved off its ground anchor');
options.now+=100;draw('minimal');for(const e of roster)verify(e,'minimal');
// Prepared foundations and ghost share the raised body path while the grid
// still uses the original coordinates. A cliff-adjacent soil clip is exercised.
const preparing=roster.map(e=>buildings.has(e.kind)?{...e,build:.4}:e);
const bad=roster.find(e=>e.kind==='depot');const cliffs=ground.split('');cliffs[Math.floor(bad.y)*32+Math.floor(bad.x)+1]='#';
options.now+=100;put(preparing,cliffs.join(''),fog,3);options.mode={kind:'node'};options.hover={point:{x:12.5,y:14.5},cells:[{x:12,y:14,blocked:true}]};draw('light');
for(const e of preparing)verify(e,'foundation');
assert(dispatch.some(v=>v[0]==='ghost'&&v[2]===12.5&&v[3]===14.5));assert(calls.some(v=>v.target==='main'&&v.name==='strokeRect'&&v.args[0]===12&&v.args[1]===14));
options.hover=null;options.mode=null;options.now+=100;put(roster,cliffs.join(''),fog,4);draw('light');for(const e of roster)verify(e,'cliff-adjacent ready');
// Radar remains at authoritative ground coordinates, regardless of body lift.
calls.length=0;const mm=miniBounds(200,190,32,32);board.drawMini({W:200,H:190,dpr:1,camera,rules,you:1,relation:()=>0,selected,effects:[],now:options.now,sceneW:1260,sceneH:940});
for(const e of roster){const r=buildings.has(e.kind)?2.65:1.65,x=mm.x+mm.s*e.x-r,y=mm.y+mm.s*e.y-r;assert(calls.some(v=>v.target==='mini'&&v.name==='fillRect'&&close(v.args[0],x)&&close(v.args[1],y)),`minimap anchor shifted ${e.kind}`);}
// Enemy only draws while present in the personalised visible entity list.
const enemy={...roster[0],id:700,owner:3,x:20.5,y:20.5};
options.now+=100;put([...roster,enemy],ground,fog,5);draw('normal');assert(dispatch.some(v=>v[0]===700));
const nextFog=fog.split('');nextFog[20*32+20]='0';options.now+=100;put(roster,ground,nextFog.join(''),6);draw('normal');assert(!board.displayed.has(700)&&!dispatch.some(v=>v[0]===700),'hidden actor resurrected');
// Integrated new physical bodies and storage/tumor kinds retain their own
// dispatch and ground owner stripes. Do not interpret them as Iris hulls.
const newKinds={bastion_larva:.20,bastion_cocoon:.28,bastion_carrier:.69,bastion_tumor:.28};
for(const [kind,radius] of Object.entries(newKinds))rules.kinds[kind]={radius};
const bodies=Object.keys(newKinds).map((kind,i)=>({id:900+i,kind,owner:4,x:4.5+i*4,y:23.5,hp:24,maxHp:36,build:1,action:'idle'}));
options.now+=100;put([...roster,...bodies],ground,fog,7);draw('normal');
for(const e of bodies){
 const r=newKinds[e.kind];
 assert.equal(irisVisualRise('bastion',e.kind,r),0);
 assert(calls.some(v=>v.target==='main'&&v.tag===null&&v.name==='ellipseStroke'&&v.ink==='#94b0cf'&&close(v.args[0],e.x)&&close(v.args[1],e.y+r*.25)),`missing ground ownership stripe ${e.kind}`);
 assert(calls.some(v=>v.target==='main'&&v.name==='translate'&&close(v.args[0],e.x)&&(e.kind==='bastion_carrier'?v.args[1]<e.y:close(v.args[1],e.y))),`missing body render ${e.kind}`);
}
console.log('PASS real actor dispatch: 14/14 Iris, cold/normal/ultra/light cache/minimal, foundations/ghost/cliff, finite Canvas inputs, anchored selection/shadows/radar and evicted fog entity. Mock only; pixels and performance not measured.');
