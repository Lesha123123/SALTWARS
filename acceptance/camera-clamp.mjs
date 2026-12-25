import {test} from 'node:test';
import assert from 'node:assert/strict';
import {readFile} from 'node:fs/promises';
import {cameraZoomBounds,clampCameraZoom} from '../web/game.js';
import {fieldPixelRatio,graphicsFor} from '../web/edition.js';
import {Battlefield,miniBounds} from '../web/game-world.js';

const close=(a,b)=>assert(Math.abs(a-b)<1e-8,`${a} != ${b}`);
const capOK=(camera,W,H,w,h)=>{
 assert(Number.isFinite(camera.z)&&camera.z>0);
 assert(W/camera.z<=.33*w+1e-9,'width cap');
 assert(H/camera.z<=.17*h+1e-9,'height cap');
};
const boards=[[65,65],[77,77],[89,89],[130,130],[154,154],[178,178],[154,130],[130,178]];
const screens=[[900,430],[1366,768],[1920,1080],[3440,1440],[3840,2160],[1920,300],[320,1000],[500,850]];
test('both fractions of the actual CSS playfield constrain zoom, including small old maps and unusual aspects',()=>{
 let extended=0,unchanged=0;
 for(const [w,h] of boards)for(const [W,H] of screens){
  const wantMin=Math.max(16,W/(.33*w),H/(.17*h));
  const result=cameraZoomBounds(W,H,w,h);
  close(result.min,wantMin);close(result.max,Math.max(59,wantMin));
  for(const z of [1,16,23,30,37,59,200]){
   const actual=clampCameraZoom(z,W,H,w,h);
   close(actual,Math.max(wantMin,Math.min(z,result.max)));
   capOK({z:actual},W,H,w,h);
   if(z===30&&actual===z)unchanged++;
  }
  if(wantMin>59){extended++;close(clampCameraZoom(59,W,H,w,h),wantMin);close(clampCameraZoom(wantMin*1.13,W,H,w,h),wantMin);}
 }
 assert(extended>0&&unchanged>0,'tests cover both dynamic extension and unaltered old scale');
 assert.deepEqual(cameraZoomBounds(0,0,154,154),{min:16,max:59});
 console.log(`mathematical cases ${boards.length*screens.length*7}; effective upper limit extended in ${extended} playfield/board pairs`);
});

// Exercise the actual locally scoped production functions with finite mock
// CSS/Canvas measurements; no browser, instrumentation on user PC or pixels.
const source=await readFile(new URL('../web/game.js',import.meta.url),'utf8');
const slice=(from,to)=>{
 const start=source.indexOf(from),end=source.indexOf(to,start+from.length);
 assert(start>=0&&end>start,'missing production function '+from);
 return source.slice(start,end);
};
const actualFunctions=[
 slice(' function clampCamera(){',' function inside('),
 slice(' function point(event,el=surface){',' function nearby('),
 slice(' function smoothFocus(',' function focusHQ('),
 slice(' function fromMini(',' function radarOre('),
 slice(' function miniDown(',' function keyDown('),
].join('\n');
const makeHarnessInternal=new Function('clampCameraZoom','miniBounds','fieldPixelRatio','graphics','config',`
 const clamp=(x,a,b)=>Math.max(a,Math.min(x,b));
 let state=config.state, W=0,H=0,dpr=1,miniDpr=1,mw=0,mh=0,miniBoundsLast=null,lastMini=1, quality='normal',resolution=1;
 const camera={x:0,y:0,z:30};let cameraStarted=false;
 const surface={width:0,height:0,getBoundingClientRect:()=>({width:config.W,height:config.H,left:0,top:0})};
 const mini={width:0,height:0,getBoundingClientRect:()=>({width:214,height:174,left:0,top:0}),setPointerCapture(){}};
 const document={hidden:false},window={devicePixelRatio:config.dpr||1};
 const you=1,entityById=new Map(config.hq?[[config.hq.id,config.hq]]:[]);
 let modal=null,mode=null,touchOrders=false,miniDrag=null;
 function refreshHover(){}
 ${actualFunctions}
 return {resize,initial,clampCamera,zoomAt,toWorld,fromWorld,smoothFocus,miniDown,miniMove,wheel,camera,
  mutateZoom(z){camera.z=z;},surface,mini,
  probe(){return {W,H,dpr,miniDpr,mw,mh,camera:{...camera},cameraStarted,lastMini};},
  setPreset(q,d){quality=q;window.devicePixelRatio=d;},
  setSize(W,H){config.W=W;config.H=H;},
  setState(s){state=s;}
 };
`);
const makeHarness=(zoom,bounds,config)=>makeHarnessInternal(zoom,bounds,fieldPixelRatio,graphicsFor(false),config);
const event=(x,y)=>({clientX:x,clientY:y,button:0,pointerId:7,preventDefault(){},stopPropagation(){}});
test('actual startup clamps before HQ offset, maintains former initial zoom when allowed',()=>{
 for(const [W,H,w,h] of [[900,430,154,154],[1366,768,154,154],[1920,1080,130,130],[3440,1440,130,130],[390,844,89,89]]){
  const hq={id:1,kind:'hq',owner:1,x:w/2,y:h/2};
  const a=makeHarness(clampCameraZoom,miniBounds,{W,H,state:{w,h},hq});a.resize();
  const c=a.probe();
  assert(c.cameraStarted);
  const old=Math.max(23,Math.min(37,Math.round(Math.min(W,H)*.044)));
  close(c.camera.z,clampCameraZoom(old,W,H,w,h));
  close(c.camera.x,hq.x);close(c.camera.y,hq.y+Math.min(3.35,H*.065/c.camera.z));
  capOK(c.camera,W,H,w,h);
 }
});
test('actual resize and preset changes enforce the cap without using backing pixels or double-subtracting the HUD',()=>{
 const W=1366,H=768,w=154,h=154;
 const a=makeHarness(clampCameraZoom,miniBounds,{W,H,state:{w,h},dpr:1});
 a.resize();a.zoomAt(.05);
 const original=a.probe(),backing=a.surface.width;
 for(const [preset,device] of [['minimal',4],['ultra',3],['light',1],['normal',2]]){
  a.setPreset(preset,device);a.resize();const p=a.probe();
  assert.equal(p.W,W);assert.equal(p.H,H);close(p.camera.z,original.camera.z);
  capOK(p.camera,W,H,w,h);
 }
 a.setPreset('ultra',3);a.resize();assert(a.surface.width>backing,'HiDPI can supersample');
 a.setPreset('minimal',4);a.resize();assert.equal(a.surface.width,backing,'minimal stays sharp at one CSS pixel per sample');
 a.setSize(3440,1440);a.resize();const wide=a.probe();
 capOK(wide.camera,wide.W,wide.H,w,h);assert(wide.camera.z>59);
 const fixed=wide.camera.z;a.zoomAt(1.13);close(a.camera.z,fixed);
 a.setSize(390,844);a.resize();capOK(a.camera,390,844,w,h);
 // New map dimensions delivered by a state transition are clamped before paint.
 a.setState({w:65,h:65});a.clampCamera();capOK(a.camera,390,844,65,65);
 assert.match(source,/sizeChanged=first\|\|s\.w!==state\.w\|\|s\.h!==state\.h;state=s;/);
 assert.match(source,/if\(first\)syncWorld\(\);initial\(\);if\(sizeChanged\)clampCamera\(\);/);
});
test('actual wheel/button zoom preserves cursor anchor and existing sensitivity away from perimeter',()=>{
 const w=154,h=154,W=1366,H=768;
 const a=makeHarness(clampCameraZoom,miniBounds,{W,H,state:{w,h}});
 a.resize();a.smoothFocus(77,77);
 const cursor={x:W*.64,y:H*.42},previous=a.toWorld(cursor.x,cursor.y),before=a.camera.z;
 a.wheel({...event(cursor.x,cursor.y),deltaY:-80,deltaMode:0});
 close(a.camera.z,clampCameraZoom(before*Math.exp(80*.00145),W,H,w,h));
 let current=a.toWorld(cursor.x,cursor.y);close(current.x,previous.x);close(current.y,previous.y);
 // Button zoom is centered and retains its exact old multiplier.
 const cx=a.camera.x,cy=a.camera.y,z=a.camera.z;a.zoomAt(1/1.13);
 close(a.camera.z,clampCameraZoom(z/1.13,W,H,w,h));close(a.camera.x,cx);close(a.camera.y,cy);
 assert.match(source,/case 'zoom-in':zoomAt\(1\.13\);return;case 'zoom-out':zoomAt\(1\/1\.13\);return;/);
 // An obsolete out-of-limit z must be normalized before capturing cursor anchor.
 a.mutateZoom(5);a.clampCamera();const valid=a.toWorld(cursor.x,cursor.y);
 a.mutateZoom(5);a.zoomAt(1.1,cursor);current=a.toWorld(cursor.x,cursor.y);
 close(current.x,valid.x);close(current.y,valid.y);capOK(a.camera,W,H,w,h);
});
test('actual radar click and drag normalize zoom; radar frame is the same world rectangle',()=>{
 const w=130,h=130,W=1920,H=1080;
 const a=makeHarness(clampCameraZoom,miniBounds,{W,H,state:{w,h}});
 a.resize();a.mutateZoom(16);
 const b=miniBounds(214,174,w,h),point=(x,y)=>event(b.x+x*b.s,b.y+y*b.s);
 a.miniDown(point(72,66));capOK(a.camera,W,H,w,h);close(a.camera.x,72);close(a.camera.y,66);
 a.mutateZoom(7);a.miniMove(point(55,57));capOK(a.camera,W,H,w,h);close(a.camera.x,55);close(a.camera.y,57);
 const checks=[],no=()=>{};
 const ctx={setTransform:no,fillRect:no,drawImage:no,save:no,restore:no,beginPath:no,rect:no,clip:no,strokeRect(...args){checks.push({args,ink:this.strokeStyle});}};
 const painter=Object.create(Battlefield.prototype);
 Object.assign(painter,{mc:ctx,w,h,theme:{mini:'#000'},overview:{},fogPixels:{},deposits:[],objectives:[],prevFog:'0'.repeat(w*h),displayed:new Map(),color:no});
 for(const dpr of [.65,1,1.5,2]){
  painter.drawMini({W:214,H:174,dpr,camera:a.camera,rules:{},you:1,relation:()=>0,selected:new Set(),effects:[],now:0,sceneW:W,sceneH:H});
  const rect=checks.find(v=>v.ink==='#ddffed');assert(rect,'actual radar rect drawn');
  const [x,y,cw,ch]=rect.args;
  close(cw,W/a.camera.z*b.s);close(ch,H/a.camera.z*b.s);
  close(x,b.x+a.camera.x*b.s-cw/2+.5);close(y,b.y+a.camera.y*b.s-ch/2+.5);
  assert(cw/b.w<=.33+1e-9);assert(ch/b.h<=.17+1e-9);
  checks.length=0;
 }
 // Original perimeter padding stays a legal center bound.
 a.smoothFocus(0,0);const hw=W/2/a.camera.z,hh=H/2/a.camera.z;
 close(a.camera.x,hw-Math.min(hw*.54,9));close(a.camera.y,hh-Math.min(hh*.54,7));
});
