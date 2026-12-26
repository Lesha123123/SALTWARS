// Actual production Battlefield.draw on a native Canvas implementation.
// This validates rendered RGBA pixels and the real sprite/effect dispatch.
// It is not a real browser, GPU measurement or simulated combat match.
import assert from 'node:assert/strict';
import {createRequire} from 'node:module';
import {readFileSync,writeFileSync,mkdirSync,existsSync} from 'node:fs';
import {resolve,join} from 'node:path';
import {pathToFileURL,fileURLToPath} from 'node:url';
const root=resolve(fileURLToPath(new URL('..',import.meta.url)));
const require=createRequire(import.meta.url);
let createCanvas,Image;
try{({createCanvas,Image}=require('@napi-rs/canvas'));}catch(e){console.error('HOLD native Canvas dependency unavailable',e.message);process.exit(77);}
const rules=JSON.parse(readFileSync(process.argv[2],'utf8')),proof=process.argv[3]?resolve(process.argv[3]):null,base=process.argv[4]?resolve(process.argv[4]):null;
if(proof)mkdirSync(proof,{recursive:true});
class BrowserImage extends Image{
 set src(v){
  this.url=String(v);let local=fileURLToPath(new URL(v));
  // Match static.go's existing embedded Lite aliases, not a Full fallback.
  if(!existsSync(local)){const m=local.match(/^(.*)\/web\/assets\/lite\/(visual\/[^\/]+\.webp)$/);if(m)local=join(m[1],'art/lite',m[2]);}
  super.src=readFileSync(local);
 }
 removeAttribute(){}
}
globalThis.Image=globalThis.HTMLImageElement=BrowserImage;
globalThis.document={createElement(tag){assert.equal(tag,'canvas');return createCanvas(1,1)}};
const {Battlefield}=await import('../web/game-world.js');
const {makeCombat,shotTime}=await import('../web/combat.js');
const old=base&&await import(pathToFileURL(join(base,'web/game-world.js')).href);
const oldCombat=base&&await import(pathToFileURL(join(base,'web/combat.js')).href);
const delay=ms=>new Promise(r=>setTimeout(r,ms));
const W=1100,H=720;
const variants=[['yard','',71,73],['yard','hatch',77,73],['yard','flesh',83,73],['hq','queen',71,80],['tower','ridge',77,80],['tower','stinger',83,80]];
const legacy=variants.map(([kind,mod,x,y])=>[kind,mod==='ridge'?'acid':mod==='stinger'?'spike':mod,x,y]);
const unaffected=[['depot','uterus',71,73],['node','overgrowth',77,73],['hq','mother',83,73],['node','tumors',71,80]];
function actors(set,morph=false){return set.map(([kind,mod,x,y],i)=>({id:i+1,kind,mod,x,y,owner:1,hp:400,maxHp:400,build:1,action:'idle',morph:morph&&mod?6:0,morphTotal:18}));}
function setup(Class,lite,width,set,morph=false){
 const surface=createCanvas(W,H),mini=createCanvas(204,204);
 const b=new Class(surface,mini,()=> '#b6da70',()=> 'bastion',lite);
 const offset=width===77?-38:0;
 const e=actors(set,morph).map(o=>({...o,x:o.x+offset,y:o.y+offset}));
 const state={w:width,h:width,tick:10,terrain:'.'.repeat(width*width),fog:'2'.repeat(width*width),entities:e,stations:[],deposits:[],baseSites:[],field:''};
 b.set(state,'ring',[],1000);return {b,surface,mini,state,center:77+offset};
}
async function flush(b,allowStandard=true){
 for(let i=0;i<60;i++){
  const loading=Object.values(b.textures).some(v=>v instanceof BrowserImage)||(b.land&&!b.landReady);
  if(!loading)return;
  await delay(10);
 }
 throw Error('real image sheets did not finish loading: '+Object.keys(b.textures).join(', '));
}
function draw(fixture,lite,zoom,effects=[],time=1200){
 const {b,center}=fixture;
 b.draw({now:time,camera:{x:center,y:center-.5,z:zoom},W,H,dpr:1,selected:new Set(),hover:null,drag:null,effects,mode:null,rules,you:1,relation:()=>0,quality:lite?'light':'normal'});
}
function png(f,name){if(proof)writeFileSync(join(proof,name+'.png'),f.surface.toBuffer('image/png'));}
function pixels(f){return Buffer.from(f.surface.getContext('2d').getImageData(0,0,W,H).data);}
function changed(a,b){let n=0;for(let i=0;i<a.length;i+=4){if(a[i]!==b[i]||a[i+1]!==b[i+1]||a[i+2]!==b[i+2]||a[i+3]!==b[i+3])n++;}return n;}
const expected=[65,66,68,69,70,71];
for(const lite of [false,true]){
 const mode=lite?'lite':'full',f=setup(Battlefield,lite,154,variants);
 await flush(f.b);draw(f,lite,59); // cold Standard sheet loads on first actual draw
 assert(f.b.groundedSprites.has(19),'cold unmodified yard uses unchanged native site fallback');
 await flush(f.b);draw(f,lite,59);await flush(f.b);draw(f,lite,59);
 for(const k of expected)assert(f.b.groundedSprites.has(k),'actual Standard drawn slot '+k+' '+mode);
 assert(f.b.textures['standard-evolutions']&&!(f.b.textures['standard-evolutions'] instanceof BrowserImage));
 assert.equal(f.b.textures['standard-evolutions'].width,768);
 const still=pixels(f);png(f,mode+'-59-idle');
 const shots=[{kind:'shot',from:5,target:0,x:82,y:80,at:1000,ms:shotTime('tower')},{kind:'shot',from:6,target:0,x:85,y:75,at:1000,ms:shotTime('tower')},{kind:'shot',from:4,target:0,x:73,y:77,at:1000,ms:shotTime('tower')}];
 draw(f,lite,59,shots,1306);png(f,mode+'-59-attacks');
 assert(shots[0].ridge&&!shots[0].stinger&&shots[1].stinger&&!shots[1].ridge);
 assert.equal(shots[2].ridge,false);assert.equal(shots[2].stinger,false);
 assert(changed(still,pixels(f))>30,'real effect pixels differed');
 // A vertical target is a separate case: the projected spines must still
 // have a visible width rather than degenerating into the old sideways line.
 const vertical=[{kind:'shot',from:5,target:0,x:77,y:75,at:1000,ms:shotTime('tower')}];
 draw(f,lite,59,vertical,1306);png(f,mode+'-59-ridge-vertical');
 assert(vertical[0].ridge&&changed(still,pixels(f))>30);

 draw(f,lite,26,[],1450);png(f,mode+'-26-idle');
 draw(f,lite,26,shots,1306);png(f,mode+'-26-attacks');
 const m=setup(Battlefield,lite,154,variants,true);await flush(m.b);draw(m,lite,59);await flush(m.b);draw(m,lite,59);png(m,mode+'-morph');
 assert(m.b.groundedSprites.has(35),'morphs use real cocoon slot');
 assert(m.b.groundedSprites.has(71),'unmodified completed yard uses new slot');
 for(const k of expected.filter(i=>i!==71))assert(!m.b.groundedSprites.has(k),'unfinished shall not use final variant '+k);
 m.b.set({...m.state,tick:190,entities:m.state.entities.map(e=>({...e,morph:0}))},'ring',[],19000);
 draw(m,lite,59,[],19100);await flush(m.b);draw(m,lite,59,[],19100);
 for(const k of expected)assert(m.b.groundedSprites.has(k),'completed morph actually selects final slot '+k);
 if(!lite){
  assert(f.b.setEdition(true));await flush(f.b);draw(f,true,26);await flush(f.b);draw(f,true,26);
  for(const k of expected)assert(f.b.groundedSprites.has(k),'live Lite switch rebinds Standard sprite '+k);
  assert(f.b.setEdition(false));await flush(f.b);draw(f,false,59);await flush(f.b);draw(f,false,59);
  for(const k of expected)assert(f.b.groundedSprites.has(k),'live Full switch rebinds Standard sprite '+k);
 }
 if(old){
  for(const [width,set,label] of [[77,legacy,'classic'],[154,unaffected,'untouched-standard']]){
   const cur=setup(Battlefield,lite,width,set),prev=setup(old.Battlefield,lite,width,set);
   for(const a of [cur,prev]){await flush(a.b);draw(a,lite,59);await flush(a.b);draw(a,lite,59);await flush(a.b);draw(a,lite,59);}
   // Compare actual renderer-composed cached building tiles/soil, rather
   // than unrelated asynchronous background terrain/landscape draws.
   const curKeys=[...cur.b.groundedSprites.keys()].sort(),oldKeys=[...prev.b.groundedSprites.keys()].sort();assert.deepEqual(curKeys,oldKeys);
   for(const k of curKeys){
    const a=cur.b.groundedSprites.get(k),b=prev.b.groundedSprites.get(k);
    for(const [ac,bc] of [[a,b],[a.soil,b.soil],[a.small,b.small]]){
     if(!ac&&!bc)continue;
     assert(ac&&bc);assert.equal(ac.width,bc.width);assert.equal(ac.height,bc.height);
     const read=c=>c.getContext('2d').getImageData(0,0,c.width,c.height).data;
     const delta=changed(read(ac),read(bc));assert.equal(delta,0,mode+' '+label+' actual cached tile '+k+' must stay pixel-exact');
    }
   }
   console.log('PASS '+mode+' '+label+' native building tile/soil pixel equality, '+curKeys.length+' variants');
  }
 }
 console.log('PASS '+mode+' actual complete Standard slots, shared texture, 59/26 zoom, distinct attack paths and cocoon');
}
// Direct production combat entry point on a native canvas, to compare the
// old historical aliases and all unchanged paths independently of terrain.
function shotPlate(make,mod,lite,dy=0,t=.44){
 const c=createCanvas(720,300),g=c.getContext('2d');g.setTransform(59,0,0,59,120,160);
 const combat=make(g),src={e:{kind:'tower',mod,owner:1,x:0,y:0},rx:0,ry:0,rendered:1};
 const fx={kind:'shot',from:1,target:0,x:5,y:dy,at:1000,ms:shotTime('tower')};
 const world={actors:[src],displayed:new Map([[1,src]]),renderEpoch:1,faction:()=> 'bastion',rules,articulatedReady:()=>false};
 const now=fx.at+fx.ms*t;
 combat.prepare(world,[fx],now,lite);combat.shots(world,[fx],now,-2,-3,10,5,false);
 return {c,fx,data:g.getImageData(0,0,720,300).data};
}
if(oldCombat)for(const lite of [false,true])for(const mod of ['','acid','spike','stinger'])for(const t of [.14,.44,.72]){
 const a=shotPlate(makeCombat,mod,lite,0,t),b=shotPlate(oldCombat.makeCombat,mod,lite,0,t);
 assert.equal(changed(a.data,b.data),0,'unchanged visual '+mod+' '+lite);
}
for(const lite of [false,true]){
 const a=shotPlate(makeCombat,'ridge',lite);
 assert(a.fx.ridge&&!a.fx.stinger);if(proof)writeFileSync(join(proof,(lite?'lite':'full')+'-ridge-effect.png'),a.c.toBuffer('image/png'));
 const vertical=shotPlate(makeCombat,'ridge',lite,-3);
 assert(vertical.fx.ridge);
 if(proof)writeFileSync(join(proof,(lite?'lite':'full')+'-ridge-effect-oblique.png'),vertical.c.toBuffer('image/png'));
}
console.log('PASS native production combat unchanged old aliases and stinger; Standard ridge visual rendered at both bearings and editions.');
