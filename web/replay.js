import {playerColor} from './player-color.js';
import {displayResultReason} from './lore.js';
import * as net from './net.js';
import {Battlefield,miniBounds} from './game-world.js';
import {lite,graphicsFor} from './edition.js';

const scope='contour-replay-position-v1';
const none=new Set(), noEffects=[];
const clamp=(n,min,max)=>Math.max(min,Math.min(max,n));
const clock=t=>Math.floor(t/600)+':'+String(Math.floor(t/10)%60).padStart(2,'0')+'.'+(t%10);
const int=(v,lo,hi)=>Number.isSafeInteger(v)&&v>=lo&&v<=hi;
const bad=()=>new Error('Повтор повреждён или больше недоступен.');
const validMap=id=>['ring','delta','quarry','dams','reservoir'].includes(id);
const arenaMap=id=>id==='arena'||id==='arena-teams';

export function readReplayPosition(s) {
 let value;
 try { value=JSON.parse(sessionStorage.getItem(scope)); } catch {}
 return value?.room===s?.code&&value?.you===s?.you&&int(value.round,1,Number.MAX_SAFE_INTEGER)&&int(value.frame,0,9001)?value:null;
}
export function clearReplayPosition() {
 try {sessionStorage.removeItem(scope);} catch {}
}
function remember(s,round,frame,ms) {
 try { sessionStorage.setItem(scope,JSON.stringify({room:s.code,you:s.you,round,frame,ms})); } catch {}
}

function validated(manifest,round,you) {
 if(manifest?.version===2)return validateArenaManifest(manifest,round,you);
 if(manifest?.version!==1||manifest.round!==round||manifest.you!==you||
    !validMap(manifest.config?.map)||!int(manifest.ticks,0,18000)||!int(manifest.frames,2,9002)||
    !Array.isArray(manifest.blocks)||!int(manifest.blocks.length,1,361)||
    ![Math.ceil(manifest.ticks/2)+1,Math.floor(manifest.ticks/2)+2].includes(manifest.frames)) throw bad();
 let i=0;
 for(const b of manifest.blocks) {
   if(b?.first!==i||!int(b.count,1,25)) throw bad();
   i+=b.count;
 }
 if(i!==manifest.frames) throw bad();
 return manifest;
}

export function validateArenaManifest(a,round,you){
 const m=a?.arena;
 if(a?.version!==2||a.round!==round||a.you!==you||a.kind!=='skirmish'||a.config?.objective!=='skirmish'||!arenaMap(a.config.map)||
    !int(a.frames,3,1536)||!int(m?.durationMs,0,190000)||a.ticks!==Math.floor(m.durationMs/100)||
    !Array.isArray(m.times)||m.times.length!==a.frames||m.times[0]!==0||m.times.at(-1)!==m.durationMs||
    m.times.some((t,i)=>!int(t,0,m.durationMs)||(i>0&&t<m.times[i-1]))||!Array.isArray(m.chapters)||!int(m.chapters.length,1,5)||
    !Array.isArray(m.wins)||m.wins.length!==2||!m.wins.every(v=>int(v,0,3))||!Array.isArray(m.players)||m.players.length!==(a.config.map==='arena-teams'?4:2)||
    new Set(m.players.map(p=>p?.id)).size!==m.players.length||!m.players.every(p=>int(p?.id,1,8)&&typeof p.name==='string'&&int(Array.from(p.name).length,1,22))||!m.players.some(p=>p.id===you)||!int(a.winner,0,a.config.map==='arena-teams'?2:8)||
    !['series','series_draw','resigned','left','team-left'].includes(a.reason)||
    !Array.isArray(a.blocks)||!int(a.blocks.length,1,a.frames))throw bad();
 let i=0,last=-1;
 for(const b of a.blocks){if(b?.first!==i||!int(b.count,1,25))throw bad();i+=b.count;}
 if(i!==a.frames)throw bad();
 for(const [n,c] of m.chapters.entries()){
   if(c?.kind!==(n%2?'pick':'fight')||c.fight!==1+(n>>1)||!int(c.frame,last+1,a.frames-2)||!int(c.end,c.frame+1,a.frames-2)||
      !Array.isArray(c.wins)||c.wins.length!==2||!c.wins.every(v=>int(v,0,3))||(!n&&c.frame!==0)||(n&&c.frame!==m.chapters[n-1].end+1))throw bad();
   if(n&&n%2===0&&m.times[c.frame]-m.times[last]!==20000)throw bad();
   last=c.frame;
 }
 if(m.chapters.at(-1).end!==a.frames-2)throw bad();
 return a;
}
export function arenaReplayOrdinal(times,ms){
 let lo=0,hi=times.length-1;
 while(lo<hi){const m=(lo+hi+1)>>1;if(times[m]<=ms)lo=m;else hi=m-1;}
 return lo;
}

export function mountReplay(root,{rules,snap,color,round=0,frame=0,ms,onExit}) {
 root.innerHTML=`
 <section class="replay-view" aria-labelledby="replay-title">
   <header class="replay-head"><div><h1 id="replay-title">Повтор матча</h1><p>Карта в том виде, в каком вы видели её в матче</p></div>
   <button type="button" class="shell-btn quiet" data-rp="exit">Назад</button></header>
   <nav class="replay-chapters" data-rp="chapters" aria-label="Этапы Стычки" hidden></nav>
   <div class="replay-library" data-rp="library">
     <p role="status" data-rp="notice">Загрузка списка…</p><div data-rp="choices"></div>
     <p class="replay-retention">Последние два сохранённых матча доступны, пока работает сервер игры.</p>
     <button type="button" class="shell-btn quiet" data-rp="retry" hidden>Обновить список</button>
   </div>
   <div class="replay-body" data-rp="body" hidden>
     <canvas class="replay-canvas" data-rp="scene" aria-label="Поле завершённого матча"></canvas>
     <aside class="replay-mini"><canvas data-rp="mini" aria-label="Мини-карта повтора"></canvas>
       <div><button type="button" data-rp="minus" aria-label="Отдалить карту повтора">−</button>
       <button type="button" data-rp="plus" aria-label="Приблизить карту повтора">+</button></div>
     </aside>
   </div>
   <section class="replay-arena-note" data-rp="arena-note" aria-label="Историческая пауза Стычки" hidden></section>
   <footer class="replay-controls" data-rp="controls" hidden>
     <button type="button" class="shell-btn" data-rp="play">▶ Воспроизвести</button>
     <button type="button" class="shell-btn quiet" data-rp="first" aria-label="Первый кадр">|◀</button>
     <label class="replay-position"><span data-rp="time">0:00.0</span><input data-rp="timeline" aria-label="Позиция повтора" type="range" min="0" max="1" value="0" step="1"></label>
     <button type="button" class="shell-btn quiet" data-rp="stage-end" hidden>Конец этапа</button>
     <button type="button" class="shell-btn quiet" data-rp="last" aria-label="Последний кадр">▶|</button>
   </footer>
   <p class="replay-end" data-rp="result" hidden></p>
 </section>`;
 const field=k=>root.querySelector('[data-rp="'+k+'"]');
 const notice=field('notice'), library=field('library'), body=field('body'), controls=field('controls');
 const scene=field('scene'), mini=field('mini'), slider=field('timeline'), status=field('result');
 const camera={x:0,y:0,z:23}, geometry={W:0,H:0,dpr:1,miniDpr:1,miniW:0,miniH:0};
 const cache=new Map();
 let manifest=null, index=0, current=null, opening=null, pending=null, epoch=0;
 const replayInks=new Map();
 const replayColor=id=>replayInks.get(id)||playerColor(null,id,color);
 function syncReplayInks(state){replayInks.clear();for(const p of state.players||[])replayInks.set(p.id,playerColor(p,p.id,color));}
 let destroyed=false, playing=false, loading=false, animation=0, wake=0, redraw=0, seekTimer=0, pan=null, board=null;
 let lastDrawTime=null,terrainDrawOnly=false,unwatchLand=null;
 let subsequentArchive=round,initialFrame=frame,initialMS=ms;
 const preferCurrent=!round&&snap.phase==='over'&&!!snap.skirmish;
 const arenaNote=field('arena-note'),chapters=field('chapters');
 let arenaCurrent=null,arenaMS=0,arenaBaseMS=0,arenaBaseTime=0;
 const isArena=()=>manifest?.version===2;
 const team=id=>current?.players.find(p=>p.id===id)?.team;
 const ownTeam=()=>team(manifest.you);
 const relation=id=>id===manifest.you?0:id&&team(id)===ownTeam()?1:2;
 const mapTitle=id=>arenaMap(id)?'Стычка '+(id==='arena-teams'?'2×2':'1×1'):rules.maps.find(a=>a.id===id)?.name||'Поле';
 const stopPlay=()=>{playing=false;field('play').textContent='▶ Воспроизвести';};

 function draw(now){
   redraw=0;
   const terrainOnly=terrainDrawOnly&&!playing&&lastDrawTime!==null;
   terrainDrawOnly=false;
   if(destroyed||!current||!board)return;
   if(terrainOnly)now=lastDrawTime;
   const g=geometry;
   if(!g.W||!g.H)return;
   const st=current.game;
   const fx=playing?st.events.filter(e=>e.tick<=st.tick&&st.tick-e.tick<4).map(e=>({...e,at:now-(st.tick-e.tick)*100,ms:400})):noEffects;
   board.draw({now,camera,W:g.W,H:g.H,dpr:g.dpr,selected:none,hover:null,drag:null,effects:fx,mode:null,rules,you:manifest.you,relation,quality:'light'});
   if(!terrainOnly)board.drawMini({now,camera,W:g.miniW,H:g.miniH,dpr:g.miniDpr,selected:none,effects:fx,rules,you:manifest.you,relation,sceneW:g.W,sceneH:g.H});
   lastDrawTime=now;
 }
 function paint(terrainOnly=false){
   if(!terrainOnly)terrainDrawOnly=false;
   if(!redraw){terrainDrawOnly=terrainOnly;redraw=requestAnimationFrame(draw);}
 }
 function stopLandWatch(){unwatchLand?.();unwatchLand=null;}
 function watchMapTerrain(){
   if(unwatchLand||manifest?.version!==1||!board)return;
   const watching=board;
   unwatchLand=watching.watchLandscape(()=>{
     unwatchLand=null;
     if(destroyed||!current||board!==watching||manifest?.version!==1)return;
     paint(true);
   });
 }
 function fit(){
   if(destroyed||!current)return;
   const g=geometry,device=window.devicePixelRatio||1,miniD=Math.min(1.5,device),r=scene.getBoundingClientRect(),m=mini.getBoundingClientRect();
   const profile=graphicsFor(lite).light,d=lite?Math.min(profile.ceiling,Math.max(profile.scale,device*profile.scale),Math.sqrt(profile.pixels/Math.max(1,r.width*r.height))):miniD;
   [g.W,g.H,g.miniW,g.miniH,g.dpr,g.miniDpr]=[r.width,r.height,m.width,m.height,d,miniD];
   for(const [c,w,h,scale] of [[scene,r.width,r.height,d],[mini,m.width,m.height,miniD]]){
     const a=Math.round(w*scale),b=Math.round(h*scale);
     if(c.width!==a||c.height!==b){c.width=a;c.height=b;}
   }
   paint();
 }
 const observer=new ResizeObserver(fit);
 observer.observe(body);
 function zoom(k){camera.z=clamp(camera.z*k,7,60);paint();}
 function changeCamera(dx,dy){
   if(!board)return;
   camera.x=clamp(camera.x+dx,0,board.w);camera.y=clamp(camera.y+dy,0,board.h);
   paint();
 }
 function findChunk(ordinal){
   let lo=0,hi=manifest.blocks.length-1;
   while(lo<hi){
     const m=(lo+hi+1)>>1;
     if(manifest.blocks[m].first<=ordinal)lo=m;else hi=m-1;
   }
   return lo;
 }
 function alertRead(message){
   status.hidden=false;status.textContent=message;
 }
 function savePosition(){if(manifest&&(current||arenaCurrent))remember(snap,manifest.round,index,isArena()?arenaMS:undefined);}
 function finalLine(state){
   const g=state.game,teams=manifest.config.mode==='teams',names=new Map(),totals=new Map();
   for(const p of state.players){
     names.set(p.team,teams?'Команда '+p.team:p.name);
     totals.set(p.team,0);
   }
   for(const row of g.scores){
     const p=state.players.find(p=>p.id===row.id);
     if(p)totals.set(p.team,(totals.get(p.team)||0)+row.score);
   }
   const result=g.winner?'Победитель: '+(names.get(g.winner)||'—'):'Ничья';
   const own=state.players.find(p=>p.id===state.you)?.team;
   const all=[...totals].sort(([a],[b])=>a-b);
   const shown=all.length<=2?all:all.filter(([id])=>id===g.winner||id===own);
   const score=items=>items.map(([id,score])=>names.get(id)+': '+score).join(' · ');
   const scoring=manifest.config.objective==='control';
   status.textContent=result+' · '+displayResultReason(g.reason)+(scoring?' · '+score(shown):'');
   status.title=result+' · '+displayResultReason(g.reason)+(scoring?' · '+score(all):'');
 }
 function showFrame(state,at,animate) {
   const g=state.game,now=performance.now(),first=!current;
   current=state;index=at;syncReplayInks(state);
   if(!board)board=new Battlefield(scene,mini,replayColor,id=>current?.players.find(p=>p.id===id)?.faction);
   if(!animate||first)board.resetReplayMotion();
   board.set(g,manifest.config.map,[],now);
   watchMapTerrain();
   if(first) {
     const home=g.entities.find(e=>e.owner===manifest.you&&e.kind==='hq');
     camera.x=home?.x??g.w/2;camera.y=home?.y??g.h/2;
     library.hidden=true;body.hidden=false;controls.hidden=false;
     fit();
   }
   slider.value=at;
   slider.setAttribute('aria-valuetext',clock(g.tick)+(g.over?' · итог':''));
   field('time').textContent=clock(g.tick)+' / '+clock(manifest.ticks);
   status.hidden=!g.over;
   if(g.over)finalLine(state);else{status.textContent='';status.removeAttribute('title');}
   if(g.over)stopPlay();
   else if(animate) {
     // Normal archive ticks are 200 ms. The final frame may use the same
     // tick and is reachable immediately, without pretending time passed.
     const want=at+1===manifest.frames-1?manifest.ticks:g.tick+2;
     wake=now+Math.max(0,(want-g.tick)*100);
   }
   savePosition();paint();
 }

 const arenaPhrases={keep:'Состав оставлен',recon:'Замена разведки',line:'Замена бойца'};
 const finalPhrases={series:'Серия завершена',series_draw:'Ничья по итогам серии',resigned:'Один игрок сдался',left:'Игрок вышел из комнаты','team-left':'Команда вышла из серии'};
 function arenaAt(n){
   for(let i=manifest.arena.chapters.length-1;i>=0;i--){const c=manifest.arena.chapters[i];if(c.frame<=n)return c;}
 }
 function arenaTime(position){
   arenaMS=clamp(Math.round(position),0,manifest.arena.durationMs);
   const t=clock(Math.floor(arenaMS/100)),end=clock(Math.floor(manifest.arena.durationMs/100));
   if(+slider.value!==arenaMS)slider.value=arenaMS;
   const text=t+' / '+end;
   if(field('time').textContent!==text)field('time').textContent=text;
   const chapter=arenaAt(index), mark=arenaCurrent?.mark;
   const stage=mark?.kind==='result'?'итог':chapter.kind==='pick'?'пауза '+chapter.fight:'бой '+chapter.fight;
   const accessible=t+' · '+stage;
   if(slider.getAttribute('aria-valuetext')!==accessible)slider.setAttribute('aria-valuetext',accessible);
   const timer=arenaNote.querySelector('[data-arena-clock]');
   if(timer){const left=Math.ceil(Math.max(0,20000-(arenaMS-manifest.arena.times[chapter.frame]))/1000)+' с';if(timer.textContent!==left)timer.textContent=left;}
 }
 function renderArena(entry,at,animate,time){
   const old=current, prev=arenaCurrent, now=performance.now(), chapter=arenaAt(at);
   arenaCurrent=entry;index=at;
   library.hidden=true;controls.hidden=false;chapters.hidden=false;
   for(const b of chapters.querySelectorAll('button'))b.setAttribute('aria-current',String(+b.dataset.frame===chapter.frame && entry.mark?.kind!=='result'));
   body.hidden=!entry.state;arenaNote.hidden=!!entry.state;
   const historyScore=entry.mark?.wins??chapter.wins;
   root.querySelector('.replay-head p').textContent='Личный обзор · Счёт '+historyScore.join(' : ');
   field('stage-end').hidden=false;
   status.hidden=true;status.textContent='';status.removeAttribute('title');
   if(entry.state){
     current=entry.state;syncReplayInks(current);const g=current.game;
     arenaNote.replaceChildren();
     if(!board)board=new Battlefield(scene,mini,replayColor,()=> '');
     if(!animate||!old||old.round!==current.round)board.resetReplayMotion();
     board.set(g,manifest.config.map,[],now);
     if(!old||old.round!==current.round){const unit=g.entities.find(e=>e.owner===manifest.you);
       camera.x=unit?.x??g.w/2;camera.y=unit?.y??g.h/2;fit();}
     if(entry.mark?.kind==='finish')alertRead('Бой '+chapter.fight+' завершён');
     if(entry.mark?.kind==='stopped')alertRead('Бой '+chapter.fight+' прерван решением по серии');
     paint();
   }else{
     current=null;
     const mark=entry.mark;
     if(!prev||prev.mark!==mark){
       arenaNote.replaceChildren();
       const heading=document.createElement('h2'),score=document.createElement('p'),line=document.createElement('p');
       heading.textContent=mark.kind==='result'?'Итог серии':'Пауза перед боем '+(chapter.fight+1);
       score.textContent='Счёт: '+mark.wins.join(' : ');
       arenaNote.append(heading,score,line);
       if(mark.kind==='result'){
         const w=manifest.winner,name=manifest.config.map==='arena-teams'?'Команда '+w:manifest.arena.players?.find(p=>p.id===w)?.name;
         line.textContent=(w?'Победитель: '+(name||'игрок '+w)+' · ':'')+(finalPhrases[manifest.reason]||'Серия завершена');
       }else{
         line.textContent='Прежний состав: '+mark.roster.map(id=>rules.kinds[id]?.name||id).join(', ');
         const choice=document.createElement('p'),timer=document.createElement('p');
         const slot=mark.draft==='recon'?0:1,id=mark.roster[slot];
         const other={scout:'pulse',pulse:'scout',guard:'interceptor',interceptor:'guard'}[id];
         choice.textContent='Ваш выбор: '+arenaPhrases[mark.draft]+(mark.draft==='keep'?'':' · '+(rules.kinds[id]?.name||id)+' → '+(rules.kinds[other]?.name||other));
         timer.append('До следующего боя: ');
         const seconds=document.createElement('strong');seconds.dataset.arenaClock='';timer.append(seconds);
         arenaNote.append(choice,timer);
       }
     }
   }
   arenaTime(time??manifest.arena.times[at]);
   arenaBaseMS=arenaMS;arenaBaseTime=now;
   if(index===manifest.frames-1)stopPlay();
   savePosition();
 }
 async function jump(at,animate=false,time) {
   if(!manifest||destroyed)return;
   at=clamp(at,0,manifest.frames-1);
   clearTimeout(seekTimer);
   const id=++epoch;
   pending?.abort();pending=null;
   const part=findChunk(at);
   let block=cache.get(part);
   loading=!block;
   if(loading){root.classList.add('replay-loading');if(current||arenaCurrent){status.hidden=false;status.textContent='Загрузка кадра…';status.removeAttribute('title');}}
   try{
     if(!block) {
       const ctrl=new AbortController();pending=ctrl;
       block=await net.replayBlock(manifest,part,ctrl.signal);
       if(destroyed||id!==epoch)return;
     }
     cache.delete(part);cache.set(part,block);
     while(cache.size>2)cache.delete(cache.keys().next().value);
     if(destroyed||id!==epoch)return;
     const selected=block[at-manifest.blocks[part].first];
     if(!selected)throw bad();
     if(isArena())renderArena(selected,at,animate,time);else showFrame(selected,at,animate);
   } catch(e) {
     if(destroyed||id!==epoch)return;
     stopPlay();
     if(!current&&!arenaCurrent) { library.hidden=false; notice.textContent=e.message;field('retry').hidden=false; }
     else { slider.value=isArena()?arenaMS:index; alertRead(e.message); }
   } finally {
     if(!destroyed&&id===epoch) {
       pending=null;loading=false;root.classList.remove('replay-loading');
     }
   }
 }
 function run(t){
   animation=0;
   if(!playing||destroyed)return;
   if(isArena()&&!loading&&arenaCurrent){
     if(index+1>=manifest.frames){stopPlay();return;}
     const next=manifest.arena.times[index+1],at=Math.min(next,arenaBaseMS+Math.max(0,t-arenaBaseTime));
     arenaTime(at);
     if(at>=next)void jump(index+1,true);
   }else if(!isArena()&&!loading&&current&&t>=wake) {
     if(index+1>=manifest.frames){stopPlay();return;}
     void jump(index+1,true);
   }
   paint();
   if(playing)animation=requestAnimationFrame(run);
 }
 async function openArchive(id,at=0,time) {
   stopLandWatch();opening?.abort();pending?.abort();
   const ctrl=new AbortController();opening=ctrl;
   notice.textContent='Загрузка повтора…';
   field('retry').hidden=true;
   try{
     const a=validated(await net.replayManifest(id,ctrl.signal),id,snap.you);
     if(destroyed||ctrl.signal.aborted)return;
     manifest=a;cache.clear();current=null;arenaCurrent=null;lastDrawTime=null;
     slider.max=isArena()?a.arena.durationMs:a.frames-1;
     root.querySelector('.replay-view').classList.toggle('replay-arena',isArena());
     chapters.replaceChildren();chapters.hidden=true;arenaNote.hidden=true;field('stage-end').hidden=true;
     if(isArena())for(const c of a.arena.chapters){
       const b=document.createElement('button');b.type='button';b.className='shell-btn quiet';b.dataset.frame=c.frame;
       b.textContent=c.kind==='fight'?'Бой '+c.fight:'Пауза '+c.fight;
       b.onclick=()=>{stopPlay();void jump(c.frame);};chapters.append(b);
     }
     root.querySelector('#replay-title').textContent='Повтор · '+mapTitle(a.config.map);
     await jump(at,false,isArena()&&int(time,0,a.arena.durationMs)?time:undefined);
   }catch(e){
     if(destroyed||ctrl.signal.aborted)return;
     notice.textContent=e.message;field('retry').hidden=false;
     subsequentArchive=0;initialFrame=0;
   }
 }
 async function list(tries=0) {
   opening?.abort();
   const ctrl=new AbortController();opening=ctrl;
   const choices=field('choices');
   choices.replaceChildren();
   field('retry').hidden=true;
   try {
     const data=await net.replayIndex(ctrl.signal);
     if(destroyed||ctrl.signal.aborted)return;
     if(data?.version!==1||!Array.isArray(data.recent)||data.recent.length>2)throw bad();
     if(preferCurrent&&!subsequentArchive&&data.round)subsequentArchive=data.round;
     if(subsequentArchive&&data.recent.some(a=>a.round===subsequentArchive)){
       const chosen=subsequentArchive;subsequentArchive=0;
       void openArchive(chosen,initialFrame,initialMS);
       return;
     }
     if(subsequentArchive===data.round&&data.status==='pending'&&tries<12){
       notice.textContent='Повтор готовится…';
       setTimeout(()=>{if(!destroyed&&!ctrl.signal.aborted)void list(tries+1);},450);
       return;
     }
     subsequentArchive=0;initialFrame=0;
     notice.textContent=data.message||(data.recent.length?'Выберите завершённый матч.':'Пока нет сохранённых повторов ваших матчей.');
     if(data.status==='pending'){field('retry').hidden=false;notice.textContent='Повтор готовится…';}
     for(const a of data.recent){
       if(!int(a.round,1,Number.MAX_SAFE_INTEGER)||!(a.kind==='skirmish'?arenaMap(a.config?.map):validMap(a.config?.map))||!int(a.ticks,0,18000))throw bad();
       const button=document.createElement('button');
       button.type='button';button.className='shell-btn';button.dataset.round=a.round;
       button.textContent='Раунд '+a.round+' · '+mapTitle(a.config.map)+' · '+clock(a.ticks);
       button.onclick=()=>void openArchive(a.round);
       choices.append(button);
     }
   }catch(e) {
     if(destroyed||ctrl.signal.aborted)return;
     notice.textContent=e.message;field('retry').hidden=false;
   }
 }
 field('exit').onclick=onExit;
 field('retry').onclick=()=>void list();
 field('first').onclick=()=>{stopPlay();void jump(0);};
 field('last').onclick=()=>{stopPlay();if(manifest)void jump(manifest.frames-1);};
 field('stage-end').onclick=()=>{stopPlay();if(isArena())void jump(arenaAt(index).end);};
 slider.oninput=()=>{
   stopPlay();clearTimeout(seekTimer);
   const raw=+slider.value,time=isArena()?raw:undefined,at=isArena()?arenaReplayOrdinal(manifest.arena.times,raw):raw;
   if(cache.has(findChunk(at)))void jump(at,false,time);
   else {
     ++epoch;pending?.abort();pending=null;loading=false;
     seekTimer=setTimeout(()=>{if(!destroyed)void jump(at,false,time);},90);
   }
 };
 field('play').onclick=async()=>{
   if(!current&&!arenaCurrent)return;
   if(playing){stopPlay();savePosition();return;}
   if(index===manifest.frames-1)await jump(0);
   if(destroyed||(isArena()?!arenaCurrent:(!current||current.game.over)))return;
   playing=true;wake=performance.now();
   if(isArena()){arenaBaseMS=arenaMS;arenaBaseTime=wake;}
   field('play').textContent='Пауза';
   if(!animation)animation=requestAnimationFrame(run);
 };
 field('minus').onclick=()=>zoom(1/1.22);field('plus').onclick=()=>zoom(1.22);
 mini.onclick=e=>{
   if(!board)return;
   const r=mini.getBoundingClientRect(),a=miniBounds(r.width,r.height,board.w,board.h);
   if(a.s)changeCamera((e.clientX-r.x-a.x)/a.s-camera.x,(e.clientY-r.y-a.y)/a.s-camera.y);
 };
 scene.oncontextmenu=e=>e.preventDefault();
 scene.onpointerdown=e=>{
   if(e.button!==0&&e.button!==1)return;
   scene.setPointerCapture(e.pointerId);pan={x:e.clientX,y:e.clientY};
 };
 scene.onpointermove=e=>{
   if(!pan)return;
   changeCamera((pan.x-e.clientX)/camera.z,(pan.y-e.clientY)/camera.z);
   pan={x:e.clientX,y:e.clientY};
 };
 scene.onpointerup=scene.onpointercancel=scene.onlostpointercapture=()=>{pan=null;};
 scene.addEventListener('wheel',e=>{e.preventDefault();zoom(e.deltaY<0?1.12:1/1.12);},{passive:false});
 window.addEventListener('pagehide',savePosition);
 void list();
 return {destroy(){
   destroyed=true;stopPlay();stopLandWatch();opening?.abort();pending?.abort();
   clearTimeout(seekTimer);cancelAnimationFrame(animation);cancelAnimationFrame(redraw);
   observer.disconnect();cache.clear();board?.destroy();board=null;current=null;
   window.removeEventListener('pagehide',savePosition);
   root.classList.remove('replay-loading');
 }};
}
