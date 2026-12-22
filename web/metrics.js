// Aggregate only visible, live frames. One sample travels on an existing LAN pulse.
let enabled=false, sample=null, rtt=0;
try { enabled=sessionStorage.getItem('sw-perf-opt-in')==='1'; } catch {}
export function setupMetrics(input){
 input.checked=enabled;
 input.onchange=()=>{
  enabled=input.checked;sample=null;
  try {sessionStorage.setItem('sw-perf-opt-in',enabled?'1':'0')}catch{}
 };
}
export function delay(ms){rtt=Math.min(30000,Math.max(0,Math.round(ms)))}
export function frameMetric(snap,game,quality,lite,canvas,gap,draw,now){
 if(!enabled||!game||snap.phase!=='game'||game.over||!gap||gap>10000||document.hidden)return;
 if(!sample||sample.round!==snap.round||sample.code!==snap.code||sample.quality!==quality){
  sample={code:snap.code,round:snap.round,quality,lite,frames:0,ms:0,slow:0,stalls:0,worst:0,draw:0,maxDraw:0,objects:0};
 }
 const s=sample;
 s.frames++;s.ms+=gap;s.draw+=draw;
 if(gap>25)s.slow++;
 if(gap>=100)s.stalls++;
 s.worst=Math.max(s.worst,gap);s.maxDraw=Math.max(s.maxDraw,draw);
 s.width=canvas.width;s.height=canvas.height;s.tick=game.tick;s.at=now;
 s.objects=Math.max(s.objects,game.entities?.length||0);
}
export function takeMetric(now){
 const s=sample;sample=null;
 if(!enabled||!s||document.hidden||now-s.at>1800||s.ms<250)return;
 const {code,at,...m}=s;
 for(const k of ['ms','draw','worst','maxDraw'])m[k]=Math.round(m[k]);
 return {...m,rtt};
}
if(typeof document!=='undefined')document.addEventListener('visibilitychange',()=>{sample=null;rtt=0});

