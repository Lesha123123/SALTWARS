import assert from 'node:assert/strict';
const consentKey='sw-local-perf-consent-v1', dataPrefix='sw-local-perf-data-v1:';
const dataKey=id=>dataPrefix+id;
const read=store=>store.getItem(dataKey(store.getItem(consentKey)));
const orphanKeys=store=>Array.from(store.data.keys()).filter(k=>k.startsWith(dataPrefix));
class Store{
 constructor(){this.data=new Map();this.writes=0;this.beforeWrite=null;this.afterWrite=null;}
 get length(){return this.data.size;}
 key(i){return Array.from(this.data.keys())[i]??null;}
 getItem(k){return this.data.get(k)??null;}
 setItem(k,v){this.beforeWrite?.(k,v);this.writes++;this.data.set(k,String(v));this.afterWrite?.(k,v);}
 removeItem(k){this.data.delete(k);}
}
let nextID=0,probes=0,hidden=false;
const fakeCrypto={getRandomValues(a){a.fill(++nextID);return a;}};
const nav={
 get hardwareConcurrency(){probes++;return 12;},
 get deviceMemory(){probes++;return 4;},
 get userAgentData(){probes++;return {brands:[{brand:'Chromium',version:'SECRET_VERSION'},{brand:'Google Chrome',version:'SECRET_VERSION'}]};},
 get userAgent(){throw Error('must not inspect UA');},
 get gpu(){throw Error('must not inspect GPU');},
 get permissions(){throw Error('must not probe');},
};
globalThis.localStorage=new Store();
globalThis.sessionStorage=new Store();
const controls=Object.fromEntries(['sw-perf','sw-perf-status','sw-local-perf','sw-local-perf-status','sw-local-perf-purpose','sw-local-perf-download'].map(k=>[k,{}]));
globalThis.document={hidden:false,getElementById:k=>controls[k],addEventListener(){}};
const {createLocalMetrics,utf8Bytes,localMetrics}=await import('../web/local-metrics.js');
const {setupMetrics,frameMetric,takeMetric,takeMetrics,observeLocalSnapshot,observeLocalPulse,observeLocalRTT}=await import('../web/metrics.js');
for(const s of ['ascii','Русский 😀','\uD800','\uDC00','€☀','\r\n{"name":"Иван"}'])assert.equal(utf8Bytes(s),Buffer.byteLength(s));
function fixture(storage=new Store(),session=new Store(),override={}){
 let seq=0,scheduled=new Map();
 return {storage,session,scheduled,metrics:createLocalMetrics({storage,session,crypto:fakeCrypto,nav,hidden:()=>hidden,schedule:f=>{scheduled.set(++seq,f);return seq;},cancel:i=>scheduled.delete(i),...override})};
}
const snap=(round=1)=>({phase:'game',round,you:1,code:'SECRET_ROOM',config:{map:'dams',mode:'teams',objective:'control'},players:[{name:'SECRET_NAME',ip:'192.0.2.1',serial:'SECRET_SERIAL'}],game:{tick:0,entities:[{},{}],scores:[],over:false}});
const draw=(m,s,gap=20,quality='normal',lite=false,width=1200,dpr=1)=>m.frame(s,s.game,quality,lite,{width,height:800},gap,5,10,dpr);
const json='{"name":"Человек😀","address":"192.0.2.1","token":"SECRET_TOKEN"}',pulse='{"lease":"SECRET_LEASE","metrics":[]}';
let {storage,session,metrics:m,scheduled}=fixture();
let s=snap();
m.snapshot(s,json);draw(m,s);m.flush();assert(!m.enabled());assert.equal(probes,0);assert.equal(nextID,0);assert.equal(storage.writes,0);assert.equal(read(storage),null);
assert(m.enable());assert.equal(probes,0);const initial=JSON.parse(read(storage)).installation;
m.setPurpose('test');m.snapshot(s,json);assert.equal(probes,3);
for(const g of [16,17,20,110])draw(m,s,g);
draw(m,s,90,'ultra',true,1600,.8); // cross-boundary interval excluded
draw(m,s,25,'ultra',true,1600,.8);draw(m,s,30,'ultra',true,1600,.8);
s.pause={paused:true};m.snapshot(s,json);draw(m,s,300,'ultra',true,1600,.8); // no paused frame
delete s.pause;
hidden=true;m.snapshot(s,json);draw(m,s,200);assert.equal(m.pulse(s,pulse),null);hidden=false;
const ticket=m.pulse(s,pulse);m.rtt(ticket,18);m.rtt(ticket,29);
assert.equal(storage.writes,3,'no synchronous storage writes in frame/network path');assert.equal(scheduled.size,1);
m.flush();
let data=JSON.parse(read(storage)),r=data.matches[0];
assert.equal(data.installation,initial);assert.equal(r.matchSource,'test');assert.equal(r.sourceDeclaration,'local-player');
assert.deepEqual(r.hardware,{logicalCoresBucket:'9–16',deviceMemoryGiBBucket:'>2–4',browserFamily:'chrome'});
assert.deepEqual(r.windows.map(w=>[w.quality,w.edition,w.dprMilli,w.frames,w.frameP50MS,w.frameP95MS,w.frameP99MS,w.stalls]),[
 ['normal','full',1000,4,17,110,110,1],['ultra','lite',800,2,25,30,30,0]
]);
assert.equal(r.windows[0].drawSubmitTotalMS,20);assert.equal(r.windows[0].visibleObjectsMax,2);
assert.deepEqual(r.network,{acceptedSSEJSONUTF8Bytes:2*Buffer.byteLength(json),sseMessages:2,attemptedPulseJSONUTF8Bytes:Buffer.byteLength(pulse),pulseAttempts:1,rttSamples:2,rttMinMS:18,rttMaxMS:29,rttTotalMS:47});
for(const k of ['SECRET_ROOM','SECRET_NAME','SECRET_SERIAL','SECRET_LEASE','SECRET_TOKEN','SECRET_VERSION','192.0.2.1','Человек'])assert(!m.exportJSON().includes(k));
const end={...s,phase:'over',game:{...s.game,over:true}};m.snapshot(end,json);m.flush();
assert.equal(JSON.parse(read(storage)).matches[0].finished,true);
s=snap(2);draw(m,s);m.rtt(ticket,500);m.flush();data=JSON.parse(read(storage));
assert.equal(data.matches[1].matchSource,'unknown');assert.equal(data.matches[1].network.rttSamples,0);assert.equal(data.installation,initial);
const reloaded=fixture(storage,session).metrics;assert(reloaded.enabled());reloaded.setPurpose('real');draw(reloaded,snap(3),20);reloaded.flush();
data=JSON.parse(read(storage));assert.equal(data.installation,initial);assert.equal(data.matches.at(-1).matchSource,'real');
assert.equal(new Set(data.matches.map(x=>x.id)).size,3);
for(let i=4;i<=13;i++){const q=snap(i);for(let n=0;n<88;n++){q.game.tick=n*150;draw(reloaded,q,16);}reloaded.flush();}
data=JSON.parse(read(storage));assert.equal(data.matches.length,6);assert.equal(data.matches.at(-1).windows.length,80);assert(read(storage).length<=240000);
m.disable();assert.equal(read(storage),null);assert.equal(storage.getItem(consentKey),'off');assert.deepEqual(orphanKeys(storage),[]);assert(!m.enabled());reloaded.storageChange(consentKey);assert(!reloaded.enabled());
assert.equal(reloaded.exportJSON(),null);assert(reloaded.enable());assert.notEqual(JSON.parse(read(storage)).installation,initial);
draw(reloaded,snap(4));storage.setItem('sw-perf-disabled','1');reloaded.flush();assert.equal(read(storage),null);assert.equal(storage.getItem(consentKey),'off');assert.deepEqual(orphanKeys(storage),[]);assert(!reloaded.enabled());assert(!reloaded.enable());
storage.setItem('sw-perf-disabled','0');session.setItem('sw-perf-opt-in','0');assert(!fixture(storage,session).metrics.enable());assert.equal(read(storage),null);
let unavailable=fixture({getItem(){throw Error('denied')},setItem(){throw Error('denied')},removeItem(){throw Error('denied')}});
assert(!unavailable.metrics.enable());assert(!unavailable.metrics.enabled());assert.equal(unavailable.metrics.exportJSON(),null);
// Independent reviewer reproduced combined-key TOCTOU. Pause exactly inside
// A.setItem(old data), after its prior read/pre-write check. B revokes consent
// and erases the profile. A then writes stale data. It MUST NOT restore consent.
function race({reenable=false,master=false,exporting=false}={}){
 const {storage,session,metrics:a}=fixture();assert(a.enable());
 const old=storage.getItem(consentKey),b=fixture(storage,session).metrics;
 assert(b.enabled());draw(a,snap(65));a.flush();
 const oldData=storage.getItem(dataKey(old));assert(oldData);
 draw(a,snap(65),37);
 let called=false,deletedByB=false,rotated=null,reloadedInGap=false,reloadedAfterStale=null;
 storage.beforeWrite=(name,value)=>{
  if(name!==dataKey(old)||called)return;
  called=true;storage.beforeWrite=null;
  if(master)storage.setItem('sw-perf-disabled','1');
  b.disable();deletedByB=storage.getItem(dataKey(old))===null;
  assert.equal(storage.getItem(consentKey),'off');
  if(reenable){assert(b.enable());rotated=storage.getItem(consentKey);assert.notEqual(rotated,old);}
  // At this point A has not written yet. Even an old data key cannot
  // re-enable a fresh tab without authoritative consent.
  reloadedInGap=fixture(storage,session).metrics.enabled();
  storage.afterWrite=name=>{
   if(name!==dataKey(old))return;storage.afterWrite=null;
   // Resume a fresh tab during the exact post-write / pre-check gap,
   // when the revoked data key really exists again. It cannot authorize old.
   assert(storage.getItem(dataKey(old)));
   const fresh=fixture(storage,session).metrics;
   reloadedAfterStale=fresh.enabled()?JSON.parse(fresh.exportJSON()).installation:false;
  };
 };
 if(exporting)assert.equal(a.exportJSON(),null);else a.flush();
 assert(called&&deletedByB);assert.equal(storage.getItem(dataKey(old)),null);
 assert(!a.enabled());assert.equal(a.exportJSON(),null);
 const reload=fixture(storage,session).metrics;
 if(reenable){assert.equal(reloadedAfterStale,rotated);assert(reloadedInGap&&reload.enabled());assert.equal(storage.getItem(consentKey),rotated);assert.notEqual(JSON.parse(read(storage)).installation,old);assert.equal(JSON.parse(read(storage)).matches.length,0);assert.deepEqual(orphanKeys(storage),[dataKey(rotated)]);}
 else{assert.equal(reloadedAfterStale,false);assert(!reloadedInGap&&!reload.enabled());assert.equal(storage.getItem(consentKey),'off');assert.deepEqual(orphanKeys(storage),[]);}
 // Simulate process termination just after a stale write, before its
 // post-write deletion. Constructor/other-tab storage event scavenges only
 // the old generation, never restoring it or deleting the new generation.
 storage.setItem(dataKey(old),oldData);
 const clean=fixture(storage,session).metrics;
 assert.equal(clean.enabled(),reenable);assert.equal(storage.getItem(dataKey(old)),null);
 if(master){storage.setItem('sw-perf-disabled','0');assert(!fixture(storage,session).metrics.enabled(),'master re-enable cannot revive old local consent');}
}
race();race({reenable:true});race({master:true});race({exporting:true});
// Also revoke after the actual A.setItem, before A's post-write validation.
{
 const {storage,session,metrics:a}=fixture();assert(a.enable());
 const id=storage.getItem(consentKey),b=fixture(storage,session).metrics;
 draw(a,snap(80));
 storage.afterWrite=name=>{if(name===dataKey(id)){storage.afterWrite=null;b.disable();}};
 a.flush();assert(!a.enabled());assert.equal(a.exportJSON(),null);
 assert.equal(storage.getItem(consentKey),'off');assert.deepEqual(orphanKeys(storage),[]);
 assert(!fixture(storage,session).metrics.enabled());
}

// Delivery of the revocation storage event may be delayed until after B has
// explicitly enabled a fresh generation. A must stop, not revoke B's ID.
{
 const {storage,session,metrics:a}=fixture();assert(a.enable());
 const old=storage.getItem(consentKey),b=fixture(storage,session).metrics;
 draw(a,snap(90));b.disable();assert(b.enable());
 const fresh=storage.getItem(consentKey);assert.notEqual(fresh,old);draw(b,snap(92));b.flush();
 a.storageChange(consentKey);a.storageChange(dataKey(old));a.flush();
 assert(!a.enabled());assert.notEqual(storage.getItem(consentKey),old);assert.equal(storage.getItem(consentKey),fresh);
 assert.equal(storage.getItem(dataKey(old)),null);assert.equal(JSON.parse(b.exportJSON()).matches.length,1);
 assert.equal(JSON.parse(b.exportJSON()).installation,fresh);
}
// B can revoke without delivering a storage event: A must decline new probes
// and new samples on the next entry point, not just at its next flush.
{
 const {storage,session,metrics:a}=fixture();assert(a.enable());const b=fixture(storage,session).metrics;
 b.disable();const before=probes;draw(a,snap(91));a.snapshot(snap(91),json);
 assert.equal(probes,before);assert(!a.enabled());assert.equal(a.exportJSON(),null);
 assert.deepEqual(orphanKeys(storage),[]);
}
console.log('PASS cross-tab injected beforeWrite revoke/reset/master/export race, orphan scavenging, no stale consent resurrection.');
// Actual existing metrics.js controls and legacy wire shapes; no new fields
// attached to pulse arrays even after separate explicit local consent.
const oldButton=controls['sw-perf'];setupMetrics(oldButton);
assert(!localMetrics.enabled());assert(localMetrics.canDefault());controls['sw-local-perf'].onclick();assert(!localMetrics.enabled()&&!localMetrics.canDefault());controls['sw-local-perf'].onclick();assert(localMetrics.enabled());
const current=snap(11);controls['sw-local-perf-purpose'].value='test';controls['sw-local-perf-purpose'].onchange();
observeLocalSnapshot(current,json);const receipt=observeLocalPulse(current,pulse);observeLocalRTT(receipt,15);
const render=(from,to)=>{for(let at=from;at<to;at+=20)frameMetric(current,current.game,'normal',false,{width:1200,height:800},20,5,at,1);};
render(0,600);
const batch=takeMetrics(600);assert.equal(batch.length,1);assert.deepEqual(Object.keys(batch[0]).sort(),['round','quality','lite','width','height','dprMilli','run','tick','frames','ms','slow','stalls','worst','draw','maxDraw','objects','rtt'].sort());
render(600,1200);const old=takeMetric(1200);assert(!('run'in old)&&!('dprMilli'in old));assert.equal(Object.keys(old).length,15);
assert(!JSON.stringify({metrics:batch,metric:old}).includes(JSON.parse(localMetrics.exportJSON()).installation));
oldButton.onclick();assert(!localMetrics.enabled());assert.equal(read(localStorage),null);
render(1200,1800);assert.equal(takeMetrics(1800),undefined);
console.log('PASS local explicit consent/no pre-consent probes, exact UTF-8 bytes & quantiles, pause/visibility, classification labels, ID persistence/reset, bounded storage, stale cross-tab opt-out, storage denial, existing batch/legacy shapes unchanged.');
