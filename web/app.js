import {lite as liteEdition,setEdition as chooseEdition} from './edition.js';
// The menu owns phase changes. In-match state and drawing only exist while playing.
import * as net from './net.js';
import {invitePath,localServerAddress} from './lan-menu.js';
import {crest,hullPortrait} from './faction-visual.js';
import {legacyPlayerColor, playerColor, colorPickerHTML} from './player-color.js';
import {TITLE,VERSION,objectiveNames,displayCatalog,WORLD_LORE,routeRosterHint,routeSeatLimit,routeStartProblem,routeMapLabel} from './lore.js';

const $ = id => document.getElementById(id);
const app = $('app'), guide = $('guide'), status = $('status'), toast = $('notice');
const color = legacyPlayerColor; // archived frames resolve their own roster, not the current lobby
const h = value => String(value ?? '').replace(/[&<>"']/g, c => ({
  '&':'&amp;', '<':'&lt;', '>':'&gt;', '"':'&quot;', "'":'&#39;'
})[c]);
const iconPaths = {
  arrow: 'M4 12h16m-7-7 7 7-7 7',
  user: 'M19 21v-2a7 5 0 0 0-14 0v2M12 3a4 4 0 1 1 0 8 4 4 0 1 1 0-8',
  users:'M17 21v-2a7 5 0 0 0-14 0v2M10 3a4 4 0 1 1 0 8 4 4 0 1 1 0-8m7 1a4 4 0 0 1 0 7m2 4a5 5 0 0 1 3 4v2',
  bot:'M12 7V3m-2 0h4M5 7h14l2 2v9l-2 2H5l-2-2V9zM8 12v3m8-3v3',
  clock:'M12 2a10 10 0 1 1 0 20 10 10 0 1 1 0-20m0 5v5l3 2',
  book:'M12 6v15M3 4q6-1 9 2 3-3 9-2v14q-6-1-9 2-3-3-9-2z',
  network:'M9 3h6v5H9zM3 16h6v5H3zM15 16h6v5h-6zM12 8v4M6 16v-4h12v4',
  copy:'M9 9h11v12H9zM5 15H3V3h11v2',
  check:'m4 12 5 5L20 6',
  exit:'M10 3H4v18h6m-2-9h13m-5-5 5 5-5 5',
  plus:'M4 12h16M12 4v16', close:'M5 5l14 14m0-14L5 19',
  ore:'M4 8l5-5h6l5 5-8 13zM4 8h16m-8 13L9 8l3-5 3 5-3 13',
  forge:'M3 6l9-4 9 4-9 5zM3 11l9 5 9-5M3 16l9 5 9-5',
  drift:'M3 8l6 4-6 4m7-11 9 7-9 7',
  prism:'M12 2l10 18H2zM12 2v11M2 20l10-7 10 7',
  relay:'m12 7 3 5-3 5-3-5zM6 6a9 9 0 0 0 0 12M18 6a9 9 0 0 1 0 12',
  map:'M3 6l6-3 6 3 6-3v15l-6 3-6-3-6 3zM9 3v15m6-12v15',
  crown:'M3 7l5 4 4-7 4 7 5-4-2 11H5zM6 21h12',
  swap:'M3 7h17m-4-4 4 4-4 4M21 17H4m4-4-4 4 4 4',
  play:'M6 4v16l13-8z'
};
const icon = (id, w = 18) => `<svg aria-hidden="true" width="${w}" height="${w}" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.85" stroke-linecap="round" stroke-linejoin="round"><path d="${iconPaths[id] || iconPaths.user}"/></svg>`;
const brand = `<img class="brand-mark" alt="" src="/assets/mark.svg" width="29" height="29"><img class="brand-name" src="/assets/wordmark.svg" alt="${TITLE}" width="132">`;
const helpBtn = `<button type="button" class="shell-btn quiet how" data-guide>${icon('book')} Как играть</button>`;
const archiveBtn = `<button type="button" class="shell-btn quiet how lore-trigger" data-lore>${icon('map',17)} Архив плато</button>`;
const encyclopediaBtn = inRoom => `<a class="shell-btn quiet how encyclopedia-trigger" ${inRoom?'href="/encyclopedia?from=lobby" target="_blank" rel="noopener" aria-label="Энциклопедия (откроется в новой вкладке)"':'href="/encyclopedia"'}>${icon('book',17)} Энциклопедия</a>`;
const modeName = id => id === 'teams' ? 'Команды' : 'Каждый за себя';
const get = (list,id) => list.find(x => x.id === id) || {name:'—',desc:''};
const current = () => get(snap.players,snap.you);
const isHost = () => snap && snap.you === snap.host;
let snap = null, rules = null, gameUI, mountGame, forgetSeatGroups, unwatch, noteTimer, joining = false;
const validRoomCode = text => typeof text==='string' && /^[A-HJ-NP-Z2-9]{6}$/.test(text);
let inviteCode = (new URL(location.href).searchParams.get('room') || '').trim().toUpperCase();
if (!validRoomCode(inviteCode)) inviteCode = '';
let scanner=null,homeGeneration=0,homeName='';
let swapPick = null;
let swapRoster = '';
let arenaClock=0;
let replayContext=null,replayUI=null;
let linkWarning=null, matchFreshness=null;
const matchStaleMessage='Данные матча не поступают. Ждём восстановления связи.';
const replayAllowed=s=>!!s&&(s.phase==='over'||s.phase==='lobby'&&!s.disposition);
const arenaMap={id:'arena',name:'Арена Стычки',desc:'25 × 25 клеток. Два человека, одинаковый стартовый отряд. Без бонусов рас, строительства и добычи.'};
const arenaRoom=()=>snap?.config?.objective==='skirmish';
const teamArenaRoom=()=>arenaRoom()&&snap.config.map==='arena-teams';
const teamArenaMap={id:'arena-teams',name:'Арена 2×2',desc:'33 × 33 клетки. Две команды по два звена, отдельные линии. Без бонусов рас, строительства и добычи.'};
const objectiveOptions=['control','elimination'].map(id=>({id,name:objectiveNames[id]}));


function notice(text) {
  clearTimeout(noteTimer);
  toast.textContent = text;
  toast.hidden = !text;
  if (text) noteTimer = setTimeout(() => {toast.hidden = true}, 4200);
}
function report(err) {
  const text = err?.message || 'Не удалось выполнить действие.';
  if ($('home-error')) $('home-error').textContent = text;
  else notice(text);
}
function paintConnectionStatus() {
  const text = linkWarning ?? (matchFreshness?.stale ? matchStaleMessage : '');
  const hidden = linkWarning === null && !matchFreshness?.stale;
  if (status.textContent !== text) status.textContent = text;
  if (status.hidden !== hidden) status.hidden = hidden;
}
function resetMatchFreshness() {
  if (!matchFreshness) return;
  clearTimeout(matchFreshness.timer);
  matchFreshness = null;
  paintConnectionStatus();
}
function armMatchFreshness(freshness) {
  clearTimeout(freshness.timer);
  freshness.timer = null;
  freshness.stale = false;
  if (!document.hidden) freshness.timer = setTimeout(() => {
    if (matchFreshness !== freshness || document.hidden) return;
    freshness.timer = null;
    freshness.stale = true;
    paintConnectionStatus();
  }, 4000);
  paintConnectionStatus();
}
function observeMatchFreshness(fromStream) {
  const game = snap?.game, objective = snap?.config?.objective;
  if (!gameUI || app.dataset.phase !== 'game' || !game || game.over || snap.disposition || snap.pause?.paused ||
      snap.skirmish || (objective !== 'control' && objective !== 'elimination') ||
      game.scores?.some(s => s.id === snap.you && s.out)) {
    resetMatchFreshness();
    return;
  }
  const key = JSON.stringify([snap.code, snap.you, snap.round, snap.viewRev ?? 0]);
  const tick = Number.isSafeInteger(game.tick) ? game.tick : -1;
  if (matchFreshness?.key !== key) {
    matchFreshness = {key, tick, timer:null, stale:false};
    armMatchFreshness(matchFreshness);
  } else if (fromStream && tick > matchFreshness.tick) {
    // A validated newer match tick, not an open transport or a same-tick frame.
    matchFreshness.tick = tick;
    armMatchFreshness(matchFreshness);
  }
}
document.addEventListener('visibilitychange', () => {
  if (matchFreshness) armMatchFreshness(matchFreshness);
});
function onStatus(connected, message, kind) {
  gameUI?.setLink?.(connected);
  if (kind === 'expired') {
    home();
    report(new Error(message));
    return;
  }
  linkWarning = connected ? null : message;
  paintConnectionStatus();
}
function setPhase(phase) {
  if (app.dataset.phase === phase) return;
  if(['home','waiting','over','replay','skirmish-pick'].includes(phase))cancelLocalMetricsDefault();
  if(phase!=='home'){scanner?.abort();scanner=null;homeGeneration++;}
  resetMatchFreshness();
  if (guide.open) guide.close();
  clearInterval(arenaClock);
  swapPick = null;
  swapRoster = '';
  if (gameUI) { gameUI.destroy(); gameUI = null; }
  app.dataset.phase = phase;
  app.replaceChildren();
  document.documentElement.scrollTop = 0;
  document.title = phase === 'home' ? TITLE + ' · Локальная стратегия' :
    TITLE + ' · ' + (phase === 'game' ? 'Матч' : phase === 'over' ? 'Итоги' : phase==='replay' ? 'Повтор' : 'Лобби');
  notice('');
}
// The approved cinematic composition is a static local asset and never loads
// Atlas posters or an animation loop while a match is running.
function graphicsChoice(){
  return `<label class="local-graphics-choice"><span>Графика этого ПК</span><select id="local-graphics-edition" aria-label="Режим графики этого компьютера"><option value="full"${!liteEdition?' selected':''}>Full</option><option value="lite"${liteEdition?' selected':''}>Lite</option></select></label>`;
}
function bindGraphicsChoice(){
  const control=$('local-graphics-edition');if(!control)return;
  control.onchange=()=>chooseEdition(control.value);
}
function home(){
  dropReplay(); unwatch?.();unwatch=null;
  snap=null;joining=false;setPhase('home');onStatus(true,'');
  try{homeName=sessionStorage.getItem('contour-name')||'';}catch{}
  renderHome(inviteCode||new URL(location.href).searchParams.get('play')==='1'?'servers':'menu');
}
const launcherButton=(id,label,glyph,primary=false)=>`<button class="menu-button${primary?' primary':''}" id="${id}" type="button"><span>${label}</span>${icon(glyph,20)}</button>`;
function renderHome(screen='menu'){
  scanner?.abort();scanner=null;homeGeneration++;
  const oldName=$('callsign');if(oldName)homeName=oldName.value;
  app.innerHTML=`<div class="shell-scene salt-vortex" aria-hidden="true"></div>
    <div class="home salt-home${screen==='servers'?' server-home':''}">
      <header class="salt-header"><span class="shell-online">LAN-стратегия</span><div class="salt-utilities">${archiveBtn}${helpBtn}</div></header>
      <section class="launcher salt-launcher" aria-label="${screen==='servers'?'Локальные комнаты':'Главное меню'}">
        ${screen==='menu'?`<h1 class="salt-wordmark">${TITLE}</h1>
        <nav class="salt-menu" aria-label="Главное меню">
          ${launcherButton('play','Играть','arrow',true)}
          ${launcherButton('training','Тренировка','bot')}
          <a class="menu-button" href="/encyclopedia"><span>Энциклопедия</span>${icon('book',20)}</a>
        </nav><div id="home-recovery"></div><p id="home-error" class="shell-error" role="alert"></p>
        <div class="home-races"><span>Четыре расы</span><button type="button" data-lore>Особенности рас ${icon('arrow',13)}</button></div>`:
        `<div class="server-heading"><button id="back-menu" class="shell-btn quiet" type="button" aria-label="Назад в меню">← Меню</button><span>2–8 игроков</span></div>
        <h1 class="lan-title">Локальная сеть</h1>
        <form id="enter-form" autocomplete="off">
         <label for="callsign" class="shell-label">Ваше имя</label>
         <div class="shell-input has-icon">${icon('user',19)}<input id="callsign" type="text" maxlength="22" placeholder="Например, Сокол" autocomplete="off" spellcheck="false" autocapitalize="off" required></div>
         <button type="button" id="create" class="menu-button primary"><span>Создать комнату</span>${icon('plus',18)}</button>
         ${inviteCode?launcherButton('join-invite','Войти по приглашению','arrow'):''}
         <div id="home-recovery"></div>
         <p id="home-error" class="shell-error" role="alert"></p>
        </form>
        <div class="server-list-heading"><h2>Открытые комнаты</h2><button id="refresh-lan" type="button" class="shell-btn tiny">Обновить</button></div>
        <p id="lan-status" role="status" aria-live="polite">Ищем в локальной сети…</p>
        <div id="lan-rooms" class="lan-rooms" aria-label="Список открытых комнат"></div>
        <details class="lan-address"><summary>Войти по адресу ведущего</summary><form id="address-form" autocomplete="off"><label for="server-address">Адрес из окна игры</label><div class="lan-address-row"><input id="server-address" placeholder="192.168.1.20:3000" aria-label="Адрес сервера"><button class="shell-btn tiny" type="submit">Открыть</button></div></form></details>`}
      </section>
      <footer class="home-bottom"><span>Соль одна на всех</span>${graphicsChoice()}<span class="deco-label">LAN <i></i> ${VERSION}</span></footer>
    </div>`;
  bindGraphicsChoice();
  if(screen==='menu'){
    $('play').onclick=()=>renderHome('servers');
    $('training').onclick=()=>join('training');
  }else{
    const name=$('callsign');name.value=homeName;name.addEventListener('input',()=>{$('home-error').textContent='';homeName=name.value;});
    $('back-menu').onclick=()=>renderHome('menu');
    $('create').onclick=()=>join('create');
    if($('join-invite'))$('join-invite').onclick=()=>join('join',inviteCode);
    $('enter-form').addEventListener('submit',e=>{e.preventDefault();if(inviteCode)join('join',inviteCode);else ($('lan-rooms').querySelector('button')||$('create')).focus()});
    $('refresh-lan').onclick=refreshLAN;
    $('address-form').addEventListener('submit',e=>{
      e.preventDefault();const address=localServerAddress($('server-address').value);
      if(!address){report(new Error('Введите локальный IPv4-адрес ведущего и, при необходимости, порт.'));$('server-address').focus();return;}
      location.assign(address+'/?play=1');
    });
    void refreshLAN();
    name.focus({preventScroll:true});
  }
  paintRecovery();
}
async function refreshLAN(){
  if(!$('lan-rooms')||joining)return;
  scanner?.abort();const controller=new AbortController();scanner=controller;const generation=homeGeneration;
  const list=$('lan-rooms'),info=$('lan-status'),refresh=$('refresh-lan');refresh.disabled=true;info.textContent='Ищем в локальной сети…';
  try{
    const data=await net.listRooms(controller.signal);
    if(scanner!==controller||generation!==homeGeneration||!list.isConnected)return;
    list.replaceChildren();
    if(data.rooms.length){
      const byServer=new Map(),numberByServer=new Map();
      for(const room of data.rooms){const k=room.local?'local':room.address;byServer.set(k,(byServer.get(k)||0)+1);}
      for(const room of data.rooms){
        const row=document.createElement('button');row.type='button';row.className='lan-room';
        const map=get(rules.maps,room.map),server=room.local?'local':room.address,source=room.local?'Этот сервер':room.address.replace('http://','');
        const number=(numberByServer.get(server)||0)+1;numberByServer.set(server,number);
        const roomLabel=byServer.get(server)>1?source+' · Комната '+number:source;
        row.innerHTML=`<span class="lan-room-main"><b>${h(map.name)}</b><small>${h(objectiveNames[room.objective])} · ${h(modeName(room.mode))}</small><small>${h(roomLabel)}</small></span><strong>${room.players}/8</strong>${icon('arrow',17)}`;
        row.onclick=()=>{if(joining)return;if(room.local)join('join',room.code);else location.assign(room.address + invitePath(room.code));};
        list.append(row);
      }
      info.textContent=data.searchAvailable?'Комнаты этого сервера и обнаруженные в сети.':'Комнаты этого сервера. Автопоиск в сети недоступен.';
    }else info.textContent=data.searchAvailable?'Открытых комнат не найдено. Создайте свою или введите адрес ведущего.':'На этом сервере пока нет комнат. Автопоиск недоступен; можно ввести адрес ведущего.';
  }catch(e){
    if(scanner!==controller||generation!==homeGeneration||!list.isConnected)return;
    list.replaceChildren();info.textContent=e?.message||'Не удалось получить список. Откройте адрес ведущего или обновите список.';
  }finally{if(scanner===controller&&generation===homeGeneration){scanner=null;refresh.disabled=false;}}
}
function paintRecovery(){
  const slot=$('home-recovery');
  if(!slot)return;
  if(!net.canRecover?.(inviteCode)){slot.replaceChildren();return;}
  if($('recover-match'))return;
  slot.innerHTML=`<button type="button" class="menu-button recovery" id="recover-match"><span>Вернуться в матч</span>${icon('arrow',18)}</button>`;
  $('recover-match').onclick=recoverMatch;
}
const homeButtons=()=>['play','create','join-invite','training','recover-match','refresh-lan','back-menu'].map($).filter(Boolean).concat(Array.from(app.querySelectorAll('.lan-room')));
async function recoverMatch(){
  if(joining||snap)return;
  const button=$('recover-match');if(!button)return;
  joining=true;scanner?.abort();scanner=null;$('home-error').textContent='';
  const buttons=homeButtons();for(const b of buttons)b.disabled=true;
  button.querySelector('span').textContent='Возвращаемся…';button.setAttribute('aria-busy','true');
  try{
    const restored=await net.recover(inviteCode);
    if(!restored){paintRecovery();report(new Error('Не удалось восстановить участие в матче. Выберите открытую комнату или создайте новую.'));if(!$('recover-match'))($('play')||$('callsign'))?.focus({preventScroll:true});return;}
    inviteCode='';try{history.replaceState(null,'',location.pathname)}catch{}
    connect(restored);
  }catch(e){paintRecovery();report(e)}
  finally{button.querySelector('span').textContent='Вернуться в матч';button.removeAttribute('aria-busy');for(const b of buttons)b.disabled=false;joining=false;}
}
async function join(which,code=''){
  if(joining||snap)return;
  const name=($('callsign')?.value||homeName).trim()||(which==='training'?'Пилот':'');
  if(!name){$('callsign')?.focus();report(new Error('Введите имя игрока.'));return;}
  if(which==='join'&&!validRoomCode(code)){report(new Error('Приглашение недействительно. Обновите список.'));return;}
  joining=true;scanner?.abort();scanner=null;$('home-error').textContent='';
  const buttons=homeButtons();for(const b of buttons)b.disabled=true;
  try{
    const first=await net.enter({name,code});forgetSeatGroups(first);
    try{sessionStorage.setItem('contour-name',name);history.replaceState(null,'',location.pathname)}catch{}
    inviteCode='';connect(first);
    if(which==='training'){await net.send({op:'bot',kind:'add'});await net.send({op:'start'});}
  }catch(e){report(e);}
  finally{for(const b of buttons)b.disabled=false;joining=false;}
}
function connect(first) {
  unwatch?.();
  render(first);
  unwatch = net.watch(next => render(next, true), onStatus);
}
async function leave() {
  cancelLocalMetricsDefault();
  await net.leave();
  home();
}
async function disposition(choice) {
  const prev = snap;
  await net.disposition(choice);
  if (choice==='leave' && snap?.round === prev?.round && snap?.you === prev?.you && snap?.code === prev?.code) home();
}
function dropReplay() {
  if(!replayContext)return;
  replayContext=null;replayUI?.destroy();replayUI=null;
  try {sessionStorage.removeItem('contour-replay-position-v1');} catch {}
}
async function openReplay(round=0,frame=0,ms) {
  if(!replayAllowed(snap)||replayContext)return;
  const from=snap,identity={code:snap.code,you:snap.you};
  replayContext=identity;
  setPhase('replay');
  app.innerHTML='<div class="shell-loading">Открываем повторы…</div>';
  const exit=()=>{
    if(replayContext!==identity)return;
    dropReplay();
    const now=snap;snap=null;
    if(now)render(now);else home();
    ($('replay-open')??$('replay-lobby'))?.focus({preventScroll:true});
  };
  try{
    const {mountReplay}=await import('./replay.js');
    if(replayContext!==identity)return;
    replayUI=mountReplay(app,{rules,snap:from,color,round,frame,ms,onExit:exit});
  }catch(e){
    if(replayContext!==identity)return;
    exit();report(e);
  }
}
async function restoreReplay(s) {
  if(!replayAllowed(s)) {
    try {sessionStorage.removeItem('contour-replay-position-v1');} catch {}
    return;
  }
  try {
    if(!sessionStorage.getItem('contour-replay-position-v1'))return;
    const {readReplayPosition}=await import('./replay.js');
    const saved=readReplayPosition(s);
    if(saved&&replayAllowed(snap)&&snap.code===s.code&&snap.you===s.you)void openReplay(saved.round,saved.frame,saved.ms);
  }catch {}
}
function render(next, fromStream = false) {
  const prev = snap;
  if(replayContext) {
    if(replayAllowed(next)&&next.code===replayContext.code&&next.you===replayContext.you){snap=next;return;}
    dropReplay();
  }
  // The server deliberately drops obsolete frames. A sleeping tab can jump
  // directly from one live round to another without visiting the score screen.
  if (next.phase === 'game' && prev?.phase === 'game' &&
      (prev.round !== next.round || prev.code !== next.code || prev.you !== next.you ||
       prev.viewRev !== next.viewRev || prev.disposition !== next.disposition)) {
    setPhase('loading');
  }
  snap = next;
  setPhase(next.disposition==='waiting'&&next.phase==='lobby'?'waiting':next.phase);
  if (next.phase === 'game') {
    if (gameUI) gameUI.update(snap);
    else if (!app.firstChild) openGame();
    observeMatchFreshness(fromStream);
    return;
  }
  if (prev?.phase === next.phase && JSON.stringify(prev) === JSON.stringify(next)) return;
  if (next.phase === 'lobby') {
    if (next.disposition==='waiting'){renderWaiting();return;}
    renderLobby();
  }
  if (next.phase === 'skirmish-pick') renderSkirmishPick();
  if (next.phase === 'over') { if(next.skirmish) renderSkirmishResults(); else renderResults(); }
  if (prev && prev.host !== next.host && isHost()) notice('Теперь вы ведущий комнаты.');
  else if (prev?.phase==='lobby' && !prev.disposition && next.phase==='lobby' && !isHost()) {
    const old = get(prev.players,prev.you), me = current();
    if (prev.config.mode==='teams' && next.config.mode==='teams' && old.team !== me.team) {
      notice('Вы в команде ' + me.team + '.');
    } else if (old.ready && !me.ready && prev.host !== prev.you) {
      notice('Настройки матча изменились. Подтвердите готовность снова.');
    }
  }
}
function openGame() {
  try {
    app.replaceChildren();
    const battle=snap.skirmish, round=snap.round;
    const send=battle?(cmd=>net.send({...cmd,fight:battle.fight,skirmishRev:battle.phaseRev},round)):net.send;
    gameUI = mountGame(app, {rules,snap,send,leave,notice,disposition,color});
  } catch (e) {
    console.error('Ошибка открытия поля:',e);
    app.innerHTML = '<div class="shell-loading">Не удалось открыть поле. Ваше место в матче сохранено.<button id="retry-game" class="shell-btn">Обновить страницу</button></div>';
    $('retry-game').onclick = () => location.reload();
  }
}
async function run(button, action) {
  if (button.disabled) return;
  button.disabled = true;
  try { await action(); }
  catch(e) { report(e); }
  finally { if (button.isConnected) button.disabled = false; }
}
const opt = (list,value) => list.map(o => `<option value="${h(o.id)}"${String(o.id) === String(value) ? ' selected' : ''}>${h(o.name)}</option>`).join('');
function field(id,title,options,value,disabled=false) {
  return `<label class="shell-field"><span class="shell-label">${h(title)}</span><select id="${id}"${disabled?' disabled':''}>${opt(options,value)}</select></label>`;
}
const rollFaction={id:'random',name:'Случайная',desc:'В начале матча вам выпадет одна из четырёх рас с равной вероятностью. Соперники узнают её при разведке.'};
function rowPlayer(p,host,teams) {
  const mine = p.id === snap.you;
  const canSwap = host && teams && snap.players.some(other=>other.team!==p.team);
  const isPicked = p.id === swapPick?.id;
  const readyState = p.connected && p.ready && !p.bot && p.id!==snap.host ?
    `<span class="ready-tag" title="Готов к матчу" aria-label="Готов к матчу">${icon('check',15)}</span>` : '';
  const side = teams ? `<span class="side-num" data-side="${p.team}">${p.team}</span>` : '';
  const swapAction = isPicked ? 'Отменить обмен' :
    swapPick && p.team!==swapPick.team ? 'Обменять с игроком ' + swapPick.name : 'Выбрать для обмена';
  const swapButton = canSwap ? `<button type="button" class="swap-seat" id="swap-${p.id}" data-swap="${p.id}"
    title="${h(swapAction)}" aria-label="${h(swapAction)}: ${h(p.name)}, команда ${p.team}"
    aria-pressed="${isPicked}">${side}${icon('swap',13)}</button>` : side;
  return `<li data-player="${p.id}" style="--player:${playerColor(p)}" class="roster-line${mine?' me':''}">
    <span class="badge-player" title="${h(p.bot?'Бот':'Игрок')}">${mine&&p.faction!=='random'?crest(p.faction,19)||icon('user',19):icon('user',19)}${p.bot?`<small class="badge-bot" aria-label="Бот">${icon('bot',11)}</small>`:''}</span>
    <span class="roster-name" title="${h(p.name)}"><strong>${h(p.name)}</strong>${mine?' <small>вы</small>':''}
    ${p.id === snap.host?`<span class="is-host" title="Ведущий" aria-label="Ведущий">${icon('crown',16)}</span>`:readyState}</span>
    <span class="roster-faction">${mine?h(p.faction==='random'?rollFaction.name:get(rules.factions,p.faction).name):'Скрыто'}</span>
    ${swapButton}
    ${!p.connected?'<span class="drop-tag">Нет связи</span>':p.bot&&host?`<button type="button" data-remove="${p.id}" class="icon-btn" title="Убрать бота" aria-label="Убрать: ${h(p.name)}">${icon('close',16)}</button>`:'<span class="slot-end"></span>'}
  </li>`;
}
function inviteBases() {
  const local = ['127.0.0.1','localhost','[::1]'].includes(location.hostname);
  return local ? (rules.urls || []) : [location.origin];
}
async function copyText(text) {
  if (navigator.clipboard?.writeText) {
    try { await navigator.clipboard.writeText(text); return true; } catch {}
  }
  const input = document.createElement('textarea');
  input.className = 'copy-utility'; input.value = text;
  document.body.append(input); input.focus({preventScroll:true}); input.select();
  let result = false;
  try { result = document.execCommand('copy'); } catch {}
  input.remove();
  return result;
}
function blocked() {
  const c=snap.config;
  if(arenaRoom()){
    if(teamArenaRoom()){
      if(snap.players.some(p=>!p.connected))return 'Один из игроков потерял связь. Дождитесь его возвращения.';
      if(snap.players.length<4)return `Ожидается игрок · ${snap.players.length} из 4 мест`;
      if(snap.players.length!==4||[1,2].some(t=>snap.players.filter(p=>p.team===t).length!==2))return 'Для Стычки 2×2 нужны две команды по два игрока.';
    }else if(snap.players.length!==2||snap.players.some(p=>p.bot))return 'Для Стычки нужны ровно два игрока, без ботов.';
    if(snap.players.some(p=>!p.connected))return 'Один из игроков потерял связь. Дождитесь его возвращения.';
    if(!isHost())return 'Матч запустит ведущий. Бонусы рас на арене не действуют.';
    return '';
  }
  const mapRule=get(rules.maps,c.map);
  const routeProblem=routeRosterHint(c.map,c.mode,snap.players.length,isHost(),mapRule)||
    routeStartProblem(c.map,c.mode,c.objective,snap.players,mapRule);
  if(routeProblem)return routeProblem;
  if (!isHost()) return current().ready ? 'Ведущий видит, что вы готовы.' : 'Нажмите «Я готов». Матч запускает ведущий.';
  if (snap.players.length < 2) return 'Пригласите второго игрока или добавьте бота.';
  if (snap.players.some(p => !p.connected)) return 'Один из игроков потерял связь. Дождитесь его возвращения.';
  if (snap.config.mode === 'teams' && snap.players.filter(p => p.team===1).length * 2 !== snap.players.length)
    return snap.players.length%2 ? 'Для равных команд добавьте игрока или бота.' : 'Соберите две равные команды.';
  return '';
}
function readiness() {
  const humans = snap.players.filter(p => !p.bot);
  const ready = humans.filter(p=>p.ready).length;
  if (humans.length === 1) return 'Боты готовы. Можно начинать.';
  return ready === humans.length ? 'Все готовы. Можно начинать.' : `Готовы: ${ready} из ${humans.length}. Начать можно в любой момент.`;
}
function matchHint() {
  if(arenaRoom())return 'До трёх боёв по 50 секунд. В паузе 20 секунд на одну личную замену. Бой без разгрома к концу времени считается ничьей.';
  if(snap.config.map==='reservoir')return 'К соседям можно пройти по мостам, к дальней базе быстрее через центр.'+(snap.game?.baseSites?.length?' Рамки на мини-карте отмечают места для баз.':'');
  if(snap.config.map==='dams')return snap.config.objective==='elimination'?'У дамб два фронта. Меняйте фронт через тыл; рамки на мини-карте отмечают места для баз.':'Северная и Южная точки равноценны. Рамки на мини-карте отмечают места для баз.';
  if(snap.config.map==='quarry')return snap.config.objective==='elimination'?
    'Оба спуска открыты. На мини-карте рамками отмечены места для баз; рядом с каждым есть жилы.':
    'Главная точка контроля на верхней дороге, большая жила на дне. Рамки на мини-карте показывают места для баз.';
  if (snap.config.objective==='elimination')return 'Счёта и таймера нет. Побеждает последний игрок или команда со зданиями. Через минуту без штаба здания видны врагам.';
  if (snap.players.length===2)
    return 'В дуэли штабы стоят на противоположных краях. Разведчик может занять точку контроля или проверить базу соперника.';
  if (snap.config.mode==='teams')
    return 'У союзников общий обзор и счёт. Нажмите P и щёлкните по радару, чтобы позвать своих к точке.';
  return 'У каждого свой обзор. Захватите точку контроля боевым юнитом и оставьте его рядом, чтобы получать очки.';
}
let chosenBase;
let controlMinutes=15;
function renderWaiting() {
  if (app.querySelector('.waiting-sheet')) return;
  app.innerHTML = `<div class="lobby-back" aria-hidden="true"></div><div class="room-view">
    <header class="shell-bar"><div class="shell-brand">${brand}</div><span class="round-info">Лобби</span></header>
    <section class="shell-panel waiting-sheet" aria-labelledby="waiting-title"><h1 id="waiting-title">Матч продолжается</h1>
    <p>Вы вышли из боя. Можно вернуться к наблюдению, дождаться итогов здесь или выйти из комнаты.</p>
    <div><button id="watch-match" type="button" class="shell-btn primary">Смотреть матч ${icon('arrow')}</button>
    <button id="leave-waiting" type="button" class="shell-btn quiet">${icon('exit')}Выйти</button></div></section>
  </div>`;
  $('watch-match').onclick=e=>run(e.currentTarget,()=>disposition('watch'));
  $('leave-waiting').onclick=e=>run(e.currentTarget,()=>disposition('leave'));
}
import {setupMetrics,cancelLocalMetricsDefault} from './metrics.js';
function renderLobby() {
  const host = isHost(), me = current(), teamMode = snap.config.mode === 'teams', cfg = snap.config;
  const arena=arenaRoom(), teamArena=teamArenaRoom(), map = arena?(teamArena?teamArenaMap:arenaMap):get(rules.maps,cfg.map), fac = me.faction==='random'?rollFaction:get(rules.factions,me.faction), wait = blocked();
  const elimination=cfg.objective==='elimination';
  const routeCap=arena?0:routeSeatLimit(cfg.map,map), botCap=routeCap||8;
  if ([10,15,20].includes(cfg.minutes))controlMinutes=cfg.minutes;
  const seats = JSON.stringify(snap.players.map(p=>[p.id,p.name,p.team,p.connected]));
  if (!host || !teamMode || swapRoster !== seats) swapPick = null;
  swapRoster = seats;
  const bases = inviteBases(), focus = app.contains(document.activeElement) ? document.activeElement.id : '';
  if (!bases.includes(chosenBase)) chosenBase = bases[0];
  const addr = bases.length > 1 ? `<select id="invite-base" aria-label="Адрес сервера">${opt(bases.map(b => ({id:b,name:b})),chosenBase)}</select>` : `<span id="invite-base">${h(chosenBase)}</span>`;
  app.innerHTML = `<div class="lobby-back" aria-hidden="true"></div><div class="room-view">
    <header class="shell-bar"><div class="shell-brand">${brand}</div><div class="bar-btns">${encyclopediaBtn(true)}${archiveBtn}${helpBtn}
      <button id="replay-lobby" type="button" class="shell-btn quiet">Повторы матчей</button>
      <button id="leave" type="button" class="shell-btn quiet">${icon('exit')}Выйти</button></div>
    </header>
    <div class="room-head"><h1>Комната <span class="room-open-state">Открыта</span></h1>
    <div class="invite">${bases.length ? `${addr}<button id="invite" type="button" class="shell-btn tiny">${icon('copy',15)}Ссылка для друзей</button>` : '<span>Не найден сетевой адрес для приглашения. Проверьте подключение к локальной сети.</span>'}</div></div>
    <section class="local-perf-panel" aria-label="Локальные замеры производительности">
      <div id="sw-local-perf-notice">
        <strong>Локальный отчёт JSON</strong>
        <span id="sw-local-perf-status" aria-live="polite"></span>
        <p>Показатели производительности сохраняются в этом браузере, без имени, IP и кода комнаты. Этот подробный отчёт не передаётся по сети; скачать его можно вручную. Сохраняются до 80 последних интервалов каждого из шести матчей: в JSON отмечены потерянные окна и неполное покрытие.</p>
      </div>
      <button type="button" class="shell-btn tiny" id="sw-local-perf" aria-describedby="sw-local-perf-notice"></button>
    </section>
    <div class="room-layout">
      <section class="shell-panel roster">
        <div class="panel-top"><h2>Игроки <em>${snap.players.length} / ${teamArena?4:arena?2:8}</em></h2>
          ${host&&!arena?`<button type="button" id="add-bot" class="shell-btn tiny" ${snap.players.length>=botCap?'disabled':''}${routeCap?' aria-describedby="lobby-map-cap"':''}>${icon('plus',16)}Добавить бота</button>`:host&&teamArena&&snap.players.length<4?`<button type="button" id="fill-arena-bots" class="shell-btn tiny" ${snap.players.some(p=>!p.connected)?'disabled':''}>${icon('plus',16)}Заполнить ботами</button>`:''}
        </div>
        ${routeCap?`<p id="lobby-map-cap" class="panel-desc room-map-cap">${routeMapLabel(cfg.map,map)}</p>`:''}
        <ul class="roster-list">${snap.players.map(p=>rowPlayer(p,host,teamMode)).join('')}</ul>
        ${teamMode && host && snap.players.some(p=>p.team!==me.team) ? `<p class="swap-info" aria-live="polite">${swapPick ?
          `${h(swapPick.name)}: выберите игрока из другой команды. <button type="button" id="cancel-swap">Отменить</button>` :
          'Для обмена местами нажмите номера двух разных команд.'}</p>` : ''}
        ${arena?`<p class="panel-desc">${teamArena?'У каждого свой отряд. Обзор общий у союзников, замены личные. Ведущий может заполнить свободные места ботами.':'На арене у обоих одинаковый стартовый отряд.'} Расы и команды обычного матча сохранены.</p>`:`<div class="team-settings">
          <div class="setting-row">${field('faction','Ваша раса',[...rules.factions,rollFaction],me.faction)}
          ${teamMode?field('team','Ваша команда',[{id:1,name:'Команда 1'},{id:2,name:'Команда 2'}],me.team):''}</div>
          ${colorPickerHTML(rules.playerColors,snap.players,me.id)}
          <div class="faction-brief" data-house="${h(me.faction)}">
            <div class="faction-visual" aria-hidden="true">${me.faction==='random'?'<strong style="font-size:38px">?</strong>':hullPortrait('hq',me.faction)+crest(me.faction,16)}</div>
            <div><strong id="faction-lore"></strong>
              <p class="panel-desc" id="faction-desc">${h(fac.desc)}</p></div>
          </div>
        </div>`}
      </section>
      <section class="shell-panel settings">
        <div class="map-art" data-map="${h(cfg.map)}"><div class="map-stamp">${icon('map',14)} <span>${h(map.name)}<small>Зарисовка района</small></span></div></div>
        <div class="settings-inner">
          ${graphicsChoice()}
          ${field('map','Карта',arena?[map]:rules.maps,cfg.map,!host||arena)}
          <p class="panel-desc" id="lobby-map-note">${h(map.desc)}</p>
          <div class="setting-row">${field('mode','Состав',arena?[teamArena?{id:'teams',name:'Команды 2×2'}:{id:'ffa',name:'Дуэль 1×1'}]:['ffa','teams'].map(id=>({id,name:modeName(id)})),cfg.mode,!host||arena)}
          ${field('objective','Условия победы',[...(arena?[{id:'restore',name:'Обычный матч (прежние настройки)'}]:[]),...objectiveOptions],cfg.objective==='elimination'?'elimination':'control',!host)}</div>
          ${arena||elimination?'':field('minutes','Лимит времени',[10,15,20].map(id=>({id,name:id+' мин'})),controlMinutes,!host)}
          <div class="match-hint" id="match-hint">${icon('book',16)}<span>${matchHint()}</span></div>
          <div class="panel-desc"><span id="sw-perf-status"></span> <button type="button" id="sw-perf"></button></div>
          <div class="panel-desc local-perf-actions">
            <label for="sw-local-perf-purpose">Тип следующего матча:</label>
            <select id="sw-local-perf-purpose"><option value="unknown">Не указано</option><option value="real">Обычная партия</option><option value="test">Тест</option></select>
            <button type="button" class="shell-btn tiny" id="sw-local-perf-download">Скачать локальные замеры (JSON)</button></div>
          <div class="start-wrap">
             <p id="lobby-info" class="panel-desc" aria-live="polite">${h(wait || readiness())}</p>
             ${host ? `<button id="start" type="button" class="shell-btn primary wide" ${wait?'disabled':''}>Начать матч ${icon('arrow',20)}</button>` :
               `<button id="ready" type="button" class="shell-btn wide ${me.ready?'':'primary'}" aria-pressed="${!!me.ready}">${me.ready?'Отменить готовность':'Я готов'} ${icon(me.ready?'close':'check',20)}</button>`}
          </div>
        </div>
      </section>
    </div>
  </div>`;
  if($('faction-lore'))$('faction-lore').textContent = me.faction==='random'?'Случайная раса':WORLD_LORE.factions[me.faction]?.line || '';
  if (WORLD_LORE.maps[cfg.map]) $('lobby-map-note').textContent = WORLD_LORE.maps[cfg.map];
  $('leave').onclick = e => run(e.currentTarget,leave);
  setupMetrics($('sw-perf'),snap);
  bindGraphicsChoice();
  $('replay-lobby').onclick=()=>void openReplay();
  const room = snap.code;
  if ($('invite')) $('invite').onclick = async () => {
    const link = chosenBase + '/?room=' + encodeURIComponent(room);
    const copied = await copyText(link);
    if (snap?.code !== room || snap.phase !== 'lobby') return;
    if (copied) notice('Ссылка скопирована. Отправьте её друзьям в этой сети.');
    else window.prompt('Скопируйте ссылку',link);
  };
  if (bases.length>1) $('invite-base').onchange = e => {chosenBase = e.target.value};
  if (host) {
    $('start').onclick = e => run(e.currentTarget, () => net.send({op:'start'}));
    if($('fill-arena-bots'))$('fill-arena-bots').onclick = e => run(e.currentTarget, () => net.send({op:'bot',kind:'fill-arena'}));
    if($('add-bot'))$('add-bot').onclick = e => run(e.currentTarget, () => net.send({op:'bot',kind:'add'}));
    for (const btn of app.querySelectorAll('[data-remove]')) btn.onclick = () => run(btn, () => net.send({op:'bot',kind:'remove',target:+btn.dataset.remove}));
    if ($('cancel-swap')) $('cancel-swap').onclick = () => {swapPick=null; renderLobby();};
    for (const btn of app.querySelectorAll('[data-swap]')) btn.onclick = () => {
      const peer = get(snap.players,+btn.dataset.swap);
      if (!swapPick || peer.team === swapPick.team) {
        swapPick = peer.id===swapPick?.id ? null : peer;
        renderLobby();
        return;
      }
      const first = swapPick;
      swapPick = null;
      run(btn, async () => {
        try {
          await net.send({op:'swap',ids:[first.id,peer.id]});
          if (snap?.phase==='lobby') notice('Игроки поменялись командами.');
        } catch(e) {
          if (snap?.phase==='lobby') renderLobby();
          throw e;
        }
      });
    };
  } else {
    $('ready').onclick = e => run(e.currentTarget,()=>net.send({op:'ready',kind:me.ready?'off':'on'}));
  }
  for (const button of app.querySelectorAll("button[data-player-color]")) {
    button.onclick=async()=>{
      try { await net.send({op:"color",color:button.dataset.playerColor}); }
      catch(e) { report(e);if(snap?.phase==="lobby")renderLobby(); }
    };
  }
  for (const id of ['map','mode','objective','minutes','faction','team']) {
    if (!$(id)) continue;
    $(id).onchange = async () => {
      const action = id === 'faction' || id === 'team' ?
        {op:'self',faction:$('faction').value,team:+($('team')?.value || me.team)} :
        arena?{op:'settings',objective:$('objective').value==='restore'?'':$('objective').value}:
        {op:'settings',map:$('map').value,mode:$('mode').value,objective:$('objective').value,
          minutes:$('objective').value==='elimination'?0:+($('minutes')?.value||controlMinutes)};
      try { await net.send(action); }
      catch(e) { report(e); if (snap?.phase==='lobby') renderLobby(); }
    };
  }
  if (focus) $(focus)?.focus({preventScroll:true});
}

function arenaPlayer(id){return snap.players.find(p=>p.id===id)?.name||'Игрок';}
function arenaRosterName(id){return rules.kinds?.[id]?.name||'';}
function arenaScore(s){
  if(s.teams)return `Команда 1 <b>${s.wins[0]} : ${s.wins[1]}</b> Команда 2`;
  return `${h(arenaPlayer(s.seats[0]))} <b>${s.wins[0]} : ${s.wins[1]}</b> ${h(arenaPlayer(s.seats[1]))}`;
}
function arenaHistory(rows){
  const teams=!!snap.skirmish?.teams;
  const texts={double:teams?'Ничья: у обеих команд не осталось бойцов':'Ничья: оба отряда уничтожены',timeout:'Ничья: время вышло',eliminated:teams?'У команды соперника не осталось бойцов':'Отряд соперника уничтожен'};
  return `<ol class="skirmish-history">${rows.map(x=>`<li><b>Бой ${x.fight}</b> ${x.winnerTeam?'Команда '+h(x.winnerTeam)+' · ':x.winner?h(arenaPlayer(x.winner))+' · ':''}${h(texts[x.reason]||'Бой завершён')}</li>`).join('')}</ol>`;
}
function renderSkirmishPick(){
  const v=snap.skirmish;if(!v?.roster)return;
  clearInterval(arenaClock);
  const frameRound=snap.round;
  const [recon,line]=v.roster;
  const options=[
    ['keep','Оставить состав','Ничего не менять'],
    ['recon','Заменить разведку',`${arenaRosterName(recon)} → ${arenaRosterName(recon==='scout'?'pulse':'scout')} · ${recon==='scout'?'замедление':'обзор'}`],
    ['line','Заменить бойца',`${arenaRosterName(line)} → ${arenaRosterName(line==='guard'?'interceptor':'guard')} · ${line==='guard'?'перехват':'дальний огонь'}`],
  ];
  const focus=document.activeElement?.dataset?.pick;
  app.innerHTML=`<div class="lobby-back"></div><section class="room-view shell-panel skirmish-pick" aria-labelledby="skirmish-pick-title">
    <header class="shell-bar"><div class="shell-brand">${brand}</div><span>Арена Стычки · ${v.teams?'2×2':'1×1'}</span></header>
    <div class="skirmish-score">${arenaScore(v)}</div>
    <h1 id="skirmish-pick-title">Перед боем ${v.fight+1} из 3</h1>
    <p>До старта <b data-skirmish-clock>20</b> с. Можно заменить один слот; без выбора состав останется прежним.</p>
    <p>Ваш отряд: <strong>${v.roster.map(arenaRosterName).map(h).join(', ')}</strong>. ${v.teams?'Союзник и соперники не видят ваш выбор.':'Соперник не видит ваш выбор.'}</p>
    <div class="skirmish-options">${options.map(([key,text,detail])=>`<button type="button" class="shell-btn" data-pick="${key}" aria-pressed="${key===v.draft}"><span>${text}</span><small>${h(detail)}</small></button>`).join('')}</div>
    ${arenaHistory(v.history)}
    <button type="button" id="exit-skirmish" class="shell-btn quiet">${v.teams?'Выйти из серии':'Выйти и уступить серию'}</button></section>`;
  const clockNode=app.querySelector('[data-skirmish-clock]');
  const end=performance.now()+Math.max(0,v.remainingMs||0);
  const tick=()=>{const left=String(Math.max(0,Math.ceil((end-performance.now())/1000))); if(clockNode.textContent!==left)clockNode.textContent=left;};
  tick(); arenaClock=setInterval(tick,150);
  let pending=false;
  const optionsNodes=[...app.querySelectorAll('[data-pick]')];
  for(const b of optionsNodes)b.onclick=async()=>{
    if(pending||b.dataset.pick===v.draft)return;
    pending=true;optionsNodes.forEach(x=>x.disabled=true);
    try {await net.send({op:'skirmish-pick',kind:b.dataset.pick,fight:v.fight,skirmishRev:v.phaseRev,draftRev:v.draftRev},frameRound);}
    catch(e){if(b.isConnected){report(e);pending=false;optionsNodes.forEach(x=>x.disabled=false);}}
  };
  if(focus)optionsNodes.find(x=>x.dataset.pick===focus)?.focus({preventScroll:true});
  $('exit-skirmish').onclick=e=>run(e.currentTarget,leave);
}
function renderSkirmishResults(){
  const v=snap.skirmish;
  const winner=v.teams?v.winnerTeam:v.winner;
  const title=!winner?'Ничья':winner===(v.teams?current().team:snap.you)?'Победа':'Поражение';
  const reason=v.reason==='team-left'?'Одна команда целиком вышла из серии.':
    v.reason==='left'?'Игрок вышел из комнаты, серия завершена.':
    v.reason==='resigned'?'Серия закончилась досрочной сдачей.':
    v.reason==='series_draw'?'По итогам трёх боёв поровну побед.':
    v.history.length<3?'Третий бой не изменил бы итог: лидер уже недосягаем.':'Серия завершена по числу выигранных боёв.';
  app.innerHTML=`<div class="lobby-back"></div><section class="room-view shell-panel skirmish-pick" id="skirmish-results" data-winner="${v.teams?0:v.winner||0}"${v.teams?` data-winner-team="${v.winnerTeam||0}"`:''}>
    <header class="shell-bar"><div class="shell-brand">${brand}</div><span>Арена Стычки · Итоги</span></header>
    <h1>${title}</h1><div class="skirmish-score">${arenaScore(v)}</div><p data-result-reason>${reason}</p>
    ${arenaHistory(v.history)}
    <div class="result-actions"><button type="button" id="replay-open" class="shell-btn">${icon('play')}Повтор Стычки</button>
    <button type="button" id="exit-result" class="shell-btn quiet">Выйти</button>
    ${isHost()?'<button type="button" id="again" class="shell-btn primary">В лобби</button>':''}</div></section>`;
  $('replay-open').onclick=()=>void openReplay();
  $('exit-result').onclick=e=>run(e.currentTarget,leave);
  if($('again'))$('again').onclick=e=>run(e.currentTarget,()=>net.send({op:'again'}));
}

function outcomeText(reason, winner, teams) {
  if (winner) {
    if (reason === 'Последний действующий штаб'||reason==='Последняя сторона со зданиями') return teams ?
      'Только у победившей команды остались здания.' : 'Здания остались только у победителя.';
    if (reason === 'Победа по очкам ретрансляторов') return 'Победитель набрал целевое число очков за точки контроля.';
    if (reason === 'Время вышло: преимущество по очкам') return 'Время вышло. У победителя больше очков среди оставшихся в игре.';
  } else {
    if (reason === 'Время вышло: равный счёт') return 'Время вышло. У лидеров поровну очков.';
    if (reason === 'Ничья: все штабы потеряны'||reason==='Ничья: все здания уничтожены') return 'Все здания уничтожены.';
  }
  return '';
}

function renderResults() {
  const {winner,reason,scores,tick} = snap.game;
  const teams = snap.config.mode === 'teams';
  const elimination=snap.config.objective==='elimination';
  const self = current();
  const won = winner === self.team;
  const champion = teams ? 'Команда ' + winner : snap.players.find(p => p.team === winner)?.name;
  const explanation = outcomeText(reason, winner, teams);
  const scoreDecided = reason === 'Победа по очкам ретрансляторов' || reason === 'Время вышло: преимущество по очкам';
  const time = Math.floor(tick/10);
  const title = !winner ? 'Ничья' : won ? 'Победа' : 'Поражение';
  const rows = snap.players.map(p => ({...p,...get(scores,p.id)}));
  const totals = new Map();
  for (const p of rows) totals.set(p.team,(totals.get(p.team)||0)+p.score);
  rows.sort((a,b) => Number(b.team === winner) - Number(a.team === winner) ||
    totals.get(b.team)-totals.get(a.team) || a.team-b.team || b.score-a.score || a.id-b.id);
  const resultRows = rows.map(p =>
    `<tr data-player="${p.id}" style="--player:${playerColor(p)}" class="${p.id===snap.you?'me':''}">
       <td><span class="roster-name"><span class="badge-player">${(!p.bot&&p.faction==='bastion'?crest('bastion',17):icon(p.bot?'bot':p.faction,17))}</span>
       <strong title="${h(p.name)}">${h(p.name)}</strong> ${p.id===snap.you?'<small>вы</small>':''}
       ${winner===p.team?`<span class="is-host">${icon('crown',16)}</span>`:''}</span></td>
       ${teams?`<td>${p.team}</td>`:''}<td>${h(get(rules.factions,p.faction).name)}</td>${elimination?'':`<td class="points">${p.score}</td>`}<td>${p.mined||0}</td><td>${p.made||0}</td><td>${p.kills||0}</td></tr>`).join('');
  app.innerHTML = `<div class="lobby-back" aria-hidden="true"></div>
  <div class="room-view result-wrap" id="results" data-winner="${winner}">
    <header class="shell-bar"><div class="shell-brand">${brand}</div><span class="round-info" title="${h(objectiveNames[snap.config.objective])}">${h(get(rules.maps,snap.config.map).name)} · ${modeName(snap.config.mode)} · ${Math.floor(time/60)}:${String(time%60).padStart(2,'0')}</span></header>
    <div class="result-header">
      <h1 class="${!winner?'draw':won?'won':'lost'}">${title}</h1>
      ${winner?`<p><strong>Победитель: ${h(champion)}</strong>${!elimination&&scoreDecided?` · ${totals.get(winner)} очк.`:''}</p>`:''}
      ${explanation?`<p class="result-reason" data-result-reason>${h(explanation)}</p>`:''}
    </div>
    <div class="shell-panel result-sheet">
      <table><thead><tr><th>Игрок</th>${teams?'<th>Команда</th>':''}<th>Раса</th>${elimination?'':'<th>Очки</th>'}<th title="Сколько соли доставлено">Добыто</th><th title="Создано юнитов">Создано</th><th title="Уничтожено целей">Уничтожено</th></tr></thead><tbody>${resultRows}</tbody></table>
    </div>
    <div class="result-actions"><button type="button" class="shell-btn quiet" id="exit-result">${icon('exit')}Выйти</button>
       <button type="button" id="replay-open" class="shell-btn">${icon('play')}Повтор матча</button>
       ${isHost()?`<button type="button" id="again" class="shell-btn primary">В лобби ${icon('arrow')}</button>`:'<p>Ведущий может вернуть всех в лобби.</p>'}
    </div>
  </div>`;
  $('exit-result').onclick = e => run(e.currentTarget,leave);
  $('replay-open').onclick=()=>void openReplay(snap.round);
  if ($('again')) $('again').onclick = e => run(e.currentTarget,() => net.send({op:'again'}));
}

// A short interactive drill in a local sandbox: no fake orders enter the match.
function showGuide() {
  if (!rules || snap?.phase==='game') return;
  const lessons = [
    {title:'Направьте рабочего к жиле', a:'Рабочий',b:'Жила',ia:'forge',ib:'ore',
     hint:'Выделите рабочего слева обычным щелчком.',next:'Теперь нажмите правой кнопкой на жилу.',
     done:'Рабочий доставляет соль только в своё готовое главное здание.',
     text:'У Мартена, Вельтов и Остова трое рабочих начинают добычу сами. Четвёртый и следующие замедляют добычу своих рабочих на той же жиле. Отправьте лишних на другую жилу. Вместительные здания дают места для армии. У Ириса соль добывают Сифоны, а Ткачи закладывают фундамент и освобождаются. Незавершённые здания делят общий поток живых Ткачей; без них стройка приостанавливается.'},
    {title:'Постройте цех',a:'Рабочий',b:'Цех',ia:'forge',ib:'plus',
     hint:'Снова выберите рабочего.',next:'Щёлкните по цеху или нажмите B, затем Q.',
     done:'Выбрано строительство. В матче щёлкните по свободному месту.',
     text:`Мартен выпускает бойцов в Роддоме, Вельты в Сборщике, Ирис в Лоне. У Остова Яйцеклад открывает бойцов в Матке. Откройте карточку нужного здания: её цена и время строительства зависят от расы.`},
    {title:'Удерживайте точку',a:'Разведчик',b:'Точка контроля',ia:'drift',ib:'relay',
     hint:'Выберите разведчика.',next:'Правой кнопкой направьте его к точке контроля.',
     done:'После захвата оставьте у точки отряд. Если рядом появится соперник, очки перестанут идти.',
     text:`Ромбы на миникарте отмечают точки. Оставьте рядом бойца, пока точка не будет захвачена. Наберите ${rules.goal} очков или уничтожьте все здания противника. По таймеру побеждает лидер по очкам среди оставшихся в игре.`}
  ];
  guide.classList.remove('lore-dialog');
  guide.innerHTML = `<div class="guide-head"><span class="shell-online"><i></i>Как играть</span><button aria-label="Закрыть" class="icon-btn" id="close-guide">${icon('close',22)}</button></div>
    <section id="exercise"></section><div class="guide-nav"><button type="button" id="back-guide" class="shell-btn quiet">Назад</button><span id="guide-num"></span><button type="button" class="shell-btn tiny" id="next-guide">Дальше</button></div>`;
  let step = 0, selected = false, built = false;
  function show() {
    const card = lessons[step];
    selected = false; built = false;
    $('guide-num').textContent = (step+1)+' / '+lessons.length;
    $('back-guide').disabled = step === 0;
    $('next-guide').textContent = step === lessons.length-1 ? 'Готово' : 'Дальше';
    $('exercise').innerHTML = `<h2 id="guide-title">${card.title}</h2>
      <div class="guide-action" data-step="${step}">
       <button class="practice" id="unit-pick">${icon(card.ia,30)}<span>${card.a}</span></button>
       <div class="practice-line"><i></i></div>
       <button class="practice" id="unit-use">${icon(card.ib,30)}<span>${card.b}</span></button>
      </div>
      <p class="guide-hint" id="exercise-hint" role="status">${card.hint}</p>
      <p class="guide-details">${card.text}</p>`;
    $('unit-pick').onclick = () => {
      selected = true; $('unit-pick').classList.add('picked');
      $('exercise-hint').textContent = card.next;
    };
    $('unit-use').oncontextmenu = e => {e.preventDefault(); finish()};
    $('unit-use').onclick = e => {
      if (step === 1 || e.detail === 0 || e.pointerType === 'touch' || matchMedia('(pointer:coarse)').matches) finish();
      else if (selected) $('exercise-hint').textContent = 'Чтобы отдать приказ мышью, нажмите правую кнопку.';
    };
  }
  function finish() {
    if (!selected) {
      $('exercise-hint').textContent = lessons[step].hint;
      return;
    }
    $('unit-use').classList.add('picked');
    $('unit-use').parentElement.classList.add('success');
    $('exercise-hint').textContent = lessons[step].done;
    $('next-guide').focus({preventScroll:true});
  }
  guide.onkeydown = e => {
    if (!selected || step !== 1) return;
    if (e.code==='KeyB') {
      built=true; $('exercise-hint').textContent='Теперь нажмите Q, чтобы выбрать цех.';
    }
    if (built && e.code==='KeyQ') finish();
  };
  $('close-guide').onclick = () => guide.close();
  $('back-guide').onclick = () => {if (step>0) {step--;show()}};
  $('next-guide').onclick = () => {if (++step===lessons.length) guide.close(); else show()};
  show();
  guide.showModal();
}
function showArchive(){
  if(guide.open)return;
  guide.classList.add('lore-dialog');
  guide.onkeydown=null;
  guide.innerHTML=`<div class="guide-head"><span class="shell-online"><i></i>ДНО ВОДОХРАНИЛИЩА</span><button aria-label="Закрыть" class="icon-btn" id="close-archive">${icon('close',22)}</button></div>
    <div class="lore-intro"><h2 id="guide-title"></h2><p id="lore-intro"></p></div>
    <div class="lore-factions">${rules.factions.filter(f=>WORLD_LORE.factions[f.id]).map(({id})=>`<section class="lore-faction" data-house="${id}"><header>${crest(id)}<h3></h3></header><strong></strong><p></p></section>`).join('')}</div>
    <div class="lore-regions"><p><b>Перевал</b><span id="lore-ring"></span></p><p><b>Разлом</b><span id="lore-delta"></span></p><p><b>Нижний карьер</b><span id="lore-quarry"></span></p><p><b>Две дамбы</b><span id="lore-dams"></span></p><p><b>Резервуар</b><span id="lore-reservoir"></span></p></div>`;
  $('guide-title').textContent=WORLD_LORE.title;
  $('lore-intro').textContent=WORLD_LORE.intro;
  for(const entry of guide.querySelectorAll('.lore-faction')){
    const lore=WORLD_LORE.factions[entry.dataset.house];
    entry.querySelector('h3').textContent=lore.title;
    entry.querySelector('strong').textContent=lore.line;
    entry.querySelector('p').textContent=lore.text;
  }
  $('lore-ring').textContent=WORLD_LORE.maps.ring;
  $('lore-delta').textContent=WORLD_LORE.maps.delta;
  $('lore-quarry').textContent=WORLD_LORE.maps.quarry;
  $('lore-dams').textContent=WORLD_LORE.maps.dams; $('lore-reservoir').textContent=WORLD_LORE.maps.reservoir;
  $('close-archive').onclick=()=>guide.close();
  guide.showModal();
}
document.addEventListener('click',e=>{
  if(e.target.closest('[data-guide]'))showGuide();
  else if(e.target.closest('[data-lore]'))showArchive();
});
window.addEventListener('pageshow', e => {
  // A restored BFCache page may contain an expired reader or a different session.
  if (e.persisted) location.reload();
});
async function boot() {
  // Load both gameplay modules before a seat can join. Slow clients must
  // not spend the opening seconds of a running match fetching the renderer.
  try {
    ({mountGame,forgetSeatGroups} = await import('./game.js'));
  } catch {
    app.innerHTML = '<div class="shell-loading"><strong>Не удалось загрузить игру</strong><span>Проверьте связь с сервером игры.</span><button id="retry" class="shell-btn primary">Загрузить снова</button></div>';
    $('retry').onclick = () => location.reload();
    return;
  }
  try {
    rules = displayCatalog(await net.rules());
    const restored = await net.resume();
    if (restored) {
      connect(restored);
      void restoreReplay(restored);
      if (inviteCode && inviteCode !== restored.code) {
        notice('Вы уже в другой комнате. Откройте приглашение в новой вкладке.');
      } else if (inviteCode) {
        inviteCode = '';
        try { history.replaceState(null,'',location.pathname); } catch {}
      }
    } else home();
  } catch(e) {
    app.innerHTML = `<div class="shell-loading"><strong>Связь с сервером недоступна</strong><span>${h(e.message)}</span><button id="retry" class="shell-btn primary">Попробовать снова</button></div>`;
    $('retry').onclick = e => run(e.currentTarget,boot);
  }
}
boot();

