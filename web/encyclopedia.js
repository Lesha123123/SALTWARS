import {crest,hullPortrait} from './faction-visual.js';
import {factionNames,WORLD_LORE} from './lore.js';
import {lite} from './edition.js';

document.documentElement.classList.toggle('lite',lite);

const byId=id=>document.getElementById(id);
const catalog=byId('catalog'),detail=byId('detail'),query=byId('query'),category=byId('category');
const staticMode=document.body.hasAttribute('data-static');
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
let data, entries, factions, modes, route={}, searchIndex, pendingFocus=false;
const make=(tag,cls,text)=>{
 const node=document.createElement(tag);
 if(cls)node.className=cls;
 if(text!==undefined)node.textContent=text;
 return node;
};
const fragment=()=>document.createDocumentFragment();
const onlyArena=entry=>!!entry.modes?.length&&entry.modes.every(id=>id.startsWith('arena'));
const matchesCategory=(entry,id)=>id==='all'||(id==='arena'?onlyArena(entry):entry.category===id);

function href(faction='',entry=''){
 const values=new URLSearchParams();
 if(faction)values.set('faction',faction);
 if(entry)values.set('entry',entry);
 return '#'+values.toString();
}
function parseRoute(){
 const p=new URLSearchParams(location.hash.slice(1));
 const item=entries.get(p.get('entry'));
 const faction=factions.get(p.get('faction'));
 // An entry link is canonical even when someone pasted a mismatching faction.
 return {item,faction:item?(item.faction?factions.get(item.faction):undefined):faction};
}
function portrait(entry,faction,small=false){
 const house=entry?.faction||faction?.id||'';
 const box=make('span','insignia');
 box.dataset.house=house;
 box.setAttribute('aria-hidden','true');
 // faction-visual only returns markup from the game's local atlas.
 box.innerHTML=(entry?hullPortrait(entry.key,house):'')||crest(house,small?16:34);
 return box;
}
function factionLink(faction){
 const a=make('a','faction');
 a.href=href(faction?.id);
 a.dataset.house=faction?.id||'';
 a.innerHTML=faction?crest(faction.id,17):'';
 a.append(document.createTextNode(faction?.name||'Все фракции'));
 return a;
}
function linksRow(title,ids){
 const list=make('ul','related');
 for(const id of ids||[]){
  const entry=entries.get(id);
  if(!entry)continue;
  const item=make('li');
  item.append(entryLink(entry));
  list.append(item);
 }
 if(list.childElementCount)detail.append(make('h3',null,title),list);
}
function entryLink(entry){
 const a=make('a',null,entry.name);
 a.href=href(entry.faction,entry.id);
 a.dataset.open='';
 return a;
}
function showStats(entry,parent=detail){
 const list=make('dl','stats');
 for(const stat of data.stats||[]){
  if(!Object.hasOwn(entry.stats||{},stat.key)||entry.stats[stat.key]===null)continue;
  const value=entry.stats[stat.key],field=make('div');
  field.dataset.stat=stat.key;
  const display=typeof value==='number'?format.format(value):typeof value==='boolean'?value?'Да':'Нет':value;
  field.append(make('dt',null,stat.label),make('dd',null,display+(stat.unit&&typeof value==='number'?' '+stat.unit:'')));
  list.append(field);
 }
 if(list.childElementCount)parent.append(make(parent===detail?'h3':'h4',null,'Характеристики'),list);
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
 if(!entry.requirements?.length)return;
 const list=make('ul','requirements');
 for(const requirement of entry.requirements){
  const row=make('li'),target=entries.get(requirement.entryId);
  row.textContent=requirement.text;
  if(target)row.append(' ',entryLink(target));
  list.append(row);
 }
 detail.append(make('h3',null,'Требования'),list);
}
function showModes(entry){
 if(!entry.modes?.length)return;
 const tags=make('ul','tags');
 for(const id of entry.modes){
  const mode=modes.get(id);
  if(mode){
   const li=make('li');li.append(make('span',null,mode.name));tags.append(li);
  }
 }
 if(tags.childElementCount)detail.append(make('h3',null,'Где доступно'),tags);
}
function showOverview(title,items){
 if(!items?.length)return;
 const list=make('div','folds');
 for(const item of items){
  const fold=make('details','fold'),summary=make('summary',null,item.name),body=make('div','fold-body');
  fold.dataset.id=item.id;
  if(item.desc)body.append(make('p',null,item.desc));
  if(item.formats?.length){
   const formats=make('ul','tags');
   const formatNames={teams:'Команды',ffa:'Каждый за себя'};
   for(const form of item.formats){
    if(!form.players?.length)continue;
    const li=make('li');
    li.append(make('span',null,(formatNames[form.mode]||form.mode)+' · Игроки: '+form.players.join(', ')));
    formats.append(li);
   }
   if(formats.childElementCount)body.append(formats);
  }
  showStats(item,body);
  showMechanics(item.mechanics,'Правила',body);
  fold.append(summary,body);
  list.append(fold);
 }
 detail.append(make('h3',null,title),list);
}
function tabFor(label,target){
 const a=make('a',null,label);
 a.href=target;
 return a;
}
function intro(entry,faction){
 const head=make('header'),copy=make('div'),heading=make('h2',null,entry?.name||faction?.name||'Полевой справочник');
 heading.tabIndex=-1;
 const type=entry?labels[entry.category]||'Объект':faction?'Фракция':'SALTWARS · каталог';
 copy.append(make('span','meta',[type,entry&&faction?.name].filter(Boolean).join(' · ')),heading);
 if(entry?.role)copy.append(make('span','role',entry.role));
 head.append(copy);
 if(entry||faction)head.append(portrait(entry,faction));
 return {head,heading};
}
function renderDetail(focus=false){
 const {item,faction}=route;
 const {head,heading}=intro(item,item?.faction?factions.get(item.faction):faction);
 const back=make('button','back-catalog','↑ К каталогу');
 back.type='button';
 back.addEventListener('click',()=>{query.focus({preventScroll:true});query.scrollIntoView({block:'center'});});
 detail.replaceChildren(back,head);
 detail.scrollTop=0;
 if(item){
  if(item.desc)detail.append(make('p',null,item.desc));
  if(item.availability)detail.append(make('p','availability',item.availability));
  showStats(item);
  showMechanics(item.mechanics);
  showRequirements(item);
  linksRow(item.category==='research'?'Где изучить':'Где получить',item.producers);
  linksRow(item.category==='research'?'Что открывает':'Что выпускает / открывает',item.produces);
  showModes(item);
 }else if(faction){
  if(faction.desc)detail.append(make('p',null,faction.desc));
  showMechanics(faction.mechanics,'Особенности фракции');
  const menu=make('div','overview');
  for(const [id,label] of [['unit','Юниты'],['building','Постройки'],['research','Исследования и эволюции']]){
   const count=data.entries.filter(x=>x.faction===faction.id&&x.category===id).length;
   if(!count)continue;
   const button=make('a',null,label+' · '+count);
   button.href=href(faction.id);
   button.addEventListener('click',e=>{
    if(e.ctrlKey||e.metaKey||e.altKey||e.shiftKey)return;
    e.preventDefault();category.value=id;query.value='';renderCatalog(true);
    catalog.querySelector('a')?.focus();catalog.scrollIntoView({block:'nearest'});
   });
   menu.append(button);
  }
  if(menu.childElementCount)detail.append(make('h3',null,'Каталог фракции'),menu);
  const lore=WORLD_LORE.factions[faction.id];
  if(lore?.text)detail.append(make('h3',null,'История'),make('p','lore',lore.text));
 }else{
  detail.append(make('p',null,'Выберите фракцию, чтобы узнать её особенности, или откройте карточку из каталога. Поиск понимает название и роль объекта.'));
  const menu=make('div','overview');
  for(const f of data.factions)menu.append(tabFor(f.name,href(f.id)));
  detail.append(menu);
  showOverview('Режимы игры',data.modes);
  showOverview('Карты',data.maps);
 }
 document.title=(item?.name||faction?.name||'Энциклопедия')+' · SALTWARS';
 if(focus){
  heading.focus({preventScroll:true});
  if(matchMedia('(max-width:680px)').matches)detail.scrollIntoView({block:'start'});
 }
}
function renderCatalog(reset=false,reveal=false){
 const wanted=normalize(query.value).split(/\s+/).filter(Boolean);
 const faction=route.faction?.id,categoryId=category.value;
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
  a.replaceChildren(portrait(entry,undefined,true));
  const content=make('span'),arena=onlyArena(entry);
  const tag=[labels[entry.category],factions.get(entry.faction)?.name,arena?'Стычка':''].filter(Boolean).join(' · ');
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
function updateRoute(){
 const previous=route,focus=pendingFocus;
 pendingFocus=false;
 route=parseRoute();
 if(!route.item&&route.faction?.id!==previous.faction?.id){
  query.value='';category.value='all';
 }
 if(route.item){
  if(!matchesCategory(route.item,category.value))category.value='all';
  const hay=searchIndex.find(r=>r.entry.id===route.item.id)?.haystack||'';
  if(!normalize(query.value).split(/\s+/).every(term=>hay.includes(term)))query.value='';
 }
 for(const a of byId('factions').children){
  const active=a.dataset.house===(route.faction?.id||'');
  a.toggleAttribute('data-active',active);
  if(active)a.setAttribute('aria-current','true');else a.removeAttribute('aria-current');
 }
 renderCatalog(route.faction?.id!==previous.faction?.id,true);
 renderDetail(focus);
}
document.addEventListener('click',e=>{
 const a=e.target.closest('a[data-open]');
 if(!a||e.defaultPrevented||e.metaKey||e.ctrlKey||e.altKey||e.shiftKey)return;
 pendingFocus=true;
 if(a.hash===location.hash){
  e.preventDefault();updateRoute();
 }
});
query.addEventListener('input',()=>renderCatalog(true));
category.addEventListener('change',()=>{
 if(category.value==='arena'&&route.faction){
  history.pushState(null,'',href());
  updateRoute();
  category.value='arena';
 }
 renderCatalog(true);
});
window.addEventListener('hashchange',()=>{if(data)updateRoute();});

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
  updateRoute();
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
