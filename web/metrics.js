import {localMetrics} from './local-metrics.js';
// Aggregate only visible, live frames. A bounded batch travels on the existing LAN pulse.
const maxSegments=8;
let enabled=true, sample=null, completed=[], stamp=null, run=0, rtt=0;
try { enabled=localStorage.getItem('sw-perf-disabled')!=='1' && sessionStorage.getItem('sw-perf-opt-in')!=='0'; } catch {}
function reset(){sample=null;completed=[];stamp=null;}
// The untrusted/optional local collector can never interrupt the legacy LAN pulse.
export function observeLocalSnapshot(snap,json){try{localMetrics.snapshot(snap,json)}catch{}}
export function observeLocalPulse(snap,json){try{return localMetrics.pulse(snap,json)}catch{return null}}
export function observeLocalRTT(ticket,ms){try{localMetrics.rtt(ticket,ms)}catch{}}
export function clearLocalMetricsResume(){try{localMetrics.clearResume()}catch{}}
// The notice must actually have had a paint opportunity in a visible lobby.
// Joining a running match, hidden tabs or a clipped notice cannot arm the
// first-run default. This observer is torn down on each lobby rebuild.
let noticeObserver=null,noticeEpoch=0;
function forgetNotice(){noticeEpoch++;noticeObserver?.disconnect();noticeObserver=null;}
export function cancelLocalMetricsDefault(){forgetNotice();localMetrics.cancelDefault();}
function noticeVisible(el){
 if(document.hidden||!el?.isConnected||!el.getBoundingClientRect||!document.elementFromPoint)return false;
 const r=el.getBoundingClientRect(),width=document.documentElement?.clientWidth,height=document.documentElement?.clientHeight;
 if(!(r.width>0&&r.height>0&&r.left>=0&&r.top>=0&&r.right<=width&&r.bottom<=height))return false;
 const actual=document.elementFromPoint((r.left+r.right)/2,(r.top+r.bottom)/2);
 return !!actual&&el.contains(actual);
}
function discloseDefault(snap){
 forgetNotice();
 const el=document.getElementById('sw-local-perf-notice');
 if(!snap||!el||!localMetrics.canDefault()||!globalThis.requestAnimationFrame)return;
 const epoch=noticeEpoch;
 const clearView=()=>noticeVisible(el)&&(!el.parentElement||noticeVisible(el.parentElement));
 const inspect=()=>{
  requestAnimationFrame(()=>{
   if(epoch!==noticeEpoch||!clearView())return;
   requestAnimationFrame(()=>{
    if(epoch===noticeEpoch&&clearView()&&localMetrics.armDefault(snap))forgetNotice();
   });
  });
 };
 if(typeof IntersectionObserver==='function'){
  noticeObserver=new IntersectionObserver(entries=>{if(entries.some(e=>e.isIntersecting))inspect();},{threshold:[1]});
  noticeObserver.observe(el);
 }
 inspect();
}
export function setupMetrics(button,snap){
 const status=document.getElementById('sw-perf-status');
 const local=document.getElementById('sw-local-perf'), localStatus=document.getElementById('sw-local-perf-status');
 const purpose=document.getElementById('sw-local-perf-purpose'), download=document.getElementById('sw-local-perf-download');
 let displayedOn=false;
 function renderLocal(){
  if(!local||!localStatus||!purpose||!download)return;
  const active=localMetrics.enabled(),automatic=enabled&&localMetrics.canDefault();
  displayedOn=active||automatic;
  localStatus.textContent=localMetrics.failed()?'Хранилище недоступно; локальная запись остановлена.':active?'Локальная запись включена.':automatic?'Запись включена по умолчанию и начнётся в обычном матче после показа уведомления.':'Локальная запись выключена.';
  local.disabled=!enabled;local.textContent=active?'Отключить и удалить замеры':automatic?'Отключить запись':'Включить локальные замеры';
  local.setAttribute?.('aria-pressed',String(displayedOn));
  purpose.disabled=!(active||automatic);download.disabled=!active;purpose.value=localMetrics.purpose();
 }
 function render(){
  status.textContent=enabled?'Сервер игры отправляет разработчику частоту кадров, сетевую задержку, настройки графики и результат матча без имени игрока.':'Отправка данных о производительности отключена.';
  button.textContent=enabled?'Отключить замеры':'Включить замеры';
  renderLocal();
 }
 render();
 button.onclick=()=>{
  enabled=!enabled;reset();
  try {localStorage.setItem('sw-perf-disabled',enabled?'0':'1');sessionStorage.removeItem('sw-perf-opt-in')}catch{}
  if(!enabled){forgetNotice();localMetrics.disable();}
  render();
 };
 if(local&&purpose&&download&&localStatus){
  local.onclick=()=>{if(!enabled)return;forgetNotice();if(displayedOn)localMetrics.disable();else localMetrics.enable();renderLocal();};
  purpose.onchange=()=>localMetrics.setPurpose(purpose.value);
  download.onclick=()=>{
   const json=localMetrics.exportJSON();if(!json){renderLocal();return;}
   const url=URL.createObjectURL(new Blob([json],{type:'application/json'}));
   const link=document.createElement('a');link.href=url;link.download='SALTWARS-local-metrics.json';link.click();setTimeout(()=>URL.revokeObjectURL(url),1000);
  };
 }
 if(enabled)discloseDefault(snap);
}
export function delay(ms){rtt=Math.min(30000,Math.max(0,Math.round(ms)))}
function closeSample(){
 if(!sample||sample.ms<250){sample=null;return;}
 if(completed.length===maxSegments)completed.shift();
 completed.push(sample);sample=null;
}
export function frameMetric(snap,game,quality,lite,canvas,gap,draw,now,dpr){
 if(!enabled||!game||snap.phase!=='game'||game.over||!gap||gap>10000||document.hidden)return;
 try{localMetrics.frame(snap,game,quality,lite,canvas,gap,draw,now,dpr)}catch{}
 const {code,round}=snap,{width,height}=canvas,tick=game.tick,bucket=Math.floor(tick/150);
 const dprMilli=Number.isFinite(dpr)&&dpr>0&&dpr<=8?Math.max(1,Math.round(dpr*1000)):0;
 if(stamp&&(stamp.code!==code||stamp.round!==round))reset();
 const changed=!!stamp&&(stamp.width!==width||stamp.height!==height||stamp.dprMilli!==dprMilli||stamp.quality!==quality||stamp.lite!==lite);
 if(!stamp||changed){
  closeSample();
  stamp={code,round,quality,lite,width,height,dprMilli,run:++run};
 }
 if(sample&&Math.floor(sample.tick/150)!==bucket)closeSample();
 if(!sample)sample={...stamp,tick,at:now,frames:0,ms:0,slow:0,stalls:0,worst:0,draw:0,maxDraw:0,objects:0};
 // The interval ending just after a quality/resize change began in the old
 // visual state. Neither side gets a misleading cross-boundary interval.
 if(changed)return;
 const s=sample;
 s.frames++;s.ms+=gap;s.draw+=draw;
 if(gap>25)s.slow++;
 if(gap>=100)s.stalls++;
 s.worst=Math.max(s.worst,gap);s.maxDraw=Math.max(s.maxDraw,draw);
 s.tick=tick;s.at=now;s.objects=Math.max(s.objects,game.entities?.length||0);
}
export function takeMetrics(now){
 closeSample();
 const a=completed;completed=[];
 if(!enabled||document.hidden||!a.length||now-a.at(-1).at>1800)return;
 return a.map(({code,at,...m})=>{
  for(const k of ['ms','draw','worst','maxDraw'])m[k]=Math.round(m[k]);
  return {...m,rtt};
 });
}
// Old host: advertises no batch capability and rejects unknown JSON keys.
export function takeMetric(now){
 const a=takeMetrics(now);if(!a)return;
 const {run,dprMilli,...m}=a.at(-1);
 return m;
}
if(typeof document!=='undefined')document.addEventListener('visibilitychange',()=>{reset();rtt=0;localMetrics.hide()});
