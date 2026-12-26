import {parseLANRooms} from './lan-menu.js';
import {takeMetric,takeMetrics,delay,observeLocalSnapshot,observeLocalPulse,observeLocalRTT,clearLocalMetricsResume} from './metrics.js';
const key = 'contour-session-v1';
const recoveryKey = 'contour-recovery-v2';
const validToken = value => typeof value === 'string' && /^[A-Za-z0-9_-]{43}$/.test(value);
const validCode = value => typeof value === 'string' && /^[ABCDEFGHJKLMNPQRSTUVWXYZ23456789]{6}$/.test(value);
const decodeUTF8 = () => new TextDecoder('utf-8', { fatal: true });
const maxFrame = 4 * 1024 * 1024;
const requestTimeout = 7000;
const streamTimeout = 13000;
const pulseInterval = 3000;

function readStoredToken() {
  try {
    const saved = window.sessionStorage.getItem(key);
    return validToken(saved) ? saved : '';
  } catch {
    return '';
  }
}

function readRecovery() {
  try {
    const saved = JSON.parse(window.localStorage.getItem(recoveryKey));
    return validToken(saved?.token) && validCode(saved.code) ? saved : null;
  } catch {
    return null;
  }
}

function rememberRecovery(auth, snapshot) {
  if (!validToken(auth) || !validCode(snapshot?.code)) return;
  try {
    window.localStorage.setItem(recoveryKey, JSON.stringify({ token: auth, code: snapshot.code }));
  } catch {
    // Same-tab sessions keep working with local storage disabled or full.
  }
}

function forgetRecovery(auth, code) {
  try {
    const saved = readRecovery();
    if (saved?.token === auth && (code === undefined || saved.code === code)) {
      window.localStorage.removeItem(recoveryKey);
    }
  } catch {}
}

let token = readStoredToken();
let latestLogin = 0;
let stopWatch = null;
let seenRound;
let seenView = 0;
let readyRev = 0;
let observed = null;
const observers = new Set();

// Local-only observation of the same personalised view as the regular UI.
// No additional requests, capture, or debugging endpoint.
export function observeSnapshots(fn) {
  if (typeof fn !== 'function') throw new TypeError('Expected a snapshot observer.');
  observers.add(fn);
  if (observed) {
    try { fn(observed.snap, observed.meta); } catch {}
  }
  return () => observers.delete(fn);
}

function reportSnapshot(snap, full, seq) {
  observed = { snap, meta: { full, seq } };
  for (const fn of observers) {
    try { fn(snap, observed.meta); } catch {}
  }
}


function saveToken(value) {
  if (token !== value) { seenRound = undefined; seenView = 0; readyRev = 0; observed = null; }
  token = value;
  try {
    if (value) window.sessionStorage.setItem(key, value);
    else window.sessionStorage.removeItem(key);
  } catch {
    // The current tab stays playable when persistent sessionStorage is forbidden.
  }
}

export function validElevation(g){
 const e=g?.elevation;
 return e===undefined || typeof e==='string'&&Number.isSafeInteger(g.w)&&Number.isSafeInteger(g.h)&&g.w>0&&g.w<=178&&g.h===g.w&&e.length===g.w*g.h&&!/[^lhrc]/.test(e);
}
// Bounded canonical received occupancy mask. Absence is supported for old
// clients/replays; an explicit empty string from a delta is an empty mask.
export function validBuildBlocked(g){
 const raw=g?.buildBlocked;
 if(raw===undefined)return true;
 const n=g?.w*g?.h;
 if(typeof raw!=='string'||!Number.isSafeInteger(n)||n<1||n>178*178||raw.length>n*13||! /^(?:(?:0|[1-9][0-9]*),[1-9][0-9]*;)*$/.test(raw))return false;
 let end=0;for(const run of raw.split(';')){if(!run)continue;const [start,len]=run.split(',').map(Number);if(!Number.isSafeInteger(start)||!Number.isSafeInteger(len)||start<end||len<=0||start+len>n)return false;end=start+len;}
 return true;
}
// New Standard metadata is immutable terrain plus recipient-specific memory.
// Old frames have no publicTerrain and keep the previous fog semantics.
const rememberedKinds=new Set(['hq','yard','tower','depot','node','lab','siphon','bastion_tumor']);
export function validFogMemory(g,immutableChecked=false){
 if(!g||g.publicTerrain===undefined)return g?.oreMemory===undefined&&g?.rememberedBuildings===undefined;
 const n=g.w*g.h;
 if(!Number.isSafeInteger(n)||n<1||n>178*178||!Number.isSafeInteger(g.w)||g.w!==g.h||typeof g.publicTerrain!=='string'||g.publicTerrain.length!==n||typeof g.fog!=='string'||g.fog.length!==n||typeof g.terrain!=='string'||g.terrain.length!==n)return false;
 const deposits=g.deposits===undefined?[]:g.deposits,ore=g.oreMemory===undefined?[]:g.oreMemory,memory=g.rememberedBuildings===undefined?[]:g.rememberedBuildings;
 const point=p=>p&&Number.isFinite(p.x)&&Number.isFinite(p.y)&&p.x>=0&&p.x<g.w&&p.y>=0&&p.y<g.h;
 if(!Array.isArray(deposits)||deposits.length>n||!Array.isArray(ore)||ore.length!==deposits.length||ore.some(v=>!Number.isSafeInteger(v)||v<-1||v>1e9))return false;
 // Delta decoding already checked the baseline and incoming text patches.
 if(!immutableChecked&&(/[^.#]/.test(g.publicTerrain)||/[^012]/.test(g.fog)||/[^.#?]/.test(g.terrain)||!deposits.every(d=>point(d)&&Object.keys(d).length===2)))return false;
 if(!Array.isArray(memory)||memory.length>n||!memory.every(m=>point(m)&&Object.keys(m).every(k=>['x','y','owner','kind','mod'].includes(k))&&Number.isSafeInteger(m.owner)&&m.owner>0&&m.owner<=8&&rememberedKinds.has(m.kind)&&(m.mod===undefined||typeof m.mod==='string'&&/^[a-z_]{1,32}$/.test(m.mod))&&g.fog[Math.floor(m.y)*g.w+Math.floor(m.x)]!=='2'))return false;
 return true;
}
function revision(snap) {
  const view = snap?.viewRev ?? 0;
  if (!Number.isSafeInteger(view) || view < 0) corrupt();
  return view;
}

function olderView(snap) {
  return seenRound !== undefined &&
    (snap.round < seenRound || (snap.round === seenRound && revision(snap) < seenView));
}

function observeRound(snap) {
  if (Number.isSafeInteger(snap?.round) && snap.round >= 0) {
    const view = revision(snap);
    if (seenRound !== snap.round) {
      seenRound = snap.round;
      seenView = view;
    } else {
      seenView = Math.max(seenView, view);
    }
    if (snap.phase === 'lobby') readyRev = Math.max(readyRev, snap.readyRev || 0);
  }
}

class NetError extends Error {
  constructor(message, status = 0) {
    super(message);
    this.status = status;
  }
}

// These problem responses from the stock command API mean no order was
// applied. An HTTP status attached to a malformed response is not enough.
const rejectedStatuses = new Set([400, 401, 403, 409, 413, 415, 429]);

function options(auth, signal) {
  const headers = { Accept: 'application/json' };
  if (auth) headers.Authorization = `Bearer ${auth}`;
  return { headers, signal, cache: 'no-store', credentials: 'omit', redirect: 'error' };
}

async function parseResponse(res) {
  let payload;
  try {
    payload = await res.json();
  } catch {
    throw new NetError('Ответ сервера не удалось прочитать. Проверьте адрес и повторите попытку.', res.status);
  }
  if (!res.ok) {
    const problem = typeof payload?.error === 'string' && payload.error;
    const error = new NetError(problem || 'Сервер игры отклонил действие.', res.status);
    if (problem && rejectedStatuses.has(res.status) &&
        /^application\/json(?:\s*;|\s*$)/i.test(res.headers.get('Content-Type') || '')) {
      error.serverRejected = true;
    }
    throw error;
  }
  return payload;
}

async function request(path, { auth = '', body, round, signal } = {}) {
  const ctrl = new AbortController();
  const timer = setTimeout(() => ctrl.abort(), requestTimeout);
  const abort = () => ctrl.abort();
  if (signal?.aborted) abort();
  else signal?.addEventListener('abort', abort, { once:true });
  const params = options(auth, ctrl.signal);
  if (Number.isSafeInteger(round)) params.headers['X-Contour-Round'] = String(round);
  if (body !== undefined) {
    params.method = 'POST';
    params.headers['Content-Type'] = 'application/json';
    params.body = JSON.stringify(body);
  }
  try {
    return await parseResponse(await fetch(path, params));
  } catch (error) {
    if (error instanceof NetError) throw error;
    if (ctrl.signal.aborted) {
      throw new NetError('Сервер долго не отвечает. Проверьте соединение и попробуйте снова.');
    }
    throw new NetError('Нет связи с сервером игры. Проверьте адрес и локальную сеть.');
  } finally {
    clearTimeout(timer);
    signal?.removeEventListener('abort', abort);
  }
}

export function rules() {
  return request('/api/rules');
}
export async function listRooms(signal) {
  return parseLANRooms(await request('/api/rooms', {signal}));
}

export async function enter({ name, code = '' }) {
  const attempt = ++latestLogin;
  const reply = await request('/api/session', { body: { name, code } });
  if (!validToken(reply?.token) || !validCode(reply.snapshot?.code)) {
    throw new NetError('Не удалось получить место в комнате.');
  }
  if (attempt !== latestLogin) throw new NetError('Вход в комнату уже выполняется.');
  stopWatch?.();
  if(!validElevation(reply.snapshot.game)||!validBuildBlocked(reply.snapshot.game)||!validFogMemory(reply.snapshot.game))corrupt();
  clearLocalMetricsResume();
  saveToken(reply.token);
  observeRound(reply.snapshot);
  rememberRecovery(reply.token, reply.snapshot);
  return reply.snapshot;
}

function recoverable(inviteCode) {
  if (token || typeof inviteCode !== 'string') return null;
  const code = inviteCode.trim().toUpperCase();
  const saved = readRecovery();
  return saved && (!code || code === saved.code) ? saved : null;
}

export function canRecover(inviteCode = '') {
  return !!recoverable(inviteCode);
}

// A fresh tab only uses the durable hint after the user chooses the saved game.
// GET /resume, not local storage, confirms both the seat and the room.
export async function recover(inviteCode = '') {
  const saved = recoverable(inviteCode);
  if (!saved) return null;
  const attempt = ++latestLogin;
  let snapshot;
  try {
    snapshot = await request('/api/resume', { auth: saved.token });
  } catch (error) {
    if (error.status !== 401 || !error.serverRejected) throw error;
    forgetRecovery(saved.token, saved.code);
    return null;
  }
  if (attempt !== latestLogin || token) return null;
  const current = readRecovery();
  if (current?.token !== saved.token || current.code !== saved.code) return null;
  if (validCode(snapshot?.code) && snapshot.code !== saved.code) {
    forgetRecovery(saved.token, saved.code);
    return null;
  }
  if (snapshot?.code !== saved.code || !Array.isArray(snapshot.players) ||
      !Number.isSafeInteger(snapshot.round) || snapshot.round < 0 ||
      !Number.isSafeInteger(snapshot.you) || !snapshot.players.some(p => p?.id === snapshot.you)) {
    throw new NetError('Не удалось восстановить участие в сохранённой комнате.');
  }
  revision(snapshot);
  if(!validElevation(snapshot.game)||!validBuildBlocked(snapshot.game)||!validFogMemory(snapshot.game))corrupt();
  saveToken(saved.token);
  observeRound(snapshot);
  return snapshot;
}

export async function resume() {
  const own = token;
  if (!own) return null;
  try {
    const snapshot = await request('/api/resume', { auth: own });
    if (token !== own) return null;
    if (olderView(snapshot)) return observed?.snap ?? null;
    if(!validElevation(snapshot.game)||!validBuildBlocked(snapshot.game)||!validFogMemory(snapshot.game))corrupt();
    observeRound(snapshot);
    return snapshot;
  } catch (error) {
    if (error.status !== 401) throw error;
    if (error.serverRejected) forgetRecovery(own);
    if (token === own) {
      stopWatch?.();
      saveToken('');
    }
    return null;
  }
}

export async function send(cmd, expectedRound = seenRound) {
  const own = token;
  if (!own) throw new NetError('Сначала войдите в комнату.', 401);
  const body = cmd?.op === 'ready' ? { ...cmd, readyRev } : cmd;
  return request('/api/cmd', { auth: own, body, round: expectedRound });
}

export async function disposition(choice) {
  const own = token;
  const round = seenRound;
  if (!own || !Number.isSafeInteger(round)) throw new NetError('Дождитесь обновления матча.');
  if (choice !== 'watch' && choice !== 'lobby' && choice !== 'leave') {
    throw new NetError('Не удалось выполнить выбранное действие после поражения.');
  }
  let reply;
  try {
    reply = await request('/api/disposition', { auth: own, round, body: { choice, round } });
  } catch (error) {
    if (choice !== 'leave' || error.status !== 401) throw error;
    if (error.serverRejected) forgetRecovery(own);
    if (token === own) { stopWatch?.(); saveToken(''); }
    return { ok: true };
  }
  if (reply?.ok !== true || reply.round !== round ||
      !Number.isSafeInteger(reply.viewRev) || reply.viewRev <= 0) corrupt();
  // A late HTTP ACK cannot alter the current token or a later round.
  if (own === token && round === seenRound) {
    if (choice === 'leave') {
      forgetRecovery(own);
      stopWatch?.();
      saveToken('');
    } else {
      seenView = Math.max(seenView, reply.viewRev);
      if (observed && olderView(observed.snap)) observed = null;
    }
  }
  return reply;
}

export async function leave() {
  const own = token;
  if (!own) {
    stopWatch?.();
    return { ok: true };
  }
  const round = seenRound;
  try {
    await request('/api/leave', { auth: own, body: {}, round });
    forgetRecovery(own);
  } catch (error) {
    if (error.status !== 401) throw error;
    if (error.serverRejected) forgetRecovery(own);
  }
  if (token === own && round === seenRound) {
    stopWatch?.();
    saveToken('');
  }
  return { ok: true };
}

function corrupt() {
  throw new NetError('Данные матча устарели. Восстанавливаем соединение…');
}

function patchedText(previous, patches, alphabet) {
  if (patches === undefined) return previous;
  if (typeof previous !== 'string' || !Array.isArray(patches) || patches.length > previous.length) corrupt();
  let end = 0;
  const chunks = [];
  for (const run of patches) {
    if (!Array.isArray(run) || run.length !== 2) corrupt();
    const [start, value] = run;
    if (!Number.isSafeInteger(start) || start < end ||
        typeof value !== 'string' || value.length < 1 ||
        start + value.length > previous.length || !alphabet.test(value)) corrupt();
    chunks.push(previous.slice(end, start), value);
    end = start + value.length;
  }
  chunks.push(previous.slice(end));
  return chunks.join('');
}

// Packed cells v1: a canonical little-endian hexadecimal gap from the
// previous run's end, followed by one or more cell characters. Letters
// a..p continue the gap, A..P finish it; neither cell alphabet has letters.
function packedText(previous, packed, alphabet) {
  if (typeof previous !== 'string' || typeof packed !== 'string' || !packed.length ||
      packed.length > 2 * previous.length) corrupt();
  let i = 0, end = 0;
  const chunks = [];
  while (i < packed.length) {
    const limit = previous.length - end - 1;
    let gap = 0, scale = 1;
    for (;;) {
      if (i >= packed.length) corrupt();
      const octet = packed.charCodeAt(i++);
      if (octet >= 65 && octet <= 80) {
        const terminal = octet - 65;
        if (scale > 1 && terminal === 0) corrupt();
        gap += terminal * scale;
        if (gap > limit) corrupt();
        break;
      }
      if (octet < 97 || octet > 112) corrupt();
      gap += (octet - 97) * scale;
      scale *= 16;
      if (scale + gap > limit) corrupt();
    }
    const start = end + gap, begin = i;
    while (i < packed.length && alphabet.includes(packed[i])) i++;
    if (i === begin || start + i - begin > previous.length) corrupt();
    chunks.push(previous.slice(end, start), packed.slice(begin, i));
    end = start + i - begin;
  }
  chunks.push(previous.slice(end));
  return chunks.join('');
}

function patchList(old, changed, removed, order, sortNew, motion, w, h) {
  if (changed === undefined && removed === undefined && order === undefined && motion === undefined) return old;
  if (!Array.isArray(old) ||
      (changed !== undefined && !Array.isArray(changed)) ||
      (removed !== undefined && !Array.isArray(removed))) corrupt();
  const drops = new Set(removed || []);
  const edits = new Map();
  for (const entry of changed || []) {
    if (!Number.isSafeInteger(entry?.id) || entry.id <= 0 ||
        edits.has(entry.id) || drops.has(entry.id)) corrupt();
    edits.set(entry.id, entry);
  }
  let moved;
  if (motion !== undefined) {
    if (!Array.isArray(motion) || motion.length > old.length ||
        !Number.isSafeInteger(w) || w < 1 || !Number.isSafeInteger(h) || h < 1) corrupt();
    moved = new Map();
    for (const point of motion) {
      if (!Array.isArray(point) || point.length !== 3) corrupt();
      const [id, x, y] = point;
      if (!Number.isSafeInteger(id) || id <= 0 || moved.has(id) || edits.has(id) || drops.has(id) ||
          !Number.isSafeInteger(x) || !Number.isSafeInteger(y) || x < 0 || y < 0 ||
          x >= w * 100 || y >= h * 100) corrupt();
      moved.set(id, point);
    }
  }
  const merged = [];
  const existing = order === undefined ? null : new Map();
  for (const previous of old) {
    if (drops.delete(previous.id)) continue;
    const point = moved?.get(previous.id);
    const entity = point ? { ...previous, x: point[1] / 100, y: point[2] / 100 } :
      edits.get(previous.id) || previous;
    if (point) moved.delete(previous.id);
    edits.delete(previous.id);
    merged.push(entity);
    existing?.set(entity.id, entity);
  }
  if (drops.size || moved?.size) corrupt();
  for (const [id, entry] of edits) {
    merged.push(entry);
    existing?.set(id, entry);
  }
  if (existing) {
    if (!Array.isArray(order) || order.length !== existing.size) corrupt();
    return order.map(id => {
      const entry = existing.get(id);
      if (!entry) corrupt();
      existing.delete(id);
      return entry;
    });
  }
  if (sortNew && edits.size) merged.sort((a, b) => a.id-b.id);
  return merged;
}

// Positional packets are valid for exactly one delivered personal baseline.
// Decode all records before patchList touches the view. A malformed position,
// out-of-range slot, duplicate edit/removal or missing base forces a full sync.
function unpackMotion(old, packed) {
  const {entities, w, h} = old;
  if (!Array.isArray(entities) || !Number.isSafeInteger(w) || w < 1 || w > 10000 ||
      !Number.isSafeInteger(h) || h < 1 || h > 10000 || typeof packed !== 'string' ||
      !packed.length || packed.length % 4 || packed.length > entities.length * 16 ||
      !/^[A-Za-z0-9+/]+={0,2}$/.test(packed)) corrupt();
  let bytes;
  try { bytes = atob(packed); } catch { corrupt(); }
  let offset = 0, slot = 0;
  function integer(max) {
    let v = 0, scale = 1;
    while (offset < bytes.length) {
      const next = bytes.charCodeAt(offset++);
      v += (next & 127) * scale;
      if (v > max) corrupt();
      if (next < 128) {
        if (next === 0 && scale !== 1) corrupt(); // Overlong varint.
        return v;
      }
      scale *= 128;
      if (scale > max) corrupt();
    }
    corrupt();
  }
  const signed = n => n % 2 ? -(n + 1) / 2 : n / 2;
  const motion = [];
  while (offset < bytes.length) {
    const gap = integer(entities.length - slot);
    if (!gap) corrupt();
    slot += gap;
    const entity = entities[slot - 1];
    const x0 = Math.round(entity?.x * 100), y0 = Math.round(entity?.y * 100);
    if (!Number.isSafeInteger(entity?.id) || entity.id <= 0 ||
        !Number.isSafeInteger(x0) || x0 < 0 || x0 >= w*100 || x0/100 !== entity.x ||
        !Number.isSafeInteger(y0) || y0 < 0 || y0 >= h*100 || y0/100 !== entity.y) corrupt();
    const dx = signed(integer(w*200 - 2)), dy = signed(integer(h*200 - 2));
    if (!dx && !dy) corrupt();
    motion.push([entity.id, x0 + dx, y0 + dy]);
  }
  return motion;
}

export function validBaseSites(game){
  const sites=game?.baseSites;
  return sites===undefined||Array.isArray(sites)&&sites.length<=32&&sites.every(p=>p&&Object.keys(p).length===2&&Number.isFinite(p.x)&&Number.isFinite(p.y)&&p.x>=0&&p.x<game.w&&p.y>=0&&p.y<game.h);
}

export function validPause(p) {
  return !!p && typeof p.paused==='boolean' && typeof p.eligible==='boolean' && typeof p.voted==='boolean' &&
    Number.isSafeInteger(p.rev)&&p.rev>0 && Number.isSafeInteger(p.votes)&&p.votes>=0&&p.votes<=8 &&
    Number.isSafeInteger(p.required)&&p.required>=0&&p.required<=6 && (!p.voted||p.eligible) && (p.required>0||p.votes===0&&!p.eligible);
}

export function applyDelta(previous, seq, d, motion, packedMotion, packedCells) {
  if (!previous || previous.phase !== 'game' || !previous.game || !d ||
      (!motion && d.m !== undefined) || (d.q !== undefined && (!packedMotion || d.m !== undefined)) ||
      (d.fg !== undefined && (!packedCells || d.f !== undefined)) ||
      (d.tr !== undefined && (!packedCells || d.a !== undefined)) ||
      !Number.isSafeInteger(d.base) || d.base !== seq || d.seq !== seq+1 ||
      (d.v ?? 0) !== revision(previous) ||
      !Number.isSafeInteger(d.t) || d.t < previous.game.tick) corrupt();
  if(d.pv!==undefined&&(!validPause(d.pv)||!previous.pause||d.pv.rev<previous.pause.rev))corrupt();
  if (d.h !== undefined && (!Number.isSafeInteger(d.h) || d.h < 0 || d.h > 8)) corrupt();
  if ((d.p !== undefined && (!Array.isArray(d.p) || d.p.length > 8)) ||
      (d.s !== undefined && (!Array.isArray(d.s) || d.s.length > 8))) corrupt();
  const old = previous.game;
  const game = {
    ...old,
    tick: d.t,
    fog: d.fg === undefined ? patchedText(old.fog, d.f, /^[012]+$/) : packedText(old.fog, d.fg, '012'),
    terrain: d.tr === undefined ? patchedText(old.terrain, d.a, /^[.#?]+$/) : packedText(old.terrain, d.tr, '.#?'),
    entities: patchList(old.entities, d.u, d.x, d.o, false, d.q === undefined ? d.m : unpackMotion(old, d.q), old.w, old.h),
    events: patchList(old.events, d.e, d.z, undefined, true),
    scores: d.s ?? old.scores
  };
  if (d.st !== undefined) {
    if (!Array.isArray(d.st) || d.st.length > 32) corrupt();
    game.stations = d.st;
  }
  if(d.fld!==undefined){if(typeof d.fld!=='string')corrupt();if(d.fld)game.field=d.fld;else delete game.field;}
  if(d.ic!==undefined){
    // Omitted is unchanged, null explicitly removes prior private status. A
    // count may only be introduced/changed in the active owner’s Iris view.
    if(d.ic===null){
      if(!old.irisConstruction)corrupt();
      delete game.irisConstruction;
    }else{
      const seat=(d.p??previous.players)?.find(p=>p?.id===previous.you);
      const score=game.scores?.find(p=>p?.id===previous.you);
      if(seat?.faction!=='prism'||score?.out!==false||previous.disposition==='watching'||!d.ic||!Number.isSafeInteger(d.ic.workers)||!Number.isSafeInteger(d.ic.sites)||d.ic.workers<0||d.ic.sites<0||d.ic.workers>old.w*old.h||d.ic.sites>old.w*old.h)corrupt();
      game.irisConstruction={workers:d.ic.workers,sites:d.ic.sites};
    }
  }
  if(d.fb!==undefined){
   if(typeof d.fb!=='string'||!/^([0-9]+,[0-9]+;)*$/.test(d.fb))corrupt();
   let end=0;
   for(const run of d.fb.split(';')){if(!run)continue;const [start,len]=run.split(',').map(Number);if(!Number.isSafeInteger(start)||!Number.isSafeInteger(len)||start<end||len<=0||start+len>old.w*old.h)corrupt();end=start+len;}
   if(d.fb)game.forbiddenBuild=d.fb;else delete game.forbiddenBuild;
  }
  if(d.bb!==undefined){
   if(!validBuildBlocked({w:old.w,h:old.h,buildBlocked:d.bb}))corrupt();
   game.buildBlocked=d.bb;
  }
  if(d.pb!==undefined){
   if(!Array.isArray(d.pb)||!d.pb.every(p=>Number.isFinite(p.x)&&Number.isFinite(p.y)&&Number.isFinite(p.radius)&&p.radius>0))corrupt();
   if(d.pb.length)game.placementBlocks=d.pb;else delete game.placementBlocks;
  }
  if(d.om!==undefined){
   if(!old.publicTerrain||!Array.isArray(d.om)||d.om.length!==(old.deposits||[]).length)corrupt();
   if(d.om.length)game.oreMemory=d.om;else delete game.oreMemory;
  }
  if(d.rb!==undefined){
   if(!old.publicTerrain||!Array.isArray(d.rb))corrupt();
   if(d.rb.length)game.rememberedBuildings=d.rb;else delete game.rememberedBuildings;
  }
  if((d.om!==undefined||d.rb!==undefined||game.rememberedBuildings?.length&&(d.f!==undefined||d.fg!==undefined))&&!validFogMemory(game,true))corrupt();
  if (d.te !== undefined) {
    if (!Array.isArray(d.te) || d.te.length > 32) corrupt();
    if (d.te.length) game.technologies = d.te;
    else delete game.technologies;
  }
  if (d.r !== undefined) {
    if (!Array.isArray(d.r) || d.r.length !== 3 ||
        !d.r.every(v => Number.isSafeInteger(v) && v >= 0)) corrupt();
    [game.ore,game.pop,game.cap] = d.r;
  }
  return { ...previous, ...(d.pv===undefined?{}:{pause:d.pv}), players: d.p ?? previous.players, host: d.h ?? previous.host, game };
}

// The replay player receives one authorised offline block, never the live
// watcher or an order sender. Reuse the same bounded, personal delta decoder.
export function replayIndex(signal) {
  return request('/api/replay', {auth:token,signal});
}
export function replayManifest(round,signal) {
  return request('/api/replay?round='+encodeURIComponent(round),{auth:token,signal});
}
export async function replayBlock(manifest,part,signal) {
  const block=manifest.blocks[part];
  const body=await request('/api/replay?round='+encodeURIComponent(manifest.round)+'&chunk='+part,{auth:token,signal});
  if(!block||!Array.isArray(body)||body.length!==block.count||body.length>25) corrupt();
  if(manifest.version===2)return decodeArenaReplayBlock(manifest,block,body);
  let last=null;
  return body.map((f,i)=>{
    if(!f||typeof f!=='object'||('full' in f)===('delta' in f)) corrupt();
    const final=block.first+i===manifest.frames-1;
    if(!i&&!f.full || final&&!f.full) corrupt();
    const frame=f.full??applyDelta(last,i,f.delta,true,true,true);
    const g=frame?.game;
    if(!g||!validBaseSites(g)||frame.code!==''||frame.you!==manifest.you||frame.round!==manifest.round||
       frame.config?.map!==manifest.config.map||frame.phase!==(final?'over':'game')||!!g.over!==final||
       !Array.isArray(frame.players)||frame.players.length<2||frame.players.length>8||
       !Number.isSafeInteger(g.tick)||g.tick<0||g.tick>manifest.ticks||
       !Number.isSafeInteger(g.w)||g.w<1||g.w>178||g.h!==g.w||
       typeof g.fog!=='string'||g.fog.length!==g.w*g.h||/[^012]/.test(g.fog)||
       typeof g.terrain!=='string'||g.terrain.length!==g.w*g.h||/[^.#?]/.test(g.terrain)||
       !Array.isArray(g.entities)||!Array.isArray(g.events)||!Array.isArray(g.scores)||
       (f.full&&(!validElevation(g)||!validBuildBlocked(g)||!validFogMemory(g)))||(last&&(last.game.elevation!==g.elevation||last.game.publicTerrain!==g.publicTerrain))||
       (last&&(!final?g.tick!==last.game.tick+2:g.tick<last.game.tick||g.tick>last.game.tick+2))||
       (!final&&g.tick!==(block.first+i)*2)||(final&&g.tick!==manifest.ticks)) corrupt();
    last=frame;
    return frame;
  });
}

function arenaChapter(manifest,n){
  const chapters=manifest.arena.chapters;
  for(let i=chapters.length-1;i>=0;i--)if(chapters[i].frame<=n)return chapters[i];
  corrupt();
}
// No dereference into the live watcher: a seek decodes one self-contained
// combat block or small owner-only draft notes with no previous history.
export function decodeArenaReplayBlock(manifest,block,body){
  if(!block||!Array.isArray(body)||body.length!==block.count||body.length>25)corrupt();
  let last=null,was=0;
  const m=manifest.arena,times=m.times,expectedSeats=manifest.config.map==='arena-teams'?4:2;
  return body.map((f,i)=>{
    if(!f||typeof f!=='object')corrupt();
    const n=block.first+i,at=times[n],chapter=arenaChapter(manifest,n),mark=f.a;
    if(!Number.isSafeInteger(at)||!chapter||n>=manifest.frames)corrupt();
    if(f.full||f.delta){
      if(!!f.full===!!f.delta||(!f.full&&(!last||was!==chapter.fight))||chapter.kind!=='fight'||n===manifest.frames-1)corrupt();
      if(!!mark!==(n===chapter.end)||mark&&(!f.full||!['finish','stopped'].includes(mark.kind)||mark.fight!==chapter.fight||!Array.isArray(mark.wins)||mark.wins.length!==2||!mark.wins.every(v=>Number.isSafeInteger(v)&&v>=0&&v<=3)||Object.keys(mark).length!==3))corrupt();
      const frame=f.full??applyDelta(last,i,f.delta,true,true,true),g=frame?.game;
      const size=expectedSeats===4?33:25;
      if(!g||!validBuildBlocked(g)||!validFogMemory(g)||frame.code!==''||frame.you!==manifest.you||frame.round!==manifest.round+chapter.fight-1||frame.skirmish||
         frame.config?.objective!=='skirmish'||frame.config?.map!==manifest.config.map||frame.phase!==(g.over?'over':'game')||
         !!g.over!==(mark?.kind==='finish')||!Array.isArray(frame.players)||frame.players.length!==expectedSeats||
         !Number.isSafeInteger(g.tick)||g.tick<0||g.tick>500||at!==times[chapter.frame]+100*g.tick||
         g.w!==size||g.h!==size||g.elevation!==undefined||typeof g.fog!=='string'||g.fog.length!==size*size||/[^012]/.test(g.fog)||
         typeof g.terrain!=='string'||g.terrain.length!==size*size||/[^.#?]/.test(g.terrain)||
         !Array.isArray(g.entities)||!Array.isArray(g.events)||!Array.isArray(g.scores)||
         (last&&was===chapter.fight&&(!mark?g.tick!==last.game.tick+2:g.tick<last.game.tick||g.tick>last.game.tick+2)))corrupt();
      last=frame;was=chapter.fight;
      return {state:frame,mark};
    }
    last=null;
    if(!mark||mark.fight!==chapter.fight||!Array.isArray(mark.wins)||mark.wins.length!==2||
       !mark.wins.every(v=>Number.isSafeInteger(v)&&v>=0&&v<=3))corrupt();
    if(mark.kind==='result'){
      if(n!==manifest.frames-1||Object.keys(mark).length!==3||mark.wins.some((v,i)=>v!==m.wins[i]))corrupt();
    }else{
      if(chapter.kind!=='pick'||n===manifest.frames-1||!['pick','choice','pick-end'].includes(mark.kind)||
         (mark.kind==='pick')!==(n===chapter.frame)||(mark.kind==='pick-end')!==(n===chapter.end)||!Array.isArray(mark.roster)||mark.roster.length!==3||
         !['scout','pulse'].includes(mark.roster[0])||!['guard','interceptor'].includes(mark.roster[1])||mark.roster[2]!=='heavy'||
         !['keep','recon','line'].includes(mark.draft)||Object.keys(mark).length!==5||at-times[chapter.frame]>20000)corrupt();
    }
    return {state:null,mark};
  });
}

export function watch(onSnapshot, onStatus = () => {}) {
  const own = token;
  stopWatch?.();
  let stopped = false;
  let retry = null;
  let attempt = null;
  let backoff = 250;
  let lastStatus = null;

  function stop() {
    stopped = true;
    clearTimeout(retry);
    attempt?.abort();
    attempt = null;
    if (stopWatch === stop) stopWatch = null;
  }
  stopWatch = stop;

  function report(connected, message, kind) {
    if (stopped || (lastStatus && lastStatus[0] === connected && lastStatus[1] === message)) return;
    lastStatus = [connected, message];
    onStatus(connected, message, kind);
  }

  async function listen() {
    if (stopped) return;
    if (!own || own !== token) {
      report(false, 'Место в комнате не найдено. Войдите заново.', 'expired');
      stop();
      return;
    }
    const ctrl = new AbortController();
    attempt = ctrl;
    let watchdog;
    const touch = () => {
      clearTimeout(watchdog);
      watchdog = setTimeout(() => ctrl.abort(), streamTimeout);
    };
    touch();
    try {
      const params = options(own, ctrl.signal);
      params.headers.Accept = 'text/event-stream';
      params.headers['X-Contour-Heartbeat'] = '1';
      params.headers['X-Contour-Delta'] = '1';
      params.headers['X-Contour-Motion'] = '1';
      params.headers['X-Contour-Packed-Motion'] = '1';
      params.headers['X-Contour-Packed-Cells'] = '1';
      const response = await fetch('/api/events', params);
      if (!response.ok) await parseResponse(response);
      if (!response.body || !response.headers.get('Content-Type')?.startsWith('text/event-stream')) {
        throw new NetError('Сервер перестал присылать данные матча.');
      }

      const lease = response.headers.get('X-Contour-Lease');
      const metricBatch = response.headers.get('X-Contour-Metric-Batch') === '1';
      const deltas = response.headers.get('X-Contour-Delta') === '1';
      const motion = deltas && response.headers.get('X-Contour-Motion') === '1';
      const packedMotion = motion && response.headers.get('X-Contour-Packed-Motion') === '1';
      const packedCells = deltas && response.headers.get('X-Contour-Packed-Cells') === '1';
      let previous = null;
      let seq = 0;
      let lastPulse = performance.now();
      let pulseBusy = false;
      function pulse() {
        const now = performance.now();
        if (!lease || pulseBusy || now - lastPulse < pulseInterval) return;
        lastPulse = now;
        pulseBusy = true;
        const pulseParams = options(own, ctrl.signal);
        pulseParams.method = 'POST';
        pulseParams.headers['Content-Type'] = 'application/json';
        pulseParams.body = JSON.stringify(metricBatch ? { lease, metrics:takeMetrics(now) } : { lease, metric:takeMetric(now) });
        const localReceipt = observeLocalPulse(previous,pulseParams.body);
        fetch('/api/pulse', pulseParams)
          .then(reply => { if (reply.status !== 204) ctrl.abort(); else {const elapsed=performance.now()-now;delay(elapsed);observeLocalRTT(localReceipt,elapsed);} })
          .catch(() => ctrl.abort())
          .finally(() => { pulseBusy = false; });
      }

      const reader = response.body.getReader();
      const decode = decodeUTF8();
      let pending = '';
      for (;;) {
        const { done, value } = await reader.read();
        if (stopped || own !== token || attempt !== ctrl) return;
        if (done || ctrl.signal.aborted) break;
        touch();
        pulse();
        pending += decode.decode(value, { stream: true });
        let divider;
        while ((divider = pending.indexOf('\n\n')) !== -1) {
          if (stopped || own !== token || attempt !== ctrl || ctrl.signal.aborted) break;
          if (divider > maxFrame) throw new NetError('Не удалось прочитать данные матча.');
          const frame = pending.slice(0, divider);
          pending = pending.slice(divider + 2);
          const fullPrefix = 'event: snapshot\ndata: ';
          const diffPrefix = 'event: delta\ndata: ';
          const full = frame.startsWith(fullPrefix);
          let snap,payloadJSON;
          if (full) {
            payloadJSON=frame.slice(fullPrefix.length);
            snap = JSON.parse(payloadJSON);
            if (!snap || typeof snap.code !== 'string' || !Array.isArray(snap.players) ||
                !Number.isSafeInteger(snap.round) || snap.round < 0) {
              throw new NetError('Не удалось прочитать данные матча.');
            }
            revision(snap);
            if((snap.pause!==undefined&&!validPause(snap.pause))||!validBaseSites(snap.game)||!validElevation(snap.game)||!validBuildBlocked(snap.game)||!validFogMemory(snap.game))corrupt();
            if (olderView(snap) && previous && !olderView(previous)) continue;
            if (previous && snap.round === previous.round && revision(snap) === revision(previous) &&
                snap.game && previous.game && snap.game.tick < previous.game.tick) corrupt();
            seq = 1;
          } else if (frame.startsWith(diffPrefix)) {
            if (!deltas) corrupt();
            payloadJSON=frame.slice(diffPrefix.length);
            const patch = JSON.parse(payloadJSON);
            const version = patch?.v ?? 0;
            if (previous && Number.isSafeInteger(version) && version < revision(previous)) continue;
            snap = applyDelta(previous, seq, patch, motion, packedMotion, packedCells);
            seq = patch.seq;
          } else {
            // Comments (heartbeats) never change the baseline or sequence.
            continue;
          }
          previous = snap;
          if (olderView(snap)) continue;
          observeRound(snap);
          backoff = 250;
          report(true, '', 'connected');
          if (!stopped) {
            observeLocalSnapshot(snap,payloadJSON);
            reportSnapshot(snap, full, seq);
            onSnapshot(snap);
          }
        }
        if (pending.length > maxFrame) throw new NetError('Не удалось прочитать данные соединения с матчем.');
        if (stopped) return;
      }
    } catch (error) {
      if (stopped || own !== token) return;
      if (error.status === 401) {
        if (error.serverRejected) forgetRecovery(own);
        saveToken('');
        report(false, 'Место в комнате больше не зарезервировано. Войдите заново.', 'expired');
        stop();
        return;
      }
      if (error.status === 429) {
        report(false, error.message, 'limited');
      }
    } finally {
      clearTimeout(watchdog);
      ctrl.abort();
      if (attempt === ctrl) attempt = null;
    }
    if (stopped || own !== token) return;
    if (lastStatus?.[0] !== false || !lastStatus[1]) {
      report(false, 'Связь потеряна. Переподключаемся…', 'reconnecting');
    }
    retry = setTimeout(listen, backoff + Math.floor(Math.random() * 120));
    backoff = Math.min(3500, backoff * 2);
  }

  queueMicrotask(listen);
  return stop;
}
