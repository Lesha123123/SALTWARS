import assert from 'node:assert/strict';
import {readFile} from 'node:fs/promises';
import vm from 'node:vm';

// Exercise the exact browser decoder without starting a browser process;
// only the metrics import is stubbed because no transport is started here.
const net=await readFile(new URL('../web/net.js',import.meta.url),'utf8');
const decoder=net.replace(/^import[^\n]*\n/,'const takeMetric=()=>{},takeMetrics=()=>{},delay=()=>{};\n')+'\nexport {applyDelta, validPause};';
const {applyDelta,validPause}=await import('data:text/javascript;base64,'+Buffer.from(decoder).toString('base64'));
const pause={paused:false,eligible:true,voted:true,votes:2,required:3,rev:4};
const previous={phase:'game',viewRev:0,players:[],host:1,pause,game:{tick:24,w:2,h:2,fog:'2222',terrain:'....',entities:[],events:[],scores:[]}};
const paused={...pause,paused:true,voted:false,votes:0,rev:5};
const after=applyDelta(previous,1,{base:1,seq:2,t:24,pv:paused},false,false,false);
assert.deepEqual(after.game,previous.game);
assert.deepEqual(after.pause,paused);
assert.equal(previous.pause.paused,false);
const resumePartial={...paused,voted:true,votes:2};
const voted=applyDelta(after,2,{base:2,seq:3,t:24,pv:resumePartial},false,false,false);
assert.deepEqual(voted.pause,resumePartial);
const resumed=applyDelta(voted,3,{base:3,seq:4,t:24,pv:{...pause,rev:6,votes:0,voted:false}},false,false,false);
assert.equal(resumed.pause.paused,false);
assert.equal(resumed.game.tick,24);
assert.throws(()=>applyDelta(voted,3,{base:3,seq:4,t:24,pv:pause},false,false,false));
assert.equal(validPause({...pause,eligible:false}),false);
assert.equal(validPause({...pause,required:7}),false);

// Combined private body record and owner-known hostile slime reset are
// independent personalized deltas even when the pause tick does not change.
const cocoon={id:71,kind:'bastion_cocoon',owner:1,x:.5,y:.5,hp:36,maxHp:36,build:1,broodOrderId:19,broodKind:'worker',progress:.24};
const own={...previous,game:{...previous.game,entities:[cocoon],forbiddenBuild:'0,1;'}};
const combined=applyDelta(own,1,{base:1,seq:2,t:24,pv:paused,fb:''},false,false,false);
assert.deepEqual(combined.game.entities,[cocoon]);assert.equal(combined.game.forbiddenBuild,undefined);assert.deepEqual(combined.pause,paused);
assert.equal(own.game.forbiddenBuild,'0,1;');
// The actual app freshness function is isolated with minimal DOM/timer
// stand-ins; network link warnings are separately maintained by onStatus.
const app=await readFile(new URL('../web/app.js',import.meta.url),'utf8');
const begin=app.indexOf('function observeMatchFreshness('),end=app.indexOf("document.addEventListener('visibilitychange'",begin);
assert(begin>=0&&end>begin);
let armed=0,reset=0;
const context={snap:{...after,code:'PAUSEA',you:1,round:1,config:{objective:'elimination'}},gameUI:{},app:{dataset:{phase:'game'}},matchFreshness:{key:'old',tick:23,stale:true},resetMatchFreshness(){reset++;context.matchFreshness=null;},armMatchFreshness(value){armed++;value.stale=false;}};
vm.createContext(context);
vm.runInContext(app.slice(begin,end),context);
vm.runInContext('observeMatchFreshness(true)',context);
assert.equal(reset,1);assert.equal(context.matchFreshness,null);assert.equal(armed,0);
context.snap={...context.snap,pause:resumed.pause};
vm.runInContext('observeMatchFreshness(true)',context);
assert.equal(context.matchFreshness.tick,24);assert.equal(armed,1);
vm.runInContext('observeMatchFreshness(true)',context);
assert.equal(armed,1); // running same-tick packet is still not progress
context.snap={...context.snap,game:{...context.snap.game,tick:25}};
vm.runInContext('observeMatchFreshness(true)',context);
assert.equal(armed,2);
console.log('PASS client pause delta/revision, same-tick freeze/resume, and intentional pause vs missing-tick warning. No browser rendering asserted.');
