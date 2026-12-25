import {crest,hullPortrait} from "./faction-visual.js";
import {factionNames,WORLD_LORE} from "./lore.js";
import {lite} from "./edition.js";
import {atlasMedia as originalAtlasMedia} from "./atlas-media.js";

document.documentElement.classList.toggle('lite',lite);

const byId=id=>document.getElementById(id);
const catalog=byId('catalog'),detail=byId('detail'),query=byId('query'),category=byId('category');
const staticMode=document.body.hasAttribute('data-static');
// The host provides both art variants. The standalone/exported encyclopedia
// retains its embedded or published art, never a missing LAN-only URL.
const atlasMedia=lite&&!staticMode?Object.freeze(Object.fromEntries(Object.entries(originalAtlasMedia).map(([id,m])=>{
 const small=path=>path.replace(/^\.\/assets\/atlas\//,'./assets/lite/atlas/');
 return [id,{poster:small(m.poster),views:m.views.map(small)}];
}))):originalAtlasMedia;
// Presentation-only prototypes; routes, filters, schema and rendering rules remain shared.
document.body.dataset.theme='front';
const front=true;
const captions={forge:'Стройка и переплавка, поддержка',drift:'Переезд баз и разведка',prism:'Щиты и подкрепления',bastion:'Живая база и эволюции'};
function photo(src,cls,alt='',priority=false){const im=new Image();im.className=cls;im.alt=alt;im.decoding='async';if(priority)im.fetchPriority='high';else im.loading='lazy';im.src=src;return im;}
function sourceLink(x){const a=entryLink(x);a.className='object-link';a.replaceChildren(portrait(x),make('strong',null,graphEntryName(x)));return a;}
function openIndex(open,focus=false){
 document.body.classList.toggle('index-open',open);byId('index-toggle').setAttribute('aria-expanded',String(open));
 if(focus){query.focus({preventScroll:true});byId('tools').scrollIntoView({block:'start'});}
}

if('scrollRestoration' in history)history.scrollRestoration='manual';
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

function href(faction='',entry='',view='',node=''){
 const values=new URLSearchParams();
 if(faction)values.set('faction',faction);
 if(entry){values.set('entry',entry);values.set('scope',route.faction?.id||'all');}
 if(view)values.set('view',view);if(node)values.set('node',node);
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
  const tree=!!home&&!unknownEntry&&p.get('view')==='tree';
  history.replaceState({...history.state,atlasFilter:home?.id||'all'},'',href(home?.id,'',tree?'tree':''));
  return {item:null,faction:home,tree,node:null,removed:true};
 }
 // The card's owner is NOT a catalog filter. Old links containing only entry or
 // entry+faction still open the same card; on a fresh page their scope is All.
 const filterId=item?(p.get('scope')??history.state?.atlasFilter??route.faction?.id??'all'):faction?.id;
 return {item,tree:!item&&!!faction&&p.get('view')==='tree',node:p.get('node'),faction:factions.get(filterId)};
}
const isEvolution=x=>x?.category==='research'&&x.role==='Эволюция';
const catalogType=x=>x?.role==='Исследование'?'Исследование':isEvolution(x)?'Эволюция':labels[x?.category];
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
function portrait(entry,faction,small=false,legacyArt=false){
 const house=entry?.faction||faction?.id||'';
 const box=make('span','insignia');
 box.dataset.house=house;
 box.setAttribute('aria-hidden','true');
 const research=atlasResearchGlyph(entry);
 // A small UI symbol never replaces an existing cinematic or evolution art
 // in the actual detail hero. Small lists/trees/comparisons use the new glyph.
 if(research&&!legacyArt){box.append(research);return box;}
 const hull=entry?hullPortrait(entry.key,house,isEvolution(entry)?entry.key:undefined):'';
 if(hull)box.innerHTML=hull;
 else if(research)box.append(research);
 else atlasRaceMark(box,house,small?16:34);
 return box;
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
 repairRange:'Дальность ремонта',coverRange:'Дальность прикрытия',speed:'Скорость движения',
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
  ['Защита',['hp','shield','armor','buildingShieldPause','buildingShieldRecovery','organHealRate','organHealPause','salvage']],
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
 const list=make('ul','related');
 for(const need of req){
  const row=make('li'),target=entries.get(need.entryId),text=playerText(need.text),at=target?text.indexOf(target.name):-1;
  if(at>=0)row.append(text.slice(0,at),sourceLink(target),text.slice(at+target.name.length));
  else {if(text)row.append(text);if(target)row.append(' ',sourceLink(target));}
  if(row.childNodes.length)list.append(row);
 }
 if(list.childElementCount)detail.append(make('h3',null,'Что требуется'),list);
}
function showOverview(title,items){
 if(!items?.length)return;
 const section=make('section','overview-section');section.append(make('h3',null,title));const list=make('div','folds');
 for(const item of items){
  const fold=make('details','fold'),summary=make('summary',null,item.name),body=make('div','fold-body');fold.dataset.id=item.id;
  const desc=publicDescription(item);if(desc)body.append(make('p',null,desc));
  if(item.formats){for(const row of mapPlayerRows(item))body.append(make('p','map-players',row));}
  else {const shown=presentedStats(item,data.stats);if(shown.length){const dl=make('dl','mode-facts');for(const r of shown){const g=make('div');g.append(make('dt',null,r.label),make('dd',null,statText(r)));dl.append(g);}body.append(dl);}}
  const ms=visibleMechanics(item);if(ms?.length)showMechanics(ms,'Как играть',body);
  fold.append(summary,body);list.append(fold);
 }
 section.append(list);detail.append(section);
}

function intro(entry,faction){
 const head=make('header','dossier'),copy=make('div','dossier-copy');
 head.dataset.house=entry?.faction||faction?.id||'';
 const heading=make('h2',null,entry?.name||faction?.name||'Полевой атлас');
 if(entry){const longest=Math.max(...entry.name.split(/\s+/).map(w=>[...w].length));if(longest>=9)head.dataset.longTitle=String(longest);}
 heading.tabIndex=-1;
 const type=entry?(catalogType(entry))||'Объект':faction?'Досье расы':'Полевой атлас';
 const issue=String(faction?data.factions.findIndex(f=>f.id===faction.id)+1:0).padStart(2,'0');
 copy.append(make('span','meta',faction?'Раздел '+issue+' / '+[type,entry&&faction.name].filter(Boolean).join(' · '):'Справочник SALTWARS'),heading);
 if(entry&&publicRole(entry)){
  const role=make('p','role',publicRole(entry)),glyph=atlasResearchGlyph(entry);
  if(glyph){role.classList.add('atlas-research-role');role.prepend(glyph);}
  copy.append(role);
 }
 if(!entry&&!faction){
  const stats=make('p','intro-lead');stats.append(make('b',null,String(data.factions.length)),' '+noun(data.factions.length,'раса','расы','рас'),make('i',null,' / '),make('b',null,String(data.entries.length)),' '+noun(data.entries.length,'статья','статьи','статей'));
  copy.append(stats);
 }
 if(faction&&!entry){const lead=make('p','faction-caption',(faction.mechanics||[]).map(x=>x.title).filter(Boolean).join(' · '));copy.append(lead);}
 if(front&&faction&&(entry||!route.tree)){
  const mark=make('span','chapter-crest');mark.setAttribute('aria-hidden','true');atlasRaceMark(mark,faction.id,72);copy.prepend(mark);
  if(!entry){
   const lead=copy.querySelector('.faction-caption');if(lead)lead.textContent=raceCopy(publicDescription(faction)||captions[faction.id]);
   const jump=make('a','chapter-action','Дерево развития');jump.href=href(faction.id,'','tree');copy.append(jump);
  }
 }
 head.append(copy);
 if(entry&&Object.hasOwn(atlasMedia,entry.id)){
  head.classList.add('art-dossier');
  const poster=new Image();poster.className='hero-poster';poster.alt='';poster.decoding='async';poster.fetchPriority='high';
  poster.addEventListener('error',()=>{head.classList.remove('art-dossier');poster.remove();head.append(portrait(entry,faction,false,true));},{once:true});
  poster.src=atlasMedia[entry.id].poster;head.prepend(poster);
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
  if(entry.id==='bastion:bastion_larva'||entry.id==='bastion:bastion_cocoon')copy.append(make('small','meta','Иллюстрация ещё не утверждена.'));
 }
 if(faction&&!entry&&!route.tree){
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
  const a=entryLink(entry);a.className='ostov-feature-card';a.dataset.specimen=key;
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
function compareEntry(entry){
 const choices=data.entries.filter(x=>x.category===entry.category&&x.id!==entry.id);
 if(!choices.length)return;choices.sort((a,b)=>a.name.localeCompare(b.name,'ru'));
 const fold=make('details','comparison'),summary=make('summary',null,'Сравнить характеристики'),pane=make('div','comparison-body'),search=make('input'),label=make('label',null,'С чем сравнить'),picker=make('div','compare-picker'),list=make('div','compare-results'),out=make('div','compare-output'),status=make('span','compare-status');let match=[],index=-1;
 label.htmlFor='compare-pick';search.id='compare-pick';search.type='search';search.placeholder='Название или раса';search.autocomplete='off';search.setAttribute('role','combobox');search.setAttribute('aria-controls','compare-options');search.setAttribute('aria-autocomplete','list');search.setAttribute('aria-expanded','false');
 list.id='compare-options';list.setAttribute('role','listbox');list.setAttribute('aria-label','Объекты для сравнения');list.hidden=true;status.setAttribute('aria-live','polite');
 const close=()=>{list.hidden=true;search.setAttribute('aria-expanded','false');search.removeAttribute('aria-activedescendant');index=-1;};
 const pick=target=>{
  search.value=target.name;close();out.replaceChildren();const table=make('table'),caption=make('caption','visually-hidden',entry.name+' и '+target.name),head=table.createTHead(),r=head.insertRow(),body=table.createTBody();table.prepend(caption);
  for(const x of [null,entry,target]){const th=make('th');th.scope='col';if(x){const f=factions.get(x.faction);th.append(portrait(x),make('strong',null,x.name));if(f)th.append(make('small',null,f.name));}else th.textContent='Параметр';r.append(th);}
  const row=(n,a,b)=>{const tr=body.insertRow(),th=make('th',null,n);th.scope='row';tr.append(th,make('td',null,a),make('td',null,b));};
  row('Роль',publicRole(entry)||'—',publicRole(target)||'—');if(entry.category==='research')row('Эффект',publicDescription(entry)||'—',publicDescription(target)||'—');
  const ls=presentedStats(entry,data.stats),rs=presentedStats(target,data.stats),lm=new Map(ls.map(s=>[s.key,s])),rm=new Map(rs.map(s=>[s.key,s]));
  for(const key of new Set([...lm.keys(),...rm.keys()])){const a=lm.get(key),b=rm.get(key);row((a||b).label,a?statText(a):'—',b?statText(b):'—');}
  out.append(table);status.textContent='Выбран объект: '+target.name;
 };
 const filter=()=>{
  const text=normalize(search.value);match=choices.filter(x=>!text||normalize(x.name+' '+(factions.get(x.faction)?.name||'')).includes(text));index=-1;list.replaceChildren();search.removeAttribute('aria-activedescendant');
  for(const [i,x] of match.entries()){
   const button=make('button','compare-option');button.type='button';button.tabIndex=-1;button.id='cmp-'+i;button.setAttribute('role','option');button.setAttribute('aria-selected','false');
   const own=factions.get(x.faction),words=make('span');words.append(make('strong',null,x.name),make('small',null,own?.name||'Объект карты'));
   button.append(portrait(x),words);if(own){const mark=make('span','option-crest');mark.dataset.house=own.id;atlasRaceMark(mark,own.id,20);button.append(mark);}
   button.addEventListener('pointerdown',e=>e.preventDefault());button.addEventListener('click',()=>pick(x));list.append(button);
  }
  if(!match.length)list.append(make('p',null,'Ничего не найдено'));list.hidden=false;search.setAttribute('aria-expanded','true');status.textContent='Найдено: '+match.length;
 };
 search.addEventListener('input',filter);search.addEventListener('focus',()=>{search.select();filter();});
 search.addEventListener('keydown',e=>{if(e.key==='Escape'){close();return;}if(e.key==='Tab'){close();return;}
  if(['ArrowDown','ArrowUp','Enter'].includes(e.key)){e.preventDefault();if(list.hidden)filter();if(!match.length)return;if(e.key==='Enter'){pick(match[index<0?0:index]);return;}
   index=e.key==='ArrowDown'?(index+1)%match.length:(index<=0?match.length-1:index-1);
   [...list.children].forEach((el,i)=>el.setAttribute('aria-selected',String(i===index)));const el=list.children[index];search.setAttribute('aria-activedescendant',el.id);el.scrollIntoView({block:'nearest'});
  }});
 picker.addEventListener('focusout',e=>{if(!picker.contains(e.relatedTarget))close();});
 picker.append(label,search,list,status);pane.append(picker,out);fold.append(summary,pane);detail.append(fold);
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
function atlasOverview(family,edges,choose){
 const root=family.find(x=>x.key==='hq')||family[0],nodes=new Map(family.map(x=>[x.id,x]));
 const depth=new Map([[root.id,0]]),parent=new Map(),queue=[root.id];
 const outgoing=new Map(family.map(x=>[x.id,[]]));
 for(const e of edges)outgoing.get(e.from)?.push(e);
 for(let i=0;i<queue.length;i++){
  const from=queue[i];
  for(const e of outgoing.get(from)||[]){
   if(depth.has(e.to))continue;
   depth.set(e.to,depth.get(from)+1);parent.set(e.to,e);queue.push(e.to);
  }
 }
 const max=Math.max(...depth.values());const levels=[];
 for(const node of family){
  const level=depth.get(node.id)??max+1;(levels[level]??=[]).push(node);
 }
 // Place nodes near their actual spanning parent, not by article ordering alone.
 for(let c=1;c<levels.length;c++){
  const prev=new Map(levels[c-1].map((x,i)=>[x.id,i]));
  levels[c].sort((a,b)=>(prev.get(parent.get(a.id)?.from)??999)-(prev.get(parent.get(b.id)?.from)??999)||a.name.localeCompare(b.name,'ru'));
 }
 const W=164,H=64,row=77,lane=7,sidePadding=12,ports=new Map(),gapUses=new Map(),routes=[];
 const add=(m,key,v)=>{const a=m.get(key)||[];a.push(v);m.set(key,a);return a.length-1;};
 const kindNames={build:'строит',produce:'производит',research:'исследует',evolve:'эволюционирует в',unlock:'открывает',requires:'нужен для'};
 const coordinates=new Map();
 levels.forEach((xs,c)=>xs.forEach((x,i)=>coordinates.set(x.id,{c,i})));
 for(const e of edges){
  const a=coordinates.get(e.from),b=coordinates.get(e.to);if(!a||!b)continue;
  const delta=b.c-a.c,dir=delta<0?-1:1;
  const fromSide=dir,toSide=delta===0?1:-dir;
  const fromGap=fromSide===1?a.c:a.c-1,toGap=toSide===1?b.c:b.c-1;
  const r={e,a,b,fromSide,toSide,fromGap,toGap,bus:fromGap!==toGap};
  r.fromLane=add(gapUses,fromGap,r);
  r.toLane=r.bus?add(gapUses,toGap,r):r.fromLane;
  r.fromPort=add(ports,e.from+'|'+fromSide,r);r.toPort=add(ports,e.to+'|'+toSide,r);
  routes.push(r);
 }
 const bus=routes.filter(r=>r.bus);
 // Inter-column gutters (including the outside edges) reserve one x-lane per
 // incident path. Cross-column paths run through dedicated top bus y-lanes.
 const gaps=Array.from({length:levels.length+1},(_,i)=>Math.max(32,(gapUses.get(i-1)?.length||0)*lane+2*sidePadding));
 const left=[];let width=gaps[0];
 for(let c=0;c<levels.length;c++){left[c]=width;width+=W+gaps[c+1];}
 const top=30+bus.length*lane+38,height=top+Math.max(...levels.map(xs=>xs.length))*row+14;
 levels.forEach((xs,c)=>{
  const shift=Math.floor((Math.max(...levels.map(x=>x.length))-xs.length)*row/2);
  xs.forEach((x,i)=>Object.assign(coordinates.get(x.id),{x:left[c],y:top+shift+i*row}));
 });
 const gapX=(gap,k)=>(gap<0?0:left[gap]+W)+sidePadding+k*lane;
 const portY=(id,coord,side,k)=>coord.y+8+(k+1)*(H-16)/((ports.get(id+'|'+side)?.length||1)+1);
 const wrap=make('section','atlas-overview');wrap.setAttribute('aria-label','Общая карта развития');
 const head=make('div','atlas-overview-head'),title=make('h3',null,'Общая карта развития');
 const toggle=make('button','atlas-overview-toggle','Все связи');toggle.type='button';toggle.setAttribute('aria-pressed','false');
 head.append(title,toggle);
 const description=make('p','atlas-overview-note','Шаги показывают кратчайшие пути от штаба. Нажмите любой узел: подсветятся его прямые связи, ниже откроется подробный разбор. Кнопка «Все связи» показывает также дополнительные условия и обратные связи.');
 const viewport=make('div','atlas-overview-scroll');viewport.tabIndex=0;viewport.setAttribute('aria-label','Прокручиваемая схема всех объектов');
 const board=make('div','atlas-overview-board');board.style.width=width+'px';board.style.height=height+'px';
 const ns='http://www.w3.org/2000/svg',svg=document.createElementNS(ns,'svg');svg.classList.add('atlas-overview-lines');svg.setAttribute('aria-hidden','true');svg.setAttribute('viewBox','0 0 '+width+' '+height);svg.setAttribute('width',width);svg.setAttribute('height',height);
 const defs=document.createElementNS(ns,'defs');svg.append(defs);
 const colors={build:'#efbd76',produce:'#8ed8eb',research:'#bdb2ed',evolve:'#c9e993',unlock:'#e0e7e9',requires:'#e0e7e9'};
 for(const [kind,color] of Object.entries(colors)){
  const marker=document.createElementNS(ns,'marker');for(const [k,v] of Object.entries({id:'atlas-overview-'+kind,viewBox:'0 0 8 8',refX:'8',refY:'4',markerWidth:'6',markerHeight:'6',orient:'auto'}))marker.setAttribute(k,v);
  const p=document.createElementNS(ns,'path');p.setAttribute('d','M0 0L8 4L0 8Z');p.setAttribute('fill',color);marker.append(p);defs.append(marker);
 }
 // Keep horizontal segments on distinct tracks where they share an x interval.
 const tracks=[];
 function endpointY(preferred,coord,x0,x1){
  const lo=Math.min(x0,x1),hi=Math.max(x0,x1);
  const free=y=>y>=coord.y+5&&y<=coord.y+H-5&&tracks.every(t=>Math.abs(t.y-y)>=4||Math.min(hi,t.hi)<=Math.max(lo,t.lo));
  let chosen=preferred;
  for(let offset=0;offset<=H;offset++){
   if(free(preferred+offset)){chosen=preferred+offset;break;}
   if(offset&&free(preferred-offset)){chosen=preferred-offset;break;}
  }
  tracks.push({lo,hi,y:chosen});return chosen;
 }
 const paths=[];
 for(const r of routes){
  const {e,a,b,fromSide,toSide}=r,x1=a.x+(fromSide===1?W:0),x2=b.x+(toSide===1?W:0)+toSide*2;
  const gx1=gapX(r.fromGap,r.fromLane),gx2=gapX(r.toGap,r.toLane);
  const y1=endpointY(portY(e.from,a,fromSide,r.fromPort),a,x1,gx1),y2=endpointY(portY(e.to,b,toSide,r.toPort),b,gx2,x2);
  const p=document.createElementNS(ns,'path');const by=52+bus.indexOf(r)*lane;
  const d=r.bus?'M'+x1+' '+y1+'H'+gx1+'V'+by+'H'+gx2+'V'+y2+'H'+x2:'M'+x1+' '+y1+'H'+gx1+'V'+y2+'H'+x2;
  p.setAttribute('d',d);p.dataset.kind=e.kind;p.dataset.from=e.from;p.dataset.to=e.to;p.setAttribute('marker-end','url(#atlas-overview-'+e.kind+')');
  const label=document.createElementNS(ns,'title');label.textContent=graphEntryName(nodes.get(e.from))+' '+kindNames[e.kind]+' «'+graphEntryName(nodes.get(e.to))+'»';p.append(label);svg.append(p);paths.push({p,e});
 }
 board.append(svg);
 const handles=new Map();
 for(let c=0;c<levels.length;c++){
  const step=make('span','atlas-overview-step',c===0?'Штаб':c>max?'Другие объекты':'Шаг '+c);step.style.left=left[c]+'px';step.style.width=W+'px';board.append(step);
  for(const x of levels[c]){
   const pos=coordinates.get(x.id),b=make('button','atlas-overview-node');b.type='button';b.dataset.id=x.id;
   Object.assign(b.style,{left:pos.x+'px',top:pos.y+'px',width:W+'px',height:H+'px'});b.setAttribute('aria-label','Показать связи: '+graphEntryName(x));
   b.append(portrait(x),make('strong',null,graphEntryName(x)));b.addEventListener('click',()=>choose(x));board.append(b);handles.set(x.id,b);
  }
 }
 viewport.append(board);wrap.append(head,description,viewport);
 let current=root,all=false,span=new Set(parent.values());
 function update(x){
  if(!x)return;current=x;const related=new Set();
  for(const {p,e} of paths){
   const active=e.from===x.id||e.to===x.id;if(active)related.add(e.from===x.id?e.to:e.from);
   p.classList.toggle('is-current',active);p.classList.toggle('is-shown',active||all||span.has(e));
  }
  for(const [id,b] of handles){b.setAttribute('aria-pressed',String(id===x.id));b.classList.toggle('is-related',related.has(id));}
 }
 toggle.addEventListener('click',()=>{all=!all;toggle.setAttribute('aria-pressed',String(all));toggle.textContent=all?'Основные пути':'Все связи';update(current);});
 update(root);
 return {element:wrap,update};
}

function techTree(faction,nodeId){
 const family=data.entries.filter(x=>x.faction===faction.id),nodes=new Map(family.map(x=>[x.id,x]));
 const edges=atlasTreeGraph(family);
 let selected=nodes.get(nodeId)||family.find(x=>x.key==='hq')||family[0];
 if(!selected)return;
 const verbs={build:'строит',produce:'производит',research:'исследует',evolve:'эволюционирует в',unlock:'открывает',requires:'нужен для'};
 const legendText={build:'Строительство',produce:'Производство',research:'Исследование',evolve:'Эволюция',unlock:'Открытие доступа',requires:'Дополнительное требование'};
 const box=make('section','tech-tree atlas-tech-tree');box.append(make('h3',null,'Связи расы'),make('p','tree-intro','Связи показывают, что нужно для выбранного объекта и что он строит, выпускает или открывает.'));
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
 const legend=make('div','atlas-tree-legend');legend.setAttribute('aria-label','Обозначения связей');
 for(const k of Object.keys(verbs)){if(!edges.some(e=>e.kind===k))continue;const l=make('span','atlas-tech-kind',legendText[k]);l.dataset.kind=k;legend.append(l);}
 const diagram=make('div','atlas-tree-diagram');
 const before=make('section','atlas-tree-side atlas-tree-in'),panel=make('section','atlas-tree-focus'),after=make('section','atlas-tree-side atlas-tree-out');
 panel.setAttribute('aria-label','Выбранный узел');panel.tabIndex=-1;
 diagram.append(before,panel,after);box.append(chooser,legend,diagram,make('h3','atlas-tree-index-title','Все объекты расы'),index);detail.append(box);
 const overview=atlasOverview(family,edges,y=>select(y));box.insertBefore(overview.element,diagram);overview.element.classList.add("atlas-overview-mapshot");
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
  if(save)history.replaceState(history.state,'',href(faction.id,'','tree',x.id));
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

function renderDetail(focus=false){
 releaseTree();releaseTree=()=>{};
 const {item,faction}=route;
 const {head,heading}=intro(item,item?factions.get(item.faction):faction);
 const back=make('button','back-catalog','↑ К каталогу');
 back.type='button';
 back.textContent='← К списку';
 back.addEventListener('click',()=>{if(history.state?.atlasDepth)history.go(-history.state.atlasDepth);else go(href(faction?.id),false);});
 detail.replaceChildren(back,!item&&faction?.id==='bastion'&&!route.tree?ostovChapter(head):head);
 if(route.removed){
  const note=make('p','availability','Этой записи больше нет. Выберите другую в каталоге.');note.setAttribute('role','status');detail.prepend(note);
 }
 detail.scrollTop=0;
 if(item){
  highlights(item);
  const desc=publicDescription(item);if(desc)detail.append(make('p','entry-desc',desc));
  const allow=publicAvailability(item);if(allow)detail.append(make('p','entry-rule',allow));
  const how=item.category==='unit'?'Как получить':item.category==='building'?'Как построить':'Где изучить';
  linksRow(item.id==='bastion:bastion_tumor'?'Как появляется':how,item.producers);showRequirements(item);
  techLinks(item);
  compareEntry(item);
  showMechanics(visibleMechanics(item));
  showStats(item);

 }else if(faction&&route.tree){
  head.classList.remove('house-cover');heading.textContent=faction.name+' · дерево';
  const up=make('a','tree-entry', '← К обзору расы');up.href=href(faction.id);detail.append(up);techTree(faction,route.node);
 }else if(faction){
  const tree=make('a','tree-entry','Дерево расы →');tree.href=href(faction.id,'','tree');detail.append(tree);
  if(front){
   tree.hidden=true;
   // The V4 opening is a brief title; preserve the full canonical overview below it.
   if(faction.id==='bastion'&&publicDescription(faction))detail.append(make('p','entry-desc ostov-overview-note',publicDescription(faction)));
   const lore=WORLD_LORE.factions[faction.id];if(lore?.text){const fold=make('details','chapter-lore');fold.append(make('summary',null,'История расы'),make('p','lore',lore.text));detail.append(fold);}
   const feature=make('nav','chapter-index');feature.setAttribute('aria-label','Объекты расы');
   const illustrated=data.entries.filter(x=>x.faction===faction.id&&atlasMedia[x.id]);
   for(const category of ['building','unit']){
    const objects=illustrated.filter(x=>x.category===category);const x=objects.find(x=>x.key!=='node'&&x.key!=='depot'&&x.key!=='worker'&&x.key!=='guide')||objects[0];
    if(!x)continue;const a=entryLink(x);a.className='chapter-specimen';const pic=new Image();pic.loading='lazy';pic.decoding='async';pic.alt='';pic.src=atlasMedia[x.id].poster;
    const caption=make('span');caption.append(make('small',null,labels[category]),make('strong',null,x.name));a.replaceChildren(pic,caption);feature.append(a);
   }
   if(feature.childElementCount)detail.append(make('h3',null,'Из каталога'),feature);
  }else if(faction.desc)detail.append(make('p',null,faction.desc));
  showMechanics(visibleMechanics(faction),'Особенности расы');
  const menu=make('div','overview');
  for(const [id,label] of [['unit','Юниты'],['building','Постройки'],['research','Исследования и эволюции']]){
   const count=data.entries.filter(x=>x.faction===faction.id&&x.category===id).length;
   if(!count)continue;
   const button=make('a',null,label+' · '+count);
   button.href=href(faction.id);
   button.addEventListener('click',e=>{
    if(e.ctrlKey||e.metaKey||e.altKey||e.shiftKey)return;
    e.preventDefault();category.value=id;query.value='';openIndex(true);renderCatalog(true);
    catalog.querySelector('a')?.focus();catalog.scrollIntoView({block:'nearest'});
   });
   menu.append(button);
  }
  if(menu.childElementCount)detail.append(make('h3',null,'Каталог расы'),menu);
  const lore=WORLD_LORE.factions[faction.id];
  if(!front&&lore?.text)detail.append(make('h3',null,'История'),make('p','lore',lore.text));
 }else{
  detail.append(factionDeck());
  const jump=make('button','index-jump','Открыть алфавитный указатель →');jump.type='button';
  jump.addEventListener('click',()=>openIndex(true,true));detail.append(jump);
  showOverview('Режимы игры',data.modes);
  showOverview('Карты',data.maps);
 }
 document.title=(item?.name||faction?.name||'Энциклопедия')+' · SALTWARS';
 if(focus){
  heading.focus({preventScroll:true});
  if(matchMedia('(max-width:680px)').matches)window.scrollTo(0,0);
 }
}
function renderCatalog(reset=false,reveal=false){
 const wanted=normalize(query.value).split(/\s+/).filter(Boolean);
 const faction=route.faction?.id,categoryId=category.value;
 document.body.classList.toggle('is-filtering',!!wanted.length||categoryId!=='all');
 const picked=searchIndex.filter(({entry,haystack})=>
  (!faction||entry.faction===faction)&&matchesCategory(entry,categoryId)&&
  wanted.every(term=>haystack.includes(term)));
 if(wanted.length){
  const needle=normalize(query.value);
  const rank=({entry})=>normalize(entry.name)===needle?0:normalize(entry.name).includes(needle)?1:normalize(entry.role).includes(needle)?2:3;
  picked.sort((a,b)=>rank(a)-rank(b));
 }
 const previous=reset?0:catalog.scrollTop,body=fragment();
 byId('count').textContent='Найдено: '+picked.length;
 let current;
 for(const {entry} of picked){
  const a=entryLink(entry);
  // Do not decode all six gameplay atlases merely to open the cover.
  // Narrow lists keep the individual silhouettes; the unfiltered list uses
  // race badges (except the small explicit symbols for research items).
  a.replaceChildren(faction||wanted.length||categoryId!=='all'||entry.category==='research'?portrait(entry,undefined,true):portrait(undefined,factions.get(entry.faction),true));
  const content=make('span');
  const tag=[catalogType(entry),factions.get(entry.faction)?.name].filter(Boolean).join(' · ');
  content.append(make('strong',null,entry.name),make('small',null,tag));
  a.append(content);
  if(entry.id===route.item?.id){
   a.setAttribute('aria-current','page');current=a;
  }
  body.append(a);
 }
 if(!picked.length)body.append(make('p','empty','Ничего не найдено. Попробуйте другое слово или раздел.'));
 catalog.replaceChildren(body);
 catalog.scrollTop=previous;
 if(reveal&&current){
  const a=current.getBoundingClientRect(),c=catalog.getBoundingClientRect();
  if(a.top<c.top)catalog.scrollTop-=c.top-a.top;
  else if(a.bottom>c.bottom)catalog.scrollTop+=a.bottom-c.bottom;
 }
}
const navSnapshot=()=>({indexOpen:document.body.classList.contains('index-open'),q:query.value,cat:category.value,top:catalog.scrollTop,detailTop:detail.scrollTop,y:window.scrollY});
function saveNav(){
 history.replaceState({...history.state,atlas:navSnapshot()},'');
}
function updateRoute(focus=false,restore=null){
 route=parseRoute();
 document.body.dataset.house=route.item?.faction||route.faction?.id||'';
 document.body.classList.toggle('is-cover',!route.item&&!route.faction);
 if(route.item)history.replaceState({...history.state,atlasFilter:route.faction?.id||'all'},'');
 if(restore){query.value=restore.q||'';category.value=Array.from(category.options).some(o=>o.value===restore.cat)?restore.cat:'all';}
 document.body.classList.toggle('is-entry',!!route.item);
 document.body.classList.toggle('is-house',!!route.faction&&!route.item);document.body.classList.toggle('is-tree',!!route.tree);
 for(const a of byId('factions').children){
  const active=a.dataset.house===(route.faction?.id||'');
  a.toggleAttribute('data-active',active);
  if(active)a.setAttribute('aria-current','true');else a.removeAttribute('aria-current');
 }
 renderCatalog(false,!restore);renderDetail(focus);openIndex(restore?.indexOpen ?? (!route.item && !!(restore?.q || (restore?.cat && restore.cat!=='all'))));
 if(restore){catalog.scrollTop=restore.top||0;detail.scrollTop=restore.detailTop||0;window.scrollTo(0,restore.y||0);}
}
function go(hash,focus=false){
 if(hash===location.hash){updateRoute(focus);return;}
 saveNav();
 const p=new URLSearchParams(hash.slice(1)),target=entries.get(p.get('entry')),fromItem=!!route.item;
 const atlasDepth=target?(fromItem?(history.state?.atlasDepth?history.state.atlasDepth+1:0):1):0;
 history.pushState({atlasDepth},'',hash);
 if(!target){query.value='';category.value='all';}
 if(!target||fromItem)catalog.scrollTop=0;
 updateRoute(focus);window.scrollTo(0,0);saveNav();
}
document.addEventListener('click',e=>{
 const a=e.target.closest('a[href^="#"]');
 if(!a||e.defaultPrevented||e.metaKey||e.ctrlKey||e.altKey||e.shiftKey)return;
 e.preventDefault();go(a.getAttribute('href'),a.hasAttribute('data-open'));
});
byId('index-toggle').addEventListener('click',()=>openIndex(!document.body.classList.contains('index-open'),!document.body.classList.contains('index-open')));
byId('index-close').addEventListener('click',()=>{openIndex(false);byId('index-toggle').focus();});
query.addEventListener('input',()=>{openIndex(true);renderCatalog(true);saveNav();});
query.addEventListener('keydown',e=>{if(e.key==='Escape')openIndex(false);if(e.key==='ArrowDown'){openIndex(true);catalog.querySelector('a')?.focus();}});

category.addEventListener('change',()=>{
 openIndex(true);renderCatalog(true);saveNav();
});
window.addEventListener('hashchange',()=>{if(data)updateRoute(false,history.state?.atlas||(new URLSearchParams(location.hash.slice(1)).has('entry')?null:{q:'',cat:'all'}));});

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
