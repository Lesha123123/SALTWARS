import {test} from 'node:test';
import assert from 'node:assert/strict';
import {readFile} from 'node:fs/promises';
import {worldSelectionTargets,combatSelectionTargets,worldReleaseAllowed,hudEscapeAction,selectKindCards,hudQueuedOrders,buildCells,productionLock} from '../web/game.js';
import {miniBounds} from '../web/game-world.js';

test('ordinary empty selection and Esc preserve the explicit selection, legacy arena unchanged',()=>{
 assert.equal(worldSelectionTargets([]),null);
 assert.deepEqual(worldSelectionTargets([5]),[5]);
 assert.deepEqual(worldSelectionTargets([2,4,7]),[2,4,7]);
 assert.deepEqual(worldSelectionTargets([],true),[]);
 assert.equal(hudEscapeAction({selected:8}),'keep');
 assert.equal(hudEscapeAction({selected:8,mode:{op:'build'}}),'cancel-mode');
 assert.equal(hudEscapeAction({selected:8,touchOrders:true}),'cancel-mode');
 assert.equal(hudEscapeAction({selected:8,buildMenu:true}),'close-build');
 assert.equal(hudEscapeAction({selected:8,mode:{op:'move'},queueOpen:true}),'orders');
 assert.equal(hudEscapeAction({selected:0}),'menu');
 assert.equal(hudEscapeAction({selected:0,defeated:true}),'keep');
 assert.equal(hudEscapeAction({selected:4,arena:true}),'legacy-clear');
});
test('F2 uses actual combat filter, excludes bodies, capacity carrier, workers and unfinished hulls',()=>{
 const actors=[
  {id:1,kind:'guard',owner:1,hp:20,build:1},{id:2,kind:'nurse',owner:1,hp:20,build:1},
  {id:3,kind:'bastion_carrier',owner:1,hp:310,build:1},
  {id:4,kind:'bastion_larva',owner:1,hp:24,build:1},{id:5,kind:'bastion_cocoon',owner:1,hp:36,build:1},
  {id:6,kind:'worker',owner:1,hp:100,build:1},{id:7,kind:'heavy',owner:1,hp:10,build:.1},
  {id:8,kind:'guard',owner:2,hp:10,build:1},{id:9,kind:'shield',owner:1,hp:0,build:1}
 ];
 assert.deepEqual(combatSelectionTargets(actors,1),[1,2]);
 assert.equal(combatSelectionTargets(actors.slice(2),1),null);
 assert.deepEqual(combatSelectionTargets(actors.slice(2),1,true),[]);
});
test('pointer captured by world but released on order/queue/card/minimap never sends world order',()=>{
 const surface=Object.freeze({canvas:true}),hud=Object.freeze({panel:true}),mini=Object.freeze({minimap:true});
 let result=surface,seen;
 const hitTest=(x,y)=>(seen=[x,y],result);
 for(const button of [0,2]){
  const e={type:'pointerup',button,clientX:104,clientY:223};
  result=surface;assert(worldReleaseAllowed(e,surface,hitTest));assert.deepEqual(seen,[104,223]);
  result=hud;assert(!worldReleaseAllowed(e,surface,hitTest));
  result=mini;assert(!worldReleaseAllowed(e,surface,hitTest));
  result=null;assert(!worldReleaseAllowed(e,surface,hitTest));
  result=surface;assert(!worldReleaseAllowed({...e,type:'pointercancel'},surface,hitTest));
 }
});
test('selection card lists all ten types; duplicate units counted; six private parallel production records retained',()=>{
 const units=Array.from({length:10},(_,i)=>({id:i+1,kind:'kind'+i}));
 units.push({id:11,kind:'kind0'});
 const cards=selectKindCards(units,e=>e.id===11?0:-1);
 assert.equal(cards.length,10);assert.equal(cards[0].n,2);assert.equal(cards[0].own.id,11);
 assert.equal(cards[9].e.id,10);
 const orders=Array.from({length:6},(_,i)=>({id:30+i,kind:'worker',progress:i*.11}));
 const owner=Object.freeze({larvae:0,larvaCapacity:6,orders});
 assert.equal(hudQueuedOrders(owner),orders);assert.equal(hudQueuedOrders(owner).at(-1).id,35);
 assert.deepEqual(hudQueuedOrders({queue:['worker','scout'],progress:.6}),[{kind:'worker',progress:.6},{kind:'scout',progress:0}]);
 assert.deepEqual(hudQueuedOrders({}),[]);
});
test('existing build mask and radar contract retained; actual build border still red',()=>{
 const w=100,h=100,x=50.5,y=50.5,terrain=Array(w*h).fill('.');
 terrain[50*w+50]='#';
 const state={w,h,entities:[],fog:'2'.repeat(w*h),terrain:terrain.join('')};
 const cells=buildCells(state,x,y,'yard',{kinds:{yard:{radius:.87}}},[]);
 assert(cells.some(c=>c.x===50&&c.y===50&&c.blocked));
 assert(cells.some(c=>!c.blocked));
 for(const [W,H] of [[214,174],[151,119]]){
  const a=miniBounds(W,H,154,154);
  assert(a.s>0);assert(a.x>=0&&a.y>=0&&a.x+a.w<=W&&a.y+a.h<=H);
  assert.equal(a.w,a.h);
 }
 const spec={cost:60,pop:1};const producer=[{build:1,orders:[]}];
 assert.equal(productionLock('train',spec,true,{ore:60,pop:3,cap:12},producer),null);
 assert(productionLock('train',spec,true,{ore:10,pop:3,cap:12},producer)?.text.includes('соли'));
});
test('source layout contract: stable panel budgets, compact live order strip, no missing narrow detail; not a pixel measurement',async()=>{
 const css=await readFile(new URL('../web/game.css',import.meta.url),'utf8');
 const block=css.slice(css.indexOf('/* Match HUD: a stable lower dock'));
 assert(block.length>3000);
 assert.match(block,/--hud-dock-h:clamp\(184px,29vh,248px\)/);
 assert.match(block,/--hud-dock-h:164px;--hud-radar-w:155px/);
 assert.match(block,/grid-template-columns:var\(--hud-radar-w\) minmax\(0,1fr\) var\(--hud-command-w\)/);
 assert.match(block,/\.game-orders \.factory-line:not\(\[hidden\]\)\{\s*display:block;flex:none;max-height:68px/);
 assert.match(block,/\.game-bottom>\.game-detail\{grid-column:1\/-1;grid-row:1;display:flex\}/);
 const clamp=(a,b,c)=>Math.min(c,Math.max(a,b));
 for(const [W,H] of [[900,430],[1366,768]]){
  const compact=H<=520,side=W>=1200?16:14,gap=compact?4:7;
  const dock=compact?164:clamp(184,H*.29,248),radar=compact?155:clamp(152,.16*W,238),commands=clamp(326,.43*W,594);
  const detail=W-2*side-2*gap-radar-commands;
  assert(detail>=250,'detail budget');assert(dock<=H*.4,'map budget');
 }
 const js=await readFile(new URL('../web/game.js',import.meta.url),'utf8');
 for(const field of ['ore','population','mining-rate','selection','actions','production-tabs','factory-line','queue-drawer','groups']){
  assert(js.includes('data-field="'+field+'"'),field);
 }
 assert.match(js,/if\(!worldReleaseAllowed\(e,surface,/);
 assert.match(js,/case 'Escape':\{/);
 assert.match(js,/case 'F2':e.preventDefault\(\);selectAllUnits\(\)/);
 assert.match(js,/hudQueuedOrders\(b\)/);
});
