import {gunKind,towerHeading,towerMuzzles,heavyMuzzles} from './articulated-visual.js';
// Distances in this module are nominal pixels at 59 px/cell.
// The authoritative simulation has already resolved the attack.
const weaponIndex={
 forge:{scout:0,bulwark:1,guard:2,heavy:3,suppressor:4},
 drift:{scout:0,interceptor:1,guard:2,heavy:3,rocket:4},
 prism:{scout:0,pulse:1,guard:2,heavy:3,star:4},
 bastion:{scout:0,borer:1,guard:2,heavy:3}
};
const tint={forge:'#ffae55',drift:'#5adaff',prism:'#c493ff',bastion:'#b9e451'};
export function shotTime(k){
 return k==='rocket'||k==='suppressor'?1030:k==='scout'||k==='bulwark'||k==='interceptor'||k==='borer'?455:700;
}
const supportKinds=new Set(['support-repair','support-shield','support-haste','support-shield-self','support-heal-self']);
export const isSupportEffect=kind=>supportKinds.has(kind);
export const supportLifetime=400;
export function makeCombat(c){
const pi=Math.PI,clamp=x=>Math.min(1,Math.max(0,x)),cyan='#008fd0',vio='#a138ee',lime='#7bb519';
const glowCache=new Map();
let cheap=false;
function glow(x,y,r,col){
 if(cheap){dot(x,y,r*.44,col);dot(x,y,r*.22,'#fff9ce');return}
 let img=glowCache.get(col);
 if(!img){
  img=document.createElement('canvas');img.width=img.height=48;
  const g=img.getContext('2d'),a=g.createRadialGradient(24,24,0,24,24,24);
  a.addColorStop(0,'#fffada');a.addColorStop(.24,col);a.addColorStop(1,col+'00');
  g.fillStyle=a;g.fillRect(0,0,48,48);glowCache.set(col,img)
 }
 c.drawImage(img,x-r,y-r,2*r,2*r)
}
function rect(x,y,w,h,t){c.fillStyle=t;c.fillRect(x,y,w,h)}
function line(x,y,X,Y,w,t){c.beginPath();c.moveTo(x,y);c.lineTo(X,Y);c.strokeStyle=t;c.lineWidth=w;c.stroke()}
function dot(x,y,r,t){c.fillStyle=t;c.beginPath();c.arc(x,y,r,0,2*pi);c.fill()}
function hit(x,y,t,col='#ff842b',m=1){
 if(t<0||t>.34)return;let u=t/.34;c.save();c.globalAlpha=1-u
 if(u<.55)glow(x,y,(16+15*u)*m,col)
 for(let j=0;j<(cheap?3:8);j++){let a=2.4*j+.6,d=(10+j%4*6)*m*Math.sqrt(u),dx=Math.cos(a),dy=Math.sin(a);line(x+d*dx,y+d*dy+8*u*u,x+(d+5)*dx,y+(d+5)*dy+8*u*u,1.5,j%2?'#fffad1':col)}
 c.restore()
}
function cloud(x,y,u,r){if(cheap||u<0||u>=1)return;c.save();c.globalAlpha=.48*(1-u);for(let j=0;j<4;j++)dot(x+Math.sin(j*4)*r*.65,y-u*12+Math.cos(j*4)*r*.48,r*(.39+u*.58),j%2?'#655b50':'#a3998b');c.restore()}
function arc(x,y,X,Y,t,col){for(let j=0;j<2;j++){let a=x,b=y;for(let k=1;k<=7;k++){let p=k/7,h=x+(X-x)*p,v=y+(Y-y)*p+(k===7?0:Math.sin(k*17+Math.floor(t*45)*3)*5);line(a,b,h,v,j?1.6:4,j?'#fffdeb':col);a=h;b=v}}}
function ring(x,y,r,col,w=2,alpha=1,n=0,angle=0){c.save();c.globalAlpha=clamp(alpha);c.beginPath();if(n)for(let k=0;k<=n;k++){let a=angle+k*2*pi/n;c.lineTo(x+r*Math.cos(a),y+r*Math.sin(a))}else c.arc(x,y,r,0,pi*2);c.strokeStyle=col;c.lineWidth=w;c.stroke();c.restore()}
function flare(x,y,t,col,s=26,n=0){if(t<0||t>.4)return;let u=t/.4;ring(x,y,s*Math.sqrt(u),col,3-u*2,1-u,n,t);hit(x,y,t,col,.76)}
function diamond(x,y,r,col,angle=0){c.save();c.translate(x,y);c.rotate(angle);c.beginPath();c.moveTo(-r,0);c.lineTo(0,-r*.62);c.lineTo(r,0);c.lineTo(0,r*.62);c.closePath();c.fillStyle=col;c.fill();c.strokeStyle='#fff9ff';c.lineWidth=1;c.stroke();line(-r*.55,0,r*.58,0,1.7,'white');c.restore()}
function beam(x,y,b,d,w,col){line(x,y,b,d,w+3,col+'55');line(x,y,b,d,w,col);line(x,y,b,d,w*.38,'#fff')}

// Frozen impact coordinates: a wave of short spines grows out of one seam
// rather than tracking a moving victim like an acid glob.
function ridgeWave(x,y,dx,dy,t,light){
 const d=Math.hypot(dx,dy);if(d<.02)return;
 const start=Math.min(.32,d*.25),length=d-start,ux=dx/d,uy=dy/d;
 const head=clamp(t/.58),reach=start+length*head;
 const teeth=Math.min(light?6:14,Math.max(1,Math.ceil(length/(light?.82:.48))));
 c.save();
 // The seam stays along the exact frozen terrain direction. Spines rise
 // toward screen-up (projected height), not sideways in the ground plane.
 if(t<.78){
  c.globalAlpha=clamp((.78-t)/.18);
  const a=Math.max(start,reach-length*.46),b=Math.max(start,reach-length*.24);
  line(x+ux*a,y+uy*a,x+ux*reach,y+uy*reach,light?.05:.07,'#322b22');
  line(x+ux*b,y+uy*b,x+ux*reach,y+uy*reach,.024,'#b6a66a');
 }
 for(let i=1;i<=teeth;i++){
  const q=i/teeth,age=t-.58*q;
  if(age<0||age>.33)continue;
  const h=Math.min(1,age/.065)*Math.min(1,(.33-age)/.19);
  const a=start+length*q,span=Math.min(.16,length/teeth*.36);
  const px=x+ux*a,py=y+uy*a;
  const rise=(.36+.09*(1-q))*h,lean=(.055+span*h)*h;
  const tipX=px+ux*lean,tipY=py+uy*lean-rise;
  const ax=px-span,ay=py+.045,bx=px+span,by=py+.045;
  c.globalAlpha=Math.min(1,h*2.5);
  c.fillStyle='#574027';c.beginPath();c.moveTo(ax,ay);c.quadraticCurveTo(px-span*.58,py-rise*.6,tipX,tipY);c.quadraticCurveTo(px+span*.30,py-rise*.21,bx,by);c.quadraticCurveTo(px,py+.13,ax,ay);c.closePath();c.fill();
  if(!light){
   c.fillStyle='#987438';c.beginPath();c.moveTo(ax,ay);c.quadraticCurveTo(px-span*.58,py-rise*.6,tipX,tipY);c.quadraticCurveTo(px-span*.07,py-rise*.2,px,py+.018);c.closePath();c.fill();
  }
  c.strokeStyle='#ead398';c.lineWidth=.023;c.beginPath();c.moveTo(px,py+.015);c.quadraticCurveTo(px-span*.07,py-rise*.27,tipX,tipY);c.stroke();
 }
 c.restore()
}
function weapon(f,i,a,D,M,X){
 const m=M;
 if(f==='forge'){
if(i===0&&a<.19){arc(M,0,X,0,a,'#e57418');glow(M,0,9,'#ffb129')}
 if(i===0)hit(X,0,a-.045,'#ffb110',.65)
 if(i===1){if(a<.28){let u=a/.28;c.strokeStyle='#ffefbc';c.lineWidth=3*(1-u);c.beginPath();c.arc(22,0,5+u*Math.max(5,X-18),-.65,.65);c.stroke()}hit(X,0,a-.12,'#ffb14f');cloud(X,6,(a-.12)*2,15)}
 if(i===2||i===3){
 let big=i===3,L=big?.145:.23;
 for(let j=0;j<(big?2:3);j++){
 let b=a-j*(big?.18:.11),p=b/L,h=big?(j?6:-6):0,x=M+(X-M)*p
 if(b<0)continue
 if(b<.065)glow(M+3,h,big?17:10,'#ff8b21')
 if(p<1){line(Math.max(M,x-(big?8:17)),h,x,h,big?5:3,big?'#4b3022':'#bd4a10');line(Math.max(M,x-8),h,x,h,2,'#ffdf67');dot(x,h,big?3:2,'#fffde4')}
 if(big){cloud(M,h,b*2,9);cloud(X,h,(b-L)*1.8,14)}
 hit(X,h,b-L,'#ff8521',big?1.14:.51)
 }}
 if(i===4)for(let j=0;j<3;j++){
 let b=a-j*.155,L=.68,p=b/L,h=(j-1)*13;
 function at(q){return [12+(X-12)*q,h*(1-q)-Math.sin(q*pi)*(19+j*8)]}
 if(b<0)continue
 if(b<.09)glow(12,h,12,'#ff9327')
 for(let k=0;k<(cheap?0:19);k++){let q=k/19,u=(p-q)*2.5;if(u>0&&u<1){let [x,y]=at(q);cloud(x,y+Math.sin(k*7)*1.3,u,5.4)}}
 if(p<1){let [x,y]=at(p);dot(x,6+h*(1-p),3,'#30241c55');c.save();c.translate(x,y);c.rotate(-.27*Math.cos(p*pi));glow(-7,0,8,'#ff8627');rect(-6,-2.5,12,5,'#43362b');rect(-3,-1.5,6,3,'#ffe8ad');dot(6,0,2.5,'#ec561d');c.restore()}
 cloud(X,0,(b-L)*1.8,17);hit(X,0,b-L,'#ff7220',1.22)
 }
 }
if(f==='drift'){

 if(i===0){for(let j of [-1,1]){let p=(a-(j+1)*.045)/.155;if(p>=0&&p<1){let x=m+p*(X-m);glow(x,7*j,8,cyan);beam(x-7,7*j,x+3,7*j,3,cyan)}flare(X,j*7,(p-1)*.155,cyan,12)}}
 if(i===1){for(let j of [-1,1]){let p=a/.26;if(p<1){let x=22+p*(X-22),b=j*19*Math.cos(p*1.52);c.save();c.translate(x,b);c.rotate(-j*p*.95);c.beginPath();c.arc(-12,0,13,-1,1);c.lineWidth=5;c.strokeStyle=cyan;c.stroke();c.lineWidth=2;c.strokeStyle='white';c.stroke();c.restore()}}flare(X,0,a-.26,cyan)}
 if(i===2){for(let j of [-1,1]){let p=a/.35;if(p<1)for(let l=5;l>=0;l--){let q=Math.max(0,p-l*.022),x=17+(X-17)*q,h=j*(12-8*q);dot(x,h,4-l*.6,cyan);if(!l)dot(x,h,2.6,'white')}flare(X,j*5,a-.35,cyan,20)}}
 if(i===3){for(let j of [-1,1]){if(a<.22){let x=29+(X-29)*a/.22;glow(x,j*8,13,cyan);ring(x,j*8,7,'white',2)}flare(X,j*8,a-.22,cyan,29);cloud(X,8*j,(a-.22)*2,9)}}
 if(i===4){for(let j of [-1,0,1]){let b=a-.12*(j+1),p=b/.63;if(p<0)continue
 let at=q=>[7+q*(D-7),j*(12+20*Math.sin(q*pi))]
 if(p<1){for(let l=1;l<20;l++){let q=p-.008*l;if(q>=0){let [x,y]=at(q);dot(x,y,3-l*.1,'#fffefe96')}}let [x,y]=at(p);c.save();c.translate(x,y);c.rotate(j*.3*Math.cos(pi*p));glow(-6,0,8,'#52dfff');rect(-6,-3,11,6,'#144979');rect(-3,-1,8,2,'white');dot(6,0,2,'#83ecff');c.restore()}
 flare(D,13*j,b-.63,cyan,32)}}
 }
if(f==='prism'){

 
 if(i===0){if(a<.23){beam(14,0,X,0,4*(1-a/.27),vio);glow(14,0,10,vio)}flare(X,0,a-.055,vio,14,6)}
 if(i===1){let p=a/.39;if(p<1){let x=m+(X-m)*p;glow(x,0,15,vio);ring(x,0,9,vio,2,1,6,p*3)}else{flare(D,0,a-.39,vio,32,8);ring(D,0,25,vio,2,1.2-a,8,a);ring(D,0,28,'#fff',1,1.2-a,8,a)}}
 if(i===2){let p=a/.46;if(p<1){for(let j=3;j>=0;j--){let x=m+(X-m)*Math.max(0,p-.048*j);diamond(x,0,12-j*2,j?'#ad6ae198':vio)}for(let j of [-1,1])diamond(m+(X-m)*p-4,10*j*Math.sin(p*8),4,vio,p*6)}flare(X,0,a-.46,vio,24,6)}
 if(i===3){let p=clamp(a/.36);if(a<.57){for(let j of [-1,1]){glow(25,j*8,4+p*10,vio);if(a>.32)beam(25,j*8,X,0,5,vio)}glow(X,0,17*p,vio)}flare(X,0,a-.4,vio,38,6)}
 if(i===4){let p=a/.45;if(p<1){let x=19+p*(X-19);diamond(x,0,10,vio,p*6);diamond(x,0,10,vio,p*6+pi/2)}flare(X,0,a-.45,vio,20,5)}
 }
if(f==='bastion'){

 if(i===0){let p=Math.sin(pi*clamp(a/.36));if(p>.7)for(let j of [-1,1])line(X-8,j*10,X+4,0,3,'#627e19');hit(X,0,a-.16,lime,.62)}
 if(i===1){let b=a%.25;hit(X,0,b,'#efa73b',.65);cloud(X,6,b*3,6)}
 if(i===2){let p=a/.54;if(p<1){for(let j=4;j>=0;j--){let q=Math.max(0,p-.04*j),x=m+q*(X-m),h=-26*Math.sin(q*pi);dot(x,5,4-j*.6,'#393c2038');dot(x,h,j?4-j*.58:7,'#577107');dot(x,h-1,j?3-j*.5:5,'#adea19');if(!j)dot(x+1,h-3,1.9,'#ffffbe')}}if(p>=1){for(let j=0;j<8;j++)dot(X+Math.cos(j*2.4)*12,Math.sin(j*2.4)*9,6,'#86b40680');hit(X,0,a-.54,lime,1.22)}}
 if(i===3){let p=Math.sin(pi*clamp((a-.18)/.5));hit(X,0,a-.39,'#ffd772',1.45);cloud(X,6,(a-.38)*2,16)}
 }

}
function prepare(world,effects,now,low){
 let count=0;
 for(const fx of effects){
  if(fx.kind!=='shot')continue;
  const src=world.displayed.get(fx.from),dst=world.displayed.get(fx.target);
  if(!src||fx.hiddenOrigin)continue;
  if(src.rendered!==world.renderEpoch&&dst?.rendered!==world.renderEpoch)continue;
  count++;
  if(!fx.origin){
   const active=src.rendered===world.renderEpoch;
   fx.origin={x:active?src.rx:src.e.x,y:active?src.ry:src.e.y};
   fx.house=world.faction(src.e.owner)||'forge';
   fx.index=weaponIndex[fx.house]?.[src.e.kind]??2;
   fx.ridge=src.e.kind==='tower'&&src.e.mod==='ridge'&&!src.e.morph;
   fx.stinger=src.e.kind==='tower'&&src.e.mod==='stinger'&&!src.e.morph;
   fx.radius=world.visualRadius?.(src.e.kind)||world.rules?.rosters?.[fx.house]?.[src.e.kind]?.radius||world.rules?.sites?.[fx.house]?.[src.e.kind]?.radius||world.rules?.kinds?.[src.e.kind]?.radius||.34;
   const gun=gunKind(fx.house,src.e.kind);
   // New articulated visuals only from an actively rendered shooter.
   // A previously visible position/hiddenOrigin must never derive bearing.
   if(active&&gun&&world.articulatedReady?.()){
    const dx=fx.x-fx.origin.x,dy=fx.y-fx.origin.y,a=Math.atan2(dy,dx);
    fx.articulated=gun;fx.gunAngle=a;
    if(gun==='tower'){
     const frame=world.mountedFrame?.(fx.origin.x,fx.origin.y,fx.radius)||{x:fx.origin.x,y:fx.origin.y-.08*fx.radius,size:2.41*fx.radius};
     fx.muzzles=towerMuzzles(frame,towerHeading(a));
    }else fx.muzzles=heavyMuzzles(fx.origin.x,fx.origin.y,fx.radius,a);
   }
  }
  if(src.fire!==fx&&fx.at>=(src.aimAt??-Infinity)){
   src.aimAt=fx.at;src.aimUntil=fx.at+1250;src.aimId=fx.target;
   src.fire=fx;
   const dx=fx.x-src.e.x,dy=fx.y-src.e.y;
   src.fireAngle=Math.atan2(dy,dx);
   if(fx.articulated&&src.rendered===world.renderEpoch)src.visualGunAngle=fx.gunAngle;
   src.reach=Math.min(fx.radius*.46,Math.max(0,Math.hypot(dx,dy)-fx.radius-.31))
  }
 }
 cheap=low||count>28||world.actors.length>175
}
function pose(m,now){
 const fx=m.fire;
 if(!fx)return 0;
 const t=(now-fx.at)/fx.ms;
 if(t<0||t>=1){m.fire=null;return 0}
 const k=m.e.kind;
 if(k==='bulwark'||k==='borer'||(fx.house==='bastion'&&(k==='scout'||k==='heavy')))
  return m.reach*Math.sin(pi*clamp(t*1.65))**2;
 if(k==='interceptor')return .09*Math.sin(pi*clamp(t*1.5))**2;
 if(fx.house==='forge'||k==='heavy'){
  const p=k==='heavy'&&t>.25?t-.25:t;
  return -.052*Math.sin(pi*clamp(p*4))**2
 }
 return 0
}
function shots(world,effects,now,left,top,right,bottom,minimal){
 let detail=cheap?(minimal?5:12):36;
 for(let n=effects.length-1;n>=0;n--){
  const fx=effects[n];if(fx.kind!=='shot')continue;
  const t=(now-fx.at)/fx.ms;if(t<0||t>=1)continue;
  const src=world.displayed.get(fx.from),dst=world.displayed.get(fx.target);
  const target=dst?.rendered===world.renderEpoch;
  const frozen=fx.ridge||fx.stinger||fx.articulated;
  const tx=target&&!frozen?dst.rx:fx.x,ty=target&&!frozen?dst.ry:fx.y;
  if(!target&&src?.rendered!==world.renderEpoch&&(tx+1<left||ty+1<top||tx-1>right||ty-1>bottom))continue;
  // Never reconstruct a hidden shooter's bearing, even if it becomes visible later.
  if(!src||!fx.origin||fx.hiddenOrigin){
   if(t<.42)dot(tx,ty,.14*(1-t*2),'#fff3b7');continue
  }
  const f=fx.house,i=fx.index,col=tint[f]||tint.forge;
  const x=fx.origin.x,y=fx.origin.y,dx=tx-x,dy=ty-y;
  if(fx.articulated&&fx.muzzles?.length){
   if(src.rendered!==world.renderEpoch){if(t<.42)dot(tx,ty,.13*(1-t*2),'#fff3b7');continue;}
   // Both painted emitters originate at their actual projected muzzle.
   // Impact is the server-confirmed frozen point, not tracked hidden actor.
   const limit=detail--<=0||minimal,age=t*fx.ms/1000;
   for(let j=0;j<fx.muzzles.length;j++){
    const m=fx.muzzles[j],b=age-j*.10,duration=.19;if(b<0)continue;
    const p=clamp(b/duration),ux=tx-m.x,uy=ty-m.y;
    if(b<.075&&!limit){c.save();c.translate(m.x,m.y);c.scale(1/59,1/59);glow(0,0,10*(1-b/.075),'#ffae55');c.restore()}
    if(p<1){
     const q=Math.max(0,p-.15),a=m.x+ux*q,v=m.y+uy*q;
     line(a,v,m.x+ux*p,m.y+uy*p,limit?.04:.07,'#e7a146');
     line(a,v,m.x+ux*p,m.y+uy*p,.028,'#fff3bf');
    }else if(b-duration<.18&&!limit){c.save();c.translate(tx,ty);c.scale(1/59,1/59);hit(0,0,b-duration,'#ff9a30',.65);c.restore();}
   }
   continue;
  }
  if(fx.stinger){
   if(src.rendered!==world.renderEpoch){if(t<.42)dot(tx,ty,.13*(1-t*2),'#fff3b7');continue;}
   // Distinct single needle, not the ridge wave or generic acid glob.
   const p=clamp(t/.50),d=Math.hypot(dx,dy),ux=d?dx/d:0,uy=d?dy/d:0;
   const start=Math.min(d*.32,fx.radius*.45),h=x+ux*start,k=y+uy*start,
    endX=h+(tx-h)*p,endY=k+(ty-k)*p;
   if(t<.5){c.save();c.translate(endX,endY);c.rotate(Math.atan2(dy,dx));c.beginPath();
    c.moveTo(.15,0);c.lineTo(-.22,-.045);c.lineTo(-.13,0);c.lineTo(-.22,.045);c.closePath();c.fillStyle='#e9dba4';c.fill();line(-.17,0,.1,0,.025,'#fff4ce');c.restore()}
   else if(t<.78){const q=(t-.5)/.28;c.save();c.globalAlpha=1-q;line(tx-.1*ux,ty-.1*uy,tx+.12*ux,ty+.12*uy,.055,'#e3d7a0');c.restore()}
   detail--;continue;
  }
  if(fx.ridge){
   // Saturated scenes retain the direction cue without unbounded detail.
   if(detail<=0){const u=Math.min(1,t/.58);if(t<.75)line(x+dx*Math.max(0,u-.15),y+dy*Math.max(0,u-.15),x+dx*u,y+dy*u,.048,'#d7dc88')}
   else ridgeWave(x,y,dx,dy,t,cheap||minimal);detail--;continue}
  const travel=f==='forge'&&i===4?.96:f==='drift'&&i===4?.84:.63;
  if(detail--<=0){
   const p=Math.min(1,t/travel),u=x+p*dx,v=y+p*dy;
   if(p<1){rect(u-.07,v-.07,.14,.14,col);rect(u-.035,v-.035,.07,.07,'#fff6de')}
   else if(t<travel+.14)dot(u,v,.16,col);
   continue
  }
  const D=Math.hypot(dx,dy)*59;
  if(D<4)continue;
  const edge=Math.min(D*.38,59*(world.rules?.rosters?.[dst?world.faction(dst.e.owner):f]?.[dst?.e.kind]?.radius||.5));
  const X=D-edge,M=Math.min(X*.84,fx.radius*72);
  c.save();c.translate(x,y);c.rotate(Math.atan2(dy,dx));c.scale(1/59,1/59);
  weapon(f,i,t*fx.ms/1000,D,M,X);
  c.restore()
 }
}
function support(world,now,selected,minimal,effects=[],you=0){
 const actors=world.actors;
 for(const m of actors){
  const e=m.e,k=e.kind,x=m.rx,y=m.ry;
  if(k==='worker'&&e.action==='build'&&world.faction(e.owner)==='forge'){
   const site=world.displayed.get(e.target);
   if(site?.rendered===world.renderEpoch&&site.e.build<1&&now-site.workAt<380){
    const dx=site.rx-x,dy=site.ry-y,d=Math.hypot(dx,dy);
    if(d>.15&&d<2.1){
     let p=Math.min(.76,.55/d);
     line(x+dx*.22,y+dy*.22,x+dx*p,y+dy*p,.042,'#5b402c');
     dot(x+dx*p,y+dy*p,.075,'#ffb84e');
     if(!cheap){c.save();c.translate(x+dx*p,y+dy*p);c.scale(1/59,1/59);hit(0,0,(now%250)/1000,'#ff9b27',.53);c.restore()}
    }
   }
  }
  if(m.workAt&&now-m.workAt<660&&e.build<1&&e.build>=0){
   const f=world.faction(e.owner),p=now/430;
   if(f==='drift'){line(x,y,x,y-.56,.05,'#285579');dot(x,y-.56,.09,'#93edff');ring(x,y-.56,.1+.26*(p%1),cyan,.04,1-p%1)}
   if(f==='prism'){ring(x,y,.37,vio,.037,.91,6,p);diamond(x,y,.235,vio,p)}
   if(f==='bastion'&&e.build<.45){for(let j=0;j<4;j++)dot(x+(j-2)*.12,y+.065*Math.sin(p*4+j),.125-j*.012,j%2?'#b9da63':'#7ba438')}
  }
  if(k==='observer'||k==='guide'){
   const eye=k==='observer',still=now-(m.stillAt??m.when);
   if(still<(eye?2000:160))continue;
   const p=(still%1600)/1600;
   if(!minimal||selected.has(e.id))ring(x,y,.34+.32*p,eye?vio:cyan,.034,1-p,eye?6:0,p);
   if(selected.has(e.id)&&!eye)ring(x,y,4,'#308aab',.028,.45)
  }
  if((e.cover==='near'||k==='shield')&&now-m.hitAt<280&&m.hitAt>0)ring(x,y,.48,lime,.05,1-(now-m.hitAt)/280,6);
  if(m.shieldHit&&now-m.shieldHit<260)ring(x,y,.50,vio,.05,1-(now-m.shieldHit)/260,8);
 }
 let budget=minimal?8:cheap?18:24;
 // The server provides the actual source and target. Do not recover a
 // missing endpoint from nearby units, a previous frame, or an HP change.
 const visible=m=>m&&m.rendered===world.renderEpoch&&m.e.hp>0&&
  (m.e.owner===you||world.prevFog?.[Math.floor(m.e.y)*world.w+Math.floor(m.e.x)]==='2');
 for(const fx of effects){
  if(!isSupportEffect(fx.kind)||budget<=0)continue;
  const age=now-fx.at;if(!Number.isFinite(age)||age<0||age>=supportLifetime)continue;
  const target=world.displayed.get(fx.target);
  if(!visible(target))continue;
  const single=fx.kind==='support-shield-self'||fx.kind==='support-heal-self';
  const src=single?null:world.displayed.get(fx.from);
  if(single?fx.from>0:(!visible(src)||src.e.owner!==target.e.owner||src.e.moving||src===target))continue;
  budget--;
  const p=age/supportLifetime,x=target.rx,y=target.ry,
   shield=fx.kind.includes('shield'),haste=fx.kind==='support-haste',
   color=shield?'#ccb7ff':haste?'#8aeaff':src&&world.faction(src.e.owner)==='bastion'?'#bcdf79':'#ffd39a';
  c.save();c.globalAlpha=.85*(1-p);
  if(src){
   const dx=x-src.rx,dy=y-src.ry;
   // Light uses a single stroke and target glyph; Ultra adds short
   // traveling motes along the actual connection and a soft result ring.
   line(src.rx,src.ry,x,y,.045,color);
   if(world.ultra&&!cheap){
    line(src.rx,src.ry,x,y,.12,color+'32');
    line(src.rx,src.ry,x,y,.026,'#fff6dc');
    for(let i=0;i<3;i++){const t=clamp(p-i*.14);dot(src.rx+dx*t,src.ry+dy*t,.07-i*.012,color);}
   }
  }
  if(shield){ring(x,y,.37+.22*p,color,.045,1-p,6);if(world.ultra&&!cheap)ring(x,y,.48+.30*p,color,.024,.6*(1-p),6);}
  else if(haste){for(const side of [-1,1])line(x+side*.21,y+.18,x+side*.21,y-.18,.055,color);}
  else {line(x-.15,y,x+.15,y,.055,color);line(x,y-.15,x,y+.15,.055,color);if(world.ultra&&!cheap)ring(x,y,.40+.18*p,color,.025,1-p);}
  c.restore();
 }

}

return {prepare,pose,shots,support}
}
