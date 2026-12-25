import assert from 'node:assert/strict';
import {readFileSync} from 'node:fs';
const consent='sw-local-perf-consent-v1',auto='sw-local-perf-default-v1',used='sw-local-perf-default-used-v1',blocked='sw-local-perf-default-blocked-v1',prefix='sw-local-perf-data-v1:';
class Store{
 constructor(){this.data=new Map();this.writes=0;this.beforeWrite=null;this.afterWrite=null;}
 get length(){return this.data.size;}
 key(i){return [...this.data.keys()][i]??null;}
 getItem(k){return this.data.get(k)??null;}
 setItem(k,v){this.beforeWrite?.(k,v);this.writes++;this.data.set(k,String(v));this.afterWrite?.(k,v);}
 removeItem(k){this.data.delete(k);}
}
let ids=0,probes=0,hidden=false;
const fakeCrypto={getRandomValues(a){a.fill(++ids);return a;}};
const nav={get hardwareConcurrency(){probes++;return 8;},get deviceMemory(){probes++;return 4;},get userAgentData(){probes++;return {brands:[{brand:'Chromium'}]}}};
globalThis.localStorage=new Store();globalThis.sessionStorage=new Store();
const controls=Object.fromEntries(['sw-perf','sw-perf-status','sw-local-perf','sw-local-perf-notice','sw-local-perf-status','sw-local-perf-purpose','sw-local-perf-download'].map(k=>[k,{}]));
const notice=controls['sw-local-perf-notice'];let frameQueue=[],inside=true,covered=false;
notice.isConnected=true;notice.getBoundingClientRect=()=>({top:inside?100:-5,left:20,right:950,bottom:180,width:930,height:80});notice.contains=v=>v===notice;
globalThis.document={hidden:false,documentElement:{clientWidth:1024,clientHeight:768},elementFromPoint:()=>covered?{}:notice,getElementById:k=>controls[k],addEventListener(){}};
globalThis.requestAnimationFrame=f=>frameQueue.push(f);
const paint=()=>{const q=frameQueue.splice(0);for(const f of q)f(0);};
const {createLocalMetrics,localMetrics}=await import('../web/local-metrics.js');
const {setupMetrics,observeLocalSnapshot,frameMetric,takeMetrics,takeMetric,cancelLocalMetricsDefault}=await import('../web/metrics.js');
const lobby=(override={})=>({phase:'lobby',round:7,you:2,code:'SECRET_ROOM',config:{map:'dams',mode:'teams',objective:'elimination'},...override});
const live=(override={})=>({...lobby(),phase:'game',round:8,game:{tick:1,entities:[{},{}],scores:[],over:false},...override});
const json='{"name":"SECRET_NAME","ip":"192.0.2.1","token":"SECRET_TOKEN"}',pulse='{"lease":"SECRET_LEASE"}';
function fixture(storage=new Store(),session=new Store(),override={}){
 let seq=0,scheduled=new Map();
 return {storage,session,metrics:createLocalMetrics({storage,session,crypto:fakeCrypto,nav,hidden:()=>hidden,schedule:f=>{scheduled.set(++seq,f);return seq;},cancel:i=>scheduled.delete(i),...override})};
}
const draw=(m,s=live())=>m.frame(s,s.game,'normal',false,{width:1200,height:800},20,5,1000,1.25);
const dataKeys=s=>[...s.data.keys()].filter(k=>k.startsWith(prefix));
{
 const {storage,session,metrics:m}=fixture();
 assert(m.canDefault());assert(!m.enabled());m.snapshot(live(),json);draw(m);assert(!m.enabled());
 for(const wrong of [lobby({phase:'game'}),lobby({disposition:'watch'}),lobby({you:0}),lobby({config:{objective:'skirmish'}})])assert(!m.armDefault(wrong));
 hidden=true;assert(!m.armDefault(lobby()));hidden=false;
 assert.equal(storage.writes,0);assert.equal(ids,0);assert.equal(probes,0);
 assert(m.armDefault(lobby()));m.setPurpose('test');m.snapshot(lobby(),json);assert.equal(storage.writes,0);assert.equal(ids,0);assert.equal(probes,0);
 m.snapshot(live(),json);draw(m);const ticket=m.pulse(live(),pulse);m.rtt(ticket,15);m.flush();
 assert(m.enabled());assert.equal(storage.getItem(consent),null);assert.equal(storage.getItem(used),'1');assert.equal(probes,3);
 const old=storage.getItem(auto),data=JSON.parse(m.exportJSON());assert.equal(data.installation,old);
 assert.equal(data.matches[0].clientVersion,'4.1.0');assert.equal(data.matches[0].matchSource,'test');assert.equal(data.matches[0].network.rttSamples,1);
 for(const secret of ['SECRET_ROOM','SECRET_NAME','SECRET_TOKEN','SECRET_LEASE','192.0.2.1'])assert(!m.exportJSON().includes(secret));
 const reloaded=fixture(storage,session).metrics;assert(reloaded.enabled());assert(!reloaded.canDefault());
 m.disable();assert.equal(storage.getItem(consent),'off');assert.equal(storage.getItem(blocked),'1');assert.deepEqual(dataKeys(storage),[]);
 const off=fixture(storage,session).metrics;assert(!off.canDefault());assert(!off.armDefault(lobby()));assert(!off.enabled());assert.equal(off.exportJSON(),null);
 assert(off.enable());assert.notEqual(JSON.parse(off.exportJSON()).installation,old);assert.equal(JSON.parse(off.exportJSON()).matches.length,0);
}
{
 const {storage,session,metrics:m}=fixture(),other=fixture(storage,session).metrics;
 assert(m.armDefault(lobby()));m.snapshot(live(),json);draw(m);m.flush();const old=JSON.parse(m.exportJSON());
 assert(other.enable());assert.deepEqual(JSON.parse(other.exportJSON()).matches,old.matches);
 assert.equal(JSON.parse(other.exportJSON()).installation,old.installation);
}
for(const wrong of [live({code:'OTHER'}),live({round:9}),live({you:3})]){
 const {storage,metrics:m}=fixture();assert(m.armDefault(lobby()));m.snapshot(wrong,json);draw(m,wrong);m.snapshot(live(),json);
 assert(!m.enabled());assert.equal(storage.writes,0);
}
{
 const {storage,metrics:m}=fixture();assert(m.armDefault(lobby()));m.cancelDefault();m.snapshot(live(),json);assert.equal(storage.writes,0);
}
for(const previous of ['off','0','', 'broken', 'a'.repeat(32)]){
 const storage=new Store();storage.setItem(consent,previous);const m=fixture(storage).metrics;
 assert(!m.enabled()&&!m.canDefault()&&!m.armDefault(lobby()));m.snapshot(live(),json);assert.equal(dataKeys(storage).length,0);
}
for(const master of ['sw-perf-disabled','sw-perf-opt-in']){
 const storage=new Store(),session=new Store();(master==='sw-perf-disabled'?storage:session).setItem(master,master==='sw-perf-disabled'?'1':'0');
 const m=fixture(storage,session).metrics;assert(!m.canDefault()&&!m.armDefault(lobby())&&!m.enable());m.snapshot(live(),json);assert.equal(dataKeys(storage).length,0);
 (master==='sw-perf-disabled'?storage:session).removeItem(master);
 assert(!fixture(storage,session).metrics.canDefault(),'master/session opt-out never silently revives local default');
}
for(const fail of [used,auto,'data']){
 const {storage,metrics:m}=fixture();assert(m.armDefault(lobby()));
 const prior=probes;storage.beforeWrite=k=>{if(k===fail||fail==='data'&&k.startsWith(prefix))throw Error('denied');};
 m.snapshot(live(),json);draw(m);assert(!m.enabled()&&m.failed());assert.equal(probes,prior);assert.equal(m.exportJSON(),null);
}
{
 const m=fixture({getItem(){throw Error('denied')},setItem(){throw Error('denied')},removeItem(){throw Error('denied')}}).metrics;
 assert(!m.canDefault()&&!m.armDefault(lobby())&&!m.enabled());m.snapshot(live(),json);assert.equal(m.exportJSON(),null);
}
for(const write of [used,auto,'data']){
 for(const denyMode of ['none','explicit','both-primary',...(write===used?[]:['all-writes'])]){
  const {storage,session,metrics:m}=fixture();assert(m.armDefault(lobby()));const other=fixture(storage,session).metrics;
  let injected=false,prior=probes;
  storage.beforeWrite=k=>{
   if(injected||(k!==write&&!(write==='data'&&k.startsWith(prefix))))return;
   injected=true;storage.beforeWrite=v=>{if(denyMode==='all-writes'||denyMode!=='none'&&v===consent||denyMode==='both-primary'&&v===blocked)throw Error('off write denied')};
   other.disable();storage.beforeWrite=null;
  };
  m.snapshot(live(),json);draw(m);assert(injected);assert.equal(probes,prior);assert(!m.enabled()&&!m.canDefault());assert.equal(m.exportJSON(),null);
  const reloaded=fixture(storage,session).metrics;assert(!reloaded.enabled()&&!reloaded.canDefault());assert(!reloaded.armDefault(lobby()));
  assert.deepEqual(dataKeys(storage),[]);
 }
}
{
 const {storage,session,metrics:m}=fixture();assert(m.armDefault(lobby()));m.snapshot(live(),json);draw(m);m.flush();
 const old=storage.getItem(auto),other=fixture(storage,session).metrics;
 storage.beforeWrite=k=>{if(k===consent)throw Error('off write denied')};
 other.disable();storage.beforeWrite=null;m.storageChange(auto);m.flush();assert(!m.enabled());
 assert.equal(storage.getItem(prefix+old),null);assert(!fixture(storage,session).metrics.canDefault());
}
{
 const {storage,session,metrics:m}=fixture();assert(m.enable());const previous=storage.getItem(consent);
 m.snapshot(live(),json);m.flush();storage.removeItem(blocked); // migration from pre-3.11 explicit grant
 const oldProfile=fixture(storage,session).metrics;assert(oldProfile.enabled());assert.equal(storage.getItem(consent),previous);
 assert.equal(storage.getItem(blocked),'1');assert(!oldProfile.canDefault());
}
// Actual UI path: no notice paint, hidden/clipped/covered notice, then the
// fully rendered notice for the first live round. Controls still support opt-out.
const button=controls['sw-perf'];
setupMetrics(button,lobby());observeLocalSnapshot(live(),json);assert(!localMetrics.enabled());assert.equal(localStorage.writes,0);
document.hidden=true;paint();paint();document.hidden=false;observableNoGrant();
inside=false;setupMetrics(button,lobby());paint();paint();observableNoGrant();inside=true;
covered=true;setupMetrics(button,lobby());paint();paint();observableNoGrant();covered=false;
setupMetrics(button,lobby());paint();cancelLocalMetricsDefault();paint();observableNoGrant();
setupMetrics(button,lobby());paint();paint();assert(!localMetrics.enabled());assert.equal(localStorage.writes,0);
assert(!controls['sw-local-perf-purpose'].disabled);controls['sw-local-perf-purpose'].value='real';controls['sw-local-perf-purpose'].onchange();
observeLocalSnapshot(live(),json);assert(localMetrics.enabled());assert.equal(JSON.parse(localMetrics.exportJSON()).matches[0].matchSource,'real');
function observableNoGrant(){observeLocalSnapshot(live(),json);assert(!localMetrics.enabled());assert.equal(localStorage.writes,0);}
for(let i=0;i<30;i++)frameMetric(live(),live().game,'normal',false,{width:1200,height:800},20,5,i*20,1);
const batch=takeMetrics(600);assert.equal(batch.length,1);assert.deepEqual(Object.keys(batch[0]).sort(),['round','quality','lite','width','height','dprMilli','run','tick','frames','ms','slow','stalls','worst','draw','maxDraw','objects','rtt'].sort());
for(let i=0;i<30;i++)frameMetric(live(),live().game,'normal',false,{width:1200,height:800},20,5,600+i*20,1);
assert.equal(Object.keys(takeMetric(1200)).length,15);
assert(!JSON.stringify(batch).includes(JSON.parse(localMetrics.exportJSON()).installation));
setupMetrics(button,lobby());assert(!controls['sw-local-perf-download'].disabled);
const peer=fixture(localStorage,sessionStorage).metrics;peer.disable();localMetrics.storageChange(consent);
assert(!localMetrics.enabled()&&!localMetrics.canDefault());
assert(controls['sw-local-perf'].textContent.includes('Отключить'));
controls['sw-local-perf'].onclick();assert(!localMetrics.enabled()&&!localMetrics.canDefault(),'stale OFF-labelled button must not re-enable');
assert.equal(localStorage.getItem(consent),'off');assert.equal(localMetrics.exportJSON(),null);
const app=readFileSync(new URL('../web/app.js',import.meta.url),'utf8');
assert(app.indexOf('id="sw-local-perf-notice"')<app.indexOf('<div class="room-layout">'));assert(app.includes("setupMetrics($('sw-perf'),snap)"));
assert(app.includes('Этот подробный отчёт не передаётся по сети; скачать его можно вручную.'));
console.log('PASS default after visible paint and matching live round; no pre-notice hardware/random/storage; old off/migration, cancellation/reload, denied storage and cross-tab races, local-only schema, real UI setup, unchanged wire shape');
