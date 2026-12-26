import {lite,graphicsFor,fieldPixelRatio,createDetailGovernor,preferredQuality,setQualityPreference,setEdition as chooseEdition} from './edition.js';
import {shotTime,isSupportEffect,supportLifetime} from './combat.js';
import {TITLE,objectiveNames} from './lore.js';
import { crest,hullPortrait } from './faction-visual.js';
import {playerColor,legacyPlayerColor} from './player-color.js';
import { Battlefield, actorBlend, buildKinds, buildings, mobiles, compactName, radius, icon, miniBounds, ownedCoverPool } from './game-world.js';

const fallback=legacyPlayerColor;
const isBroodBody=e=>e?.kind==='bastion_larva'||e?.kind==='bastion_cocoon';
const things={bastion_larva:'Свободная личинка',bastion_cocoon:'Выращивание',bastion_tumor:'Распространение слизи',bastion_carrier:'Вместимость и обзор',node:'Поддержка',lab:'Спецздание',rocket:'Ракетчик',star:'Поддержка',borer:'Осада',nurse:'Лечение',bastion_pair:'Богомол + Скарабей',shield:'Прикрытие звена',hq:'Командный узел',yard:'Производство',depot:'Экономика',tower:'Оборона',worker:'Экономика',scout:'Разведка',guard:'Лёгкий бой',heavy:'Тяжёлый бой',suppressor:'Дальняя поддержка',repairer:'Поддержка',interceptor:'Перехват',observer:'Дальний обзор',bulwark:'Удержание',guide:'Поддержка движения',pulse:'Огневая поддержка',relay:'Цель',ore:'Ресурс'};
const opText={siphon:'Поставить Сифон',relocate:'Переезд',patrol:'Патруль',move:'Движение',attack:'Атака',assault:'Штурм',mine:'Нюхать соль',stop:'Стоп',hold:'Держать позицию',ping:'Метка',rally:'Точка сбора'};
const bastionCoverLabels={near:['Прикрытие','Прикрытие действует'],apart:['Нет связи','Звено разошлось или между напарниками преграда'],lost:['Без пары','Напарник потерян'],empty:['Запас исчерпан','Прикрытие не действует до восстановления запаса']};
const contextReceiptNames={move:'Движение',mine:'Нюхать соль',attack:'Атака',assault:'Штурм',rally:'Точка сбора',support:'Сопровождение'};
const stationNames=['Центр','Точка А','Точка Б'];
const quarryStations=['Главный','Точка А','Точка Б'];
const damsStations=['Северная','Южная'];
const groveStations=['Точка А','Точка Б','Точка В','Точка Г'];
const stationLabels=map=>map==='quarry'?quarryStations:map==='dams'?damsStations:map==='pinnacle-grove'?groveStations:stationNames;
const stationFullName=(labels,index)=>labels===quarryStations&&index===0?'Главный узел':labels[index];
export function captureEventText(base,map,stations,event){
 if(!Array.isArray(stations)||!Number.isFinite(event?.x)||!Number.isFinite(event?.y))return base;
 const index=stations.findIndex(p=>p?.x===event.x&&p?.y===event.y);
 const name=stationFullName(stationLabels(map),index);
 return name?base+' · '+name:base;
}
const actionText={grow:'Выращивает',dismantle:'Разбирает постройку',patrol:'Патрулирует · без огня',idle:'Ожидает приказ',move:'В пути',mine:'Нюхает соль','mine-once':'Набирает порцию соли','mine-site':'Идёт к жиле','mine-site-once':'Идёт за порцией соли',deliver:'Несёт соль в штаб','build-plan':'Идёт строить','kit-pickup':'Едет за комплектом','kit-deliver':'Везёт комплект','kit-wait':'Ждёт Курьера с комплектом',attack:'Идёт к цели',engage:'Ведёт огонь',build:'Строит',train:'Собирается',assault:'В пути с атакой',hold:'Держит позицию',repair:'Ремонтирует',support:'Сопровождает',deploying:'Готовится к огню',deployed:'Позиция готова'};
const eventText={ready:'Подкрепление готово',built:'Постройка готова',low:'Не хватает ресурсов',alarm:'Обнаружена угроза',attack:'Под огнём',loss:'Потеря',ping:'Метка на карте',capture:'Точка захвачена',reserve:'Штаб: резерв на рабочего'};
const idealCrew=3;
const homeMineRadius2=10*10;
const mineConfirmationMS=9500; // net.send may legitimately take up to 7 s.
const mineGameHz=10,mineRateWindow=20*mineGameHz,mineRateGap=5*mineGameHz,mineRateSilence=5000;
const threatLifetime=5600,radarToastHint=' · «Тревога» на радаре';

// Only complete, observed windows: no extrapolation from balance, a guessed
// start, or time when the personal view stopped coming in.
export class MiningRate {
 constructor(){this.samples=[];this.reset();}
 reset(){this.samples.length=0;this.value=null;this.at=0;}
 stale(now){return this.samples.length>0&&now-this.at>=mineRateSilence;}
 observe(tick,mined,now){
  if(!Number.isSafeInteger(tick)||tick<0||!Number.isSafeInteger(mined)||mined<0){this.reset();return this.value;}
  if(this.stale(now))this.reset();
  const h=this.samples,last=h.at(-1);
  if(last?.tick===tick)return this.value;
  if(last&&(tick<last.tick||tick-last.tick>mineRateGap||mined<last.mined))this.reset();
  this.at=now;h.push({tick,mined});
  const boundary=tick-mineRateWindow;
  while(h.length>1&&h[1].tick<=boundary)h.shift();
  this.value=h[0].tick>boundary?null:Math.round((mined-h[0].mined)*(60*mineGameHz)/(tick-h[0].tick));
  return this.value;
 }
}
const noIdleText='Нет свободных рабочих';
const guardedWorkerOrders=new Set(['move','assault','mine','build','stop','hold']);
const trainKinds=['worker','siphon','scout','bulwark','guide','pulse','guard','heavy','repairer','interceptor','observer','suppressor','bastion_pair','rocket','star','borer','nurse','spider_pair'];
const productionKeys=['Q','W','R','T','Y','I'];
// New brood choices must not change existing hotkeys. E is reserved for
// the pair when only producers/larvae are selected; workers keep Mine.
export function productionRoster(available){
 const can=new Set(available),options=trainKinds.filter(k=>k!=='spider_pair'&&can.has(k))
  .map((kind,i)=>({kind,key:productionKeys[i]||''}));
 if(can.has('spider_pair')){
  const index=options.findIndex(o=>o.kind==='scout');
  options.splice(index<0?options.length:index+1,0,{kind:'spider_pair',key:'E'});
 }
 return options;
}
function hasLiveResearch(tech,research){return !!tech&&['available','researching'].includes(research?.state);}
function hasOrderDetails(prod){return prod.some(b=>orderCount(b)>0||b.rally);}
const productionRoles={rocket:'Залп по площади',star:'Заряд щита',borer:'Осада',nurse:'Лечение',bastion_pair:'Богомол + Скарабей',worker:'Добыча',scout:'Разведка',bulwark:'Оборона',guide:'Ускорение',pulse:'Замедление',
 guard:'Против лёгких',heavy:'Осада',repairer:'Ремонт',interceptor:'Перехват',observer:'Обзор',suppressor:'Дальний огонь'};
function rangeLabel(spec){
 if(!spec.range)return '';
 const hi=spec.range.toLocaleString('ru-RU'),lo=spec.minRange?.toLocaleString('ru-RU');
 return lo?lo+'–'+hi:hi;
}
const cameraRates=[.75,1,1.35];
// Camera zoom is CSS pixels per metre, not backing-store pixels. The
// viewport may show at most 33% of the map width AND 17% of its height.
// Preserve former zoom limits unless the stricter map-proportion cap needs
// a closer view (including old small maps and very wide/tall playfields).
export function cameraZoomBounds(W,H,w,h){
 const valid=Number.isFinite(W)&&Number.isFinite(H)&&Number.isFinite(w)&&Number.isFinite(h)&&W>0&&H>0&&w>0&&h>0;
 const min=valid?Math.max(16,W/(.33*w),H/(.17*h)):16;
 return {min,max:Math.max(59,min)};
}
export function clampCameraZoom(z,W,H,w,h){
 const {min,max}=cameraZoomBounds(W,H,w,h);
 return Math.max(min,Math.min(Number.isFinite(z)?z:min,max));
}
// Own operational counts arrive in one optional field only from current
// Standard Iris. Old replays and other races have no construction warning.
export function irisConstructionWarning(info){
 const flow=irisConstructionStatus(info);
 if(!flow||flow.state==='idle'||flow.state==='full')return '';
 if(flow.state==='paused')return `Стройки: ${flow.sites}. Нет Ткачей, стройка приостановлена. Восстановите хотя бы одного Ткача.`;
 return `Ткачи: ${flow.workers} · стройки: ${flow.sites} · мощность каждой ${flow.tempo}%.`;
}
// The public rule supplies the Standard construction radius; Classic has no
// override. An unfinished mobile hull still cannot scout for its owner.
export function selectionSight(spec,build,constructionSight=0){
 if(!constructionSight||build>=1||!spec.sight)return spec.sight||0;
 return spec.speed>0?0:Math.min(spec.sight,constructionSight);
}
// Show counts even at normal capacity. With no consumers the flow has
// no rate; zero is reserved for a real blocked construction.
export function irisConstructionStatus(info){
 if(!info||!Number.isSafeInteger(info.workers)||!Number.isSafeInteger(info.sites)||info.workers<0||info.sites<0)return null;
 const {workers,sites}=info;
 if(sites===0)return {workers,sites,tempo:null,state:'idle',caption:'Нет обычных строек'};
 if(workers===0)return {workers,sites,tempo:0,state:'paused',caption:'Нет Ткачей'};
 if(workers>=sites)return {workers,sites,tempo:100,state:'full',caption:''};
 const tempo=Math.max(1,Math.min(99,Math.round(100*workers/sites)));
 return {workers,sites,tempo,state:'limited',caption:''};
}
// Small, noninteractive status in the existing quick-command panel. This
// is not the contextual command hint, so build placement cannot mask it.
export function paintIrisConstructionStatus(panel,info,eligible){
 if(!panel)return;
 const flow=eligible?irisConstructionStatus(info):null;
 if(!flow){
  panel.hidden=true;
  if(panel.dataset.flowKey!==undefined){
   delete panel.dataset.flowKey;delete panel.dataset.flowState;
   for(const sel of ['[data-flow-workers]','[data-flow-sites]','[data-flow-tempo]','[data-flow-caption]'])panel.querySelector(sel).textContent='';
   panel.querySelector('[data-flow-caption]').hidden=true;
  }
  return;
 }
 const key=`${flow.workers}/${flow.sites}`;
 if(panel.dataset.flowKey!==key||panel.hidden){
  panel.dataset.flowKey=key;panel.dataset.flowState=flow.state;
  const set=(sel,value)=>{panel.querySelector(sel).textContent=String(value);};
  set('[data-flow-workers]',flow.workers);set('[data-flow-sites]',flow.sites);
  set('[data-flow-tempo]',flow.tempo===null?'—':`${flow.tempo}%`);
  const caption=panel.querySelector('[data-flow-caption]');caption.textContent=flow.caption;caption.hidden=!flow.caption;
  panel.hidden=false;
 }
}
// A near-ready frozen Iris foundation must never display 100% as long as
// it remains in the unfinished branch. Preserve historical/other-race labels.
export function irisBuildDisplayPercent(build,ownIris){
 const rounded=Math.round(build*100);
 return ownIris&&build<1?Math.min(99,rounded):rounded;
}
const buildApproachRadius=.36,buildWireUncertainty=.015;
const buildSpokes=Array.from({length:8},(_,k)=>[Math.cos(k*Math.PI/4),Math.sin(k*Math.PI/4)]);
const buildBlockedText={
 unseenSite:'Сначала разведайте площадку',
 slime:'На вражеском Зарастании нельзя строить',
 slope:'На склоне нельзя строить. Выберите ровную площадку.',
 unseenApproaches:'Сначала разведайте подходы',
 blocked:'Площадка занята или перекрыта',
 relay:'Оставьте проход вокруг точки контроля',
 passage:'Оставьте свободный проход к постройке'
};
const buildWarning=(verdict,mixed)=>mixed?'Часть площадки скрыта туманом. Красным отмечены занятые или непроходимые клетки.':buildBlockedText[verdict];
const buildHintText=(verdict,mixed,preliminary=false)=>{const text=buildWarning(verdict,mixed)||(preliminary?'ЛКМ: запланировать; место проверится после разведки':'ЛКМ по свободному месту');return mixed?text:text+' · Esc отмена';};
const crewHelp='На одну жилу достаточно трёх рабочих. Каждый следующий увеличит время рейса всех ваших рабочих на этой жиле на 1 с.';
const reserveHelp=cost=>`Один раз за матч штаб пополнит запас до ${cost} соли, если 25 с у вас нет ни рабочих, ни заказов на них, а соли меньше ${cost}. Для нового рабочего нужно свободное место.`;
const label={siphon:"ЛКМ по свободной жиле у Истока · Esc отмена",dismantle:'ЛКМ по своей готовой оплаченной постройке · Esc отмена',relocate:'ЛКМ по свободной точке на прямой',patrol:'ЛКМ по полю или радару · маршрут туда и обратно',move:'ЛКМ по точке · Shift добавит в очередь',assault:'ЛКМ по точке или цели · Shift добавит в очередь',attack:'ЛКМ по противнику · Shift добавит в очередь',mine:'ЛКМ по жиле · Esc отмена',support:'ЛКМ по своему юниту или готовой постройке · Esc отмена',ping:'ЛКМ по точке на поле или миникарте · Esc отмена',rally:'ЛКМ по полю или радару · видимая жила для рабочих'};
const pingChoices=[
 {id:'plain',glyph:'ping',title:'Метка',key:'P'},
 {id:'attack',glyph:'attack',title:'Атакую',key:'Q',wire:'attack'},
 {id:'defend',glyph:'guard',title:'Защищаю',key:'W',wire:'defend'},
 {id:'help',glyph:'help',title:'Помощь',key:'R',wire:'help'}
];
const findPingChoice=id=>pingChoices.find(choice=>choice.id===id);
function choosePingMode(current,id){
 if(id!==undefined)return current?.op==='ping'&&findPingChoice(id)?{op:'ping',signal:id}:current;
 return current?.op==='ping'&&(!current.signal||current.signal==='plain')?null:{op:'ping',signal:'plain'};
}
function pingOrder(point,current,typed){
 const cmd={op:'ping',x:point.x,y:point.y};
 const wire=typed&&findPingChoice(current?.signal)?.wire;
 if(wire)cmd.kind=wire;
 return cmd;
}
const guides=[
 {title:'Выберите рабочих',text:'Нажмите «Рабочие» слева внизу или выделите рабочих рамкой.',touch:'Коснитесь «Рабочие» внизу или своего рабочего у штаба.',kind:'worker'},
 {title:'Укажите жилу',text:'Щёлкните правой кнопкой по янтарной жиле.',touch:'Нажмите «Нюхать соль», затем коснитесь янтарной жилы.',kind:'ore'},
 {title:'Постройте цех',text:'Нажмите «Строить» → «Цех», затем щёлкните по свободной видимой клетке у штаба.',touch:'«Строить» → «Цех». Коснитесь свободной видимой клетки у штаба.',kind:'yard'},
 {title:'Займите точку контроля',text:'Щёлкните правой кнопкой по ромбу на миникарте. Оставьте разведчика в круге точки контроля.',touch:'Нажмите «Приказ» и коснитесь ромба на миникарте. Оставьте разведчика в круге точки контроля.',kind:'relay'},
];
const safe=x=>String(x??'').replace(/[&<>"']/g,y=>({'&':'&amp;','<':'&lt;','>':'&gt;','"':'&quot;',"'":'&#39;'}[y]));
// Shared live technology/specialization metadata comes from StandardRules.
// Old saved rules have Upgrade/Unlock only; those remain a compatible fallback.
export function researchTooltipData(entry,key,status,display,extra=''){
 const refs=Array.isArray(entry.affected)?entry.affected:[entry.upgrade,entry.unlock].filter(Boolean).map(kind=>({kind}));
 const affected=[],seen=new Set();
 for(const r of refs.slice(0,18)){
  if(!r||typeof r.kind!=='string'||! /^[a-z_]+$/.test(r.kind)||r.mod!==undefined&&(typeof r.mod!=='string'||! /^[a-z_]+$/.test(r.mod)))continue;
  const id=r.kind+':'+(r.mod||'');if(seen.has(id))continue;seen.add(id);
  const label=String(display(r.kind,r.mod)||r.kind),base=String(display(r.kind)||r.kind);
  affected.push({kind:r.kind,...(r.mod?{mod:r.mod}:{}),name:label,...(label!==base?{aliases:[base]}:{})});
 }
 const num=v=>Number.isFinite(v)?v.toLocaleString('ru-RU'):'—';
 const meta=[entry.cost===0?'Бесплатно':`${num(entry.cost)} соли`,entry.seconds===0?'Сразу':`${num(entry.seconds)} с`].join(' · ');
 return {title:String(entry.name||''),key:key||'',meta,body:String(entry.desc||''),extra,status:status||'',affected};
}
export function researchDescriptionMarkup(body,affected){
 // Never inject strings from the rules into HTML. Highlight the matching
 // word (including common Russian inflections), not the entire sentence.
 const names=affected.flatMap(a=>[a.name,...(a.aliases||[])]).filter(x=>typeof x==='string').map(x=>x.toLocaleLowerCase('ru-RU'));
 const terms=names.map(n=>({word:n,stem:n.replace(/[аяоеьй]$/u,'')}));
 const ending=/^(?:|а|я|у|ю|е|о|и|ы|ов|ев|ей|ем|ом|ам|ям|ах|ях|ами|ями|ью|ей|ой|ую|ой|их|ых|им|ым)$/u;
 let last=0,out='';
 for(const m of String(body||'').matchAll(/[\p{L}]+(?:[-‑][\p{L}]+)*/gu)){
  out+=safe(body.slice(last,m.index));const word=m[0].toLocaleLowerCase('ru-RU');
  const highlight=terms.some(t=>word===t.word||t.stem.length>=2&&word.startsWith(t.stem)&&ending.test(word.slice(t.stem.length)));
  out+=highlight?`<strong>${safe(m[0])}</strong>`:safe(m[0]);last=m.index+m[0].length;
 }
 return out+safe(String(body||'').slice(last));
}
export function researchAffectedIcon(kind,faction,mod,width){
 // The deployed tumor has its own existing art sheet; a larva uses the
 // same small organic ellipse/three ridges as the live in-game body.
 if(faction==='bastion'&&width>89&&kind==='bastion_tumor')return '<span class="fc-portrait fc-actual-tumor" aria-hidden="true"></span>';
 if(faction==='bastion'&&kind==='bastion_larva')return '<svg class="fc-actual-larva" width="32" height="32" viewBox="0 0 32 32" aria-hidden="true"><ellipse cx="16" cy="17" rx="13" ry="9" fill="#344c2d" stroke="#243822" stroke-width="2"/><ellipse cx="16" cy="15" rx="11" ry="7" fill="#83a15a"/><ellipse cx="10.5" cy="15" rx="2.5" ry="5" fill="#adc878"/><ellipse cx="16" cy="15" rx="2.5" ry="5.5" fill="#b7ce80"/><ellipse cx="21.5" cy="15" rx="2.5" ry="4.4" fill="#9cb76a"/><circle cx="7.5" cy="14" r="1" fill="#c5dc92"/></svg>';
 return hullPortrait(kind,faction,mod,width)||icon(kind);
}
const clamp=(x,a,b)=>Math.max(a,Math.min(x,b));
const later=(fn,ms)=>setTimeout(fn,ms);
const storage={get(k){try{return localStorage.getItem('contour-v2-game-'+k);}catch{return null;}},set(k,v){try{localStorage.setItem('contour-v2-game-'+k,v);}catch{}}};
// Local numbered groups follow a seat, never its credentials. Keep a small
// bounded history because several rooms/tabs can share the same LAN origin.
const groupBookKey='contour-control-groups-v1';
const selectionKey='contour-live-selection-v1';
function groupScope(s){
 return s?.phase==='game'&&!s.disposition&&/^[ABCDEFGHJKLMNPQRSTUVWXYZ23456789]{6}$/.test(s.code)&&
  Number.isSafeInteger(s.round)&&s.round>0&&Number.isSafeInteger(s.you)&&s.you>0 ? `${s.code}:${s.round}:${s.you}`:null;
}
function readSelection(s){
 try{const entry=JSON.parse(sessionStorage.getItem(selectionKey));return entry?.scope===groupScope(s)&&Array.isArray(entry.ids)?entry.ids.filter(id=>Number.isSafeInteger(id)&&id>0).slice(0,256):[];}catch{return [];}
}
function storeSelection(s, ids){
 const scope=groupScope(s);if(!scope)return;
 try{sessionStorage.setItem(selectionKey,JSON.stringify({scope,ids:[...ids].slice(0,256)}));}catch{}
}
function readGroupBook(){
 try{
  const raw=localStorage.getItem(groupBookKey);
  if(!raw||raw.length>1024*1024)return [];
  const book=JSON.parse(raw);
  return Array.isArray(book)?book.slice(-8).filter(e=>e&&typeof e.scope==='string'&&Array.isArray(e.slots)&&e.slots.length===9):[];
 }catch{return [];}
}
// A fresh join is a new human session, even if a restarted server happens
// to reuse a room code and seat number. Reconnects do not call this hook.
export function forgetSeatGroups(s){
 const book=readGroupBook(),prefix=s?.code+':',suffix=':'+s?.you;
 const keep=book.filter(e=>!(e.scope.startsWith(prefix)&&e.scope.endsWith(suffix)));
 try{const entry=JSON.parse(sessionStorage.getItem(selectionKey));if(entry?.scope?.startsWith(prefix)&&entry.scope.endsWith(suffix))sessionStorage.removeItem(selectionKey);}catch{}
 if(keep.length!==book.length)try{localStorage.setItem(groupBookKey,JSON.stringify(keep));}catch{}
}
function storeGroup(scope,num,ids){
 if(!scope)return false;
 try{
  const book=readGroupBook(),slots=book.find(e=>e.scope===scope)?.slots??Array(9).fill(null);
  slots[num-1]=ids;
  const next=book.filter(e=>e.scope!==scope).slice(-7);
  next.push({scope,slots});localStorage.setItem(groupBookKey,JSON.stringify(next));return true;
 }catch{return false;}
}
const shortcut=(s)=>s?`<kbd>${safe(s)}</kbd>`:'';
const numerals=new Intl.NumberFormat('ru-RU');
const money=n=>numerals.format(n);
const placeForms=new Intl.PluralRules('ru-RU');
const placeUnit=n=>({one:'место',few:'места',many:'мест'})[placeForms.select(n)]||'места';
function orderCount(e){return e.orders?.length??e.queue?.length??0;}
export function productionLock(type,s,allowed,state,producer=[]){
 if(!allowed)return {text:'Вы не можете отдавать приказы',label:'Нет доступа'};
 const training=type==='train';
 if(training&&!producer.some(e=>e.build>=.999))return {text:'Дождитесь окончания стройки',label:'Строится'};
 if(training&&producer.every(e=>e.dismantling))return {text:'Постройка разбирается',label:'Разборка'};
 const brood=producer.some(e=>e.larvaCapacity);
 if(training&&brood&&!producer.some(e=>e.build>=.999&&!e.morph&&(e.larvae||0)>0))return {text:'Нет свободных личинок',label:'Нет личинок'};
 if(training&&!brood&&!producer.some(e=>e.build>=.999&&!e.dismantling&&orderCount(e)<5))return {text:'Очереди заполнены',label:'Очередь полна'};
 if(state.ore<(s.cost||0)){
  const deficit=money((s.cost||0)-state.ore),text=`Не хватает ${deficit} соли`;
  return {text,label:text,compact:`Ещё ${deficit} соли`};
 }
 if(training&&s.pop&&state.pop+s.pop>state.cap){
  const free=Math.max(0,state.cap-state.pop),missing=state.pop+s.pop-state.cap;
  return {text:`Нужно ${s.pop} ${placeUnit(s.pop)}, свободно ${free}. Постройте склад.`,label:`Ещё ${missing} ${placeUnit(missing)}`};
 }
 return null;
}

function clock(t){t=Math.max(0,Math.ceil(t));return`${String(Math.floor(t/60)).padStart(2,'0')}:${String(t%60).padStart(2,'0')}`;}
function sampleBuffer(size=190){
 const samples=new Float32Array(size),scratch=new Float32Array(size);let pos=0,n=0,total=0;
 return {push(value){if(n===size)total-=samples[pos];else n++;samples[pos]=value;total+=samples[pos];pos=(pos+1)%size;},
  clear(){pos=n=total=0;},average(){return n?total/n:0;},p95(){if(!n)return 0;const b=scratch.subarray(0,n);b.set(samples.subarray(0,n));b.sort();return +b[Math.floor((n-1)*.95)].toFixed(2);}};
}

const distance2=(a,b)=>(a.x-b.x)**2+(a.y-b.y)**2;
const readyWorker=(e,you)=>e.owner===you&&e.kind==='worker'&&e.hp>0&&e.build>=.999;
function homeMiningView(entities,you,isAlly){
 const base=entities.find(e=>e.kind==='hq'&&e.owner===you&&e.hp>0&&e.build>=.999);
 if(!base)return {base:null,veins:[]};
 const alliedBases=entities.filter(e=>e.kind==='hq'&&e.owner!==you&&e.hp>0&&isAlly(e.owner));
 // Neutral ore has no ownership marker. Identify nearby
 // currently visible home deposits and respect teammates' visible HQs.
 const veins=entities.filter(e=>e.kind==='ore'&&e.owner===0&&e.hp>0&&distance2(e,base)<=homeMineRadius2&&
  !alliedBases.some(h=>distance2(e,h)<=homeMineRadius2));
 veins.sort((a,b)=>distance2(a,base)-distance2(b,base)||a.id-b.id);
 return {base,veins};
}
function canSplitWorker(e,you,home){
 return !!home.base&&home.veins.length>0&&readyWorker(e,you)&&distance2(e,home.base)<=homeMineRadius2&&!e.nextOrders?.length&&
  (e.action==='idle'||e.action==='mine'&&home.veins.some(v=>v.id===e.target));
}
function distributeMiners(entities,chosen,you,home){
 const veins=home.veins,counts=veins.map(()=>0),moves=veins.map(()=>[]),free=[];
 for(const e of entities){
  if(!readyWorker(e,you))continue;
  const slot=e.action==='mine'?veins.findIndex(v=>v.id===e.target):-1;
  if(chosen.has(e.id)&&canSplitWorker(e,you,home))free.push({e,slot});
  else if(slot>=0)counts[slot]++;
 }
 // Keep active miners in place when the load is tied.
 free.sort((a,b)=>(a.slot<0)-(b.slot<0)||a.e.id-b.e.id);
 for(const {e,slot} of free){
  const min=Math.min(...counts);
  let i=slot;
  if(counts[i]!==min){
   i=counts.findIndex(n=>n===min);
   for(let j=i+1;j<counts.length;j++)if(counts[j]===min&&distance2(e,veins[j])<distance2(e,veins[i]))i=j;
   moves[i].push(e.id);
  }
  counts[i]++;
 }
 return moves;
}
function depletedHomeMines(known,home,state){
 if(!home.base||home.veins.length||!known.size)return false;
 for(const [id,p] of known){
  // A lost fog cell is not evidence that the remembered deposit is gone.
  if(state.fog?.[Math.floor(p.y)*state.w+Math.floor(p.x)]!=='2'||state.entities.some(e=>e.id===id))return false;
 }
 return true;
}

const homeContactRange2=100,contactGapMS=1550,contactGapTicks=15,contactClearMS=8000,contactRepeatMS=30000;
function homeContactMask(s,base,isEnemy){
 if(!base||base.hp<=0)return 0;
 let count=0,heavy=0;
 for(const e of s.entities){
  if((e.kind!=='guard'&&e.kind!=='heavy')||e.hp<=0||!isEnemy(e.owner))continue;
  const dx=e.x-base.x,dy=e.y-base.y;
  if(dx*dx+dy*dy>homeContactRange2||s.fog?.[Math.floor(e.y)*s.w+Math.floor(e.x)]!=='2')continue;
  count++;if(e.kind==='heavy')heavy=1;
  if(count>=2&&heavy)return 3;
 }
 return (count>=2?2:0)|heavy;
}
class HomeContact {
 constructor(){this.shownAt=-Infinity;this.latched=false;this.interrupt();}
 interrupt(){this.tick=-1;this.at=-Infinity;this.mask=0;this.clearAt=-1;}
 observe(tick,now,mask,available){
  if(tick<=this.tick)return 0;
  const continuous=tick-this.tick<=contactGapTicks&&now-this.at<=contactGapMS;
  const prior=continuous?this.mask:0;
  this.tick=tick;this.at=now;this.mask=mask;
  if(!mask){
   if(!continuous||prior||this.clearAt<0)this.clearAt=now;
   if(this.latched&&now-this.clearAt>=contactClearMS)this.latched=false;
   return 0;
  }
  this.clearAt=-1;
  const confirmed=prior&mask;
  if(!available||this.latched||!confirmed||now-this.shownAt<contactRepeatMS)return 0;
  this.latched=true;this.shownAt=now;
  return confirmed&2?2:1;
 }
}

function hasBuildSight(s,x,y,r,hqRadius,oreRadius){
 const anchored=r+hqRadius,free=r+oreRadius,anchored2=anchored*anchored,free2=free*free;
 for(let j=Math.max(0,Math.floor(y-anchored)),endY=Math.min(s.h-1,Math.floor(y+anchored));j<=endY;j++){
  for(let i=Math.max(0,Math.floor(x-anchored)),endX=Math.min(s.w-1,Math.floor(x+anchored));i<=endX;i++){
   if(s.fog?.[j*s.w+i]==='2')continue;
   const dx=Math.abs(x-(i+.5)),dy=Math.abs(y-(j+.5));
   // Buildings are anchored to tile centres; ore and drones can be
   // anywhere inside a tile. Both clearance tests mirror siteInSight().
   if(dx*dx+dy*dy<anchored2)return false;
   const ex=Math.max(0,dx-.5),ey=Math.max(0,dy-.5);
   if(ex*ex+ey*ey<free2)return false;
  }
 }
 return true;
}
function buildInBounds(s,x,y,r){
 return x-r>=0&&y-r>=0&&x+r<s.w&&y+r<s.h;
}
function elevationBlocksCell(s,x,y,i,j){
 if(!s.elevation)return false;
 const level=s.elevation[Math.floor(y)*s.w+Math.floor(x)];
 return (level!=='l'&&level!=='h')||s.elevation[j*s.w+i]!==level;
}
export function flatBuildElevation(s,x,y,r){
 if(!s.elevation)return true;
 if(!buildInBounds(s,x,y,r))return false;
 for(let j=Math.floor(y-r);j<=Math.floor(y+r);j++)
  for(let i=Math.floor(x-r);i<=Math.floor(x+r);i++)
   if(circleCoversCell(x,y,r,i,j)&&elevationBlocksCell(s,x,y,i,j))return false;
 return true;
}
export function knownTerrainCell(s,i){
 const personal=s.terrain?.[i];
 return personal==='.'||personal==='#'?personal:s.publicTerrain?.[i]??personal;
}
export function publicDepositMarker(s,p,reach){
 if(!s?.publicTerrain||!Array.isArray(s.deposits))return -1;
 let best=-1,dd=reach*reach;
 for(let i=0;i<s.deposits.length;i++){const d=s.deposits[i],n=(p.x-d.x)**2+(p.y-d.y)**2;if(n<dd){dd=n;best=i;}}
 return best;
}
export function depositMemoryText(s,i){
 const d=s.deposits?.[i],n=s.oreMemory?.[i];
 if(!d||!Number.isInteger(n)||n<0)return 'Запас неизвестен · нужна разведка';
 const visible=s.fog?.[Math.floor(d.y)*s.w+Math.floor(d.x)]==='2';
 return (visible?'Осталось соли: ':'При последней разведке: ')+money(n)+(n===0?' · жила исчерпана':'');
}
function buildGroundFits(s,x,y,r){
 const r2=r*r;
 for(let j=Math.floor(y-r),endY=Math.floor(y+r);j<=endY;j++){
  for(let i=Math.floor(x-r),endX=Math.floor(x+r);i<=endX;i++){
   if(knownTerrainCell(s,j*s.w+i)==='.')continue;
   const dx=Math.max(0,i-x,x-i-1),dy=Math.max(0,j-y,y-j-1);
   if(dx*dx+dy*dy<r2)return false;
  }
 }
 return true;
}
function movableBuildOccupant(e,you,selected){
 return e.owner===you&&mobiles.has(e.kind)&&(selected.has(e.id)||e.action==='idle'&&!e.cargo&&!e.nextOrders?.length);
}
let slimeKey='',slimeSize=0,slimeMask=null;
function forbiddenCells(s){
 const raw=s.forbiddenBuild||'',n=s.w*s.h;
 if(!raw){slimeKey='';slimeMask=null;return null;}
 if(raw===slimeKey&&n===slimeSize)return slimeMask;
 slimeKey=raw;slimeSize=n;const cells=slimeMask=new Uint8Array(n);
 for(const run of raw.split(';')){
  if(!run)continue;const [a,len]=run.split(',').map(Number);
  if(Number.isSafeInteger(a)&&Number.isSafeInteger(len)&&a>=0&&len>0&&a+len<=n)cells.fill(1,a,a+len);
 }
 return cells;
}
export function forbiddenSlimeAt(s,x,y,r){
 const cells=forbiddenCells(s);if(!cells)return false;
 for(let j=Math.max(0,Math.floor(y-r));j<=Math.min(s.h-1,Math.floor(y+r));j++)
  for(let i=Math.max(0,Math.floor(x-r));i<=Math.min(s.w-1,Math.floor(x+r));i++)
   if(cells[j*s.w+i]&&s.fog?.[j*s.w+i]==='2'&&circleCoversCell(x,y,r,i,j))return true;
 return false;
}
let occupancyKey=null,occupancySize=0,occupancyMask=null;
function blockedBuildCells(s){
 const raw=s.buildBlocked,n=s.w*s.h;
 if(s.w<=89||typeof raw!=='string')return null;
 if(raw===occupancyKey&&n===occupancySize)return occupancyMask;
 occupancyKey=raw;occupancySize=n;const result=occupancyMask=new Uint8Array(n);
 for(const run of raw.split(';')){
  if(!run)continue;const [a,len]=run.split(',').map(Number);
  if(Number.isSafeInteger(a)&&Number.isSafeInteger(len)&&a>=0&&len>0&&a+len<=n)result.fill(1,a,a+len);
 }
 return result;
}
// Exact own paid target. A helper is not a fresh placement and is allowed
// before cost/footprint checks, matching the server's ordinary build command.
export function hasPaidBuild(s,kind,you,x,y){
 if(s?.w<=89||!you||!buildKinds.includes(kind))return false;
 const any=x===undefined&&y===undefined;
 const same=o=>any||Math.floor(o.x)===Math.floor(x)&&Math.floor(o.y)===Math.floor(y);
 const planned=o=>o?.op==='build'&&o.kind===kind&&same(o);
 return s.entities.some(e=>e.owner===you&&e.hp>0&&
  (e.kind===kind&&e.build<1&&same(e)||planned(e.plan)||e.nextOrders?.some(planned)));
}
export function buildPlacement(s,x,y,kind,rules,objectives,you=0,selected=new Set()){
 const planned=s.w>89, occupied=blockedBuildCells(s);
 if(hasPaidBuild(s,kind,you,x,y))return 'open';
 const frame=radius(kind,rules),foundation=frame+.18;
 const hqRadius=rules?.kinds?.hq?.radius||1.25,oreRadius=rules?.kinds?.ore?.radius||.71;
 if(!buildInBounds(s,x,y,foundation))return 'blocked';
 if(!flatBuildElevation(s,x,y,foundation))return 'slope';
 if(planned){
  if(!s.publicTerrain)for(let j=Math.floor(y-foundation);j<=Math.floor(y+foundation);j++)for(let i=Math.floor(x-foundation);i<=Math.floor(x+foundation);i++){
   if(circleCoversCell(x,y,foundation,i,j)&&s.fog?.[j*s.w+i]==='0')return 'unseenSite';
  }
 }else if(!hasBuildSight(s,x,y,foundation,hqRadius,oreRadius))return 'unseenSite';
 if(forbiddenSlimeAt(s,x,y,foundation))return 'slime';
 if(!buildGroundFits(s,x,y,foundation))return 'blocked';
 if(occupied){
  for(let j=Math.floor(y-foundation);j<=Math.floor(y+foundation);j++)for(let i=Math.floor(x-foundation);i<=Math.floor(x+foundation);i++)
   if(occupied[j*s.w+i]&&circleCoversCell(x,y,foundation,i,j))return 'blocked';
 }
 const reach=frame+.65,clearance=buildApproachRadius;
 const solids=[];
 for(const e of s.entities){
  if(e.hp<=0||e.kind==='relay'||e.kind==='bastion_carrier'||planned&&movableBuildOccupant(e,you,selected)||occupied&&!mobiles.has(e.kind)&&!isBroodBody(e))continue;
  const dx=x-e.x,dy=y-e.y,d2=dx*dx+dy*dy,er=radius(e.kind,rules);
  const footprint=foundation+er;
  if(d2<footprint*footprint)return 'blocked';
  if(mobiles.has(e.kind))continue;
  const dr=clearance+er,max=reach+dr;
  if(d2<max*max)solids.push({x:e.x,y:e.y,r2:dr*dr});
 }
 // Retained public waypoints, not hidden relay state or ownership.
 const relayMargin=foundation+radius('relay',rules)+.85;
 for(const e of objectives){
  const dx=x-e.x,dy=y-e.y;
  if(dx*dx+dy*dy<relayMargin*relayMargin)return 'relay';
 }
 if(planned){
  if(!occupied&&(s.placementBlocks||[]).some(e=>(e.x-x)**2+(e.y-y)**2<(foundation+e.radius)**2))return 'blocked';
  return 'open'; // approach and final occupancy are checked on arrival
 }
 let open=0,unknown=0;
 for(const [dx,dy] of buildSpokes){
  const qx=x+dx*reach,qy=y+dy*reach;
  if(!buildInBounds(s,qx,qy,clearance))continue;
  if(!hasBuildSight(s,qx,qy,clearance,hqRadius,oreRadius)){unknown++;continue;}
  if(!buildGroundFits(s,qx,qy,clearance))continue;
  if(solids.some(e=>{
   const sx=qx-e.x,sy=qy-e.y;return sx*sx+sy*sy<e.r2;
  }))continue;
  if(++open===2)return 'open';
 }
 return open+unknown>=2?'unseenApproaches':'passage';
}

// A build position names a tile centre, but the server's physical foundation
// is a circle. Square corners that only touch the circle are not obstacles.
function circleCoversCell(x,y,r,i,j){
 const dx=Math.max(0,i-x,x-i-1),dy=Math.max(0,j-y,y-j-1);
 return dx*dx+dy*dy<r*r;
}
function collisionInBuildCell(x,y,r,block,i,j){
 const {x:bx,y:by,r:br}=block,br2=br*br,r2=r*r;
 if(!circleCoversCell(bx,by,br,i,j))return false;
 const hits=(u,v)=>(u-bx)**2+(v-by)**2<br2;
 const inCell=(u,v)=>u>=i&&u<=i+1&&v>=j&&v<=j+1;
 const px=clamp(bx,i,i+1),py=clamp(by,j,j+1);
 if((px-x)**2+(py-y)**2<=r2&&hits(px,py))return true;
 const dx=bx-x,dy=by-y,d2=dx*dx+dy*dy;
 if(d2>r2){
  const k=r/Math.sqrt(d2),qx=x+dx*k,qy=y+dy*k;
  if(inCell(qx,qy)&&hits(qx,qy))return true;
 }
 // If the nearest point of either the square or the foundation circle is
 // clipped by the other, the nearest witness lies where their edges meet.
 for(const u of [i,i+1]){
  const q=r2-(u-x)**2;
  if(q<0)continue;
  const k=Math.sqrt(q);
  if(inCell(u,y-k)&&hits(u,y-k)||inCell(u,y+k)&&hits(u,y+k))return true;
 }
 for(const v of [j,j+1]){
  const q=r2-(v-y)**2;
  if(q<0)continue;
  const k=Math.sqrt(q);
  if(inCell(x-k,v)&&hits(x-k,v)||inCell(x+k,v)&&hits(x+k,v))return true;
 }
 return false;
}
export function buildCells(s,x,y,kind,rules,objectives,you=0,selected=new Set()){
 const planned=s.w>89;
 const r=radius(kind,rules)+.18,obstacles=[],cells=[],deny=forbiddenCells(s),occupied=blockedBuildCells(s),shared=hasPaidBuild(s,kind,you,x,y);
 const seen=(i,j)=>s.fog?.[j*s.w+i]==='2';
 const add=(bx,by,br)=>{
  if((bx-x)**2+(by-y)**2<(r+br)**2)obstacles.push({x:bx,y:by,r:br});
 };
 for(const e of s.entities){
  if(e.hp<=0||e.kind==='relay'||e.kind==='bastion_carrier'||planned&&movableBuildOccupant(e,you,selected)||!seen(Math.floor(e.x),Math.floor(e.y))&&e.owner!==you||occupied&&!mobiles.has(e.kind)&&!isBroodBody(e))continue;
  // wirePos floors each axis to .01. A starting HQ is not necessarily
  // centred: only buildings placed by the build command are exact.
  const anchored=e.kind!=='hq'&&buildings.has(e.kind);
  add(e.x,e.y,radius(e.kind,rules)-(anchored?0:buildWireUncertainty));
 }
 if(planned&&!occupied)for(const e of s.placementBlocks||[])add(e.x,e.y,e.radius);
 // The exclusion zone is public, but diagonal station coordinates are
 // also floored. Do not mark a cell that only grazes the wire position.
 for(const e of objectives)add(e.x,e.y,radius('relay',rules)+.85-buildWireUncertainty);
 for(let j=Math.floor(y-r);j<=Math.floor(y+r);j++){
  for(let i=Math.floor(x-r);i<=Math.floor(x+r);i++){
   if(!circleCoversCell(x,y,r,i,j))continue;
   if(shared){cells.push({x:i,y:j,blocked:false,unknown:false});continue;}
   const outside=i<0||j<0||i>=s.w||j>=s.h;
   const unknown=!outside&&(planned&&!s.publicTerrain?s.fog?.[j*s.w+i]==='0':!seen(i,j));
   const heightBlocked=!outside&&elevationBlocksCell(s,x,y,i,j);
   const blocked=outside||heightBlocked||planned&&unknown&&!s.publicTerrain||!outside&&!!occupied?.[j*s.w+i]||(!unknown||!!s.publicTerrain)&&(knownTerrainCell(s,j*s.w+i)==='#'||seen(i,j)&&!!deny?.[j*s.w+i]||obstacles.some(e=>collisionInBuildCell(x,y,r,e,i,j)));
   cells.push({x:i,y:j,blocked,unknown});
  }
 }
 return cells;
}
function buildMixed(verdict,cells,w,h){
 return verdict==='unseenSite'&&cells.some(c=>c.unknown)&&cells.some(c=>c.blocked&&!c.unknown&&c.x>=0&&c.y>=0&&c.x<w&&c.y<h);
}

import {frameMetric} from './metrics.js';
// Pointer capture does not imply the owner released over the actual world.
export function worldReleaseAllowed(event,surface,hitTest){
 return event.type!=='pointercancel'&&hitTest(event.clientX,event.clientY)===surface;
}
// An empty ordinary click/box/F2 keeps the active selection rather than
// closing its production panel or replacing it with an empty set.
export function worldSelectionTargets(ids,arena=false){return ids.length||arena?ids:null;}
export function combatSelectionTargets(entities,owner,arena=false){
 return worldSelectionTargets([...entities].filter(e=>e.owner===owner&&mobiles.has(e.kind)&&e.kind!=='worker'&&e.kind!=='bastion_carrier'&&e.hp>0&&e.build>=.999).map(e=>e.id),arena);
}
export function selectKindCards(entities,woundTier){
 const seen=new Map();
 for(const e of entities){
  const g=seen.get(e.kind)||{e,n:0,own:null};g.n++;
  if(woundTier(e)>=0)g.own=e;
  seen.set(e.kind,g);
 }
 return [...seen.values()];
}
export function hudQueuedOrders(b){
 // The producer snapshot is authoritative. Each paid job has its own ID
 // and progress, including the later independent Ostov jobs. Older
 // snapshots only have queue kinds and progress of the first ordinary job.
 return b.orders||b.queue?.map((kind,i)=>({kind,progress:i?0:b.progress}))||[];
}
export function hudEscapeAction({queueOpen,mode,touchOrders,buildMenu,selected,defeated,arena=false}){
 if(queueOpen)return 'orders';
 if(mode||touchOrders)return 'cancel-mode';
 if(buildMenu)return 'close-build';
 if(selected)return arena?'legacy-clear':'keep';
 return defeated?'keep':'menu';
}
export function mountGame(root,{rules,snap,send,leave,notice,disposition=null,color=fallback}){
 const arena=!!snap.skirmish, teamArena=!!snap.skirmish?.teams;
 const host=document.createElement('section');host.className='match-game';if(arena)host.dataset.arena='';host.dataset.game='';host.setAttribute('aria-label','Боевой экран игры '+TITLE);
 const flag=snap.players?.find(p=>p.id===snap.you)?.faction,flagName=rules.factions?.find(f=>f.id===flag)?.name;
 host.innerHTML=`
  <canvas class="game-scene" tabindex="0" aria-label="Игровое поле. Выделите юнит щелчком или группу рамкой. Правая кнопка отдаёт приказ."></canvas>
  <div class="game-mesh" aria-hidden="true"></div>
  <div class="game-entity-tip" data-entity-tip hidden></div>
  <div class="game-purchase-tip" data-purchase-tip aria-hidden="true" hidden><strong></strong><b></b><span></span><small></small><em></em><div class="game-purchase-affected" hidden></div></div>
  <header class="game-top">
   <div class="game-mission"><span class="game-mission-emblem" aria-hidden="true">${crest(flag,26)||icon('relay')}</span><div><span class="game-overline">${safe(arena?TITLE.toUpperCase():'ВЫ')} <i></i> ${safe(arena?'СТЫЧКА':flagName?.toUpperCase()||'ОПЕРАЦИЯ')}</span><h2 data-field="map">Плато</h2></div></div>
   <div class="game-economy" aria-label="${arena?'Время боя':'Ресурсы и время'}">
    <div title="Соль для строительства, производства и исследований" class="game-stat game-stat--ore">${icon('oreUI')}<div><span class="game-overline">СОЛЬ</span><b data-field="ore">0</b></div><span class="game-ore-rate" title="Доставка соли за последние 20 игровых секунд в пересчёте на минуту. Траты и возвраты не входят в расчёт."><span>Доставка/мин</span><strong data-field="mining-rate">—</strong></span></div>
    <div title="Занятые места, включая оплаченные заказы, и общий лимит" class="game-stat">${icon('pop')}<div><span class="game-overline">МЕСТА</span><b data-field="population">0<small> / 0</small></b></div></div>
    <div title="Время до конца матча" class="game-stat game-stat--time">${icon('clock')}<div><span class="game-overline">ДО КОНЦА</span><b data-field="timer">00:00</b></div></div>
   </div>
   <div class="game-tools">
    ${arena?'':`<button type="button" class="game-pause-vote" data-action="pause-vote" hidden><strong data-pause-title>Пауза</strong><small data-pause-detail aria-live="polite"></small></button>`}
    <button type="button" class="game-idle-workers" data-action="idle-workers" aria-keyshortcuts="Z Shift+Z" title="Z или клик выбирает следующего свободного рабочего и перемещает к нему камеру. Shift + Z или Shift + клик выбирает всех свободных." hidden>
     ${icon('worker')}<b data-field="idle-count"></b><span><small>РАБОЧИЕ</small>Без приказа</span><kbd>Z</kbd>
    </button>
    <button class="game-small game-iconbtn" data-action="lock-camera" title="${arena?'К своему отряду':'К штабу: Home. Shift+H выделяет штаб.'}" aria-label="${arena?'К своему отряду':'К штабу'}">${icon('focus')}<kbd>Home</kbd></button>
    ${arena?'<button type="button" class="game-small game-iconbtn" data-action="all-units">Армия</button>':''}
    <button class="game-small game-iconbtn" data-action="help" title="Справка (F1)" aria-label="Справка">${icon('help')}</button>
    <button class="game-small game-iconbtn" data-action="menu" title="Параметры матча" aria-label="Параметры">${icon('menu')}</button>
   </div>
  </header>
  ${arena?'':`<nav class="game-macro" aria-label="Быстрый выбор">
   <button data-action="all-units" aria-keyshortcuts="F2" title="Вся армия с поддержкой, без рабочих (F2)">${icon('attack')}Армия</button>
   <button data-action="workers" title="Выбрать всех рабочих (J)">${icon('worker')}Рабочие</button>
   <button data-action="sites:hq" title="Выбрать все готовые главные здания. Двойной щелчок переносит камеру к базе.">${icon('hq')}Базы</button>
   <button data-action="sites:yard" title="${flag==='bastion'?'Выбрать готовые Яйцеклады. Они открывают бойцов Матки.':'Выбрать готовые здания боевого производства.'}">${icon('yard')}${flag==='bastion'?'Развитие':'Цеха'}</button>
   <small data-mouse-tip></small>
   <div class="game-iris-flow" data-iris-flow role="status" title="Темп каждой обычной стройки зависит от числа живых Ткачей. Сифоны строятся отдельно." hidden>
    <div><span>Ткачи</span><strong data-flow-workers></strong></div>
    <div><span>Стройки</span><strong data-flow-sites></strong></div>
    <div><span>Темп</span><strong data-flow-tempo></strong></div>
    <p data-flow-caption hidden></p>
   </div>
  </nav>`}
  <aside class="game-tactical" aria-label="Счёт и события">
   <section class="game-score"><button type="button" class="game-score-heading" data-action="score" aria-expanded="true" aria-controls="game-score-rows">${icon('relay')}<span><b data-field="objective-title">УДЕРЖАНИЕ ТОЧЕК</b><small data-field="objective">Точки контроля</small></span><i>${icon('chevron')}</i></button><div id="game-stations" class="game-stations" data-field="stations" role="group" aria-label="Точки контроля" hidden></div><div id="game-score-rows" class="game-score-rows" data-field="score"></div></section>
   <div class="game-feed" data-field="feed" aria-live="polite"></div>
  </aside>
  <div class="game-hint-rail">
   <div class="game-guide" data-field="guide" aria-live="polite"></div>
   <div class="game-commandhint" data-field="commandhint" role="status" hidden></div>
   ${arena?`<div class="game-commandhint game-arena-selection-help" data-field="arena-selection-help" role="status" hidden>${icon('frame')}<span>ЛКМ по пустому месту, затем «Весь отряд»</span></div>`:''}
   <div class="game-toast" data-field="toast" role="status" hidden></div>
  </div>
  <footer class="game-bottom">
   <section class="game-radar" aria-label="Миникарта">
    <div class="game-bar"><span>${icon('signal')}<strong>МИНИКАРТА</strong></span><span class="game-radar-legend" data-field="coord"><span data-field="coord-text">СЕВЕР ↑</span><button type="button" class="game-radar-threat" data-action="radar-threat" data-field="radar-threat" title="Перейти к месту тревоги" aria-label="Перейти к месту тревоги" hidden></button></span><span class="game-radar-zoom"><button type="button" data-action="zoom-out" title="Отдалить (−)" aria-label="Отдалить">−</button><button type="button" data-action="zoom-in" title="Приблизить (+)" aria-label="Приблизить">+</button></span></div>
    <div class="game-radar-content"><canvas class="game-minimap" aria-label="Миникарта. Левой кнопкой перейдите к точке, правой отдайте приказ или задайте точку сбора. Светлый контур показывает цель выбранного юнита." title="Ищите свои отряды по квадратам, союзников по кругам, видимых противников по треугольникам. Соль отмечена янтарным цветом, точки контроля обозначены ромбами. Левый щелчок переносит камеру; правый отдаёт приказ или задаёт точку сбора. Светлый контур отмечает цель выбранного юнита."></canvas></div>
    <div class="game-radar-key"><span><i></i> Жилы</span><span><i></i> Точки</span></div>
   </section>
   <section class="game-detail">
    <div class="game-bar"><span>${icon('frame')}<strong data-field="selection-title">ВЫДЕЛЕНИЕ</strong></span><span class="game-bar-right" data-field="groups"></span></div>
    <div class="game-selection" data-field="selection"></div>
   </section>
   <section class="game-orders" data-field="orders-panel">
    <div class="game-bar"><span>${icon('cursor')}<strong data-field="orders-title">ПРИКАЗЫ</strong></span><div class="game-production-tabs" data-field="production-tabs" role="tablist" aria-label="Разделы производства" hidden>
     <button type="button" id="production-units-tab" data-action="production-tab:units" role="tab" aria-selected="true" aria-controls="production-units-panel">Юниты</button>
     <button type="button" id="production-research-tab" data-action="production-tab:research" role="tab" aria-selected="false" aria-controls="production-research-panel">Исследования</button>
    </div><span class="game-bar-right" data-field="queue"></span></div>
    <div class="game-actions" data-field="actions"></div>
    <div class="factory-line" data-field="factory-line" aria-label="Очередь производства" hidden></div>
   </section>
  </footer>
  <section class="game-queue-drawer" data-field="queue-drawer" aria-label="Заказы выбранных зданий" hidden></section>
  <section class="game-disposition" data-field="disposition" aria-label="Действия после выбытия" hidden></section>
  <div class="game-diagnostics"><button type="button" class="game-touch-order" data-action="touch-order" aria-pressed="false" title="Следующее касание отдаст приказ">${icon('cursor')} Приказ</button><button type="button" data-action="perf" data-game-perf title="Частота кадров и настройки графики">ГРАФИКА</button></div>
  <div class="game-modal-slot" data-field="modal"></div>`;
 root.replaceChildren(host);
 const by=key=>host.querySelector(`[data-field="${key}"]`);
 const fields=Object.fromEntries(['map','ore','mining-rate','population','timer','objective','objective-title','score','stations','feed','guide','commandhint','arena-selection-help','toast','coord-text','radar-threat','selection-title','groups','selection','orders-title','orders-panel','production-tabs','queue','factory-line','queue-drawer','disposition','actions','modal'].map(x=>[x,by(x)]));
 const surface=host.querySelector('.game-scene'), mini=host.querySelector('.game-minimap'), perfNode=host.querySelector('[data-game-perf]');
 const colors=new Map();
 const getColor=id=>colors.get(id)||fallback(id);
 const mapSpec=arena?{name:teamArena?'Арена 2×2':'Арена Стычки'}:rules.maps.find(x=>x.id===snap.config.map);
 let objectives=mapSpec?.objectives||[];
 const stationCards=[];
 const scoreHeading=host.querySelector('[data-action="score"]');
 const touch=window.matchMedia('(pointer:coarse)').matches;
 const radar=host.querySelector('.game-radar');
 let currentTip=null,dangerUntil=0,baseUntil=0,radarThreat=null,radarIgnoreThrough=-1,radarRecovering=false;
 const camera={x:0,y:0,z:30};let cameraStarted=false,W=0,H=0,dpr=1,miniDpr=1,mw=0,mh=0,miniBoundsLast=null;
 const keys=new Set(),groups=new Map(),eventIds=new Set(),effects=[],feed=[],drawSamples=sampleBuffer(),frameSamples=sampleBuffer(),mineWarnings=new Map();
 let input=null,miniDrag=null,pointer=null,hover=null,mode=null,selected=new Set(),lastGroup=null,lastGroupAt=0,lastPick=null,lastPickAt=0;
 const entityById=new Map(),players=new Map();
 const painter=new Battlefield(surface,mini,sideColor,id=>players.get(id)?.faction,lite), entityTip=host.querySelector('[data-entity-tip]');painter.rules=rules;
 let graphics=graphicsFor(painter.lite);
 let pendingPatrol=null,undoStepPending=false;
 const latestMark=Array(9).fill(-1);
 let active=snap,you=+snap?.you||0,state=null,quality=preferredQuality(),pendingSnap=null,worldSnap=null,worldArrival=0,helpDone=arena||storage.get('guide')==='done',stage=0,guideTarget=null;
 let placementToast='';
 // Under sustained load simplify decoration and effects, not the whole field.
 const detail=createDetailGovernor();
 let toastTimer=0,frameId=0,lastFrame=0,lastMini=0,lastStats=0,lastCoord='',perf={fps:0,p95FrameMS:0,p95DrawMS:0},modal=null,oldFocus=null,lastThreat=null,touchOrders=false,scoresOpen=true,buildMenu=false,destroyed=false;
 let properties={selection:'',actions:'',queue:'',groups:'',rows:'',guide:'',feed:''};
 let woundTiles=[];
 let buildSiteSnapshot=null,buildSiteX=-1,buildSiteY=-1,buildSiteKind='',buildSiteInfo=null;
 let homeMining={base:null,veins:[]},lastWorkerView=0,splitPending=null,depletionTipShown=false;
 const idleWorkers=[],idleCount=by('idle-count'),idleButton=idleCount.closest('button');
 const seenHomeMines=new Map(),workerOrders=new Map(),homeContact=new HomeContact();
 const miningRate=new MiningRate(),miningRateLabel=fields['mining-rate'].closest('.game-ore-rate');
 let linked=true,homeCue=0,queueOpen=false,dispositionPending=false,productionTab='units',pendingContextReceipt=null;
 // Animation/effect time follows the paused match; real time is still used
 // for network activity, pointer input, frame measurements and settings.
 let pausedAt=null,pausedDuration=0,voteSending=false;
 const pauseButton=host.querySelector('[data-action="pause-vote"]');
 const gameNow=(now=performance.now())=>(pausedAt??now)-pausedDuration;
 function paintPause(){
  if(!pauseButton)return;
  const p=active?.pause;
  pauseButton.hidden=!p;
  if(!p){host.classList.remove('game--paused');return;}
  const title=p.paused?'Матч на паузе':'Пауза';
  const choice=p.paused?'Продолжить':'За паузу';
  const detail=p.required?`${choice}: ${p.votes}/${p.required}`:'Нет голосующих';
  const head=pauseButton.querySelector('[data-pause-title]'),sub=pauseButton.querySelector('[data-pause-detail]');
  if(head.textContent!==title)head.textContent=title;if(sub.textContent!==detail)sub.textContent=detail;
  pauseButton.disabled=!linked||!p.eligible||voteSending||p.voted&&p.votes<p.required;
  pauseButton.setAttribute('aria-pressed',String(p.voted));
  pauseButton.setAttribute('aria-label',`${title}. ${detail}${p.voted?' · ваш голос учтён':''}`);
  pauseButton.title=p.eligible?`${p.paused?'Продолжение':'Пауза'} по голосованию ${p.required} подключённых игроков`:'Голосуют только подключённые участники, которые ещё в матче';
  host.classList.toggle('game--paused',p.paused);
 }
 function votePause(){
  const p=active?.pause;if(!linked||!p?.eligible||voteSending||p.voted&&p.votes<p.required)return;
  const round=active.round;voteSending=true;paintPause();
  Promise.resolve().then(()=>send({op:'pause-vote',kind:p.paused?'resume':'pause',pauseRev:p.rev},round)).catch(err=>toast(err?.message||'Голос не отправлен','warning')).finally(()=>{voteSending=false;if(!destroyed)paintPause();});
 }
 let edgeScroll=storage.get('edge-scroll')!=='0',cameraSpeed=+storage.get('camera-speed')||1;
 if(!cameraRates.includes(cameraSpeed))cameraSpeed=1;
 const listeners=[];
 function listen(el,name,fn,opts){el.addEventListener(name,fn,opts);listeners.push(()=>el.removeEventListener(name,fn,opts));}
 function setText(field,value,format=String){if(properties[field]!==value){properties[field]=value;fields[field].textContent=format(value);}}
 function canChoose(){return !!state&&!state.over&&!active?.disposition&&!state.scores?.some(s=>s.id===you&&s.out);}
 function canOrder(){return canChoose()&&!active?.pause?.paused;}
 const branches={hq:['mother','queen'],yard:['hatch','flesh'],depot:['glut','stomach'],tower:['acid','spike'],node:['fungus','nerve']};
 const changes={tumors:['Опухоли','Каждые 18 с до двух отростков, которые также дают слизь'],overgrowth:['Зарастание','Видимая особая слизь мешает врагам закладывать фундаменты'],carrier:['Носитель','Летает над скалами, даёт 8 мест и обзор; не атакует'],uterus:['Утроба','12 мест и 410 HP, прежний урон сохраняется'],ridge:['Хребет','Бьёт по ряду наземных врагов. Удар задевает основную цель и до трёх других по прямой.'],stinger:['Жало','Редкий дальний выстрел с частичным пробоем брони'],mother:['Прародительница','Два Муравья растут параллельно при заказе подряд. Быстрее возвращает слизь'],queen:['Королева','+240 здоровья и огонь по врагам'],hatch:['Рассадник','Два лёгких жука растут параллельно'],flesh:['Кузница плоти','Геркулесы получают +25% здоровья, растут дольше'],glut:['Обжора','+10% при сдаче соли'],stomach:['Желудок','+5 соли за гибель юнита поблизости'],acid:['Харкатель','Кислота по площади'],spike:['Игломёт','Дальность 7, урон 42, пробивает броню'],fungus:['Грибница','Удваивает скорость роста слизи'],nerve:['Нервный узел','Сигнал о движении под туманом на слизи'],line:['Конвейер','+25% к темпу производства'],armor:['Бронецех','+12,5% здоровья новым юнитам'],gate:['Щель','Выход подкреплений']};
 function playsIris(){return !arena&&!!rules?.sites?.prism?.siphon&&players.get(you)?.faction==='prism';}
 function playsBastion(){return !!rules?.kinds?.bastion_pair&&players.get(you)?.faction==='bastion';}
 function getSpec(k,owner=you){
  const house=players.get(owner)?.faction;
  let s=(!arena&&rules.sites?.[house]?.[k])||(!arena&&rules.rosters?.[house]?.[k])||rules?.kinds?.[k];
  if(s&&state?.w>89&&s.sight)s={...s,sight:s.standardSight??s.sight};
  if(!arena&&owner===you&&state&&k==='interceptor'&&techState('interception')?.state==='complete')return {...s,speed:4.25};
  if(!arena&&owner===you&&state&&k==='observer'&&techState('deep_sight')?.state==='complete')return {...s,sight:state.w>89?11:9};
  if(s&&k==='relay'&&active?.config?.map==='pinnacle-grove')return {...s,desc:'Оставьте боевых юнитов рядом. Все четыре точки равнозначны и дают по 1 очку/с. Соперник блокирует начисление.'};
  if(s&&k==='relay'&&active?.config?.map==='dams')return {...s,desc:'Оставьте боевых юнитов рядом. Северная и Южная точки дают по 2 очка/с. Соперник блокирует начисление.'};return s||{name:compactName[k]||k,desc:'',cost:0,pop:0,hp:0,seconds:0,produces:[]};}
 function passive(s){
  if(s.shield)return 'Щит '+s.shield+(s.speed===0&&state?.w>89?' · восстанавливается после 10 с без урона и своих выстрелов':' · восстанавливается после 5 с без попаданий');
  if(s.armor)return 'Броня: '+s.armor+'';
  if(s.salvage)return 'Переплавка +'+s.salvage+' соли при уничтожении';
  return '';
 }
 function actorName(e){return !e.morph&&changes[e.mod]&&['mother','queen','hatch','flesh','uterus','ridge','stinger','fungus','nerve','tumors','overgrowth'].includes(e.mod)?changes[e.mod][0]:name(e.kind,e.owner);}
 function name(k,owner=you){return getSpec(k,owner).name||compactName[k]||k;}
 function allied(a){return a>0&&(a===you||(active?.config?.mode==='teams'&&players.get(a)?.team===players.get(you)?.team));}
 function enemy(a){return a>0&&players.has(a)&&!allied(a);}
 function teamSignals(){return !touch&&active?.config?.mode==='teams';}
 function relation(id){return id===you?0:allied(id)?1:2;}
 function sideColor(id){
  return getColor(id); // team relation is conveyed by shape; ownership by player ink
 }
 function self(e){return e&&e.owner===you;}
 let inspectedDeposit=-1;
 function picked(){return [...selected].map(id=>entityById.get(id)).filter(Boolean);}
 function own(){return picked().filter(self);}
 function producers(es=own()){return es.filter(e=>self(e)&&(e.produces||getSpec(e.kind).produces)?.length);}
 function contextProducers(){
  const es=picked();
  return es.length&&es.every(e=>self(e)&&buildings.has(e.kind)&&e.build>=.999&&(e.produces||getSpec(e.kind).produces)?.length)?es:null;
 }
 function canProduce(e,k){return (e.produces||getSpec(e.kind).produces)?.includes(k);}
 function trainChoices(es=producers()){return trainKinds.filter(k=>es.some(e=>canProduce(e,k)));}
 function personalTech(es){return (rules.technologies||[]).find(t=>t.faction===players.get(you)?.faction&&es.some(e=>e.kind===t.building));}
 function techState(id){return state.technologies?.find(v=>v.id===id);}
 function elimination(){return (state?.objective||active?.config?.objective)==='elimination';}
 function queuedMovers(){return movers().filter(e=>e.hp>0&&e.nextOrders?.length);}
 function scouts(){return own().filter(e=>e.kind==='scout'&&e.hp>0&&e.build>=.999);}
 function workers(){return own().filter(e=>e.kind==='worker'&&e.build>=.999);}
 function movers(){return own().filter(e=>mobiles.has(e.kind)&&e.build>=.999);}
 function supportTarget(e){return self(e)&&e.hp>0&&e.build>=.999&&e.kind!=='repairer';}
 function armed(e){return e.hp>0&&e.build>=.999&&(mobiles.has(e.kind)||e.kind==='tower')&&getSpec(e.kind,e.owner).damage>0;}
 function attackers(){return own().filter(armed);}
 function crew(site){return state.entities.filter(e=>self(e)&&e.kind==='worker'&&(e.action==='mine'||e.action==='mine-once')&&e.target===site.id);}
 function crewText(n){return n>idealCrew?`Каждому +${n-idealCrew} с за рейс. Разделите рабочих.`:'До 3 рабочих без задержки';}
 function stationText(e){return elimination()?'Не даёт очков в режиме «На выбывание»':e.progress>0?`${e.owner?'Перехват':'Захват'}: ${Math.round(e.progress*100)}%`:e.owner&&allied(e.owner)?'Оставьте бойца в круге для очков':'Держите бойца в круге для захвата';}
 function reserveText(e,includeReady=false){return e.reserve==='charging'?`Резерв на рабочего: ${e.reserveSec} с`:e.reserve==='spent'?'Резерв на рабочего использован':includeReady&&e.reserve==='ready'?`Резерв: 25 с без рабочих, до ${getSpec('worker').cost} соли`:'';}
 function clampCamera(){if(!state||!W||!H)return;const {w,h}=state;camera.z=clampCameraZoom(camera.z,W,H,w,h);const hw=W/2/camera.z,hh=H/2/camera.z;
  // Allow the center to reach perimeter bases without trapping the camera outside the map.
  const padX=Math.min(hw*.54,9),padY=Math.min(hh*.54,7);camera.x=hw*2>=w+2*padX?w/2:clamp(camera.x,hw-padX,w-hw+padX);camera.y=hh*2>=h+2*padY?h/2:clamp(camera.y,hh-padY,h-hh+padY);
 }
 function initial(){if(cameraStarted||!state||!W||!H)return;cameraStarted=true;camera.z=clampCameraZoom(clamp(Math.round(Math.min(W,H)*.044),23,37),W,H,state.w,state.h);const hq=[...entityById.values()].find(e=>e.kind==='hq'&&e.owner===you);if(hq){camera.x=hq.x;camera.y=hq.y+Math.min(3.35,H*.065/camera.z);}else{camera.x=state.w/2;camera.y=state.h/2;}clampCamera();}
 function resize(){
  if(document.hidden)return;
  const r=surface.getBoundingClientRect(),mr=mini.getBoundingClientRect();W=Math.max(1,r.width);H=Math.max(1,r.height);mw=Math.max(1,mr.width);mh=Math.max(1,mr.height);
  const device=window.devicePixelRatio||1,g=graphics[quality];
  dpr=fieldPixelRatio(W,H,device,g);
  miniDpr=Math.max(1,Math.min(1.5,device));
  const sw=Math.max(1,Math.round(W*dpr)),sh=Math.max(1,Math.round(H*dpr)),minW=Math.round(mw*miniDpr),minH=Math.round(mh*miniDpr);
  if(surface.width!==sw)surface.width=sw;if(surface.height!==sh)surface.height=sh;
  if(mini.width!==minW)mini.width=minW;if(mini.height!==minH)mini.height=minH;
  initial();clampCamera();lastMini=0;
 }
 function fromWorld(x,y){return {x:(x-camera.x)*camera.z+W/2,y:(y-camera.y)*camera.z+H/2};}
 function toWorld(x,y){return{x:camera.x+(x-W/2)/camera.z,y:camera.y+(y-H/2)/camera.z};}
 function inside(p){return !!state&&p.x>=0&&p.x<state.w&&p.y>=0&&p.y<state.h;}
 function point(event,el=surface){const r=el.getBoundingClientRect();return{x:event.clientX-r.left,y:event.clientY-r.top};}
 function nearby(p,can=null,relayPick=''){let best=null,dist=Infinity,overRelay=null,closest=Infinity;
  const now=gameNow(),z=camera.z;for(const m of painter.displayed.values()){
   const e=entityById.get(m.e.id);if(!e||(can&&!can(e)))continue;
   const mobile=mobiles.has(e.kind)||isBroodBody(e),r=radius(e.kind,rules),k=actorBlend(m,now,state.fog,state.w,e.owner!==you);
   const x=m.ax+(m.e.x-m.ax)*k,y=m.ay+(m.e.y-m.ay)*k,dx=p.x-x,dy=p.y-y+(buildings.has(e.kind)?r*.13:0);
   const reach=r+(mobile?7:4)/z,dd=dx*dx+dy*dy,d=dd/(reach*reach);
   if(d<=1&&d<dist){best=e;dist=d;}
   // The mast is drawn behind a drone, but its larger old hit radius can
   // win at the very same pixel. Use the interpolated hull, not the wide
   // selection halo, with at most two CSS pixels of extra tolerance.
   if(relayPick&&mobile&&d<=1&&dd<closest&&e.hp>0){
    const hull=r+Math.min(.45*r,2/z);
    if(dd<=hull*hull&&(relayPick!=='enemy'||enemy(e.owner))&&
       (self(e)||state.fog[Math.floor(x)+Math.floor(y)*state.w]==='2')){
     overRelay=e;closest=dd;
    }
   }
  }
  return best?.kind==='relay'&&overRelay?overRelay:best;
 }
 function ownInView(a,b,kind=null){
  const found=[];const now=gameNow();
  for(const e of entityById.values()){
   if(!self(e)||(kind&&e.kind!==kind))continue;
   const m=painter.displayed.get(e.id),k=m?actorBlend(m,now,null,state.w,false):1;
   const x=m?m.ax+(m.e.x-m.ax)*k:e.x,y=m?m.ay+(m.e.y-m.ay)*k:e.y;
   if(x>=a.x&&x<=b.x&&y>=a.y&&y<=b.y)found.push(e);
  }
  return found;
 }
 const snapped=p=>({x:Math.floor(p.x)+.5,y:Math.floor(p.y)+.5});
 function placement(site,kind){
  if(state===buildSiteSnapshot&&site.x===buildSiteX&&site.y===buildSiteY&&kind===buildSiteKind)return buildSiteInfo;
  buildSiteSnapshot=state;buildSiteX=site.x;buildSiteY=site.y;buildSiteKind=kind;
  const builders=new Set(workers().map(e=>e.id));
  const verdict=buildPlacement(state,site.x,site.y,kind,rules,objectives,you,builders),cells=buildCells(state,site.x,site.y,kind,rules,objectives,you,builders);
  buildSiteInfo={verdict,cells,mixed:buildMixed(verdict,cells,state.w,state.h),preliminary:!!state.publicTerrain&&cells.some(c=>c.unknown)};
  return buildSiteInfo;
 }
 function refreshBuildHint(){
  if(!mode?.kind)return;
  if(placementToast&&placementToast!==buildWarning(hover?.placement,hover?.mixed))clearPlacementToast();
  const node=fields.commandhint.lastElementChild,text=buildHintText(hover?.placement,hover?.mixed,hover?.preliminary);
  if(node?.tagName==='SPAN'&&node.textContent!==text)node.textContent=text;
 }
 function refreshHover(){
  const p=pointer&&state?toWorld(pointer.x,pointer.y):null;
  if(!p||!inside(p)){hover=null;hideEntityTip();if(mode?.kind)refreshBuildHint();return;}
  if(mode?.kind){
   const site=snapped(p),{verdict,cells,mixed,preliminary}=placement(site,mode.kind);
   hover={point:site,placement:verdict,cells,mixed,preliminary};
   refreshBuildHint();hideEntityTip();return;
  }
  hover={point:p,entity:nearby(p,null,'mobile'),deposit:publicDepositMarker(state,p,radius('ore',rules)+4/camera.z),valid:null};paintEntityTip();
 }
 function hideEntityTip(){entityTip.hidden=true;currentTip=null;}
 function paintEntityTip(){const e=hover?.entity;if(mode||input||!pointer||W<700){hideEntityTip();return;}
  if(!e){
   const i=hover?.deposit??-1;if(i<0){hideEntityTip();return;}
   const detail=depositMemoryText(state,i),id='deposit:'+i+':'+detail;
   if(currentTip!==id){currentTip=id;entityTip.style.setProperty('--tip-ink','#ffdc9a');entityTip.innerHTML='<strong>Жила соли</strong><span>'+safe(detail)+'</span>';}
   entityTip.hidden=false;entityTip.style.left=clamp(pointer.x+(pointer.x>W-210?-183:17),8,W-170)+'px';entityTip.style.top=clamp(pointer.y+19,72,H-172)+'px';return;
  }
  let sub='',note='',warning=false;
  if(e.kind==='ore'){
   const n=crew(e).length;warning=n>idealCrew;sub=`Ваши рабочие: ${n}/${idealCrew} · ЛКМ — остаток`;
   note=warning?`Каждому +${n-idealCrew} с за рейс. Переведите лишних на другую жилу.`:workers().length?'ПКМ: нюхать соль':'До 3 рабочих без задержки';
  }else if(e.kind==='relay'){sub=stationText(e);if(attackers().length)note='ПКМ · занять точку контроля';}
  else if(self(e)&&buildKinds.includes(e.kind)&&e.build<.999&&workers().length)sub='ПКМ · достроить объект';
  else if(e.owner>0&&!allied(e.owner)&&attackers().length)sub='ПКМ · атаковать';
  else {sub=players.get(e.owner)?.name||'';if(self(e)&&e.kind==='hq')note=reserveText(e,true);}
  if(e.owner&&mobiles.has(e.kind)){
    const info=getSpec(e.kind,e.owner);
    if(info.shield)note='Щит '+(e.shield||0)+' / '+info.shield;
    else if(info.armor||info.salvage)note=passive(info);
   }
   const id=[e.id,sub,note].join(':');if(currentTip!==id){currentTip=id;entityTip.style.setProperty('--tip-ink',e.kind==='ore'?'#ffdc9a':sideColor(e.owner));entityTip.innerHTML=`<strong>${safe(changes[e.mod]?.[0]||name(e.kind,e.owner))}</strong>${sub?`<span>${safe(sub)}</span>`:''}${note?`<span${warning?' class="game-caution"':''}>${safe(note)}</span>`:''}`;}
  entityTip.hidden=false;entityTip.style.left=clamp(pointer.x+(pointer.x>W-210?-183:17),8,W-170)+'px';entityTip.style.top=clamp(pointer.y+19,72,H-172)+'px';
 }

 function smoothFocus(x,y){camera.x=x;camera.y=y;clampCamera();refreshHover();}
 function zoomAt(scale,p={x:W/2,y:H/2}){if(!state||!W||!H)return;clampCamera();const a=toWorld(p.x,p.y);camera.z=clampCameraZoom(camera.z*scale,W,H,state.w,state.h);const b=toWorld(p.x,p.y);camera.x+=a.x-b.x;camera.y+=a.y-b.y;clampCamera();refreshHover();}
 function focusHQ(select=false){const e=[...entityById.values()].find(e=>self(e)&&e.kind==='hq');if(arena){const units=[...entityById.values()].filter(e=>self(e)&&e.hp>0&&mobiles.has(e.kind));if(units.length){smoothFocus(units.reduce((sum,u)=>sum+u.x,0)/units.length,units.reduce((sum,u)=>sum+u.y,0)/units.length);if(select)changeSelection(units.map(u=>u.id));}return;}if(!e){toast('Штаб потерян','warning');return;}smoothFocus(e.x,e.y+2.25);if(select)changeSelection([e.id]);}
 function hideHomeCue(){
  if(!homeCue)return;
  homeCue=0;clearTimeout(toastTimer);fields.toast.hidden=true;delete fields.toast.dataset.cue;
 }
 function clearPlacementToast(){
  if(!placementToast)return;
  placementToast='';clearTimeout(toastTimer);fields.toast.hidden=true;
 }
 function toast(text,style='info',cue=0,ms=3200){
  if(!text||destroyed)return;
  placementToast='';clearTimeout(toastTimer);
  if(cue)fields.toast.dataset.cue='home-contact';else if(homeCue)delete fields.toast.dataset.cue;
  homeCue=cue;fields.toast.dataset.style=style;if(fields.toast.textContent!==text)fields.toast.textContent=text;fields.toast.hidden=false;
  toastTimer=later(()=>{placementToast='';if(homeCue)hideHomeCue();else fields.toast.hidden=true;},ms);
 }
 function takeContextReceipt(ticket){
  if(!ticket||pendingContextReceipt!==ticket)return false;
  const i=effects.indexOf(ticket.effect);if(i>=0)effects.splice(i,1);
  pendingContextReceipt=null;return true;
 }
 function clearContextReceipt(){
  takeContextReceipt(pendingContextReceipt);
  if(fields.toast.dataset.style==='receipt'&&!fields.toast.hidden){
   clearTimeout(toastTimer);fields.toast.hidden=true;
  }
 }
 function normalToastAvailable(){return fields.toast.hidden||fields.toast.dataset.style==='receipt';}
 function interruptHomeContact(){homeContact.interrupt();hideHomeCue();}
 function clearMiningRate(){miningRate.reset();setText('mining-rate',null,()=>'—');}
 function updateMiningRate(s){
  const ownScore=s.scores?.find(row=>row.id===you);
  miningRateLabel.hidden=Boolean(active.disposition||s.over||ownScore?.out);
  if(!linked||miningRateLabel.hidden||!ownScore){clearMiningRate();return;}
  const value=miningRate.observe(s.tick,ownScore.mined===undefined?0:ownScore.mined,gameNow());
  setText('mining-rate',value,n=>n===null?'—':money(n));
 }
 function liveRadarThreat(now){
  const tip=radarThreat;
  return linked&&canChoose()&&tip&&now<tip.until&&(state.tick-tip.tick)*100<threatLifetime?tip:null;
 }
 function paintRadarHeader(now){
  if(!state)return;
  const alarm=!!liveRadarThreat(now),coords=fields['coord-text'],button=fields['radar-threat'];
  const text=alarm?'ТРЕВОГА':`X${String(Math.round(camera.x)).padStart(2,'0')} · Y${String(Math.round(camera.y)).padStart(2,'0')}`;
  if(!alarm&&!fields.toast.hidden&&fields.toast.textContent.endsWith(radarToastHint)){
   fields.toast.textContent=fields.toast.textContent.slice(0,-radarToastHint.length);
  }
  if(text===lastCoord)return;
  if(alarm===button.hidden){
   const moveFocus=!alarm&&document.activeElement===button;
   radar.classList.toggle('is-threat',alarm);
   button.hidden=!alarm;button.textContent=alarm?text:'';
   coords.hidden=alarm;coords.textContent=alarm?'':text;
   if(moveFocus)surface.focus({preventScroll:true});
  }else if(!alarm)coords.textContent=text;
  lastCoord=text;
 }
 function setLink(connected){
  if(linked===connected)return;
  linked=connected;interruptHomeContact();paintPause();
  if(!linked){
   radarThreat=null;radarRecovering=true;paintRadarHeader(gameNow());
   clearContextReceipt();clearMiningRate();refreshIdleWorkers();
  }
  if(arena)updateArenaSelection();
 }
 function urgentHomeCue(now){
  return now<baseUntil||lastThreat&&state.tick-(lastThreat.tick??state.tick)<=56;
 }
 function observeHomeContact(){
  if(!linked||modal||!canChoose()||!homeMining.base){if(homeCue)hideHomeCue();return;}
  const tick=state.tick;if(tick<=homeContact.tick)return;
  const mask=homeContactMask(state,homeMining.base,enemy);
  if(homeCue&&!(homeCue&mask))hideHomeCue();
  const now=gameNow();
  const code=homeContact.observe(tick,now,mask,normalToastAvailable()&&!mode&&!input&&!buildMenu&&!splitPending&&!urgentHomeCue(now));
  if(code)toast((code===2?'Группа у штаба':'Осадная машина у штаба')+' · Пробел к базе','info',code);
 }
 function checkMineWarnings(){
  const now=performance.now();
  for(const [id,pending] of mineWarnings){
   const site=entityById.get(id);
   if(now>pending.until||site?.kind!=='ore'){mineWarnings.delete(id);continue;}
   if(!pending.accepted)continue;
   const assigned=crew(site);
   if(assigned.length<=idealCrew||!assigned.some(e=>pending.added.has(e.id)))continue;
   mineWarnings.delete(id);
   toast(`Жила перегружена: всем вашим рабочим +${assigned.length-idealCrew} с за рейс. Переведите лишних на другую жилу.`,'warning');
  }
 }
 function selectAllUnits(){
  if(!canChoose())return;
  const ids=combatSelectionTargets(entityById.values(),you,arena);
  if(ids)changeSelection(ids);
 }
 function changeSelection(ids,add=false,toggle=false){inspectedDeposit=-1;clearContextReceipt();if(!add)selected.clear();for(const id of ids){if(toggle&&selected.has(id))selected.delete(id);else if(entityById.has(id))selected.add(id);}storeSelection(active,selected);mode=null;buildSiteSnapshot=null;touchOrders=false;buildMenu=false;queueOpen=false;productionTab=own().some(e=>e.kind==='yard')&&playsBastion()&&rules.production?.bastion?'research':'units';if(!helpDone&&stage===0&&workers().length)stage=1;if(!helpDone&&stage===1&&playsBastion()&&own().some(e=>e.kind==='hq')&&state.entities.some(e=>self(e)&&e.kind==='worker'&&e.action==='mine'))stage=2;paintHUD();}
 function call(cmd,marker=null,quiet=false,receipt=null){
  if(!canOrder()){if(!quiet)toast(active?.pause?.paused?'Матч на паузе. Сначала проголосуйте за продолжение.':'Вы больше не можете отдавать приказы','warning');return Promise.resolve(false);}
  if(!receipt)clearContextReceipt();
  const now=performance.now(),effect=marker?{kind:receipt?'order-pending':'order',x:marker.x,y:marker.y,at:gameNow(now),ms:580}:null;
  if(effect)effects.push(effect);
  if(receipt){receipt.effect=effect;pendingContextReceipt=receipt;}
  const isPlacement=cmd.op==='build'&&!!mode?.kind&&mode.kind===cmd.kind;
  // A normal build/move/mine may already be on the wire while an older
  // snapshot still shows idle. Both G and idle selection respect this fence.
  const fence=guardedWorkerOrders.has(cmd.op)?{cmd,tick:state.tick,until:now+mineConfirmationMS,ackTick:null}:null;
  if(fence)for(const id of cmd.ids||[]){const e=entityById.get(id);if(e&&readyWorker(e,you))workerOrders.set(id,fence);}
  if(fence&&idleWorkers.length)refreshIdleWorkers();
  return Promise.resolve().then(()=>send(cmd)).then(reply=>{
   if(takeContextReceipt(receipt)&&!destroyed&&linked&&canChoose()&&!modal&&!mode&&!touchOrders&&!document.hidden){
    if(reply?.ok===true){
     const at=gameNow();
     if(marker)effects.push({kind:'order',x:marker.x,y:marker.y,at,ms:580});
     if(fields.toast.hidden&&at>=dangerUntil&&!urgentHomeCue(at))toast('Принято: '+receipt.text.toLowerCase(),'receipt',0,1250);
    }else if(fields.toast.hidden)toast('Подтверждение приказа не получено.','warning');
   }
   // Initial workers already mine. Advance only after a real, accepted player order.
   if(fence)fence.ackTick=state.tick;
   if(!quiet&&!destroyed&&!helpDone&&stage<=1&&cmd.op==='mine'){stage=2;paintGuide();}
   if(!quiet&&!destroyed&&!helpDone&&stage===3&&['move','assault'].includes(cmd.op)&&
      cmd.ids?.some(id=>entityById.get(id)?.kind==='scout')){
    if(elimination())completeGuide();
    else{
     guideTarget=objectives.find(v=>Math.hypot(v.x-cmd.x,v.y-cmd.y)<2.85)||null;
     if(guideTarget?.owner===you)completeGuide();
    }
   }
   return true;
  }).catch(err=>{
   let cleared=false;
   if(fence&&err?.serverRejected===true)for(const id of cmd.ids||[]){
    if(workerOrders.get(id)===fence){workerOrders.delete(id);cleared=true;}
   }
   if(cleared&&!destroyed){refreshIdleWorkers();if(!quiet)paintHUD();}
   if(receipt&&(!takeContextReceipt(receipt)||destroyed||!canChoose()))return false;
   if(marker&&!isPlacement&&(!receipt||err?.serverRejected===true))effects.push({kind:'bad',x:marker.x,y:marker.y,at:gameNow(),ms:680});
   if(!quiet)toast(err?.message||'Не удалось отправить приказ','warning');
   return false;
  });
 }
 function refreshWorkerOrders(){
  const now=performance.now();
  for(const [id,f] of workerOrders){
   const e=entityById.get(id);
   if(!e||now>=f.until){workerOrders.delete(id);continue;}
   if(f.ackTick===null||state.tick<=f.tick)continue;
   const cmd=f.cmd,op=cmd.op==='stop'?'idle':cmd.op==='assault'?'move':cmd.op;
   // A short move can finish between snapshots. Accept only a newer view
   // at the requested spot (walkTo uses .13 cells, plus wire rounding).
   const arrived=op==='move'&&state.tick>f.ackTick&&e.action==='idle'&&!e.nextOrders?.length&&distance2(e,cmd)<.15**2;
   const pointMine=op==='mine'&&!cmd.target&&(
    (e.action==='mine-site'||e.action==='mine-site-once')&&Math.hypot(e.dx-cmd.x,e.dy-cmd.y)<.04||
    (e.action==='mine'||e.action==='mine-once')&&(()=>{const t=entityById.get(e.target);return t?.kind==='ore'&&Math.hypot(t.x-cmd.x,t.y-cmd.y)<.04})()
   );
   if(arrived||pointMine||e.action===op&&(op!=='mine'||e.target===cmd.target))workerOrders.delete(id);
  }
 }
 function workerViewFresh(){return !!active?.pause?.paused||performance.now()-lastWorkerView<=3000;}
 function refreshIdleWorkers(){
  const before=idleWorkers.length;
  idleWorkers.length=0;
  if(linked&&canChoose()&&workerViewFresh()){
   // Between two legs of a Shift route a worker can be idle for one tick.
   for(const e of entityById.values()){
    if(e.action==='idle'&&readyWorker(e,you)&&!e.nextOrders?.length&&!workerOrders.has(e.id))idleWorkers.push(e.id);
   }
  }
  const n=idleWorkers.length;
  if(n===before)return;
  if(n&&!fields.toast.hidden&&fields.toast.textContent===noIdleText){
   clearTimeout(toastTimer);fields.toast.hidden=true;
  }
  idleButton.hidden=!n;
  idleCount.textContent=String(n);
  idleButton.setAttribute('aria-label',`Рабочих без приказа: ${n}. Клик выбирает следующего; Shift + клик выбирает всех свободных.`);
 }
 function selectIdleWorkers(all){
  if(!canChoose()||modal||input||miniDrag!=null)return;
  if(!linked||!workerViewFresh()){refreshIdleWorkers();return;}
  if(!idleWorkers.length){
   if(normalToastAvailable()&&!mode&&!touchOrders&&!urgentHomeCue(gameNow()))toast(noIdleText);
   return;
  }
  if(all){changeSelection(idleWorkers);return;}
  // A full snapshot and a delta may enumerate the same units differently.
  idleWorkers.sort((a,b)=>a-b);
  const current=selected.size===1?selected.values().next().value:null;
  const id=idleWorkers[(idleWorkers.indexOf(current)+1)%idleWorkers.length];
  const e=entityById.get(id);
  changeSelection([id]);smoothFocus(e.x,e.y+1);
 }
 function splitReason(es){
  if(splitPending)return 'Ждём ответа на предыдущий приказ';
  if(!workerViewFresh())return 'Ждём обновления матча';
  if(!homeMining.base)return 'Нужен свой штаб';
  if(!homeMining.veins.length)return 'Нужна видимая жила у штаба';
  const eligible=es.filter(e=>canSplitWorker(e,you,homeMining));
  if(!eligible.length)return 'Нужны свободные рабочие или добытчики у штаба';
  if(eligible.some(e=>workerOrders.has(e.id)))return 'Дождитесь предыдущего приказа';
  return '';
 }
 function speakCrews(veins,changed){
  const counts=veins.map(v=>crew(v).length),over=counts.some(n=>n>idealCrew);
  toast((changed?'Нюхачи по жилам · ':'Уже распределены · ')+counts.join(' + ')+(over?' · На жиле больше трёх рабочих, добыча замедлена':''),over?'warning':'info');
 }
 function endSplit(p){
  if(p!==splitPending)return false;
  clearTimeout(p.timer);splitPending=null;
  if(!destroyed)paintHUD();
  return true;
 }
 function checkSplit(){
  const p=splitPending;
  if(!p)return;
  if(!canChoose()){endSplit(p);return;}
  const still=homeMining.base?.id===p.base&&p.veins.every(v=>homeMining.veins.some(e=>e.id===v.id));
  if(!still){if(endSplit(p))toast('Нюхачи: штаб или жила больше недоступны. Проверьте добычу.','warning');return;}
  if(!p.accepted||!p.moves.every((ids,i)=>ids.every(id=>{
   const w=entityById.get(id);return self(w)&&w.action==='mine'&&w.target===p.veins[i].id;
  })))return;
  refreshWorkerOrders();
  if(endSplit(p)){
   if(!helpDone&&stage===1){stage=2;paintGuide();}
   speakCrews(p.veins,true);
  }
 }
 async function splitMines(){
  if(touch||buildMenu||mode?.kind||!canChoose())return;
  const es=workers();
  if(!es.length){toast('Выберите рабочих (J)','warning');return;}
  refreshWorkerOrders();
  const why=splitReason(es);
  if(why){toast(why,splitPending?'info':'warning');return;}
  const moves=distributeMiners(state.entities,selected,you,homeMining);
  if(!moves.some(ids=>ids.length)){
   // A deliberate G on an already split crew is a successful check, not
   // a reason to resend mine or leave the player's guide one step behind.
   if(!helpDone&&stage===1){stage=2;paintGuide();}
   speakCrews(homeMining.veins,false);return;
  }
  const p={base:homeMining.base.id,veins:homeMining.veins,moves,accepted:false,timer:0};
  splitPending=p;setMode(null);
  p.timer=later(()=>{
   if(endSplit(p))toast('Не удалось подтвердить распределение рабочих. Проверьте, кто дошёл до жил.','warning');
  },mineConfirmationMS);
  // Standard mine orders only. On failure do not retry or undo an accepted
  // batch: either action would risk resetting work or overriding a new order.
  const sent=await Promise.all(moves.map((ids,i)=>!ids.length||call({op:'mine',ids,target:p.veins[i].id},null,true)));
  if(destroyed||p!==splitPending)return;
  if(!sent.every(Boolean)){
   if(endSplit(p))toast('Нюхачи: не все приказы приняты. Проверьте добычу.','warning');
   return;
  }
  p.accepted=true;checkSplit();
 }
 function observeHomeMines(){
  homeMining=homeMiningView(state.entities,you,allied);
  for(const v of homeMining.veins){

   seenHomeMines.set(v.id,{x:v.x,y:v.y});
  }
 }
 function maybeSuggestCenter(){
  if(depletionTipShown||!canChoose()||mode||modal||buildMenu||splitPending||gameNow()<baseUntil||
    !normalToastAvailable()||!depletedHomeMines(seenHomeMines,homeMining,state))return;
  depletionTipShown=true;
  toast('У базы закончилась соль. Найдите другое месторождение.');
 }
 function order(p,forced=null,append=false,radarClick=false,contextClick=false){
  if(contextClick)clearContextReceipt();
  if(!canOrder()||!inside(p))return;
  const reportContext=contextClick&&!append&&(!forced||forced.station);
  const sendOrder=(cmd,marker=null,station=false)=>call(cmd,marker,false,reportContext&&contextReceiptNames[cmd.op]?
   {text:station?'К точке контроля':contextReceiptNames[cmd.op]}:null);
  const point={x:+p.x.toFixed(3),y:+p.y.toFixed(3)};
  const queued=append?{append:true}:{};
  if(forced?.op==='patrol'){
   if(append){toast('Патруль без очереди: отпустите Shift','warning');return;}
   const ids=scouts().map(e=>e.id);if(!ids.length){setMode(null);return;}
   if(pendingPatrol===forced)return;
   pendingPatrol=forced;
   call({op:'patrol',ids,...point},p).then(ok=>{
    if(pendingPatrol===forced)pendingPatrol=null;
    if(ok&&!destroyed&&mode===forced){setMode(null);toast('Патруль задан. S остановит разведчиков.');}
   });return;
  }
  if(forced?.op==='dismantle'){
   const ids=workers().map(e=>e.id);
   if(ids.length!==1){toast('Выберите одного Клепальщика','warning');return;}
   const b=nearby(p,e=>self(e)&&buildKinds.includes(e.kind)&&e.build>=.999);
   if(!b){toast('Выберите свою готовую оплаченную постройку','warning');return;}
   call({op:'dismantle',ids,target:b.id,...queued},p).then(ok=>{if(ok&&mode===forced)setMode(null);});return;
  }
  if(forced?.op==='siphon'){
   const v=radarClick?null:nearby(p,e=>e.kind==='ore'&&e.hp>0);
   if(!v){toast('Укажите видимую жилу рядом с Истоком','warning');return;}
   if(forbiddenSlimeAt(state,v.x,v.y,getSpec('siphon').radius)){toast('На вражеском Зарастании нельзя строить','warning');return;}
   call({op:'train',kind:'siphon',target:v.id,ids:[forced.id]},p).then(ok=>{if(ok&&mode===forced)setMode(null);});return;
  }
  if(forced?.op==='relocate'){call({op:'relocate',ids:[forced.id],...point},p).then(ok=>{if(ok)setMode(null)});return;}
  if(forced?.op==='ping'){call(pingOrder(point,forced,teamSignals()));setMode(null);return;}
  const contextual=!forced&&contextClick?contextProducers():null;
  if(forced?.op==='rally'||contextual){
   const ids=(contextual||producers().filter(e=>buildings.has(e.kind)&&e.build>=.999)).map(e=>e.id);if(!ids.length){toast('Выберите готовый штаб или цех','warning');setMode(null);return;}
   const ore=radarClick?radarOre(p):nearby(p,e=>e.kind==='ore'&&e.hp>0);
   // A rally point replaces the old one; Shift never queues it. The game
   // paints the new pennant only after the authoritative private snapshot.
   sendOrder({op:'rally',ids,...point,...(ore&&!playsIris()?{x:ore.x,y:ore.y,target:ore.id}:{})}).then(ok=>{if(ok&&forced&&mode===forced)setMode(null);});return;
  }
  if(forced?.kind){const kind=forced.kind;if(!workers().length){toast('Для стройки нужен рабочий','warning');setMode(null);return;}
   const site=snapped(p),shared=hasPaidBuild(state,kind,you,site.x,site.y),reason=locked('build',kind);
   if(reason&&!(shared&&reason.startsWith('Не хватает'))){toast(reason,'warning');setMode(null);return;}
   const {verdict,mixed}=placement(site,kind);
   if(verdict!=='open'){const text=buildWarning(verdict,mixed);toast(text,'warning');placementToast=text;return;}
   call({op:'build',ids:workers().map(e=>e.id),kind,...site,...(state.w>89?queued:{})},site).then(ok=>{if(ok&&mode===forced){buildMenu=false;setMode(null);}});return;
  }
  const moving=movers(),working=workers(),fighting=attackers();if(!moving.length&&!fighting.length){toast('Выберите своих подвижных юнитов','warning');return;}
  let op=forced?.op;
  const fieldAttack=!radarClick&&fighting.length&&(op==='attack'||op==='assault'&&!forced?.station||!op&&contextClick);
  if(!op&&!playsIris()&&contextClick&&!radarClick&&(working.some(e=>e.cargo>0)||state.w>89&&append&&working.length)){
   const drop=nearby(p,e=>self(e)&&e.build>=.999&&(e.kind==='hq'||state.w<=89&&e.kind==='depot'));
   if(drop){call({op:'deliver',ids:working.filter(e=>e.cargo>0||state.w>89&&append).map(e=>e.id),target:drop.id,...(state.w>89?queued:{})},p);return;}
  }
  const t=nearby(p,null,fieldAttack?'enemy':'');
  const depositIndex=publicDepositMarker(state,p,radarClick?3.5/Math.max(.5,(miniBoundsLast||miniBounds(mw,mh,state.w,state.h)).s):radius('ore',rules)+4/camera.z);
  const publicMine=depositIndex>=0&&state.oreMemory?.[depositIndex]!==0;
  const publicTarget=publicMine?state.deposits[depositIndex]:null;
  if(op==='support'||!op&&contextClick&&!radarClick&&supportTarget(t)&&moving.every(e=>e.kind==='repairer')){
   if(append){toast('Сопровождение без очереди: отпустите Shift','warning');return;}
   if(!supportTarget(t)){toast('Выберите своё готовое здание или свой готовый юнит, кроме Сварщика.','warning');return;}
   const ids=moving.filter(e=>e.kind==='repairer').map(e=>e.id);
   if(!ids.length){toast('Для сопровождения выберите Сварщика.','warning');return;}
   sendOrder({op:'support',ids,target:t.id},p).then(ok=>{if(ok&&forced&&mode===forced)setMode(null);});return;
  }
  let marked=t;if(!append&&!op&&self(t)&&buildKinds.includes(t.kind)&&t.build<.999&&working.length){call({op:'build',ids:working.map(e=>e.id),kind:t.kind,x:t.x,y:t.y},p);if(touchOrders){touchOrders=false;paintHUD();}return;}if(op==='attack'&&!(t&&t.owner>0&&!allied(t.owner)&&t.kind!=='relay')){toast('Выберите видимого противника','warning');return;}
  if(op==='assault'&&!arena&&!radarClick&&!forced?.station&&self(t)&&t.kind!=='relay'){
   if(append){toast('Для огня по своим отпустите Shift','warning');return;}
   const ids=fighting.filter(e=>e.id!==t.id).map(e=>e.id);
   if(!ids.length){toast('Выберите другую цель','warning');return;}
   sendOrder({op:'force-fire',ids,target:t.id},p);setMode(null);return;
  }
  if(op==='assault'&&!forced?.station&&t?.owner>0&&!allied(t.owner)&&t.kind!=='relay')op='attack';
  if(!op){if(!playsIris()&&(!append||state.w>89)&&working.length&&(t?.kind==='ore'||(!t||self(t)&&t.kind==='worker')&&(publicMine||nearby(p,e=>e.kind==='ore'))))op='mine';else if(t?.id && t.owner>0&&!allied(t.owner)&&t.kind!=='relay'&&fighting.length)op='attack';else if(t?.kind==='relay'&&fighting.length)op='assault';else op='move';}
  // A station is passable; stopping in its exact centre hides the drone inside
  // the relay artwork. Approach from the selected squad's side within the ring.
  if(!moving.length&&op!=='attack'){toast('Укажите цель в пределах дальности вышки','warning');return;}
  if(op==='assault'&&fighting.length){
   const site=objectives.find(v=>Math.hypot(v.x-p.x,v.y-p.y)<.8);
   if(site){
    const dx=fighting[0].x-site.x,dy=fighting[0].y-site.y,d=Math.hypot(dx,dy);
    if(d>.15){point.x=+(site.x+dx/d*1.25).toFixed(3);point.y=+(site.y+dy/d*1.25).toFixed(3);}
   }
  }
  if(op==='mine'){
   marked=radarClick?radarOre(p):nearby(p,e=>e.kind==='ore');
   if(!working.length){toast('Нюхать соль могут только рабочие','warning');return;}
   if(!marked&&publicTarget&&!playsIris()){
    sendOrder({op:'mine',ids:working.map(e=>e.id),x:publicTarget.x,y:publicTarget.y,...queued},publicTarget);
    if(mode)setMode(null);if(touchOrders){touchOrders=false;paintHUD();}return;
   }
   if(!marked){toast(depositIndex>=0&&state.oreMemory?.[depositIndex]===0?'Жила исчерпана':'Укажите янтарную жилу','warning');return;}
   const site=marked.id,assigned=crew(marked),already=new Set(assigned.map(e=>e.id));
   const added=new Set(working.filter(e=>!already.has(e.id)).map(e=>e.id));
   const warn=added.size>0&&assigned.length+added.size>idealCrew&&!mineWarnings.has(site);
   const pending=warn?{added,accepted:false,until:performance.now()+3600}:null;
   if(pending)mineWarnings.set(site,pending);
   sendOrder({op,ids:working.map(e=>e.id),target:site,...(state.w>89?queued:{})},p).then(ok=>{
    if(destroyed||!pending||mineWarnings.get(site)!==pending)return;
    if(!ok){mineWarnings.delete(site);return;}
    pending.accepted=true;checkMineWarnings();
   });
  }
  else if(op==='attack'){if(!fighting.length){toast('Нужны боевые юниты','warning');return;}sendOrder({op,ids:(forced?.op==='assault'&&!append&&moving.length&&!arena?moving:fighting).map(e=>e.id),target:marked.id,...queued},p);}
  else if(op==='assault'){if(!moving.length){toast('Нужны боевые юниты','warning');return;}sendOrder({op,ids:moving.map(e=>e.id),...point,...queued},p,!!forced?.station||t?.kind==='relay');}
  else {sendOrder({op:'move',ids:moving.map(e=>e.id),...point,...queued},p);}
  if(mode)setMode(null);if(touchOrders){touchOrders=false;paintHUD();}
 }
 function setMode(next){if(next&&!canOrder())return;if(next!==mode)clearPlacementToast();if(next)clearContextReceipt();mode=next;if(!next?.kind)buildSiteSnapshot=null;refreshHover();paintHUD();}
 const purchaseTip=host.querySelector('[data-purchase-tip]');
 let purchaseHover=null,purchaseFocus=null,purchaseDismissed=null,purchaseContent='';
 const purchaseTarget=node=>node instanceof Element?node.closest('[data-purchase-title]'):null;
 function refreshPurchaseTip(){
  if(purchaseHover&&!fields.actions.contains(purchaseHover))purchaseHover=null;
  if(purchaseFocus&&!fields.actions.contains(purchaseFocus))purchaseFocus=null;
  const target=purchaseHover||purchaseFocus;
  if(modal||!target||target===purchaseDismissed||target.closest('[hidden]')){
   purchaseTip.hidden=true;
   return;
  }
  const lines=['Title','Meta','Body','Extra','Status'].map(key=>target.dataset['purchase'+key]||'');
  const isResearch=target.dataset.purchaseResearch==='true',key=target.dataset.purchaseKey||'';
  let affected=[];
  if(isResearch){try{const raw=JSON.parse(target.dataset.purchaseAffected||'[]');if(Array.isArray(raw))affected=raw.slice(0,18);}catch{}}
  const content=JSON.stringify([lines,key,affected,isResearch,target.getAttribute('aria-disabled')]);
  if(content!==purchaseContent){
   purchaseContent=content;
   lines.forEach((value,i)=>{
    const line=purchaseTip.children[i];
    line.textContent=value;
    line.hidden=!value;
   });
   purchaseTip.dataset.research=String(isResearch);
   const row=purchaseTip.children[5];row.hidden=!affected.length;row.replaceChildren();
   if(isResearch){
    if(key){const shortcutLabel=document.createElement('kbd');shortcutLabel.textContent=key;purchaseTip.children[0].append(shortcutLabel);}
    purchaseTip.children[2].innerHTML=researchDescriptionMarkup(lines[2],affected);
    for(const e of affected){
     const item=document.createElement('span');item.className='game-purchase-affected-item';item.title=e.name;
     item.innerHTML=(researchAffectedIcon(e.kind,target.dataset.purchaseFaction,e.mod,state.w))+`<b>${safe(e.name)}</b>`;
     row.append(item);
    }
   }
   purchaseTip.classList.toggle('is-unavailable',target.getAttribute('aria-disabled')==='true');
  }
  if(purchaseTip.hidden)purchaseTip.hidden=false;
  const root=host.getBoundingClientRect(),card=target.getBoundingClientRect();
  const panel=fields.actions.getBoundingClientRect();
  if(card.bottom<=panel.top||card.top>=panel.bottom||card.right<=panel.left||card.left>=panel.right){purchaseTip.hidden=true;return;}
  const width=purchaseTip.offsetWidth,height=purchaseTip.offsetHeight;
  const x=clamp(card.right-root.left-width,8,Math.max(8,root.width-width-8));
  const above=card.top-root.top-height-8,below=card.bottom-root.top+8;
  const y=clamp(above>=8||isResearch?above:below,8,Math.max(8,root.height-height-8));
  purchaseTip.style.left=x+'px';
  purchaseTip.style.top=y+'px';
 }
 function dismissPurchaseTip(){
  purchaseDismissed=purchaseHover||purchaseFocus;
  purchaseTip.hidden=true;
 }
 listen(fields.actions,'pointerover',e=>{
  if(e.pointerType==='touch')return;
  const target=purchaseTarget(e.target);
  if(!target||target===purchaseTarget(e.relatedTarget))return;
  purchaseHover=target;
  purchaseDismissed=null;
  refreshPurchaseTip();
 });
 listen(fields.actions,'pointerout',e=>{
  if(e.pointerType==='touch'||purchaseTarget(e.target)!==purchaseHover||purchaseTarget(e.relatedTarget)===purchaseHover)return;
  purchaseHover=null;
  refreshPurchaseTip();
 });
 listen(fields.actions,'focusin',e=>{
  const target=purchaseTarget(e.target);
  purchaseFocus=target?.matches(':focus-visible')?target:null;
  purchaseDismissed=null;
  refreshPurchaseTip();
 });
 listen(fields.actions,'focusout',()=>{
  purchaseFocus=null;
  refreshPurchaseTip();
 });
 listen(fields.actions,'scroll',refreshPurchaseTip,true);
 listen(window,'resize',refreshPurchaseTip);
 function actionLock(type,k,producer=[]){if(active?.pause?.paused)return {text:'Матч на паузе',label:'Пауза'};return productionLock(k==='siphon'&&producer.some(e=>e.build>=.999)?'build':type,getSpec(k),canChoose(),state,producer);}
 function locked(type,k,producer=[]){return actionLock(type,k,producer)?.text||'';}
 function markActions(){host.classList.toggle('game--light',quality==='light'||quality==='minimal');host.dataset.quality=quality;host.dataset.edition=painter.lite?'lite':'full';host.classList.toggle('game--aiming',!!(mode||touchOrders));host.querySelector('[data-action="touch-order"]').setAttribute('aria-pressed',String(touchOrders));}
 const paintedResearch=new Set(["bastion:bastion_symbiosis","bastion:carrier","bastion:flesh","bastion:hatch","bastion:mother","bastion:overgrowth","bastion:queen","bastion:ridge","bastion:stinger","bastion:tumors","bastion:uterus","drift:interception","forge:armor","forge:field_repair","forge:line","prism:deep_sight","prism:gate"]);
 function researchMark(f,id){if(!paintedResearch.has(f+':'+id))return '';return `<i class="game-research-mark" data-game-research="${safe(f)}:${safe(id)}" aria-hidden="true"></i>`;}
 function button(action,symbol,title,key,{reason='',detail='',price=null,slots=0,active=false,pressed=null,purchase='',mark=''}={}){
  const shortReason=reason.startsWith('Не хватает')&&price!=null&&price>state.ore?'−'+money(price-state.ore):reason.startsWith('Очеред')?'очередь':reason.startsWith('Нужно')?'лимит':'недоступно';
  const tip=[title,detail,slots>1?`Места: ${slots}`:'',reason].filter(Boolean).join(' · ');return `<button type="button" class="game-action${active?' is-active':''}${reason?' is-unavailable':''}" data-action="${safe(action)}" ${reason?'aria-disabled="true"':''}${pressed===null?'':` aria-pressed="${pressed}"`} ${purchase||`title="${safe(tip)}" aria-label="${safe(tip)}"`}>${mark|| (action.startsWith('build:')?hullPortrait(symbol,players.get(you)?.faction)||icon(symbol):icon(symbol))}<span><b>${safe(title)}</b>${price==null?(detail?`<small>${safe(detail)}</small>`:''):`<small class="game-cost">${icon('oreUI')}${money(price)}${reason?` <em>${safe(shortReason)}</em>`:slots>1?`<span class="game-slot-cost">${icon('pop')}${slots}</span>`:''}</small>`}</span>${shortcut(key)}</button>`;
 }
 // Reconcile just the production subtree in one selection context. A
 // browser needs both the native button and its actual hit child to survive
 // a snapshot between pointerdown and pointerup.
 function productionNodeKey(node){
  return node.nodeType===1&&(node.id||node.getAttribute('data-action')||node.getAttribute('data-kind'))||'';
 }
 function matchingProductionNode(node,next){
  return node&&node.nodeName===next.nodeName&&node.namespaceURI===next.namespaceURI&&productionNodeKey(node)===productionNodeKey(next);
 }
 function patchProductionNode(node,next){
  if(node.isEqualNode(next))return;
  if(node.nodeType!==1){node.nodeValue=next.nodeValue;return;}
  const pane=node.id==='production-units-panel'||node.id==='production-research-panel';
  const keep=name=>name==='hidden'&&pane||name==='value'&&node.hasAttribute('data-research-progress');
  for(const attr of [...node.attributes])if(!keep(attr.name)&&!next.hasAttribute(attr.name))node.removeAttribute(attr.name);
  for(const attr of next.attributes)if(!keep(attr.name)&&node.getAttribute(attr.name)!==attr.value)node.setAttribute(attr.name,attr.value);
  if(!node.hasAttribute('data-research-percent'))patchProductionChildren(node,next);
 }
 function patchProductionChildren(node,next){
  let at=node.firstChild;
  for(const incoming of next.childNodes){
   if(matchingProductionNode(at,incoming)){
    patchProductionNode(at,incoming);at=at.nextSibling;continue;
   }
   // Only a structurally new action may move or replace a keyed control.
   let same=null;
   if(productionNodeKey(incoming))for(let later=at?.nextSibling;later;later=later.nextSibling){
    if(matchingProductionNode(later,incoming)){same=later;break;}
   }
   if(same){node.insertBefore(same,at);patchProductionNode(same,incoming);}
   else node.insertBefore(incoming.cloneNode(true),at);
  }
  while(at){const later=at.nextSibling;at.remove();at=later;}
 }
 function patchProductionHTML(html){
  const draft=document.createElement('template');draft.innerHTML=html;
  patchProductionChildren(fields.actions,draft.content);
 }
 function purchaseAttrs(title,meta,body,extra,status,ariaExtra=''){
  return `aria-label="${safe(title)}" aria-description="${safe([meta,body,ariaExtra,extra,status].filter(Boolean).join(' · '))}" data-purchase-title="${safe(title)}" data-purchase-meta="${safe(meta)}" data-purchase-body="${safe(body)}" data-purchase-extra="${safe(extra)}" data-purchase-status="${safe(status)}"`;
 }
 function specialization(f,id){
  return state?.w>89?rules.specializations?.find(v=>v.faction===f&&v.id===id):null;
 }
 function specializationText(e){
  const f=players.get(e.owner)?.faction,d=specialization(f,e.mod);
  return d?.desc||changes[e.mod]?.[1];
 }
 function researchAttrs(entry,key,reason,extra=''){
  const tip=researchTooltipData(entry,key,reason,(kind,mod)=>mod&&specialization(entry.faction,mod)?.name||name(kind),extra);
  const accessible=tip.affected.length?'Затрагивает: '+tip.affected.map(e=>e.name).join(', '):'';
  return purchaseAttrs(tip.title,tip.meta,tip.body,tip.extra,tip.status,accessible)+
   ` data-purchase-research="true" data-purchase-key="${safe(tip.key)}" data-purchase-faction="${safe(entry.faction)}" data-purchase-affected="${safe(JSON.stringify(tip.affected))}"`;
 }
 function purchaseTime(s){return `${money(s.seconds)} с`;}
 function buildCard(kind,key){
  const s=getSpec(kind),display=name(kind),lock=locked('build',kind),helper=lock.startsWith('Не хватает')&&hasPaidBuild(state,kind,you),reason=helper?'':lock,house=players.get(you)?.faction;
  const gain=kind==='hq'?12:kind==='depot'?8:0;
  const drift=house==='drift'&&kind!=='hq'?'Готовое здание может переехать по прямой, если очередь пуста.':'';
  const kit=!arena&&state.w>89&&house==='drift'&&(kind==='hq'||kind==='yard');
  const noBrain=kit&&kind==='yard'&&!state.entities.some(e=>self(e)&&e.kind==='hq'&&e.hp>0&&e.build>=1);
  const extra=[drift,kit?'Время сборки указано без пути Курьера за комплектом и до площадки.':''].filter(Boolean).join(' ');
  const meta=[`Соль: ${money(s.cost)}`,`Время строительства: ${purchaseTime(s)}`,gain?`Места: +${gain}`:''].filter(Boolean).join(' · ');
  const purchase=purchaseAttrs(display,meta,s.desc,extra,reason?`Недоступно: ${reason}`:helper?'Можно помочь уже оплаченному строительству без повторной покупки.':noBrain?'Для запуска нужен готовый Мозг. Через Shift можно запланировать стройку.':'Нужны рабочий и свободная видимая площадка');
  return button('build:'+kind,kind,display,key,{price:s.cost,reason,active:mode?.kind===kind,purchase});
 }
 function productionCard(kind,reason=null,requires='',house=null,key="",prod=[]){
  const s=getSpec(kind),display=name(kind),ore=money(s.cost||0),slots=money(s.pop||0);
  const role=productionRoles[kind]||'';
  const unavailable=reason?.text.replace('Постройте склад.',`Постройте «${name('depot')}».`);
  const needs=requires?requires:unavailable?`Недоступно: ${unavailable}`:'';
  const facilities=[...new Set(prod.map(e=>name(e.kind)))];
  const timing=prod.some(e=>e.mod==='line'||e.mod==='flesh'&&kind==='heavy'||e.mod==='mother'&&kind==='worker'||e.mod==='hatch'&&kind!=='heavy');
  const extra=[passive(s),facilities.length?`Выпуск: ${facilities.join(', ')}.`:'',timing?'С установленным модулем время выпуска может отличаться.':''].filter(Boolean).join(' ');
  const action=kind==='spider_pair'?'ЛКМ или E: 2 Паука из одной личинки. Shift + E: 3 пары из трёх личинок.':kind==='siphon'?'Выберите видимую жилу у одного готового Истока':kind==='bastion_pair'?'ЛКМ: 1 звено (2 бойца). ПКМ: 3 звена (6 бойцов).':'ЛКМ: 1 заказ. ПКМ: 3 заказа.';
  const purchase=purchaseAttrs(display,`Соль: ${ore} · Места: ${slots} · ${house==='bastion'?'Время выращивания':'Время производства'}: ${purchaseTime(s)}`,
   [role,s.desc].filter(Boolean).join(' · '),extra,needs||action);
  const full=requires||reason?.label||'',short=requires?'Недоступно':reason?.compact||'';
  const detail=`<small${full?' class="game-production-reason"':' hidden'}><span${short?' class="game-production-reason-full"':''}>${safe(full)}</span><span class="game-production-reason-short"${short?'':' hidden'}>${safe(short)}</span></small>`;
  const seal=requires?'<svg class="game-production-lock" width="14" height="14" viewBox="0 0 16 16" aria-hidden="true" fill="none" stroke="currentColor" stroke-width="1.5"><rect x="3" y="7" width="10" height="7" rx="1"/><path d="M5 7V5a3 3 0 0 1 6 0v2"/></svg>':'';
  const content=`<span class="game-production-card-top">${house&&hullPortrait(kind==='spider_pair'?'scout':kind,house)||icon(kind)}${key?shortcut(key):seal}</span><strong>${safe(display)}</strong>${!requires&&role?`<small class="game-production-role">${safe(role)}</small>`:''}<span class="game-production-cost"><span class="game-production-ore">${icon('oreUI')}<span>Соль</span><b>${ore}</b></span><span class="game-production-slots">${icon('pop')}<span>Места</span><b>${slots}</b></span></span>${detail}`;
  return requires?`<div class="game-production-card is-locked" role="button" tabindex="0" data-kind="${safe(kind)}" aria-disabled="true" ${purchase}>${content}</div>`:
   `<button type="button" class="game-production-card${reason?' is-unavailable':''}" data-kind="${safe(kind)}" data-action="train:${safe(kind)}"${key?` aria-keyshortcuts="${safe(key)}"`: ''}${reason?' aria-disabled="true"':''} ${purchase}>${content}</button>`;
 }
 function technologyLocks(prod,choices){
  const faction=players.get(you)?.faction,lockedKinds=new Map();
  for(const producer of prod)for(const rule of rules.production?.[faction]?.[producer.kind==='bastion_larva'?'hq':producer.kind]||[]){
   if(choices.includes(rule.kind)||prod.some(e=>canProduce(e,rule.kind)))continue;
   if(rule.mod)lockedKinds.set(rule.kind,"Нужен Рассадник");
   else if(rule.site)lockedKinds.set(rule.kind,"Постройте "+name(rule.site));
   else if(rule.research){const t=(rules.technologies||[]).find(x=>x.id===rule.research);if(t)lockedKinds.set(rule.kind,"Изучите "+t.name);}
  }
  for(const t of rules.technologies||[]){
   const current=techState(t.id);
   // An upgrade is not an unlock. A kind already on any selected producer's
   // authoritative list also wins over a catalogue hint.
   if(!rules.production?.[faction]&&t.faction===faction&&t.unlock&&Object.hasOwn(rules.kinds||{},t.unlock)&&current&&
      ['available','researching'].includes(current.state)&&prod.some(e=>e.kind===t.building)&&
      !choices.includes(t.unlock)&&!prod.some(e=>canProduce(e,t.unlock)))lockedKinds.set(t.unlock,t.name);
  }
  return lockedKinds;
 }
 function researchPanel(tech,research,prod){
  if(!hasLiveResearch(tech,research))return '';
  const stateName=research.state,available=stateName==='available';
  const reason=available?(active?.pause?.paused?'Матч на паузе':tech.id==='bastion_symbiosis'&&prod.filter(e=>e.kind===tech.building&&e.build>=.999).length!==1?'Выберите один Яйцеклад':!prod.some(e=>e.kind===tech.building&&e.build>=.999&&!e.dismantling)?'Дождитесь окончания стройки':state.ore<tech.cost?`Не хватает ${money(tech.cost-state.ore)} соли`:''):'';
  const purchase=researchAttrs(tech,available?'U':'',reason,available?'':'Исследование уже идёт');
  return `<button type="button" class="game-research-item game-research-button${reason?' is-unavailable':''}" data-tech-state="${safe(stateName)}" data-action="${available?'tech:'+safe(tech.id):'tech-info'}"${reason?' aria-disabled="true"':''}${available?' aria-keyshortcuts="U"':''} ${purchase}>
   <span class="game-research-emblem">${researchMark(tech.faction,tech.id)||icon('tech')}</span><span class="game-research-copy"><b>${safe(tech.name)}</b><span class="game-research-meta">${icon('oreUI')} <strong>${money(tech.cost)} соли</strong> <i></i> ${icon('clock')} <strong>${money(tech.seconds)} с</strong></span>${reason?`<small class="game-research-reason">${safe(reason)}</small>`:''}
   ${available?'':`<span class="game-research-progress"><span data-research-percent></span><progress data-research-progress max="100" value="0" aria-label="Ход исследования"></progress></span>`}</span>${available?shortcut('U'):''}</button>`;
 }
 function productionPanel(prod,tech,research,commands){
  const choices=trainChoices(prod),locks=technologyLocks(prod,choices),house=players.get(you)?.faction;
  const options=productionRoster(choices),keyed=options.filter(o=>o.key),clickOnly=options.filter(o=>!o.key).map(o=>o.kind);
  const shortcuts=keyed.map(({kind,key})=>`<span title="${safe(key+' · '+name(kind))}">${shortcut(key)}</span>`).join('');
  const keysTitle=options.map(({kind,key})=>name(kind)+': '+(key||'мышь')).join(', ');
  const cards=options.map(({kind:k,key})=>{
   const eligible=prod.filter(e=>canProduce(e,k));
   const usable=eligible.filter(e=>!e.moving&&!e.morph&&!e.dismantling);
   const stalled=!usable.length&&eligible.length?(eligible.every(e=>e.dismantling)?{text:'Постройка разбирается',label:'Разборка'}:{text:'Дождитесь окончания переезда или эволюции',label:'Здание занято'}):null;
   return productionCard(k,stalled||actionLock('train',k,usable),'',house,key,eligible);
  }).join('')+
   [...locks].map(([k,requirement])=>productionCard(k,null,requirement,house)).join('');
  return `<div class="game-production-shortcuts" aria-label="Быстрые клавиши производства">
   <div class="game-production-bindings"${choices.length?'':' hidden'} title="${safe(keysTitle)}" aria-label="${safe(keysTitle)}"><span class="game-production-binding-label">ЛКМ ×1 · ПКМ ×3</span>${shortcuts}<span class="game-production-series" data-train-series title="${house==='bastion'&&rules.production?.bastion?'Серия из трёх требует трёх свободных личинок, соль и места.':choices.includes('bastion_pair')?'Shift + клик или Shift + клавиша карточки: 3 одинаковых заказа. Каждое звено состоит из двух юнитов. Нужны соль, места и слоты на все заказы.':'Shift + клик по карточке или Shift + её клавиша: заказать 3 юнита одним приказом. Нужны соль, места и слоты на всех троих.'}">Shift ×3</span>${clickOnly.length?`<span class="game-production-mouse">${clickOnly.length===1?safe(name(clickOnly[0])):'Остальные'}: мышь</span>`:''}</div>
   <div class="game-production-commands">${commands}</div></div>
   ${cards?`<section id="production-units-panel" class="game-production-units" role="tabpanel" aria-labelledby="production-units-tab" data-count="${choices.length+locks.size}">${cards}</section>`: ''}
   ${hasLiveResearch(tech,research)?`<section id="production-research-panel" class="game-production-research" data-field="research" role="tabpanel" aria-labelledby="production-research-tab" hidden>${researchPanel(tech,research,prod)}</section>`: ''}`;
 }
 function syncProductionTabs(){
  const tabs=fields['production-tabs'];
  if(!tabs)return;
  const units=fields.actions.querySelector('#production-units-panel'),research=fields.actions.querySelector('#production-research-panel');
  if(!units)productionTab='research';else if(!research)productionTab='units';
  properties.productionTab=productionTab;
  // A single pane is content, not a tab switcher. Never leave an empty
  // selected research pane behind after the server marks the tech complete.
  const both=!!(units&&research),returnFocus=!both&&tabs.contains(document.activeElement);
  tabs.hidden=!both;
  for(const [id,panel] of [['units',units],['research',research]]){
   const on=!!panel&&productionTab===id,tab=tabs.querySelector('#production-'+id+'-tab');
   if(tab){tab.hidden=!panel;tab.setAttribute('aria-selected',String(on));}
   if(panel){
    panel.hidden=!on;
    panel.setAttribute('role',both?'tabpanel':'region');
    if(both){panel.setAttribute('aria-labelledby','production-'+id+'-tab');panel.removeAttribute('aria-label');}
    else{panel.removeAttribute('aria-labelledby');panel.setAttribute('aria-label',id==='units'?'Юниты':'Исследование');}
   }
  }
  if(returnFocus)(fields.actions.querySelector('button:not([aria-disabled=true])')||surface).focus({preventScroll:true});
 }
 function woundTier(e){
  if(!self(e)||!mobiles.has(e.kind)||!Number.isFinite(e.maxHp)||e.maxHp<=0||!Number.isFinite(e.hp)||e.hp<=0)return -1;
  return e.hp>=e.maxHp?0:e.hp*3<=e.maxHp?2:1;
 }
 function paintStackWounds(es){
  if(!woundTiles.length)return;
  const byKind=new Map();
  for(const e of es){
   const tier=woundTier(e);if(tier<0)continue;
   let counts=byKind.get(e.kind);if(!counts){counts=[0,0,0];byKind.set(e.kind,counts);}
   counts[tier]++;
  }
  for(const tile of woundTiles){
   const counts=byKind.get(tile.dataset.stackWounds)||[0,0,0],key=counts.join(':');
   if(tile.dataset.woundKey===key)continue;
   tile.dataset.woundKey=key;
   const injured=counts[1]+counts[2],parts=tile.querySelectorAll('[data-wound-part]');
   for(let i=0;i<parts.length;i++){
    parts[i].hidden=!counts[i];
    parts[i].style.flexGrow=String(counts[i]);
   }
   tile.querySelector('[data-wound-count]').textContent=`Ран. ${injured}`;
   const badge=tile.querySelector('[data-critical-count]');
   badge.hidden=!counts[2];badge.textContent=counts[2]?`!${counts[2]}`:'';
   tile.dataset.hasCritical=counts[2]?'1':'0';
   const label=`Оставить только: ${name(tile.dataset.stackWounds)}. Свои юниты без повреждений: ${counts[0]}, раненые ${injured}, из них критические ${counts[2]} (здоровье не выше трети). Shift + клик или Shift + Enter оставляет только своих раненых этого типа.`;
   tile.title=label;tile.setAttribute('aria-label',label);
  }
 }
 function hudSelection(es){const e=es[0];if(!e)return `<div class="game-idle-card"><span class="game-idle-glyph">${icon('frame')}</span><div><strong>Выберите юнит или здание</strong><small>Щёлкните по объекту или обведите отряд рамкой. Удерживайте Shift, чтобы дополнить выбор.</small></div></div>`;
  if(es.length===1){const ink=e.kind==='ore'?'#ffdc9a':sideColor(e.owner), mine=self(e), player=players.get(e.owner), stat=things[e.kind]||'Модуль';const ownText=e.owner?(mine?'Ваш сектор':allied(e.owner)?'Союзник':'Противник'):(e.kind==='ore'?'Добыча':e.kind==='relay'?'Нейтральный':'Сигнатура');const hp=e.kind!=='ore'&&e.kind!=='relay'&&e.maxHp>0;
   const rawSpec=getSpec(e.kind,e.owner),spec={...rawSpec,range:e.attackRangeOverride||rawSpec.range,damage:e.attackDamageOverride||rawSpec.damage},fac=(rules.factions||[]).find(v=>v.id===player?.faction)?.name;
   const specialized=!e.morph&&specializationText(e),baseNote=specialized||spec.desc;
   const note=passive(spec)?passive(spec)+'. '+baseNote:e.kind==='ore'?crewHelp:mine&&e.kind==='hq'?baseNote+' '+reserveHelp(getSpec('worker').cost):baseNote;
   const range=rangeLabel(spec),gap=range&&`Дальность атаки: ${range} м`,damage=spec.damage&&`Урон ${spec.damage}`,isSuppressor=e.kind==='suppressor';
   const liveSight=selectionSight(spec,e.build,state?.w>89?rules.constructionSight:0);
   const sight=liveSight&&`Обзор: ${liveSight} м`,speed=spec.speed&&`Скорость: ${spec.speed.toLocaleString('ru-RU')} м/с`;
   const compact=mobiles.has(e.kind)&&(e.kind==='shield'?'Не атакует':damage&&range?`${damage} · Дальность ${range} м`:'');
   const stats=(isSuppressor?[gap,damage]:[damage,gap,sight,speed]).filter(Boolean).join(' · ');
   const full=compact?`Характеристики: ${[compact,sight,speed].filter(Boolean).join(' · ')}.${note?' '+note:''}`:'';
   const description=full?` role="group" aria-label="${safe(name(e.kind,e.owner))}" aria-description="${safe(full)}" title="${safe(full)}"`:note?` title="${safe(note)}"`:'';
   const statLine=compact?`<small class="game-unit-stats" title="${safe(full)}"><span class="game-unit-metrics-wide">${safe(stats)}</span><span class="game-unit-metrics-compact">${safe(compact)}</span></small>`:stats?`<small class="game-unit-stats" title="Характеристики">${safe(stats)}</small>`:'';
   return `<div class="game-unit-card${isSuppressor?' game-unit-card--suppressor':''}${compact?' game-unit-card--combat-metrics':''}"${description} style="--actor-ink:${ink}"><div class="game-unit-glyph">${player?.faction&&hullPortrait(e.kind,player.faction,e.mod,state?.w)||icon(e.kind)}${e.owner?`<i class="game-side-glyph" data-side="${relation(e.owner)}" title="${safe(ownText)}"></i>`:''}</div><div class="game-unit-desc"><span>${safe(stat)}${isSuppressor?'':` <i></i> ${safe(player?.name||ownText)}${fac?` · ${safe(fac)}`:''}`}</span><strong>${safe(actorName(e))}</strong><small data-unit-detail></small>${statLine}${e.kind==='ore'||mine&&(e.kind==='hq'||playsBastion()&&['guard','shield'].includes(e.kind))?'<small data-unit-note hidden></small>':''}</div>${hp?`<div class="game-health"><span data-unit-hp></span><div><i data-unit-bar></i></div></div>`:''}</div>`;
  }
  const seen=selectKindCards(es,woundTier);
  return `<div class="game-stack" aria-label="Выделенные юниты и постройки">${seen.map(({e,n,own})=>`<button data-action="only:${safe(e.kind)}" data-slot="${e.id}" type="button" class="game-stack-unit" ${own?`data-stack-wounds="${safe(e.kind)}" aria-keyshortcuts="Shift+Enter"`:''} title="Оставить только: ${safe(name(e.kind,e.owner))}" style="--actor-ink:${getColor(own?.owner??e.owner)}">${icon(e.kind)}<span>${n}</span><small>${safe(name(e.kind,e.owner))}</small>${own?'<b class="game-stack-health" aria-hidden="true"><i data-wound-part="whole"></i><i data-wound-part="hurt"></i><i data-wound-part="critical"></i></b><small class="game-stack-wounded" data-wound-count></small><small class="game-stack-critical" data-critical-count aria-hidden="true" hidden></small>':''}</button>`).join('')}</div>`;
 }
 function updateArenaSelection(){
  let count=0,total=0;
  if(canChoose())for(const e of entityById.values()){
   if(!self(e)||e.hp<=0||e.build<.999||!mobiles.has(e.kind))continue;
   total++;if(selected.has(e.id))count++;
  }
  setText('selection-title',total?`Выбрано ${count} из ${total}`:'ВЫДЕЛЕНИЕ');
  const hint=fields['arena-selection-help'],hidden=!(linked&&!modal&&!mode&&!touchOrders&&count>0&&count<total);
  if(hint.hidden!==hidden)hint.hidden=hidden;
 }
 function updateSelection(es){
  if(!es.length&&inspectedDeposit>=0&&state.publicTerrain&&state.deposits?.[inspectedDeposit]){
   const detail=depositMemoryText(state,inspectedDeposit),k='deposit:'+inspectedDeposit+':'+detail;
   if(k!==properties.selection){properties.selection=k;woundTiles=[];fields.selection.innerHTML='<div class="game-unit-card" style="--actor-ink:#ffdc9a"><div class="game-unit-glyph">'+icon('ore')+'</div><div class="game-unit-desc"><span>Добыча</span><strong>Жила соли</strong><small>'+safe(detail)+'</small></div></div>';}
   return;
  }
  const k=es.map(e=>e.id+':'+e.kind+':'+e.owner+':'+e.mod+':'+!!e.morph+':'+e.attackRangeOverride+':'+e.attackDamageOverride+':'+(e.build<1)).join(',');if(k!==properties.selection || !fields.selection.firstChild){
   properties.selection=k;fields.selection.innerHTML=hudSelection(es);woundTiles=Array.from(fields.selection.querySelectorAll('[data-stack-wounds]'));
  }
  paintStackWounds(es);
  if(es.length===1){
   const e=es[0],hp=fields.selection.querySelector('[data-unit-hp]'),bar=fields.selection.querySelector('[data-unit-bar]'),detail=fields.selection.querySelector('[data-unit-detail]'),note=fields.selection.querySelector('[data-unit-note]');
   if(hp){
    const trait=getSpec(e.kind,e.owner),label=trait.shield?'Щит '+(e.shield||0)+'/'+trait.shield:trait.armor?'Броня '+trait.armor:trait.salvage?'Лом +'+trait.salvage:!arena&&players.get(e.owner)?.faction==='drift'&&mobiles.has(e.kind)?'Быстрый ход':'';
    hp.parentElement.dataset.trait=label;
   }
   if(hp)hp.textContent=`${e.hp} / ${e.maxHp}`;if(bar)bar.style.width=100*clamp(e.hp/e.maxHp,0,1)+'%';
   let hint='',warning=false;
   if(e.kind==='ore'){
    const n=crew(e).length;detail.textContent=`Осталось соли: ${money(e.hp)} · Нюхачи: ${n}/${idealCrew}`;hint=crewText(n);warning=n>idealCrew;
   }else if(e.kind==='relay')detail.textContent=stationText(e);
   else if(e.build<1&&mobiles.has(e.kind)&&players.get(e.owner)?.faction==='drift')detail.textContent=`Сборка в пути · ${Math.floor(e.build*100)}%`;
   else if(e.build<.999){const ownOrdinary=self(e)&&buildKinds.includes(e.kind);detail.textContent=`Строительство · ${irisBuildDisplayPercent(e.build,ownOrdinary&&!!state.irisConstruction)}%`;if(ownOrdinary){hint=irisConstructionWarning(state.irisConstruction);warning=!!hint;}}
   else {
    const lastHit=painter.displayed.get(e.id)?.hitAt;
    const pending=e.nextOrders?.length||0;
    const status=e.action?.startsWith('kit-')?actionText[e.action]+(e.cargo?' · соль '+e.cargo:''):e.action==='dismantle'?actionText[e.action]:e.cargo?'Везёт соль · '+e.cargo:e.kind==='suppressor'?(e.action==='attack'?'Целится с места':e.action==='move'||e.action==='assault'?'В пути · без огня':actionText[e.action]):actionText[e.action];
    detail.textContent=(lastHit&&gameNow()-lastHit<1800?'Под огнём':e.holding&&(!e.action||e.action==='idle'||e.action==='hold')?'В круге точки':status||(e.rally?'Точка сбора задана':e.owner===you?'Готово':'')||'Ожидает')+(pending?` · в очереди ${pending}`:'');
    if(e.kind==='siphon'&&self(e)&&!(lastHit&&gameNow()-lastHit<1800))detail.textContent=e.extracting?'Добывает соль':'Добыча не идёт';
    else if(e.kind==='bastion_larva')detail.textContent=e.orphanSec?'Без Матки · '+e.orphanSec+' с':e.produces?.length?'Свободная личинка':e.owner===you?'Ждёт Матку':'Личинка';
    else if(e.kind==='bastion_cocoon')detail.textContent=e.broodKind?name(e.broodKind)+' · '+Math.round((e.progress||0)*100)+'%':'Кокон';
    else if(e.larvaCapacity)detail.textContent='Личинки '+(e.larvae||0)+'/'+e.larvaCapacity+' · выращивается '+orderCount(e)+(e.morph?' · эволюция '+e.morph+' с':'');
    else if(e.dismantling||e.dismantleProgress>0)detail.textContent=(e.dismantling?'Разборка':'Разбор приостановлен')+' · '+Math.round((e.dismantleProgress||0)*100)+'%';
    else if(e.morph)detail.textContent='Кокон · '+e.morph+' с';
    else if(e.moving)detail.textContent='Переезд';
    else if(e.mod==='gate')detail.textContent=e.linked?'Принимает войска':'Нет связи';
    else if(e.linked)detail.textContent='В сети · щиты';
    else if(e.kind==='lab'||e.kind==='node')detail.textContent=getSpec(e.kind,e.owner).desc;
    if(note){
     const pool=ownedCoverPool(e,you),cover=bastionCoverLabels[e.cover];
     hint=cover?.[0]||reserveText(e);
     if(pool)hint+=(hint?' · ':'')+pool.value+'/'+pool.max;
    }
   }
   if(note){
    note.hidden=!hint;note.textContent=hint;note.classList.toggle('game-caution',warning||e.reserve==='charging');
    const cover=bastionCoverLabels[e.cover];
    if(cover){
     const pool=ownedCoverPool(e,you);
     const title=cover[1]+(pool?' · защитный запас '+pool.value+'/'+pool.max:'');
     note.dataset.bastionCover=e.cover;note.title=title;note.setAttribute('aria-label',title);
    }else{delete note.dataset.bastionCover;note.removeAttribute('title');note.removeAttribute('aria-label');}
   }
  }
  if(arena)updateArenaSelection();
  else fields['selection-title'].textContent=es.length>1?`ВЫДЕЛЕНО · ${es.length}`:'ВЫДЕЛЕНИЕ';
 }
 function upgradeButtons(b){
  if(b.build<.999||arena||b.moving||b.dismantling)return '';
  if(b.morph)return playsBastion()&&rules.production?.bastion?button('cancel-morph','cancel','Отменить эволюцию','',{detail:'Возврат 70% уплаченной соли'}):'';
  const f=players.get(you)?.faction;
  if(f==='drift'&&b.kind!=='hq')return button('relocate','move','Переезд','',{detail:'Прямой маршрут, без очереди',active:mode?.op==='relocate'});
  if(f==='prism'&&b.kind==='lab'){
   const entry=specialization(f,'gate');
   const detail=b.linked?'Для новых бойцов':'Нужно подключённое здание не дальше 7 м';
   // Existing switch may be enabled before it has a linked producer. The
   // condition explains when it works, not a fabricated disabled action.
   return button('special:gate','rally',b.mod?'Отключить':'Принимать войска','',{mark:researchMark(f,'gate'),detail,purchase:entry?researchAttrs(entry,'','',detail):''});
  }
  if(b.mod)return '';
  let opts=f==='bastion'?(rules.production?.bastion&&b.kind==='depot'?['carrier','uterus']:rules.production?.bastion&&b.kind==='tower'?['ridge','stinger']:rules.production?.bastion&&b.kind==='node'?['tumors','overgrowth']:branches[b.kind]):f==='forge'&&b.kind==='yard'?['line','armor']:null;
  if(!opts)return '';
  const ready=state.entities.some(t=>self(t)&&t.kind==='lab'&&t.build>=.999),fallbackCost=f==='forge'?(rules.martenModuleCost??75):(rules.bastionEvolutionCost||100);
  return opts.map(k=>{
   const entry=specialization(f,k),cost=entry?.cost??fallbackCost,reason=active?.pause?.paused?'Матч на паузе':ready?(state.ore<cost?'Не хватает '+money(cost-state.ore)+' соли':''):'Нужен '+name('lab');
   const extra=f==='bastion'?rules.production?.bastion?'Отмена до готовности: возврат 70%.':'Необратимо.':'Необратимый выбор одного модуля.';
   if(entry)return button('special:'+k,'tech',entry.name,'',{mark:researchMark(f,k),reason,price:cost,purchase:researchAttrs(entry,'',reason,extra)});
   // Classic and previously captured rules still describe their original
   // specialization; don't project the new Standard catalogue onto them.
   const fallback=(rules.production?.bastion&&f==='bastion'&&['mother','queen','hatch','flesh'].includes(k)?{mother:'6 личинок, новая каждые 9,5 с',queen:'Больше здоровья и собственная атака',hatch:'Пара Пауков за одну личинку',flesh:'Короеды достают дальше, пока жив Яйцеклад этой ветви'}[k]:changes[k][1]);
   return button('special:'+k,'tech',changes[k][0]+' · '+cost,'',{mark:researchMark(f,k),reason,detail:fallback+(f==='bastion'?` · ${rules.bastionEvolutionSeconds||12} с · ${extra}`:' · один модуль')});
  }).join('');
 }
 function updateActions(es){let keysHtml='',title='ПРИКАЗЫ',production=false,measurement=null;const controllable=canChoose();const a=es.filter(self);const m=a.filter(e=>mobiles.has(e.kind)&&e.build>=.999);const w=a.some(e=>e.kind==='worker');const b=a.find(e=>buildings.has(e.kind));const prod=producers(a);
  if(!controllable){keysHtml=button('help','help','Обзор','F1',{detail:'Матч продолжается'});}
  else if(mode?.op==='ping'&&teamSignals()){
   title='КОМАНДНАЯ МЕТКА';
   keysHtml=pingChoices.map(choice=>{
    const picked=(mode.signal||'plain')===choice.id;
    return button('ping-type:'+choice.id,choice.glyph,choice.title,choice.key,{active:picked,pressed:picked});
   }).join('');
  }
  else if(w&&buildMenu){title='СТРОИТЕЛЬСТВО';keysHtml=buildKinds.map((k,i)=>buildCard(k,productionKeys[i])).join('')+button('build-back','back','Назад','Esc');}
  else if(a.length&&a.every(isBroodBody)){
   title='ВЫРАЩИВАНИЕ';
   if(prod.length){production=true;keysHtml=productionPanel(prod,null,null,'');}
   else if(a.length===1&&a[0].kind==='bastion_cocoon'&&a[0].broodOrderId)keysHtml=button('cancel-brood','cancel','Отменить выращивание','',{detail:'Вернуть всю соль, личинка не возвращается'});
   else keysHtml='<small>Выберите готовую личинку или один оплаченный кокон.</small>';
  }
  else if(a.length&&a.every(e=>mobiles.has(e.kind)&&e.build<1&&players.get(e.owner)?.faction==='drift')){
   title='СБОРКА В ПУТИ';keysHtml='<small>До готовности корпус не принимает приказы. Отменить заказ можно в Сборщике.</small>';
  }
  else if(m.length){
   const fighting=attackers().length;
   const secondary=
    button('assault','attack','Штурм','A',{reason:fighting||m.length?'':'Нужен боевой юнит',active:mode?.op==='assault'});
   keysHtml=button('move','move','Движение','M',{active:mode?.op==='move'})+secondary+button('hold','hold','Позиция','H',{detail:'Не преследовать',active:m.every(e=>e.action==='hold')})+button('stop','stop','Стоп','S');
   if(m.some(e=>e.kind==='scout'&&e.hp>0&&e.build>=.999))keysHtml+=button('patrol','patrol','Патруль','C',{detail:'Туда и обратно',active:mode?.op==='patrol'});
   if(m.some(e=>e.kind==='repairer'))keysHtml+=button('support','repairer','Сопровождать','',{detail:'Свой юнит или постройка',active:mode?.op==='support'});
   if(w&&!touch&&!playsIris())keysHtml+=button('split-mines','ore','Развести нюхачей','G',{detail:'По жилам базы',reason:splitReason(a)});
   if(w&&!playsIris())keysHtml+=button('mine','mine','Нюхать соль','E',{active:mode?.op==='mine'});if(w)keysHtml+=button('build-menu','build','Строить','B');
   if(w&&state.w>89&&players.get(you)?.faction==='forge')keysHtml+=button('dismantle','build','Разобрать','',{reason:workers().length!==1?'Выберите одного Клепальщика':'',detail:'До 40% уплаченной соли за 12 с работы',active:mode?.op==='dismantle'});
   if(prod.some(e=>e.build>=.999))keysHtml+=button('rally','rally','Точка сбора','F',{active:mode?.op==='rally',detail:'Только зданиям'});
   if(!arena)keysHtml+=button('ping','ping','Метка','P',{active:mode?.op==='ping'});
  }
  else if(b){
   title=prod.length>1?`ВЫПУСК · ${prod.length}`:prod.length?'ВЫПУСК':'ПРИКАЗЫ';
   const tech=personalTech(a),research=tech&&techState(tech.id);
   if(prod.some(e=>e.build>=.999))keysHtml+=button('rally','rally','Точка сбора','F',{active:mode?.op==='rally',detail:contextProducers()?'ПКМ по точке':'Поле или радар'});
   if(b.kind==='tower'&&b.build>=.999)keysHtml+=button('assault','attack','Штурм','A',{active:mode?.op==='assault',detail:'Выберите цель'})+button('stop','stop','Стоп','S');
   if(b.build<.999)keysHtml+=button('cancel','cancel','Отменить стройку','X',{detail:b.kind==='siphon'?'Возврат 70% уплаченной соли':'Вернуть '+Math.round(getSpec(b.kind).cost*.7)+' соли (70%)'});
   keysHtml+=button('ping','ping','Метка','P',{active:mode?.op==='ping'});if(b.kind==='hq'&&prod.length===1)keysHtml+=button('workers','workerAll','Рабочие','J',{detail:'Выбрать всех'});
   if(a.length===1)keysHtml+=upgradeButtons(b);
   if(prod.length||hasLiveResearch(tech,research)){if(!prod.length)title='ИССЛЕДОВАНИЕ';production=true;keysHtml=productionPanel(prod.length?prod:a.filter(e=>e.kind===tech?.building),tech,research,keysHtml);if(research?.state==='researching')measurement=Math.round(clamp(research.progress||0,0,1)*100);}
  }
  else if(arena){keysHtml=button('arena-select','frame','Весь отряд','')+button('lock-camera','focus','К отряду','');}
  else {keysHtml=button('workers','workerAll','Рабочие','J',{detail:'Выбрать всех'})+button('scout','scout',name('scout'),'V',{detail:'Найти своего'})+button('lock-camera','focus','Штаб','Home',{detail:'К базе'})+button('ping','ping','Метка','P',{active:mode?.op==='ping'});}
  const productionChanged=properties.production!==production;
  if(fields['orders-panel']&&productionChanged){
   properties.production=production;
   fields['orders-panel'].classList.toggle('game-orders--production',production);
   if(!production)fields['production-tabs'].hidden=true;
   host.classList.toggle('game--production',production);
  }
  fields['orders-title'].textContent=title;
  // Towns with identical cards are not the same destination for a held
  // click. Actual selected IDs (and mode), not the HTML, define the scope.
  const producerScope=(production||w&&buildMenu)?`${mode?.op||''}:${touchOrders?1:0}:${es.map(e=>e.id).join(',')}`:null;
  if(keysHtml!==properties.actions||producerScope!==properties.producerScope){
   const focused=fields.actions.contains(document.activeElement)?document.activeElement:null;
   const sameProduction=producerScope!==null&&producerScope===properties.producerScope;
   properties.actions=keysHtml;properties.producerScope=producerScope;
   if(sameProduction)patchProductionHTML(keysHtml);
   else fields.actions.innerHTML=keysHtml;
   if(production)syncProductionTabs();
   if(focused?.dataset.action&&document.activeElement!==focused){
    [...fields.actions.querySelectorAll('button[data-action]')].find(x=>x.dataset.action===focused.dataset.action&&!x.closest('[hidden]'))?.focus({preventScroll:true});
   }
  }else if(production&&(productionChanged||properties.productionTab!==productionTab))syncProductionTabs();
  refreshPurchaseTip();
  if(measurement!==null){
   const progress=fields.actions.querySelector('[data-research-progress]'),percent=fields.actions.querySelector('[data-research-percent]');
   if(progress&&progress.value!==measurement)progress.value=measurement;
   if(percent&&percent.textContent!==measurement+'%')percent.textContent=measurement+'%';
  }
  
  const steps=controllable?queuedMovers().reduce((n,e)=>n+e.nextOrders.length,0):0;
  if(!hasOrderDetails(prod)&&queueOpen)queueOpen=false;
  const queue=steps?`<span class="game-queue-label" data-route-step-count></span><button type="button" class="game-undo-step" data-action="undo-step" aria-keyshortcuts="Backspace" aria-label="Убрать последний шаг маршрута" title="Убрать последний ожидающий шаг у каждого выбранного юнита; текущий приказ останется (Backspace)">${icon('back')}<span>Убрать шаг</span></button>`:controllable&&!m.length&&hasOrderDetails(prod)?`<button type="button" class="game-queue-tab" data-action="orders" aria-expanded="${queueOpen}" title="Заказы выбранных зданий (X)">Список <kbd>X</kbd></button>`:b?.build<.999?'<span class="game-queue-label">СТРОЙКА</span>':'';
  if(queue!==properties.queue){
   const keepAction=fields.queue.contains(document.activeElement)?document.activeElement?.dataset?.action:null;
   properties.queue=queue;fields.queue.innerHTML=queue;
   if(keepAction==='undo-step'&&!steps)surface.focus({preventScroll:true});
  }
  if(steps){
   const stepCount=fields.queue.querySelector('[data-route-step-count]'),undo=fields.queue.querySelector('[data-action="undo-step"]'),text=`ШАГИ · ${steps}`;
   if(stepCount.textContent!==text)stepCount.textContent=text;
   const pending=String(undoStepPending);
   if(undo.getAttribute('aria-disabled')!==pending)undo.setAttribute('aria-disabled',pending);
  }
  paintQueue(controllable&&!m.length?prod:[]);
 }
 function queuedOrders(b){
  return hudQueuedOrders(b);
 }
 function inlineOrders(prod){
  const el=fields['factory-line'];
  // An empty strip is useful only for the Matka's live larva counter.
  el.hidden=!prod.some(b=>orderCount(b)||b.larvaCapacity&&b.kind!=='bastion_larva');
  if(el.hidden)return;
  const house=players.get(you)?.faction;
  const groups=prod.map(b=>({b,q:queuedOrders(b)}));
  // Stable order ids keep pointer targets and scroll intact as progress changes.
  const key=groups.map(({b,q})=>b.id+'-'+(b.larvaCapacity||0)+'-'+q.map(o=>o.kind+o.id).join('/')).join(',');
  if(key!==properties.line){
   const scroll=el.scrollTop,previous=properties.line;
   properties.line=key;
   el.innerHTML=groups.map(({b,q},i)=>{
    const label=groups.length>1?name(b.kind)+' '+(i+1):b.kind==='bastion_larva'?'Личинка':b.larvaCapacity?'Выращивание':'Очередь';
    const slots=Array.from({length:b.larvaCapacity?Math.max(1,q.length):5},(_,j)=>{
     const o=q[j];
     if(!o)return '<span class="slot vacant" aria-hidden="true">'+(j+1)+'</span>';
     const title=safe(name(o.kind));
     return `<div class="slot filled" title="${title}">${hullPortrait(o.kind,house)||icon(o.kind)}<strong>${title}</strong>${o.id?`<button type="button" class="cut-order" data-action="cancel-order:${b.id},${o.id}" title="Отменить заказ · ${title}" aria-label="Отменить заказ ${j+1} · ${title}">×</button>`:''}<i></i></div>`;
    }).join('');
    return `<div class="factory-row"><div class="factory-status"><b>${safe(label)} · ${b.larvaCapacity?q.length:q.length+'/5'}</b><span></span></div><div class="factory-slots"${q.length?'':' hidden'}>${slots}</div></div>`;
   }).join('');
   el.scrollTop=previous?scroll:0;
  }
  groups.forEach(({b,q},i)=>{
   const row=el.children[i],text=row.firstElementChild.lastElementChild;
   const status=b.larvaCapacity?'Личинки '+(b.larvae||0)+'/'+b.larvaCapacity+(b.morph?' · эволюция '+b.morph+' с':'')+(q.length?' · '+q.map(o=>name(o.kind)+' '+Math.floor(clamp(o.progress||0,0,1)*100)+'%').join(' · '):''):b.morph?'Кокон · '+b.morph+' с':b.moving?'Переезд':b.build<.999?'Идёт стройка':q.length?q.flatMap((o,j)=>j>0&&!o.progress?[]:[name(o.kind)+' '+Math.floor(clamp(o.progress||0,0,1)*100)+'%']).join(' · '):'Свободно';
   if(text.textContent!==status)text.textContent=status;
   q.forEach((o,j)=>{
    const slot=row.lastElementChild.children[j];if(!slot)return;
    const value=Math.floor(clamp(o.progress||0,0,1)*100)+'%';
    if(slot.style.getPropertyValue('--done')!==value)slot.style.setProperty('--done',value);
    slot.classList.toggle('running',!!b.larvaCapacity||!j||!!o.progress);
   });
  });
 }
 function paintQueue(prod){
  inlineOrders(prod);
  const drawer=fields['queue-drawer'];drawer.hidden=!queueOpen||!prod.length;
  if(drawer.hidden)return;
  const progress=[],kindIndex={};
  const html=`<header><b>ЗАКАЗЫ ЗДАНИЙ · ${prod.length}</b><button type="button" data-action="orders" title="Закрыть список заказов" aria-label="Закрыть список заказов">${icon('cancel')}</button></header>`+prod.map(b=>{
   const q=queuedOrders(b);
   const type=name(b.kind),index=kindIndex[b.kind]=(kindIndex[b.kind]||0)+1;
   const label=prod.filter(e=>e.kind===b.kind).length>1?type+' '+index:type;
   return `<section class="game-queue-building"><div><button type="button" data-action="producer:${b.id}" title="К зданию">${icon(b.kind)}${safe(label)}</button>${b.rally?`<button type="button" data-action="clear-rally:${b.id}" title="Снять точку сбора">Снять точку</button>`:''}</div>${q.length?q.map((o,i)=>{progress.push(Math.round(clamp(o.progress||0,0,1)*100));return `<div class="game-queue-tile" data-brood="${b.larvaCapacity?1:0}" data-queue="${i}">${hullPortrait(o.kind,players.get(you)?.faction)||icon(o.kind)}<span>${safe(name(o.kind))}</span><span data-queue-progress>${i&&!b.larvaCapacity?'Ждёт':'0%'}</span>${o.id?`<button type="button" data-action="cancel-order:${b.id},${o.id}" aria-label="Отменить заказ: ${safe(name(o.kind))}" title="Отменить только этот заказ">${icon('cancel')}</button>`:''}</div>`;}).join(''):`<small>${b.build<.999?'Строится':'Свободно'}</small>`}</section>`;
  }).join('');
  if(html!==properties.drawer){const action=drawer.contains(document.activeElement)?document.activeElement?.dataset.action:undefined;const y=drawer.scrollTop;properties.drawer=html;drawer.innerHTML=html;drawer.scrollTop=y;if(action)[...drawer.querySelectorAll('button')].find(e=>e.dataset.action===action)?.focus({preventScroll:true});}
  const rows=drawer.querySelectorAll('.game-queue-tile');for(let i=0;i<rows.length;i++){const row=rows[i],v=progress[i]+'%';if(row.style.getPropertyValue('--progress')===v)continue;row.style.setProperty('--progress',v);row.querySelector('[data-queue-progress]').textContent=row.dataset.brood==='1'||row.dataset.queue==='0'||progress[i]?v:'Ждёт';}
 }
 function updateGroups(){const html=[...groups].sort(([a],[b])=>a-b).map(([k,ids])=>`<button type="button" class="game-group" data-action="group:${k}" title="Группа ${k}: ${ids.length}" ${ids.some(id=>selected.has(id))?'aria-pressed="true"':''}>${k}<small>${ids.length}</small></button>`).join('');const display=html+(canChoose()&&selected.size&&groups.size<9&&own().length?'<button type="button" class="game-group" data-action="save-group" title="Сохранить выделение. Клик по номеру выбирает группу, двойной клик переносит камеру, ПКМ заменяет состав">+ Группа</button>':'');if(display!==properties.groups){properties.groups=display;fields.groups.innerHTML=display;}}
 const macro=host.querySelector('.game-macro'),mouseTip=macro?.querySelector('[data-mouse-tip]'),irisFlow=macro?.querySelector('[data-iris-flow]');
 function paintHUD(){if(!state)return;
 if(macro){
  macro.hidden=!canChoose();
  paintIrisConstructionStatus(irisFlow,state.irisConstruction,canChoose()&&playsIris());
  const tip=mode?'ПКМ: отменить выбор цели':buildMenu?'ЛКМ · выбрать здание':producers().length?'ПКМ по карточке: 3 заказа':workers().length?(playsIris()?'ПКМ · идти; B · строить':'ПКМ по жиле: нюхать соль'):movers().length?'ПКМ · идти или атаковать':'ЛКМ · выбрать или обвести';
  if(mouseTip.textContent!==tip)mouseTip.textContent=tip;
 }
 if(!mode?.kind)clearPlacementToast();const es=picked();updateSelection(es);updateActions(es);updateGroups();markActions();
  if(homeCue&&(mode||touchOrders||buildMenu))hideHomeCue();
  let hint='';
  if(mode){
   const mark=mode.op==='ping'&&teamSignals()?findPingChoice(mode.signal)||pingChoices[0]:null;
   hint=`${icon(mark?.glyph||mode.kind||mode.op)}<b>${safe(mark?.title||(mode.kind?'Построить: '+name(mode.kind):opText[mode.op]||'Приказ'))}</b><span>${safe(mode.kind?buildHintText(hover?.placement,hover?.mixed,hover?.preliminary):label[mode.op]||'ЛКМ по точке')}</span>`;
  }
  else if(touchOrders)hint=`${icon('cursor')}<b>Отдать приказ</b><span>Коснитесь точки, жилы или противника.</span>`;
  else{const construction=canChoose()&&playsIris()?irisConstructionWarning(state.irisConstruction):'';if(construction)hint=`${icon('build')}<b>Кристаллический поток</b><span>${safe(construction)}</span>`;}
  fields.commandhint.hidden=!hint;
  if(hint!==properties.hint){properties.hint=hint;fields.commandhint.innerHTML=hint;}
  fields.guide.classList.toggle('game-hidden',!!(mode||touchOrders||queueOpen));paintGuide();
 }
 function paintStations(s){
  const panel=fields.stations,sites=s?.objective==='control'?s.stations||[]:[];
  const names=stationLabels(active?.config?.map);
  panel.hidden=!scoresOpen||!sites.length;
  if(sites.length===2&&names===damsStations)panel.dataset.equalPair='';
  if(sites.length===4&&names===groveStations)panel.dataset.equalFour='';
  if(!sites.length)return;
  if(!stationCards.length){
   // Static coordinates and persistent buttons keep keyboard focus while
   // the server updates ownership and visible progress in the match.
   panel.innerHTML=names.slice(0,sites.length).map((label,i)=>`<button type="button" class="game-station" data-action="station:${i}"><strong>${label}</strong><span class="game-station-owner"><i aria-hidden="true"></i><span data-station-owner></span></span><small data-station-status></small></button>`).join('');
   for(const button of panel.children)stationCards.push({button,owner:button.querySelector('[data-station-owner]'),status:button.querySelector('[data-station-status]'),key:null});
   scoreHeading.setAttribute('aria-controls','game-stations game-score-rows');
  }
  if(panel.hidden)return;
  // The station directory publishes only completed ownership. A capture
  // percentage is local information, present only on a visible relay.
  const relays=[];
  for(const e of s.entities||[])if(e.kind==='relay')relays.push(e);
  const teams=active?.config?.mode==='teams';
  for(let i=0;i<stationCards.length;i++){
   const where=sites[i];if(!where)continue;
   const owner=where.owner||0,seat=players.get(owner),team=teams&&seat?.team;
   const ownerName=owner?(team?`Команда ${team}`:seat?.name||`Экспедиция ${owner}`):'Нейтральная';
   const compactOwner=owner?(team?`Ком. ${team}`:owner===you?'Вы':ownerName):'Нейтр.';
   const visible=s.fog?.[Math.floor(where.y)*s.w+Math.floor(where.x)]==='2';
   const relay=visible?relays.find(e=>e.x===where.x&&e.y===where.y):null;
   const progress=relay?.progress>0?clamp(Math.round(relay.progress*100),1,99):0;
   const verb=owner?'Перехват':'Захват';
   const status=relay?(progress?`${owner?'Перех.':'Захв.'} ${progress}%`:'В обзоре'):'Туман';
   const detail=relay?`${verb}: ${progress}%`:'Туман: текущий захват не виден';
   const card=stationCards[i],ink=owner?sideColor(owner):'#a6baba';
   const label=`${stationFullName(names,i)}. Владелец: ${ownerName}. ${detail}. Перейти к точке контроля`;
   const key=`${label}|${ink}`;if(key===card.key)continue;
   card.key=key;card.owner.textContent=compactOwner;card.status.textContent=status;
   card.button.style.setProperty('--station-ink',ink);
   card.button.dataset.fog=relay?'0':'1';card.button.dataset.capturing=progress?'1':'0';
   card.button.setAttribute('aria-label',label);
   card.button.title=`${label} · X${Math.round(where.x)} Y${Math.round(where.y)}. ${names===groveStations?'Базовая ценность: 1':names===damsStations||i===0?'Базовая ценность: 2':'Базовая ценность: 1'}. Счёт зависит от удержания.`;
  }
 }
 function intel(p){
  if(!p||p.id===you||arena)return '';
  return ' · '+((rules.factions||[]).find(f=>f.id===p.faction)?.name||'?');
 }
 function paintScore(s){
  if(arena){
   const view=active.skirmish;
   const rows=view.teams ? view.teams.map((ids,i)=>`<div class="game-score-row${ids.includes(you)?' is-you':''}" style="--score:${sideColor(ids[0])}"><i></i><div><span>Команда ${i+1}${ids.includes(you)?' <small>ВЫ</small>':''}</span><em>${ids.map(id=>safe(players.get(id)?.name||'Игрок')).join(', ')}</em></div><b>${view.wins[i]}</b></div>`).join('') :
    view.seats.map((id,i)=>`<div class="game-score-row${id===you?' is-you':''}" style="--score:${sideColor(id)}"><i></i><span>${safe(players.get(id)?.name||'Игрок')}${id===you?' <small>ВЫ</small>':''}</span><b>${view.wins[i]}</b></div>`).join('');
   if(rows!==properties.rows){properties.rows=rows;fields.score.innerHTML=rows;}
   return;
  }
  paintStations(s);const rows=[];const teams=active?.config?.mode==='teams';if(teams){const map=new Map();for(const sc of s.scores||[]){const p=players.get(sc.id);const team=p?.team||sc.id;const item=map.get(team)||{id:team,ink:legacyPlayerColor(team),score:0,players:[],out:true};item.score+=sc.score||0;item.out&&=sc.out;item.players.push({p,sc});map.set(team,item);}
  for(const [,item] of [...map].sort(([a],[b])=>a-b)){const yours=item.id===players.get(you)?.team;rows.push(`<div class="game-score-row${yours?' is-you':''}${item.out?' is-out':''}" style="--score:${item.ink}"><i></i><div><span>Команда ${item.id}${yours?' <small>ВЫ</small>':''}</span><em>${item.players.map(({p,sc})=>`<span class="game-player-identity"><i style="--identity:${getColor(sc.id)}"></i>${safe((p?.name||'Игрок')+intel(p))}</span>`).join(' · ')}</em></div><b>${elimination()?`<small>${item.players.filter(({sc})=>!sc.out).length} / ${item.players.length}</small>`:item.score}</b></div>`);}}
  else for(const sc of (s.scores||[])){const p=players.get(sc.id),yours=sc.id===you;rows.push(`<div class="game-score-row${yours?' is-you':''}${sc.out?' is-out':''}" style="--score:${getColor(sc.id)}"><i></i><span>${safe((p?.name||'Экспедиция '+sc.id)+intel(p))}${yours?' <small>ВЫ</small>':p?.bot?' <small>БОТ</small>':''}</span><b>${elimination()?`<small>${sc.out?'Выбыл':'В бою'}</small>`:sc.score||0}</b></div>`);}
  const r=rows.join('');if(r!==properties.rows){properties.rows=r;fields.score.innerHTML=r;}
 }
 function completeGuide(){stage=guides.length;helpDone=true;guideTarget=null;storage.set('guide','done');paintGuide();}
 function paintGuide(){
  if(helpDone||stage>=guides.length||!canChoose()){fields.guide.hidden=true;return;}
  const g=guides[stage];fields.guide.hidden=false;
  let title=g.title,text=touch?g.touch:g.text;
  if(stage===0&&playsIris())text='Выберите Ткача. Соль уже добывает Сифон на стартовой жиле.';
  else if(stage===0&&workers().length)text=touch?'Рабочие уже выбраны. Нажмите «Нюхать соль» и коснитесь жилы.':
   'Рабочие уже выбраны. Щёлкните правой кнопкой по янтарной жиле.';
  if(stage===1){
   if(playsIris()){title="Соль добывает Сифон";text="Он уже работает у Истока. Выберите Ткача и откройте «Строить».";}
   else if(!workers().length)text=touch?'Коснитесь своего рабочего, затем «Нюхать соль» и жилы.':'Выберите своего рабочего. Затем щёлкните по янтарной жиле правой кнопкой.';
   else if(workers().some(e=>e.action==='mine'))text+=playsBastion()?' Если соль уже добывается, выберите штаб.':' Если соль уже добывается, нажмите «Строить».';
  }
  if(stage===2){
   if(playsBastion()){
    title='Откройте выращивание бойцов';
    text=rules.production?.bastion?'Постройте Яйцеклад, затем в Матке вырастите Паука. Симбиоз в Яйцекладе откроет Звено.':'Щёлкните по штабу → «Юниты» → «Звено» (Богомол и Скарабей) или «'+name('scout')+'». Для осады: Яйцеклад → Короед или Геркулес.';
   }else if(!workers().length)text=(touch?'Коснитесь своего рабочего. ':'Щёлкните по своему рабочему. ')+text;
   else if(buildMenu)text=touch?'Нажмите «Цех», затем коснитесь свободного места.':'Нажмите «Цех» и выберите свободное место.';
  }
  if(stage===3){
   if(elimination()){
    title='Разведайте маршрут';
    text=touch?'Нажмите «Приказ», затем коснитесь цели на миникарте.':'Щёлкните правой кнопкой по цели на миникарте.';
   }
   const scouts=state.entities.filter(e=>self(e)&&e.kind==='scout'&&e.hp>0);
   if(!scouts.length){
    const breed=players.get(you)?.faction;
    const producerKind=rules.production?.[breed]?(playsBastion()?'hq':'yard'):'hq';
    const ownProducer=state.entities.find(e=>self(e)&&e.kind===producerKind&&e.hp>0);
    const scoutName=name('scout');
    if(ownProducer?.orders?.some(o=>o.kind==='scout')||ownProducer?.queue?.includes('scout'))text='Заказ принят. Дождитесь готовности «'+scoutName+'».';
    else if(ownProducer&&own().some(e=>e.id===ownProducer.id)&&!movers().length){
     const why=locked('train','scout',[ownProducer]);
     text=productionTab==='research'?'Откройте «Юниты» и выберите «'+scoutName+'».':
      why?'«'+scoutName+'» недоступен: '+why:'Выберите карточку «'+scoutName+'» в панели производства.';
    }else if(!ownProducer||ownProducer.build<1)text='Завершите строительство «'+name(producerKind)+'», затем выберите здание.';
    else text='Выберите «'+name(producerKind)+'» и закажите «'+scoutName+'».';
   }else if(!scouts.some(e=>selected.has(e.id))){
    text=touch?'Выберите своего разведчика касанием.':'Выберите своего разведчика в поле или нажмите V.';
   }
  }
  title=title.replace('Постройте цех','Постройте '+name('yard'));
  text=text.replaceAll('«Цех»','«'+name('yard')+'»').replace('Цех строится',name('yard')+' строится');
  const html=`<span class="game-guide-icon">${icon(stage===2&&playsBastion()?'hq':g.kind)}</span><div><span class="game-overline">ОБУЧЕНИЕ · ${stage+1}/${guides.length}</span><b>${safe(title)}</b><p>${safe(text)}</p></div><button type="button" data-action="dismiss-guide" aria-label="Скрыть обучение" title="Скрыть обучение">${icon('cancel')}</button>`;
  if(html!==properties.guide){
   const closing=fields.guide.contains(document.activeElement);
   properties.guide=html;fields.guide.innerHTML=html;
   if(closing)fields.guide.querySelector('[data-action="dismiss-guide"]').focus({preventScroll:true});
  }
 }
 const isThreatEvent=kind=>kind==='alarm'||kind==='attack'||kind==='loss';
 function canAckPing(ev){
  const author=ev.signalSeat;
  return !!ev.signalUntil&&author!==you&&players.has(author)&&!players.get(author).bot&&allied(author)&&
   latestMark[author]===ev.tick&&state.tick<ev.signalUntil&&canOrder()&&
   !state.scores?.some(r=>r.id===author&&r.out);
 }
 function markFeedback(ev){
  if(!ev.confirmed?.length)return '';
  const names=ev.confirmed.map(id=>players.get(id)?.name||`Союзник ${id}`);
  const first=names[0]+' принял'+(names.length>1?` · +${names.length-1}`:'');
  return `<small class="game-ping-confirmed" title="${safe(names.map(n=>n+' принял').join(', '))}">${safe(first)}</small>`;
 }
 function paintFeed(){
  const html=feed.map(ev=>{
   const note=markFeedback(ev),action=`event:${safe(ev.id)}`;
   const row=`<button type="button" class="game-event game-event--${safe(ev.kind)}" data-action="${action}" title="Показать место события"${ev.kind==='capture'?' aria-label="' + safe(ev.text) + '"':''}>${icon(ev.kind==='capture'?'flag':ev.kind==='ping'?'ping':ev.kind==='ready'?'pop':ev.kind==='built'?'build':ev.kind==='reserve'?'oreUI':'alarm')}<span>${safe(ev.text)}${ev.count>1?` <small class="game-event-count">×${ev.count>99?'99+':ev.count}</small>`:''}${note}</span>${icon('chevron')}</button>`;
   if(ev.kind!=='ping'||!canAckPing(ev)&&!ev.ackState)return row;
   const status=ev.ackState||'ready',available=canAckPing(ev)&&status!=='pending'&&status!=='done';
   const label=status==='done'?'Метка принята':status==='pending'?'Отправляется подтверждение':status==='failed'?'Подтверждение не принято': 'Принял метку';
   return `<div class="game-event-signal">${row}<button type="button" class="game-ping-ack" data-action="ping-ack:${safe(ev.id)}" data-ack-state="${status}" aria-label="${label}" title="${label}" aria-disabled="${!available}">${status==='pending'?'…':status==='failed'?'!':'✓'}</button></div>`;
  }).join('');
  if(html!==properties.feed){
   const focused=fields.feed.contains(document.activeElement)?document.activeElement?.dataset?.action:null;
   properties.feed=html;fields.feed.innerHTML=html;
   if(focused)Array.from(fields.feed.querySelectorAll('button')).find(b=>b.dataset.action===focused)?.focus({preventScroll:true});
  }
 }
 function updateMarkReport(e,now){
  if(e.kind==='ping-ack'){
   const mark=feed.find(v=>v.kind==='ping'&&v.signalSeat===you&&v.tick===(e.signalTick??0));
   if(mark){
    mark.confirmed??=[];
    if(!mark.confirmed.includes(e.signalAck))mark.confirmed.push(e.signalAck);
   }else if(!urgentHomeCue(now)&&normalToastAvailable()){
    const player=players.get(e.signalAck);
    if(player)toast(player.name+' принял метку');
   }
   return true;
  }
  if(e.kind==='ping'&&e.signalSeat)latestMark[e.signalSeat]=Math.max(latestMark[e.signalSeat],e.tick);
  return false;
 }
 function acknowledgePing(ident){
  const ev=feed.find(x=>x.kind==='ping'&&String(x.id)===ident);
  if(!ev||modal||!canAckPing(ev)||ev.ackState==='pending'||ev.ackState==='done')return;
  ev.ackState='pending';paintFeed();
  call({op:'ping-ack',target:ev.signalSeat,signalTick:ev.tick},null,true).then(ok=>{
   if(destroyed)return;
   // An exact private replay of the marked row can confirm the receipt
   // too, even if the HTTP response timed out after reaching the server.
   if(ev.ackState!=='done')ev.ackState=ok?'done':'failed';
   paintFeed();
  });
 }
 function repeatAttack(e,text,at){
  if(e.kind!=='attack')return -1; // Base alarms and losses remain independent.
  return feed.findIndex(f=>{
   if(f.kind!=='attack'||f.text!==text||Math.abs(at-f.at)>3300)return false;
   const dx=e.x-f.originX,dy=e.y-f.originY;return dx*dx+dy*dy<=9;
  });
 }
 function events(es){const now=gameNow();let next=false;
  // A transient support event may be revoked before its natural timeout
  // (an endpoint moved, went into fog, or died). Never retain lost links.
  if(effects.some(fx=>isSupportEffect(fx.kind))){
   const current=new Set((es||[]).filter(e=>isSupportEffect(e.kind)).map(e=>e.id));
   for(let i=effects.length-1;i>=0;i--)if(isSupportEffect(effects[i].kind)&&!current.has(effects[i].id))effects.splice(i,1);
  }
  for(const e of es||[]){if(eventIds.has(e.id)){
   if(e.kind==='ping'&&e.signalAck===you){
    const row=feed.find(v=>v.id===e.id);if(row&&row.ackState!=='done'){row.ackState='done';next=true;}
   }
   continue;
  }eventIds.add(e.id);const kind=e.kind;if(!kind)continue;if(updateMarkReport(e,now)){next=true;continue;}const threat=isThreatEvent(kind);
  const ms=threat?threatLifetime:['ping','capture'].includes(kind)?2400:kind==='shot'?shotTime(entityById.get(e.from)?.kind):isSupportEffect(kind)?supportLifetime:850;
  const age=Math.max(0,(state.tick-(e.tick??state.tick))*100),at=now-age,defaultText=e.text||eventText[kind];
  const repeat=age<ms?repeatAttack(e,defaultText,at):-1,previous=repeat>=0?feed[repeat]:null;
  if(kind!=='low'&&age<ms&&Number.isFinite(e.x)&&Number.isFinite(e.y)){
   const oldFx=previous?effects.findIndex(v=>v.kind==='attack'&&v.id===previous.id):-1;
   const fx={...e,at,ms};if(kind==='shot')fx.hiddenOrigin=!entityById.has(e.from);if(oldFx>=0)effects[oldFx]=fx;else effects.push(fx);
  }
  if(kind==='shot'||isSupportEffect(kind))continue;
  if(threat&&age<ms){
   // A damaged drone must not steal the camera shortcut from a base under attack.
   if(kind==='alarm')baseUntil=at+7500;
   if(kind==='alarm'||now>baseUntil){
    lastThreat=e;
    const tick=e.tick??state.tick;
    // Same priority as Space, but never jump to a stale feed row or to
    // an event replayed in the first full frame after a disconnection.
    radarThreat=linked&&tick>radarIgnoreThrough&&Number.isFinite(e.x)&&Number.isFinite(e.y)&&inside(e)?
     {x:e.x,y:e.y,tick,until:at+threatLifetime}:null;
    if(!previous)toast(defaultText+(!touch&&liveRadarThreat(now)?radarToastHint:''),'warning');
   }
   dangerUntil=Math.max(dangerUntil,at+ms);
  }
  if(age<10500&&['ready','built','ping','capture','loss','alarm','attack','reserve'].includes(kind)){
   let text=defaultText;
   if(kind==='alarm'&&age<3000&&/постро/.test(text))toast(text,'warning');
   if(kind==='capture'){
    const owner=entityById.get(e.target)?.owner;
    text=owner===you?'Вы заняли точку':owner?(allied(owner)?'Союзник занял точку':'Враг занял точку'):'Владелец точки сменился';
    text=captureEventText(text,active?.config?.map,state.stations,e);
   }
   if(kind==='reserve'&&age<3000&&now>baseUntil)toast(`В штабе ${getSpec('worker').cost} соли. Можно заказать рабочего, если есть место.`);
   if(previous)feed.splice(repeat,1);
   const row={...e,at,text,count:previous?(previous.count||1)+1:1,originX:previous?.originX??e.x,originY:previous?.originY??e.y};
   if(kind==='ping'&&e.signalSeat){
    if(e.signalAck===you)row.ackState='done';
    const before=feed.findIndex(f=>!isThreatEvent(f.kind));
    if(before<0)feed.push(row);else feed.splice(before,0,row);
   }else feed.unshift(row);
   feed.length=Math.min(feed.length,3);next=true;
  }
  else if((kind==='low'||kind==='warning')&&e.text&&age<3000)toast(e.text,'warning');
 }if(eventIds.size>1400){const tail=[...eventIds].slice(-750);eventIds.clear();for(const id of tail)eventIds.add(id);}
 // A normal clock delta can hide the button at the exact server deadline.
 for(const row of feed)if(row.signalUntil&&row.ackEligible!==canAckPing(row)){row.ackEligible=canAckPing(row);next=true;}
 if(next)paintFeed();}

 function syncWorld(){
  if(!worldSnap)return;
  painter.set(worldSnap,host.dataset.map,objectives,worldArrival);worldSnap=null;
  if(active?.pause?.paused){for(const m of painter.displayed.values()){m.ax=m.e.x;m.ay=m.e.y;m.rx=m.e.x;m.ry=m.e.y;m.duration=0;}}
  refreshHover();
 }
 function update(next,fromHidden=false){
  if(!next||destroyed)return;if(document.hidden){pendingSnap=next;return;}
  const s=next.game;if(!s||state&&s.tick<state.tick)return;
  const enteringPause=!!next.pause?.paused&&pausedAt===null;
  if(enteringPause){pausedAt=performance.now();mode=null;touchOrders=false;buildMenu=false;clearContextReceipt();clearInput();}
  else if(!next.pause?.paused&&pausedAt!==null){pausedDuration+=performance.now()-pausedAt;pausedAt=null;}
  active=next;you=+next.you||you;players.clear();colors.clear();for(const p of next.players||[]){players.set(p.id,p);colors.set(p.id,playerColor(p,p.id,color));}
  const first=!state,changed=first||s.tick!==state.tick,sizeChanged=first||s.w!==state.w||s.h!==state.h;state=s;
  if(linked&&radarRecovering){radarIgnoreThrough=s.tick;radarRecovering=false;}
  objectives=s.stations||mapSpec?.objectives||[];
  entityById.clear();for(const e of s.entities||[])entityById.set(e.id,e);
  lastWorkerView=performance.now();
  refreshWorkerOrders();refreshIdleWorkers();
  if(!touch)observeHomeMines();
  if(first)host.dataset.map=active.config?.map||'ring';
  if(changed||enteringPause){worldSnap=s;worldArrival=gameNow();}
  if(first)syncWorld();initial();if(sizeChanged)clampCamera();
  if(first&&canChoose())for(const id of readSelection(active))if(entityById.has(id))selected.add(id);
  const wasSelected=selected.size;for(const id of selected)if(!entityById.has(id))selected.delete(id);
  if(first||selected.size!==wasSelected)storeSelection(active,selected);
  if(!canChoose())groups.clear();
  else{
   // Restore by intersecting saved IDs with the current personalised world,
   // not by selecting units. Dead, foreign and no-longer-visible IDs vanish.
   if(first){const scope=groupScope(active),slots=scope&&readGroupBook().find(e=>e.scope===scope)?.slots;
    if(slots)slots.forEach((v,i)=>{if(Array.isArray(v)){const live=[...new Set(v.filter(liveGroupMember))];if(live.length)groups.set(i+1,live);}});}
   for(const [k,v] of groups){const still=v.filter(liveGroupMember);if(still.length!==v.length){if(still.length)groups.set(k,still);else groups.delete(k);}}
  }
  if(first){fields.map.textContent=mapSpec?.name||'Плато';
   fields['objective-title'].textContent=arena?`СТЫЧКА · БОЙ ${active.skirmish.fight}/3`:objectiveNames[elimination()?'elimination':'control'].toUpperCase();
   fields.objective.textContent=arena?(teamArena?'Победы команд':'Победы в серии'):elimination()?'Побеждает сторона, у которой остались здания.':(s.goal||rules?.goal)?`${money(s.goal||rules.goal)} очков или уничтожение всех зданий соперников`:'Удерживайте точки контроля';
   fields.timer.closest('.game-stat').hidden=!(s.endTick>0);
  }
  setText('ore',s.ore||0,money);if(!arena)updateMiningRate(s);const cap=`${s.pop||0}/${s.cap||0}`;
  if(properties.population!==cap){properties.population=cap;fields.population.innerHTML=`${s.pop||0}<small> / ${s.cap||0}</small>`;}
  if(s.endTick>0)setText('timer',Math.max(0,Math.ceil((s.endTick-s.tick)/10)),clock);
  if(!helpDone&&changed){
   if(stage>=1&&stage<=2&&s.entities.some(e=>self(e)&&(playsBastion()?
    e.kind==='shield'||e.kind==='scout'||e.kind==='hq'&&e.orders?.some(o=>o.kind==='bastion_pair'||o.kind==='scout'):
    e.kind==='yard')))stage=3;
   if(stage===3&&guideTarget&&s.stations?.some(e=>e.x===guideTarget.x&&e.y===guideTarget.y&&e.owner===you)){
    completeGuide();toast('Точка захвачена. Оставьте отряд в круге, чтобы зарабатывать очки.');
   }
  }
  paintPause();paintScore(s);paintHUD();paintDisposition();checkMineWarnings();events(s.events);paintRadarHeader(gameNow());
  if(!touch){checkSplit();maybeSuggestCenter();if(!fromHidden)observeHomeContact();}
  if(first&&!selected.size)changeSelection([]);
 }
 function quickWorker(){const ids=[...entityById.values()].filter(e=>self(e)&&e.kind==='worker').map(e=>e.id);if(ids.length)changeSelection(ids);else toast('У вас нет рабочих.','warning');}
 function quickScout(){
  const scouts=[...entityById.values()].filter(e=>self(e)&&e.kind==='scout');
  const unit=scouts.find(e=>e.action==='idle')||scouts[0];
  if(!unit){toast('Разведчика нет. Откройте производство и найдите карточку «'+name('scout')+'».','warning');return;}
  changeSelection([unit.id]);smoothFocus(unit.x,unit.y+1);
 }
 function liveGroupMember(id){const e=entityById.get(id);return Number.isSafeInteger(id)&&id>0&&self(e)&&e.hp>0;}
 function group(num,save=false){if(!canChoose()||!Number.isInteger(num)||num<1||num>9)return;if(save){const ids=own().filter(e=>e.hp>0).map(e=>e.id);if(!ids.length){toast('Выберите своих юнитов или здания','warning');return;}groups.set(num,ids);const stored=storeGroup(groupScope(active),num,ids);lastGroup=null;updateGroups();toast(stored?`Группа ${num} сохранена`:`Группа ${num} назначена только до закрытия страницы`);}
  else {const ids=groups.get(num)||[];if(!ids.length){toast(`Группа ${num} пуста`);return;}const now=performance.now();changeSelection(ids);if(lastGroup===num&&now-lastGroupAt<410){const es=picked();smoothFocus(es.reduce((a,e)=>a+e.x,0)/es.length,es.reduce((a,e)=>a+e.y,0)/es.length);}lastGroup=num;lastGroupAt=now;}
 }
 function focusThreat(){
  if(homeCue&&!urgentHomeCue(gameNow())){focusHQ();return;}
  const t=lastThreat||feed[0];if(t)smoothFocus(t.x,t.y);else toast('Важных событий пока нет');
 }
 function paintDisposition(){
  const d=active.disposition,f=fields.disposition;
  f.hidden=d!=='defeated'&&d!=='watching';if(f.hidden)return;
  const team=active.config?.mode==='teams',buttons=d==='defeated'?[['watch','Смотреть'],['lobby','Ждать итогов'],['leave','Выйти']]:[['lobby','Ждать итогов'],['leave','Выйти']];
  const html=`<strong>${d==='defeated'?'Вы выбыли':'Наблюдение'}</strong><small>${d==='defeated'?'Все ваши здания уничтожены. Матч продолжается.':team?'Только общий обзор вашей команды':'Открыт обзор поля. Приказов нет.'}</small><nav>${buttons.map(([id,text])=>`<button type="button" data-action="disposition:${id}"${dispositionPending?' disabled':''}>${text}</button>`).join('')}</nav>`;
  if(html!==properties.disposition){properties.disposition=html;f.innerHTML=html;}
 }
 async function chooseDisposition(choice){
  if(!['defeated','watching'].includes(active.disposition)||dispositionPending||typeof disposition!=='function')return;
  dispositionPending=true;paintDisposition();const view=active.viewRev;
  try{await disposition(choice);if(!destroyed&&active.viewRev===view)later(()=>{if(!destroyed&&active.viewRev===view){dispositionPending=false;paintDisposition();}},5200);}
  catch(e){if(!destroyed){dispositionPending=false;paintDisposition();toast(e?.message||'Не удалось изменить режим','warning');}}
 }
 function cameraControls(){
  return `<div class="game-camera-bank"><span class="game-overline">КАМЕРА</span><div class="game-camera-options" role="group" aria-label="Скорость камеры"><button type="button" data-action="edge-scroll" aria-pressed="${edgeScroll}">Края экрана: ${edgeScroll?'вкл.':'выкл.'}</button>${cameraRates.map((v,i)=>`<button type="button" data-action="camera-rate:${v}" aria-pressed="${v===cameraSpeed}">${['Медленно','Обычно','Быстро'][i]}</button>`).join('')}</div></div>`;
 }
 function refreshCameraSettings(action){
  const node=fields.modal.querySelector('.game-camera-bank');if(!node)return;node.outerHTML=cameraControls();
  [...fields.modal.querySelectorAll('.game-camera-bank button')].find(e=>e.dataset.action===action)?.focus({preventScroll:true});
 }
 function qualityControls(){
  return `<div class="game-quality-bank" role="group" aria-label="Графика">
   <span class="game-overline">ГРАФИКА НА ЭТОМ ПК</span>
   <div class="game-edition-bank" role="group" aria-label="Режим графики">
    <button type="button" data-action="edition:full" data-edition-choice="full" aria-pressed="${!painter.lite}"><b>Full</b><small>Все эффекты и текстуры</small></button>
    <button type="button" data-action="edition:lite" data-edition-choice="lite" aria-pressed="${painter.lite}"><b>Lite</b><small>Уменьшенные текстуры и нагрузка</small></button>
   </div>
   <p class="game-edition-note">Переключается сразу. Остальные игроки и матч не затрагиваются.</p>
   <span class="game-overline" title="Если игра тормозит, уменьшается количество эффектов. Чёткость поля не меняется.">${painter.lite?'LITE':'FULL'} · АВТОДЕТАЛИЗАЦИЯ</span>${Object.entries(graphics).map(([id,g])=>`<button type="button" class="game-setting game-quality" data-quality="${id}" data-action="${id==='light'?'light':'quality:'+id}" aria-pressed="${id===quality}"><span>${icon('light')}<span><b>${g.name}</b><small>${g.note}</small></span></span>${id===quality?'<strong>ВЫБРАН</strong>':''}</button>`).join('')}</div>`;
 }
 function modalHtml(kind){
  if(kind==='help'&&arena)return `<h2 id="game-dialog-title">Справка Стычки</h2><p>Выделяйте бойцов левой кнопкой или рамкой, командуйте правой. «Штурм» даёт приказ идти и вступать в бой. Можно выбрать весь отряд одной кнопкой.</p><p>${teamArena?'У команды соперника не должно остаться бойцов.':'Уничтожьте отряд соперника.'} Через 50 секунд бой заканчивается вничью, если остались силы с обеих сторон. Перед следующим боем отряды выставляются заново.</p><p>В паузе можно заменить один слот или оставить состав. ${teamArena?'Союзник и соперники не видят ваш выбор.':'Соперник не видит ваш выбор.'} Всего до трёх боёв.</p><button type="button" class="game-modal-primary" data-action="dismiss-modal" data-primary>К бою</button>`;
  if(kind==='help')return `<h2 id="game-dialog-title">Управление и правила</h2>
   ${(rules.factions||[]).map(f=>`<p><b>${safe(f.name)}</b>: ${safe(f.desc)}</p>`).join('')}
   <p>${elimination()?'Уничтожьте все здания противников. Лимита времени нет.':'Захватывайте и удерживайте точки бойцами. Победа по очкам или после уничтожения всех зданий противников.'} Через минуту после потери последнего готового главного здания оставшиеся здания становятся видны врагам. Новое готовое главное здание возвращает туман.</p>
   <div class="game-help-grid">
   <div><b>Выделение и движение</b>
   <p><kbd>ЛКМ</kbd>: выберите объект или обведите отряд рамкой. <kbd>Shift</kbd> дополняет выбор. Пустой клик сохраняет выделение. <kbd>ПКМ</kbd> по земле направляет отряд, по врагу задаёт атаку.</p>
   <p><kbd>M</kbd> движение, <kbd>A</kbd> штурм, <kbd>H</kbd> удержание позиции, <kbd>S</kbd> остановка. Удерживайте <kbd>Shift</kbd>, чтобы добавить до 10 следующих приказов. <kbd>Backspace</kbd> убирает последний ожидающий приказ. Патруль и удержание позиции в очередь не добавляются.</p>
   <p><kbd>F2</kbd> выбирает армию, включая поддержку, без рабочих. <kbd>J</kbd> выбирает всех рабочих, <kbd>Z</kbd> следующего свободного, <kbd>Shift + Z</kbd> всех свободных. <kbd>V</kbd> выбирает разведчика, <kbd>C</kbd> и щелчок по точке задают патруль без огня.</p>
   <p>«+ Группа» или <kbd>Ctrl</kbd>/<kbd>Shift</kbd> + <kbd>1…9</kbd> сохраняет выделение. Клик по номеру или клавиша выбирает группу; двойное нажатие переносит камеру. ПКМ по номеру заменяет состав. <kbd>Shift</kbd> + клик по типу юнита в группе выбирает раненых этого типа.</p></div>
   <div><b>Добыча и строительство</b>
   <p>Клепальщики, Курьеры и Муравьи добывают соль по ПКМ на жиле. Сдавайте груз только в своё готовое главное здание. Закладка, Буфер, Тайник и Пузо увеличивают лимит армии, но не принимают соль. ${rules?.sites?.prism?.siphon?'У Ириса соль добывают Сифоны. Ткачи закладывают фундамент и освобождаются. Каждый живой Ткач поддерживает одну стройку полной мощностью, при нехватке Ткачей мощность делится между стройками. Без Ткачей стройка ждёт. Сифоны строятся отдельно.':''}</p>
   ${!touch&&!playsIris()?'<p><kbd>J → G</kbd> распределяет свободных рабочих и добытчиков по разведанным жилам рядом с базой.</p>':''}
   <p>Выберите рабочего, нажмите «Строить» (<kbd>B</kbd>), нужную карточку и свободное место. Красные клетки перекрыты. Заказ под туманом проверится после разведки. <kbd>X</kbd> отменяет выбранную начатую стройку и возвращает 70% уплаченной соли. До закладки фундамента отмена запланированной стройки возвращает всю соль.</p>
   <p>Сварщик ремонтирует свою цель за соль. Выберите его и нажмите ПКМ по своему повреждённому объекту или «Сопровождать». После сближения он ремонтирует на месте.</p></div>
   <div><b>Армия и исследования</b>
   <p>Боевые юниты выпускают Роддом Мартена, Сборщик Вельтов и Лоно Ириса. Матка Остова выращивает бойцов из личинок; другие здания Остова открывают новые заказы. Откройте «Юниты» и выберите нужную карточку. Если заказ недоступен, карточка объяснит причину.</p>
   <p>Обычный производитель: ЛКМ заказывает одного юнита, ПКМ или <kbd>Shift</kbd> + клик делает три заказа. Выберите «Исследования» для доступного улучшения. <kbd>X</kbd> открывает список заказов; крестик отменяет только выбранный заказ. При выборе нескольких подходящих производителей заказы распределяются между ними.</p>
   <p>Выберите готовое производящее здание и нажмите ПКМ по полю или миникарте, чтобы задать точку сбора. При смешанном выделении пользуйтесь <kbd>F</kbd> для точки сбора, ПКМ командует бойцами.</p>
   ${playsBastion()?'<p>Постройте Яйцеклад для Паука и Короеда, изучите Симбиоз для Звена. Корневище открывает Трутня, Мутатор открывает Геркулеса и эволюции зданий. Одна свободная личинка сразу превращается в оплаченный кокон; без свободной личинки заказ не принимается. Серия из трёх требует трёх свободных личинок. Ручная отмена возвращает всю соль без личинки. Гибель кокона освобождает места без возврата. После гибели Матки свободные личинки живут ещё 15 с и могут начать выращивание; оплаченные коконы продолжают расти, пока остаются здания. Личинки, коконы и Носитель не считаются зданиями.</p>':''}
   ${players.get(you)?.faction==='drift'?'<p>Сборщик с обычной точкой сбора выпускает недостроенный первый корпус. Он движется к точке, но до готовности не атакует, не даёт обзора и не захватывает точки. Уничтоженный корпус не возвращает соль; следующий оплаченный заказ начинается сразу. Отменить активный заказ можно в Сборщике.</p>':''}
   ${playsIris()?'<p>Выберите готовый Исток и свободную видимую жилу его скопления, чтобы заказать Сифон. Новый Исток на новом скоплении даёт право на один бесплатный Сифон; повторная стройка на освоенном скоплении не даёт нового права.</p>':''}
   </div><div><b>Камера, миникарта и пауза</b>
   <p>Двигайте камеру стрелками, средней кнопкой мыши или курсором у края экрана (если включено). Колесо и <kbd>+</kbd>/<kbd>−</kbd> меняют масштаб. <kbd>Home</kbd> переносит к базе, <kbd>Shift + H</kbd> выбирает главное здание, <kbd>Пробел</kbd> переносит к угрозе.</p>
   <p>На миникарте ЛКМ переносит камеру, ПКМ задаёт приказ или точку сбора. Янтарные точки показывают жилы, ромбы отмечают точки контроля. Цвет показывает владельца; квадрат у здоровья отмечает свой юнит, круг союзника, треугольник врага. Туман скрывает непроверенные сведения. <kbd>P</kbd> ставит метку.</p>
   ${teamSignals()?'<p>После <kbd>P</kbd>: <kbd>Q</kbd> атакую, <kbd>W</kbd> защищаю, <kbd>R</kbd> нужна помощь. Щёлкните по месту метки. Нажмите ✓ на метке союзника, чтобы подтвердить её.</p>':''}
   <p>В меню настроек матч не останавливается. Для общей паузы голосуйте кнопкой паузы. У двух подключённых игроков нужны оба голоса, у четырёх три. Голосуют только подключённые невыбывшие игроки, без ботов. Пауза без таймера; для продолжения голосуйте снова. На паузе новые приказы не принимаются, но доступны выбор объектов, камера, настройки и просмотр заказов.</p>
   </div></div><button type="button" class="game-modal-primary" data-action="dismiss-modal" data-primary>Закрыть справку</button>`;
  return `<h2 id="game-dialog-title">Параметры матча</h2><p>Меню меняет настройки, но не останавливает матч. Для общей паузы и продолжения нужна кнопка голосования.</p>${qualityControls()}${cameraControls()}<button type="button" class="game-setting" data-action="help"><span>${icon('help')}<span><b>Управление и правила</b><small>Мышь, клавиши и подсказки</small></span></span>${icon('chevron')}</button>${arena?'':`<button type="button" class="game-setting" data-action="reset-guide"><span>${icon('flag')}<span><b>Показать подсказки</b><small>Начать обучение заново</small></span></span>${icon('chevron')}</button>`}<button type="button" class="game-modal-primary" data-action="dismiss-modal" data-primary>Продолжить</button>`;
 }
 function openModal(kind){dismissPurchaseTip();clearContextReceipt();interruptHomeContact();if(mode?.op==='ping'&&teamSignals())setMode(null);hideEntityTip();if(!modal)oldFocus=document.activeElement;modal=kind;if(arena)updateArenaSelection();keys.clear();pointer=null;hover=null;fields.modal.innerHTML=`<div class="game-modal-backdrop" data-action="dismiss-modal"><section class="game-modal" role="dialog" aria-modal="true" aria-labelledby="game-dialog-title"><button type="button" class="game-modal-close" data-action="dismiss-modal" aria-label="Закрыть">${icon('cancel')}</button><span class="game-overline">${safe(TITLE.toUpperCase())} · УПРАВЛЕНИЕ</span>${modalHtml(kind)}</section></div>`;fields.modal.querySelector(kind==='help'?'.game-modal-close':'[data-primary]')?.focus();}
 function closeModal(){modal=null;if(arena)updateArenaSelection();fields.modal.replaceChildren();if(oldFocus&&host.contains(oldFocus))oldFocus.focus({preventScroll:true});else surface.focus({preventScroll:true});oldFocus=null;}
 function applyGraphicsChoice(focus){
  detail.reset();
  // Drop the crossing frame interval before either diagnostics collector
  // observes a different edition/preset/DPR. Only rendering is resized.
  resetFrameStats();resize();markActions();
  if(modal==='menu'){
   const bank=fields.modal.querySelector('.game-quality-bank');if(bank)bank.outerHTML=qualityControls();
   fields.modal.querySelector(focus)?.focus({preventScroll:true});
  }
 }
 function setQuality(next){
  if(!Object.hasOwn(graphics,next)||quality===next||!setQualityPreference(next))return;
  quality=next;applyGraphicsChoice(`[data-quality="${quality}"]`);
 }
 function switchEdition(next){
  if(!chooseEdition(next))return;
  graphics=graphicsFor(lite);quality=preferredQuality();
  painter.setEdition(lite);
  applyGraphicsChoice(`[data-edition-choice="${next}"]`);
 }
 function execute(action,append=false){const [op,arg]=action.split(':');
  if(op==='pause-vote'){votePause();return;}
  if(active?.pause?.paused&&['special','relocate','build-menu','build','train','tech','cancel-order','cancel-brood','cancel-morph','clear-rally','cancel','rally','hold','undo-step','stop','split-mines','dismantle','support','mine','assault','patrol','move','ping-type','ping','ping-ack','touch-order'].includes(op)){toast('Матч на паузе. Сначала проголосуйте за продолжение.','warning');return;}
  switch(op){
  case 'help':openModal('help');return;case 'menu':case 'perf':openModal('menu');return;case 'dismiss-modal':closeModal();return;
  case 'light':setQuality('light');return;
  case 'quality':setQuality(arg);return;
  case 'edition':switchEdition(arg);return;
  case 'zoom-in':zoomAt(1.13);return;case 'zoom-out':zoomAt(1/1.13);return;
  case 'edge-scroll':edgeScroll=!edgeScroll;storage.set('edge-scroll',edgeScroll?'1':'0');refreshCameraSettings('edge-scroll');return;
  case 'camera-rate':if(cameraRates.includes(+arg)){cameraSpeed=+arg;storage.set('camera-speed',cameraSpeed);refreshCameraSettings(action);}return;
  case 'disposition':void chooseDisposition(arg);return;
  case 'reset-guide':if(arena)return;stage=0;guideTarget=null;helpDone=false;storage.set('guide','');paintGuide();closeModal();return;case 'dismiss-guide':completeGuide();return;
  case 'score':scoresOpen=!scoresOpen;fields.score.hidden=!scoresOpen;scoreHeading.setAttribute('aria-expanded',String(scoresOpen));paintStations(state);return;
  case 'station':{const site=state?.objective==='control'&&state.stations?.[Number(arg)];if(site)smoothFocus(site.x,site.y);return;}
  case 'radar-threat':{const t=!modal&&!document.hidden&&liveRadarThreat(gameNow());if(t)smoothFocus(t.x,t.y);return;}
  case 'event':{const e=feed.find(x=>String(x.id)===arg);if(e)smoothFocus(e.x,e.y);return;}
  case 'ping-ack':acknowledgePing(arg);return;
  case 'save-group':for(let i=1;i<=9;i++)if(!groups.has(i)){group(i,true);break;}return;
  case 'sites':{
   if(!canChoose())return;
   const sites=state.entities.filter(e=>self(e)&&e.kind===arg&&e.build>=.999&&e.hp>0);
   if(!sites.length){toast('Пока нет готовых зданий · '+name(arg));return;}
   changeSelection(sites.map(e=>e.id));return;
  }
  case 'group':group(+arg);return;
  case 'only':{
   const kind=picked().filter(e=>e.kind===arg);
   if(append&&kind.some(e=>woundTier(e)>=0)){
    const injured=kind.filter(e=>woundTier(e)>0);
    if(injured.length)changeSelection(injured.map(e=>e.id));
   }else changeSelection(kind.map(e=>e.id));
   return;
  }
  case 'all-units':selectAllUnits();return;
  case 'idle-workers':selectIdleWorkers(append);return;
  case 'lock-camera':focusHQ(false);return;case 'arena-select':if(arena&&canChoose())changeSelection([...entityById.values()].filter(e=>self(e)&&e.hp>0&&mobiles.has(e.kind)).map(e=>e.id));return;case 'workers':quickWorker();return;case 'scout':quickScout();return;
  case 'touch-order':touchOrders=!touchOrders;if(touchOrders)mode=null;paintHUD();return;
  case 'special':{const b=own()[0];if(b)call({op,ids:[b.id],kind:arg});return;}
  case 'relocate':{const b=own()[0];if(b){setMode({op,id:b.id});toast('Выберите свободную точку по прямой')}return;}
  case 'build-menu':if(!workers().length){toast('Для стройки нужен рабочий','warning');return;}buildMenu=!buildMenu;
   if(buildMenu&&!helpDone&&stage<=1&&(playsIris()||workers().some(e=>e.action==='mine')))stage=2;
   setMode(null);return;
  case 'build-back':buildMenu=false;setMode(null);return;
  case 'build':{if(!buildKinds.includes(arg)||!workers().length)return;const no=locked('build',arg);if(no&&!(no.startsWith('Не хватает')&&hasPaidBuild(state,arg,you))){toast(no,'warning');return;}setMode(mode?.kind===arg?null:{op,kind:arg});return;}
  case 'production-tab':if((arg==='units'||arg==='research')&&fields['production-tabs']&&!fields['production-tabs'].hidden){productionTab=arg;syncProductionTabs();paintGuide();}return;
  case 'train':{
   const prod=producers().filter(e=>canProduce(e,arg)),ready=prod.filter(e=>e.build>=.999&&!e.dismantling&&!e.moving&&!e.morph);
   // Series eligibility is atomic in the match. Do not send three writes
   // or guess resources from a snapshot that can race another order.
   if(arg==='siphon'){
    if(ready.length!==1||prod.length!==1||append){toast('Выберите один готовый Исток для одного Сифона','warning');return;}
    const no=locked('train',arg,prod);if(no){toast(no,'warning');return;}
    setMode({op:'siphon',id:ready[0].id});toast('Выберите свободную жилу у Истока');return;
   }
   const no=append&&ready.length?'':locked('train',arg,prod);
   if(no){toast(no,'warning');return;}
   call({op,ids:ready.map(e=>e.id),kind:arg,...(append?{count:3}:{})});return;
  }
  case 'tech':{const t=personalTech(own());if(t?.id!==arg||techState(arg)?.state!=='available'||!own().some(e=>e.kind===t.building&&e.build>=.999&&!e.dismantling))return;
   if(t.id==='bastion_symbiosis'&&own().filter(e=>e.kind===t.building&&e.build>=.999).length!==1){toast('Выберите один Яйцеклад','warning');return;}
   if(state.ore<t.cost)toast(`Не хватает ${money(t.cost-state.ore)} соли`,'warning');else call({op,kind:arg,...(arg==='bastion_symbiosis'?{ids:own().filter(e=>e.kind===t.building&&e.build>=.999).map(e=>e.id)}:{})});return;}
  case 'tech-info':{const t=personalTech(own());if(t)toast(t.desc);return;}
  case 'orders':if(canChoose()&&(queueOpen||hasOrderDetails(producers()))){queueOpen=!queueOpen;paintHUD();if(queueOpen)fields['queue-drawer'].querySelector('button')?.focus();else fields.queue.querySelector('button')?.focus();}return;
  case 'producer':{const b=entityById.get(+arg);if(self(b)&&buildings.has(b.kind)){smoothFocus(b.x,b.y+1);}}return;
  case 'cancel-brood':{const a=own();if(a.length===1&&a[0].kind==='bastion_cocoon'&&a[0].broodOrderId)call({op:'cancel',ids:[a[0].id],target:a[0].broodOrderId});return;}
  case 'cancel-morph':{const a=own();if(a.length===1&&a[0].morph&&a[0].morphOrderId&&playsBastion()&&rules.production?.bastion)call({op:'cancel',kind:'morph',ids:[a[0].id],target:a[0].morphOrderId});return;}
  case 'cancel-order':{const [id,target]=arg.split(',').map(Number),b=entityById.get(id);
   if(self(b)&&b.orders?.some(o=>o.id===target))call({op:'cancel',ids:[id],target});return;}
  case 'clear-rally':{const b=entityById.get(+arg);if(self(b)&&b.rally)call({op:'rally',ids:[b.id],kind:'clear'});return;}
  case 'cancel':{const list=own(),b=list.length===1&&list[0];if(b?.kind==='bastion_cocoon'&&b.broodOrderId){execute('cancel-brood');return;}if(b&&buildings.has(b.kind)&&b.build<.999)call({op,ids:[b.id]}).then(ok=>{if(ok)toast(b.kind==='siphon'?'Стройка Сифона отменена':'Возвращено '+Math.round(getSpec(b.kind).cost*.7)+' соли')});else if(!movers().length)execute('orders');return;}
  case 'rally':if(!producers().some(e=>buildings.has(e.kind)&&e.build>=.999)){toast('Выберите готовый штаб или цех','warning');return;}break;
  case 'hold':{if(append&&state.w>89){toast('Удержание позиции не добавляется в очередь','warning');return;}const ids=movers().map(e=>e.id);if(ids.length)call({op,ids,...(append?{append:true}:{})});else toast('Выберите своих юнитов','warning');setMode(null);return;}
  case 'undo-step':{
   if(modal||!canChoose()||undoStepPending)return;
   const ids=queuedMovers().map(e=>e.id);if(!ids.length)return;
   undoStepPending=true;paintHUD();
   call({op,ids}).then(()=>{undoStepPending=false;if(!destroyed)paintHUD();});return;
  }
  case 'stop':{const ids=own().filter(e=>mobiles.has(e.kind)||e.kind==='tower').map(e=>e.id);if(ids.length)call({op,ids});else toast('Выберите своих юнитов','warning');setMode(null);return;}
  case 'split-mines':if(!playsIris())void splitMines();return;
  case 'dismantle':if(workers().length!==1||players.get(you)?.faction!=='forge'){toast('Выберите одного Клепальщика','warning');return;}break;
  case 'support':if(!movers().some(e=>e.kind==='repairer')){toast('Для сопровождения выберите Сварщика.','warning');return;}break;
  case 'mine':if(playsIris())return;if(!workers().length){toast('Нюхать соль могут только рабочие','warning');return;}break;
  case 'assault':if(!attackers().length&&!movers().length){toast('Нужен боевой юнит','warning');return;}break;
  case 'patrol':if(!scouts().length){toast('Для патруля выберите разведчиков','warning');return;}break;
  case 'move':if(!movers().length){toast('Выберите своих подвижных юнитов','warning');return;}break;
  case 'ping-type':if(teamSignals()&&canChoose()&&mode?.op==='ping')setMode(choosePingMode(mode,arg));return;
  case 'ping':if(teamSignals()){if(canChoose())setMode(choosePingMode(mode));return;}break;default:return;
  }setMode(mode?.op===op?null:{op});
 }
 function mouseDown(e){if(modal||!state||input||!([0,1,2].includes(e.button)))return;e.preventDefault();surface.focus({preventScroll:true});const p=point(e);pointer=p;hideEntityTip();
  const type=e.pointerType==='touch'?'touch':e.button===1?'pan':e.button===2?'context':'select';input={id:e.pointerId,x:p.x,y:p.y,toX:p.x,toY:p.y,type,shift:e.shiftKey,when:performance.now(),did:false,baseX:camera.x,baseY:camera.y};surface.setPointerCapture?.(e.pointerId);
  if(type==='touch')input.hold=later(()=>{if(input?.id===e.pointerId&&!input.did&&!mode){input.did=true;input.signed=true;order(toWorld(input.x,input.y));}},450);
 }
 function mouseMove(e){const p=point(e);pointer=e.pointerType==='touch'?null:p;if(input?.id===e.pointerId){input.toX=p.x;input.toY=p.y;
  if(Math.hypot(p.x-input.x,p.y-input.y)>5){input.did=true;clearTimeout(input.hold);}
  if(input.type==='pan'||(input.type==='touch'&&input.did&&!input.signed&&!mode&&!touchOrders)){camera.x=input.baseX-(p.x-input.x)/camera.z;camera.y=input.baseY-(p.y-input.y)/camera.z;clampCamera();}
 }refreshHover();}
 function mouseUp(e){if(!input||input.id!==e.pointerId)return;const p=point(e),q=input;input=null;clearTimeout(q.hold);try{surface.releasePointerCapture?.(e.pointerId);}catch{}
  if(!worldReleaseAllowed(e,surface,(x,y)=>document.elementFromPoint(x,y)))return;
  if(q.type==='context'){
   if(mode){setMode(null);return;}
   if(canChoose())order(toWorld(p.x,p.y),null,q.shift,false,true);
   return;
  }
  if(q.type==='pan')return;
  if(q.type==='touch'&&q.did)return;
  if(q.did&&mode?.op==='ping'&&teamSignals())return;
  if(mode||touchOrders){order(toWorld(p.x,p.y),mode,q.shift);return;}
  if(q.did){const a=toWorld(Math.min(q.x,p.x),Math.min(q.y,p.y)),b=toWorld(Math.max(q.x,p.x),Math.max(q.y,p.y));const es=ownInView(a,b),m=es.filter(v=>mobiles.has(v.kind));const ids=worldSelectionTargets((m.length?m:es).map(v=>v.id),arena);if(ids)changeSelection(ids,q.shift,false);return;}
  const at=toWorld(p.x,p.y),hit=nearby(at,null,'mobile');
  if(!hit&&!q.shift){const i=publicDepositMarker(state,at,radius('ore',rules)+4/camera.z);if(i>=0){changeSelection([]);inspectedDeposit=i;paintHUD();return;}}
  const now=performance.now();if(hit&&self(hit)&&hit.kind===lastPick&&now-lastPickAt<300&&!q.shift){const es=ownInView(toWorld(0,0),toWorld(W,H),hit.kind);changeSelection(es.map(a=>a.id));lastPick=null;return;}
  lastPick=hit?.kind||null;lastPickAt=now;const ids=worldSelectionTargets(hit?[hit.id]:[],arena&&!q.shift);if(ids)changeSelection(ids,q.shift,q.shift);
 }
 function fromMini(e){const p=point(e,mini);const b=miniBoundsLast||miniBounds(mw,mh,state?.w,state?.h);if(!b.s)return null;return{x:clamp((p.x-b.x)/b.s,0,state.w-.001),y:clamp((p.y-b.y)/b.s,0,state.h-.001)};}
 function radarOre(p){const scale=(miniBoundsLast||miniBounds(mw,mh,state.w,state.h)).s;let best=null,dd=(3.5/Math.max(.5,scale))**2;
  // Resolve the public marker first, so a hidden/depleted deposit does not
  // silently snap to a different visible vein in the same few screen pixels.
  let marker=null;
  for(const d of state.deposits||[]){const distance=(p.x-d.x)**2+(p.y-d.y)**2;if(distance<dd){marker=d;dd=distance;}}
  if(marker){
   for(const e of state.entities||[])if(e.kind==='ore'&&e.hp>0&&(e.x-marker.x)**2+(e.y-marker.y)**2<.0036)return e;
   return null;
  }
  for(const e of state.entities||[])if(e.kind==='ore'&&e.hp>0){const d=(p.x-e.x)**2+(p.y-e.y)**2;if(d<dd){best=e;dd=d;}}return best;}
 function miniDown(e){
  if(modal||!state)return;e.stopPropagation();e.preventDefault();const p=fromMini(e);if(!p)return;
  if(mode?.op==='ping'){
   if(teamSignals()&&e.button!==0){if(e.button===2)setMode(null);return;}
   order(p,mode);return;
  }
  if(mode?.kind){if(e.button===2)setMode(null);else smoothFocus(p.x,p.y);return;}
  if(mode?.op==='patrol'){if(e.button===2)setMode(null);else if(e.button===0)order(p,mode,e.shiftKey,true);return;}
  if(mode?.op==='rally'||mode?.op==='relocate'){if(e.button===2)setMode(null);else if(e.button===0)order(p,mode,false,true);return;}
  if(e.button===2||touchOrders||mode?.op==='assault'||mode?.op==='move'){
   if(!canChoose())return;
   const scale=(miniBoundsLast||miniBounds(mw,mh,state.w,state.h)).s;
   const obj=objectives.find(v=>Math.hypot(v.x-p.x,v.y-p.y)*scale<=(touch?6.5:4.7));
   if(obj&&attackers().length&&(!mode||mode.op==='assault'))order(obj,{op:'assault',station:true},e.shiftKey,true,e.button===2&&!mode);
   else order(obj&&mode?.op==='move'?obj:p,mode,e.shiftKey,true,e.button===2);
  }else if(e.button===0){miniDrag=e.pointerId;mini.setPointerCapture?.(e.pointerId);smoothFocus(p.x,p.y);}
 }
 function miniMove(e){if(miniDrag===e.pointerId){const p=fromMini(e);if(p)smoothFocus(p.x,p.y);}}
 function wheel(e){if(!state||modal)return;e.preventDefault();if(e.deltaY)zoomAt(Math.exp(-clamp(e.deltaY*(e.deltaMode===1?19:1),-230,230)*.00145),point(e));}
 function keyDown(e){if(destroyed||e.isComposing)return;
  if(e.key==='Escape')dismissPurchaseTip();
  if(modal){if(e.code==='Escape'){e.preventDefault();closeModal();}else if(e.code==='Tab'){const controls=[...fields.modal.querySelectorAll('button')];const first=controls[0],last=controls[controls.length-1];if(e.shiftKey&&document.activeElement===first){e.preventDefault();last?.focus();}else if(!e.shiftKey&&document.activeElement===last){e.preventDefault();first?.focus();}}return;}
  if(['INPUT','SELECT','TEXTAREA'].includes(e.target?.tagName)||e.target?.isContentEditable)return;
  if(e.code==='Enter'&&e.shiftKey&&!e.ctrlKey&&!e.metaKey&&!e.altKey&&e.target instanceof HTMLButtonElement&&e.target.matches('[data-stack-wounds]')){
   e.preventDefault();if(!e.repeat)execute(e.target.dataset.action,true);return;
  }
  if(e.code==='Backspace'&&!e.ctrlKey&&!e.metaKey&&!e.altKey&&!e.shiftKey&&canChoose()&&queuedMovers().length){
   e.preventDefault();if(!e.repeat)execute('undo-step');return;
  }
  if(e.code.startsWith('Arrow')){e.preventDefault();keys.add(e.code);return;}if(e.repeat)return;
  const number=e.code.match(/^(?:Digit|Numpad)([1-9])$/);if(number){if(e.metaKey||e.altKey)return;e.preventDefault();group(+number[1],e.ctrlKey||e.shiftKey);return;}
  if(e.ctrlKey||e.metaKey||e.altKey)return;
  switch(e.code){
   case 'F2':e.preventDefault();selectAllUnits();return;
   case 'F1':e.preventDefault();openModal('help');return;
   case 'Escape':{
    e.preventDefault();
    switch(hudEscapeAction({queueOpen,mode,touchOrders,buildMenu,selected:selected.size,defeated:active.disposition==='defeated',arena})){
     case 'orders':execute('orders');break;
     case 'cancel-mode':touchOrders=false;setMode(null);break;
     case 'close-build':buildMenu=false;paintHUD();break;
     case 'legacy-clear':changeSelection([]);break;
     case 'menu':openModal('menu');break;
    }
    return;}
   case 'Space':if(e.target instanceof HTMLButtonElement&&e.target.matches(':focus-visible')&&(e.target.matches('.game-station,.game-score-heading,.game-radar-threat')||!lastThreat&&!homeCue))return;e.preventDefault();focusThreat();return;
   case 'Home':e.preventDefault();focusHQ(e.shiftKey);return;
   case 'KeyH':e.preventDefault();if(e.shiftKey)focusHQ(true);else if(canChoose()&&movers().length)execute('hold');else if(canChoose())focusHQ(false);return;
   case 'KeyZ':if(canChoose()){e.preventDefault();selectIdleWorkers(e.shiftKey);}return;
   case 'Equal':case 'NumpadAdd':e.preventDefault();execute('zoom-in');return;
   case 'Minus':case 'NumpadSubtract':e.preventDefault();execute('zoom-out');return;
  }
  if(!canChoose())return;
  if(e.code==='KeyE'&&!buildMenu&&!movers().length&&mode?.op!=='ping'&&trainChoices().includes('spider_pair')){
   e.preventDefault();execute('train:spider_pair',e.shiftKey);return;
  }
  const a={KeyC:'patrol',KeyM:'move',KeyA:'assault',KeyE:'mine',KeyG:'split-mines',KeyS:'stop',KeyJ:'workers',KeyV:'scout',KeyB:'build-menu',KeyX:'cancel',KeyP:'ping',KeyF:'rally'}[e.code];if(a&&(!arena||['move','assault','stop','patrol'].includes(a))){e.preventDefault();execute(a);return;}
  if(e.code==='KeyU'&&!buildMenu&&!movers().length){const t=personalTech(own());if(t){e.preventDefault();execute('tech:'+t.id);}return;}
  const i=productionKeys.indexOf(e.code.slice(3));if(i<0||!e.code.startsWith('Key'))return;
  if(mode?.op==='ping'&&teamSignals()){if(i<3){e.preventDefault();execute('ping-type:'+pingChoices[i+1].id);}return;}
  const kind=buildMenu?buildKinds[i]:movers().length?null:productionRoster(trainChoices()).find(o=>o.key===productionKeys[i])?.kind;
  if(kind){e.preventDefault();execute((buildMenu?'build:':'train:')+kind,!buildMenu&&e.shiftKey);}
 }
 function startFrame(){if(!frameId&&!destroyed&&!document.hidden)frameId=requestAnimationFrame(frame);}
 function resetFrameStats(){windowStart=0;drawSamples.clear();frameSamples.clear();lastFrame=0;lastStats=0;}
 function frame(now){const visual=gameNow(now);frameId=0;if(destroyed||document.hidden)return;startFrame();const gap=lastFrame?now-lastFrame:0;const step=Math.min(40,gap||16.667);lastFrame=now;if(gap>0){frameSamples.push(gap);if(state&&W&&H)detail.sample(now,gap,quality,!!modal);}
  if(state&&!modal){let vx=Number(keys.has('ArrowRight'))-Number(keys.has('ArrowLeft')),vy=Number(keys.has('ArrowDown'))-Number(keys.has('ArrowUp'));if(edgeScroll&&pointer&&(!input||input.type==='select')&&window.innerWidth>700){const r=1.5,edge=15;const safeY=pointer.y>75&&pointer.y<H-120;if(safeY){if(pointer.x<edge)vx-=r*(1-clamp(pointer.x,0,edge)/edge);if(pointer.x>W-edge)vx+=r*(1-clamp(W-pointer.x,0,edge)/edge);}if(pointer.x>210&&pointer.x<W-210){if(pointer.y<8)vy-=r*(1-clamp(pointer.y,0,8)/8);if(pointer.y>H-8)vy+=r*(1-clamp(H-pointer.y,0,8)/8);}}
   if(vx||vy){const f=step*.42*cameraSpeed/camera.z;camera.x+=f*vx;camera.y+=f*vy;clampCamera();refreshHover();}
  }
  for(let i=effects.length-1;i>=0;i--)if(visual-effects[i].at>effects[i].ms)effects.splice(i,1);if(feed.some(e=>visual-e.at>10500)){for(let j=feed.length-1;j>=0;j--)if(visual-feed[j].at>10500)feed.splice(j,1);paintFeed();}
  if(state&&W&&H){syncWorld();const d=performance.now();painter.draw({now:visual,camera,W,H,dpr,selected,hover,drag:input?.type==='select'&&input.did&&!mode?input:null,effects,mode,rules,you,relation,quality:detail.current(quality)});if(now-lastMini>graphics[detail.current(quality)].radarMS){lastMini=now;miniBoundsLast=painter.drawMini({W:mw,H:mh,dpr:miniDpr,camera,rules,you,relation,selected,effects,now:visual,sceneW:W,sceneH:H,showOwnDestination:linked&&!radarRecovering&&canChoose()});paintRadarHeader(visual);}const drawn=performance.now()-d;drawSamples.push(drawn);if(!active?.pause?.paused)frameMetric(active,state,quality,painter.lite,surface,gap,drawn,now,dpr);}
  if(now-lastStats>990){
   if(miningRate.stale(visual))clearMiningRate();
   if(idleWorkers.length&&!workerViewFresh())refreshIdleWorkers();
   lastStats=now;const avg=frameSamples.average();perf={fps:avg?Math.round(1000/avg):0,p95FrameMS:frameSamples.p95(),p95DrawMS:drawSamples.p95()};perfNode.textContent=`${painter.lite?'LITE':'FULL'} · ${graphics[quality].name.toUpperCase()} · ${perf.fps||'—'} FPS`;perfNode.title=`${perf.fps} FPS · поле ${surface.width}×${surface.height} · кадр P95 ${perf.p95FrameMS} мс · Canvas P95 ${perf.p95DrawMS} мс · нажмите для параметров`;}
 }
 listen(host,'dblclick',e=>{
  const action=e.target.closest('[data-action]')?.dataset.action;
  if(action?.startsWith('sites:')&&canChoose()){
   const site=own().find(b=>b.kind===action.slice(6));if(site)smoothFocus(site.x,site.y);
  }
 });
 listen(host,'contextmenu',e=>{
  e.preventDefault();
  const t=e.target.closest('[data-action]');
  if(!t||t.disabled||modal||!canChoose()||e.button!==2)return;
  const a=t.dataset.action;
  if(a.startsWith('train:'))execute(a,true);
  else if(a.startsWith('group:'))group(Number(a.slice(6)),true);
 });
 listen(surface,'pointerdown',mouseDown);listen(surface,'pointermove',mouseMove);listen(surface,'pointerup',mouseUp);listen(surface,'pointercancel',mouseUp);listen(surface,'pointerleave',()=>{if(!input){pointer=null;hover=null;hideEntityTip();if(mode?.kind)refreshBuildHint();}});listen(surface,'contextmenu',e=>e.preventDefault());listen(surface,'wheel',wheel,{passive:false});
 listen(mini,'pointerdown',miniDown);listen(mini,'pointermove',miniMove);listen(mini,'pointerup',()=>miniDrag=null);listen(mini,'pointercancel',()=>miniDrag=null);listen(mini,'contextmenu',e=>e.preventDefault());
 listen(host,'click',e=>{const t=e.target.closest('[data-action]');if(!t||!host.contains(t)||(t.classList.contains('game-modal-backdrop')&&e.target!==t))return;execute(t.dataset.action,e.shiftKey);});
 function clearInput(){purchaseHover=null;purchaseFocus=null;dismissPurchaseTip();keys.clear();clearTimeout(input?.hold);input=null;pointer=null;hover=null;hideEntityTip();if(mode?.kind)refreshBuildHint();miniDrag=null;lastFrame=0;}
 listen(window,'keydown',keyDown);listen(window,'keyup',e=>keys.delete(e.code));listen(window,'blur',clearInput);listen(document,'visibilitychange',()=>{
  if(document.hidden){clearContextReceipt();interruptHomeContact();clearInput();cancelAnimationFrame(frameId);frameId=0;resetFrameStats();}
  else{resize();if(pendingSnap){const next=pendingSnap;pendingSnap=null;update(next,true);}startFrame();}
 });
 const ro=new ResizeObserver(resize);ro.observe(surface);ro.observe(mini);resize();update(snap);startFrame();
 function unitProbe(id){
  const m=painter.displayed.get(id),e=entityById.get(id);
  if(!m||!e)return null;
  return {authoritative:[e.x,e.y],rendered:m.rendered===painter.renderEpoch?[m.rx,m.ry]:null,windowMS:m.duration,reprojected:!!m.reappear&&gameNow()-m.reappear<155};
 }
 Object.defineProperty(host,'gameProbe',{value:()=>({camera:{...camera},width:W,height:H,selected:[...selected],perf:{...perf},worldToScreen:fromWorld,unit:unitProbe,edition:painter.lite?'lite':'full',quality,effectiveQuality:detail.current(quality),dpr,miniDpr,low:quality==='light'||quality==='minimal'}),configurable:false,writable:false});
 return{update,setLink,destroy(){destroyed=true;cancelAnimationFrame(frameId);clearTimeout(toastTimer);clearTimeout(input?.hold);clearTimeout(splitPending?.timer);ro.disconnect();for(const off of listeners)off();painter.destroy();host.remove();}};
}
