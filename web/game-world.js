import {paintPlayerRing} from './player-color.js';
import {lite,variantAsset} from './edition.js';
import {makeCombat,isSupportEffect} from './combat.js';
import {gunKind,towerHeading,walkFrame,movingPartPhase} from './articulated-visual.js';
/* Contour: self-contained original 2D terrain, silhouettes and battlefield effects. */
import {hullCell,hullColumns,hullRows,hullSlot,standardEvolutionSlot,standardVisualBoard} from './faction-visual.js';
export function ownedCoverPool(e,you){
 if(!e||e.owner!==you||you<=0||!Number.isFinite(e.coverPoolMax)||e.coverPoolMax<=0||!['guard','shield'].includes(e.kind))return null;
 const max=e.coverPoolMax,value=Math.max(0,Math.min(max,Number.isFinite(e.coverPool)?e.coverPool:0));
 return {value,max,fraction:value/max,active:e.cover==='near'};
}
const extraUnit={rocket:12,star:13,borer:14,nurse:15};
const steps=['mother','queen','hatch','flesh','glut','stomach','acid','spike','fungus','nerve'];
const siteIndex=['hq','yard','depot','tower','node','lab'], houses=['forge','drift','prism','bastion'];
// Remove residual pale matte once, before sampling individual atlas cells.
function cutMatte(image,authoredAlpha=false){
 const a=canvas();a.width=image.naturalWidth;a.height=image.naturalHeight;
 const g=a.getContext('2d',{willReadFrequently:true});g.drawImage(image,0,0);
 if(authoredAlpha)return a;
 const data=g.getImageData(0,0,a.width,a.height),d=data.data;
 for(let i=0;i<d.length;i+=4){
  const alpha=d[i+3];
  if(!alpha||alpha>=238)continue;
  const t=clamp((alpha-66)/164,0,1);
  d[i+3]=Math.round(alpha*t*t*(3-2*t));
 }
 g.putImageData(data,0,0);return a;
}
function rootBed(c,f,seed){
 const bio=f==='bastion',iris=f==='prism';
 const soil=c.createRadialGradient(0,0,.26,0,0,1.59);
 soil.addColorStop(0,bio?'#2c1f0be6':'#181826b5');
 soil.addColorStop(.65,bio?'#4a311c95':'#19151d66');soil.addColorStop(1,'#22151d00');
 c.save();c.translate(.04,.32);c.scale(1,.76);circle(c,0,0,1.59,soil);c.restore();
 if(bio){
  for(let j=0;j<18;j++){
   const a=(j+hash(j,seed)*1.24)*TAU/18,X=Math.cos(a),Y=Math.sin(a);
   const len=1.01+.42*hash(seed,j,17),bend=.21*(hash(seed,j)-.5);
   const pts=[];
   for(let k=0;k<=6;k++){
    const t=.46+(len-.46)*k/6,b=bend*Math.sin(k*1.4)+.055*(hash(k,j,seed)-.5);
    pts.push([X*t-Y*b,.31+Y*t*.78+X*b]);
   }
   for(let k=1;k<7;k++){
    const [x,y]=pts[k-1],[u,v]=pts[k],w=.016*(7-k);
    line(c,x+.016,y+.028,u+.02,v+.022,'#180f0bc9',w*1.55);
    line(c,x,y,u,v,k<5?'#604021':'#47321d',w);
    line(c,x-.01,y-.015,u-.01,v-.015,k<5?'#c09959bb':'#9489529c',w*.37);
   }
  }
 }
 for(let j=0;j<(bio?106:58);j++){
  const a=hash(j,seed,3)*TAU,d=.8+.62*hash(j,seed,4),x=Math.cos(a)*d,y=.28+Math.sin(a)*d*.79;
  const r=.009+.047*Math.pow(hash(j,seed,5),2);
  ellipse(c,x+.015,y+.022,r*1.3,r*.71,'#1b1211a6');
  path(c,[[x-r,y],[x-r*.3,y-r],[x+r*.91,y-r*.28],[x+r*.6,y+r*.45],[x-r*.54,y+r*.49]],bio?'#54412b':iris?'#716078':'#554f49');
  line(c,x-r*.8,y-r*.31,x+r*.27,y-r*.67,bio?'#baa06499':'#d6caad88',r*.45);
 }
}
function silhouette(g,tile){
 const shadow=canvas();shadow.width=shadow.height=256;
 const c=shadow.getContext('2d');c.drawImage(tile,0,0);c.globalCompositeOperation='source-in';
 c.fillStyle='#100f1b';c.fillRect(0,0,256,256);
 g.save();g.resetTransform();g.globalCompositeOperation='destination-over';
 g.filter='blur(2px)';g.globalAlpha=.67;g.drawImage(shadow,4,7);
 g.filter='blur(6px)';g.globalAlpha=.44;g.drawImage(shadow,13,17);
 g.restore();
}
// Temporary contact effects use visible actors only. Cap both work and memory.
function groundActivity(board,c,actors,now){
 const marks=board.scars||(board.scars=[]),ice=board.landKey.startsWith('ring');
 const sand=board.landKey.startsWith('reservoir')||board.landKey.startsWith('quarry');
 const port=board.landKey.startsWith('dams');
 let dust=0;
 for(const a of actors){
  const x=a.rx,y=a.ry;
  if(board.prevFog?.[Math.floor(y)*board.w+Math.floor(x)]!=='2')continue;
  if(a.hitAt&&now-a.hitAt<180&&a.marked!==a.hitAt){
   a.marked=a.hitAt;
   if(now-(a.lastScar??-900)>760){
    a.lastScar=now;
    if(marks.length>=38)marks.shift();
    marks.push({x,y,at:now,r:buildings.has(a.e.kind)?1.16:.62});
   }
  }
  if(port||dust>=22||!mobiles.has(a.e.kind)||a.e.kind==='bastion_carrier'||board.faction(a.e.owner)==='prism'||(a.e.kind==='rocket'&&board.faction(a.e.owner)==='drift')||now-(a.walkAt??-500)>172)continue;
  const dx=a.e.x-a.ax,dy=a.e.y-a.ay,s=Math.hypot(dx,dy);
  if(s<.04)continue;
  const t=(now/580+a.e.id*.472)%1,d=.29+t*.53;
  c.globalAlpha=.46*(1-t);
  const px=x-dx/s*d,py=y-dy/s*d;
  ellipse(c,px,py,.09+t*.16,.064+t*.1,ice?'#f6faff':sand?'#eac69b':'#b8a397');
  dust++;
 }
 for(let i=marks.length-1;i>=0;i--){
  const {x,y,at,r}=marks[i],age=(now-at)/7200;
  if(age>1||age<0||board.prevFog?.[Math.floor(y)*board.w+Math.floor(x)]!=='2'){marks.splice(i,1);continue}
  c.globalAlpha=.84*(1-age);
  castShadow(c,x,y,r,false);
  if(age<.11){
   c.globalAlpha=.8*(1-age/.11);
   for(let j=0;j<5;j++){
    const a=j*2.4+x,dist=r*(.75+age*3);
    circle(c,x+Math.cos(a)*dist,y+Math.sin(a)*dist*.7,.035,'#ffb568');
   }
  }
 }
 c.globalAlpha=1;
}

// A small tiling height field for fractured basalt and ash. Bake once without
// a screen-sized filter; its relief is shaded with a consistent grazing light.
function groundGrain(key){
 const tile=canvas(),W=768;tile.width=tile.height=W;
 const c=tile.getContext('2d'),ash=key.startsWith('delta'),snow=key.startsWith('ring'),port=key.startsWith('dams');
 const pixels=c.createImageData(W,W),d=pixels.data;
 for(let y=0;y<W;y++)for(let x=0;x<W;x++){
  const h=hash(x,y,43),i=4*(y*W+x);
  const v=h>.56?231:15;
  d[i]=v;d[i+1]=v;d[i+2]=v;d[i+3]=Math.abs(h-.56)*(ash?49:36);
 }
 c.putImageData(pixels,0,0);
 for(let j=0;j<(port||key==='reservoir'?0:56);j++){
  let x=W*hash(j,1),y=W*hash(j,2),angle=TAU*hash(j,3);
  for(let k=0;k<12;k++){
   angle+=(hash(j,k,5)-.5)*1.95;
   const u=x+Math.cos(angle)*(6+hash(j,k,7)*14),v=y+Math.sin(angle)*(6+hash(j,k,7)*14);
   if(Math.min(u,v,W-u,W-v)<4)break;
   line(c,x,y+1,u,v+1,'#fff2d52b',1.1);
   line(c,x,y,u,v,snow?'#28466835':'#22172563',.65+hash(j,k));
   if(k%3===0)line(c,x,y,x+(v-y)*.61,y-(u-x)*.75,'#281e2638',.9);
   x=u;y=v;
  }
 }
 for(let i=0;i<(port||key==='reservoir'?0:170);i++){
  let ox=W*hash(i,2,34),oy=W*hash(i,1,45);
  for(let j=0;j<10;j++){
   const x=ox+(hash(i,j,3)-.5)*j*10,y=oy+(hash(i,j,4)-.5)*j*6,r=1+Math.pow(hash(i,j,5),4)*(j<3?5:2);
   if(Math.min(x,y,W-x,W-y)<10)continue;
   ellipse(c,x+1,y+1.2,r*1.14,r*.67,'#100f1d80');
   path(c,[[x-r,y],[x-r*.3,y-r*.85],[x+r,y-r*.12],[x+.64*r,y+r*.53],[x-r*.54,y+r*.48]],ash?'#433841da':snow?'#8092a5aa':'#846e5ba3');
   line(c,x-r*.76,y-.22*r,x+.18*r,y-.65*r,'#ffefcd88',Math.max(.7,r*.26));
  }
 }
 return tile;
}
function paintGrain(board,c,x,y,w,h,z){
 if(z<19)return;
 const ash=board.landKey.startsWith('delta'),span=16;
 let tile=board.grain;
 if(!tile&&ash){
  const img=new Image();board.grain=img;img.decoding='async';img.fetchPriority='low';
  img.onload=()=>{if(board.grain===img){board.grainReady=true;board.mapVersion++;board.fullGround=true;board.prevProjection=null;board.onLandscape?.();}};
  img.src=new URL('./assets/materials/delta-ash.webp',import.meta.url).href;return;
 }
 if(ash&&!board.grainReady)return;
 if(!tile)tile=board.grain=groundGrain(board.landKey);
 c.save();c.beginPath();c.rect(x,y,w,h);c.clip();c.globalAlpha=ash ? .50*Math.min(1,(z-16)/8):Math.min(1,(z-19)/23);
 for(let u=Math.floor(x/span)*span;u<x+w;u+=span)
  for(let v=Math.floor(y/span)*span;v<y+h;v+=span)c.drawImage(tile,u,v,span,span);
 c.restore();
}


function releaseCanvas(c){if(c)c.width=c.height=0;}
function releaseImage(image){
 if(!image)return;
 image.onload=image.onerror=null;
 image.removeAttribute?.('src');
}
function releaseTile(tile){if(!tile)return;releaseCanvas(tile.small);releaseCanvas(tile.soil);releaseCanvas(tile);}
function loadSheet(board,file){
 const textures=board.textures;
 if(textures[file])return;
 const image=new Image();textures[file]=image;
 image.onload=()=>{
  // The old load may already be queued when Full/Lite changes. Never bake
  // an obsolete image into the new edition's canvas or cache.
  if(board.textures!==textures||textures[file]!==image)return;
  if(!image.naturalWidth||!image.naturalHeight)return image.onerror?.();
  const sheet=cutMatte(image,shared);
  textures[file]=sheet;releaseImage(image);
 };
 image.onerror=()=>setTimeout(()=>{if(board.textures===textures&&textures[file]===image){delete textures[file];releaseImage(image);}},3000);
 const shared=file==='special-actors'||file==='standard-evolutions'||file==='articulated'||file==='ostov-walk'||file==='evolution-organs';
 image.src=new URL(variantAsset('visual/'+file+(board.lite||shared?'.webp':'.png'),board.lite&&!shared),import.meta.url).href;
}
function sheetReady(board,file){loadSheet(board,file);return !!board.textures[file]&&!(board.textures[file] instanceof HTMLImageElement);}
function stamp(board,c,file,i,n,x,y,s){
 loadSheet(board,file);
 const im=board.textures[file];
 if(im instanceof HTMLImageElement)return false;
 const cell=im.width/n;c.drawImage(im,i%n*cell,Math.floor(i/n)*cell,cell,cell,x,y,s,s);return true;
}
// Fixed world anchors. Precompose the plinth and the model once per asset,
// irrespective of camera zoom, team, linkage, hit flash or selection.
const lift=[.18,.16,.11,.08,.14,.18, .16,.10,.08,.16,.06,.18, .32,.19,.16,.28,.19,.32, .15,.10,.11,.19,.06,.20];
function contact(c,w,h,y){
 const grad=c.createRadialGradient(0,0,.4,0,0,1);
 grad.addColorStop(0,'#100e0cd9');grad.addColorStop(.79,'#15161698');grad.addColorStop(1,'#15151500');
 c.save();c.translate(0,y);c.scale(w,h);circle(c,0,0,1,grad);c.restore();
}
function platform(c,f,k,floating=false){
 const iris=f==='prism',blue=f==='drift';
 if(!floating)contact(c,1.23,.54,.51);
 if(iris){
  const ring=[[0,-.12],[.73,.08],[1.04,.47],[.69,.78],[0,.91],[-.69,.78],[-1.04,.47],[-.73,.08]];
  path(c,ring.map(([a,b])=>[a,b+.12]),'#504260','#382d4a',.035);
  path(c,ring,'#e1d6e0','#8c78a7',.038);
  path(c,ring.map(([a,b])=>[a*.83,.44+(b-.44)*.81]),'#45315e','#ad8acc',.04);
  ellipse(c,0,.48,.68,.26,'#875ab5','#e7b6ff',.055);
 }else{
  const outline=[[-.78,-.13],[.78,-.13],[1.08,.14],[1.08,.69],[.84,.89],[-.84,.89],[-1.08,.69],[-1.08,.14]];
  path(c,outline.map(([a,b])=>[a,b+.10]),'#2c3340','#232329',.036);
  path(c,outline,blue?'#637e9e':'#797372','#30333b',.04);
  for(const s of [-1,1]){
   line(c,s*.83,.835,s*1.03,.68,blue?'#81e9ff':'#ffb743',.059);
   line(c,s*.72,.925,s*.46,.925,'#abb8c0',.035);
  }
 }
 if(!iris)contact(c,1,.46,.39);else ellipse(c,0,.46,.53,.2,'#ca99ed','#f0cdff',.02);
}
function front(c,f,k){
 if(f==='prism'){
  // Contain the bottom tip of the rift inside the crystal socket.
  for(const s of [-1,1]){
   path(c,[[0,.82],[s*.38,.7],[s*.76,.62],[s*.54,.90],[0,1.02]],'#ac98bf','#554769',.026);
   path(c,[[0,.82],[s*.38,.7],[s*.76,.62],[s*.49,.81],[0,.89]],'#fff4f5');
  }
  path(c,[[-.24,.81],[0,.68],[.24,.81],[0,1]],'#614587','#e0c3ff',.03);
 }
}
// Ground-level details are constrained by the exact cells reported by the match.
// Never shift a structure's hitbox or its selection center to fit the artwork.
function footing(board,x,y,r){
 const reach=r*1.6;
 let edge=reach;
 for(let j=Math.floor(y-reach);j<=y+reach;j++)for(let i=Math.floor(x-reach);i<=x+reach;i++){
  if(i>=0&&j>=0&&i<board.w&&j<board.h&&board.prevTerrain[j*board.w+i]==='.')continue;
  const dx=Math.max(i-x,x-i-1,0),dy=Math.max(j-y,y-j-1,0);
  edge=Math.min(edge,Math.hypot(dx,dy));
 }
 return edge;
}
// Close-up geology uses the map artist's actual rock material, in continuous
// world UVs. A soft interior mask fades it into the illustrated ridge, without
// exposing movement-cell borders. Lite uses a small source and smaller cache.
function geologyTile(img){
 const W=img.naturalWidth,H=img.naturalHeight,px=Math.max(1,Math.floor(W*.12)),py=Math.max(1,Math.floor(H*.12));
 const w=W-px,h=H-py,inter=canvas();inter.width=w;inter.height=H;
 const a=inter.getContext('2d');a.drawImage(img,0,0);
 const edge=canvas();edge.width=px;edge.height=H;
 let e=edge.getContext('2d');e.drawImage(img,-w,0);
 let grad=e.createLinearGradient(0,0,px,0);grad.addColorStop(0,'#000');grad.addColorStop(1,'#0000');
 e.globalCompositeOperation='destination-in';e.fillStyle=grad;e.fillRect(0,0,px,H);a.drawImage(edge,0,0);
 const t=canvas();t.width=w;t.height=h;const c=t.getContext('2d');c.drawImage(inter,0,0);
 edge.width=w;edge.height=py;e=edge.getContext('2d');e.drawImage(inter,0,-h);
 grad=e.createLinearGradient(0,0,0,py);grad.addColorStop(0,'#000');grad.addColorStop(1,'#0000');
 e.globalCompositeOperation='destination-in';e.fillStyle=grad;e.fillRect(0,0,w,py);c.drawImage(edge,0,0);
 releaseCanvas(edge);releaseCanvas(inter);return t;
}
function paintStoneMaterial(board,c,x,y,w,h,zoom){
 const id=board.landKey.replace(/[0-9]/g,'');
 if(zoom<15||!['delta','ring','quarry'].includes(id))return;
 let material=board.stoneMaterial;
 if(!material){
  const image=new Image();material=board.stoneMaterial={image,ready:false,chunks:new Map()};
  image.decoding='async';image.fetchPriority='low';
  image.onload=()=>{if(board.stoneMaterial!==material)return;material.tile=geologyTile(image);material.ready=true;board.mapVersion++;board.fullGround=true;board.prevProjection=null;board.onLandscape?.();};
  image.src=new URL(variantAsset('visual/'+id+'-stone.webp',board.lite),import.meta.url).href;
 }
 if(!material.ready)return;
 const side=12,pix=board.lite?20:24,border=side+2,tr=board.prevTerrain,W=board.w,H=board.h;
 const lastX=Math.min(Math.ceil(W/side),Math.ceil((x+w)/side)),lastY=Math.min(Math.ceil(H/side),Math.ceil((y+h)/side));
 const rock=(i,j)=>i>=0&&j>=0&&i<W&&j<H&&tr[j*W+i]==='#';
 c.save();c.beginPath();c.rect(x,y,w,h);c.clip();
 for(let cy=Math.max(0,Math.floor(y/side));cy<lastY;cy++)for(let cx=Math.max(0,Math.floor(x/side));cx<lastX;cx++){
  const X=cx*side,Y=cy*side,key=cy*1024+cx,cache=material.chunks;
  let v=cache.get(key);
  if(!v||v.version!==board.rockVersion){
   // Skip vanished obstacles and avoid allocating/rasterising all-empty tiles.
   let any=false,signature='';
   for(let j=Y-2;j<Y+side+2;j++){
    const row=(j<0||j>=H)?'':tr.slice(j*W+Math.max(0,X-2),j*W+Math.min(W,X+side+2));
    signature+=row+'|';any||=row.includes('#');
   }
   if(!v||v.signature!==signature){
    releaseCanvas(v?.image);v={image:null,signature};
    if(any){
     let covered=false;
     const mask=canvas();mask.width=mask.height=border;const mc=mask.getContext('2d'),im=mc.createImageData(border,border);
     for(let j=-1;j<=side;j++)for(let i=-1;i<=side;i++){
      const u=X+i,t=Y+j;
      if(!rock(u,t))continue;
      let count=0;for(let b=-1;b<2;b++)for(let a=-1;a<2;a++)if(rock(u+a,t+b))count++;
      const alpha=count===9?173:count>=7?103:count>=5?47:15;
      im.data[((j+1)*border+i+1)*4+3]=alpha;
      covered=true; // neighbouring rocks can feather into an otherwise empty chunk
     }
     if(covered){
      mc.putImageData(im,0,0);const dst=canvas(),N=side*pix;dst.width=dst.height=N;
      const g=dst.getContext('2d'),img=material.tile,halfW=img.width/2,halfH=img.height/2;
      g.drawImage(img,(cx%2)*halfW,(cy%2)*halfH,halfW,halfH,0,0,N,N);
      g.globalCompositeOperation='destination-in';g.drawImage(mask,-pix,-pix,(side+2)*pix,(side+2)*pix);
      v.image=dst;
     }
     // The small scratch bitmap is no longer needed, even for an empty edge.
     releaseCanvas(mask);
    }
   }
   v.version=board.rockVersion;
  }
  cache.delete(key);cache.set(key,v);
  if(cache.size>(board.lite?24:40)){const first=cache.keys().next().value;releaseCanvas(cache.get(first)?.image);cache.delete(first);}
  if(v.image)c.drawImage(v.image,X,Y,side,side);
 }
 c.restore();
}
function landscapeMotion(board,c,now,left,top,right,bottom){
 const water=board.landKey.startsWith('dams'),ember=board.landKey.startsWith('delta');
 if(!water&&!ember)return;
 const W=board.w;
 let budget=40;
 for(let j=Math.max(1,Math.floor(top));j<Math.min(board.h-1,bottom);j++){
  for(let i=Math.max(1,Math.floor(left));i<Math.min(W-1,right);i++){
   const q=j*W+i;
   if(board.prevTerrain[q]!=='#'||board.prevFog[q]!=='2')continue;
   const v=hash(i,j,67);
   if(v>.49)continue;
   const t=(now*.00047+hash(i,j,81))%1;
   c.globalAlpha=.74*Math.sin(t*Math.PI);
   if(water){
    const x=i+.21+t*.33,y=j+.25+v;
    line(c,x,y,x+.22,y-.04,'#b3f5eb',.026);
    line(c,x+.1,y+.08,x+.19,y+.067,'#daffff',.016);
   }else{
    const x=i+.31+v+.14*t,y=j+.55-.79*t;
    circle(c,x,y,.07,'#ff632b73');circle(c,x,y,.029,'#ffd688');
   }
   if(--budget<=0){c.globalAlpha=1;return}
  }
 }
 c.globalAlpha=1;
}


function planted(board,c,f,k,slot,stage,x,y,r,modern=-1,organ=-1,turret=false){
 const rise=irisVisualRise(f,k,r);
 // While a cold new sheet loads, reuse the exact historical/base sprite.
 // Separate cache keys prevent Classic and Standard forms sharing a tile.
 if(modern>=0){loadSheet(board,'standard-evolutions');if(board.textures['standard-evolutions'] instanceof HTMLImageElement)modern=-1;}
 const evolved=stage>=0||modern>=0||organ>=0;
 const key=organ>=0?90+organ:turret?92:modern>=0?64+modern:stage<0?slot:24+stage;
 let tile=board.groundedSprites.get(key);
 if(!tile){
  tile=canvas();tile.width=tile.height=256;
  const g=tile.getContext('2d');g.setTransform(80,0,0,80,128,128);
  // The buried models include their own contact soil. No pedestal or cast shadow.
  const buried=!evolved&&f==='bastion'&&(k==='tower'||k==='node');
  if(!buried&&f!=='bastion')platform(g,f,k,!!rise);
  const size=evolved?2.27:f==='prism'?2.23:2.41;
  const py=buried?0:evolved?-.14:f==='bastion'&&k!=='tower'?-.035:-lift[slot];
  const ok=stamp(board,g,organ>=0?'evolution-organs':turret?'articulated':modern>=0?'standard-evolutions':stage>=0?'growth':'sites',organ>=0?organ:turret?0:modern>=0?modern:stage>=0?stage:slot,organ>=0?2:turret?4:evolved?4:6,-size/2,py-size/2,size);
  if(!ok)return false;
  if(f!=='bastion'||!evolved)front(g,f,k);
  // Ground shadow remains at (x,y); do not bake it into a raised Iris hull.
  if(!rise)silhouette(g,tile);
  const bed=canvas();bed.width=bed.height=256;const dirt=bed.getContext('2d');dirt.setTransform(80,0,0,80,128,128);
  rootBed(dirt,f,key);
  tile.soil=bed;
  board.groundedSprites.set(key,tile);
 }
 const edge=footing(board,x,y,r);
 const reach=1.6*r;
 if(board.fastTiles&&edge>=reach){
  const n=Math.ceil(reach*board.zoomPixels)*2;
  if(n>0&&n<=256){
   // The existing low-quality composite still needs only one blit. Its
   // top padding holds the airborne body; soil stays centred on the tile.
   const pad=Math.round(rise*board.zoomPixels),size=n/board.zoomPixels;
   if(tile.small?.width!==n||tile.small?.height!==n+pad){
    const t=tile.small=canvas();t.width=n;t.height=n+pad;
    const g=t.getContext('2d');g.drawImage(tile.soil,0,pad,n,n);g.drawImage(tile,0,0,n,n);
   }
   c.imageSmoothingEnabled=false;c.drawImage(tile.small,x-size/2,y-size/2-pad/board.zoomPixels,size,(n+pad)/board.zoomPixels);c.imageSmoothingEnabled=true;
   return true;
  }
 }
 if(reach>0){
  c.save();
  if(edge<reach){
   c.beginPath();
   for(let j=Math.floor(y-reach);j<=y+reach;j++)for(let i=Math.floor(x-reach);i<=x+reach;i++)
    if(i>=0&&j>=0&&i<board.w&&j<board.h&&board.prevTerrain[j*board.w+i]==='.')c.rect(i,j,1,1);
   c.clip();
  }
  c.drawImage(tile.soil,x-reach,y-reach,reach*2,reach*2);c.restore();
 }
 const scale=Math.min(1.6*r,Math.max(1.25*r,edge*1.28));
 c.drawImage(tile,x-scale,y-scale-rise,scale*2,scale*2);return true;
}

function mountedFrame(board,x,y,r){
 const edge=footing(board,x,y,r),reach=r*1.6,n=Math.ceil(reach*board.zoomPixels)*2;
 const scale=board.fastTiles&&edge>=reach&&n>0&&n<=256?n/board.zoomPixels*.5:Math.min(reach,Math.max(1.25*r,edge*1.28));
 return {x,y:y-lift[3]*scale/1.6,size:2.41*scale/1.6};
}
// Pigmented surfaces and armored plates, not a second selection ring.
// Keep these small, contoured accents on actual opaque hulls.
function ownerHull(c,f,k,r,col,base=false){
 if(!col||k==='ore')return;
 c.save();c.scale(r,r);
 // Hue transfer preserves existing shadow/highlight and texture; a faint
 // transparent pigment pass restores the swatch in very bright metal.
 // The polygon masks sit on the model, not the selection outline.
 const alpha=c.globalAlpha;
 const shape=()=>{
  if(f==='bastion'){
   const sx=base?.39:k==='scout'||k==='guard'?.23:.29,
    sy=base?.19:.27;
   for(const a of twoSides){
    c.beginPath();c.ellipse(a*sx,sy,base?.17:.115,base?.23:.31,a*.24,0,TAU);c.fill();
   }
  }else if(f==='prism'){
   for(const a of twoSides){
    const xx=a*(base?.49:.43), y=base?.12:.10;
    path(c,[[xx-a*.14,y-.18],[xx+a*.09,y-.06],[xx+a*.06,y+.21],[xx-a*.12,y+.12]],col);
   }
  }else{
   for(const a of twoSides){
    const xx=a*(base?.58:.51),y=base?.20:.34;
    path(c,[[xx-.13,y-.12],[xx+.13,y-.12],[xx+.15,y+.09],[xx-.11,y+.14]],col);
   }
  }
 };
 c.fillStyle=col;c.globalCompositeOperation='color';c.globalAlpha=alpha*.96;shape();
 c.globalCompositeOperation='source-over';c.globalAlpha=alpha*.18;c.fillStyle=col;shape();
 c.restore();
}
function driveParts(c,f,k,r,now,id){
 // A few advancing tread segments or illuminated drive elements. No
 // effect on walking speed/heading or unit dimensions, and no particles.
 const p=movingPartPhase(now,id);
 if(f==='forge'&&(k==='heavy'||k==='guard')){
  for(const a of twoSides)for(let j=0;j<3;j++){
   const y=r*(-.49+((j+p)%3)*.39);
   line(c,a*r*.89-r*.07,y,a*r*.89+r*.07,y,'#9eacac',r*.048);
  }
 }else if(f==='drift'){
  for(const a of twoSides){const y=r*(.49+.08*Math.sin(p*TAU));
   ellipse(c,a*r*.48,y,r*.12,r*.065,'#89d6efcc');
  }
 }
}
function productionCycle(c,f,x,y,r,now,id){
 const p=movingPartPhase(now,id),lift=Math.sin(p*TAU);
 c.save();c.translate(x,y);c.scale(r,r);
 if(f==='forge'||f==='drift'){
  // Mechanical handling arms reciprocate beside the visible hatch.
  const col=f==='forge'?'#d7baa0':'#b5d7ea';
  for(const a of twoSides){
   const v=.12+.10*lift;
   line(c,a*.57,.38,a*(.39-v),.24,col,.085);
   ellipse(c,a*(.39-v),.24,.095,.065,'#586577','#eee5d0',.024);
  }
 }else if(f==='prism'){
  for(const a of twoSides)diamond(c,a*(.32+.08*lift),-.08+.06*lift,.105,'#f9d5ff','#8c68a0',.03);
 }else if(f==='bastion'){
  for(const a of twoSides)ellipse(c,a*.33,.33,.16+.04*lift,.22+.025*lift,'#d1b86da8','#756631',.032);
 }
 c.restore();
}

function spores(field){
 if(field.sporeBrush)return field.sporeBrush;
 const t=field.sporeBrush=canvas();t.width=t.height=64;
 const g=t.getContext('2d'),v=g.createRadialGradient(32,32,1,32,32,32);
 v.addColorStop(0,'#677523cb');v.addColorStop(.51,'#545926a9');v.addColorStop(1,'#4e512200');
 circle(g,32,32,32,v);
 for(let i=0;i<110;i++){
  const a=hash(i,55)*TAU,r=hash(i,88)*26,x=32+Math.cos(a)*r,y=32+Math.sin(a)*r;
  circle(g,x,y,hash(i,12)*2+.3,i%4?'#413f297d':'#9baf4e94');
 }
 return t;
}
// Only visible hostile forbidden-build cells from the server's personal view.
// No expansion radius, owner, TTL or hidden source is inferred here.
export function displayTerrain(state){
 const personal=state.terrain||'',initial=state.publicTerrain;
 return typeof initial==='string'&&initial.length===personal.length&&personal.includes('?')?personal.replace(/\?/g,(_,i)=>initial[i]):personal;
}
export function fogOpacity(code,publicMap=false){
 return code===50?0:publicMap?(code===49?84:112):(code===49?162:255);
}
export function rememberedOreMarker(memory,i,visible,live){
 if(visible)return live?'live':'spent';
 return memory?.[i]===0?'spent':'remembered';
}
export function visibleForbiddenSlime(raw,fog,w,h){
 const n=w*h;if(typeof raw!=='string'||!raw||!standardVisualBoard(w)||!Number.isSafeInteger(h)||h<=0||typeof fog!=='string'||fog.length!==n)return null;
 const cells=new Uint8Array(n);let any=false;
 for(const run of raw.split(';')){
  if(!run)continue;const [a,len,...tail]=run.split(',').map(Number);
  if(tail.length||!Number.isSafeInteger(a)||!Number.isSafeInteger(len)||a<0||len<=0||a+len>n)continue;
  for(let i=a;i<a+len;i++)if(fog[i]==='2'){cells[i]=1;any=true;}
 }
 return any?cells:null;
}
function paintForbiddenSlime(c,board,left,top,right,bottom){
 const cells=board.forbiddenSlime;if(!cells)return;
 const x0=Math.max(0,Math.floor(left)),y0=Math.max(0,Math.floor(top)),x1=Math.min(board.w,Math.ceil(right)),y1=Math.min(board.h,Math.ceil(bottom));
 let any=false;c.beginPath();
 for(let y=y0;y<y1;y++)for(let x=x0;x<x1;x++){
  const i=y*board.w+x;if(!cells[i]||board.prevFog?.[i]!=='2'||board.prevTerrain?.[i]!=='.')continue;
  c.rect(x,y,1,1);any=true;
 }
 if(any){c.fillStyle='#66752755';c.fill();}
}
function layer(field,raw,w,h){
 if(field.overlayKey===raw&&field.layerW===w&&field.layerH===h)return;
 field.layerW=w;field.layerH=h;field.overlayKey=raw;field.pools=[];
 if(!raw){releaseCanvas(field.moss);field.moss=null;field.mossBounds=null;field.bits=null;field.cellCount=0;return}
 const bits=new Uint8Array(w*h),cells=[];
 for(const run of raw.split(';')){
  if(!run)continue;
  const [a,b,d]=run.split(',');
  if(d!==undefined){field.pools.push([a,+b,+d]);continue}
  for(let i=+a,end=Math.min(w*h,i+(+b));i<end;i++)if(!bits[i]){bits[i]=1;cells.push(i)}
 }
 if(field.moss&&field.bits?.length===bits.length&&cells.length===field.cellCount&&cells.every(i=>field.bits[i]))return;
 field.bits=bits;field.cellCount=cells.length;
 const surface=field.moss||canvas(),scale=field.lite?12:20;
 // Bound the texture to the reported cells, rounded in eight-cell chunks.
 // Three cells of padding cover every spore and vein; clipping at the map
 // boundary exactly matches the old whole-map backing canvas.
 let x0=w,y0=h,x1=0,y1=0;
 for(const i of cells){const x=i%w,y=Math.floor(i/w);x0=Math.min(x0,x);y0=Math.min(y0,y);x1=Math.max(x1,x+1);y1=Math.max(y1,y+1);}
 const chunk=8;
 if(cells.length){x0=Math.max(0,Math.floor((x0-3)/chunk)*chunk);y0=Math.max(0,Math.floor((y0-3)/chunk)*chunk);
  x1=Math.min(w,Math.ceil((x1+3)/chunk)*chunk);y1=Math.min(h,Math.ceil((y1+3)/chunk)*chunk);}
 else{x0=y0=0;x1=y1=1;}
 const width=(x1-x0)*scale,height=(y1-y0)*scale;
 const resized=surface.width!==width||surface.height!==height;
 if(surface.width!==width)surface.width=width;
 if(surface.height!==height)surface.height=height;
 const ctx=surface.getContext('2d');field.moss=surface;field.mossBounds={x:x0,y:y0,w:x1-x0,h:y1-y0,scale};
 ctx.setTransform(1,0,0,1,0,0);
 if(!resized)ctx.clearRect(0,0,width,height);
 ctx.setTransform(1,0,0,1,-x0*scale,-y0*scale);
 const center=i=>[(i%w+.27+.46*hash(i,8))*scale,(Math.floor(i/w)+.27+.46*hash(i,13))*scale];
 for(const i of cells){
  const [x,y]=center(i);
  if(!field.lite){const r=scale*(.89+hash(i,1)*.32);ctx.drawImage(spores(field),x-r,y-r,2*r,2*r);continue}
  circle(ctx,x,y,8+hash(i,1)*2,'#597b26');
  circle(ctx,x+hash(i,3)*5,y+hash(i,4)*4,4+hash(i,5)*4,'#698f2c');
 }
 ctx.lineCap='round';
 for(const i of cells){
  const [x,y]=center(i);
  let j=bits[i-w]&&(!bits[i-1]||hash(i,7)>.49)?i-w:i-1;
  if(!field.lite){
   if(hash(i,78)<.19)continue;
   const diag=i-w+(hash(i,84)>.5?1:-1);
   if(i%w>0&&i%w<w-1&&bits[diag]&&hash(i,17)<.65)j=diag;
  }
  if(!bits[j]||(j===i-1&&i%w===0))continue;
  const [a,b]=center(j);
  ctx.beginPath();ctx.moveTo(x,y);ctx.quadraticCurveTo((x+a)/2+hash(i,9)*8-4,(y+b)/2+hash(i,10)*8-4,a,b);
  if(!field.lite){
   const turn=hash(i,123)>.5?1:-1;
   const mx=(x+a)/2+turn*(b-y)*.22,my=(y+b)/2-turn*(a-x)*.22;
   ctx.beginPath();ctx.moveTo(x,y);
   ctx.bezierCurveTo(x+(b-y)*turn*.46,y-(a-x)*turn*.46,mx,my,a,b);
   ctx.lineWidth=2.6;ctx.strokeStyle='#22190fb0';ctx.stroke();
   ctx.lineWidth=1.4;ctx.strokeStyle='#78632b';ctx.stroke();
   ctx.lineWidth=.52;ctx.strokeStyle='#c2b34eab';ctx.stroke();
   const dx=(b-y)*.34,dy=(x-a)*.34;
   ctx.beginPath();ctx.moveTo(x,y);ctx.quadraticCurveTo(x-dx,y+dy,x-dx*1.6,y+dy*1.5);
   ctx.lineWidth=.82;ctx.strokeStyle='#362710ad';ctx.stroke();
   if(hash(i,17)<.31)circle(ctx,x,y,1.05,'#c7e649b9');
   continue;
  }
  ctx.lineWidth=1.5;ctx.strokeStyle='#385520';ctx.stroke();ctx.lineWidth=.55;ctx.strokeStyle='#b4d644';ctx.stroke();
  if(hash(i,17)<.32)circle(ctx,x,y,1.3,'#cef861');
 }
}
const TAU=Math.PI*2;
export const buildings=new Set(['bastion_tumor','hq','yard','depot','tower','node','lab','siphon']);
export const mobiles=new Set(['bastion_carrier','rocket','star','nurse','borer','worker','scout','guard','heavy','repairer','interceptor','observer','bulwark','guide','pulse','suppressor','shield']);
export const buildKinds=['yard','depot','tower','node','lab','hq'];
// A render-only vertical separation in world units. The actor centre, size,
// collision grid, FOW, selection, orders, links and minimap never use this.
export function irisVisualRise(faction,kind,r){
 if(faction!=='prism'||!Number.isFinite(r)||r<=0)return 0;
 if(buildings.has(kind))return Math.min(.8,.62*r);
 if(mobiles.has(kind))return Math.min(.42,.84*r);
 return 0;
}
// Only a low visual hover for the existing Welts Salute sprite; the ordinary
// server actor, grid position, path, combat and hitbox remain unchanged.
export function actorVisualRise(faction,kind,r){
 if(faction==='drift'&&kind==='rocket'&&Number.isFinite(r)&&r>0)return Math.min(.25,.36*r);
 return irisVisualRise(faction,kind,r);
}
function irisContact(c,x,y,r,building){
 ellipse(c,x,y+r*(building?.41:.30),r*(building?1.12:.94),r*(building?.48:.45),'#161c2f66');
}
const rock=['#6f7776','#78817e','#888c81','#687372','#92958a'];
const salt=['#adb1a1','#b5b8a5','#bec0aa','#c3c4b1','#c8c8b8','#cfcfbe','#d5d4c3','#d9d9c8'];
const miniSalt=['#a99d87','#aca089','#b1a58d','#a59982','#a89b84','#aea18a','#a79c86','#ab9f8b'];
const miniRock=['#5f5e56','#67635a','#6a675d','#5b5b54','#6f6a60'];
const themes={
 quarry:{salt:['#ad8d6f','#bc9b79','#c0a17d','#c7a785','#ccad8b','#d3b591','#dbbb9a','#dfc2a4'],rock:['#72543f','#795a45','#936c52','#654d3f','#8a6852'],miniSalt:['#b69675','#ba9b7c','#b89879','#bb9a79'],miniRock:['#6c4e41','#755746','#815e47'],veil:[41,32,32],ground:'#2e2627',mini:'#2c2528',smoke:'#352921',edge:'#ab826b65',dust:'#f4d0a56d',darkDust:'#7958443b',rib:'#e1a46d',rockHigh:'#deb28a8c',rockLow:'#543e388e'},
 dams:{salt:['#97aaa7','#a2b6b1','#a5b6af','#adc0b8','#b6c8bb','#bfd0c3','#c5d0c4','#cbd3c8'],rock:['#355957','#3c6362','#3d6060','#39605d','#466d68'],miniSalt:['#9ab4aa','#a9bdb0','#a3b7af','#9cb7ad'],miniRock:['#365b59','#456865','#365f60'],veil:[18,38,42],ground:'#172e34',mini:'#192e33',smoke:'#1b3033',edge:'#6e958f5c',dust:'#dfefe443',darkDust:'#466a6225',rib:'#90ada2',rockHigh:'#9cb9a994',rockLow:'#203c4689'},
 ring:{salt,rock,miniSalt,miniRock,veil:[18,36,37],ground:'#162a2b',mini:'#13282a',smoke:'#142729',edge:'#8faaa05c',dust:'#f0f3db50',darkDust:'#667f731f',rib:'#a4b09a',rockHigh:'#ced1ba76',rockLow:'#485f5e74'},
 delta:{salt:['#a7878f','#b08e95','#b9979d','#c19fa2','#c7a6a7','#cfadae','#d2b3b0','#d7b8b3'],rock:['#655971','#6e5972','#76617a','#5a526d','#806a82'],miniSalt:['#a6848c','#ab8b94','#af9196','#9f8291','#a58791','#ac8c94','#a7868d','#b09198'],miniRock:['#65546b','#705872','#6a5a70','#5f536a','#7f6a82'],veil:[32,30,45],ground:'#211e2c',mini:'#221e31',smoke:'#272335',edge:'#a595a45c',dust:'#ecc0a554',darkDust:'#6746642c',rib:'#aa7f96',rockHigh:'#c193a77a',rockLow:'#443b5884'}
};
export function hash(x,y,n=0){let a=(Math.imul(x+23,374761393)+Math.imul(y+57,668265263)+Math.imul(n+97,951274213))|0;a=Math.imul(a^(a>>>13),1274126177);return((a^(a>>>16))>>>0)/4294967296;}
const defaultRadius={hq:1.25,yard:.87,depot:.69,tower:.66,relay:.59,ore:.71,worker:.26,scout:.30,guard:.35,heavy:.47,repairer:.30,interceptor:.29,observer:.28};
export function radius(kind,rules){return (kind==='siphon'?rules?.sites?.prism?.siphon?.radius:null)||rules?.kinds?.[kind]?.radius||defaultRadius[kind]||.4;}
export const compactName={bastion_larva:'Личинка',bastion_cocoon:'Кокон',bastion_tumor:'Опухоль',bastion_carrier:'Носитель',hq:'Штаб',yard:'Цех',depot:'Склад',tower:'Вышка',worker:'Рабочий',scout:'Разведчик',guard:'Страж',heavy:'Таран',ore:'Жила соли',relay:'Точка контроля',repairer:'Ремонтник',interceptor:'Перехватчик',observer:'Дозорный',bulwark:'Заслон',guide:'Проводник',pulse:'Импульсник',suppressor:'Подавитель',shield:'Щитовик',bastion_pair:'Звено'};
const glyph={
 hq:'M4 23V10L15 4l11 6v13l-11 5z M10 22V12h10v10 M15 7v4',yard:'M4 25V14l6 3v-6l6 3V7h5l2 13h3v5z M9 21h2m4 0h2m4 0h2',depot:'M4 10l11-6 11 6v11l-11 6-11-6z M4 10l11 6 11-6m-11 6v11M9 7l12 6',tower:'M8 26l4-13h6l4 13M7 26h16M8 10l7-5 7 5-7 5zM15 5V2',worker:'M6 21l5-4v-6l5-5 5 5v6l4 4-5 4-4-4-4 4z M14 13h4',scout:'M3 22l13-16 13 16-9-3-4 7-4-7z M16 9v9',guard:'M16 5l11 5-2 11-9 6-9-6-2-11z M16 10v12m-5-7h10',heavy:'M5 8h6v5h10V8h6v14h-6v-4H11v4H5z M15 13V6h2v7',ore:'M6 18l7-13 9 3 4 11-8 7-9-2z M13 5l4 10 5-7m-5 7l1 11m-1-11L6 18',relay:'M7 23h18M11 23l5-17 5 17M7 8a12 12 0 0 0 0 10m18-10a12 12 0 0 1 0 10',oreUI:'M6 18l7-13 9 3 4 11-8 7-9-2z M13 5l4 10 5-7m-5 7l1 11m-1-11L6 18',pop:'M16 6a5 5 0 1 1 0 10 5 5 0 0 1 0-10m-9 20v-3c0-7 18-7 18 0v3',move:'M16 4v24M4 16h24m-16-8 4-4 4 4m-8 16 4 4 4-4M8 12l-4 4 4 4m16-8 4 4-4 4',attack:'M16 7a9 9 0 1 1 0 18 9 9 0 0 1 0-18m0-4v8m0 10v8M3 16h8m10 0h8',mine:'M7 7c7-5 15-1 20 7M7 25l13-16M20 20l5 4m-7 3h8',stop:'M7 7h18v18H7z',build:'M5 26l11-12m-3-5 5-5 9 9-5 5-3-5-5-1zM7 24l2 2',cancel:'M8 8l16 16M24 8L8 24',ping:'M16 28s9-9 9-16a9 9 0 1 0-18 0c0 7 9 16 9 16z M16 9a3 3 0 1 1 0 6 3 3 0 0 1 0-6',clock:'M16 5a11 11 0 1 1 0 22 11 11 0 0 1 0-22m0 5v7l5 3',focus:'M12 5H5v7m15-7h7v7M5 20v7h7m8 0h7v-7m-11-8a4 4 0 1 1 0 8 4 4 0 0 1 0-8',menu:'M6 9h20M6 16h20M6 23h20',chevron:'M11 6l10 10-10 10',signal:'M7 23v-5m6 5v-9m6 9V10m6 13V6',back:'M21 6l-10 10 10 10',help:'M12 10a5 5 0 1 1 8 4c-4 3-4 4-4 5m0 4h.01',workerAll:'M4 16l5-5 5 5-5 5zm14 0 5-5 5 5-5 5zm-7 8 5-5 5 5-5 5z',frame:'M10 5H5v5m17-5h5v5M5 22v5h5m12 0h5v-5',cursor:'M7 5l18 11-8 2-4 8z',flag:'M7 29V4m0 1h16l-4 6 4 6H7',alarm:'M16 5L28 26H4z M16 12v6m0 4h.01',zoom:'M13 5a8 8 0 1 1 0 16 8 8 0 0 1 0-16m6 14 8 8',light:'M17 3 8 17h7l-1 12 10-15h-7z'
};
Object.assign(glyph,{
 shield:'M4 7l3 15 9 6 9-6 3-15-12-3-12 3z M8 12h16m-8 1v10',bastion_pair:'M3 8v11l6 5 6-5V8L9 5 3 8zM17 10l6-4 6 4v11l-6 4-6-4V10zm6 0v11',
 suppressor:'M5 24l4-7h14l4 7m-17-7V8l3-3h6l3 3v9m-6-12v8m-7 11h14',
 patrol:'M5 11h20m-5-5 5 5-5 5m7 6H7m5-5-5 5 5 5',hold:'M8 5H5v22h3m16-22h3v22h-3M12 12h8v8h-8z',rally:'M9 29V4m0 1h16l-4 5 4 5H9m-4 14h10',
 repairer:'M6 22V10h8v8l4 4z M17 12h10M22 7v10',interceptor:'M4 23 16 6l12 17-8-4-4 5-4-5z M16 11v6',
 observer:'M16 5 28 16 16 27 4 16z M12 16a4 4 0 1 1 8 0 4 4 0 1 1-8 0',tech:'M12 4h8m-6 0v9L7 25h18l-7-12V4M11 20h10',
 bulwark:'M4 8h24v10l-12 8L4 18z M7 12h18 M12 14v6m8-6v6',guide:'M8 5h4L9 16l3 11H8L4 16zM20 5h4l4 11-4 11h-4l3-11zM16 7v18',pulse:'M10 6 6 11l1 10 5 4m10-19 4 5-1 10-5 4M16 10v12m-5-6h10'
});
export function icon(name, cls=''){return `<svg class="${cls}" width="24" height="24" viewBox="0 0 32 32" fill="none" stroke="currentColor" stroke-width="1.7" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true"><path d="${glyph[name]||glyph.focus}"/></svg>`;}
const xy=[[-1,0],[1,0],[0,-1],[0,1]];
const P=32;
// A zero shield in a new snapshot is meaningful if its recorded capacity
// is positive. Old archives lack that capacity: infer only when they
// actually recorded a positive shield, never from today's building rules.
export function shieldBarCapacity(e,rules,faction){
 if(e.maxShield>0)return e.maxShield;
 if(!(e.shield>0))return 0;
 return Math.max(e.shield,rules?.rosters?.[faction]?.[e.kind]?.shield||0);
}
const canvas=()=>document.createElement('canvas');
const spriteSize=112,spriteSpan=2.8;
// Authored volumes are baked offline. An atlas is fetched once per encountered
// faction, at low priority; the cached Canvas shape remains available while it
// loads (including an old browser which cannot decode the image).
const hullAtlases=new Map();
function factionAtlas(faction){
 let atlas=hullAtlases.get(faction);
 if(!atlas){
  const image=new Image();atlas={image,ready:false};hullAtlases.set(faction,atlas);
  image.decoding='async';image.fetchPriority='low';
  image.src=new URL('./assets/visual/'+faction+'.png',import.meta.url).href;
  image.decode().then(()=>{atlas.ready=image.naturalWidth===hullCell*hullColumns&&image.naturalHeight===hullCell*hullRows;},()=>{});
 }
 return atlas;
}

// One original material sheet, no map layout or visibility in the bitmap.
// Each entry holds a trigger cell and the origin of a 7x7 replacement.
// The strip below the square map contains the same ground with that pass open.
const terrainPatches={"ring65":[[1396,29,19],[2036,19,29],[2056,39,29],[2696,29,39]],"ring77":[[2039,35,24],[2875,24,35],[2897,46,35],[3733,35,46]],"ring89":[[2802,41,29],[3858,29,41],[3882,53,41],[4938,41,53]],"delta65":[[1405,37,18],[1581,18,21],[2643,40,37],[2819,21,40]]};
const portedLandscapeSizes={aqueduct:160,'pinnacle-grove':176,gorges:178};
const isPortedLandscape=key=>Object.hasOwn(portedLandscapeSizes,key);
export function terrainKey(id,w,h){
 if(w!==h)return '';
 if(isPortedLandscape(id)&&portedLandscapeSizes[id]===w)return id;
 if(id==='reservoir'&&w===154)return 'reservoir-standard';
 if(w>89)w/=2;
 if(id==='reservoir')return id;
 if((id==='ring'||id==='delta')&&[65,77,89].includes(w))return id+w;
 if((id==='quarry'||id==='dams')&&[65,77].includes(w))return id+w;
 return '';
}
let neutralAtlas=null,neutralReady=false;
function blitNeutral(c,slot,x,y,r){
 if(!neutralAtlas){
  const image=neutralAtlas=new Image();
  image.decoding='async';image.fetchPriority='low';
  image.src=new URL('./assets/visual/neutral.png',import.meta.url).href;
  image.decode().then(()=>{neutralReady=image.naturalWidth===hullCell*2&&image.naturalHeight===hullCell;},()=>{});
 }
 if(!neutralReady)return false;
 const d=r*spriteSpan;
 c.drawImage(neutralAtlas,slot*hullCell,0,hullCell,hullCell,x-d*.5,y-d*.5,d,d);return true;
}

const routeInk=['#c6f7dfb0','#ffe0a6e3','#fa776cea','#9fc6e5bb','#7edbffee'];
const routeDash=[.15,.18], noDash=[], noSites=[];
const renderOrder=(a,b)=>a.relay!==b.relay?(a.relay?-1:1):a.ry-b.ry;
const relaySpokes=Array.from({length:8},(_,i)=>[Math.cos(i*TAU/8),Math.sin(i*TAU/8)]);
const clamp=(x,a,b)=>Math.max(a,Math.min(x,b));
const clockTickMS=100;
function rect(ctx,x,y,w,h,fill){ctx.fillStyle=fill;ctx.fillRect(x,y,w,h);}
function diamond(c,x,y,r,fill,ink,width=1){c.beginPath();c.moveTo(x,y-r);c.lineTo(x+r,y);c.lineTo(x,y+r);c.lineTo(x-r,y);c.closePath();if(fill){c.fillStyle=fill;c.fill();}if(ink){c.strokeStyle=ink;c.lineWidth=width;c.stroke();}}
const siteDash=[2.5,2],queueDash=[.09,.16];
function path(ctx,points,fill,stroke,width=1){ctx.beginPath();for(let i=0;i<points.length;i++){const [x,y]=points[i];if(i)ctx.lineTo(x,y);else ctx.moveTo(x,y);}ctx.closePath();if(fill){ctx.fillStyle=fill;ctx.fill();}if(stroke){ctx.strokeStyle=stroke;ctx.lineWidth=width;ctx.stroke();}}
function triangle(ctx,x0,y0,x1,y1,x2,y2,fill,stroke,width){ctx.beginPath();ctx.moveTo(x0,y0);ctx.lineTo(x1,y1);ctx.lineTo(x2,y2);ctx.closePath();ctx.fillStyle=fill;ctx.fill();ctx.strokeStyle=stroke;ctx.lineWidth=width;ctx.stroke();}
// Field lines sit on the ground, below sprites and build-grid warnings.
const supportInk={forge:'#ffd18cc2',drift:'#83dff5c2',prism:'#d4b8ffca'};
function paintSupportFields(c,board,rules,you,selected,mode,hover,z,left,top,right,bottom){
 if(!selected.size&&!(mode?.kind==='node'&&hover?.point))return;
 function paint(f,x,y){
  const r=rules?.sites?.[f]?.node?.supportRadius;
  if(!(r>0)||x+r<left||x-r>right||y+r<top||y-r>bottom)return;
  c.save();c.beginPath();c.arc(x,y,r,0,TAU);
  c.lineWidth=2.8/z;c.strokeStyle='#18252b9e';c.stroke();
  c.lineWidth=1.35/z;c.strokeStyle=supportInk[f]||'#e4f2e8cc';c.stroke();c.restore();
 }
 if(mode?.kind==='node'&&hover?.point)paint(board.faction(you),hover.point.x,hover.point.y);
 for(const id of selected){
  const e=board.displayed.get(id)?.e;
  if(e?.kind!=='node'||!(e.hp>0&&e.build>=1)||e.moving)continue;
  // A disclosed enemy base in remembered terrain is not a live sight source.
  if(e.owner!==you&&board.prevFog?.[Math.floor(e.y)*board.w+Math.floor(e.x)]!=='2')continue;
  paint(board.faction(e.owner),e.x,e.y);
 }
}
function circle(ctx,x,y,r,fill,stroke,width=1){if(r<=0)return;ctx.beginPath();ctx.arc(x,y,r,0,TAU);if(fill){ctx.fillStyle=fill;ctx.fill();}if(stroke){ctx.strokeStyle=stroke;ctx.lineWidth=width;ctx.stroke();}}
function line(ctx,x,y,x2,y2,stroke,w=1){ctx.strokeStyle=stroke;ctx.lineWidth=w;ctx.beginPath();ctx.moveTo(x,y);ctx.lineTo(x2,y2);ctx.stroke();}
function ellipse(ctx,x,y,rx,ry,fill,stroke,w=1){ctx.beginPath();ctx.ellipse(x,y,rx,ry,0,0,TAU);if(fill){ctx.fillStyle=fill;ctx.fill();}if(stroke){ctx.strokeStyle=stroke;ctx.lineWidth=w;ctx.stroke();}}
function ownershipMarker(c,x,y,r,ink,side){
 const border='#18252ddf',d=r*1.29;
 if(side===0){rect(c,x-d,y-d,2*d,2*d,border);rect(c,x-r,y-r,2*r,2*r,ink);}
 else if(side===1)circle(c,x,y,r,ink,border,r*.58);
 else triangle(c,x,y-d,x+d,y+r*.73,x-d,y+r*.73,ink,border,r*.46);
}
function rallyFlag(c,x,y,u=1){line(c,x,y+.08*u,x,y-.56*u,'#182c37',.13*u);line(c,x,y+.08*u,x,y-.56*u,'#d7e7fa',.066*u);triangle(c,x,y-.56*u,x+.46*u,y-.43*u,x,y-.27*u,'#b9dff4','#243c4e',.058*u);}
// Shortest arc, with a bounded angular speed even on a missed frame.
export function smoothHeading(m,goal,now,worker,heavy){
 const gap=now-(m.faceTime??now);
 m.faceTime=now;
 if(m.face==null||gap>430||gap<0)return m.face=goal;
 if(goal===m.face||gap===0)return m.face;
 const dt=Math.min(50,gap),raw=goal-m.face;
 let delta=Math.atan2(Math.sin(raw),Math.cos(raw));
 if(Math.abs(delta)>3.02&&m.spin)delta=m.spin*Math.abs(delta);
 if(Math.abs(delta)<.012)return m.face;
 m.spin=Math.sign(delta);
 const cap=dt*(worker?.022:heavy?.010:.015);
 const step=delta*(1-Math.exp(-dt/(worker?60:heavy?88:65)));
 m.face+=Math.max(-cap,Math.min(cap,step));
 if(Math.abs(m.face)>Math.PI)m.face=Math.atan2(Math.sin(m.face),Math.cos(m.face));
 return m.face;
}
// A single static transparent layer for authored levels. It is cached at
// map load, projected in both quality presets, and always composited
// BELOW the personalised fog. No actor state enters this image.
export function paintElevation(c,tags,w,h,p=4){
 for(let y=0;y<h;y++)for(let x=0;x<w;x++){
  const i=y*w+x,t=tags[i],rx=x*p,ry=y*p;
  if(t==='l')rect(c,rx,ry,p,p,'#31445032');
  else if(t==='c')rect(c,rx,ry,p,p,'#25364238');
  else if(t==='r'){
   rect(c,rx,ry,p,p,'#c7c28c42');
   if(x%2===0)rect(c,rx,ry,1,p,'#f2dfad75');
  }
  if(t==='h'){
   c.fillStyle='#efe0b560';
   if(x>0&&tags[i-1]==='c')c.fillRect(rx,ry,1,p);
   if(x+1<w&&tags[i+1]==='c')c.fillRect(rx+p-1,ry,1,p);
   if(y>0&&tags[i-w]==='c')c.fillRect(rx,ry,p,1);
   if(y+1<h&&tags[i+w]==='c')c.fillRect(rx,ry+p-1,p,1);
  }
 }
}
export class Battlefield {
 constructor(surface,minimap,color,faction=()=>null,isLite=lite){
  this.lite=!!isLite;this.textures={};this.groundedSprites=new Map();this.ultraSheets=new Map();
  loadSheet(this,'sites');loadSheet(this,'growth');loadSheet(this,'articulated');loadSheet(this,'ostov-walk');loadSheet(this,'evolution-organs');
  this.canvas=surface;this.ctx=surface.getContext('2d',{alpha:false});this.mini=minimap;this.mc=minimap.getContext('2d',{alpha:false});
  this.displayed=new Map();this.color=color;this.faction=faction;this.actors=[];this.relays=[];this.sprites=new Map();this.rotations=new Map();this.rotationArea=0;this.routes=[[],[],[],[],[]];this.epoch=0;this.renderEpoch=0;
  this.combat=makeCombat(this.ctx);
  this.lastArrival=0;this.lastTick=-1;this.cadence=100;
  this.terrain=canvas();this.terrainCtx=this.terrain.getContext('2d',{alpha:false});
  this.overview=canvas();this.overviewCtx=this.overview.getContext('2d',{alpha:false});
  this.fog=canvas();this.fogCtx=this.fog.getContext('2d');this.fogPixels=canvas();this.pixelsCtx=this.fogPixels.getContext('2d');
  this.decor=canvas();this.decorCtx=this.decor.getContext('2d');this.changedTiles=[];this.w=0;this.h=0;
  this.groundBuffer=canvas();this.groundContext=this.groundBuffer.getContext('2d',{alpha:false});this.mapVersion=0;this.fogVersion=0;this.dirtyColumns=new Set();this.fullGround=true;
  this.theme=themes.ring;this.prevProjection=null;this.cachedVersion=-1;this.softVersion=-1;this.sitesMask=-1;
 }
 // Release decoded images and backing canvases owned by the active
 // renderer; shared small hull sheets are also used by the original Lite.
 releaseEditionMedia(){
  const old=this.textures;this.textures={};
  for(const image of Object.values(old))if(image instanceof HTMLImageElement)releaseImage(image);else releaseCanvas(image);
  for(const tile of this.groundedSprites.values())releaseTile(tile);
  this.groundedSprites.clear();
  for(const sheet of this.ultraSheets.values())releaseImage(sheet.image);
  this.ultraSheets.clear();
  for(const c of this.rotations.values())releaseCanvas(c);
  this.rotations.clear();this.rotationArea=0;
  for(const c of this.sprites.values())releaseCanvas(c);
  this.sprites.clear();
  releaseCanvas(this.sporeBrush);this.sporeBrush=null;
 }
 releaseLandscape(){
  releaseImage(this.land);this.land=null;this.landReady=false;
  releaseCanvas(this.portedMini);this.portedMini=null;
  if(this.stoneMaterial){releaseCanvas(this.stoneMaterial.tile);releaseImage(this.stoneMaterial.image);for(const t of this.stoneMaterial.chunks.values())releaseCanvas(t.image);this.stoneMaterial=null;}
  if(this.grain instanceof HTMLImageElement)releaseImage(this.grain);else releaseCanvas(this.grain);this.grain=null;this.grainReady=false;this.scars=null;
  releaseCanvas(this.relief);this.relief=null;this.reliefTerrain=null;
 }
 loadLandscape(key){
  this.releaseLandscape();this.landKey=key;this.patches=terrainPatches[key]||[];
  if(key){
   const image=this.land=new Image();
   image.onload=()=>{
    if(this.land!==image)return;
    if(isPortedLandscape(key)){
     // One static low-res minimap cache, only after the actual source-derived
     // image is ready. Actors, resources, fog remain separate live overlays.
     const dim=portedLandscapeSizes[key],mini=this.portedMini=canvas();
     mini.width=mini.height=dim;
     const c=mini.getContext('2d',{alpha:false});
     c.imageSmoothingEnabled=true;c.imageSmoothingQuality='high';
     c.drawImage(image,0,0,dim,dim);
    }
    this.landReady=true;this.mapVersion++;this.fullGround=true;this.prevProjection=null;this.onLandscape?.();
   };
   image.src=new URL(variantAsset('visual/'+key+'.webp',this.lite),import.meta.url).href;
  }
 }
 setEdition(isLite){
  if(this.lite===!!isLite)return false;
  this.lite=!!isLite;this.ultra=false;
  this.releaseEditionMedia();this.loadLandscape(this.landKey);
  releaseCanvas(this.groundBuffer);this.prevProjection=null;this.cachedVersion=-1;
  this.fullGround=true;this.dirtyColumns.clear();this.mapVersion++;
  // Rebuild the same visible organic overlay, not a new game snapshot.
  // Never run the resized branch of set(), which resets interpolation.
  const raw=this.overlayKey||'';releaseCanvas(this.moss);this.moss=null;
  this.overlayKey=undefined;this.bits=null;this.cellCount=0;
  if(this.w&&this.h)layer(this,raw,this.w,this.h);
  releaseCanvas(this.fog);this.softVersion=-1;
  if(!this.lite&&this.w&&this.h){this.fog.width=this.w*5;this.fog.height=this.h*5;}
  loadSheet(this,'sites');loadSheet(this,'growth');loadSheet(this,'articulated');loadSheet(this,'ostov-walk');loadSheet(this,'evolution-organs');
  return true;
 }
 set(state,map='ring',objectives=[],now=performance.now()){
  if(!state)return;const theme=themes[map]||themes.ring,w=state.w,h=state.h;if(!(w>0&&h>0))return;
  const key=terrainKey(map,w,h),switched=key!==this.landKey;
  if(switched)this.loadLandscape(key);
  const l=w*h,resized=switched||w!==this.w||h!==this.h,themeChanged=theme!==this.theme;this.theme=theme;
  if(resized){
   this.w=w;this.h=h;this.tile=key?4:Math.max(2,Math.min(P,Math.floor(2304/Math.max(w,h))));
   this.terrain.width=w*this.tile;this.terrain.height=h*this.tile;this.overview.width=w;this.overview.height=h;
   this.fog.width=this.lite?0:w*5;this.fog.height=this.lite?0:h*5;this.softVersion=-1;this.fogPixels.width=w;this.fogPixels.height=h;this.decor.width=key?0:w*7;this.decor.height=key?0:h*7;
   this.fogImage=this.pixelsCtx.createImageData(w,h);this.tileMarks=new Uint8Array(l);this.liveDeposits=new Uint8Array(l);this.displayed.clear();
  }
  const elevations=state.elevation||'';
  if((elevations||this.prevElevation)&&(resized||elevations!==this.prevElevation)){
   this.prevElevation=elevations;
   if(elevations.length===l){
    this.elevationLayer=this.elevationLayer||canvas();this.elevationLayer.width=w*4;this.elevationLayer.height=h*4;
    paintElevation(this.elevationLayer.getContext('2d'),elevations,w,h);
   }else if(this.elevationLayer){this.elevationLayer.width=this.elevationLayer.height=0;this.elevationLayer=null;}
   this.mapVersion++;this.fullGround=true;
  }
  const raw=state.terrain||'',publicMap=state.publicTerrain;
  const publicChanged=publicMap!==this.publicTerrain;
  if(publicChanged||raw!==this.rawTerrain||this.displayTerrain===undefined){
   this.rawTerrain=raw;this.publicTerrain=publicMap;this.displayTerrain=displayTerrain(state);
  }
  const tr=this.displayTerrain,f=state.fog||'',full=resized||themeChanged||publicChanged||this.prevTerrain===undefined;
  if(full||tr!==this.prevTerrain){
   this.rockVersion=(this.rockVersion||0)+1;
   this.mapVersion++;this.fullGround=true;const changed=this.changedTiles,marked=this.tileMarks,prev=this.prevTerrain, t=this.terrainCtx,d=this.decorCtx,m=this.overviewCtx;
   changed.length=0;
   if(!full)for(let i=0;i<l;i++){
    if(tr[i]===prev[i])continue;
    if(!marked[i]){marked[i]=1;changed.push(i);}
    const x=i%w,y=Math.floor(i/w);
    for(const [dx,dy] of xy){if(x+dx<0||x+dx>=w||y+dy<0||y+dy>=h)continue;const n=i+dy*w+dx;if(!marked[n]){marked[n]=1;changed.push(n);}}
   }
   const n=full?l:changed.length;
   for(let j=0;j<n;j++){
    const i=full?j:changed[j],x=i%w,y=Math.floor(i/w),ch=tr[i]||'?';marked[i]=0;
    // Keep procedural fallback current while either landscape is loaded.
    paintTile(t,x,y,w,h,this.tile,tr,theme);
    if(!key)paintDecor(d,x,y,w,h,tr);
    // The blocking grid is gameplay data, not a second visible wall on top of the illustrated cliffs.
    const r=hash(x,y,1);rect(m,x,y,1,1,ch==='#'?theme.miniRock[Math.floor(r*theme.miniRock.length)]:ch==='.'?theme.miniSalt[Math.floor(r*theme.miniSalt.length)]:theme.smoke);
   }
   this.prevTerrain=tr;
   // Refresh the new cells and their four neighbours. The latter own the cliff edges.
   if(this.ultra&&this.prevProjection?.dpr>=.68&&this.relief&&!full&&this.reliefW===w&&this.reliefTheme===theme){
    terrainLight(this,this.relief,changed);this.reliefTerrain=tr;
   }else if(full)this.reliefTerrain=null;
  }
  if(full||f!==this.prevFog){
   this.mapVersion++;this.fogVersion++;const pixels=this.fogImage.data,[red,green,blue]=theme.veil;
   let x0=w,y0=h,x1=-1,y1=-1;
   for(let i=0;i<l;i++){if(!full&&f[i]===this.prevFog[i])continue;
    const x=i%w,y=Math.floor(i/w);
    if(!this.fullGround)this.dirtyColumns.add(Math.floor(x/6));
    x0=Math.min(x0,x);y0=Math.min(y0,y);x1=Math.max(x1,x);y1=Math.max(y1,y);
    const j=4*i;if(full){pixels[j]=red;pixels[j+1]=green;pixels[j+2]=blue;}const code=f.charCodeAt(i);pixels[j+3]=fogOpacity(code,!!this.publicTerrain);}
   if(full)this.pixelsCtx.putImageData(this.fogImage,0,0);
   else if(x1>=x0&&y1>=y0)this.pixelsCtx.putImageData(this.fogImage,0,0,x0,y0,x1-x0+1,y1-y0+1);
   this.prevFog=f;
  }
  // Use tick spacing as well as inter-arrival spacing. Several SSE messages can
  // arrive at once; a packet burst is not the simulation suddenly running faster.
  const gap=this.lastArrival?now-this.lastArrival:0;
  const span=this.lastTick>=0?Math.max(1,state.tick-this.lastTick):1;
  const reset=gap>670||span>7,rewound=this.lastTick>=0&&state.tick<this.lastTick;
  const ticks=clamp(span*clockTickMS,85,375);
  if(gap>=42&&!reset){
   const byArrival=clamp(gap,75,405),sample=.6*ticks+.4*byArrival;
   this.cadence+= (sample-this.cadence)*(sample>this.cadence?.55:.28);
  }
  const duration=reset?185:clamp(this.cadence+12,94,400);
  this.lastArrival=now;this.lastTick=state.tick;layer(this,state.field||'',w,h);
  const forbidden=state.forbiddenBuild||'';
  if(resized||this.forbiddenKey!==forbidden||forbidden&&this.forbiddenFog!==f){
   this.forbiddenKey=forbidden;this.forbiddenFog=forbidden?f:'';
   this.forbiddenSlime=visibleForbiddenSlime(forbidden,f,w,h);
  }
  this.links=[];
  const linked=state.entities?.filter(e=>e.linked)||[];
  for(let i=0;i<linked.length;i++){
   const a=linked[i];let best=49.01,near;
   for(let j=0;j<i;j++){const b=linked[j];if(b.owner!==a.owner)continue;const d=(a.x-b.x)**2+(a.y-b.y)**2;if(d<best){best=d;near=b}}
   if(near)this.links.push([a,near])
  }
  objectives=state.stations||objectives;this.deposits=state.deposits||noSites;this.baseSites=state.baseSites||noSites;this.oreMemory=state.oreMemory;this.rememberedBuildings=state.rememberedBuildings||noSites;
  this.liveDeposits.fill(0);
  const epoch=++this.epoch,displayed=this.displayed;let sitesMask=0;
  for(const e of state.entities||[]){
   let a=displayed.get(e.id);
   if(a){
    const k=actorBlend(a,now,null,w,false),isRendered=a.rendered>0&&a.rendered===this.renderEpoch;
    const x=isRendered?a.rx:a.ax+(a.e.x-a.ax)*k,y=isRendered?a.ry:a.ay+(a.e.y-a.ay)*k,dx=e.x-x,dy=e.y-y,d=dx*dx+dy*dy;
    // Network interpolation has a small residual even after a unit stops.
    // Only motion between authoritative positions can change its heading.
    const vx=e.x-a.e.x,vy=e.y-a.e.y,step2=vx*vx+vy*vy;
    if(step2>(e.kind==='worker'?.00016:.0016)){
     a.turn=Math.atan2(vy,vx);
     a.walkAt=now;
    }
    if(e.kind==='worker'){
     if(e.cargo&&!a.e.cargo)a.pickAt=now;
     // A short trip can both load and unload between network updates.
     if(e.delivered&&e.delivered!==a.e.delivered){
      a.dropAt=now;
      if(!a.e.cargo)a.pickAt=now;
     }
    }
    if(e.kind==='siphon'){
     // No replay of a stale batch after a seek or reconnect. The server
     // reports its actual income tick; it is not inferred from ore/HP.
     if(reset||rewound)a.siphonBatchAt=undefined;
     else if(e.delivered>0&&e.delivered>(a.e.delivered||0)){
      const age=state.tick-e.delivered;
      if(age>=0&&age<4)a.siphonBatchAt=now-age*clockTickMS;
     }
    }
    let relocate=d>(reset?1.8225:12.25);
    if(!relocate&&d>.01&&mobiles.has(e.kind)){
     const count=Math.ceil(Math.sqrt(d)*10);
     for(let j=1;j<count;j++)if(tr[Math.floor(y+dy*j/count)*w+Math.floor(x+dx*j/count)]==='#'){relocate=true;break;}
    }
    // A long recovery must not invent a path through mountains or fog.
    // Retire the obsolete location; the authoritative position appears with
    // a short, legible reprojection rather than streaking across the map.
    a.ax=relocate?e.x:x;a.ay=relocate?e.y:y;a.duration=duration;
    if(relocate&&mobiles.has(e.kind)){
     a.reappear=now;a.face=undefined;a.faceTime=undefined;a.fire=null;a.aimUntil=0;
    }
    if(e.hp<a.e.hp||(e.shield||0)<(a.e.shield||0))a.hitAt=now;
    if(e.build>a.e.build&&e.build<1)a.workAt=now;
    if((e.shield||0)<(a.e.shield||0))a.shieldHit=now;
    if(!a.stillAt||Math.abs(e.x-a.e.x)+Math.abs(e.y-a.e.y)>.002)a.stillAt=now;
    a.e=e;a.when=now;a.epoch=epoch;
   }else{a={e,ax:e.x,ay:e.y,when:now,duration:0,turn:-Math.PI/2,hitAt:0,reappear:0,epoch,rendered:0,rx:0,ry:0,relay:e.kind==='relay'};displayed.set(e.id,a);}
   if(a.relay)for(let j=0;j<objectives.length;j++){const v=objectives[j],dx=v.x-e.x,dy=v.y-e.y;if(dx*dx+dy*dy<.0036){sitesMask|=1<<j;break;}}
   if(e.kind==='ore'&&e.hp>0)this.liveDeposits[Math.floor(e.x)+w*Math.floor(e.y)]=1;
  }
  for(const [id,a] of displayed)if(a.epoch!==epoch)displayed.delete(id);
  // Stations can expose completed control in the public snapshot, not progress.
  this.sitesMask=sitesMask;this.objectives=objectives;
 }
 watchLandscape(onReady){
  if(!this.land||this.landReady)return null;
  this.onLandscape=onReady;
  return ()=>{this.onLandscape=null};
 }
 resetReplayMotion(){this.scars=null;this.displayed.clear();this.lastTick=-1;this.lastArrival=0;this.cadence=100;}
 softFog(){
  if(this.softVersion!==this.fogVersion){
   const c=this.fogCtx,w=this.w*5,h=this.h*5;c.clearRect(0,0,w,h);c.filter='blur(1.7px)';
   c.drawImage(this.fogPixels,-1,-1,w+2,h+2);c.filter='none';this.softVersion=this.fogVersion;
  }
  return this.fog;
 }
 sprite(kind,faction,blink=false){
  const variant=factionOf(faction),structure=buildings.has(kind);
  const key=kind==='ore'?'ore':kind+variant+(blink?'1':'0');let body=this.sprites.get(key);if(body)return body;
  if(this.sprites.size>=96)this.sprites.delete(this.sprites.keys().next().value);
  const size=kind==='ore'?192:structure?176:spriteSize;
  body=canvas();body.width=body.height=size;const c=body.getContext('2d'),s=size/spriteSpan;
  c.setTransform(s,0,0,s,size/2,size/2);
  if(kind==='ore')ore(c,0,{},true);else if(structure)drawStructure(c,kind,variant);else drawDrone(c,kind,variant,blink);
  this.sprites.set(key,body);return body;
 }
 paintHull(c,kind,faction,x,y,sz,blink,shadow=0){
  const variant=factionOf(faction),slot=hullSlot(variant,kind,blink),atlas=slot===undefined?null:factionAtlas(variant);
  if(this.ultra&&slot!==undefined&&ultraHull(this,c,variant,slot,x,y,sz))return;
  if(atlas?.ready){
   if(shadow)ellipse(c,x+sz*.5+.12*shadow,y+sz*.5+.26*shadow,1.08*shadow,.69*shadow,'#19283145');
   c.drawImage(atlas.image,slot%hullColumns*hullCell,Math.floor(slot/hullColumns)*hullCell,hullCell,hullCell,x,y,sz,sz);
  }else c.drawImage(this.sprite(kind,variant,blink),x,y,sz,sz);
 }
// Reuse a screen-sized tile for repeated headings. Work is bounded per frame.
 cachedBody(c,m,kind,x,y,sz,angle,thrust){
  const scale=this.zoomPixels,side=Math.ceil(sz*scale*.62+1)*2;
  if(side<8||side>144)return false;
  const house=factionOf(this.faction(m.e.owner)),slot=hullSlot(house,kind,false),extra=extraUnit[kind];
  if(extra===undefined&&(slot===undefined||!factionAtlas(house).ready))return false;
  // Fine turns remain continuous in small groups. Larger bodies need more angles.
  const steps=side>84?128:side>64?96:64;
  const a=angle+Math.PI*.5,turn=(Math.round(a*steps/TAU)+steps)%steps;
  const key=house+':'+kind+':'+turn+':'+side;
  let tile=this.rotations.get(key);
  if(!tile){
   if(this.bakes<=0)return false;
   this.bakes--;
   tile=canvas();tile.width=tile.height=side;
   const g=tile.getContext('2d');
   g.setTransform(scale,0,0,scale,side/2,side/2);g.rotate(turn*TAU/steps);
   if(extra!==undefined){
    if(!stamp(this,g,'growth',extra,4,-sz*.5,-sz*.5,sz))return false;
   }else this.paintHull(g,kind,house,-sz*.5,-sz*.5,sz,false);
   while(this.rotationArea+side*side>6291456||this.rotations.size>=1536){
    const first=this.rotations.keys().next().value,old=this.rotations.get(first);
    this.rotationArea-=old.width*old.height;
    this.rotations.delete(first);
   }
   this.rotationArea+=side*side;this.rotations.set(key,tile);
  }
  const dx=thrust?Math.sin(a)*thrust:0,dy=thrust?-Math.cos(a)*thrust:0;
  const width=side/scale;
  // Filtering already happened when rotating into the exact pixel grid.
  c.imageSmoothingEnabled=false;
  c.drawImage(tile,x+dx-width/2,y+dy-width/2,width,width);
  c.imageSmoothingEnabled=true;
  return true;
 }


 articulatedReady(){return sheetReady(this,'articulated');}
 visualRadius(kind){return radius(kind,this.rules);}
 mountedFrame(x,y,r){return mountedFrame(this,x,y,r);}
 drawDrone(c,m,x,y,r,now,low,minimal,flash){
  if(m.e.kind==='bastion_carrier'){
   // Reference-derived airborne body; the separate ground shadow stays at the actor.
   ellipse(c,x+.15*r,y+.45*r,r*.83,r*.44,'#1c241d55');
   const lift=r*(.43+.06*Math.sin(now/620+m.e.id));
   c.save();c.translate(x,y-lift);c.scale(r,r);
   if(!stamp(this,c,'special-actors',0,3,-1.2,-1.2,2.4)){
    ellipse(c,0,0,.7,.85,'#6d8957','#253a24',.09);
    ellipse(c,0,-.22,.5,.56,'#aac77b','#4a6438',.065);
    for(const sign of [-1,1]){ellipse(c,sign*.67,.13,.36,.67,'#8ba85c','#324a2d',.08);line(c,sign*.24,-.58,sign*.62,.44,'#d7e1a3',.055)}
    ellipse(c,0,.23,.36,.39,'#534f30','#d6e7ab',.065);
   }
   ownerHull(c,'bastion',m.e.kind,1,this.color?.(m.e.owner));
   if(flash)ellipse(c,0,0,.9,1.05,null,'#ffd586',.12);
   c.restore();return;
  }
  const e=m.e,worker=e.kind==='worker',drop=now-(m.dropAt??-1e4),pick=now-(m.pickAt??-1e4);
  const faction=this.faction(e.owner),rise=actorVisualRise(faction,e.kind,r),bodyY=y-rise;
  const unloading=worker&&drop>=0&&drop<450&&(!e.action||e.action==='mine'||e.action==='idle');
  const drilling=worker&&e.extracting&&!unloading,blink=drilling&&!low&&!(Math.floor(now/140)%2);
  const mounted=gunKind(faction,e.kind)==='heavy'&&sheetReady(this,'articulated');
  const thrust=this.combat.pose(m,now);
  let angle=m.turn;
  const walking=now-(m.walkAt??-1e4)<170;
  const orderedMove=e.action==='move'||e.action==='patrol';
  if(orderedMove||walking&&now-m.aimAt>=240)m.aimUntil=0;
  if(!mounted&&!worker&&now<m.aimUntil){
   const target=this.displayed.get(m.aimId);
   if(target&&target.rendered===this.renderEpoch){
    const dx=target.rx-x,dy=target.ry-y;
    if(dx*dx+dy*dy>.09)m.fireAngle=Math.atan2(dy,dx);
   }
   angle=m.fireAngle;
  }else if(!worker&&!walking&&m.face!=null){
   angle=m.restAngle??m.face;
  }
  if(!mounted&&!worker&&e.action==='attack'&&e.target){
   const target=this.displayed.get(e.target);
   if(target?.rendered===this.renderEpoch)angle=Math.atan2(target.ry-y,target.rx-x);
  }
  if(worker&&e.action==='build'){
   const site=this.displayed.get(e.target)?.e;
   if(site)angle=Math.atan2(site.y-y,site.x-x)
  }
  if(worker){
   const goal=this.displayed.get(unloading?e.receiver:drilling?e.target:0)?.e;
   if(goal)angle=Math.atan2(goal.y-y,goal.x-x);
  }
  m.restAngle=angle;
  angle=smoothHeading(m,angle,now,worker,e.kind==='heavy'||e.kind==='suppressor');
  if(rise)irisContact(c,x,y,r,false);
  else if(!minimal&&!this.ultra)ellipse(c,x+.18*r,y+.28*r,1.01*r,.70*r,'#26303655');
  if(flash)ellipse(c,x,bodyY,r*1.10,r*.94,'#ffe9b657','#ffd586',Math.max(.018,r*.13));
  const sz=r*spriteSpan,frame=faction==='bastion'&&(e.kind==='scout'||e.kind==='guard')?walkFrame(now,walking,e.id):-1;
  const animated=frame>=0&&sheetReady(this,'ostov-walk');
  const col=this.color?.(e.owner);
  const cached=low&&!worker&&!mounted&&!animated&&this.actors.length>=48&&this.cachedBody(c,m,e.kind,x,bodyY,sz,angle,thrust);
  c.save();c.translate(x,bodyY);c.rotate(angle+Math.PI*.5);if(thrust&&!mounted)c.translate(0,-thrust);
  if(drilling&&!minimal)c.translate(0,-r*.085*(1+Math.sin(now*.022)));
  if(!cached){
   if(mounted)stamp(this,c,'articulated',1,4,-sz*.5,-sz*.5,sz);
   else if(animated)stamp(this,c,'ostov-walk',frame+(e.kind==='guard'?4:0),4,-sz*.5,-sz*.5,sz);
   else if(extraUnit[e.kind]===undefined||!stamp(this,c,'growth',extraUnit[e.kind],4,-sz*.5,-sz*.5,sz))this.paintHull(c,e.kind,faction,-sz*.5,-sz*.5,sz,blink);
  }
  ownerHull(c,faction,e.kind,r,col);
  if(walking&&(!minimal||this.zoomPixels*r>=4))driveParts(c,faction,e.kind,r,now,e.id);
  if(mounted){
   // Head's angle is from the last visible confirmed shot, not a hidden
   // target, nor the chassis movement. Idle movement retains bearing.
   const bearing=Number.isFinite(m.visualGunAngle)?m.visualGunAngle:angle;
   c.save();c.rotate(bearing-angle);if(thrust)c.translate(0,-thrust);
   stamp(this,c,'articulated',2,4,-sz*.5,-sz*.5,sz);c.restore();
  }
  if(worker&&e.action==='kit-deliver'){
   // Compact carried construction case, distinct from yellow salt cargo.
   // Action is owner-only; no foreign target/source or path is disclosed.
   c.save();c.scale(r,r);c.translate(0,-.8);
   path(c,[[-.64,-.32],[.35,-.52],[.68,-.22],[.57,.35],[-.64,.35]],'#527f8d','#1b303a',.11);
   path(c,[[-.64,-.32],[.35,-.52],[.68,-.22],[-.27,-.11]],'#a5c9d2');
   line(c,-.27,-.11,-.27,.33,'#253f4c',.09);line(c,.34,-.16,.33,.2,'#d7e3e3',.10);
   c.restore();
  }else if(worker&&(e.cargo||unloading)){
   const release=unloading?clamp((drop-210)/240,0,1):0;
   const lift=clamp(pick/180,0,1);
   c.scale(r,r);c.translate(0,-1.23+.46*lift-release*1.35);
   c.scale(1-.48*release,1-.48*release);c.globalAlpha*=1-release;
   path(c,[[-.68,-.08],[-.27,-.58],[.28,-.48],[.64,-.1],[.43,.34],[-.37,.39]],'#ffb433','#442808',.15);
   path(c,[[-.64,-.08],[-.27,-.58],[.28,-.48],[.09,.02]],'#fff9cd');
   path(c,[[.09,.02],[.28,-.48],[.64,-.1],[.43,.34]],'#ffde65');
   line(c,-.32,-.37,.03,-.33,'#fff',.14);
  }else if(drilling&&!low){
   for(let i=0;i<3;i++){const t=(now/420+i/3)%1;
    circle(c,r*(i-1)*(.48-t*.3),-r*(1.9-t*.95),r*.135,'#fff3b4','#a86c2e',r*.04);}
  }
  c.restore();
 }
 drawBuilding(c,e,k,x,y,r,faction,flash=false,ownWork=null,now=0,low=false,minimal=false,actor=null){
  if(k==='bastion_tumor'){
   c.save();c.translate(x,y);c.scale(r,r);
   if(!stamp(this,c,'special-actors',1,3,-1.2,-1.2,2.4)){
    for(const a of [0,Math.PI*.5,Math.PI,Math.PI*1.5])line(c,0,0,Math.cos(a)*1.1,Math.sin(a)*.75,'#607943',.23);
    ellipse(c,0,.19,1.15,.66,'#31472c77');ellipse(c,0,0,.85,.77,'#77924e','#344725',.1);
    ellipse(c,-.12,-.33,.38,.32,'#b3c97c','#4d6438',.08);
   }
   ownerHull(c,'bastion',k,1,this.color?.(e?.owner),true);
   if(flash)ellipse(c,0,0,1.1,.94,null,'#ffd586',.10);c.restore();return;
  }
  const sz=r*spriteSpan,alpha=c.globalAlpha,built=!e||e.build>=.999,rise=irisVisualRise(faction,k,r),bodyY=y-rise;
  if(rise)irisContact(c,x,y,r,true);
  if(!built)c.globalAlpha=alpha*.66;
  if(k==='siphon'){
   // Floating prism dish, with the same world attachment and separate income cues.
   c.save();c.translate(x,bodyY);c.scale(r,r);
   if(!rise)ellipse(c,0,.29,1.02,.52,'#17243d55');
   if(!stamp(this,c,'special-actors',2,3,-1.2,-1.2,2.4)){
    ellipse(c,0,-.17,.9,.49,null,'#8bddeb',.13);
    for(const dx of [-1,1])path(c,[[.75*dx,-.60],[1.02*dx,-.13],[.80*dx,.17],[.57*dx,-.12]],'#594f83','#bddff4',.07);
    diamond(c,0,-.55,.29,'#c7feff','#54457b',.07);
   }
   if(!built){rect(c,-.77,.68,1.54,.12,'#273749');rect(c,-.77,.68,1.54*e.build,.12,'#8de6ed')}
   if(e?.build>=1&&e.hp>0&&ownWork){
    // Owner's confirmed work on a live vein. A short physical-light cue
    // stays local to the collar; no hidden source line or invented cargo.
    const age=now-(ownWork.siphonBatchAt??-1e4),live=e.extracting===true&&now>=ownWork.when&&now-ownWork.when<420;
    if(live){
     const phase=(now/520)%1;
     const a=phase*TAU;
     circle(c,.76*Math.cos(a),-.17+.39*Math.sin(a),minimal?.085:.070,'#f9d79c');
     if(this.ultra&&!low){
      for(let j=0;j<2;j++){
       const t=(phase+j*.5)%1,theta=a+j*Math.PI;
       circle(c,.58*Math.cos(theta),.33-.96*t,.061,'#d7c2ffaa');
      }
     }
    }
    // A final depleted batch may finish this one real income pulse,
    // but no new work cue runs once the vein stops.
    if(age>=0&&age<350){
     const t=age/350;
     c.save();c.globalAlpha*=1-t;
     ellipse(c,0,-.17,.92+.23*t,.50+.13*t,null,'#ffe8b5',.065);
     if(this.ultra&&!low){diamond(c,0,-.55-.18*t,.15+.17*t,null,'#fdf2d1',.055);}
     c.restore();
    }
   }
   if(e?.owner)ownerHull(c,faction,k,1,this.color?.(e.owner),true);
   if(flash)ellipse(c,0,-.1,1.08,.7,null,'#ffd586',.10);
   c.restore();c.globalAlpha=alpha;return;
  }
  const n=steps.indexOf(e?.mod),slot=Math.max(0,houses.indexOf(faction))*6+siteIndex.indexOf(k),modern=built&&!e?.morph?standardEvolutionSlot(faction,k,e?.mod,this.w):-1;
  let size=sz*(e?.moving?.68:1),py=bodyY;
  if(!built){
   if(faction==='drift'){py-=r*(1-e.build)*1.6;ellipse(c,x,y,r,.64*r,'#59cfff44','#72e9ff',.05)}
   if(faction==='prism'){size*=.5+.5*e.build;ellipse(c,x,y,r,.65*r,'#aa77ff42','#dfaaff',.06)}
   if(faction==='forge'){c.strokeStyle='#ffae52';c.lineWidth=.07;c.strokeRect(x-r,y-r,2*r,2*r)}
  }
  const cocoon=e?.morph||(!built&&faction==='bastion');
  const organ=built&&!cocoon&&faction==='bastion'&&standardVisualBoard(this.w)&&sheetReady(this,'evolution-organs')?(e?.mod==='mother'&&k==='hq'?0:e?.mod==='tumors'&&k==='node'?1:-1):-1;
  const turret=built&&!cocoon&&gunKind(faction,k)==='tower'&&sheetReady(this,'articulated');
  const ok=built&&!e?.moving?planted(this,c,faction,k,slot,e?.morph?11:n,x,y,r,modern,organ,turret):cocoon||n>=0?stamp(this,c,'growth',cocoon?11:n,4,x-size*.5,py-size*.5,size):stamp(this,c,'sites',slot,6,x-size*.5,py-size*.5,size);
  if(!ok)this.paintHull(c,k,faction,x-sz*.5,bodyY-sz*.5,sz,false,rise?0:r);
  if(e?.moving){for(const i of [-1,1])rect(c,x-.63*r,y+i*.68*r,r*1.26,.14*r,'#254360')}
  if(e?.linked)diamond(c,x,y+r*.82,r*.115,e.mod==='gate'?'#fff07b':'#e6baff','#53316b',.024*r);
  if(e?.mod==='line'||e?.mod==='armor')circle(c,x+r*.85,y+r*.65,r*.27,e.mod==='line'?'#79f8ff':'#ffb76a','#34241f',.05);
  if(e?.morph){rect(c,x-r,y+r*.8,r*2,.13,'#172a22');rect(c,x-r,y+r*.8,r*2*Math.max(0,1-e.morph/(e.morphTotal||12)),.13,'#b5ea57')}
  c.globalAlpha=alpha;
  if(!built)for(const a of twoSides)for(const b of twoSides)circle(c,x+a*r*.83,y+b*r*.64,r*.075,'#ffd392','#50352d',r*.033);
  if(e?.owner){
   c.save();c.translate(x,bodyY);ownerHull(c,faction,k,r,this.color?.(e.owner),true);c.restore();
   if(turret&&ok){
    const m=mountedFrame(this,x,y,r),heading=towerHeading(actor?.visualGunAngle);
    stamp(this,c,'articulated',3+heading,4,m.x-m.size/2,m.y-m.size/2,m.size);
   }
   if(built&&ownWork&&e.queue?.length)productionCycle(c,faction,x,bodyY,r,now,e.id);
  }else if(turret&&ok){const m=mountedFrame(this,x,y,r);stamp(this,c,'articulated',5,4,m.x-m.size/2,m.y-m.size/2,m.size);}
  if(flash)ellipse(c,x,bodyY+r*.06,r*1.14,r*.75,null,'#ffd586',r*.085);
 }
 destroy(){
  this.releaseLandscape();this.releaseEditionMedia();releaseCanvas(this.moss);this.moss=null;
  this.forbiddenSlime=null;this.forbiddenFog=null;this.forbiddenKey=null;this.onLandscape=null;
  this.displayed.clear();this.actors.length=0;this.relays.length=0;
  if(this.elevationLayer){this.elevationLayer.width=this.elevationLayer.height=0;this.elevationLayer=null;}this.prevElevation=undefined;
  for(const c of [this.groundBuffer,this.terrain,this.overview,this.decor,this.fog,this.fogPixels])c.width=c.height=0;
 }
 draw({now,camera,W,H,dpr,selected,hover,drag,effects,mode,rules,you,relation,quality='normal'}){
  const c=this.ctx,z=camera.z,left=camera.x-W/2/z,top=camera.y-H/2/z,right=left+W/z,bottom=top+H/z,low=this.lite||quality==='light'||quality==='minimal',minimal=quality==='minimal';
  if(this.zoomPixels!==z*dpr){this.zoomPixels=z*dpr;this.rotations.clear();this.rotationArea=0}
  this.fastTiles=low;this.bakes=18;
  if(!low&&this.rotations.size){this.rotations.clear();this.rotationArea=0}
  const ultra=!this.lite&&quality==='ultra';
  if(this.ultra!==ultra){
   this.ultra=ultra;this.prevProjection=null;this.cachedVersion=-1;
   if(!ultra&&this.relief){this.relief.width=this.relief.height=0;this.relief=null;}
  }
  if(!this.w){c.setTransform(dpr,0,0,dpr,0,0);rect(c,0,0,W,H,this.theme.ground);return;}
  // Reuse an opaque viewport-sized landscape while the camera stands still. While
  // panning, compose straight onto the output instead of adding an extra copy.
  const q=this.prevProjection;const steady=q&&q.W===W&&q.H===H&&q.dpr===dpr&&q.x===left&&q.y===top&&q.z===z&&q.low===low;
  if(steady){const w=this.canvas.width,h=this.canvas.height;if(this.groundBuffer.width!==w||this.groundBuffer.height!==h){this.groundBuffer.width=w;this.groundBuffer.height=h;this.cachedVersion=-1;}
   if(this.cachedVersion!==this.mapVersion){
    const g=this.groundContext,partial=this.cachedVersion>=0&&!this.fullGround&&this.dirtyColumns.size>0;
    let visible=!partial;
    if(partial){
     // A three-cell margin covers smoothing and the fog texture's edge padding.
     g.save();g.setTransform(1,0,0,1,0,0);g.beginPath();
     for(const col of this.dirtyColumns){
      const start=Math.floor((col*6-3-left)*dpr*z),end=Math.ceil((col*6+9-left)*dpr*z);
      if(end>0&&start<w){g.rect(start,0,end-start,h);visible=true;}
     }
     g.clip();
    }
    if(visible)this.drawGround(g,{W,H,dpr,z,left,top,low});
    if(partial)g.restore();
    this.fullGround=false;this.dirtyColumns.clear();this.cachedVersion=this.mapVersion;
   }
   c.setTransform(1,0,0,1,0,0);c.drawImage(this.groundBuffer,0,0);
  }else {this.prevProjection={W,H,dpr,x:left,y:top,z,low};this.cachedVersion=-1;this.drawGround(c,{W,H,dpr,z,left,top,low});}
  c.setTransform(dpr*z,0,0,dpr*z,-left*dpr*z,-top*dpr*z);
  if(ultra&&dpr*z>20)landscapeMotion(this,c,now,left,top,right,bottom);
  if(this.moss){
   const b=this.mossBounds;
   // A one-cell border retains filtering around the viewport edge. Source
   // coordinates are integer backing pixels; destination keeps world anchors.
   const x0=Math.max(b.x,Math.floor(left)-1),y0=Math.max(b.y,Math.floor(top)-1),
    x1=Math.min(b.x+b.w,Math.ceil(right)+1),y1=Math.min(b.y+b.h,Math.ceil(bottom)+1);
   if(x1>x0&&y1>y0){
    c.globalAlpha=this.lite?.54:.76;
    c.drawImage(this.moss,(x0-b.x)*b.scale,(y0-b.y)*b.scale,(x1-x0)*b.scale,(y1-y0)*b.scale,x0,y0,x1-x0,y1-y0);
    c.globalAlpha=1;
   }
   for(const [kind,x,y] of this.pools){
    if(kind==='larva')stamp(this,c,'growth',10,4,x-.48,y-.48,.96);
    else if(kind==='salt'){circle(c,x,y,.32,'#ffb024','#623700',.06);circle(c,x-.08,y-.09,.12,'#fff8be')}
    else circle(c,x,y,2,'#b3ff336b','#a8f351',.045);
   }
  }
  paintForbiddenSlime(c,this,left,top,right,bottom);
  if(!minimal)for(const [a,b] of this.links||[]){
   if(a.owner!==you)continue;
   line(c,a.x,a.y,b.x,b.y,'#733cc488',.11);
   line(c,a.x,a.y,b.x,b.y,'#ebc8ffcc',.042);
  }
  // Public mineral sites and last-observed enemy silhouettes aren't actors,
  // active orders, or targets. The terrain is already covered by its veil.
  // HQ site coordinates remain in rules for legal placement/bots, with no
  // white square in either live or replay rendering.
  if(this.publicTerrain){
   c.save();
   for(let i=0;i<this.deposits.length;i++){
    const {x,y}=this.deposits[i];if(x<left-1||x>right+1||y<top-1||y>bottom+1)continue;
    const at=Math.floor(x)+Math.floor(y)*this.w,visible=this.prevFog?.[at]==='2';
    if(visible)continue;
    c.globalAlpha=.62;
    if(this.oreMemory?.[i]===0){
     line(c,x-.3,y-.28,x+.3,y+.28,'#c5bba4',.065);line(c,x-.3,y+.28,x+.3,y-.28,'#c5bba4',.065);
    }else {
     const r=radius('ore',rules),sz=r*spriteSpan;
     if(!(this.ultra&&ultraNeutral(this,c,0,x,y,r))&&!blitNeutral(c,0,x,y,r))c.drawImage(this.sprite('ore'),x-sz*.5,y-sz*.5,sz,sz);
    }
   }
   for(const m of this.rememberedBuildings){
    const {x,y,kind,owner}=m;if(x<left-3||x>right+3||y<top-3||y>bottom+3||this.prevFog?.[Math.floor(y)*this.w+Math.floor(x)]==='2')continue;
    c.globalAlpha=.48;
    this.drawBuilding(c,{owner,mod:m.mod,build:1},kind,x,y,radius(kind,rules),this.faction(owner),false,null,0,true,true);
   }
   c.restore();
  }
  paintSupportFields(c,this,rules,you,selected,mode,hover,z,left,top,right,bottom);
  if(mode?.kind)drawBuildGrid(c,left,top,right,bottom,this.w,this.h,z);
  const actors=this.actors,relays=this.relays,displayEpoch=++this.renderEpoch;actors.length=0;relays.length=0;
  for(const m of this.displayed.values()){
   const k=actorBlend(m,now,this.prevFog,this.w,m.e.owner!==you);
   if(k===1&&now-m.when<m.duration&&m.e.owner!==you){m.ax=m.e.x;m.ay=m.e.y;}
   const x=m.ax+(m.e.x-m.ax)*k,y=m.ay+(m.e.y-m.ay)*k;
   if(x+3<left||y+4<top||x-3>right||y-3>bottom)continue;
   m.rx=x;m.ry=y;m.rendered=displayEpoch;actors.push(m);if(m.relay)relays.push(m);
  }
  actors.sort(renderOrder);
  if(ultra&&dpr*z>=18)groundActivity(this,c,actors,now);else this.scars=null;
  this.rules=rules;
  this.combat.prepare(this,effects,now,low);
  for(const m of relays){
   const e=m.e,x=m.rx,y=m.ry,team=this.color(e.owner),range=2.85;
   circle(c,x,y,range,(e.owner?team:'#5fc5b2')+'16',(e.owner?team:'#4d877f')+'80',.042);
   c.beginPath();for(const [dx,dy] of relaySpokes){c.moveTo(x+dx*(range-.14),y+dy*(range-.14));c.lineTo(x+dx*(range+.05),y+dy*(range+.05));}
   c.strokeStyle=e.owner?team:'#5c8883';c.lineWidth=.047;c.stroke();
  }
  if(mode?.kind&&hover?.point){
   const {x,y}=hover.point,r=radius(mode.kind,rules);
   c.save();c.globalAlpha=.46;this.drawBuilding(c,null,mode.kind,x,y,r,this.faction(you));c.restore();
   c.lineWidth=1.15/z;
   if(hover.cells.some(cell=>cell.unknown)){
    c.save();c.strokeStyle='#c4d5cead';c.setLineDash([3/z,2.4/z]);
    const inset=.6/z;
    for(const cell of hover.cells)if(cell.unknown)c.strokeRect(cell.x+inset,cell.y+inset,1-2*inset,1-2*inset);
    c.restore();
   }
   for(const cell of hover.cells){
    if(cell.unknown&&this.w<=89)continue;
    if(cell.blocked)rect(c,cell.x,cell.y,1,1,'#ff4b5270');
    c.strokeStyle=cell.blocked?'#ff6870d9':'#d7e0ce91';c.strokeRect(cell.x,cell.y,1,1);
    if(cell.blocked&&this.w>89){line(c,cell.x+.15,cell.y+.15,cell.x+.85,cell.y+.85,'#ffb0ac',.045);line(c,cell.x+.85,cell.y+.15,cell.x+.15,cell.y+.85,'#ffb0ac',.045);}
   }
  }
  if(hover?.point&&mode&&!mode.kind){const {x,y}=hover.point,ink=mode.op==='assault'||mode.op==='attack'?'#ff8b6f':'#9af2db';circle(c,x,y,.35,null,ink,.05);line(c,x-.52,y,x-.25,y,ink,.07);line(c,x+.25,y,x+.52,y,ink,.07);line(c,x,y-.52,x,y-.25,ink,.07);line(c,x,y+.25,x,y+.52,ink,.07);}
  // Private paid plans remain visually present even after deselection,
  // but they are not actors, click targets, foundations or sight sources.
  let ghosts;
  const drawPlan=q=>{
   if(q?.op!=='build'||!q.kind||!buildKinds.includes(q.kind))return;
   if(q.x<left-2||q.x>right+2||q.y<top-2||q.y>bottom+2)return;
   if(!ghosts)ghosts=new Set();
   const key=q.kind+':'+q.x+':'+q.y;if(ghosts.has(key))return;ghosts.add(key);
   c.save();c.globalAlpha=.35;this.drawBuilding(c,null,q.kind,q.x,q.y,radius(q.kind,rules),this.faction(you));c.restore();
  };
  if(this.w>89)for(const a of this.displayed.values()){const e=a.e;if(e.owner!==you)continue;
   if(e.plan)drawPlan(e.plan);
   for(const q of e.nextOrders||noSites)drawPlan(q);
  }
  // Place-own orders are shown only for selected entities; other clients never provide unknown goals.
  if(selected.size){
   const routes=this.routes;for(const route of routes)route.length=0;
   for(const m of actors){const e=m.e,x=m.rx,y=m.ry;if(!selected.has(e.id)||e.owner!==you)continue;
    if(e.rally&&buildings.has(e.kind)){const a=e.rally;routes[3].push(x,y,a.x,a.y);continue;}
    if(!mobiles.has(e.kind))continue;
    if(e.patrol){
     const {ax,ay,bx,by}=e.patrol;
     routes[4].push(ax,ay,bx,by);
     circle(c,ax,ay,.13,'#172436','#aee8fe',.048);
     diamond(c,e.dx,e.dy,.21,'#2c6076','#c6f4ff',.061);
     continue;
    }
    let a=x,b=y;
    if(e.action&&e.action!=='idle'&&e.action!=='hold'){
     const target=this.displayed.get(e.target)?.e,tx=target?.x??e.dx,ty=target?.y??e.dy,dx=tx-x,dy=ty-y;
     if(Number.isFinite(tx)&&Number.isFinite(ty)&&dx*dx+dy*dy>.5476){routes[e.action==='engage'?2:e.action==='assault'||e.action==='attack'||e.action==='deploying'||e.action==='deployed'?1:0].push(x,y,tx,ty);a=tx;b=ty;}
    }
    // A large kit travels to the owned pickup source first, then to the
    // paid site. Show that pair of waypoints, not hidden pathfinding cells.
    if((e.action==='kit-pickup'||e.action==='kit-wait')&&e.plan){
     const tx=e.plan.x,ty=e.plan.y;if(Number.isFinite(tx)&&Number.isFinite(ty)){routes[3].push(a,b,tx,ty);a=tx;b=ty;}
    }
    for(const q of e.nextOrders||noSites){const t=this.displayed.get(q.target)?.e,tx=t?.x??q.x,ty=t?.y??q.y;
     if(q.op==='hold'){diamond(c,a,b,.17,null,'#d7e7fa',.05);break;}
     if(Number.isFinite(tx)&&Number.isFinite(ty)){routes[3].push(a,b,tx,ty);a=tx;b=ty;}
    }
   }
   for(let j=0;j<routes.length;j++){
    const route=routes[j];if(!route.length)continue;
    c.beginPath();c.setLineDash(j===3||j===4?queueDash:routeDash);c.strokeStyle=routeInk[j];c.lineWidth=j===4?.071:.045;
    for(let i=0;i<route.length;i+=4){c.moveTo(route[i],route[i+1]);c.lineTo(route[i+2],route[i+3]);}
    c.stroke();c.setLineDash(noDash);c.beginPath();c.lineWidth=.035;
    for(let i=0;i<route.length;i+=4){const x=route[i+2],y=route[i+3];c.moveTo(x+.14,y);c.arc(x,y,.14,0,TAU);}
    c.stroke();
   }
  }
  for(const m of actors){const x=m.rx,y=m.ry,e=m.e,r=radius(e.kind,rules),t=this.color(e.owner),chosen=selected.has(e.id),mobile=mobiles.has(e.kind),building=buildings.has(e.kind);
   const recovering=m.reappear&&now-m.reappear<155;if(recovering)c.globalAlpha=.48+.52*clamp((now-m.reappear)/155,0,1);
   if(chosen)paintPlayerRing(c,x,y,r,z,t,true,'back');
   else if(hover?.entity?.id===e.id)ellipse(c,x,y+r*.25,r*1.17,r*.73,null,'#e9fff0d9',Math.max(1.05/z,.046));
   // When a drone overlaps the mast, keep its outline legible over the relay.
   if(mobile&&e.kind!=='worker')for(const site of relays){if(Math.abs(site.rx-x)<.62+r&&Math.abs(site.ry-.12-y)<.72+r){circle(c,x,y,r*1.25,'#142d37','#f6eed5df',Math.max(1/z,.035));break;}}
   if(chosen&&selected.size===1&&e.owner===you&&e.kind==='suppressor'){
    const spec=rules?.kinds?.suppressor;
    if(spec?.minRange>0&&spec.range>spec.minRange){
     c.setLineDash(routeDash);
     circle(c,x,y,spec.range,null,'#e9ad61bb',Math.max(1.2/z,.035));
     circle(c,x,y,spec.minRange,'#a4562633','#84451be6',Math.max(1.25/z,.04));
     c.setLineDash(noDash);
    }
   }
   const hpFlash=m.hitAt>0&&now-m.hitAt<155,rise=actorVisualRise(this.faction(e.owner),e.kind,r);
   if(this.ultra&&!rise&&!building&&(!mobile||dpr*z*r>=8))castShadow(c,x,y,r,e.kind==='relay');
   if(e.kind==='bastion_larva'||e.kind==='bastion_cocoon'){
    // Provisional generic body. Enemy view never reveals the eventual kind.
    const cocoon=e.kind==='bastion_cocoon';
    c.save();c.translate(x,y);c.scale(r,r);
    ellipse(c,0,.24,1.10,.61,'#2b362155');
    const breathe=cocoon?.045*Math.sin(now/210+e.id):0;
    ellipse(c,0,0,(cocoon?.81:.91)+breathe,(cocoon?1.0:.63)+breathe,cocoon?'#77894c':'#b8c88a','#34442a',.11);
    for(const a of [-.35,0,.35])ellipse(c,a,cocoon?-.14:0,.22,cocoon?.61:.43,cocoon?'#9ca867':'#d7e3ab','#536237',.045);
    ownerHull(c,'bastion',e.kind,1,t);if(hpFlash)ellipse(c,0,0,1.08,1.05,null,'#ffd586',.10);c.restore();
   }else if(mobile)this.drawDrone(c,m,x,y,r,now,low,minimal,hpFlash);
   else if(e.kind==='ore'){
    if(!(this.ultra&&ultraNeutral(this,c,0,x,y,r))&&!blitNeutral(c,0,x,y,r)){const sz=r*spriteSpan;c.drawImage(this.sprite('ore'),x-sz*.5,y-sz*.5,sz,sz);}
    if(!low&&Math.sin(now/523+e.id)>.8){line(c,x-.12*r,y-.75*r,x-.12*r,y-.58*r,'#fff0b0',.033*r);line(c,x-.19*r,y-.67*r,x-.05*r,y-.67*r,'#fff0b0',.033*r);}
   }
   else if(building)this.drawBuilding(c,e,e.kind,x,y,r,this.faction(e.owner),hpFlash,e.owner===you?m:null,now,low,minimal,m);
   else if(e.kind==='relay'){
    const baked=(this.ultra&&ultraNeutral(this,c,1,x,y,r))||blitNeutral(c,1,x,y,r);
    c.save();c.translate(x,y);c.scale(r,r);relay(c,e.owner?t:'#d5b275',now,low,e,baked);c.restore();
   }
   // Use actual ground anchor, not the sprite center (which may bob/rotate).
   // Front arc is painted after the hull so the owner colour and selection
   // cannot be hidden behind its artwork or by an Ultra shadow.
   if(((mobile||building||e.kind==='bastion_larva'||e.kind==='bastion_cocoon')&&e.owner>0)||chosen){
    paintPlayerRing(c,x,y,r,z,t,chosen,'front');
   }
   const coverPool=ownedCoverPool(e,you);
   if(chosen&&e.owner===you&&e.cover==='near'&&!coverPool){
    const d=Math.max(4/z,.16),y0=y-r-.30;
    line(c,x-d,y0,x,y0+.8*d,'#d4ebac',Math.max(1.2/z,.047));line(c,x,y0+.8*d,x+d,y0,'#d4ebac',Math.max(1.2/z,.047));
   }
   if(mobile&&actors.length>55&&e.hp===e.maxHp&&!e.shield&&!e.maxShield&&!coverPool&&!chosen&&!hpFlash&&hover?.entity?.id!==e.id){
    // Leave the ownership cue visible when a full health bar carries no extra information.
    ownershipMarker(c,x,y-rise-r*1.13-.1,Math.max(.074,2.4/z),t,relation(e.owner));
   }else if(e.maxHp>0&&e.kind!=='ore'&&e.kind!=='relay'){
    const width=Math.max((mobile||e.kind==="bastion_larva"||e.kind==="bastion_cocoon")?.70:1.1,r*1.46),py=y-rise-r*(building?1.42:1.13)-.15,lw=Math.max(1.35/z,.059),side=relation(e.owner),health=e.hp/e.maxHp;
    rect(c,x-width*.5-.04,py-.036,width+.08,lw+.072,'#1c282cde');rect(c,x-width/2,py,width*clamp(health,0,1),lw,health<.32?'#ff9b72':'#e3ebcc');
    const sh=shieldBarCapacity(e,this.rules,this.faction(e.owner));
    if(sh>0){
     rect(c,x-width/2,py-lw-.032,width,lw,'#17243e');rect(c,x-width/2,py-lw-.032,width*clamp((e.shield||0)/sh,0,1),lw,'#7beaff');
    }
    if(coverPool){
     const sy=py-lw-.032;
     rect(c,x-width/2,sy,width,lw,'#332b24');
     if(coverPool.value>0)rect(c,x-width/2,sy,width*coverPool.fraction,lw,coverPool.active?'#f4bb70':'#8f8170');
    }
    if(e.owner>0)ownershipMarker(c,x-width/2-Math.max(.135,4.2/z),py+lw*.5,Math.max(.065,2.1/z),t,side);
    if(e.dismantling){rect(c,x-width/2,py+lw+.05,width,.047,'#23383b');rect(c,x-width/2,py+lw+.05,width*clamp(e.dismantleProgress||0,0,1),.047,'#ffb56a');}
    else if((e.build>=0&&e.build<.999)||e.queue?.length||e.kind==="bastion_cocoon"&&e.owner===you&&e.broodOrderId){const pp=e.build<.999?e.build:e.progress;rect(c,x-width/2,py+lw+.05,width,.047,'#23383b');if(pp>0)rect(c,x-width/2,py+lw+.05,width*pp,.047,'#ffc172');}
   }
   if(e.kind==='relay'&&e.progress>0 && e.progress<1){c.beginPath();c.arc(x,y,r*1.23,-Math.PI/2,-Math.PI/2+TAU*e.progress);c.lineWidth=.11;c.strokeStyle='#fcdf8b';c.stroke();}
   if(recovering)c.globalAlpha=1;
  }
  for(const id of selected){const e=this.displayed.get(id)?.e;
   if(e?.owner!==you||!e.rally||!buildings.has(e.kind))continue;
   const {x,y}=e.rally;if(x>=left-.6&&x<=right+.6&&y>=top-.6&&y<=bottom+.6)rallyFlag(c,x,y);
  }
  this.combat.support(this,now,selected,minimal,effects,you);
  if(effects.length){
   this.combat.shots(this,effects,now,left,top,right,bottom,minimal);
   for(const fx of effects)if(fx.kind!=='shot'&&!isSupportEffect(fx.kind)&&fx.x+3>=left&&fx.y+3>=top&&fx.x-3<=right&&fx.y-3<=bottom)effect(c,fx,now,low);
  }
  c.setTransform(dpr,0,0,dpr,0,0);
  if(drag){const x=Math.min(drag.x,drag.toX),y=Math.min(drag.y,drag.toY),w=Math.abs(drag.toX-drag.x),h=Math.abs(drag.toY-drag.y);rect(c,x,y,w,h,'#9bffe537');c.strokeStyle='#cffff4';c.lineWidth=1;c.strokeRect(x+.5,y+.5,w,h);}
 }
 drawGround(c,{W,H,dpr,z,left,top,low}){
  c.setTransform(dpr,0,0,dpr,0,0);rect(c,0,0,W,H,this.theme.ground);c.setTransform(dpr*z,0,0,dpr*z,-left*dpr*z,-top*dpr*z);
  if(this.landReady){
   const x=Math.max(0,left),y=Math.max(0,top),w=Math.min(this.w,left+W/z)-x,h=Math.min(this.h,top+H/z)-y;
   const scale=this.land.naturalWidth/this.w;
   c.imageSmoothingEnabled=true;
   if(w>0&&h>0)c.drawImage(this.land,x*scale,y*scale,w*scale,h*scale,x,y,w,h);
   for(let i=0;i<this.patches.length;i++){
    const [cell,px,py]=this.patches[i];
    const d=this.w>89?2:1,base=this.w/d,at=Math.floor(cell/base)*d*this.w+(cell%base)*d;
    if(this.prevTerrain[at]==='.'&&px*d<x+w&&py*d<y+h&&(px+7)*d>x&&(py+7)*d>y)
     c.drawImage(this.land,(i*7+.5)*scale*d,(this.w+.5*d)*scale,6*scale*d,6*scale*d,(px+.5)*d,(py+.5)*d,6*d,6*d);
   }
   if(w>0&&h>0){
    if(!isPortedLandscape(this.landKey)){
     if(!low||this.landKey.startsWith('delta'))paintGrain(this,c,x,y,w,h,dpr*z);
     paintStoneMaterial(this,c,x,y,w,h,dpr*z);
    }
   }
  }else{
  c.imageSmoothingEnabled=false;c.drawImage(this.terrain,0,0,this.w,this.h);
  if(!this.landKey){
   if(!low&&dpr*z>=16){c.globalAlpha=.31;c.drawImage(this.decor,0,0,this.w,this.h);c.globalAlpha=1;}
   if(!low&&dpr*z>=20)drawTopo(c,left,top,W/z,H/z,this.w,this.h,this.prevTerrain);
  }
  if(!this.landKey&&this.ultra&&dpr>=.68){
   if(!this.relief||this.reliefTerrain!==this.prevTerrain||this.reliefTheme!==this.theme||this.reliefW!==this.w){
    this.relief=terrainLight(this);this.reliefTerrain=this.prevTerrain;this.reliefTheme=this.theme;this.reliefW=this.w;
   }
   c.imageSmoothingEnabled=true;c.drawImage(this.relief,0,0,this.w,this.h);
  }
  }
  if(this.elevationLayer&&!(this.landReady&&isPortedLandscape(this.landKey))){c.imageSmoothingEnabled=false;c.drawImage(this.elevationLayer,0,0,this.w,this.h);}
  c.imageSmoothingEnabled=!low;c.drawImage(low||dpr<.8?this.fogPixels:this.softFog(),0,0,this.w,this.h);c.imageSmoothingEnabled=true;
  c.strokeStyle=this.theme.edge;c.lineWidth=1/z;c.strokeRect(0,0,this.w,this.h);
  if(!this.landKey&&!low&&dpr*z>=17)drawGrid(c,left,top,W/z,H/z,this.w,this.h,z);
 }
 drawMini({W,H,dpr,camera,rules,you,relation,selected,effects,now,sceneW,sceneH,showOwnDestination=false}){
  const c=this.mc;const a=miniBounds(W,H,this.w,this.h);if(!a.s)return;c.setTransform(dpr,0,0,dpr,0,0);rect(c,0,0,W,H,this.theme.mini);c.imageSmoothingEnabled=false;c.drawImage(this.portedMini||this.overview,a.x,a.y,a.w,a.h);if(this.elevationLayer&&!this.portedMini)c.drawImage(this.elevationLayer,a.x,a.y,a.w,a.h);c.drawImage(this.fogPixels,a.x,a.y,a.w,a.h);c.imageSmoothingEnabled=true;
  c.save();c.beginPath();c.rect(a.x,a.y,a.w,a.h);c.clip();
  if(showOwnDestination&&selected.size===1){
   const e=ownRadarDestination(this.displayed.get(selected.values().next().value)?.e,you,this.w,this.h);
   if(e)circle(c,a.x+a.s*e.dx,a.y+a.s*e.dy,5.6,null,'#91e9ff',1.4);
  }
  // Public positions are not actors. Unseen sites never imply live activity.
  const deposits=this.deposits||noSites;
  for(let i=0;i<deposits.length;i++){
   const p=deposits[i],x=a.x+a.s*p.x,y=a.y+a.s*p.y,at=Math.floor(p.x)+this.w*Math.floor(p.y);
   const seen=this.prevFog?.charCodeAt(at)===50,live=seen&&this.liveDeposits[at]===1;
   const marker=rememberedOreMarker(this.oreMemory,i,seen,live);
   if(marker==='spent'){line(c,x-1.6,y-1.6,x+1.6,y+1.6,'#a4a79a',.9);line(c,x-1.6,y+1.6,x+1.6,y-1.6,'#a4a79a',.9);}
   else circle(c,x,y,2,marker==='live'?'#f4b859':'#241f19',marker==='live'?'#352915':'#ebaf68',.9);
  }
  for(const m of this.rememberedBuildings||noSites){
   const {x,y}=m;if(this.prevFog?.[Math.floor(y)*this.w+Math.floor(x)]==='2')continue;
   const px=a.x+a.s*x,py=a.y+a.s*y;
   c.save();c.globalAlpha=.60;c.strokeStyle=this.color(m.owner)||'#a3abb0';c.lineWidth=.9;c.strokeRect(px-2.4,py-2.4,4.8,4.8);c.restore();
  }
  for(let i=0;i<(this.objectives?.length||0);i++){if(this.sitesMask&(1<<i))continue;
   const p=this.objectives[i],x=a.x+a.s*p.x,y=a.y+a.s*p.y;
   diamond(c,x,y,4.7,'#162226','#101b22',2);
   c.setLineDash(siteDash);diamond(c,x,y,4.7,null,p.owner?this.color(p.owner):'#f8e5ac',1.5);c.setLineDash(noDash);
  }
  for(const m of this.displayed.values()){const e=m.e,k=actorBlend(m,now,this.prevFog,this.w,e.owner!==you),x=a.x+a.s*(m.ax+(e.x-m.ax)*k),y=a.y+a.s*(m.ay+(e.y-m.ay)*k),t=this.color(e.owner);if(e.kind==='ore'){if(!this.deposits?.length)circle(c,x,y,1.6,'#e5ad63');}else if(e.kind==='relay'){diamond(c,x,y,4.15,e.owner?t:'#f4d18c','#19272d',1);}else {const b=buildings.has(e.kind),r=b?2.65:1.65,side=relation?.(e.owner)||0;if(side===2){triangle(c,x,y-r-.6,x+r+.8,y+r*.79,x-r-.8,y+r*.79,t,'#1b2432',.6);}else if(side===1){circle(c,x,y,r,t,'#244342',.55);}else {rect(c,x-r-.5,y-r-.5,2*r+1,2*r+1,'#203738bb');rect(c,x-r,y-r,2*r,2*r,t);}if(selected.has(e.id))c.strokeStyle='#f0fff2',c.lineWidth=.7,c.strokeRect(x-r-.7,y-r-.7,2*r+1.4,2*r+1.4);}}
  for(const fx of effects)if(['ping','alarm','capture','loss','attack'].includes(fx.kind)){
   const x=a.x+a.s*fx.x,y=a.y+a.s*fx.y,t=Math.max(0,(now-fx.at)/fx.ms);
   const danger=['alarm','loss','attack'].includes(fx.kind),p=danger?t*4%1:t;
   const ink=danger?'#ff8b67':fx.kind==='ping'?'#a6ffe3':'#ffe489';
   circle(c,x,y,3+8*p,null,'#17242899',2.8);
   circle(c,x,y,3+8*p,null,ink,1.4);
   if(danger){line(c,x,y-3,x,y+.8,'#a72f1b',2.6);line(c,x,y-3,x,y+.8,'#fff0c8',1.5);circle(c,x,y+2.6,1,'#fff0c8','#a72f1b',.5);}
  }
  const cw=sceneW/camera.z*a.s,ch=sceneH/camera.z*a.s,cx=a.x+a.s*camera.x,cy=a.y+a.s*camera.y;c.strokeStyle='#ddffed';c.lineWidth=1;c.strokeRect(cx-cw/2+.5,cy-ch/2+.5,cw,ch);
  for(const id of selected){const e=this.displayed.get(id)?.e;
   if(e?.owner===you&&e.rally&&buildings.has(e.kind))rallyFlag(c,a.x+a.s*e.rally.x,a.y+a.s*e.rally.y,13);
  }
  c.restore();
  c.strokeStyle='#637b70';c.lineWidth=1;c.strokeRect(a.x+.5,a.y+.5,a.w,a.h);return a;
 }
}
export function actorBlend(m,now,fog,w,check){
 if(m.ax===m.e.x&&m.ay===m.e.y)return 1;
 const k=m.duration>0?clamp((now-m.when)/m.duration,0,1):1;
 if(k===1||!check||!m.e.owner)return k;
 const x=Math.floor(m.ax+(m.e.x-m.ax)*k),y=Math.floor(m.ay+(m.e.y-m.ay)*k);
 return fog?.[x+y*w]==='2'?k:1;
}
// The view intentionally publishes both goal fields only for our point
// orders. During assault a shot can briefly replace "assault" with "engage";
// an aimed attack has a target but does not have these two point fields.
export function ownRadarDestination(e,you,w,h){
 if(!e||you<=0||e.owner!==you||!(e.hp>0)||!mobiles.has(e.kind)||e.patrol||
    (!['move','assault','deploying','deployed','mine-site','mine-site-once'].includes(e.action)&&(e.action!=='engage'||e.target)))return null;
 const {dx,dy}=e;
 return Number.isFinite(dx)&&Number.isFinite(dy)&&dx>=0&&dy>=0&&dx<w&&dy<h?e:null;
}
export function miniBounds(W,H,w,h){const s=w&&h?Math.max(0,Math.min((W-6)/w,(H-5)/h)):0;return{x:(W-w*s)/2,y:(H-h*s)/2,w:w*s,h:h*s,s};}
function smooth(x){return x*x*(3-2*x);}
function noise(x,y,n){const i=Math.floor(x),j=Math.floor(y),u=smooth(x-i),v=smooth(y-j);const a=hash(i,j,n),b=hash(i+1,j,n),c=hash(i,j+1,n),d=hash(i+1,j+1,n);return(a*(1-u)+b*u)*(1-v)+(c*(1-u)+d*u)*v;}
// Generic materials sample one continuous world-space UV field. Geometry
// (including placement of the cast modules) still comes only from known cells.
function paintTile(c,x,y,w,h,p,terrain,theme){const ch=terrain[x+y*w]||'?',rx=x*p,ry=y*p,r=hash(x,y,1);
 if(ch==='#'&&theme===themes.dams){
  rect(c,rx,ry,p,p,theme.rock[Math.floor(r*theme.rock.length)]);
  if(y>0&&terrain[x+(y-1)*w]==='.')rect(c,rx,ry,p,p*.16,theme.rib);
  if(y+1<h&&terrain[x+(y+1)*w]==='.')rect(c,rx,ry+p*.84,p,p*.16,theme.rockLow);
  if(hash(x,y,7)>.42)rect(c,rx+p*.22,ry+p*.56,p*.57,p*.032,'#9ebfa740');
  return;
 }
 if(ch==='#'){rect(c,rx,ry,p,p,theme.rock[Math.floor(r*theme.rock.length)]);const split=theme===themes.delta,strike=hash(x,y,6),peak=(split?.14:.24)+(split?.60:.40)*hash(x,y,11),ledge=(split?.21:.38)+.29*hash(x,y,12);path(c,[[rx,ry+p*ledge],[rx+p*peak,ry],[rx+p,ry+p*.10],[rx+p*(split?.91:.86),ry+p*(split?.33:.51)],[rx+p*(split?.37:.25),ry+p*.74]],strike<.5?theme.rockHigh:'#5f5c5462');path(c,[[rx+p*.04,ry+p*.73],[rx+p*peak,ry+p*.47],[rx+p*.95,ry+p*.60],[rx+p*.8,ry+p],[rx,ry+p]],theme.rockLow);
  const north=y===0||terrain[x+(y-1)*w]!=='#',south=y===h-1||terrain[x+(y+1)*w]!=='#',east=x===w-1||terrain[x+1+y*w]!=='#',west=x===0||terrain[x-1+y*w]!=='#';if(north){path(c,[[rx,ry],[rx+p,ry],[rx+p,ry+p*.08],[rx+p*peak,ry+p*.13],[rx,ry+p*.08]],theme.rib);}if(south){path(c,[[rx,ry+p],[rx,ry+p-p*.16],[rx+p*peak,ry+p-p*.06],[rx+p,ry+p-p*.18],[rx+p,ry+p]],'#4c5148');}if(east)rect(c,rx+p-2,ry,2,p,'#52594a90');if(west)rect(c,rx,ry,2,p,'#c7b68a70');
 }else{const big=noise(x*.105,y*.105,25)*.43+noise(x*.27,y*.27,30)*.26;const tone=Math.floor(Math.max(0,Math.min(.999,r*.09+.18+big))*theme.salt.length);rect(c,rx,ry,p,p,theme.salt[tone]);
  if(ch==='?')return;
  if(theme===themes.quarry){
   const dx=x+.5-w/2,dy=y+.5-h/2-1;
   if(dx*dx/144+dy*dy/81<1)rect(c,rx,ry,p,p,'#a562332b');
   if(Math.abs(dx)>=11&&Math.abs(dx)<=16&&Math.abs(dy)<=2&&hash(x,y,3)>.34)
    line(c,rx+p*.08,ry+p*.58,rx+p*.93,ry+p*.58,'#efcda96f',p*.047);
  }else if(theme===themes.dams&&Math.abs(x+.5-w/2)<18&&Math.abs(y+.5-h/2)===17&&x%2===0){
   rect(c,rx+p*.13,ry+p*.48,p*.60,p*.048,'#486c665f');
  }
  const above=y>0&&terrain[x+(y-1)*w]==='#',side=x>0&&terrain[x-1+y*w]==='#';if(above){path(c,[[rx,ry],[rx+p,ry],[rx+p,ry+p*.40],[rx+p*.46,ry+p*.64],[rx,ry+p*.41]],'#4e4c4136');path(c,[[rx,ry],[rx+p,ry],[rx+p,ry+p*.19],[rx+p*.52,ry+p*.28],[rx,ry+p*.24]],'#403c392d');}if(side)path(c,[[rx,ry],[rx+p*.21,ry],[rx+p*.36,ry+p*.62],[rx,ry+p]],'#4e4c4124');
  if(hash(x,y,3)>.62){const sy=.24+hash(x,y,8)*.46,side=.20+hash(x,y,16)*.36;path(c,[[rx+p*.13,ry+p*sy],[rx+p*side,ry+p*(sy-.08)],[rx+p*.88,ry+p*(sy-(theme===themes.delta?.27:.115))],[rx+p*(side+.09),ry+p*(sy+.015)]],theme.dust);}
  if(hash(x,y,3)<.24){const sy=.22+hash(x,y,8)*.51;path(c,[[rx+p*.19,ry+p*sy],[rx+p*.45,ry+p*(sy-.10)],[rx+p*.82,ry+p*(sy-.05)],[rx+p*.56,ry+p*(sy+.03)]],theme.darkDust);}
 }}
function paintDecor(c,x,y,w,h,terrain){const ch=terrain[x+y*w]||'?';c.clearRect(x*7,y*7,7,7);if(ch!=='?'){for(let i=0;i<5;i++){const at=Math.floor(hash(x,y,i+21)*49),fill=hash(x,y,i+32)>.51?'#fff5cd45':'#64584a44';rect(c,x*7+at%7,y*7+Math.floor(at/7),.7,.6,fill);}}}
function drawTopo(c,left,top,w,h,W,H,terrain){c.lineWidth=.025;c.strokeStyle='#716c5662';const ymin=Math.max(1,Math.floor(top/4)*4),ymax=Math.min(H,top+h+3);const xmin=Math.max(1,Math.floor(left/8)*8),xmax=Math.min(W,left+w+5);for(let y=ymin;y<ymax;y+=2.9){c.beginPath();let drawing=false;for(let x=xmin;x<xmax;x+=.6){const yy=y+Math.sin(x*.37+y*.64)*.66+Math.cos(x*.16+y*.26)*.52;const here=terrain[Math.floor(x)+Math.floor(yy)*W];const open=here==='.'&&hash(Math.floor(x/7),Math.floor(y/5),4)>.31;if(open){if(drawing)c.lineTo(x,yy);else c.moveTo(x,yy);}drawing=open;}c.stroke();}}
function drawBuildGrid(c,left,top,right,bottom,w,h,z){
 const x0=Math.max(0,Math.floor(left)),y0=Math.max(0,Math.floor(top));
 const x1=Math.min(w,Math.ceil(right)),y1=Math.min(h,Math.ceil(bottom));
 if(x0>=x1||y0>=y1)return;
 c.beginPath();c.strokeStyle='#d7e0ce45';c.lineWidth=1/z;
 for(let x=x0;x<=x1;x++){c.moveTo(x,y0);c.lineTo(x,y1);}
 for(let y=y0;y<=y1;y++){c.moveTo(x0,y);c.lineTo(x1,y);}
 c.stroke();
}
function drawGrid(c,left,top,w,h,W,H,z){c.fillStyle='#eee2b852';const xmin=Math.max(0,Math.floor(left/5)*5),ymin=Math.max(0,Math.floor(top/5)*5);const l=4/z,b=.8/z;for(let x=xmin;x<W&&x<left+w+5;x+=5)for(let y=ymin;y<H&&y<top+h+5;y+=5){c.fillRect(x-l,y-b,2*l,2*b);c.fillRect(x-b,y-l,2*b,2*l);}}
// Preserve faction art; individual ownership ink is drawn separately on
// the ground stripe, tactical badge, radar and capture ring.
const factionArt={
 bastion:{edge:'#272f31',shade:'#3e4543',face:'#686f67',top:'#aeb0a2',light:'#e2e3c8',lamp:'#d4ebac',core:'#465041',floor:'#747e70'},
 forge:{edge:'#33271f',shade:'#604333',face:'#936044',top:'#c68d64',light:'#f1ba8c',lamp:'#ffcb7b',core:'#513933',floor:'#8f7561'},
 drift:{edge:'#192c36',shade:'#284655',face:'#4d7b8f',top:'#82b2c3',light:'#d1e8ed',lamp:'#92e7ff',core:'#22404f',floor:'#6a8491'},
 prism:{edge:'#362f47',shade:'#746b8b',face:'#ada0b9',top:'#e5dace',light:'#fff1d7',lamp:'#c4a4fd',core:'#57416f',floor:'#8a8290'},
};
const twoSides=[-1,1];
const factionOf=id=>Object.hasOwn(factionArt,id)?id:'forge';
const hullProportions={worker:[.94,.86],scout:[.78,.95],guard:[1.01,.95],heavy:[1.06,.96],
 bulwark:[1.05,.89],guide:[.91,.95],pulse:[.94,.94],repairer:[.91,.91],interceptor:[.97,.98],observer:[.91,.92],shield:[1.04,.89]};
function lamp(c,x,y,ink,r=.035,wall='#26353b'){circle(c,x,y,r,wall);circle(c,x,y,r*.69,ink);}
function gun(c,x,y,size,p){line(c,x,y,x,y-size,p.edge,.23);line(c,x,y-.08,x,y-size+.08,p.light,.088);}
function hullP(c,points,p,ink=p.top){path(c,points,ink,p.edge,.103);}
function plasticLens(c,x,y,r,p){
 ellipse(c,x,y,r,r*.88,p.core,p.edge,.078);circle(c,x,y,r*.53,p.lamp,p.edge,.063);
}
function drawDrone(c,k,faction,blink){
 const p=factionArt[faction],[wide,long]=hullProportions[k]||[1,1];
 c.save();c.scale(wide,long);
 if(faction==='drift'&&k==='heavy'){
  // Buran's same low silhouette when an atlas is unavailable. Paint-only:
  // the existing actor centre and rotation remain untouched.
  path(c,[[-.91,-.50],[-.76,-.77],[.76,-.77],[.91,-.50],[.88,.65],[.72,.83],[-.72,.83],[-.88,.65]],'#182c49','#192b39',.074);
  path(c,[[-.43,-.53],[.43,-.53],[.48,.48],[.35,.64],[-.35,.64],[-.48,.48]],'#284367','#192b39',.056);
  for(const s of twoSides){
   const x=s*.58;
   path(c,[[x-.28,-.38],[x+.28,-.38],[x+.31,.50],[x+.18,.69],[x-.18,.69],[x-.31,.50]],'#2e4d73','#182b3c',.060);
   for(let j=0;j<3;j++)line(c,x-.17,.19+j*.105,x+.17,.19+j*.105,'#203349',.053);
   ellipse(c,x,-.51,.27,.50,'#283746','#142636',.065);
   ellipse(c,x,-.94,.27,.148,'#638095','#162c40',.038);
   ellipse(c,x,-.954,.230,.122,'#26384c');
   ellipse(c,x,-.970,.207,.097,'#070d16');
   line(c,x-.13,.56,x+.13,.56,p.lamp,.05);
  }
  ellipse(c,0,.10,.31,.32,'#102840','#415b73',.063);
  line(c,0,-.09,0,.31,'#afc8dc',.041);
  for(let j=0;j<3;j++)line(c,-.17,-.28-j*.075,.17,-.28-j*.075,'#59b7d4',.041);
  c.restore();return;
 }
 if(faction==='forge'){
  if(k==='heavy'||k==='bulwark'||k==='suppressor'||k==='scout'){
   // Compact native fallback. The real race sheets remain the default path.
   const slim=k==='scout',track=slim?.52:.79;
   for(const s of twoSides){
    hullP(c,[[s*(track-.15),-.92],[s*(track+.12),-.96],[s*(track+.21),-.69],
     [s*(track+.2),.75],[s*(track+.10),.98],[s*(track-.16),.88]],p,'#343641');
    for(let i=0;i<6;i++)line(c,s*(track-.08),-.7+i*.28,s*(track+.17),-.7+i*.28,'#73706a',.046);
   }
   const w=slim?.52:.71;
   hullP(c,[[-w*.78,-.91],[w*.78,-.91],[w,-.63],[w*.96,.67],[w*.75,.90],[-w*.75,.90],[-w*.96,.67],[-w,-.63]],p,'#a7643b');
   if(k==='heavy'){
    for(const s of twoSides){
     line(c,s*.25,-.27,s*.25,-1.16,'#282a31',.23);
     line(c,s*.25,-1.10,s*.25,-1.18,'#b59a79',.23);
    }
    hullP(c,[[-.55,-.26],[-.32,-.44],[.33,-.44],[.55,-.20],[.50,.34],[.24,.52],[-.30,.53],[-.55,.29]],p,'#ae6944');
    ellipse(c,0,.24,.21,.10,'#74452f',null);
   }else if(k==='scout'){
    ellipse(c,0,.08,.28,.59,'#162433','#543d32',.07);
    line(c,.32,.61,.52,1.03,'#8e9498',.053);
    lamp(c,-.37,-.69,'#ffcb74',.101,p.edge);
   }else if(k==='bulwark'){
    ellipse(c,0,.16,.25,.20,'#b39270',p.edge,.066);
    for(const s of twoSides){
     line(c,s*.43,.56,s*.48,-.5,'#4e4c4a',.13);
     hullP(c,[[.029*s,-.89],[.21*s,-.97],[.96*s,-.70],[.99*s,-.48],[.87*s,-.33],[.033*s,-.53]],p,'#a76034');
     line(c,s*.11,-.81,s*.91,-.56,'#ecaf48',.096);
     for(const a of [.28,.52,.76])line(c,s*(a-.04),-.88+a*.32,s*(a+.06),-.80+a*.32,'#332c29',.067);
    }
   }else{
    for(const s of twoSides){
     const x=.35*s;
     hullP(c,[[x-.26,-.46],[x-.17,-.60],[x+.18,-.60],[x+.26,-.46],[x+.26,.56],[x+.16,.66],[x-.19,.66],[x-.26,.56]],p,'#a65d36');
     for(const xx of [-.11,.11])for(const yy of [-.31,0,.31]){
      ellipse(c,x+xx,yy,.092,.10,'#232731',null);
      ellipse(c,x+xx,yy+.015,.055,.06,'#bf5b32',null);
     }
    }
   }
   c.restore();return;
  }
  for(const s of twoSides){
   hullP(c,[[s*.49,-.67],[s*.92,-.58],[s*.93,.55],[s*.71,.75],[s*.52,.63]],p,p.shade);
   line(c,s*.76,-.39,s*.78,.38,p.light,.104);
  }
  hullP(c,[[-.62,-.61],[-.43,-.81],[.45,-.81],[.64,-.58],[.62,.53],[.43,.70],[-.45,.70],[-.62,.51]],p);
  hullP(c,[[-.30,.14],[.29,.14],[.32,.41],[.11,.55],[-.25,.47]],p,p.core);
 }else if(faction==='drift'){
  if(k==='scout'||k==='interceptor'){
   // Art-only small-zoom silhouettes; forward remains -Y in the
   // fallback canvas. The scout is a narrow swept silver-blue drop;
   // the interceptor looks like a low wheeled sport machine.
   const sokol=k==='interceptor';
   path(c,[[0,-1.03],[.22,-.46],[.43,.34],[.49,.73],[.32,.90],[-.32,.90],[-.49,.73],[-.43,.34],[-.22,-.46]],'#244d82','#132c42',.062);
   for(const s of twoSides){
    if(sokol){
     for(const y of [-.09,.25,.58]){
      ellipse(c,s*.57,y,.125,.15,'#142131','#25343e',.035);
      line(c,s*.64,y-.055,s*.64,y+.055,'#6b859a',.038);
     }
     path(c,[[s*.21,-.37],[s*.55,-.15],[s*.57,.66],[s*.42,.87],[s*.22,.67]],'#2a5185','#182c40',.06);
     path(c,[[s*.26,-.46],[s*.35,-.97],[s*.48,-.92],[s*.51,-.15],[s*.38,.02]],'#a0afbd','#314655',.056);
     line(c,s*.38,-.84,s*.42,-.22,'#42556a',.07);
     path(c,[[s*.31,.43],[s*.48,.44],[s*.43,.69],[s*.27,.71]],'#9aaabd','#243650',.038);
    }else{
     path(c,[[s*.19,-.38],[s*.36,-.22],[s*.48,.20],[s*.56,.66],[s*.42,.85],[s*.23,.78]],'#a6b6c3','#263e56',.055);
     path(c,[[s*.39,-.07],[s*.66,.10],[s*.48,.34]],'#366494','#1a3854',.038);
     line(c,s*.29,-.20,s*.35,.05,'#67d5f3',.065);
    }
    line(c,s*.32,.75,s*.44,.75,'#67d5f3',.058);
   }
   ellipse(c,0,-.13,.205,sokol?.38:.47,'#101d2e','#516b81',.052);
   line(c,0,-.41,0,.12,'#91dbe7',.042);
   for(let j=0;j<3;j++)line(c,-.15,.42+j*.075,.15,.42+j*.075,'#182d45',.048);
   c.restore();return;
  }
  for(const s of twoSides){
   hullP(c,[[s*.18,-.20],[s*.42,-.16],[s*.65,.37],[s*.99,.78],[s*.66,.75],[s*.22,.45]],p,p.face);
   line(c,s*.37,.30,s*.81,.64,p.light,.093);
  }
  hullP(c,[[0,-1.12],[.16,-.65],[.29,-.20],[.23,.46],[.15,.77],[-.18,.76],[-.23,.49],[-.30,-.18],[-.16,-.68]],p);
  line(c,0,-.92,0,-.37,p.light,.088);
 }else if(faction==='prism'){
  // Light/cold-cache: preserve the same silhouettes as the Iris roster bake.
  // Local coordinates only: no lift, simulation radius or selection changes.
  if(k==='worker'||k==='heavy'||k==='guard'||k==='pulse'||k==='scout'||k==='observer'){
   const plum='#342543',violet='#765887',glow='#c387dd',ivory='#d7cbd4',shadow='#786779';
   const face=(pts,fill)=>path(c,pts,fill,p.edge,.046);
   const fld=(s,pts,fill)=>face(pts.map(([x,y])=>[x*s,y]),fill);
   const gem=(x,y,rx,ry,col=violet)=>{
    let ring=[];for(let i=0;i<8;i++){const a=i*Math.PI/4;ring.push([x+rx*Math.cos(a),y+ry*Math.sin(a)]);}
    face(ring,plum);const mid=[x-rx*.09,y-ry*.25];
    for(let i=0;i<8;i++){path(c,[ring[i],ring[(i+1)%8],mid],i===5?glow:i>3?col:i>1?plum:violet);}
   };
   if(k==='heavy'){
    gem(0,.27,.68,.57,plum);
    for(const s of twoSides){
     fld(s,[[.27,.85],[.50,.49],[.43,.04],[.18,-.22],[.06,-.03],[.09,.49]],plum);
     fld(s,[[.27,.85],[.43,.42],[.18,-.22]],violet);
     fld(s,[[.79,.65],[1.04,.36],[.98,-.21],[.72,-1.06],[.55,-1.04],[.38,.05]],shadow);
     fld(s,[[.79,.65],[1.04,.36],[.72,-1.06],[.72,-.03]],ivory);
     fld(s,[[.71,.41],[.84,-.03],[.68,-1.06],[.58,-1.02],[.52,-.12]],violet);
    }gem(0,.15,.13,.24,glow);
   }else if(k==='guard'){
    gem(0,.20,.64,.65);
    for(const s of twoSides){
     fld(s,[[.32,.64],[.83,.77],[1.01,.36],[1.04,-.29],[.66,-.60],[.46,-.28]],ivory);
     fld(s,[[.66,.47],[.84,.48],[.89,-.10],[.67,-.39]],violet);
     for(const [x,y] of [[.19,-1.10],[.49,-.91]]){
      fld(s,[[x-.10,-.14],[x+.13,-.11],[x+.20,-.35],[x+.03,y],[x-.03,-.57]],plum);
      fld(s,[[x+.13,-.11],[x+.20,-.35],[x+.03,y]],violet);
     }
    }gem(0,.22,.35,.37,glow);
   }else if(k==='pulse'){
    gem(0,.12,.58,.64);
    for(const s of twoSides){
     for(const [x,y,ox,oy,col] of [[.59,-.98,.25,-.16,ivory],[.93,-.69,.34,.02,violet],[1.21,-.31,.45,.18,ivory]]){
      fld(s,[[ox,oy],[ox+.13,oy+.15],[x+.09,y+.40],[x,y],[x-.18,y+.08]],col);
      fld(s,[[ox+.13,oy+.15],[x+.09,y+.40],[x,y]],shadow);
     }
    }gem(0,.25,.34,.29,glow);gem(0,-.55,.25,.24,glow);
   }else if(k==='worker'){
    gem(0,.06,.65,.56,plum);gem(0,.09,.28,.21,glow);
    for(const s of twoSides){
     fld(s,[[.70,-.47],[.96,-.12],[.93,.36],[.61,.69],[.20,.85],[.53,.49],[.61,.14],[.52,-.29]],ivory);
     fld(s,[[.96,-.12],[.93,.36],[.61,.69],[.20,.85],[.77,.27]],shadow);
     gem(s*.23,-.52,.17,.19,blink?p.light:glow);
    }
   }else if(k==='scout'){
    for(const s of twoSides){
     fld(s,[[.02,-1.10],[.86,.59],[.82,.77],[.54,.71],[.31,.07]],ivory);
     fld(s,[[.02,-1.10],[.86,.59],[.64,.42]],violet);
     fld(s,[[.15,.20],[.59,.34],[.61,.46],[.16,.38]],shadow);
     fld(s,[[.13,.42],[.26,.45],[.33,1.02]],violet);
    }gem(0,.29,.26,.34,glow);
   }else{
    for(let i=0;i<3;i++){const a=-Math.PI*.50+i*Math.PI*2/3;
     for(let j=0;j<3;j++){const u=a+.22+j*.55;
      face([[.96,0],[.96,.47],[.77,.53],[.75,.05]].map(([r,v])=>[r*Math.cos(u+v),r*Math.sin(u+v)]),ivory);}
     gem(.89*Math.cos(a),.89*Math.sin(a),.13,.13,glow);
     face([[.39,.02],[.54,.68],[.45,1.30],[.34,1.70]].map(([r,v])=>[r*Math.cos(a+v),r*Math.sin(a+v)]),violet);
    }gem(0,0,.29,.33,glow);
   }
   c.restore();return;
  }
  // Two actual islands. The tail bridge never covers the opening.
  line(c,-.56,.32,-.16,.55,p.edge,.20);line(c,-.16,.55,.56,.36,p.edge,.17);
  line(c,-.52,.29,-.13,.49,p.face,.13);line(c,-.13,.49,.59,.30,p.face,.14);
  for(const s of twoSides){
   const y=-s*.16,x=s*.57,scale=s<0?1:k==='heavy'?.84:.72;
   c.save();c.translate(x,y);c.scale(scale,scale);
   hullP(c,[[-.34,-.34],[-.10,-.50],[.22,-.41],[.36,-.10],[.30,.25],[.06,.44],[-.26,.30]],p);
   hullP(c,[[-.26,-.24],[-.08,-.43],[.22,-.36],[.29,-.17],[.01,-.16]],p,p.light);
   plasticLens(c,0,.07,.18,p);c.restore();
  }
 }else {
  for(const s of twoSides){
   hullP(c,[[s*.38,-.65],[s*.74,-.73],[s*.99,-.47],[s*.94,.47],[s*.75,.71],[s*.47,.62],[s*.39,.45]],p,p.shade);
   hullP(c,[[s*.53,-.57],[s*.75,-.58],[s*.86,-.39],[s*.83,.46],[s*.72,.56],[s*.55,.46]],p,p.face);
   line(c,s*.78,-.40,s*.78,.34,p.light,.11);
  }
  hullP(c,[[-.70,-.40],[.70,-.40],[.77,-.20],[.70,.08],[-.69,.08],[-.76,-.17]],p);
  line(c,-.62,-.33,.62,-.33,p.light,.11);
 }
 if(k==='worker'){
  for(const s of twoSides){
   hullP(c,[[s*.32,-.38],[s*.51,-.38],[s*.57,-.86],[s*.52,-1.00],[s*.31,-.95],[s*.32,-.77],[s*.39,-.77]],p,p.face);
   line(c,s*.49,-.45,s*.50,-.87,p.light,.087);
  }
  lamp(c,0,.26,blink?'#fff9a8':p.lamp,.14,p.edge);
 }else if(k==='scout'){
  hullP(c,[[-.13,-.48],[0,-.79],[.13,-.50],[.14,-.19],[-.14,-.19]],p,p.core);
  line(c,-.076,-.42,.08,-.42,p.light,.080);
 }else if(k==='guard'){
  if(faction==='drift')hullP(c,[[-.44,-.34],[.44,-.34],[.41,-.10],[-.41,-.10]],p,p.face);
  else if(faction==='prism')hullP(c,[[-.18,-.33],[.17,-.33],[.16,.16],[-.14,.17]],p,p.core);
  else hullP(c,[[-.30,-.37],[.30,-.37],[.28,.19],[-.28,.19]],p,p.face);
  gun(c,0,-.12,1.04,p);
 }else if(k==='heavy'){
  if(faction==='forge'){
   hullP(c,[[-.98,-.50],[-.77,-.82],[.77,-.82],[.98,-.50],[.83,-.39],[-.83,-.39]],p,p.face);
   line(c,-.70,-.67,.70,-.67,p.light,.19);
  }else if(faction==='prism'){
   for(const s of twoSides){
    hullP(c,[[s*.31,-.22],[s*.31,-.79],[s*.76,-.87],[s*.91,-.60],[s*.83,-.30]],p);
    line(c,s*.39,-.74,s*.74,-.79,p.light,.10);
   }
  }else{
   for(const s of twoSides){
    hullP(c,[[0,-.66],[s*.65,-.72],[s*.78,-.51],[s*.57,-.36],[0,-.37]],p,p.face);
    line(c,s*.06,-.52,s*.60,-.56,p.light,.08);
   }
  }
 }else if(k==='shield'||k==='bulwark'){
  const w=k==='shield'?1.04:.83;
  hullP(c,[[-w,-.48],[-w,-.80],[w,-.80],[w,-.48],[w*.88,-.28],[-w*.88,-.28]],p);
  line(c,-w*.85,-.60,w*.85,-.60,p.light,.18);
 }else if(k==='repairer'){
  for(const s of twoSides)line(c,s*.32,-.22,s*.43,.46,p.light,.18);
  line(c,-.37,.26,.37,.26,p.lamp,.12);
 }else if(k==='observer'){
  ellipse(c,0,-.28,.48,.46,null,p.edge,.24);
  ellipse(c,0,-.28,.46,.44,null,p.light,.13);
 }else if(k==='guide'){
  for(const s of twoSides)line(c,s*.63,-.53,s*.77,.57,p.light,.13);
 }else if(k==='suppressor'){
  for(const s of twoSides)hullP(c,[[s*.43,.23],[s*.64,-.41],[s*.94,-.38],[s*.78,.49]],p,p.face);
  gun(c,0,-.02,1.13,p);
 }else if(k==='pulse'){
  for(const s of twoSides)plasticLens(c,s*.53,-.51,.23,p);
 }else if(k==='interceptor'){
  for(const s of twoSides){
   hullP(c,[[s*.16,-.17],[s*.31,-.83],[s*.49,-.95],[s*.55,-.66],[s*.49,-.26]],p,p.face);
   line(c,s*.40,-.81,s*.33,-.29,p.light,.095);
  }
 }
 c.restore();
}
const edge='#23363d',dark='#253944';
const foundation={
 bastion:[[-.89,-.75],[.89,-.75],[1.10,-.46],[1.10,.61],[.68,.83],[-.68,.83],[-1.10,.61],[-1.10,-.46]],
 forge:[[-1.10,-.48],[-.90,-.73],[.86,-.73],[1.10,-.48],[1.10,.64],[.83,.80],[-.85,.80],[-1.10,.64]],
 drift:[[.17,-.87],[.90,-.57],[1.15,.42],[.55,.76],[-.66,.68],[-1.13,.38],[-.71,-.52]],
 prism:[[0,-.87],[.96,-.42],[1.02,.45],[.22,.81],[-.81,.59],[-1.03,.22],[-.84,-.45]],
};
function casePlate(c,x,y,w,h,p){
 const x2=x+w,y2=y+h;
 path(c,[[x,y],[x2,y],[x2,y2],[x,y2]],p.face,p.edge,.052);
 path(c,[[x,y],[x+.11,y-.20],[x2+.11,y-.20],[x2,y]],p.top,p.edge,.050);
 path(c,[[x2,y],[x2+.11,y-.20],[x2+.11,y2-.20],[x2,y2]],p.shade,p.edge,.047);
}
function lensBlock(c,x,y,r,p){
 path(c,[[x,y-r],[x+r*.7,y-r*.30],[x+r*.63,y+r*.49],[x,y+r*.64],[x-r*.66,y+r*.42],[x-r*.67,y-r*.21]],p.top,p.edge,.075);
 path(c,[[x,y-r],[x+r*.7,y-r*.30],[x+r*.63,y+r*.49],[x,y+r*.64]],p.face,p.edge,.052);
 line(c,x,y-r+.11,x,y+r*.55,p.core,.067);
}
function drawStructure(c,k,faction){
 const p=factionArt[faction];
 if(faction!=='prism')ellipse(c,.13,.35,1.13,.71,'#19283148');
 path(c,foundation[faction],p.floor,p.edge,.071);
 if(faction==='forge'){
  line(c,-.89,.62,.86,.62,p.light,.059);
  if(k==='hq'){
   casePlate(c,-.90,-.32,1.68,.78,p);casePlate(c,-.76,-.76,.32,.72,p);casePlate(c,.43,-.76,.31,.72,p);
   path(c,[[-.40,-.48],[.33,-.48],[.42,.09],[-.42,.09]],p.core,p.edge,.075);
   line(c,-.32,-.32,.30,-.32,p.lamp,.11);line(c,-.43,.30,.42,.30,p.light,.06);
  }else if(k==='yard'){
   casePlate(c,-.97,-.36,1.80,.70,p);casePlate(c,-.96,-.60,.29,.80,p);casePlate(c,.56,-.60,.26,.80,p);
   rect(c,-.59,-.23,1.10,.59,p.edge);
   for(let j=0;j<4;j++)line(c,-.51,j*.10-.07,.42,j*.10-.07,p.floor,.055);
   line(c,-.62,-.25,.55,-.25,p.lamp,.12);
  }else if(k==='depot'){
   for(const [x,y] of [[-.67,-.48],[.02,-.48],[-.67,.04],[.02,.04]]){
    casePlate(c,x,y,.54,.42,p);line(c,x+.07,y+.17,x+.45,y+.17,p.light,.07);
   }
  }else{
   casePlate(c,-.64,.12,1.10,.33,p);casePlate(c,-.39,-.66,.66,.97,p);
   path(c,[[-.62,-.73],[-.42,-.99],[.42,-.99],[.60,-.71],[.38,-.44],[-.43,-.44]],p.top,p.edge,.09);
   line(c,.07,-.73,.80,-.92,p.edge,.22);line(c,.22,-.77,.75,-.91,p.light,.077);
  }
 }else if(faction==='drift'){
  if(k==='hq'){
   path(c,[[-1.02,.28],[-.60,-.44],[.50,-.99],[1.00,-.56],[.38,.46],[-.32,.64]],p.face,p.edge,.09);
   path(c,[[-.88,.16],[-.30,-.53],[.57,-1.08],[.80,-.67],[.29,.17],[-.37,.32]],p.top,p.edge,.075);
   path(c,[[-.60,.15],[-.38,-.23],[.47,-.80],[.61,-.61],[.15,.03]],p.core,p.edge,.048);
   line(c,-.85,.36,.63,-.69,p.lamp,.09);line(c,-.62,.49,.20,.31,p.light,.05);
  }else if(k==='yard'){
   path(c,[[-1.01,.26],[-.51,-.58],[.63,-.83],[.99,-.42],[.54,.18],[-.46,.60]],p.face,p.edge,.086);
   path(c,[[-.91,.16],[-.52,-.65],[.38,-.78],[.52,-.55],[-.13,-.19]],p.top,p.edge,.075);
   path(c,[[-.51,.49],[.09,-.31],[.67,-.55],[.78,-.34],[.39,.38]],p.core,p.edge,.063);
   line(c,-.39,.33,.33,-.37,p.lamp,.088);line(c,-.14,.36,.51,-.24,p.light,.054);
  }else if(k==='depot'){
   for(const [x,y] of [[-.46,-.34],[.26,-.04],[-.31,.27]]){
    path(c,[[x-.36,y],[x+.22,y-.30],[x+.42,y-.13],[x+.10,y+.39],[x-.40,y+.28]],p.top,p.edge,.072);
    line(c,x-.28,y+.17,x+.24,y-.10,p.core,.105);line(c,x-.27,y+.24,x+.18,y+.03,p.light,.058);
   }
  }else{
   path(c,[[-.72,.26],[-.20,-.61],[.40,-.82],[.66,-.47],[.39,.33],[-.19,.51]],p.face,p.edge,.087);
   path(c,[[-.40,.17],[-.12,-.75],[.56,-.96],[.67,-.66],[.22,.15]],p.top,p.edge,.074);
   line(c,.24,-.56,.86,-1.02,p.edge,.17);line(c,.39,-.67,.82,-.98,p.lamp,.059);
  }
 }else if(k==='hq'){
  lensBlock(c,-.55,-.04,.55,p);lensBlock(c,.56,-.05,.56,p);lensBlock(c,0,-.10,1.11,p);
  line(c,-.66,.27,-.23,.51,p.lamp,.09);line(c,.23,.51,.66,.27,p.lamp,.09);
 }else if(k==='yard'){
  path(c,[[0,-.52],[.74,-.11],[.60,.50],[-.52,.62],[-.84,.09]],p.shade,p.edge,.076);
  lensBlock(c,-.55,-.19,.68,p);lensBlock(c,.56,-.22,.67,p);
  path(c,[[-.37,.04],[0,-.23],[.39,.01],[.60,.49],[-.56,.49]],p.core,p.edge,.063);
  for(let i=0;i<3;i++)line(c,-.38-i*.05,.10+i*.14,.38+i*.05,.10+i*.14,i===0?p.lamp:p.light,.064);
 }else if(k==='depot'){
  lensBlock(c,-.48,-.16,.52,p);lensBlock(c,.46,-.17,.52,p);lensBlock(c,0,.20,.60,p);
  line(c,-.31,.47,.31,.47,p.lamp,.073);
 }else{
  lensBlock(c,0,.04,.81,p);lensBlock(c,0,-.35,.68,p);
  ellipse(c,0,-.77,.35,.23,p.core,p.edge,.059);lamp(c,0,-.79,p.lamp,.18,p.edge);
 }
}
function ore(c,now,e,low){ellipse(c,.12,.22,.95,.62,'#6f614a9c');for(const [xx,yy,s] of [[-.52,.11,.44],[.53,.14,.49],[-.14,-.24,.78],[.24,.39,.33]]){const z=(-.91)*s,w=.42*s;path(c,[[xx-w,yy+.09],[xx-.24*s,yy+z*.76],[xx+.14*s,yy+z],[xx+w,yy-.25*s],[xx+w,yy+.24*s],[xx-.09*s,yy+.33*s]],'#d79a5e','#77573b',.048);path(c,[[xx+.14*s,yy+z],[xx+.24*s,yy-.15*s],[xx+w,yy+.24*s],[xx-.09*s,yy+.33*s]],'#a56e43',null);path(c,[[xx-.24*s,yy+z*.76],[xx+.14*s,yy+z],[xx+.24*s,yy-.15*s],[xx-.17*s,yy-.20*s]],'#f6d79a',null);}if(!low&&Math.sin(now/523+(e.id||0))>.8){line(c,-.12,-.75,-.12,-.58,'#fff0b0',.033);line(c,-.19,-.67,-.05,-.67,'#fff0b0',.033);}}
function relay(c,t,now,low,e,baked){
 if(!baked){ellipse(c,.10,.34,1.15,.69,'#42504a54');path(c,[[-1.04,.05],[-.51,-.42],[.43,-.42],[1.02,.04],[.61,.64],[-.63,.65]],'#75887a',edge,.07);ellipse(c,0,.14,.68,.44,dark,t,.074);path(c,[[-.23,.20],[-.11,-.81],[.12,-.81],[.28,.19],[.11,.39],[-.11,.39]],'#80958d',edge,.08);line(c,0,.26,0,-.76,t,.096);}
 else ellipse(c,0,.22,.71,.37,null,t,.074);
 circle(c,0,-.91,.19,t,edge,.049);
 if(!low){const p=(now/1050+(e.id||0)*.037)%1;ellipse(c,0,-.80,.28+p*.32,.12+p*.18,null,t+Math.floor((1-p)*150).toString(16).padStart(2,'0'),.043);}}
function effect(c,fx,now,low){const p=Math.min(1,Math.max(0,(now-fx.at)/fx.ms));const x=fx.x,y=fx.y;if(!Number.isFinite(x)||!Number.isFinite(y))return;c.save();c.globalAlpha=Math.max(0,1-p);
 if(fx.kind==='loss'||fx.kind==='alarm'||fx.kind==='attack'){
  if(p>.43){c.restore();return;}
  circle(c,x,y,.2+p*1.7,null,'#ff7b5c',.09);if(!low)circle(c,x,y,.7+p*.6,'#ffd7a52c','#ffbe7b',.04);}
 else if(fx.kind==='ping'||fx.kind==='capture'||fx.kind==='order'||fx.kind==='order-pending'||fx.kind==='bad'){const ink=fx.kind==='bad'?'#ff7b67':fx.kind==='capture'?'#ffe099':fx.kind==='order-pending'?'#c5cdca':'#60ffcc';circle(c,x,y,.20+p*(fx.kind==='ping'?2.9:1.26),null,ink,.069);if(fx.kind==='ping'||fx.kind==='capture')circle(c,x,y,.33+p*1.14,null,ink,.035);}
 else if(fx.kind==='ready'||fx.kind==='built'||fx.kind==='reserve')circle(c,x,y,.17+p*.95,null,fx.kind==='reserve'?'#ffdc94':'#dcfff0',.07);
 c.restore();}

// Ultra uses the original hull UV layout. Do not fetch these sheets at lower settings.
function ultraHull(board,c,name,slot,x,y,size){
 if(board.lite)return false;
 const ultraSheets=board.ultraSheets;
 const cols=name==='neutral'?2:4,rows=name==='neutral'?1:3,N=192;
 let sheet=ultraSheets.get(name);
 if(!sheet){
  const image=new Image();
  sheet={image,ready:false};ultraSheets.set(name,sheet);
  image.decoding='async';
  image.src=new URL('./assets/visual/ultra-'+name+'.png',import.meta.url).href;
  image.decode().then(()=>{if(board.ultraSheets.get(name)===sheet&&!board.lite)sheet.ready=image.naturalWidth===N*cols&&image.naturalHeight===N*rows;},()=>{});
 }
 if(!sheet.ready)return false;
 c.drawImage(sheet.image,(slot%cols)*N,Math.floor(slot/cols)*N,N,N,x,y,size,size);
 return true;
}
function ultraNeutral(board,c,slot,x,y,r){
 const side=r*spriteSpan;
 return ultraHull(board,c,'neutral',slot,x-side/2,y-side/2,side);
}
let shadowStamp;
function castShadow(c,x,y,r,tall){
 if(!shadowStamp){
  shadowStamp=canvas();shadowStamp.width=shadowStamp.height=96;
  const g=shadowStamp.getContext('2d'),shade=g.createRadialGradient(48,48,1,48,48,48);
  shade.addColorStop(0,'#0a1424b8');shade.addColorStop(.58,'#10192570');shade.addColorStop(1,'#0c182200');
  rect(g,0,0,96,96,shade);
 }
 const w=r*(tall?3.14:2.73),h=r*(tall?2.36:1.9);
 c.drawImage(shadowStamp,x-w*.5+r*(tall?.29:.16),y-h*.5+r*(tall?.43:.28),w,h);
}
// One shaded relief surface per explored layout. Fog is drawn AFTER this pass.
function terrainLight(field,previous=null,indices=null){
 const {w,h,prevTerrain:tr,theme}=field,slab=theme===themes.dams;
 const tex=previous||canvas(),res=Math.min(32,Math.max(4,Math.floor(2304/Math.max(w,h))));
 if(!previous){tex.width=w*res;tex.height=h*res;}
 const c=tex.getContext('2d');c.setTransform(res,0,0,res,0,0);
 const at=(x,y)=>x>=0&&y>=0&&x<w&&y<h?tr[x+y*w]:'?';
 for(let i=0,n=indices?indices.length:w*h;i<n;i++){
  const cell=indices?indices[i]:i,x=cell%w,y=Math.floor(cell/w);
  if(previous)c.clearRect(x,y,1,1);
  const tile=at(x,y);if(tile!=='#'&&tile!=='.')continue;
  const seed=hash(x,y,33);
  if(tile==='.'){
   if(slab){
    if(x%3===0){rect(c,x,y,.04,1,'#16282f38');rect(c,x+.04,y,.035,1,'#fff9de5c');}
    if(y%2===0){rect(c,x,y,1,.04,'#16282f38');rect(c,x,y+.04,1,.035,'#fff9de52');}
    if(x%3===0&&y%2===0)circle(c,x+.15,y+.15,.051,'#2639415e');
   }
   for(let j=0;j<4;j++)rect(c,x+hash(x,y,61+j)*.92,y+hash(x,y,74+j)*.92,.055,.034,j%2?'#30242524':'#fffee447');
   if(at(x,y-1)==='#'||at(x-1,y)==='#'){
    const top=at(x,y-1)==='#',g=c.createLinearGradient(x,y,x+(top?0:.46),y+(top?.57:0));
    g.addColorStop(0,'#0a122381');g.addColorStop(1,'#11203500');rect(c,x,y,1,1,g);
   }
   continue;
  }
  const front=at(x,y+1)==='.',rim=at(x,y-1)==='.',right=at(x+1,y)==='.';
  const rise=front?(slab?.27:.22+seed*.13):0;
  if(front){
   rect(c,x,y+1-rise,1,rise,'#11192394');
   rect(c,x,y+1-rise,1,.052,'#fff5cd90');
   rect(c,x,y+.925,1,.075,'#0d172973');
   if(slab)for(const d of [.1,.83]){
    rect(c,x+d,y+.74,.089,.22,'#061b25ad');rect(c,x+d,y+.74,.031,.2,'#adc7c9a8');
   }
  }
  if(rim)rect(c,x,y,1,.075,'#fff6d295');
  if(right)rect(c,x+.89,y,.11,1-rise,'#07152470');
  if(at(x-1,y)==='.')rect(c,x,y,.07,1-rise,'#fff1c982');
  if(!slab){
   const a=x+.22+seed*.54,b=y+.16+hash(x,y,99)*.35;
   path(c,[[x,y],[a,b],[x,y+1-rise]],'#ffe0b32e');
   path(c,[[a,b],[x+1,y],[x+1,y+1-rise]],'#10142643');
   line(c,x,y,a,b,'#ffefcc45',.035);
  }
 }
 return tex;
}

