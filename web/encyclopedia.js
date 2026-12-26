import {crest,hullPortrait} from "./faction-visual.js";
import {factionNames,WORLD_LORE} from "./lore.js";
import {lite} from "./edition.js";
import {atlasMedia as originalAtlasMedia,atlasResearchArt,atlasObjectIcon} from "./atlas-media.js";
import {atlasSections,atlasCatalogMatches,atlasRestoreNav,atlasActiveSection} from "./atlas-nav.js";
import {createRaceScene,decorateCatalogCard,observeRaceLights} from "./atlas-scene.js";
import {mountBranchTree} from "./atlas-tree.js";

document.documentElement.classList.toggle('lite',lite);

const byId=id=>document.getElementById(id);
const catalog=byId('catalog'),detail=byId('detail'),query=byId('query'),category=byId('category');
const staticMode=document.body.hasAttribute('data-static');
// Atlas art is independent of the game's graphics preset. Both desktop
// paths use the same approved masters; the export embeds these same URLs.
// Lite only disables costly Atlas lighting effects, not illustration quality.
const atlasMedia=originalAtlasMedia;
// Presentation-only prototypes; routes, filters, schema and rendering rules remain shared.
document.body.dataset.theme='front';
const front=true;
const captions={forge:'Стройка и переплавка, поддержка',drift:'Переезд баз и разведка',prism:'Щиты и подкрепления',bastion:'Живая база и эволюции'};
function photo(src,cls,alt='',priority=false){const im=new Image();im.className=cls;im.alt=alt;im.decoding='async';if(priority)im.fetchPriority='high';else im.loading='lazy';im.src=src;return im;}
function sourceLink(x,compact=false){const a=entryLink(x);a.className=compact?'object-link requirement-link':'object-link';a.replaceChildren(portrait(x),make('strong',null,graphEntryName(x)));return a;}
if('scrollRestoration' in history)history.scrollRestoration='manual';
// Keep input modality independent from focus: programmatic headings and
// returning from a pointer-opened detail must not flash a keyboard outline.
let keyboardNavigation=false;
function atlasInput(keyboard){
 keyboardNavigation=keyboard;
 document.body.dataset.atlasInput=keyboard?'keyboard':'pointer';
}
atlasInput(false);
document.addEventListener('pointerdown',()=>atlasInput(false),true);
document.addEventListener('keydown',event=>{
 if(['Tab','Enter',' ','Escape','ArrowDown','ArrowUp','ArrowLeft','ArrowRight','Home','End','PageDown','PageUp'].includes(event.key))atlasInput(true);
},true);
const keyboardClick=event=>keyboardNavigation||event?.detail===0;

const catalogURL=staticMode?(document.body.dataset.catalog||'./encyclopedia-data.json'):'/api/encyclopedia';
if(staticMode){
 byId('brand').removeAttribute('href');
 byId('brand').removeAttribute('aria-label');
 byId('lobby-link').hidden=true;
 byId('static-note').hidden=false;
}
const cameFromRoom=!staticMode&&new URLSearchParams(location.search).get('from')==='lobby';
if(cameFromRoom){
 byId('lobby-link').hidden=true;
 byId('close-book').hidden=false;
 byId('room-context').hidden=false;
 byId('close-book').addEventListener('click',()=>{
  window.close();
  setTimeout(()=>{byId('room-context').textContent='Если вкладка не закрылась, переключитесь обратно на вкладку с комнатой.';},250);
 });
}
const labels={unit:'Юнит',building:'Постройка',research:'Исследование / эволюция',other:'Объект карты'};
const format=new Intl.NumberFormat('ru-RU',{maximumFractionDigits:5});
const normalize=value=>String(value??'').toLocaleLowerCase('ru').replaceAll('ё','е').trim();
let data, entries, factions, modes, route={}, searchIndex;
// The catalog retains canonical IDs and source wording. Inflect only player-facing copy.
function raceCopy(text){if(typeof text!=='string')return text;const forms={'фракция':'раса','фракции':'расы','фракций':'рас','фракцию':'расу','фракцией':'расой','фракциею':'расой','фракциями':'расами','фракциям':'расам','фракциях':'расах'};
 return text.replace(/((?:о|об|к|в|по)\s+(?:(?:этой|своей|каждой|выбранной)\s+)?)фракции(?!\p{L})/giu,'$1расе').replace(/фракц(?:иями|иям|иях|ией|иею|ия|ию|ии|ий)(?!\p{L})/giu,m=>{const z=forms[m.toLowerCase()];return m[0]==='Ф'?z[0].toUpperCase()+z.slice(1):z;});}
const plurals=new Intl.PluralRules('ru');
const noun=(n,one,few,many)=>({one,few,many})[plurals.select(n)]||many;
const make=(tag,cls,text)=>{
 const node=document.createElement(tag);
 if(cls)node.className=cls;
 if(text!==undefined)node.textContent=raceCopy(text);
 return node;
};
const fragment=()=>document.createDocumentFragment();
const matchesCategory=(entry,id)=>id==='all'||entry.category===id;

function href(faction='',entry='',view='',node='',compareTarget=''){
 const values=new URLSearchParams();
 if(faction)values.set('faction',faction);
 if(entry){values.set('entry',entry);values.set('scope',route.faction?.id||'all');}
 if(view)values.set('view',view);if(node)values.set('node',node);
 if(view==='compare'&&node&&compareTarget)values.set('with',compareTarget);
 return '#'+values.toString();
}
function parseRoute(){
 const p=new URLSearchParams(location.hash.slice(1));
 const item=entries.get(p.get('entry'));
 const faction=factions.get(p.get('faction'));
 // Older shared links must not strand the reader on a removed entry, empty
 // faction or node. Replace this history slot, preserving a known scope.
 const unknownEntry=p.has('entry')&&!item,unknownHouse=p.has('faction')&&!faction,
       unknownNode=p.has('node')&&!entries.has(p.get('node'));
 if(unknownEntry||(!item&&unknownHouse)||unknownNode){
  const home=unknownEntry?(factions.get(p.get('scope'))||faction):faction;
  const tree=!!home&&!unknownEntry&&p.get('view')==='tree',compare=!unknownEntry&&p.get('view')==='compare';
  history.replaceState({...history.state,atlasFilter:home?.id||'all'},'',href(home?.id,'',tree?'tree':compare?'compare':''));
  return {item:null,faction:home,tree,compare,node:null,removed:true};
 }
 // The card's owner is NOT a catalog filter. Old links containing only entry or
 // entry+faction still open the same card; on a fresh page their scope is All.
 const filterId=item?(p.get('scope')??history.state?.atlasFilter??route.faction?.id??'all'):faction?.id;
 const compare=!item&&p.get('view')==='compare',node=p.get('node');
 const base=entries.get(node),target=entries.get(p.get('with'));
 const compareTarget=compare&&base&&target&&base.category===target.category&&base.id!==target.id?target.id:'';
 // The second object is a stable ID, not a display name. Bad/old links
 // keep the valid first object and leave the second picker available.
 if(compare&&p.has('with')&&!compareTarget)history.replaceState(history.state,'',href(faction?.id,'','compare',node));
 return {item,tree:!item&&!!faction&&p.get('view')==='tree',compare,node,compareTarget,faction:factions.get(filterId)};
}
const isEvolution=x=>x?.category==='research'&&x.role==='Эволюция';
const catalogType=x=>x?.category==='research'?(playerText(x.role)||labels.research):labels[x?.category];
// Presentation-only catalog symbol IDs; authoritative research/roles stay in data.
const atlasLogoIds=new Set(["forge","drift","prism","bastion"]);
const atlasResearchIds=new Set(["forge:field_repair","forge:armor","forge:line","drift:interception","prism:deep_sight","prism:gate","bastion:bastion_symbiosis","bastion:mother","bastion:queen","bastion:hatch","bastion:flesh","bastion:carrier","bastion:uterus","bastion:ridge","bastion:stinger","bastion:tumors","bastion:overgrowth"]);
function atlasRaceMark(box,house,size=24){
 if(!atlasLogoIds.has(house)){box.innerHTML=crest(house,size);return;}
 const logo=make('span','atlas-race-logo');logo.dataset.atlasLogo=house;
 logo.setAttribute('aria-hidden','true');logo.style.setProperty('--atlas-mark-size',size+'px');box.append(logo);
}
function atlasResearchGlyph(entry){
 if(entry?.category!=='research'||!atlasResearchIds.has(entry.id))return null;
 const glyph=make('span','atlas-research-glyph');glyph.dataset.atlasResearch=entry.id;glyph.setAttribute('aria-hidden','true');return glyph;
}
// All images are resolved by the media module, including embedded/offline
// URLs. Small views prefer the exact HUD research glyph, then the item icon
// or actual actor hull. Never disguise a missing subject as a faction logo.
function portrait(entry,faction,small=false,legacyArt=false){
 const house=entry?.faction||faction?.id||'';
 const box=make('span','insignia');
 box.dataset.house=house;
 box.setAttribute('aria-hidden','true');
 if(!entry){atlasRaceMark(box,house,small?16:34);return box;}
 const research=atlasResearchGlyph(entry),hull=hullPortrait(entry.key,house,isEvolution(entry)?entry.key:undefined);
 if(research){box.append(research);return box;}
 const subject=atlasObjectIcon[entry.id],poster=atlasMedia[entry.id]?.poster;
 const backup=()=>{
  if(hull)box.innerHTML=hull;
  else if(poster&&poster!==subject){
   const fallback=photo(poster,'atlas-object-icon','');
   fallback.addEventListener('error',()=>box.replaceChildren(),{once:true});
   box.replaceChildren(fallback);
  }else box.replaceChildren();
 };
 if(subject){
  const image=photo(subject,'atlas-object-icon','');
  image.addEventListener('error',backup,{once:true});box.append(image);
 }else if(hull)box.innerHTML=hull;
 else if(poster){
  const image=photo(poster,'atlas-object-icon','');
  image.addEventListener('error',()=>box.replaceChildren(),{once:true});box.append(image);
 }
 return box;
}
function researchImage(entry,cls='atlas-research-large',priority=false){
 const src=atlasResearchArt[entry.id];
 if(src){
  const image=photo(src,cls,'',priority);
  image.dataset.atlasResearch=entry.id;
  image.addEventListener('error',()=>{
   const glyph=atlasResearchGlyph(entry);
   if(glyph){glyph.classList.add(cls);image.replaceWith(glyph);}
  },{once:true});
  return image;
 }
 const glyph=atlasResearchGlyph(entry);
 if(glyph){glyph.classList.add(cls);return glyph;}
 return portrait(entry);
}
function factionLink(faction){
 const a=make('a','faction');
 a.href=href(faction?.id);
 a.dataset.house=faction?.id||'';
 if(faction)atlasRaceMark(a,faction.id,20);
 a.append(document.createTextNode(faction?.name||'Все расы'));
 return a;
}
function linksRow(title,ids){
 const list=make('ul','related');
 for(const id of ids||[]){
  const entry=entries.get(id);
  if(!entry)continue;
  const item=make('li');
  item.append(sourceLink(entry));
  list.append(item);
 }
 if(list.childElementCount)detail.append(make('h3',null,title),list);
}
function entryLink(entry){
 const a=make('a',null,entry.name);
 a.href=href('',entry.id);
 a.dataset.open='';
 return a;
}
// Display only. Numeric game values, identities and links remain in API/CLI.
// Distances use the UI convention: 1 cell = 1 conventional metre.
const visibleUnitStats = Object.freeze({
 cost:'Стоимость',time:'Время',pop:'Занимаемые места',providesCap:'Дополнительные места',
 salvage:'Возврат соли при потере',cargo:'Груз за рейс',
 crew:'Рабочих на жилу без замедления',mining:'Время добычи',richMining:'Время добычи на богатой жиле Разлома',
 crowdDelay:'Задержка за лишнего рабочего',hp:'Здоровье',shield:'Щит',armor:'Броня',
 buildingShieldPause:'Пауза перед восстановлением щита',buildingShieldRecovery:'Восстановление щита',
 armed:'Может атаковать',damage:'Урон за попадание',interval:'Время между атаками',
 minRange:'Минимальная дальность атаки',range:'Дальность атаки',setup:'Подготовка к атаке',
 repairRange:'Дальность ремонта',coverRange:'Дальность прикрытия',coverPool:'Защитный запас Звена',coverRecoveryPause:'Пауза восстановления запаса',coverRecoveryRate:'Восстановление запаса',speed:'Скорость движения',
 sight:'Обзор',stationarySight:'Обзор после остановки',pulseSight:'Обзор во время импульса',
 afterSpeed:'Скорость после исследования',afterSight:'Обзор в движении после исследования',
 afterStationarySight:'Обзор после остановки после исследования',
 organHealRate:'Восстановление здоровья вне боя',organHealPause:'Пауза до восстановления здоровья',
 armorPierce:'Пробитие брони',lineDamage:'Урон по следующим целям',lineTargets:'Целей в одной линии',evolvedRange:'Дальность с эволюцией',
 larvaInitial:'Личинок в начале матча',larvaCapacity:'Запас личинок',larvaBirth:'Время рождения личинки',larvaCost:'Личинок на заказ',orphanLifetime:'Живёт без Матки',
 slimeBaseRadius:'Начальный радиус слизи',slimeRootStep:'Время расширения слизи на один шаг',tumorInterval:'Интервал роста Опухолей',tumorLimit:'Опухолей на одно Корневище',
 extractBatch:'Соль за цикл',sourceRange:'Дальность от Истока до жилы',
 capture:'Может захватывать точки',captureRadius:'Радиус захвата',
 captureTime:'Время захвата нейтральной точки',stealTime:'Время перехвата точки'
});
const visibleMapsStats = Object.freeze({});
const visibleModesStats = Object.freeze({goal:'Очков для победы',startSalt:'Начальный запас соли',capacity:'Лимит мест на игрока'});
const atlasNumber=new Intl.NumberFormat('ru-RU',{maximumFractionDigits:5});
function uiStatUnit(unit){
 return ({'кл.':'м','кл./с':'м/с','шагов':'м','клеток':'м','клеток/с':'м/с','ед.':'','ед./с':'ед./с'})[unit]??unit??'';
}
function publicStats(item, definitions){
 const stats=item?.stats||{};
 const labels=item?.category?visibleUnitStats:item?.formats?visibleMapsStats:visibleModesStats;
 const rows=[];
 for(const [key,label] of Object.entries(labels)){
  const value=stats[key];if(value==null)continue;
  const def=(definitions||[]).find(d=>d.key===key);if(!def)continue;
  let shown=label;
  if(key==='time'){
   if(item.category==='building')shown='Время строительства';
   else if(item.category==='unit')shown=item.faction==='bastion'?'Время выращивания':'Время производства';
   else if(/эволюц/i.test(item.role||''))shown='Время эволюции';
   else if(/модуль/i.test(item.role||''))shown='Время установки модуля';
   else if(item.role==='Перенос места выпуска'){if(value===0)continue;shown='Время переключения';}
   else shown='Время исследования';
  }
  rows.push({key,label:shown,value,unit:uiStatUnit(def.unit)});
 }
 return rows;
}
function statText(row){
 if(row==null||row.value==null)return '—';
 const {value,key,unit}=row;
 if(typeof value==='boolean')return value?'Да':'Нет';
 if(['larvaInitial','larvaCapacity','larvaCost'].includes(key))return atlasNumber.format(value);
 if(key==='salvage'&&value===0)return 'Нет';
 if(key==='cost'&&value===0)return 'Бесплатно';
 if(key==='time'&&value===0)return 'Мгновенно';
 if(typeof value==='number')return atlasNumber.format(value)+(unit?' '+unit:'');
 return String(value);
}
// A single compact sight row for cards AND comparison. Preserve raw numeric
// components in publicStats and the canonical timings/conditions in the API.
// A pulse identical to the stationary value is an alias in the current data,
// not an additional range; differing values remain visible.
const sightKeys=new Set(['sight','stationarySight','pulseSight','afterSight','afterStationarySight']);
function presentedStats(item,definitions){
 const raw=publicStats(item,definitions),partial=new Map(raw.filter(x=>sightKeys.has(x.key)).map(x=>[x.key,x]));
 if(!partial.size)return raw;
 const base=partial.get('sight'),idle=partial.get('stationarySight'),pulse=partial.get('pulseSight'),after=partial.get('afterSight'),afterIdle=partial.get('afterStationarySight');
 const parts=[];
 if(base)parts.push((idle?'В движении ':'')+statText(base));
 if(idle)parts.push('на месте '+statText(idle));
 if(pulse&&(!idle||pulse.value!==idle.value))parts.push('во время импульса '+statText(pulse));
 let value=parts.join(', ');
 if(after||afterIdle){
  const improved=[];
  if(after)improved.push((afterIdle?'в движении ':'')+statText(after));
  if(afterIdle)improved.push('на месте '+statText(afterIdle));
  value+=(value?'; после исследования: ':'После исследования: ')+improved.join(', ');
 }
 const sight={key:'sight',label:'Обзор',value,unit:''};
 let inserted=false;
 return raw.flatMap(row=>{if(!sightKeys.has(row.key))return [row];if(inserted)return [];inserted=true;return [sight];});
}
function playerText(text){return typeof text==='string'?text.trim():'';}
// Producer links already say where to obtain an object. Hide only pure generic
// production/selection instructions when the same producer is already linked;
// preserve canon requirements carrying any substantive condition, including the
// orphan-larva window. Never rewrite a condition into another gameplay rule.
const genericProducerRequirements=new Set([
 'Выберите своего рабочего и разведанное место.',
 'Выберите своего рабочего и место под постройку.',
 'Исследование требует готового здания.',
 'Выберите подходящее готовое здание.',
 'Выпускается в составе Звена.'
]);
function techRequirements(entry){
 const producers=new Set(entry?.producers||[]),seen=new Set(),out=[];
 for(const req of entry?.requirements||[]){
  const id=req.entryId,text=playerText(req.text);
  if(!id||seen.has(id))continue;
  if(producers.has(id)&&(!text||genericProducerRequirements.has(text)))continue;
  seen.add(id);out.push({...req,text});
 }
 return out;
}
// Canonical Russian game prose comes from Go. No legacy rules in this view.
function publicRole(item){return playerText(item?.role);}
function publicDescription(item){return playerText(item?.desc);}
function publicAvailability(entry){return playerText(entry?.availability);}
// The canonical prose above remains searchable and unmodified. These view
// helpers only remove repeat material when its equivalent is shown on this
// same article; preserve independent numbers, exceptions and conditions.
function displayAvailability(entry){
 let text=publicAvailability(entry);
 if(isEvolution(entry)&&techRequirements(entry).some(r=>r.entryId==='bastion:lab'&&r.text.includes('готовое')&&r.text.includes('Мутатор')))
  text=text.replace(/^Требуется готовый Мутатор\.\s*/,'');
 return text===publicDescription(entry)?'':text;
}
function visibleMechanics(item){
 const mechanics=Array.isArray(item)?item:item?.mechanics||[];
 const result=[];
 for(const original of mechanics){
  const title=playerText(original.title),desc=playerText(original.desc);
  // Map-size implementation notes and verbatim repeated availability are not
  // additional rules for the player; show every other canonical mechanic.
  if(item?.formats&&/^Размер от\s/i.test(title))continue;
  if(title==='Условия'&&desc&&desc===publicAvailability(item))continue;
  if(title||desc)result.push({...original,title,desc});
 }
 return result;
}
function displayMechanics(item){
 const desc=publicDescription(item),availability=publicAvailability(item);
 const shown=new Set(),out=[];
 // Exact, reviewed 4.3 prose. On a changed canonical sentence the rewrite
 // no longer matches, so new rules cannot accidentally disappear.
 const concise={
  'Сварщик восстанавливает больше здоровья за ту же единицу соли; отдельно появляется заказ на Залп.':{when:'Открывает Залп в Роддоме. Сварщик восстанавливает до 7 здоровья за 1 ед. соли в секунду вместо 4.',text:''},
  'Постоянное увеличение скорости, не дополнительное оружие.':{when:'Скорость всех «Соколов» растёт с 4,03 до 4,25 м/с.',text:''},
  'Обзор увеличивается в движении и после остановки. Скалы по-прежнему перекрывают видимость.':{when:'Повышает обзор Ока в движении и после остановки, включая уже выпущенные машины.',text:'Скалы по-прежнему перекрывают видимость.'},
  'Шиномонтаж восстанавливает здоровье собственных подвижных корпусов рядом без приказа ремонта.':{when:'Одновременно ремонтирует своих повреждённых подвижных юнитов поблизости. Открывает Сварщика и Заслона в Роддоме.',text:'Ремонт идёт без отдельного приказа.'},
  'Тайник даёт места для армии. Соль поступает от Сифонов.':{when:'Даёт дополнительные места для армии Ириса. Соль поступает от Сифонов, не из Тайника.',text:''}
 };
 for(const mechanic of visibleMechanics(item)){
  const text=mechanic.desc;
  if(text&&(desc.includes(text)||availability.includes(text)||shown.has(text)))continue;
  const rewrite=concise[text],next=rewrite?.when===desc?rewrite.text:text;
  if(!next&&text)continue;
  if(next)shown.add(next);
  out.push({...mechanic,desc:next});
 }
 return out;
}
function mapPlayerCounts(players){
 const counts=[...new Set(players)].filter(Number.isInteger).sort((a,b)=>a-b);
 if(!counts.length)return '';
 if(counts.length===1)return String(counts[0]);
 if(counts.every((n,i)=>n===counts[0]+i))return counts[0]+'–'+counts.at(-1);
 return counts.slice(0,-1).join(', ')+' или '+counts.at(-1);
}
function mapPlayerRows(map){
 const formats=map?.formats||[],counts=mapPlayerCounts(formats.flatMap(form=>form.players||[]));
 if(!counts)return [];
 const only=formats.length===1?formats[0].mode:'';
 return ['Игроки: '+counts+(only==='teams'?' · только команды':only==='ffa'?' · только каждый за себя':'')];
}

function showStats(entry,parent=detail){
 const shown=presentedStats(entry,data.stats).filter(x=>!['cost','time','pop','providesCap'].includes(x.key));
 if(!shown.length)return;
 const groups=[
  ['В бою',['armed','damage','interval','minRange','range','evolvedRange','lineDamage','lineTargets','armorPierce','setup','repairRange','coverRange']],
  ['Защита',['hp','shield','armor','buildingShieldPause','buildingShieldRecovery','coverPool','coverRecoveryPause','coverRecoveryRate','organHealRate','organHealPause','salvage']],
  ['Движение и обзор',['speed','sight','afterSpeed']],
  ['Добыча и производство',['cargo','crew','mining','richMining','crowdDelay','extractBatch','sourceRange']],
  ['Личинки и слизь',['larvaInitial','larvaCapacity','larvaBirth','larvaCost','orphanLifetime','slimeBaseRadius','slimeRootStep','tumorInterval','tumorLimit']],
  ['На карте',['capture','captureRadius','captureTime','stealTime']]
 ];
 const block=make('div','stat-groups'),used=new Set();
 function group(name,rows){if(!rows.length)return;const section=make('section','stat-group'),list=make('dl','stats');
  if(name)section.append(make('h4',null,name));
  for(const stat of rows){used.add(stat.key);const field=make('div');field.dataset.stat=stat.key;field.append(make('dt',null,stat.label),make('dd',null,statText(stat)));list.append(field);}
  section.append(list);block.append(section);
 }
 for(const [name,keys] of groups)group(name,shown.filter(s=>keys.includes(s.key)));group('',shown.filter(s=>!used.has(s.key)));
 parent.append(make(parent===detail?'h3':'h4',null,'Характеристики'),block);
}
function showMechanics(list,title='Как это работает',parent=detail){
 if(!list?.length)return;
 const grid=make('div','mechanics');
 for(const item of list){
  if(!item.desc&&!item.title)continue;
  const section=make('section','mechanic');
  if(item.title)section.append(make('h4',null,item.title));
  if(item.desc)section.append(make('p',null,item.desc));
  grid.append(section);
 }
 if(grid.childElementCount)parent.append(make(parent===detail?'h3':'h4',null,title),grid);
}
function showRequirements(entry){
 const req=techRequirements(entry);if(!req.length)return;
 const list=make('ul','related requirements');
 for(const need of req){
  const row=make('li'),target=entries.get(need.entryId),text=playerText(need.text),at=target?text.indexOf(target.name):-1;
  if(at>=0){
   let lead=text.slice(0,at),tail=text.slice(at+target.name.length);
   // Remove only the paired quotation marks enclosing the replaced link,
   // never quotes around other terms in the same canonical requirement.
   if(lead.endsWith('«')&&tail.startsWith('»')||lead.endsWith('"')&&tail.startsWith('"')){
    lead=lead.slice(0,-1);tail=tail.slice(1);
   }
   row.append(lead,sourceLink(target,true),tail);
  }else {if(text)row.append(text);if(target)row.append(' ',sourceLink(target,true));}
  if(row.childNodes.length)list.append(row);
 }
 if(list.childElementCount)detail.append(make('h3',null,'Что требуется'),list);
}
function showOverview(title,items){
 if(!items?.length)return;
 const section=make('section','overview-section');section.append(make('h3',null,title));const list=make('div','folds');
 for(const item of items){
  const fold=make('details','fold'),summary=make('summary',null,item.name),body=make('div','fold-body');fold.dataset.id=item.id;fold.dataset.navFold=title+':'+item.id;
  const desc=publicDescription(item);if(desc)body.append(make('p',null,desc));
  if(item.formats){for(const row of mapPlayerRows(item))body.append(make('p','map-players',row));}
  else {const shown=presentedStats(item,data.stats);if(shown.length){const dl=make('dl','mode-facts');for(const r of shown){const g=make('div');g.append(make('dt',null,r.label),make('dd',null,statText(r)));dl.append(g);}body.append(dl);}}
  const ms=displayMechanics(item);if(ms?.length)showMechanics(ms,'Как играть',body);
  fold.append(summary,body);list.append(fold);
 }
 section.append(list);detail.append(section);
}

// Fit the longest unbroken word using real font and actual title width.
// Cyrillic glyph widths vary substantially (Ш/Щ/М are wide). A fixed
// character-count estimate is only the starting size, not a guarantee.
let dossierTitleObserver=null;
function fitDossierTitle(heading){
 dossierTitleObserver?.disconnect();dossierTitleObserver=null;
 if(!heading?.closest?.('.art-dossier')||typeof document.createRange!=='function'||typeof getComputedStyle!=='function')return;
 let lastWidth=-1;
 const fit=()=>{
  const width=heading.clientWidth;
  if(width<1||width===lastWidth)return;
  lastWidth=width;heading.style.removeProperty('font-size');
  const node=heading.firstChild;
  if(node?.nodeType!==3)return;
  const range=document.createRange();let longest=0;
  for(const word of heading.textContent.matchAll(/\S+/g)){
   range.setStart(node,word.index);range.setEnd(node,word.index+word[0].length);
   for(const box of range.getClientRects())longest=Math.max(longest,box.width);
  }
  if(longest>width-2){
   const font=parseFloat(getComputedStyle(heading).fontSize);
   heading.style.fontSize=Math.max(12,font*(width-2)/longest)+'px';
  }
 };
 fit();
 if(typeof ResizeObserver==='function'){dossierTitleObserver=new ResizeObserver(fit);dossierTitleObserver.observe(heading);}
}

function intro(entry,faction){
 const head=make('header','dossier'),copy=make('div','dossier-copy');
 head.dataset.house=entry?.faction||faction?.id||'';
 const heading=make('h2',null,entry?.name||faction?.name||'Полевой атлас');
 if(entry){
  const longest=Math.max(...entry.name.split(/\s+/).map(w=>[...w].length));
  if(longest>=9)head.dataset.longTitle=String(longest);
  if(head.style?.setProperty)head.style.setProperty('--title-fit',String(Math.max(5.2,longest*(longest>=9 ? .80 : .68))));
 }
 heading.tabIndex=-1;
 const type=entry?(catalogType(entry))||'Объект':faction?'Досье расы':'Полевой атлас';
 const issue=String(faction?data.factions.findIndex(f=>f.id===faction.id)+1:0).padStart(2,'0');
 const meta=make('span','meta',faction?'Раздел '+issue+' / '+[type,entry&&faction.name].filter(Boolean).join(' · '):'Справочник SALTWARS');
 copy.append(meta,heading);
 if(entry){
  const name=publicRole(entry),glyph=atlasResearchGlyph(entry);
  if(glyph&&name===type){meta.classList.add('atlas-research-role');meta.prepend(glyph);}
  else if(glyph||name&&name!==type){
   const role=make('p','role',name!==type?name:'');
   if(glyph){role.classList.add('atlas-research-role');role.prepend(glyph);}
   copy.append(role);
  }
 }
 if(!entry&&!faction&&!route.compare){
  const stats=make('p','intro-lead');stats.append(make('b',null,String(data.factions.length)),' '+noun(data.factions.length,'раса','расы','рас'),make('i',null,' / '),make('b',null,String(data.entries.length)),' '+noun(data.entries.length,'статья','статьи','статей'));
  copy.append(stats);
 }
 if(faction&&!entry&&!route.compare){const lead=make('p','faction-caption',(faction.mechanics||[]).map(x=>x.title).filter(Boolean).join(' · '));copy.append(lead);}
 if(front&&faction&&(entry||!route.tree&&!route.compare)){
  const mark=make('span','chapter-crest');mark.setAttribute('aria-hidden','true');atlasRaceMark(mark,faction.id,72);copy.prepend(mark);
  if(!entry){
   const lead=copy.querySelector('.faction-caption');if(lead)lead.textContent=raceCopy(publicDescription(faction)||captions[faction.id]);
   
  }
 }
 head.append(copy);
 if(entry&&Object.hasOwn(atlasMedia,entry.id)){
  head.classList.add('art-dossier');
  const poster=new Image();poster.className='hero-poster';poster.alt='';poster.decoding='async';poster.fetchPriority='high';
  poster.addEventListener('error',()=>{
   poster.remove();
   if(entry.category==='research'){
    head.classList.add('research-dossier');head.prepend(researchImage(entry,'hero-research-art',true));
   }else{
    head.classList.remove('art-dossier');head.append(portrait(entry,faction,false,true));
   }
  },{once:true});
  poster.src=atlasMedia[entry.id].poster;head.prepend(poster);
 }else if(entry?.category==='research'){
  head.classList.add('art-dossier','research-dossier');
  head.prepend(researchImage(entry,'hero-research-art',true));
 }else if(entry?.id==='bastion:bastion_pair'||entry?.id==='bastion:spider_pair'){
  // Paired order, not a third creature: reuse only the actual children's existing art.
  const components=(entry.produces||[]).map(id=>entries.get(id)).filter(x=>x&&atlasMedia[x.id]?.poster);
  if(components.length){
   const deck=make('div','atlas-pair-pictures');deck.setAttribute('aria-label','Состав заказа');
   for(const x of components){const a=entryLink(x);a.replaceChildren(photo(atlasMedia[x.id].poster,'atlas-pair-photo',''),make('strong',null,entry.id==='bastion:spider_pair'?x.name+' ×2':x.name));deck.append(a);}
   head.append(deck);
  }else head.append(portrait(entry,faction,false,true));
 }else if(entry){
  head.append(portrait(entry,faction,false,true));
 }
 if(faction&&!entry&&!route.tree&&!route.compare){
  if(faction.id==='bastion'){
   head.classList.add('ostov-intro');
   // Editorial title from the approved V4 direction, not a second catalog.
   const lead=copy.querySelector('.faction-caption');if(lead)lead.textContent='Колония начинается с Матки.';
  }else{
   head.classList.add('house-cover');const src=coverImage(faction.id);if(src)head.prepend(photo(src,'chapter-art','',true));
  }
 }
 return {head,heading};
}
// Only the Ostov overview gets this spatial opening. Each link, name,
// purpose, description and poster still resolves to the current catalog.
const ostovFirstSentence=value=>value.match(/^[^.!?]+[.!?]?/)?.[0].trim()||value;
function ostovChapter(head){
 const stage=make('section','ostov-stage');stage.setAttribute('aria-label','Остов: постройки');stage.append(head);
 const grid=make('nav','ostov-features');grid.setAttribute('aria-label','Ключевые постройки');
 for(const [i,key] of ['hq','yard','depot'].entries()){
  const entry=entries.get('bastion:'+key),poster=entry&&atlasMedia[entry.id]?.poster;
  if(!entry||entry.faction!=='bastion'||!poster)continue;
  const a=entryLink(entry);a.className='ostov-feature-card race-feature-card';a.dataset.specimen=key;a.dataset.entry=entry.id;
  const surface=make('span','ostov-surface');
  const picture=make('span','ostov-picture');picture.append(photo(poster,'ostov-poster','',key==='hq'));
  const caption=make('span','ostov-caption'),meta=make('span','ostov-meta');
  meta.append(make('span','ostov-number',String(i+1).padStart(2,'0')),make('span',null,publicRole(entry)||labels[entry.category]));
  const name=make('strong','ostov-name',entry.name),arrow=make('span','ostov-arrow');arrow.setAttribute('aria-hidden','true');
  caption.append(meta,name,arrow);
  const description=publicDescription(entry);if(description)caption.append(make('span','ostov-description',ostovFirstSentence(description)));
  surface.append(picture,caption);a.replaceChildren(surface);
  for(const classname of ['ostov-contact-one','ostov-contact-two','ostov-lobe']){
   const layer=make('span','ostov-tissue '+classname);layer.setAttribute('aria-hidden','true');a.append(layer);
  }
  grid.append(a);
 }
 if(grid.childElementCount){stage.append(make('h3','ostov-section-label','Постройки'),grid);}
 return stage;
}
function coverImage(id){return atlasMedia[({forge:'forge:worker',drift:'drift:guide',prism:'prism:node',bastion:'bastion:depot'})[id]]?.poster;}
function factionDeck(){
 const deck=make('nav','faction-deck');deck.setAttribute('aria-label','Досье рас');
 for(const f of data.factions){
  const a=make('a','dossier-tile');a.dataset.house=f.id;a.href=href(f.id);
  const mark=make('span','tile-mark');atlasRaceMark(mark,f.id,26);
  const text=make('span','tile-copy'),count=data.entries.filter(x=>x.faction===f.id).length;
  const index=String(data.factions.indexOf(f)+1).padStart(2,'0');
  text.append(make('small',null,'Досье '+index+' / '+count+' '+noun(count,'статья','статьи','статей')),make('strong',null,f.name),make('span',null,captions[f.id]||''));
  const view=make('span','tile-art');const pic=coverImage(f.id);if(pic)view.append(photo(pic,'tile-image','',index==='01'));view.append(mark);
  a.append(view,text,make('span','tile-arrow'));deck.append(a);
 }
 return deck;
}
function highlights(entry){
 const grid=make('dl','highlights');const rows=presentedStats(entry,data.stats).filter(x=>['cost','time','pop','providesCap'].includes(x.key));
 for(const stat of rows){const block=make('div');block.append(make('dt',null,stat.label),make('dd',null,statText(stat)));grid.append(block);}
 if(grid.childElementCount)detail.append(grid);
}
function techLinks(item){
 const output=(item.produces||[]).map(id=>entries.get(id)).filter(Boolean);
 const forms=output.filter(x=>x.category==='research'),ordinary=output.filter(x=>x.category!=='research');
 const builds=ordinary.filter(x=>x.category==='building'),other=ordinary.filter(x=>x.category!=='building');
 linksRow(item.category==='unit'?'Что строит':'Доступные постройки',builds.map(x=>x.id));
 linksRow(item.category==='research'?'Что открывает':'Кого выпускает',other.map(x=>x.id));
 if(!forms.length)return;
 detail.append(make('h3',null,forms.every(isEvolution)?'Эволюции':forms.some(isEvolution)?'Исследования и эволюции':'Исследования'));
 const cards=make('nav','forms');cards.setAttribute('aria-label','Варианты развития');
 for(const form of forms){
  const a=entryLink(form);a.replaceChildren(portrait(form));
  const copy=make('span');copy.append(make('strong',null,form.name));if(publicDescription(form))copy.append(make('small',null,publicDescription(form)));
  a.append(copy);cards.append(a);
 }
 detail.append(cards);
}
function compareEntry(entry,parent=detail,standalone=false,initialTarget=null,onPick=null){
 const choices=data.entries.filter(x=>x.category===entry.category&&x.id!==entry.id);
 if(!choices.length)return;choices.sort((a,b)=>a.name.localeCompare(b.name,'ru'));
 const fold=make(standalone?'section':'details',standalone?'comparison comparison-standalone':'comparison'),summary=make('summary',null,'Сравнить характеристики'),pane=make('div','comparison-body'),search=make('input'),label=make('label',null,standalone?'Второй объект':'С чем сравнить'),picker=make('div','compare-picker'),list=make('div','compare-results'),out=make('div','compare-output'),status=make('span','compare-status');let match=[],index=-1,committed=null;
 label.htmlFor='compare-pick';search.id='compare-pick';search.type='search';search.placeholder='Название или раса';search.autocomplete='off';search.setAttribute('role','combobox');search.setAttribute('aria-controls','compare-options');search.setAttribute('aria-autocomplete','list');search.setAttribute('aria-expanded','false');
 list.id='compare-options';list.setAttribute('role','listbox');list.setAttribute('aria-label','Объекты для сравнения');list.hidden=true;status.setAttribute('aria-live','polite');
 const close=()=>{
  list.hidden=true;search.setAttribute('aria-expanded','false');search.removeAttribute('aria-activedescendant');index=-1;
  // Typed search text is not a selected comparison. Esc/Tab and leaving
  // the picker return to the committed name, so it cannot contradict the
  // unchanged result table.
  search.value=committed?.name||'';
  status.textContent=committed?'Выбран объект: '+graphEntryName(committed):'';
 };
 const pick=(target,remember=true)=>{
  committed=target;close();out.replaceChildren();const table=make('table'),caption=make('caption','visually-hidden',graphEntryName(entry)+' и '+graphEntryName(target)),head=table.createTHead(),r=head.insertRow(),body=table.createTBody();table.prepend(caption);
  for(const x of [null,entry,target]){const th=make('th');th.scope='col';if(x){const f=factions.get(x.faction);th.append(portrait(x),make('strong',null,graphEntryName(x)));if(f)th.append(make('small',null,f.name));}else th.textContent='Параметр';r.append(th);}
  const row=(n,a,b)=>{const tr=body.insertRow(),th=make('th',null,n);th.scope='row';tr.append(th,make('td',null,a),make('td',null,b));};
  row('Роль',publicRole(entry)||'—',publicRole(target)||'—');if(entry.category==='research')row('Эффект',publicDescription(entry)||'—',publicDescription(target)||'—');
  const ls=presentedStats(entry,data.stats),rs=presentedStats(target,data.stats),lm=new Map(ls.map(s=>[s.key,s])),rm=new Map(rs.map(s=>[s.key,s]));
  for(const key of new Set([...lm.keys(),...rm.keys()])){const a=lm.get(key),b=rm.get(key);row((a||b).label,a?statText(a):'—',b?statText(b):'—');}
  out.append(table);
  if(remember&&onPick)onPick(target);
 };
 const filter=()=>{
  const text=normalize(search.value);match=choices.filter(x=>!text||normalize(x.name+' '+(factions.get(x.faction)?.name||'')).includes(text));index=-1;list.replaceChildren();search.removeAttribute('aria-activedescendant');
  for(const [i,x] of match.entries()){
   const button=make('button','compare-option');button.type='button';button.tabIndex=-1;button.id='cmp-'+i;button.setAttribute('role','option');button.setAttribute('aria-selected','false');
   const own=factions.get(x.faction),words=make('span');words.append(make('strong',null,graphEntryName(x)),make('small',null,own?.name||'Объект карты'));
   button.append(portrait(x),words);if(own){const mark=make('span','option-crest');mark.dataset.house=own.id;atlasRaceMark(mark,own.id,20);button.append(mark);}
   button.addEventListener('pointerdown',e=>e.preventDefault());button.addEventListener('click',()=>pick(x));list.append(button);
  }
  if(!match.length)list.append(make('p',null,'В этой категории ничего не найдено.'));list.hidden=false;search.setAttribute('aria-expanded','true');status.textContent='Найдено: '+match.length;
 };
 search.addEventListener('input',filter);search.addEventListener('focus',()=>{search.select();filter();});
 search.addEventListener('keydown',e=>{if(e.key==='Escape'){e.preventDefault();close();return;}if(e.key==='Tab'){close();return;}
  if(['ArrowDown','ArrowUp','Enter'].includes(e.key)){e.preventDefault();if(list.hidden)filter();if(!match.length)return;if(e.key==='Enter'){pick(match[index<0?0:index]);return;}
   index=e.key==='ArrowDown'?(index+1)%match.length:(index<=0?match.length-1:index-1);
   [...list.children].forEach((el,i)=>el.setAttribute('aria-selected',String(i===index)));const el=list.children[index];search.setAttribute('aria-activedescendant',el.id);el.scrollIntoView({block:'nearest'});
  }});
 picker.addEventListener('focusout',e=>{if(!picker.contains(e.relatedTarget))close();});
 picker.append(label,search,list,status);pane.append(picker,out);
 if(standalone)fold.append(pane);else fold.append(summary,pane);
 parent.append(fold);
 if(initialTarget&&choices.some(x=>x.id===initialTarget.id))pick(initialTarget,false);
}
let releaseTree=()=>{};

// The source graph comes only from the catalog. A source/product pair is one
// edge even when Go records it in both producer lists and requirements.
function graphEntryName(x){
 // Two entries deliberately share a proper name: the choice and the living unit.
 if(x.id==='bastion:carrier')return x.name+' · эволюция';
 if(x.id==='bastion:bastion_carrier')return x.name+' · юнит';
 return x.name;
}
function atlasTreeGraph(family){
 const nodes=new Map(family.map(x=>[x.id,x])),edges=new Map();
 function add(from,to,source){
  if(from===to||!nodes.has(from)||!nodes.has(to))return;
  const key=from+'|'+to;let e=edges.get(key);
  if(!e){e={from,to,producer:false,required:false};edges.set(key,e);}
  e[source]=true;
 }
 for(const x of family){
  for(const p of x.producers||[])add(p,x.id,'producer');
  for(const p of x.produces||[])add(x.id,p,'producer');
  for(const r of x.requirements||[])add(r.entryId,x.id,'required');
 }
 return [...edges.values()].map(e=>{
  const a=nodes.get(e.from),b=nodes.get(e.to);
  // Some unlocks are also reported as "produces". A research entry does not
  // manufacture a unit; it unlocks it. Keep one arrow with the useful verb.
  const kind=a.category==='research'?'unlock':!e.producer?'requires':
   b.category==='building'?'build':
   b.category==='research'?(isEvolution(b)?'evolve':'research'):
   'produce';
  return {...e,kind};
 });
}
function atlasOverview(family,edges,choose,faction){
 return mountBranchTree(family,edges,{make,portrait,name:graphEntryName,choose,faction});
}

function techTree(faction,nodeId){
 const family=data.entries.filter(x=>x.faction===faction.id),nodes=new Map(family.map(x=>[x.id,x]));
 const edges=atlasTreeGraph(family);
 let selected=nodes.get(nodeId)||family.find(x=>x.key==='hq')||family[0];
 if(!selected)return;
 const verbs={build:'строит',produce:'производит',research:'исследует',evolve:'эволюционирует в',unlock:'открывает',requires:'нужен для'};
 const box=make('section','tech-tree atlas-tech-tree');box.append(make('h3','atlas-tree-detail-title','Подробности выбранного объекта'));
 const chooser=make('label','tree-picker atlas-tree-picker','Найти узел'),input=make('select');input.setAttribute('aria-label','Узел дерева');
 const types=[
  ['Постройки',x=>x.category==='building'],
  ['Юниты',x=>x.category==='unit'],
  ['Исследования и эволюции',x=>x.category==='research'],
  ['Другие объекты',x=>!['building','unit','research'].includes(x.category)]
 ];
 const index=make('nav','atlas-tree-index');index.setAttribute('aria-label','Все узлы дерева');const indexButtons=new Map();
 function nodeButton(x,onpick){
  const n=make('button','tree-node atlas-tree-node');n.type='button';n.dataset.id=x.id;
  n.append(portrait(x),make('strong',null,graphEntryName(x)));
  n.setAttribute('aria-label','Показать связи: '+graphEntryName(x));
  n.addEventListener('click',()=>onpick(x));return n;
 }
 for(const [title,filter] of types){
  const list=family.filter(filter);if(!list.length)continue;
  const options=make('optgroup');options.label=title;
  const column=make('section','atlas-tree-index-group');column.append(make('h4',null,title));
  const grid=make('div','atlas-tree-index-grid');
  for(const x of list){
   options.append(new Option(graphEntryName(x),x.id));
   const b=nodeButton(x,select);indexButtons.set(x.id,b);grid.append(b);
  }
  input.append(options);column.append(grid);index.append(column);
 }
 chooser.append(input);input.addEventListener('change',()=>select(nodes.get(input.value)));
 const diagram=make('div','atlas-tree-diagram');
 const before=make('section','atlas-tree-side atlas-tree-in'),panel=make('section','atlas-tree-focus'),after=make('section','atlas-tree-side atlas-tree-out');
 panel.setAttribute('aria-label','Выбранный узел');panel.tabIndex=-1;
 diagram.append(before,panel,after);box.append(chooser,diagram,make('h3','atlas-tree-index-title','Все объекты расы'),index);detail.append(box);
 const overview=atlasOverview(family,edges,y=>select(y),faction);box.insertBefore(overview.element,box.firstElementChild||box.children[0]);
 function side(target,edgesList,incoming){
  const list=make('div','atlas-tree-side-list');
  target.replaceChildren(make('h4',null,incoming?'Источники и условия':'Дальнейшее развитие'),list);
  if(!edgesList.length){list.append(make('p','atlas-tree-empty','Прямых связей нет'));return;}
  for(const e of edgesList){
   const x=nodes.get(incoming?e.from:e.to),row=make('div','atlas-tree-edge');row.dataset.kind=e.kind;
   const node=nodeButton(x,y=>{select(y);panel.focus({preventScroll:true});});
   const connection=make('div','atlas-tree-connection'),label=make('span','atlas-tree-edge-text',verbs[e.kind]);
   connection.append(label,make('i','atlas-tree-arrow'));
   // On a mobile viewport the arrow is hidden, but the complete relationship
   // remains visible text instead of relying on left/right position and color.
   const phrase=make('p','atlas-tree-edge-mobile',graphEntryName(nodes.get(e.from))+' '+verbs[e.kind]+' «'+graphEntryName(nodes.get(e.to))+'»');
   connection.setAttribute('aria-hidden','true');
   row.append(incoming?node:connection,incoming?connection:node,phrase);list.append(row);
  }
 }
 function select(x,save=true){
  if(!x)return;selected=x;input.value=x.id;
  if(save){history.replaceState(history.state,'',href(faction.id,'','tree',x.id));routedHash=location.hash;route.node=x.id;}
  const incoming=edges.filter(e=>e.to===x.id),outgoing=edges.filter(e=>e.from===x.id);
  const related=new Set([...incoming.map(e=>e.from),...outgoing.map(e=>e.to)]);
  for(const [id,b] of indexButtons){
   b.setAttribute('aria-pressed',String(id===x.id));
   b.classList.toggle('is-related',related.has(id));
  }
  const link=entryLink(x);link.className='tree-open';link.textContent='Открыть карточку';
  const picture=make('div','atlas-tree-focus-picture');const poster=atlasMedia[x.id]?.poster;if(poster){const img=photo(poster,'atlas-tree-cinematic','');img.addEventListener('error',()=>picture.replaceChildren(portrait(x)),{once:true});picture.append(img);}else picture.append(portrait(x));
  const interior=make('div','atlas-tree-focus-inner');interior.append(picture,make('span','atlas-tree-focus-label','Выбранный объект'),make('strong','tree-selected',x.name),link);
  panel.replaceChildren(interior);overview.update(x);
  side(before,incoming,true);side(after,outgoing,false);
 }
 select(selected,false);
}

// Navigation is real document flow. The sidebar is an outline, not a second,
// independently scrolling object list. Search filters the live section grids.
const sidebar=byId('atlas-sidebar'),toolsBar=byId('tools'),views=byId('atlas-views');
let activeSection='race-overview',routedHash='',rendering=false,scrollFrame=0,routeEventQueued=false,saveFrame=0;
let lastFocusedEntry='',navJumpUntil=0,navJumpId='';
const isLanding=()=>!route.item&&!route.tree&&!route.compare;
const reduced=()=>matchMedia('(prefers-reduced-motion: reduce)').matches;
const groupLabel=id=>atlasSections.find(s=>s.id===id)?.title||'Каталог';
const groupAnchor=id=>atlasSections.find(s=>s.id===id)?.anchor||'race-catalog';
function visibleCatalogue(){
 return atlasCatalogMatches(searchIndex,{scope:route.faction?.id||'',query:query.value,category:category.value});
}
function sectionNavButton(title,id,count=null){
 const button=make('button','atlas-toc-link');button.type='button';button.dataset.section=id;
 if(id==='race-features')button.append(make('span','toc-name',title));
 else button.append(make('span','toc-name',title));
 if(count!==null)button.append(make('span','toc-count',String(count)));
 button.addEventListener('click',event=>{
  const targetCategory=atlasSections.find(x=>x.anchor===id)?.id;
  if(targetCategory&&category.value!=='all'&&category.value!==targetCategory){
   category.value='all';if(isLanding())renderCatalog(false);
  }
  if(!isLanding()){openScopeCatalogue(id);return;}
  jumpTo(id,keyboardClick(event));saveNav();
 });
 return button;
}
function renderOutline(picked){
 const frag=fragment();
 frag.append(sectionNavButton(route.faction?'Обзор расы':'Расы','race-overview'));
 if(route.faction)frag.append(sectionNavButton('Особенности','race-features'));
 frag.append(sectionNavButton('Каталог','race-catalog',picked.length));
 for(const section of atlasSections){
  if(section.id==='other'&&route.faction)continue;
  const count=picked.filter(x=>x.category===section.id).length;
  // A filtered-out category is still reachable; the click clears the category
  // filter (not the search text), then jumps to the real section.
  frag.append(sectionNavButton(section.title,section.anchor,count));
 }
 if(!route.faction){
  frag.append(sectionNavButton('Режимы игры','race-modes'),sectionNavButton('Карты','race-maps'));
 }
 catalog.replaceChildren(frag);
 byId('count').textContent=picked.length+' '+noun(picked.length,'объект','объекта','объектов');
 byId('reset-search').disabled=!query.value&&category.value==='all';
 setActiveSection(isLanding()?activeSection:'');
}
function setActiveSection(id){
 activeSection=id;
 for(const b of catalog.querySelectorAll('[data-section]')){
  if(b.dataset.section===id)b.setAttribute('aria-current','location');
  else b.removeAttribute('aria-current');
 }
}
function toolbarOffset(){
 return typeof getComputedStyle==='function'&&getComputedStyle(toolsBar).position!=='sticky'?0:Math.ceil(toolsBar.getBoundingClientRect().height);
}
function syncToolbarHeight(){
 const height=toolbarOffset();
 document.documentElement.style.setProperty('--atlas-sticky-offset',height+'px');
 // On a short or zoomed viewport, a permanently sticky sidebar can put the
 // final section buttons outside the viewport with no way to scroll to them.
 // Return the whole column to normal document flow, not another scroll pane.
 const sidebarHeight=sidebar?.getBoundingClientRect().height||0;
 sidebar?.classList.toggle('atlas-outline-flow',sidebarHeight+height+24>window.innerHeight);
}
if(typeof ResizeObserver==='function'){
 const resize=new ResizeObserver(syncToolbarHeight);resize.observe(toolsBar);if(sidebar)resize.observe(sidebar);
}
window.addEventListener('resize',syncToolbarHeight,{passive:true});
function currentOffsets(){
 const ordered=['race-overview','race-features','race-catalog',...atlasSections.map(r=>r.anchor),'race-modes','race-maps'];
 return ordered.map(id=>({id,el:byId(id)})).filter(x=>x.el&&!x.el.hidden).map(x=>({id:x.id,top:x.el.getBoundingClientRect().top})).sort((a,b)=>a.top-b.top);
}
function syncOutline(){
 if(!isLanding()||rendering)return;
 const total=document.documentElement.scrollHeight;
 const atBottom=window.scrollY>0&&window.scrollY+window.innerHeight>=total-4;
 if(navJumpId&&performance.now()<navJumpUntil){
  const el=byId(navJumpId),bar=toolbarOffset();
  if(el){
   const top=el.getBoundingClientRect().top;
   if(Math.abs(top-bar-12)<=20||(atBottom&&top>=bar-8&&top<window.innerHeight)){
    setActiveSection(navJumpId);navJumpId='';return;
   }
   return;
  }
 }
 navJumpId='';
 const id=atlasActiveSection(currentOffsets(),toolbarOffset(),atBottom);
 if(id)setActiveSection(id);
}
function jumpTo(id,focus=false,animate=true){
 const target=byId(id)||byId('race-catalog')||byId('race-overview');
 if(!target)return;
 navJumpId=target.id;navJumpUntil=performance.now()+700;
 setActiveSection(target.id);
 if(focus){const heading=target.querySelector('h2,h3')||target;heading.tabIndex=-1;heading.focus({preventScroll:true});}
 target.scrollIntoView({block:'start',behavior:animate&&!reduced()?'smooth':'instant'});
}
function catalogCard(entry){
 const card=entryLink(entry);card.className='race-catalog-card';card.dataset.entry=entry.id;
 card.dataset.category=entry.category;
 const art=make('span','race-catalog-art'),pic=atlasMedia[entry.id]?.poster;
 // Same square icon and game frame for all research/evolution cards.
 // The cinematic poster stays in the actual full article.
 if(entry.category==='research')art.append(researchImage(entry));
 else if(pic){
  const img=photo(pic,'race-catalog-poster','');img.width=320;img.height=240;
  img.addEventListener('error',()=>art.replaceChildren(portrait(entry)),{once:true});art.append(img);
 }else art.append(portrait(entry));
 const content=make('span','race-catalog-copy'),tags=make('span','race-catalog-tag');
 if(!route.faction&&entry.faction){const mark=make('span','race-catalog-mark');atlasRaceMark(mark,entry.faction,20);tags.append(mark);}
 const type=catalogType(entry);
 tags.append(make('span',null,[type,!route.faction&&factions.get(entry.faction)?.name].filter(Boolean).join(' · ')));
 const words=make('strong','race-catalog-name',entry.name);content.append(tags,words);
 const role=publicRole(entry);
 if(role&&role!==type)content.append(make('small','race-catalog-role',role));
 card.replaceChildren(art,content);
 decorateCatalogCard(card,entry);
 return card;
}
function renderCatalogueSections(picked){
 const shell=byId('race-catalog');if(!shell)return;
 const content=fragment();
 const top=make('header','race-catalog-heading'),title=make('h3',null,route.faction?'Каталог расы':'Каталог всех рас');
 top.append(title,make('span','race-catalog-total',picked.length+' '+noun(picked.length,'объект','объекта','объектов')));
 content.append(top);
 if(!picked.length){
  const empty=make('p','empty atlas-empty','Ничего не найдено. Попробуйте другое слово или сбросьте фильтр.');
  content.append(empty);
 }
 for(const section of atlasSections){
  if(section.id==='other'&&route.faction)continue;
  const group=picked.filter(x=>x.category===section.id);
  if(category.value!=='all'&&category.value!==section.id)continue;
  const block=make('section','race-catalog-group');block.id=section.anchor;
  const head=make('header','race-catalog-group-head');
  head.append(make('h4',null,section.title),make('span',null,String(group.length)));
  // Section anchors remain material DOM even on an empty search so the
  // keyboard and outline lead to a meaningful result rather than page top.
  const grid=make('div','race-catalog-grid');
  for(const entry of group)grid.append(catalogCard(entry));
  if(!group.length)grid.append(make('p','empty atlas-group-empty','В этом разделе ничего не найдено.'));
  block.append(head,grid);content.append(block);
 }
 shell.replaceChildren(content);
}
function renderCatalog(reset=false,reveal=false){
 const picked=visibleCatalogue();
 renderOutline(picked);
 if(isLanding())renderCatalogueSections(picked);
 document.body.classList.toggle('is-filtering',!!query.value.trim()||category.value!=='all');
}
function showRaceFeatures(faction){
 const section=make('section','race-features-block');section.id='race-features';
 section.append(make('h3',null,'Особенности расы'));
 const mechanics=displayMechanics(faction);
 const list=make('div','race-features-grid');
 for(const [i,item] of mechanics.entries()){
  if(!item.title&&!item.desc)continue;
  const fold=make('details','race-feature-fold');fold.dataset.navFold='feature:'+i;fold.append(make('summary',null,item.title||'Подробнее'));
  if(item.desc)fold.append(make('p',null,item.desc));list.append(fold);
 }
 if(list.childElementCount)section.append(list);
 if(faction.id==='bastion'&&publicDescription(faction)){
  const overview=make('details','race-lore-fold');overview.dataset.navFold='overview';overview.append(make('summary',null,'Обзор расы'),make('p',null,publicDescription(faction)));section.append(overview);
 }
 const lore=WORLD_LORE.factions[faction.id];
 if(lore?.text){const fold=make('details','race-lore-fold');fold.dataset.navFold='lore';fold.append(make('summary',null,'История расы'),make('p',null,lore.text));section.append(fold);}
 return section;
}
function compareLanding(faction,node,initialTargetId=''){
 const area=make('section','atlas-compare-page');
 area.append(make('p','entry-desc','Выберите два объекта одной категории и сравните характеристики.'));
 const current=entries.get(node);
 const controls=make('div','atlas-compare-base'),label=make('label',null,'Первый объект'),input=make('input');input.id='compare-base';label.htmlFor=input.id;input.type='search';input.placeholder='Например, Стриж или Трутень';input.autocomplete='off';if(current)input.value=current.name;
 const list=make('div','compare-results compare-base-options'),results=make('div','atlas-compare-result'),status=make('span','compare-status');let index=-1,committedBase=null;
 status.setAttribute('aria-live','polite');
 list.id='compare-base-options';list.setAttribute('role','listbox');list.setAttribute('aria-label','Первый объект для сравнения');input.setAttribute('aria-controls',list.id);input.setAttribute('role','combobox');input.setAttribute('aria-autocomplete','list');
 function closeBase(){
  input.value=committedBase?.name||'';list.hidden=true;input.setAttribute('aria-expanded','false');input.removeAttribute('aria-activedescendant');index=-1;
  status.textContent=committedBase?[graphEntryName(committedBase),factions.get(committedBase.faction)?.name||catalogType(committedBase)].join(' · '):'';
 }
 function remember(x,target){
  route.node=x.id;route.compareTarget=target?.id||'';
  history.replaceState(history.state,'',href(faction?.id,'','compare',x.id,route.compareTarget));routedHash=location.hash;
  // The active tab is not a reset button; repeated clicks keep the pair.
  for(const a of views.children)if(a.dataset.atlasView==='compare')a.href=location.hash;
 }
 function pick(x,preferred=entries.get(route.compareTarget)){
  committedBase=x;closeBase();
  // A new first item can reuse the comparison reference if it is still a
  // different item of the same category. Never retain an incompatible pair.
  const target=preferred&&preferred.id!==x.id&&preferred.category===x.category?preferred:null;
  remember(x,target);results.replaceChildren();
  compareEntry(x,results,true,target,next=>remember(x,next));
 }
 function filter(){
  const items=atlasCatalogMatches(searchIndex,{query:input.value});
  list.replaceChildren();index=-1;input.removeAttribute('aria-activedescendant');
  for(const [i,x] of items.entries()){
   const b=make('button','compare-option');b.type='button';b.id='compare-base-'+i;b.setAttribute('role','option');b.setAttribute('aria-selected','false');b.tabIndex=-1;b.append(portrait(x),make('span',null,[x.name,factions.get(x.faction)?.name,catalogType(x)].filter(Boolean).join(' · ')));
   b.addEventListener('pointerdown',e=>e.preventDefault());
   b.addEventListener('click',()=>pick(x));list.append(b);
  }
  if(!items.length)list.append(make('p','empty','Ничего не найдено.'));
  list.hidden=false;input.setAttribute('aria-expanded','true');status.textContent='Найдено: '+items.length;
 }
 input.setAttribute('aria-expanded','false');
 input.addEventListener('input',filter);input.addEventListener('focus',()=>{input.select();filter();});
 input.addEventListener('keydown',e=>{
  if(e.key==='Escape'){e.preventDefault();closeBase();return;}
  if(e.key==='Tab'){closeBase();return;}
  if(!['ArrowDown','ArrowUp','Enter'].includes(e.key))return;
  e.preventDefault();if(list.hidden)filter();const options=[...list.querySelectorAll('button')];if(!options.length)return;
  if(e.key==='Enter'){options[index<0?0:index]?.click();return;}
  index=e.key==='ArrowDown'?(index+1)%options.length:index<=0?options.length-1:index-1;
  options.forEach((option,i)=>option.setAttribute('aria-selected',String(i===index)));
  input.setAttribute('aria-activedescendant',options[index].id);options[index].scrollIntoView({block:'nearest'});
 });
 controls.addEventListener('focusout',e=>{if(!controls.contains(e.relatedTarget))closeBase();});
 controls.append(label,input,list,status);list.hidden=true;area.append(controls,results);detail.append(area);
 if(current)pick(current,entries.get(initialTargetId));
}
function renderDetail(focus=false){
 releaseTree();releaseTree=()=>{};
 const {item,faction}=route;
 const {head,heading}=intro(item,item?factions.get(item.faction):faction);
 const back=make('button','back-catalog',history.state?.atlasDepth?'← Назад':'← К каталогу');back.type='button';
 back.addEventListener('click',()=>{if(history.state?.atlasDepth){saveNav();history.go(-history.state.atlasDepth);}else openScopeCatalogue('race-catalog');});
 let stage=head;
 if(isLanding()&&faction){
  if(faction.id==='bastion'){
   stage=make('section','race-chapter');stage.dataset.sceneHouse='bastion';stage.id='race-chapter';stage.append(ostovChapter(head));observeRaceLights(stage);
  }else stage=createRaceScene({house:faction.id,head,entries,media:atlasMedia,entryLink,photo,make,publicRole,publicDescription,labels});
 }
 head.id='race-overview';
 detail.replaceChildren(...(item?[back,stage]:[stage]));
 fitDossierTitle(heading);
 if(route.removed){const note=make('p','availability','Этой записи больше нет. Выберите другую в каталоге.');note.setAttribute('role','status');detail.prepend(note);}
 if(item){
  highlights(item);
  const desc=publicDescription(item);if(desc)detail.append(make('p','entry-desc',desc));
  const allow=displayAvailability(item);if(allow)detail.append(make('p','entry-rule',allow));
  const how=item.category==='unit'?'Как получить':item.category==='building'?'Как построить':'Где изучить';
  linksRow(item.id==='bastion:bastion_tumor'?'Как появляется':how,item.producers);showRequirements(item);
  techLinks(item);
  const cmp=make('a','tree-entry','Сравнить характеристики →');cmp.href=href(faction?.id,'','compare',item.id);detail.append(cmp);
  showMechanics(displayMechanics(item));showStats(item);
 }else if(faction&&route.tree){
  head.classList.remove('house-cover');heading.textContent=faction.name+' · дерево';
  const up=make('a','tree-entry','← К обзору расы');up.href=href(faction.id);detail.append(up);techTree(faction,route.node);
 }else if(route.compare){
  heading.textContent='Сравнение характеристик';head.classList.add('compare-dossier');compareLanding(faction,route.node,route.compareTarget);
 }else if(faction){
  detail.append(showRaceFeatures(faction));
  const section=make('section','race-catalog-section');section.id='race-catalog';detail.append(section);
 }else{
  detail.append(factionDeck());
  const section=make('section','race-catalog-section');section.id='race-catalog';detail.append(section);
  showOverview('Режимы игры',data.modes);detail.lastElementChild.id='race-modes';
  showOverview('Карты',data.maps.filter(m=>!m.archived));detail.lastElementChild.id='race-maps';
 }
 document.title=(item?.name||(route.compare?'Сравнение':faction?.name)||'Энциклопедия')+' · SALTWARS';
 if(focus)heading.focus({preventScroll:true});
}
function renderViews(){
 const scope=route.faction?.id||'';
 const treeScope=scope||route.item?.faction||data.factions[0]?.id;
 const options=[['catalog','Каталог',href(scope)],['tree','Дерево',href(treeScope,'','tree')],['compare','Сравнение',href(scope,'','compare',route.compare?route.node:'',route.compare?route.compareTarget:'')]];
 const selected=route.tree?'tree':route.compare?'compare':'catalog';
 views.replaceChildren(...options.map(([id,label,url])=>{
  const a=make('a','atlas-view-link',label);a.href=url;a.dataset.atlasView=id;if(id===selected)a.setAttribute('aria-current','page');return a;
 }));
}
const navSnapshot=()=>({q:query.value,cat:category.value,y:window.scrollY,active:activeSection,focus:lastFocusedEntry,
 folds:isLanding()?[...detail.querySelectorAll('[data-nav-fold]')].filter(x=>x.open).map(x=>x.dataset.navFold):[],
 anchorTop:isLanding()&&byId(activeSection)?byId(activeSection).getBoundingClientRect().top:null});
function saveNav(){
 if(rendering)return;
 history.replaceState({...history.state,atlas:navSnapshot()},'');
}
function setFilters(value){
 const nav=atlasRestoreNav(value);query.value=nav.q;
 category.value=Array.from(category.options).some(o=>o.value===nav.cat)?nav.cat:'all';
 activeSection=nav.active;lastFocusedEntry=nav.focus;return nav;
}
function updateRoute(focus=false,restore=null){
 rendering=true;navJumpId='';route=parseRoute();routedHash=location.hash;
 const nav=restore?setFilters(restore):null;
 document.body.dataset.house=route.item?.faction||route.faction?.id||'';
 document.body.classList.toggle('is-cover',isLanding()&&!route.faction);
 if(route.item)history.replaceState({...history.state,atlasFilter:route.faction?.id||'all'},'');
 document.body.classList.toggle('is-entry',!!route.item);
 document.body.classList.toggle('is-house',!!route.faction&&!route.item);
 document.body.classList.toggle('is-tree',!!route.tree);
 document.body.classList.toggle('is-compare',!!route.compare);
 for(const option of category.options)if(option.value==='other')option.disabled=!!route.faction;
 if(route.faction&&category.value==='other')category.value='all';
 for(const a of byId('factions').children){
  const active=a.dataset.house===(route.faction?.id||'');a.href=href(a.dataset.house,'',route.tree&&a.dataset.house?'tree':'');a.toggleAttribute('data-active',active);
  if(active)a.setAttribute('aria-current','true');else a.removeAttribute('aria-current');
 }
 renderViews();renderDetail(focus);renderCatalog();syncToolbarHeight();
 if(nav){
  for(const fold of detail.querySelectorAll('[data-nav-fold]'))fold.open=nav.folds.includes(fold.dataset.navFold);
  const target=isLanding()&&nav.anchorTop!==null?byId(nav.active):null;
  const y=target?window.scrollY+target.getBoundingClientRect().top-nav.anchorTop:nav.y;
  window.scrollTo({top:Math.max(0,y),left:0,behavior:'instant'});
  if(nav.focus&&isLanding()){
   const cards=detail.querySelectorAll('[data-entry],.race-feature-card');
   [...cards].find(a=>a.dataset.entry===nav.focus||new URLSearchParams(a.hash?.slice(1)||a.getAttribute('href')?.slice(1)).get('entry')===nav.focus)?.focus({preventScroll:true});
  }
 }
 rendering=false;syncOutline();
}
function go(hash,focus=false,{preserveFilters=false,jump=''}={}){
 if(hash===location.hash){
  if(jump)jumpTo(jump,focus);
  return;
 }
 saveNav();
 const p=new URLSearchParams(hash.slice(1)),target=entries.get(p.get('entry')),fromItem=!!route.item;
 const atlasDepth=target?(fromItem?(history.state?.atlasDepth?history.state.atlasDepth+1:0):1):0;
 history.pushState({atlasDepth},'',hash);
 if(!target&&!preserveFilters)setFilters(null);
 else if(!target)activeSection='race-catalog';
 updateRoute(focus,false);window.scrollTo({top:0,left:0,behavior:'instant'});
 if(jump)jumpTo(jump,false,false);
 saveNav();
}
function openScopeCatalogue(anchor='race-catalog'){
 if(isLanding()){jumpTo(anchor,false);return;}
 const hash=href(route.faction?.id);
 go(hash,false,{preserveFilters:true,jump:anchor});
}
document.addEventListener('click',e=>{
 const a=e.target.closest('a[href^="#"]');if(!a||e.defaultPrevented||e.metaKey||e.ctrlKey||e.altKey||e.shiftKey)return;
 e.preventDefault();
 if(a.hasAttribute('data-open'))lastFocusedEntry=new URLSearchParams(a.getAttribute('href').slice(1)).get('entry')||'';
 if(a.dataset.atlasView==='catalog'){go(a.getAttribute('href'),false,{preserveFilters:true,jump:'race-catalog'});return;}
 if(a.classList.contains('faction')&&isLanding()&&a.getAttribute('href')===location.hash){jumpTo('race-overview',false);return;}
 go(a.getAttribute('href'),a.hasAttribute('data-open')&&keyboardClick(e));
});
function onSearch(){
 if(!isLanding()){openScopeCatalogue('race-catalog');return;}
 renderCatalog();
 const section=category.value==='all'?'race-catalog':groupAnchor(category.value);
 const first=byId(section);
 // A new search must reveal its results whether the reader was above or
 // below them. This runs only on input, never on history restoration.
 // Keep the sticky input focused and avoid creating another history slot.
 if(first){
  const top=first.getBoundingClientRect().top,bar=toolsBar.getBoundingClientRect().height;
  if(top<bar-8||top>window.innerHeight-110)jumpTo(section,false,false);
 }
 saveNav();
}
query.addEventListener('input',onSearch);
query.addEventListener('keydown',e=>{
 if(e.key==='Escape'){query.value='';onSearch();}
 if(e.key==='ArrowDown'){e.preventDefault();if(!isLanding())openScopeCatalogue();detail.querySelector('.race-catalog-card')?.focus();}
});
category.addEventListener('change',()=>{
 const id=groupAnchor(category.value);
 if(!isLanding()){openScopeCatalogue(id);return;}
 renderCatalog();jumpTo(id,keyboardNavigation);saveNav();
});
byId('reset-search').addEventListener('click',()=>{
 query.value='';category.value='all';
 if(!isLanding())openScopeCatalogue();else{renderCatalog();jumpTo('race-catalog',false,false);saveNav();}
 query.focus({preventScroll:true});
});
document.addEventListener('toggle',e=>{if(e.target?.dataset?.navFold&&isLanding())saveNav();},true);
window.addEventListener('scroll',()=>{
 if(rendering||scrollFrame)return;
 scrollFrame=requestAnimationFrame(()=>{scrollFrame=0;syncOutline();saveNav();});
},{passive:true});
function onRouteEvent(){
 if(!data||routeEventQueued)return;
 // popstate and hashchange may both fire for a single traversal. Rendering
 // exactly once avoids replacing saved scroll with a just-reset scrollY.
 routeEventQueued=true;
 queueMicrotask(()=>{
  routeEventQueued=false;
  if(routedHash===location.hash)return;
  const restore=history.state?.atlas||{q:'',cat:'all',y:0,active:'race-overview',focus:''};
  updateRoute(false,restore);
 });
}
window.addEventListener('popstate',onRouteEvent);
window.addEventListener('hashchange',onRouteEvent);

async function loadCatalog(){
 const embedded=byId('encyclopedia-data');
 if(staticMode&&embedded)return JSON.parse(embedded.textContent);
 const response=await fetch(catalogURL);
 if(!response.ok)throw Error('catalog');
 return response.json();
}
async function boot(){
 const status=byId('status');
 status.textContent='Загружаем справочник…';
 try{
  const value=await loadCatalog();
  if(value.schema!==1||!Array.isArray(value.factions)||!Array.isArray(value.entries))throw Error('catalog');
  data={...value,factions:value.factions.map(f=>({...f,legacyName:f.name,name:factionNames[f.id]||f.name}))};
  entries=new Map(data.entries.map(x=>[x.id,x]));
  factions=new Map(data.factions.map(x=>[x.id,x]));
  modes=new Map((data.modes||[]).map(x=>[x.id,x]));
  searchIndex=data.entries.map(entry=>({entry,haystack:normalize([
   entry.name,entry.role,entry.desc,labels[entry.category],factions.get(entry.faction)?.name,factions.get(entry.faction)?.legacyName,
   ...(entry.modes||[]).map(id=>modes.get(id)?.name)
  ].filter(Boolean).join(' '))}));
  byId('version').textContent=data.version?'v'+data.version:'';
  byId('factions').replaceChildren(factionLink(),...data.factions.map(factionLink));
  byId('atlas').hidden=false;
  status.hidden=true;
  updateRoute(false,history.state?.atlas);
 }catch{
  data=null;
  byId('atlas').hidden=true;
  status.hidden=false;
  const retry=make('button',null,'Попробовать снова');
  retry.type='button';
  retry.addEventListener('click',()=>void boot(),{once:true});
  status.replaceChildren(staticMode?'Не удалось открыть данные справочника.':'Справочник не загрузился. Проверьте связь с сервером игры.',retry);
 }
}
void boot();
