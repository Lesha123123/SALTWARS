// Aggregate only visible, live frames. A bounded batch travels on the existing LAN pulse.
const maxSegments=8;
let enabled=true, sample=null, completed=[], stamp=null, run=0, rtt=0;
try { enabled=localStorage.getItem('sw-perf-disabled')!=='1' && sessionStorage.getItem('sw-perf-opt-in')!=='0'; } catch {}
function reset(){sample=null;completed=[];stamp=null;}
export function setupMetrics(button){
 const status=document.getElementById('sw-perf-status');
 function render(){
  status.textContent=enabled?'Хост отправит разработчику FPS, задержку, настройки графики и результат матча без ника.':'Отправка замеров отключена.';
  button.textContent=enabled?'Отключить':'Включить замеры';
 }
 render();
 button.onclick=()=>{
  enabled=!enabled;reset();
  try {localStorage.setItem('sw-perf-disabled',enabled?'0':'1');sessionStorage.removeItem('sw-perf-opt-in')}catch{}
  render();
 };
}
export function delay(ms){rtt=Math.min(30000,Math.max(0,Math.round(ms)))}
function closeSample(){
 if(!sample||sample.ms<250){sample=null;return;}
 if(completed.length===maxSegments)completed.shift();
 completed.push(sample);sample=null;
}
export function frameMetric(snap,game,quality,lite,canvas,gap,draw,now,dpr){
 if(!enabled||!game||snap.phase!=='game'||game.over||!gap||gap>10000||document.hidden)return;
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
if(typeof document!=='undefined')document.addEventListener('visibilitychange',()=>{reset();rtt=0});
