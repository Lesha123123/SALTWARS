import assert from 'node:assert/strict';
import {createLocalMetrics} from '../web/local-metrics.js';
class Store{constructor(){this.data=new Map();this.writes=0;}get length(){return this.data.size;}key(i){return [...this.data.keys()][i]??null;}getItem(k){return this.data.get(k)??null;}setItem(k,v){this.writes++;this.data.set(k,String(v));}removeItem(k){this.data.delete(k);}}
let seq=0;const crypto={getRandomValues(a){a.fill(++seq);return a;}};
const storage=new Store,session=new Store;
let scheduled=new Map(),ticket=0,hidden=false;
const make=()=>createLocalMetrics({storage,session,crypto,nav:{},hidden:()=>hidden,schedule:f=>{scheduled.set(++ticket,f);return ticket;},cancel:i=>scheduled.delete(i)});
const snap=(round=1,tick=0)=>({phase:'game',round,you:1,code:'SECRET_ROOM',config:{map:'dams',mode:'teams',objective:'control'},game:{tick,entities:[],scores:[],over:false}});
const draw=(m,s)=>m.frame(s,s.game,'normal',false,{width:1200,height:800},20,4,10,1);
const runTimer=()=>{const f=[...scheduled.values()];scheduled.clear();f.forEach(fn=>fn());};
let m=make();assert(m.enable());m.setPurpose('real');
let s=snap(1,0);m.snapshot(s,'{}');draw(m,s);
s.game.tick=40;draw(m,s);runTimer(); // timed flush snapshots open window without splitting it
s.game.tick=80;draw(m,s);runTimer();
s.game.tick=135;draw(m,s);s.game.tick=150;draw(m,s);
m.pagehide();let first=JSON.parse(m.exportJSON()).matches[0];
assert.equal(first.windows.length,2);
assert.deepEqual(first.windows.map(w=>[w.tickStart,w.tickEnd,w.segment]),[[0,135,1],[150,150,1]]);
assert.equal(first.coverage.firstObservedTick,0);assert.equal(first.coverage.lastObservedTick,150);
assert.equal(first.coverage.discardedWindows,0);assert.equal(first.coverage.segments,1);
m=make();s.game.tick=180;m.snapshot(s,'{}');draw(m,s);
s.game.tick=225;draw(m,s);m.flush();
let r=JSON.parse(m.exportJSON()).matches[0];
assert.equal(r.id,first.id);assert.equal(r.matchSource,'real');assert.equal(r.coverage.segments,2);assert.equal(r.windows.at(-1).segment,2);
assert.equal(r.windows.at(-1).tickStart,180);assert.equal(JSON.parse(m.exportJSON()).matches.length,1);
for(let n=3;n<106;n++){s.game.tick=n*150;draw(m,s);}
m.pagehide();let data=JSON.parse(m.exportJSON());r=data.matches[0];
assert.equal(r.windows.length,80);assert(r.coverage.discardedWindows>0&&r.coverage.discardedFrames>0);
assert.equal(r.coverage.discardedTickStart,0);assert(r.coverage.discardedTickEnd<r.windows[0].tickStart);
assert.equal(r.coverage.lastObservedTick,s.game.tick);
for(const part of ['SECRET_ROOM','SECRET_TOKEN','192.0.2.1'])assert(!JSON.stringify(data).includes(part));
assert(!data.matches[0].finished);assert.equal(data.retention.maxWindowsPerMatch,80);
// Fresh live round is not same F5.
m=make();let other=snap(2,35);draw(m,other);m.flush();data=JSON.parse(m.exportJSON());assert.equal(data.matches.length,2);assert.notEqual(data.matches[1].id,data.matches[0].id);assert(data.matches[1].coverage.startedLate);
other.phase='over';other.game.over=true;other.game.tick=100;m.snapshot(other,'{}');m.flush();data=JSON.parse(m.exportJSON());assert(data.matches[1].finished);assert.equal(data.matches[1].coverage.lastObservedTick,100);
m.disable();assert.equal(m.exportJSON(),null);assert.equal(session.getItem('sw-local-perf-resume-v1'),null);
console.log('PASS local metrics continuity: actual tick bounds, timed flush no extra fragments, F5 same-tab record, segments, truncation aggregate, late starts, finished match and revocation');

// Read a real-sized old schema record without inventing absent timing.
const legacyStore=new Store(),legacySession=new Store(),legacyID='a'.repeat(32);
legacyStore.setItem('sw-local-perf-consent-v1',legacyID);
const legacyRecord={...first};delete legacyRecord.coverage;
legacyRecord.windows=legacyRecord.windows.map(({tickStart,tickEnd,segment,...w})=>w);
legacyStore.setItem('sw-local-perf-data-v1:'+legacyID,JSON.stringify({schema:1,installation:legacyID,matches:[legacyRecord]}));
const legacy=createLocalMetrics({storage:legacyStore,session:legacySession,crypto,nav:{}});
assert(legacy.enabled());const old=JSON.parse(legacy.exportJSON());
assert(old.retention.legacyHistoryUnknown);assert(!old.matches[0].coverage&&!Object.hasOwn(old.matches[0].windows[0],'tickStart'));
console.log('PASS legacy local JSON accepted without fictitious tick bounds or loss count.');
