import assert from 'node:assert/strict';
import {readFileSync} from 'node:fs';
import {ownedCoverPool,Battlefield} from '../web/game-world.js';
import {displayedStats} from '../web/encyclopedia-present.js';
const own={id:71,owner:1,kind:'shield',x:20.5,y:20.5,hp:260,maxHp:260,build:1,cover:'near',coverPool:40,coverPoolMax:80};
assert.deepEqual(ownedCoverPool(own,1),{value:40,max:80,fraction:.5,active:true});
assert.equal(ownedCoverPool(own,2),null);
assert.equal(ownedCoverPool(own,0),null);
assert.equal(ownedCoverPool({...own,coverPoolMax:undefined},1),null); // Classic/replay
assert.deepEqual(ownedCoverPool({...own,cover:'empty',coverPool:undefined},1),{value:0,max:80,fraction:0,active:false});
assert.equal(ownedCoverPool({...own,kind:'guard',cover:'apart'},1).active,false);
const doc=JSON.parse(readFileSync(process.argv[2]||'design/balance-canonical.json','utf8'));
for(const [id,hp] of [['bastion:guard',160],['bastion:shield',260],['bastion:bastion_pair',null]]){
 const e=doc.entries.find(x=>x.id===id);assert(e);
 const s=e.stats;assert.equal(s.coverPool,80);assert.equal(s.coverRange,2.4);assert.equal(s.coverRecoveryRate,10);assert.equal(s.coverRecoveryPause,5);
 if(hp!=null)assert.equal(s.hp,hp);
 else{assert.equal(s.cost,210);assert.equal(s.pop,3);assert.equal(s.time,28);}
 const shown=displayedStats(e,doc.stats);
 for(const k of ['coverPool','coverRange','coverRecoveryRate','coverRecoveryPause'])assert(shown.some(x=>x.key===k));
}
const paints=[],loads=[];
const grad=()=>({addColorStop(){}});
class Canvas {
 constructor(){this.width=320;this.height=240;const c=this;
  this.ctx=new Proxy({canvas:c,fillStyle:'',createLinearGradient:grad,createRadialGradient:grad,createImageData(w,h){return {width:w,height:h,data:new Uint8ClampedArray(w*h*4)}},getImageData(x,y,w,h){return this.createImageData(w,h)},putImageData(){},fillRect(x,y,w,h){paints.push({fill:this.fillStyle,w,h})}}, {get:(a,k)=>k in a?a[k]:()=>{}});
 }
 getContext(){return this.ctx;}
}
class ImageMock{
 decode(){return Promise.resolve();}
 set src(v){this.url=v;this.naturalWidth=this.naturalHeight=256;loads.push(this);}
}
globalThis.Image=globalThis.HTMLImageElement=ImageMock;
globalThis.document={createElement(){return new Canvas();}};
const N=154,at=q=>({w:N,h:N,terrain:'.'.repeat(N*N),fog:'2'.repeat(N*N),tick:10,entities:[q],deposits:[],stations:[]});
const rules={kinds:{shield:{radius:.37,hp:260,shield:0}},rosters:{bastion:{shield:{radius:.37,hp:260,shield:0}}},sites:{}};
const b=new Battlefield(new Canvas(),new Canvas(),()=>'#f5dce4',()=>'bastion');
const o={now:1000,camera:{x:20.5,y:20.5,z:30},W:1100,H:590,dpr:1,selected:new Set([own.id]),rules,you:1,effects:[],relation:()=>0,quality:'normal'};
b.set(at(own),'dams',[],1000);
for(let i=0;i<3;i++){for(const im of loads.splice(0))im.onload?.();b.draw(o);}
const draw=q=>{
 b.set(q,'dams',[],o.now+=100);
 paints.length=0;b.draw(o);return paints.slice();
};
const active=draw(at(own));
const amber=active.find(r=>r.fill==='#f4bb70');const bg=active.find(r=>r.fill==='#332b24');assert(amber&&bg&&Math.abs(amber.w/bg.w-.5)<1e-9,'actual separate amber reserve bar half filled');
const inactive=draw(at({...own,cover:'apart'}));assert(inactive.some(r=>r.fill==='#8f8170'),'inactive cover gets muted bar');
const zero=draw(at({...own,cover:'empty',coverPool:undefined}));assert(zero.some(r=>r.fill==='#332b24')&&!zero.some(r=>['#f4bb70','#8f8170'].includes(r.fill)),'empty separate reserve');
const hostile=draw(at({...own,owner:2}));assert(!hostile.some(r=>['#332b24','#f4bb70','#8f8170'].includes(r.fill)),'no enemy reserve painted even if a field is present');
console.log('PASS actual Canvas battle renderer: separate half/empty/inactive bar, owner-only; canonical Atlas visible four reserve stats and pair HP/cost/time/pop. Mock renderer, not physical browser.');
