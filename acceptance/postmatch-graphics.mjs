import assert from 'node:assert/strict';
import {fieldPixelRatio,createDetailGovernor,graphicsFor} from '../web/edition.js';
for(const size of [[1280,720],[1920,952],[2560,1440],[3840,2160]]){
 for(const lite of [false,true])for(const p of Object.values(graphicsFor(lite))) {
  assert.equal(fieldPixelRatio(...size,1,p),1,'native at desktop scale');
  assert(fieldPixelRatio(...size,2,p)>=1);
 }
}
assert(fieldPixelRatio(7680,4320,2,graphicsFor(false).ultra)<=.5);
const governor=createDetailGovernor();let t=0;
governor.sample(t,0,'normal');governor.sample(t+=280,280,'normal');assert.equal(governor.current('normal'),'normal');
const feed=(n,g)=>{for(let i=0;i<n;i++)governor.sample(t+=g,g,'normal');};
feed(65,35);assert.equal(governor.current('normal'),'light');
feed(58,35);assert.equal(governor.current('normal'),'minimal');
feed(460,16);assert.equal(governor.current('normal'),'light');
governor.reset();assert.equal(governor.current('normal'),'normal');
let alloc=0;const loads=[],bitmaps=[];
const grad=()=>({addColorStop(){}});
class Canvas {
 constructor(){alloc++;this.width=300;this.height=150;const c=this;
  this.ctx=new Proxy({canvas:this,createLinearGradient:grad,createRadialGradient:grad,createImageData(w,h){return {width:w,height:h,data:new Uint8ClampedArray(w*h*4)}},getImageData(x,y,w,h){return this.createImageData(w,h);},putImageData(im){if(c.width===14&&c.height===14)bitmaps.push(im);}}, {get:(target,k)=>k in target?target[k]:()=>{}});
 }
 getContext(){return this.ctx;}
}
class ImageMock {
 set src(v){this.url=v;loads.push(this);this.naturalWidth=this.naturalHeight=v.endsWith('-stone.webp')?192:1024;}
}
globalThis.Image=globalThis.HTMLImageElement=ImageMock;
globalThis.document={createElement(){return new Canvas();}};
const {Battlefield}=await import('../web/game-world.js');
const N=178,empty='.'.repeat(N*N),cells=empty.split('');
for(let y=45;y<59;y++)for(let x=69;x<83;x++)cells[y*N+x]='#';
const snap={w:N,h:N,terrain:cells.join(''),fog:'2'.repeat(N*N),tick:10,entities:[],deposits:[],field:'',stations:[]};
const b=new Battlefield(new Canvas(),new Canvas(),()=>'#ecf',()=>'bastion');
const o={now:1000,camera:{x:77,y:52,z:30},W:1100,H:590,dpr:1,selected:new Set(),rules:{kinds:{},sites:{}},you:1,effects:[],relation:()=>0,quality:'normal'};
const flush=()=>{for(const im of loads.splice(0))im.onload?.();};
const settle=()=>{for(let i=0;i<5;i++){flush();b.draw(o);}};
b.set(snap,'delta',[],1000);settle();
assert.equal(b.decor.width,0);assert.equal(b.decor.height,0);assert(b.stoneMaterial.ready);
assert(b.stoneMaterial.image.url.endsWith('/assets/visual/delta-stone.webp'));assert(b.grain.url.endsWith('/assets/materials/delta-ash.webp'));assert(b.grainReady);
const rendered=()=>[...b.stoneMaterial.chunks.values()].filter(x=>x.image);
let rocks=rendered();assert(rocks.length>2);assert.equal(rocks[0].image.width,288);
assert(bitmaps.some(m=>m.data.includes(173)));assert(bitmaps.some(m=>m.data.includes(0)));
const version=b.rockVersion,previousAlloc=alloc;for(let i=0;i<8;i++)b.draw(o);
assert.equal(alloc,previousAlloc,'static camera does not generate geometry each frame');
b.set({...snap,tick:12,terrain:empty},'delta',[],1200);settle();assert(b.rockVersion>version);assert.equal(rendered().length,0,'destroy/open fully removes projected material');
assert.equal(b.prevTerrain,empty);assert.equal(b.prevFog,snap.fog);
b.set({...snap,tick:14},'delta',[],1400);b.setEdition(true);settle();assert(b.stoneMaterial.image.url.endsWith('/assets/lite/visual/delta-stone.webp'));rocks=rendered();
assert(rocks.length>2);assert.equal(rocks[0].image.width,240);assert(b.stoneMaterial.chunks.size<=24);
for(let x=10;x<172;x+=12){b.draw({...o,camera:{...o.camera,x}});assert(b.stoneMaterial.chunks.size<=24);}
b.set({...snap,tick:16},'dams',[],1600);settle();assert.equal(b.stoneMaterial,null,'water maps do not get stone applied');
console.log('PASS native 720p–4K Full/Lite; bounded high-DPI; effect tiers degrade/recover; gameplay grid/fog unchanged; no square outline layer; soft actual cliff coverage; unchanged view allocates no new canvases; opened terrain clears material; Lite file and cache; no rock applied to water.');
