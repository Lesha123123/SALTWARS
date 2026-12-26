// Release presentation only. IDs, transport, recovery and command text are not renamed.
export const TITLE='SALTWARS';
export const VERSION='4.4.0';
export const objectiveNames=Object.freeze({control:'Удержание точек',elimination:'На выбывание',skirmish:'Стычка'});
export const factionNames=Object.freeze({forge:'Мартен',drift:'Вельты',prism:'Ирис',bastion:'Остов'});
const factionAdvice=Object.freeze({
  forge:['Заслон удерживает позиции, ремонтник','Шиномонтаж открывает Заслон в Роддоме. Поставьте его на точку, чтобы сдержать разведчиков. Ремонтник'],
  drift:['Проводник помогает сменить позицию, перехватчик','Разгон открывает Маяк в Сборщике. Оставьте его на пути своих рабочих с солью: рядом без преграды они идут быстрее. Перехватчик'],
});
export function displayCatalog(raw){
  const view={...raw,factions:raw.factions.map(f=>{
    const advice=factionAdvice[f.id];
    return {...f,name:factionNames[f.id]||f.name,...(advice?{desc:f.desc.replace(...advice)}:{})};
  }),
    maps:raw.maps.map(m=>m.id==='ring'&&!m.formats?.length?{...m,desc:'Первый захват центральной точки контроля открывает горные проходы для всех. До захвата можно пройти в обход.'}:m),
    kinds:{...raw.kinds}};
  for(const [kind,change] of Object.entries({
    suppressor:{desc:raw.kinds.suppressor.desc.replace('Дальняя поддержка Цеха.','Дальняя поддержка Мартена.')},
    observer:{desc:raw.kinds.observer.desc.replace('не захватывает станции','не занимает точки контроля')},
    shield:{desc:raw.kinds.shield.desc.replace('не захватывает ретрансляторы','не занимает точки контроля')},
    relay:{name:'Точка контроля',desc:'Удерживайте точку своим вооружённым подвижным бойцом. Если рядом вооружённые бойцы противника, очки не начисляются. Ценность точки зависит от карты.'},
  }))view.kinds[kind]={...raw.kinds[kind],...change};
  return view;
}
export function displayResultReason(reason){
  return reason==='Победа по очкам ретрансляторов'?'Победа по очкам за точки контроля':reason;
}


export const WORLD_LORE = Object.freeze({
  title: 'Архив плато',
  intro: 'Когда водохранилище осушили, по соляному дну проложили дороги к янтарной соли. Из неё делают силовые ячейки для дронов и насосов. После сдвига породы связь уцелела через сеть ретрансляторов. По ним согласуют подачу воды и предупреждают об обвалах. Кто держит узел, тот решает, чьи грузы пойдут первыми.',
  factions: Object.freeze({
    forge: Object.freeze({
      title: factionNames.forge,
      line: 'Переплавляют обломки, возвращая часть соли.',
      text: 'Мартен вырос из ремонтных бригад береговой насосной. После сдвига они собирали приводы из уцелевших секций, и такие же крепления пошли на дроны. Мартен охраняет узлы за долю соли. Если запчастей не хватает, его бригадиры сами решают, какой посёлок оставят ждать ремонта.',
    }),
    drift: Object.freeze({
      title: factionNames.drift,
      line: 'Строят на ходу и перевозят готовую базу.',
      text: 'Когда люди покинули соляные дороги, колонны продолжили движение. За сотни рейсов их общий навигатор научился выбирать собственные цели. Теперь каждая машина Вельтов мыслит сама. Курьеры доставляют комплекты из Мозга для новых крупных зданий. Для малых модулей достаточно посадочного маяка. После установки конструкция собирается сама. Готовые модули, кроме Мозга, можно перевезти ближе к новой базе.'
    }),
    prism: Object.freeze({
      title: factionNames.prism,
      line: 'Передают энергию и подкрепления через кристаллы.',
      text: 'Первым признаком жизни Ириса стала цепочка огней в глубине соляной жилы. Существа внутри кристаллов обмениваются импульсами и собирают тела из осколков. Ткачи закладывают фундамент и питают новые здания общим потоком энергии. Связанные постройки помогают восстановить щиты. Там, где держится связь, Щель может принять нового бойца прямо у линии фронта.'
    }),
    bastion: Object.freeze({
      title: factionNames.bastion,
      line: 'Выращивают живую базу и питают её слизью.',
      text: 'Глубоко под плато Матка укрыла первый выводок в трещинах корки. Муравьи разрастают колонию, превращаясь в новые здания. Корневище тянется за добычей, Плеватель охраняет проход, а на слизи заживают раны. Даже разрушенный орган способен навредить обидчику.'
    }),
  }),
  maps: Object.freeze({
    ring: 'Центральная точка контроля связана со старыми затворами: первый захват открывает короткие проходы всем.',
    delta: 'Скальные гряды прерывают обзор. В центре соль добывается быстрее. По краям карты отмечены места для баз рядом со скоплениями соли.',
    quarry: 'Оба спуска в Нижний карьер открыты. На дне жила с большим запасом соли, а в обходном поясе отмечены места для новых баз. Размер карты не зависит от числа игроков.',
    reservoir: 'Промысел осушили, а трубы остались. Четыре моста ведут в обход центра. В углах отмечены площадки для новых баз и группы соляных жил. Можно играть каждый за себя или командами.',
    dams: 'Два фронта на отдельных насыпях. Меняйте фронт через тыл. Рядом с отмеченными местами для баз находятся скопления соли. В удержании обе точки равнозначны.',
  }),
});


// Keep the eight-seat room and this smaller map limit separate.
export function routeSeatLimit(id,mapRule){
  const counts=mapRule?.formats?.flatMap(f=>f.players||[])||[];
  if(counts.length)return Math.max(...counts);
  return id==='quarry'||id==='dams'||id==='reservoir'?4:0;
}
export function routeMapLabel(id,mapRule){
  const formats=mapRule?.formats||[],counts=formats.flatMap(f=>f.players||[]);
  if(counts.length){
    const lo=Math.min(...counts),hi=Math.max(...counts),teams=formats.some(f=>f.mode==='teams'),ffa=formats.some(f=>f.mode==='ffa');
    const slots=(lo===hi?String(lo):lo+'–'+hi)+' '+(hi===2||hi===3||hi===4?'игрока':hi===1?'игрок':'игроков');
    const modes=teams&&ffa?'Каждый за себя или равные команды':teams?'Равные команды':ffa?'Каждый за себя':'';
    return slots+(modes?' · '+modes:'');
  }
  return id==='reservoir'?'2–4 игрока · Каждый за себя, 1×1 или 2×2':'Карта на 4 игроков · 1×1 или 2×2';
}
export function routeRosterHint(id,mode,count,host,mapRule){
  const max=routeSeatLimit(id,mapRule);
  if(!max)return '';
  if(count>max){
    const n=count-max,places=n+' '+(n===1?'место':n<5?'места':'мест');
    return host?'Освободите '+places+' или выберите другую карту.':
      'Попросите ведущего освободить '+places+' или выбрать другую карту.';
  }
  if(mapRule?.formats?.length){
    const format=mapRule.formats.find(f=>f.mode===mode);
    if(count<2)return 'Пригласите второго игрока или добавьте бота.';
    if(!format?.players.includes(count))return mode==='teams'?'Для равных команд добавьте игрока или бота.':'Выберите допустимое число игроков.';
    return '';
  }
  if(id==='reservoir'&&mode!=='teams')return count<2?'Пригласите второго игрока или добавьте бота.':'';
  const teams=mode==='teams'?'':host?'Выберите «Команды». ':'Ведущий должен выбрать «Команды». ';
  if(count===1)return teams+'Для матча 1×1 пригласите второго игрока или добавьте бота.';
  if(count===3)return teams+(host?'Для матча 2×2 пригласите четвёртого игрока или добавьте бота.':
    'Для матча 2×2 нужен четвёртый игрок. Бота может добавить ведущий.');
  return '';
}

// Keep this lobby-only mirror of sim.MapStartProblem independent of the
// match wire. The server validates that exact room again before spawning.
export function routeStartProblem(id,mode,objective,seats,mapRule){
  if(mapRule?.formats?.length){
    const format=mapRule.formats.find(f=>f.mode===mode),name=mapRule.name||'Карта';
    const a=seats.filter(p=>p.team===1).length,b=seats.filter(p=>p.team===2).length;
    const max=routeSeatLimit(id,mapRule);
    if(mode==='teams'&&(!format?.players.includes(seats.length)||a!==b||a+b!==seats.length))return '«'+name+'»: нужны две равные команды от 1×1 до '+max/2+'×'+max/2+'.';
    return format?.players.includes(seats.length)?'':'«'+name+'»: нужно от 2 до '+max+' игроков.';
  }
  if(!routeSeatLimit(id,mapRule))return '';
  if(id==='reservoir'&&mode!=='teams')return seats.length>=2&&seats.length<=4?'':'«Резервуар»: нужно от 2 до 4 игроков.';
  const name=id==='reservoir'?'Резервуар':id==='quarry'?'Нижний карьер':'Две дамбы';
  if(mode!=='teams'||(seats.length!==2&&seats.length!==4))return '«'+name+'»: нужны команды 1×1 или 2×2.';
  const a=seats.filter(p=>p.team===1).length,b=seats.filter(p=>p.team===2).length;
  if(a!==b||a+b!==seats.length)return '«'+name+'»: распределите игроков поровну по командам.';
  return '';
}
