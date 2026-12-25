// Display projections only. Do not alter the numerical JSON or dependency IDs.
const format=new Intl.NumberFormat('ru-RU',{maximumFractionDigits:5});
const hidden=new Set(['autoAggro','specSight','foundationHP','foundationShield','radius','queueSize','maxPlannedOrders','hz','size','equalPoints','refill','lineHalfWidth','stationarySight','pulseSight','afterSight','afterStationarySight']);
const labels={armor:'Броня',damage:'Урон',speed:'Скорость',range:'Дальность атаки',sight:'Обзор',pop:'Занимаемые места',providesCap:'Дополнительные места',salvage:'Возврат соли при уничтожении',sourceRange:'Дальность от Истока до жилы'};
const unitOf=(key,old)=>['speed','afterSpeed'].includes(key)?'м/с':old==='кл.'||old==='шагов'?'м':old==='кл./с'?'м/с':old;
const val=(value,unit='')=>typeof value==='number'?format.format(value)+(unit?' '+unit:''):typeof value==='boolean'?value?'Да':'Нет':String(value);
function timeName(entry){
 if(entry.category==='building')return 'Время строительства';
 if(entry.category==='unit')return entry.faction==='bastion'?'Время выращивания':'Время производства';
 if(entry.role==='Эволюция')return 'Время эволюции';
 if(entry.role==='Производственный модуль')return 'Время установки';
 return 'Время исследования';
}
export function displayedStats(entry,descriptors){
 const values=entry.stats||{},rows=[];
 const has=k=>Object.hasOwn(values,k)&&values[k]!==null;
 for(const {key,label,unit} of descriptors||[]){
  if(hidden.has(key)||!has(key)||entry.formats&&key==='pointCount')continue;
  if(key==='time'&&entry.role==='Перенос места выпуска'&&values[key]===0)continue;
  let display=key==='salvage'&&values[key]===0?'Нет':val(values[key],unitOf(key,unit));
  if(key==='sight'){
   if(has('stationarySight'))display+=', на месте '+val(values.stationarySight,'м');
   if(has('pulseSight'))display+=', во время импульса '+val(values.pulseSight,'м');
   if(has('afterSight'))display+='; после исследования '+val(values.afterSight,'м');
   if(has('afterStationarySight'))display+=', на месте '+val(values.afterStationarySight,'м');
  }
  rows.push({key,label:key==='time'?timeName(entry):labels[key]||label,value:display});
 }
 // Research itself may not have a base sight stat.
 if(!has('sight')&&(has('afterSight')||has('afterStationarySight'))){
  const parts=[];
  if(has('afterSight'))parts.push(val(values.afterSight,'м'));
  if(has('afterStationarySight'))parts.push('на месте '+val(values.afterStationarySight,'м'));
  rows.push({key:'sight',label:'Обзор после исследования',value:parts.join(', ')});
 }
 return rows;
}
export function displayedRequirements(entry){
 const producers=new Set(entry.producers||[]),seen=new Set();
 return (entry.requirements||[]).filter(r=>{
  if(!r.entryId||producers.has(r.entryId)||seen.has(r.entryId))return false;
  seen.add(r.entryId);return true;
 });
}
export function playersSummary(formats){
 const all=[...new Set((formats||[]).flatMap(f=>f.players||[]))].sort((a,b)=>a-b);
 if(!all.length)return '';
 const contiguous=all.length>1&&all.every((n,i)=>n===all[0]+i);
 const count=contiguous?all[0]+'–'+all.at(-1):all.join(' или ');
 const team=(formats||[]).find(f=>f.mode==='teams'),ffa=(formats||[]).find(f=>f.mode==='ffa');
 let text='Игроки: '+count;
 if(team&&!ffa)text+='. Только команды';
 if(team&&ffa&&team.players.length<all.length&&all.length<=3)text+='. Команды: '+team.players.map(n=>n/2+'×'+n/2).join(' или ');
 return text;
}
