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
 beginPath(){this.lastEllipse=null;} closePath(){} fill(){if(this.canvas.main)calls.push({kind:'paint',ink:this.fillStyle});} stroke(){if(this.canvas.main)calls.push({kind:'paint',ink:this.strokeStyle});if(this.lastEllipse){this.record('ellipseStroke',this.lastEllipse);if(this.canvas.main||this.canvas.mini)Object.assign(calls.at(-1),{ink:this.strokeStyle,width:this.lineWidth});}} clip(){} resetTransform(){}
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
const {Battlefield}=await import('../web/game-world.js');
const surface=new MockCanvas(),mini=new MockCanvas();
surface.main=true;surface.width=900;surface.height=540;
const board=new Battlefield(surface,mini,()=> '#94b0cf',id=>id===1||id===2?'prism':'forge');
const rules={kinds:{worker:{radius:.26}},sites:{prism:{siphon:{radius:.71}}}};board.rules=rules;
board.drawGround=()=>{};
const base={id:1,owner:1,kind:'siphon',x:12,y:12,hp:155,maxHp:155,build:1,shield:155,maxShield:155};
const opts={now:1000,camera:{x:12,y:12,z:26},W:900,H:540,dpr:1,selected:new Set(),hover:null,drag:null,effects:[],mode:null,rules,you:1,relation:()=>0,quality:'light'};
const ground='.'.repeat(32*32),fog='2'.repeat(32*32);
function set(tick,now,e=base){opts.now=now;board.set({w:32,h:32,tick,terrain:ground,fog,entities:e?[e]:[],field:'',deposits:[],stations:[]},'ring',[],now);}
const active='#f9d79c',work='#d7c2ffaa',batch='#ffe8b5',bonus='#fdf2d1',inks=[active,work,batch,bonus];
function draw(now,quality='light'){opts.now=now;opts.quality=quality;calls.length=0;board.draw(opts);return calls.filter(x=>x.kind==='paint'&&inks.includes(x.ink)).map(x=>x.ink);}
set(0,1000);assert.deepEqual(draw(1000),[]);
set(1,1100,{...base,extracting:true});
assert.deepEqual(draw(1100,'minimal'),[active]);
assert.deepEqual(draw(1100,'light'),[active]);
assert.deepEqual(draw(1100,'ultra'),[active,work,work]);
assert.deepEqual(draw(1520,'ultra'),[]); // stale frame: no indefinite animation
set(2,1200,{...base,extracting:true,delivered:2});
assert.deepEqual(draw(1200),[active,batch]);
assert.deepEqual(draw(1200,'ultra'),[active,work,work,batch,bonus]);
set(3,1300,{...base,extracting:false,delivered:3});
assert.deepEqual(draw(1300),[batch]); // genuine last small delivery
assert.deepEqual(draw(1400,'ultra'),[batch,bonus]);
assert.deepEqual(draw(1650),[]);
set(4,1400,{...base,extracting:false,delivered:3});assert.deepEqual(draw(1750),[]);
set(13,2300,{...base,extracting:false,delivered:4});assert.deepEqual(draw(2300),[]); // late batch after gap
set(14,2400,{...base,owner:2,extracting:true,delivered:14});assert.deepEqual(draw(2400,'ultra'),[]);
set(15,2500,{...base,build:.5,extracting:true,delivered:15});assert.deepEqual(draw(2500,'ultra'),[]);
set(16,2600,{...base,hp:0,extracting:true,delivered:16});assert.deepEqual(draw(2600,'ultra'),[]);
set(15,2700,{...base,extracting:false,delivered:15});assert.deepEqual(draw(2700),[]); // rewind
set(17,2900,null);assert.deepEqual(draw(2900),[]); // missing/dead entity
set(18,3000,{...base,delivered:17});assert.deepEqual(draw(3000),[]); // new actor/reconnect doesn't re-show old last batch
const code=await import('node:fs/promises').then(fs=>fs.readFile(new URL('../web/game.js',import.meta.url),'utf8'));
assert(code.includes("e.extracting?'Добывает соль':'Добыча не идёт'"));
console.log('PASS production Battlefield.set and draw: confirmed own processing, real batch tick, minimal/light/Ultra, true final credit, stale/exhausted/foundation/dead/rewind/foreign/new actor silent.');
