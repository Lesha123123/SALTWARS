import {test} from 'node:test';
import assert from 'node:assert/strict';
import fs from 'node:fs';
import vm from 'node:vm';
import {productionRoster} from '../web/game.js';
const source=fs.readFileSync(new URL('../web/game.js',import.meta.url),'utf8');
const css=fs.readFileSync(new URL('../web/game.css',import.meta.url),'utf8');
const def=(name,next)=>source.slice(source.indexOf(' function '+name+'('),source.indexOf(' function '+next+'(',source.indexOf(' function '+name+'(')));
const grow=['worker','scout','heavy','bastion_pair','borer','nurse'];
test('unlocked pair next to the single, keeps existing hotkeys and single price choice',()=>{
 const before=productionRoster(grow),after=productionRoster([...grow,'spider_pair']),i=after.findIndex(o=>o.kind==='scout');
 assert.equal(after[i].key,'W');assert.deepEqual(after[i+1],{kind:'spider_pair',key:'E'});
 assert.deepEqual(after.filter(o=>o.kind!=='spider_pair'),before);
 assert.equal(new Set(after.map(o=>o.key)).size,after.length);assert(!before.some(o=>o.key==='E'));
 assert.deepEqual(productionRoster(['repairer','guard','scout']).map(o=>[o.kind,o.key]),[['scout','Q'],['guard','W'],['repairer','R']]);
});
test('actual production panel and real keyboard handler issue the correct single, pair and Shift-series command',()=>{
 const p={kind:'hq',id:101,build:1,larvae:3,larvaCapacity:3,produces:[...grow]}, unit={kind:'worker',id:102,build:1};
 const rules={production:{bastion:{hq:[]}}},cost={worker:50,scout:60,spider_pair:110};let sel=[p],submitted=[],moves=[];
 const game={canChoose:()=>true,players:new Map([[1,{faction:'bastion'}]]),you:1,rules,trainChoices:()=>p.produces,
  technologyLocks:()=>new Map(),productionRoster,productionKeys:['Q','W','R','T','Y','I'],name:k=>k,safe:String,shortcut:s=>'<kbd>'+s+'</kbd>',
  canProduce:(e,k)=>e.produces?.includes(k),actionLock:()=>null,hullPortrait:(k,f)=>'portrait:'+k,productionRoles:{},icon:x=>x,getSpec:k=>({cost:cost[k]||60,pop:k==='spider_pair'?2:1,seconds:13}),
  money:String,purchaseTime:()=>13,passive:()=>'',purchaseAttrs:()=>'',hasLiveResearch:(t,r)=>!!t&&['available','researching'].includes(r?.state),
  producers:()=>sel.filter(e=>e.produces),locked:()=>'',call:(c)=>submitted.push(c),movers:()=>sel.filter(e=>e.kind==='worker'),buildMenu:false,mode:null,modal:false,
  destroyed:false,canOrder:()=>true,arena:false,pingChoices:[],teamSignals:()=>false,document:{activeElement:null},keys:new Set(),setMode:()=>{},toast:()=>{},workers:()=>sel.filter(e=>e.kind==='worker'),
 };
 const ctx=vm.createContext(game);
 // Include actual dispatch branch in a labelled scope where the outer
 // function's early return can terminate this branch.
 const trainSrc=source.split("  case 'train':{")[1].split("  case 'tech':")[0].trim();
 game.execute=(a,append=false)=>{if(!a.startsWith('train:')){moves.push(a);return;}
  game.arg=a.slice(6);game.op='train';game.append=append;vm.runInContext('(function(){'+trainSrc+')()',ctx);};
 const code=def('productionCard','technologyLocks')+def('productionPanel','syncProductionTabs')+def('keyDown','startFrame');
 vm.runInContext(code,ctx);
 const panel=()=>vm.runInContext('productionPanel(producers(),null,null,"")',ctx),press=(code,shift=false)=>{game.evt={code,key:code,target:{tagName:'CANVAS'},shiftKey:shift,preventDefault(){}};vm.runInContext('keyDown(evt)',ctx);};
 assert(!panel().includes('data-action="train:spider_pair"'));press('KeyE');assert.equal(submitted.length,0);
 p.produces.push('spider_pair');
 for(const kind of ['hq','bastion_larva']){
  p.kind=kind;p.id=kind==='hq'?101:302;
  const html=panel(),order=Array.from(html.matchAll(/data-action="train:([^"]+)"/g),m=>m[1]);assert.equal(order[order.indexOf('scout')+1],'spider_pair');
  assert.match(html,/data-action="train:spider_pair" aria-keyshortcuts="E"/);assert(!html.includes('id="production-research-panel"'));
  press('KeyW');press('KeyE');press('KeyE',true);
  assert.deepEqual(JSON.parse(JSON.stringify(submitted.splice(0))),[{op:'train',ids:[p.id],kind:'scout'},{op:'train',ids:[p.id],kind:'spider_pair'},{op:'train',ids:[p.id],kind:'spider_pair',count:3}]);
 }
 sel=[unit];press('KeyE');assert.equal(moves.at(-1),'mine');assert.equal(submitted.length,0);
});
test('research appears only when meaningful: research-only, both, completion, units-only',()=>{
 const node=()=>({hidden:false,attrs:{},setAttribute(k,v){this.attrs[k]=v},removeAttribute(k){delete this.attrs[k]}});
 const panels={},buttons={units:node(),research:node()},tabs={...node(),contains:()=>false,querySelector:s=>buttons[s.split('-')[1]]};
 const ctx=vm.createContext({fields:{'production-tabs':tabs,actions:{querySelector:s=>panels[s.split('-')[1]]}},properties:{},document:{activeElement:null},productionTab:'research'});
 vm.runInContext(def('syncProductionTabs','woundTier'),ctx);
 const sync=()=>vm.runInContext('syncProductionTabs()',ctx);
 panels.research=node();sync();assert(tabs.hidden);assert(!panels.research.hidden&&buttons.units.hidden);assert.equal(panels.research.attrs.role,'region');
 panels.units=node();sync();assert(!tabs.hidden&&!panels.research.hidden&&panels.units.hidden);
 delete panels.research;sync();assert(tabs.hidden&&buttons.research.hidden&&!panels.units.hidden);assert.equal(ctx.productionTab,'units');
 const has=vm.runInNewContext('('+source.match(/function hasLiveResearch\(tech,research\)\{[^}]+\}/)[0]+')');
 assert(!has({},null));assert(!has({},{state:'complete'}));assert(has({},{state:'available'}));assert(has({},{state:'researching'}));
 const details=vm.runInNewContext('('+source.match(/function hasOrderDetails\(prod\)\{[^}]+\}/)[0]+')',{orderCount:e=>e.orders?.length||0});
 assert(!details([]));assert(!details([{orders:[]}]));assert(details([{orders:[{}]}]));assert(details([{rally:{x:1,y:2}}]));
});
test('right panel reserves two rows while radar keeps its previous height (layout budgets, not a pixel measurement)',()=>{
 assert(css.includes('--producer-h:min(52vh,max(282px,calc(var(--hud-dock-h) + 52px)))'));assert(css.includes('--producer-h:min(51vh,230px)'));
 for(const [w,h] of [[1366,768],[1088,540],[900,430]]){
  const small=h<=520,bottom=small?164:Math.max(184,Math.min(248,.29*h));
  const next=small?Math.min(.51*h,230):Math.min(.52*h,Math.max(282,bottom+52));
  const budget=next-(small?24:30)-(small?41:51)-(small?47:63)-12;
  assert(budget>=(small?2*35+3:2*57+4),w+'x'+h);
  assert(bottom<next&&next<=h*.52);
 }
});
