// Origin-local diagnostics, with a disclosed first-match default. Nothing from this module is
// attached to the LAN pulse or eligible for the server's outbound report spool.
import {VERSION} from './lore.js';
const consentKey='sw-local-perf-consent-v1', dataPrefix='sw-local-perf-data-v1:', obsoleteKey='sw-local-perf-v1', disabledKey='sw-perf-disabled';
// The automatic generation is deliberately separate from explicit consent.
// An automatic write racing a disable can never overwrite its 'off' marker.
const autoKey='sw-local-perf-default-v1',autoUsedKey='sw-local-perf-default-used-v1',autoBlockedKey='sw-local-perf-default-blocked-v1';
const dataKey=id=>dataPrefix+id;
// A volatile same-tab continuation hint uses only already existing report/consent IDs
// and seat/round numbers. It never stores a room code, token, name or address.
const resumeKey='sw-local-perf-resume-v1';
const maxMatches=6,maxWindows=80,maxStoredChars=240000;
const mapIDs=['ring','delta','reservoir','quarry','dams'], modes=['teams','ffa'], objectives=['control','elimination'];
const qualities=['minimal','light','normal','ultra'], editions=['full','lite'], purposes=['unknown','real','test'];
const idPattern=/^[0-9a-f]{32}$/;
const validID=x=>typeof x==='string'&&idPattern.test(x);
const number=(x,max=Number.MAX_SAFE_INTEGER)=>typeof x==='number'&&Number.isFinite(x)&&x>=0&&x<=max;
const int=(x,max=Number.MAX_SAFE_INTEGER)=>Number.isSafeInteger(x)&&number(x,max);
const hasKeys=(x,keys)=>!!x&&typeof x==='object'&&Object.keys(x).length===keys.length&&keys.every(k=>Object.hasOwn(x,k));
const round=x=>Math.round(x*10)/10;
const validVersion=x=>typeof x==='string'&&/^\d{1,3}\.\d{1,3}\.\d{1,3}$/.test(x);
const cpuBuckets=['unknown','1–2','3–4','5–8','9–16','17+'];
const ramBuckets=['unknown','≤2','>2–4','>4–8','>8'];
const browserFamilies=['unknown','edge','chrome','chromium','firefox','safari','opera'];
const windowKeys=['quality','edition','width','height','dprMilli','frames','durationMS','fps','frameP50MS','frameP95MS','frameP99MS','maxFrameMS','stalls','drawSubmitTotalMS','drawSubmitMaxMS','visibleObjectsMax'];
const numericWindowKeys=windowKeys.slice(2);
const intervalKeys=['tickStart','tickEnd','segment'];
const coverageKeys=['segments','firstObservedTick','lastObservedTick','startedLate','discardedWindows','discardedFrames','discardedDurationMS','discardedTickStart','discardedTickEnd','hiddenBreaks'];
const networkKeys=['acceptedSSEJSONUTF8Bytes','sseMessages','attemptedPulseJSONUTF8Bytes','pulseAttempts','rttSamples','rttMinMS','rttMaxMS','rttTotalMS'];
const hardwareKeys=['logicalCoresBucket','deviceMemoryGiBBucket','browserFamily'];
const reportKeys=['id','clientVersion','map','mode','objective','matchSource','sourceDeclaration','hardware','windows','network','finished'];
const emptyNetwork=()=>Object.fromEntries(networkKeys.map(k=>[k,0]));
function validWindow(w) {
 const legacy=hasKeys(w,windowKeys),modern=hasKeys(w,[...windowKeys,...intervalKeys])&&int(w.tickStart)&&int(w.tickEnd)&&w.tickEnd>=w.tickStart&&int(w.segment)&&w.segment>=1;
 return (legacy||modern)&&qualities.includes(w.quality)&&editions.includes(w.edition)&&numericWindowKeys.every(k=>number(w[k]))&&
  int(w.width,16384)&&int(w.height,16384)&&int(w.dprMilli,8000)&&int(w.frames,30000)&&int(w.visibleObjectsMax,50000);
}
function validCoverage(c){
 return hasKeys(c,coverageKeys)&&int(c.segments)&&c.segments>=1&&int(c.firstObservedTick)&&int(c.lastObservedTick)&&c.firstObservedTick<=c.lastObservedTick&&
  typeof c.startedLate==='boolean'&&int(c.discardedWindows)&&int(c.discardedFrames)&&number(c.discardedDurationMS)&&int(c.hiddenBreaks)&&
  (c.discardedWindows===0?c.discardedTickStart===null&&c.discardedTickEnd===null:int(c.discardedTickStart)&&int(c.discardedTickEnd)&&c.discardedTickEnd>=c.discardedTickStart&&c.discardedTickEnd<=c.lastObservedTick);
}
function validReport(r) {
 const legacy=hasKeys(r,reportKeys),modern=hasKeys(r,[...reportKeys,'coverage'])&&validCoverage(r.coverage);
 return (legacy||modern)&&validID(r.id)&&validVersion(r.clientVersion)&&mapIDs.includes(r.map)&&modes.includes(r.mode)&&objectives.includes(r.objective)&&
  purposes.includes(r.matchSource)&&r.sourceDeclaration===(r.matchSource==='unknown'?'none':'local-player')&&
  hasKeys(r.hardware,hardwareKeys)&&cpuBuckets.includes(r.hardware.logicalCoresBucket)&&ramBuckets.includes(r.hardware.deviceMemoryGiBBucket)&&browserFamilies.includes(r.hardware.browserFamily)&&
  Array.isArray(r.windows)&&r.windows.length<=maxWindows&&r.windows.every(w=>validWindow(w)&&(legacy?!Object.hasOwn(w,'tickStart'):Object.hasOwn(w,'tickStart')&&w.tickStart>=r.coverage.firstObservedTick&&w.tickEnd<=r.coverage.lastObservedTick&&w.segment<=r.coverage.segments))&&hasKeys(r.network,networkKeys)&&networkKeys.every(k=>number(r.network[k]))&&typeof r.finished==='boolean';
}
function readStore(storage,id) {
 if(!validID(id))return null;
 const raw=storage.getItem(dataKey(id));
 if(!raw||raw.length>maxStoredChars)return null;
 try{
  const x=JSON.parse(raw);
  const legacy=hasKeys(x,['schema','installation','matches']),modern=hasKeys(x,['schema','installation','matches','discardedMatches','legacyHistoryUnknown'])&&int(x.discardedMatches)&&typeof x.legacyHistoryUnknown==='boolean';
  if(!(legacy||modern)||x.schema!==1||x.installation!==id||!Array.isArray(x.matches)||x.matches.length>maxMatches||!x.matches.every(validReport))return null;
  return legacy?{...x,discardedMatches:0,legacyHistoryUnknown:true}:x;
 }catch{return null;}
}
function randomID(crypto) {
 const raw=new Uint8Array(16);
 crypto.getRandomValues(raw);
 return Array.from(raw,b=>b.toString(16).padStart(2,'0')).join('');
}
function coarseHardware(nav) {
 // Existing coarse browser values only. Read no UA string, renderer,
 // network address, storage estimator, device model, permissions or screen profile.
 let logicalCoresBucket='unknown',deviceMemoryGiBBucket='unknown',browserFamily='unknown';
 try{
  const n=nav?.hardwareConcurrency;
  if(Number.isInteger(n)&&n>0)logicalCoresBucket=n<=2?'1–2':n<=4?'3–4':n<=8?'5–8':n<=16?'9–16':'17+';
 }catch{}
 try{
  const n=nav?.deviceMemory;
  if(Number.isFinite(n)&&n>0)deviceMemoryGiBBucket=n<=2?'≤2':n<=4?'>2–4':n<=8?'>4–8':'>8';
 }catch{}
 try{
  const brands=nav?.userAgentData?.brands;
  if(Array.isArray(brands)){
   const names=brands.map(x=>x.brand);
   for(const [brand,family] of [['Microsoft Edge','edge'],['Google Chrome','chrome'],['Opera','opera'],['Firefox','firefox'],['Safari','safari'],['Chromium','chromium']]){
    if(names.includes(brand)){browserFamily=family;break;}
   }
  }
 }catch{}
 return {logicalCoresBucket,deviceMemoryGiBBucket,browserFamily};
}
// Exactly the UTF-8 byte length of a decoded JSON string, without allocating
// a second payload, retaining contents or claiming socket/HTTP/gzip byte totals.
export function utf8Bytes(text) {
 let n=text.length;
 for(let i=0;i<text.length;i++){
  const c=text.charCodeAt(i);
  if(c<128)continue;
  if(c<2048)n++;
  else if(c>=0xd800&&c<=0xdbff&&i+1<text.length&&text.charCodeAt(i+1)>=0xdc00&&text.charCodeAt(i+1)<=0xdfff){n+=2;i++;}
  else n+=2;
 }
 return n;
}
function live(snap) {
 return snap?.phase==='game'&&snap.game&&int(snap.game.tick)&&!snap.game.over&&!snap.disposition&&!snap.skirmish&&
  mapIDs.includes(snap.config?.map)&&modes.includes(snap.config?.mode)&&objectives.includes(snap.config?.objective)&&
  typeof snap.code==='string'&&int(snap.round)&&int(snap.you,8)&&snap.you>0&&!snap.game.scores?.some(s=>s.id===snap.you&&s.out);
}
function capHistory(stored,matches) {
 const byID=new Map(stored.map(x=>[x.id,x]));
 for(const r of matches)byID.set(r.id,r);
 return Array.from(byID.values());
}
// Dependencies are injected for deterministic non-browser privacy tests.
export function createLocalMetrics({storage,session,crypto,nav,hidden=()=>false,schedule=setTimeout,cancel=clearTimeout}={}) {
 let installation=null,owned=[],record=null,match=null,window=null,stamp=null,pendingPurpose='unknown',timer=null,storageFailed=false,defaultArm=null;
 function clearResume(){try{session?.removeItem(resumeKey);}catch{}}
 function readResume(snap,id){
  try{
   const hint=JSON.parse(session.getItem(resumeKey));clearResume();
   if(!hasKeys(hint,['installation','id','round','you'])||hint.installation!==id||!validID(hint.id)||hint.round!==snap.round||hint.you!==snap.you)return null;
   const saved=activeData(id)?.matches.find(r=>r.id===hint.id);
   if(!saved?.coverage||saved.finished||saved.clientVersion!==VERSION||saved.map!==snap.config.map||saved.mode!==snap.config.mode||saved.objective!==snap.config.objective||
      !int(snap.game.tick)||snap.game.tick<saved.coverage.lastObservedTick)return null;
   // Already authorised report data, no identifier creation or hardware probe.
   saved.coverage.segments++;return saved;
  }catch{return null;}
 }
 function rememberResume(){
  if(!record||!match||!installation)return;
  try{session.setItem(resumeKey,JSON.stringify({installation,id:record.id,round:match.round,you:match.you}));}catch{}
 }
 const initialStore=id=>({schema:1,installation:id,matches:[],discardedMatches:0,legacyHistoryUnknown:false});
 const legacyAllowed=()=>storage&&session&&storage.getItem(disabledKey)!=='1'&&session.getItem('sw-perf-opt-in')!=='0';
 // Explicit consent always takes precedence, including malformed/old off
 // values. First-run automatic consent uses a separate generation and cannot
 // write the explicit preference, even if another tab revokes mid-write.
 function authority(){
  if(!legacyAllowed())return null;
  const id=storage.getItem(consentKey);
  if(id!==null)return validID(id)?id:null;
  if(storage.getItem(autoBlockedKey)!==null||storage.getItem(autoUsedKey)!=='1')return null;
  const automatic=storage.getItem(autoKey);
  return validID(automatic)?automatic:null;
 }
 function canDefault(){
  try{return !storageFailed&&!installation&&!!legacyAllowed()&&storage.getItem(consentKey)===null&&
   storage.getItem(autoBlockedKey)===null&&storage.getItem(autoUsedKey)===null&&storage.getItem(autoKey)===null;}
  catch{storageFailed=true;return false;}
 }
 function armDefault(snap){
  // Called only by the visible lobby after displaying the notice. This is
  // in-memory and scoped to the next round of this seat, never a resumed
  // match reached directly or a different room.
  if(!canDefault()||snap?.phase!=='lobby'||snap.disposition||snap.skirmish||
   !objectives.includes(snap.config?.objective)||typeof snap.code!=='string'||
   !int(snap.round)||!int(snap.you,8)||snap.you===0||hidden())return false;
  defaultArm={code:snap.code,round:snap.round+1,you:snap.you};
  return true;
 }
 function beginDefault(snap){
  if(!defaultArm||hidden()||!live(snap))return false;
  const arm=defaultArm;defaultArm=null;
  if(snap.code!==arm.code||snap.round!==arm.round||snap.you!==arm.you||!canDefault())return false;
  let id=null;
  try{
   // Leave a durable one-shot marker *before* attempting activation. A
   // partial failure, missing data or later removal cannot auto-enrol again.
   storage.setItem(autoUsedKey,'1');
   if(!legacyAllowed()||storage.getItem(consentKey)!==null||storage.getItem(autoBlockedKey)!==null||
    storage.getItem(autoUsedKey)!=='1'||storage.getItem(autoKey)!==null)return false;
   id=randomID(crypto);
   storage.setItem(autoKey,id);
   if(authority()!==id){rejectGeneration(id);return false;}
   storage.setItem(dataKey(id),JSON.stringify(initialStore(id)));
   if(authority()!==id||!activeData(id)){rejectGeneration(id);return false;}
   installation=id;owned=[];cleanup();return true;
  }catch{rejectGeneration(id);storageFailed=true;return false;}
 }
 function stop(){
  if(timer!==null){cancel(timer);timer=null;}
  clearResume();installation=null;owned=[];record=match=window=stamp=defaultArm=null;pendingPurpose='unknown';
 }
 function purgeGeneration(id){
  if(validID(id)&&authority()!==id)storage.removeItem(dataKey(id));
 }
 function cleanup(){
  // Delete only this app's revoked generations, including data left by a
  // tab which was killed between its stale write and the post-write check.
  // Never delete data for the currently authoritative generation.
  storage?.removeItem(obsoleteKey); // former unshipped combined format is not consent
  const keys=[];
  for(let i=0;i<storage.length;i++){
   const k=storage.key(i);if(k?.startsWith(dataPrefix)&&validID(k.slice(dataPrefix.length)))keys.push(k);
  }
  for(const k of keys)purgeGeneration(k.slice(dataPrefix.length));
 }
 function disable(){
  const localID=installation;stop();
  try{
   if(!storage)return;
   const previous=storage.getItem(consentKey),automatic=storage.getItem(autoKey);
   // Two independent tombstones: a disabled preference wins over any
   // pending automatic grant. Revoke before erasing generation data.
   try{storage.setItem(autoBlockedKey,'1');}catch{storageFailed=true;}
   try{storage.setItem(consentKey,'off');}catch{
    storageFailed=true;
    // Quota/partial denials can prevent creating either primary tombstone.
    // Replacing an existing one-byte used marker is normally still possible.
    // Keep an independent second fallback: a racing write to either one of
    // these two keys cannot overwrite both revocations. Never erase a
    // successfully written fallback tombstone.
    try{storage.setItem(autoUsedKey,'0');}catch{}
    try{storage.setItem(autoKey,'off');}catch{}
    const durablyBlocked=storage.getItem(autoBlockedKey)!==null||storage.getItem(autoUsedKey)==='0'||storage.getItem(autoKey)==='off';
    if(durablyBlocked){
     storage.removeItem(consentKey);
    }else{
     // If no preference can be written at all, remove authority where a
     // non-first-run marker will remain. Otherwise keep the prior explicit
     // preference as a tombstone with no accessible record.
     if(storage.getItem(autoKey)!==null||storage.getItem(autoUsedKey)!==null){
      // Invalidate the used marker itself, even before the automatic
      // generation has finished writing its key. A subsequent stale write
      // cannot authorize that generation.
      storage.removeItem(autoUsedKey);storage.removeItem(consentKey);
     }
     for(const id of [previous,automatic,localID])if(validID(id))storage.removeItem(dataKey(id));
     return;
    }
   }
   purgeGeneration(previous);purgeGeneration(automatic);purgeGeneration(localID);cleanup();
  }catch{storageFailed=true;}
 }
 function rejectGeneration(id){
  stop();
  try{
   if(!legacyAllowed()){disable();return;}
   purgeGeneration(id);
  }catch{storageFailed=true;}
 }
 function consented(){
  const id=installation;if(!id)return false;
  try{if(authority()===id)return true;}catch{storageFailed=true;}
  rejectGeneration(id);return false;
 }
 function activeData(id){
  if(!id||authority()!==id)return null;
  const data=readStore(storage,id);
  return data&&authority()===id?data:null;
 }
 try{
  if(!storage||!session)storageFailed=true;
  else if(!legacyAllowed())disable();
  else{
   cleanup();
   const id=authority(),stored=activeData(id);
   if(stored){
    // Migrate prior explicit grants to the new durable default fence. A
    // storage failure here must not silently start a collector.
    if(storage.getItem(consentKey)!==null&&storage.getItem(autoBlockedKey)===null)storage.setItem(autoBlockedKey,'1');
    installation=id;
   }
  }
 }catch{stop();storageFailed=true;}
 function enable(){
  if(installation){
   try{if(activeData(installation))return true;}catch{}
   rejectGeneration(installation);
  }
  let id=null;
  try{
   if(!legacyAllowed())return false;
   // Another tab might already have granted a current generation after this
   // view was rendered. An explicit enable adopts it, not erases its history.
   id=authority();
   if(activeData(id)){installation=id;owned=[];defaultArm=null;storageFailed=false;return true;}
   // An explicit choice (including re-enable) permanently suppresses the
   // first-run default; only the explicit generation can authorize it now.
   storage.setItem(autoBlockedKey,'1');defaultArm=null;
   const existing=authority();
   id=existing;
   if(activeData(existing)){installation=existing;owned=[];storageFailed=false;return true;}
   // New consent is tied to a new random generation, including after
   // explicit revocation. A revoked data key cannot serve as consent.
   if(!legacyAllowed()||authority()!==existing)return false;
   id=randomID(crypto);
   storage.setItem(consentKey,id);
   if(authority()!==id){rejectGeneration(id);return false;}
   storage.setItem(dataKey(id),JSON.stringify(initialStore(id)));
   if(authority()!==id){rejectGeneration(id);return false;}
   installation=id;owned=[];storageFailed=false;
   cleanup();return true;
  }catch{rejectGeneration(id);storageFailed=true;return false;}
 }
 function allowedForWrite(id=installation){
  try{
   if(!id)return null;
   const prior=activeData(id);
   if(!prior){rejectGeneration(id);return null;}
   return prior;
  }catch{rejectGeneration(id);storageFailed=true;return null;}
 }
 function addWindow(r,w){
  r.windows.push(w);
  if(r.windows.length>maxWindows){
   const old=r.windows.shift(),c=r.coverage;
   c.discardedWindows++;c.discardedFrames+=old.frames;c.discardedDurationMS=round(c.discardedDurationMS+old.durationMS);
   if(c.discardedTickStart===null)c.discardedTickStart=old.tickStart;
   c.discardedTickEnd=old.tickEnd;
  }
 }
 function windowResult(w){
  if(!w||w.frames<1)return null;
  const ranks=[.50,.95,.99].map(q=>Math.ceil(w.frames*q)),quantiles=[];
  let sum=0;
  for(let i=0;i<w.hist.length&&quantiles.length<3;i++){
   sum+=w.hist[i];while(quantiles.length<3&&sum>=ranks[quantiles.length])quantiles.push(i);
  }
  return {...w.profile,frames:w.frames,durationMS:round(w.ms),fps:Math.round(1000*w.frames/w.ms),
   frameP50MS:quantiles[0],frameP95MS:quantiles[1],frameP99MS:quantiles[2],maxFrameMS:round(w.worst),stalls:w.stalls,
   drawSubmitTotalMS:round(w.draw),drawSubmitMaxMS:round(w.maxDraw),visibleObjectsMax:w.objects,
   tickStart:w.tickStart,tickEnd:w.tickEnd,segment:w.segment};
 }
 function flush(close=true,prepareResume=false){
  if(timer!==null){cancel(timer);timer=null;}
  const id=installation;
  const prior=allowedForWrite(id);if(!prior)return;
  if(close)closeWindow(false);
  try{
   let batch=owned;
   // Timer writes snapshot the in-progress interval without splitting it.
   // A subsequent flush replaces that same record, not a duplicate window.
   const pending=windowResult(window);
   if(!close&&record&&pending){
    const preview={...record,windows:[...record.windows],coverage:{...record.coverage}};
    addWindow(preview,pending);batch=owned.map(r=>r===record?preview:r);
   }
   // Old duplicated tabs cannot overwrite a newer continuation after F5.
   batch=batch.filter(r=>!prior.matches.some(p=>p.id===r.id&&(p.coverage?.segments||0)>(r.coverage?.segments||0)));
   const merged=capHistory(prior.matches,batch),removed=Math.max(0,merged.length-maxMatches);
   const data={schema:1,installation:id,matches:merged.slice(-maxMatches),discardedMatches:prior.discardedMatches+removed,legacyHistoryUnknown:prior.legacyHistoryUnknown};
   let text=JSON.stringify(data);
   while(text.length>maxStoredChars&&data.matches.length>1){data.matches.shift();data.discardedMatches++;text=JSON.stringify(data);}
   if(text.length>maxStoredChars)throw new Error('local metrics bound');
   if(authority()!==id){rejectGeneration(id);return;}
   storage.setItem(dataKey(id),text);
   if(authority()!==id){rejectGeneration(id);return;}
   if(record&&!batch.some(r=>r.id===record.id)){record=match=window=stamp=null;clearResume();}
   owned=record?[record]:[];
   if(prepareResume)rememberResume();
  }catch{rejectGeneration(id);storageFailed=true;}
 }
 function dirty(){if(installation&&timer===null)timer=schedule(()=>flush(false),15000);}
 function closeWindow(queue=true){
  if(!window)return;
  const result=windowResult(window);window=null;
  if(!record||!result)return;
  addWindow(record,result);
  if(queue)dirty();
 }
 function observedTick(tick){if(record&&int(tick))record.coverage.lastObservedTick=Math.max(record.coverage.lastObservedTick,tick);}
 function finish(finished=false,tick){
  if(!record)return;
  observedTick(tick);closeWindow();record.finished=finished;dirty();record=match=stamp=null;clearResume();
 }
 function matching(snap){return !!match&&match.code===snap.code&&match.round===snap.round&&match.you===snap.you;}
 function ensure(snap){
  if(hidden())return null;
  if(!installation&&defaultArm)beginDefault(snap);
  if(!consented())return null;
  if(!live(snap)){
   const same=matching(snap);finish(!!snap?.game?.over&&same,same?snap.game?.tick:undefined);return null;
  }
  if(matching(snap)){observedTick(snap.game.tick);return record;}
  finish();
  try{
   const tick=int(snap.game.tick)?snap.game.tick:0;
   record=readResume(snap,installation)||{id:randomID(crypto),clientVersion:VERSION,map:snap.config.map,mode:snap.config.mode,objective:snap.config.objective,
    matchSource:pendingPurpose,sourceDeclaration:pendingPurpose==='unknown'?'none':'local-player',hardware:coarseHardware(nav),windows:[],network:emptyNetwork(),finished:false,
    coverage:{segments:1,firstObservedTick:tick,lastObservedTick:tick,startedLate:tick>0,discardedWindows:0,discardedFrames:0,discardedDurationMS:0,discardedTickStart:null,discardedTickEnd:null,hiddenBreaks:0}};
   observedTick(tick);
   pendingPurpose='unknown';match={code:snap.code,round:snap.round,you:snap.you};
   owned.push(record);if(owned.length>maxMatches)owned.shift();
   dirty();return record;
  }catch{stop();storageFailed=true;return null;}
 }
 function frame(snap,game,quality,lite,canvas,gap,draw,now,dpr){
  if((!installation&&!defaultArm)||hidden()||snap?.pause?.paused||!game||!live(snap)||!qualities.includes(quality)||
   !int(game.tick)||!int(canvas?.width,16384)||canvas.width<1||!int(canvas.height,16384)||canvas.height<1||
   !number(gap,10000)||gap<.01||!number(draw,60000)||!number(now))return;
  if(!ensure(snap))return;
  const profile={quality,edition:lite?'lite':'full',width:canvas.width,height:canvas.height,dprMilli:Number.isFinite(dpr)&&dpr>0&&dpr<=8?Math.max(1,Math.round(dpr*1000)):0};
  const changed=!!stamp&&Object.keys(profile).some(k=>profile[k]!==stamp[k]);
  const bucket=Math.floor(game.tick/150);
  if(changed||(window&&window.bucket!==bucket)||window?.frames>=30000)closeWindow();
  stamp=profile;
  if(changed)return; // never attribute an interval crossing a preset/size/DPR change
  if(!window)window={profile,bucket,hist:new Uint32Array(10001),frames:0,ms:0,worst:0,stalls:0,draw:0,maxDraw:0,objects:0,tickStart:game.tick,tickEnd:game.tick,segment:record.coverage.segments};
  if(game.tick<window.tickEnd)return;
  const w=window;observedTick(game.tick);w.tickEnd=game.tick;
  w.hist[Math.round(gap)]++;w.frames++;w.ms+=gap;w.worst=Math.max(w.worst,gap);if(gap>=100)w.stalls++;
  w.draw+=draw;w.maxDraw=Math.max(w.maxDraw,draw);w.objects=Math.max(w.objects,Math.min(50000,game.entities?.length||0));
  dirty();
 }
 function snapshot(snap,json){
  if((!installation&&!defaultArm)||hidden())return;
  if(!ensure(snap))return;
  if(snap.pause?.paused){closeWindow();stamp=null;}
  const n=record.network;n.acceptedSSEJSONUTF8Bytes+=utf8Bytes(json);n.sseMessages++;dirty();
 }
 function pulse(snap,json){
  if(hidden()||!consented()||!snap||!live(snap)||!matching(snap)||!record)return null;
  const n=record.network;n.attemptedPulseJSONUTF8Bytes+=utf8Bytes(json);n.pulseAttempts++;dirty();return record;
 }
 function rtt(ticket,ms){
  if(hidden()||!consented()||!ticket||ticket!==record||!number(ms)||ms<0||ms>30000)return;
  const n=record.network,x=round(ms);
  n.rttMinMS=n.rttSamples?Math.min(n.rttMinMS,x):x;n.rttMaxMS=Math.max(n.rttMaxMS,x);n.rttSamples++;n.rttTotalMS=round(n.rttTotalMS+x);dirty();
 }
 return {
  enabled:consented,failed:()=>storageFailed,enable,disable,canDefault,armDefault,
  cancelDefault:()=>{defaultArm=null;pendingPurpose='unknown';},
  purpose:()=>pendingPurpose,setPurpose:p=>{if((consented()||canDefault())&&purposes.includes(p))pendingPurpose=p;},
  frame,snapshot,pulse,rtt,flush,clearResume,pagehide:()=>flush(true,true),hide:()=>{if(consented()){if(record&&hidden()){record.coverage.hiddenBreaks++;dirty();}closeWindow();stamp=null;}},
  storageChange:name=>{
   if(name?.startsWith(dataPrefix)){
    try{purgeGeneration(name.slice(dataPrefix.length));}catch{storageFailed=true;}
    if(name!==dataKey(installation))return;
   }else if(name!==null&&![consentKey,disabledKey,autoKey,autoUsedKey,autoBlockedKey].includes(name))return;
   if(defaultArm&&!canDefault())defaultArm=null;
   if(installation)allowedForWrite();
  },
  exportJSON:()=>{
   if(!installation)return null;flush();if(!installation)return null;
   // All historic/local values validated and current values built solely by fixed schema.
   const id=installation,data=allowedForWrite(id);if(!data)return null;
   const json=JSON.stringify({...data,retention:{maxMatches,maxWindowsPerMatch:maxWindows,maxStoredChars,discardedMatches:data.discardedMatches,legacyHistoryUnknown:data.legacyHistoryUnknown},units:{frameQuantiles:'nearest rank, intervals rounded to 1 ms',drawSubmit:'CPU wall ms around Canvas draw call including minimap; not GPU time',network:'UTF-8 decoded accepted live game snapshot/delta JSON and attempted pulse JSON bodies only; no HTTP/TCP/gzip/headers/heartbeats',cpu:'hardwareConcurrency, coarse browser-reported bucket; actual CPU unknown',memory:'deviceMemory approximate browser bucket; exact RAM and heap/GPU time unknown',browser:'coarse recognized userAgentData brand, if provided',rtt:'successful pulse round-trip min/max/total ms, not clock synchronisation',interval:'tickStart/tickEnd are observed game ticks at 10 Hz, inclusive; durationMS is measured frame wall time, not game seconds. Segment counts page refreshes; older records without coverage have unknown timing. Hidden/missing time and truncated windows are not full match coverage.',scope:'random identifier per origin, local player declaration, bounded local records; no room code or account ID'}},null,2);
   try{if(authority()===id)return json;}catch{}
   rejectGeneration(id);return null;
  }
 };
}
function browserStorage(name){try{return globalThis[name];}catch{return undefined;}}
export const localMetrics=createLocalMetrics({storage:browserStorage('localStorage'),session:browserStorage('sessionStorage'),crypto:globalThis.crypto,nav:globalThis.navigator,hidden:()=>typeof document!=='undefined'&&document.hidden});
if(typeof window!=='undefined'){
 window.addEventListener('storage',e=>localMetrics.storageChange(e.key));
 window.addEventListener('pagehide',()=>localMetrics.pagehide());
}
