import assert from 'node:assert/strict';
import {Battlefield} from '../web/game-world.js';

// Actual Battlefield.draw, recording the ground-space stroke commands; sprite,
// terrain and battle-effects are unrelated to this pass. Not a browser screenshot.
const inks=new Set(['#ffd18cc2','#83dff5c2','#d4b8ffca']);
const rules={kinds:{node:{radius:.77}},sites:{forge:{node:{supportRadius:4}},prism:{node:{supportRadius:4}},drift:{node:{supportRadius:3}},bastion:{node:{}}}};
function frame({f='forge',selected=false,unit={},ghost,mode='node',quality='light',now=1000,hidden=false,old=false,zoom=30,known=f}={}){
 const strokes=[],events=[];let path;
 const c=new Proxy({beginPath(){path=null},arc(...v){path=v},stroke(){if(path&&inks.has(this.strokeStyle)){events.push('field');strokes.push({path:[...path],width:this.lineWidth})}},strokeRect(){events.push('grid-cell')}},
  {get:(o,k)=>k in o?o[k]:(()=>{})});
 const e={id:1,owner:1,x:12.5,y:11.5,hp:245,maxHp:340,build:1,kind:'node',...unit};
 const m={e,ax:e.x,ay:e.y,duration:0,epoch:1,rendered:0,rx:0,ry:0};
 const board={ctx:c,w:32,h:32,landKey:'ring',prevFog:(hidden?'1':'2').repeat(32*32),displayed:new Map([[1,m]]),
  rotations:new Map(),actors:[],relays:[],routes:[[],[],[],[],[]],renderEpoch:1,rules,
  drawGround(){},drawBuilding(){events.push('building')},color(){return '#ccd2aa'},faction:(id)=>id===1?f:known,combat:{prepare(){},support(){}}};
 const hover=ghost?{point:{x:ghost[0],y:ghost[1]},cells:[{x:9,y:9,blocked:true}]}:null;
 Battlefield.prototype.draw.call(board,{now,camera:{x:12,y:12,z:zoom},W:900,H:540,dpr:1.2,selected:new Set(selected?[1]:[]),
  hover,mode:ghost?{kind:mode}:null,rules:old?{}:rules,you:1,quality,effects:[],relation:()=>0});
 return {strokes,events};
}
for(const quality of ['minimal','light','normal','ultra'])for(const [f,r] of [['forge',4],['prism',4],['drift',3]]){
 for(const [x,y] of [[10.5,8.5],[14.5,11.5]]){
  const at=frame({f,quality,ghost:[x,y]});
  assert.deepEqual(at.strokes,[{path:[x,y,r,0,Math.PI*2],width:1.35/30}]);
  assert(at.events.indexOf('field')<at.events.indexOf('building'));
  assert(at.events.includes('grid-cell'));
 }
 const shown=frame({f,quality,selected:true});assert.deepEqual(shown.strokes[0].path,[12.5,11.5,r,0,Math.PI*2]);
 assert.deepEqual(frame({f,quality,selected:true,now:7999}).strokes,shown.strokes);
 assert.equal(frame({f,quality}).strokes.length,0);
 assert.equal(frame({f,quality,selected:true,unit:{build:.999}}).strokes.length,0);
 assert.equal(frame({f,quality,selected:true,unit:{hp:0}}).strokes.length,0);
}
for(const options of [
 {f:'drift',selected:true,unit:{moving:true}}, {f:'bastion',selected:true},{f:'bastion',ghost:[4,4]},
 {selected:true,unit:{kind:'tower'}},{ghost:[4,4],mode:'tower'},
 {selected:true,unit:{owner:2},hidden:true}, {selected:true,unit:{owner:2},known:null},
 {selected:true,old:true},{ghost:[12,12],old:true},
])assert.equal(frame(options).strokes.length,0);
const visibleEnemy=frame({selected:true,known:'drift',unit:{owner:2}});assert.equal(visibleEnemy.strokes[0].path[2],3);
const zoomed=frame({selected:true,zoom:47});assert.equal(zoomed.strokes[0].path[2],4);assert.equal(zoomed.strokes[0].width,1.35/47);
console.log('PASS production Canvas dispatch: 3 fields; preview moves; ready selection only; moving/missing/fog excluded; all four presets, world radius, time invariant, beneath ghost and grid.');
