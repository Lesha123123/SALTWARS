import assert from 'node:assert/strict';
// Canvas command-level fixture. No claims about real GPU timing or pixels.
let writes=[],draws=[],resizeCount=0,images=[];
class Context{
 constructor(canvas){this.canvas=canvas;this.globalAlpha=1;}
 drawImage(img,...a){draws.push({target:this.canvas,img,a});}
 createImageData(w,h){return {width:w,height:h,data:new Uint8ClampedArray(w*h*4)};}
 getImageData(x,y,w,h){return this.createImageData(w,h);}
 putImageData(img,x,y,...d){writes.push({target:this.canvas,img,dirty:d});}
 createRadialGradient(){return {addColorStop(){}};}
 createLinearGradient(){return {addColorStop(){}};}
}
for(const m of ['save','restore','beginPath','closePath','fill','stroke','clip','resetTransform','setLineDash','ellipse','arc','setTransform','transform','translate','rotate','scale','moveTo','lineTo','quadraticCurveTo','bezierCurveTo','rect','fillRect','clearRect','strokeRect'])Context.prototype[m]=function(){};
class Canvas{
 constructor(){this._w=300;this._h=150;this.ctx=new Context(this);}
 get width(){return this._w;}set width(v){this._w=v;resizeCount++;}
 get height(){return this._h;}set height(v){this._h=v;resizeCount++;}
 getContext(){return this.ctx;}
}
class ImageMock{
 set src(v){this.url=v;const n=v.split('/').at(-1);[this.naturalWidth,this.naturalHeight]=n.includes('delta')?[2048,2200]:n==='sites.png'?[120,80]:n==='growth.png'?[80,80]:[448,336];images.push(this);}
 decode(){return Promise.resolve();}
}
globalThis.Image=globalThis.HTMLImageElement=ImageMock;
globalThis.document={createElement(){return new Canvas();}};
const {Battlefield}=await import('../web/game-world.js');
const N=178,cell=(x,y)=>y*N+x;
const surface=new Canvas(),mini=new Canvas();
surface.width=617;surface.height=306;
const board=new Battlefield(surface,mini,()=> '#94b0cf',()=> 'bastion');
const rules={kinds:{scout:{radius:.30}},sites:{}};
const opts={camera:{x:83,y:83,z:26},W:1088,H:540,dpr:.567,selected:new Set(),hover:null,drag:null,effects:[],mode:null,rules,you:1,relation:()=>0,quality:'normal'};
const terrain='.'.repeat(N*N),f0='1'.repeat(N*N);
let tick=0;
const actors=(advance=0)=>Array.from({length:10},(_,i)=>({id:i+1,kind:'scout',owner:1,x:73+i*2+advance,y:80,hp:100,maxHp:100,build:1,action:advance?'move':'idle'}));
const put=(fog,field,shift=0)=>{tick+=2;board.set({w:N,h:N,tick,terrain,fog,entities:actors(shift),field,stations:[],deposits:[]},'delta',[],tick*100);};
function draw(){draws=[];board.draw({...opts,now:tick*100+100});}
function flushImages(){for(const i of images.splice(0))i.onload?.();}
const changed=(f,c,v)=>f.slice(0,c)+v+f.slice(c+1);
const field=(x,y)=>cell(x,y)+',5;';
put(f0,field(78,80));flushImages();draw();flushImages();await Promise.resolve();draw();
assert.equal(board.mossBounds.scale,20);
const b=board.mossBounds;
assert(b.x<=75&&b.y<=77&&b.x+b.w>=86&&b.y+b.h>=84);
assert(board.moss.width*board.moss.height<178*178*400/20);
const prev=board.moss;
const expected=f0.split('');expected[cell(83,80)]='2';expected[cell(84,81)]='2';const f1=expected.join('');
writes=[];resizeCount=0;put(f1,field(79,80),.25);
assert.equal(board.moss,prev);
assert.equal(resizeCount,0,'same eight-cell bounds must not reallocate');
const fogWrite=writes.filter(w=>w.target===board.fogPixels);
assert.equal(fogWrite.length,1);assert.deepEqual(fogWrite[0].dirty,[83,80,2,2]);
for(let i=0;i<N*N;i++)assert.equal(board.fogImage.data[i*4+3],f1[i]==='2'?0:162);
draw();
const paint=draws.find(d=>d.img===prev&&d.target===surface);
assert(paint&&paint.a.length===8);
const [sx,sy,sw,sh,dx,dy,dw,dh]=paint.a;
assert.equal(dx,board.mossBounds.x+sx/20);assert.equal(dy,board.mossBounds.y+sy/20);
assert.equal(dw,sw/20);assert.equal(dh,sh/20);
writes=[];resizeCount=0;put(f1,field(79,80),.5);assert.equal(writes.length,0);assert.equal(resizeCount,0);
put(f1,field(0,0));draw();assert.equal(board.mossBounds.x,0);assert.equal(board.mossBounds.y,0);
assert(!draws.some(d=>d.img===board.moss&&d.target===surface),'off-camera overlay is not sampled');
put(f1,field(N-5,N-1));assert.equal(board.mossBounds.x+board.mossBounds.w,N);assert.equal(board.mossBounds.y+board.mossBounds.h,N);
put(changed(f1,cell(83,80),'0'),'');assert.equal(board.moss,null);assert.equal(board.mossBounds,null);assert.equal(board.fogImage.data[cell(83,80)*4+3],255);
put(f1,'salt,83,83;');draw();assert.equal(board.mossBounds.w,1);assert.equal(board.pools.length,1);
put(f1,field(78,80));board.setEdition(true);assert.equal(board.mossBounds.scale,12);
assert.equal(board.moss.width,board.mossBounds.w*12);assert.equal(board.moss.height,board.mossBounds.h*12);
board.setEdition(false);assert.equal(board.mossBounds.scale,20);
console.log('PASS precise fog dirty rectangle and all pixel values, bounded world-anchored moss, reused canvas, offscreen skip, map edges, visibility removal, residue-only, graphics switch.');
