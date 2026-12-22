// Release presentation only. IDs, transport, recovery and command text are not renamed.
export const TITLE='SALTWARS';
export const VERSION='3.10.0';
export const objectiveNames=Object.freeze({control:'Удержание точек',elimination:'На выбывание',skirmish:'Стычка'});
export const factionNames=Object.freeze({forge:'Мартен',drift:'Вельты',prism:'Ирис',bastion:'Остов'});
const factionAdvice=Object.freeze({
  forge:['Заслон удерживает позиции, ремонтник','Заслон доступен сразу в штабе. Поставьте его на точку, чтобы сдержать разведчиков. Ремонтник'],
  drift:['Проводник помогает сменить позицию, перехватчик','Проводник доступен сразу в штабе. Оставьте его на пути своих рабочих с солью: рядом без преграды они идут быстрее. Перехватчик'],
});
export function displayCatalog(raw){
  const view={...raw,factions:raw.factions.map(f=>{
    const advice=factionAdvice[f.id];
    return {...f,name:factionNames[f.id]||f.name,...(advice?{desc:f.desc.replace(...advice)}:{})};
  }),
    maps:raw.maps.map(m=>m.id==='ring'?{...m,desc:'Первый захват центральной точки контроля открывает горные проходы для всех. До захвата можно пройти в обход.'}:m),
    kinds:{...raw.kinds}};
  for(const [kind,change] of Object.entries({
    suppressor:{desc:raw.kinds.suppressor.desc.replace('Дальняя поддержка Цеха.','Дальняя поддержка Мартена.')},
    observer:{desc:raw.kinds.observer.desc.replace('не захватывает станции','не занимает точки контроля')},
    shield:{desc:raw.kinds.shield.desc.replace('не захватывает ретрансляторы','не занимает точки контроля')},
    relay:{name:'Точка контроля',desc:'Оставьте рядом боевых дронов. Главная точка даёт 2 очка/с, боковая — 1, вторая боковая — 0,5. Соперник блокирует начисление.'},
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
      text: 'Когда люди покинули соляные дороги, колонны продолжили движение. За сотни рейсов их общий навигатор научился выбирать собственные цели. Теперь каждая машина Вельтов мыслит сама. Курьер ставит посадочный маяк, и на площадку опускается готовый модуль. Если жила иссякла, Буфер складывает опоры и едет дальше.'
    }),
    prism: Object.freeze({
      title: factionNames.prism,
      line: 'Передают энергию и подкрепления через кристаллы.',
      text: 'Первым признаком жизни Ириса стала цепочка огней в глубине соляной жилы. Существа внутри кристаллов обмениваются импульсами и собирают тела из осколков. Связанные постройки помогают восстановить щиты. Там, где держится связь, Щель может принять нового бойца прямо у линии фронта.'
    }),
    bastion: Object.freeze({
      title: factionNames.bastion,
      line: 'Выращивают живую базу и питают её слизью.',
      text: 'Глубоко под плато Матка укрыла первый выводок в трещинах корки. Муравьи выносят личинок наружу, и каждая вырастает в отдельный орган колонии. Корневище тянется за добычей, Плеватель охраняет проход, а на слизи заживают раны. Даже разрушенный орган способен навредить обидчику.'
    }),
  }),
  maps: Object.freeze({
    ring: 'Центральный ретранслятор связан со старыми затворами: первый захват открывает короткие проходы всем.',
    delta: 'В центре янтарная соль ближе к поверхности и добывается быстрее, но гряды скрывают тех, кто подходит к жилам.',
    quarry: 'Оба спуска в Нижний карьер открыты. Дно даёт жилу с большим запасом, но добыча идёт в обычном темпе. На верхнем поясе есть бедные расширения и обход. Команды 1×1 или 2×2.',
    reservoir: 'Промысел осушили, а трубы остались. Срезайте через центральную станцию или идите по мостам в обход. Можно играть каждый за себя или командами.',
    dams: 'Две ровные насыпи идут по обе стороны от непроходимого центра. Перебросить отряд с одной на другую можно через тыл. Команды 1×1 или 2×2. На удержании обе точки дают по 2 очка в секунду.',
  }),
});


// Keep the eight-seat room and this smaller map limit separate.
export function routeSeatLimit(id){
  return id==='quarry'||id==='dams'||id==='reservoir'?4:0;
}
export function routeRosterHint(id,mode,count,host){
  const max=routeSeatLimit(id);
  if(!max)return '';
  if(count>max){
    const n=count-max,places=n+' '+(n===1?'место':n<5?'места':'мест');
    return host?'Освободите '+places+' или выберите другую карту.':
      'Попросите ведущего освободить '+places+' или выбрать другую карту.';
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
export function routeStartProblem(id,mode,objective,seats){
  if(!routeSeatLimit(id))return '';
  if(id==='reservoir'&&mode!=='teams')return seats.length>=2&&seats.length<=4?'':'«Резервуар»: нужно от 2 до 4 игроков.';
  const name=id==='reservoir'?'Резервуар':id==='quarry'?'Нижний карьер':'Две дамбы';
  if(mode!=='teams'||(seats.length!==2&&seats.length!==4))return '«'+name+'»: нужны команды 1×1 или 2×2.';
  const a=seats.filter(p=>p.team===1).length,b=seats.filter(p=>p.team===2).length;
  if(a!==b||a+b!==seats.length)return '«'+name+'»: распределите игроков поровну по командам.';
  return '';
}
