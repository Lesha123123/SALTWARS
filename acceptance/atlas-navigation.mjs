// Exercise the actual live atlas functions, route handlers and canonical data
// in a deterministic DOM/history witness, not a mirrored navigation algorithm.
// This is explicitly NOT a real browser/pixel/layout acceptance test.
import assert from 'node:assert/strict';
import {readFileSync,existsSync} from 'node:fs';
import {fileURLToPath} from 'node:url';
import {join,dirname} from 'node:path';
import vm from 'node:vm';
const root=join(dirname(fileURLToPath(import.meta.url)),'..');
const canonical=JSON.parse(readFileSync(process.argv[2],'utf8'));
const web=n=>readFileSync(join(root,'web',n),'utf8');
const strip=s=>s.replace(/^\s*import[^\n]+\n/gm,'').replace(/\bexport\s+/g,'');
const handlers={};const frames=[];const pos={
 'race-overview':120,'race-features':790,'race-catalog':1010,'race-units':1080,
 'race-buildings':1800,'race-research':2560,'race-other':3340,'race-modes':3850,'race-maps':4260,
};
const match=(el,selector)=>{
 for(const raw of selector.split(',')){
  const q=raw.trim();if(!q)continue;
  if(q.startsWith('.')){if(el.classList.contains(q.slice(1)))return true;continue;}
  if(q.startsWith('#')){if(el.id===q.slice(1))return true;continue;}
  const has=q.match(/^([a-z-]+)?\[([^\]=^]+)(?:([\^]?=)"([^"]*)")?\]$/i);
  if(has){
   if(has[1]&&el.tagName!==has[1].toUpperCase())continue;
   const v=el.getAttribute(has[2]);
   if(has[3]==='^='?v?.startsWith(has[4]):has[3]==='='?v===has[4]:v!==null)return true;
   continue;
  }
  if(el.tagName===q.toUpperCase())return true;
 }
 return false;
};
class N {
 constructor(tag){
  this.tagName=tag.toUpperCase();this.childNodes=[];this.parentNode=null;this.dataset={};this.attrs={};
  this.listeners={};this._text='';this._html='';this.className='';this.id='';this.value='';this.hidden=false;
  this.scrollTop=0;this.style={setProperty(k,v){this[k]=v}};
  this.classList={contains:c=>this.className.split(/\s+/).includes(c),add:(...cs)=>{this.className=[...new Set([...this.className.split(/\s+/).filter(Boolean),...cs])].join(' ')},remove:(...cs)=>{this.className=this.className.split(/\s+/).filter(x=>!cs.includes(x)).join(' ')},toggle:(c,v)=>{let b=v??!this.classList.contains(c);b?this.classList.add(c):this.classList.remove(c);return b}};
 }
 get children(){return this.childNodes.filter(x=>x instanceof N)}
 get childElementCount(){return this.children.length}
 get firstElementChild(){return this.children[0]||null}
 get lastElementChild(){return this.children.at(-1)||null}
 get options(){return this.children}
 get textContent(){return this._text+this.childNodes.map(x=>x instanceof N?x.textContent:String(x)).join('')}
 set textContent(x){this._text=String(x);this._html='';this.childNodes=[]}
 get innerHTML(){return this._html}
 set innerHTML(x){this._html=String(x);this._text='';this.childNodes=[]}
 get hash(){return this.href?.startsWith('#')?this.href:''}
 append(...xs){for(const x of xs){if(x?.tagName==='#FRAGMENT')this.append(...x.childNodes);else{if(x instanceof N)x.parentNode=this;this.childNodes.push(x);}}}
 prepend(...xs){for(const x of xs)if(x instanceof N)x.parentNode=this;this.childNodes.unshift(...xs)}
 replaceChildren(...xs){this._text='';this._html='';this.childNodes=[];this.append(...xs)}
 remove(){const p=this.parentNode;if(p)p.childNodes=p.childNodes.filter(x=>x!==this)}
 insertBefore(a,b){let i=this.childNodes.indexOf(b);assert(i>=0);a.parentNode=this;this.childNodes.splice(i,0,a)}
 setAttribute(k,v){this.attrs[k]=String(v);if(k==='id')this.id=String(v);if(k==='href')this.href=String(v);if(k==='class')this.className=String(v);if(k.startsWith('data-'))this.dataset[k.slice(5).replace(/-([a-z])/g,(_,c)=>c.toUpperCase())]=String(v)}
 hasAttribute(k){return this.getAttribute(k)!==null}
 getAttribute(k){if(k==='href')return this.href??null;if(k==='id')return this.id||null;if(k==='class')return this.className||null;if(k.startsWith('data-'))return this.dataset[k.slice(5).replace(/-([a-z])/g,(_,c)=>c.toUpperCase())]??null;return this.attrs[k]??null}
 removeAttribute(k){delete this.attrs[k];if(k.startsWith('data-'))delete this.dataset[k.slice(5).replace(/-([a-z])/g,(_,c)=>c.toUpperCase())];if(k==='href')delete this.href}
 toggleAttribute(k,v){if(v??!this.hasAttribute(k)){this.setAttribute(k,'');return true;}this.removeAttribute(k);return false;}
 addEventListener(k,f){(this.listeners[k]??=[]).push(f)}
 emit(k,event={}){const e={target:this,preventDefault(){this.defaultPrevented=true},stopPropagation(){},...event};for(const f of this.listeners[k]||[])f(e);return e}
 click(){this.emit('click');if(this.tagName==='A')emitDocument('click',{target:this});}
 focus(){document.activeElement=this}
 select(){}
 contains(x){return x===this||this.querySelectorAll('*').includes(x)}
 querySelectorAll(q){const out=[];for(const x of this.children){if(q==='*'||match(x,q))out.push(x);out.push(...x.querySelectorAll(q));}return out;}
 querySelector(q){return this.querySelectorAll(q)[0]||null}
 closest(q){for(let x=this;x;x=x.parentNode)if(match(x,q))return x;return null}
 getBoundingClientRect(){const top=this.id==='tools'?0:(pos[this.id]??pos[this.parentNode?.id]??100)-window.scrollY;return {top,bottom:top+120,left:0,right:1100,width:1100,height:this.id==='tools'?58:120};}
 scrollIntoView(){if(this.id in pos)window.scrollTo({top:pos[this.id]-70})}
 createTHead(){const x=new N('thead');this.append(x);return x}
 createTBody(){const x=new N('tbody');this.append(x);return x}
 insertRow(){const x=new N('tr');this.append(x);return x}
}
class Img extends N{constructor(){super('img')}}
class Opt extends N{constructor(label,value){super('option');this.textContent=label;this.value=value}}
const html=new N('html'),body=new N('body');html.append(body);html.scrollHeight=8000;
const document={documentElement:html,body,activeElement:null,createElement:t=>new N(t),createElementNS:(_,t)=>new N(t),createTextNode:String,createDocumentFragment:()=>new N('#fragment'),getElementById:id=>body.querySelector('#'+id),addEventListener(k,f){(handlers['d:'+k]??=[]).push(f)}};
function emitDocument(k,event){const e={preventDefault(){this.defaultPrevented=true},...event};for(const f of handlers['d:'+k]||[])f(e)}
const window={
 scrollY:0,innerHeight:768,addEventListener(k,f){(handlers['w:'+k]??=[]).push(f)},
 scrollTo(a,b){this.scrollY=typeof a==='object'?(a.top||0):(b||0);for(const f of handlers['w:scroll']||[])f({})},
 close(){},
};
const location={hash:'',search:''};let slots=[{hash:'',state:null}],slot=0;
const history={
 scrollRestoration:'auto',get state(){return slots[slot].state},
 pushState(state,_,hash){slots=slots.slice(0,slot+1);slots.push({hash,state:structuredClone(state)});slot++;location.hash=hash;},
 replaceState(state,_,hash){const h=hash??location.hash;slots[slot]={hash:h,state:structuredClone(state)};location.hash=h;},
 go(n){if(slot+n<0||slot+n>=slots.length)return;slot+=n;location.hash=slots[slot].hash;for(const k of ['popstate','hashchange'])for(const f of handlers['w:'+k]||[])f({});},
};
const frame=(f)=>{frames.push(f);return frames.length};
async function flush(){for(let i=0;i<8;i++){await Promise.resolve();while(frames.length){const fn=frames.shift();fn();}}}
function el(tag,id,parent=body){const x=new N(tag);x.id=id;parent.append(x);return x}
const brand=el('a','brand');brand.href='/';el('a','lobby-link').href='/';el('span','static-note');el('button','close-book');el('span','room-context');el('span','version');
const status=el('section','status'),atlas=el('div','atlas');atlas.hidden=true;
const tools=el('section','tools',atlas);const factions=el('nav','factions',tools);el('nav','atlas-views',tools);
const workspace=el('div','workspace',atlas),side=el('aside','atlas-sidebar',workspace);
el('span','count',side);const query=el('input','query',side),category=el('select','category',side);
for(const id of ['all','unit','building','research','other'])category.append(new Opt(id,id));category.value='all';el('button','reset-search',side);const outline=el('nav','catalog',side);
const detail=el('article','detail',workspace);
const context=vm.createContext({
 document,window,history,location,Image:Img,Option:Opt,URLSearchParams,Intl,Map,Set,Array,Object,console,structuredClone,
 performance:{now:()=>Date.now()},requestAnimationFrame:frame,cancelAnimationFrame(){},queueMicrotask,
 setTimeout(){},clearTimeout(){},matchMedia:()=>({matches:false}),fetch:async()=>({ok:true,json:async()=>canonical}),
});
const lore=strip(web('lore.js')),visual=strip(web('faction-visual.js')),media=strip(web('atlas-media.js')),nav=strip(web('atlas-nav.js')),scene=strip(web('atlas-scene.js'));
const tree=existsSync(join(root,'web/atlas-tree.js'))?strip(web('atlas-tree.js')):'';
vm.runInContext('const lite=false;\n'+lore+'\n'+visual+'\n'+media.replace('const atlasMedia','const originalAtlasMedia')+'\n'+nav+'\n'+scene+'\n'+tree+'\n'+strip(web('encyclopedia.js')),context);
const run=(s)=>vm.runInContext(s,context);
const section=(id)=>document.getElementById(id);
const byClass=(cls,parent=detail)=>parent.querySelectorAll('.'+cls);
const entryCard=id=>byClass('race-catalog-card').find(a=>a.dataset.entry===id);
const choose=id=>factions.children.find(a=>a.dataset.house===id).click();
const view=id=>document.getElementById('atlas-views').children.find(a=>a.dataset.atlasView===id).click();
const findSection=id=>outline.children.find(b=>b.dataset.section===id);
const setQuery=async(q)=>{query.value=q;query.emit('input');await flush();};
const setCategory=async(c)=>{category.value=c;category.emit('change');await flush();};
await flush();assert.equal(atlas.hidden,false,status.textContent);
assert.equal(factions.children.length,5);
assert.equal(byClass('race-catalog-card').length,canonical.entries.length);
assert.equal(byClass('dossier-tile').length,4);
// Every faction, all categories and sticky outline actions.
for(const f of canonical.factions){
 choose(f.id);await flush();assert.equal(run('route.faction.id'),f.id);
 assert.equal(byClass('race-feature-card').length,3,f.id);
 const features=section('race-features'),group=section('race-catalog');
 assert(features&&group);assert(detail.children.indexOf(features)<detail.children.indexOf(group));
 assert.equal(byClass('race-catalog-card').length,canonical.entries.filter(x=>x.faction===f.id).length);
 for(const [cat,id] of [['unit','race-units'],['building','race-buildings'],['research','race-research']]){
  findSection(id).click();await flush();assert.equal(window.scrollY,pos[id]-70,f.id+': scroll target '+id);
  assert.equal(findSection(id).getAttribute('aria-current'),'location',f.id+' '+id+' active='+run('activeSection')+' all='+outline.children.map(x=>x.dataset.section+':'+x.getAttribute('aria-current')).join(','));
  await setCategory(cat);
  assert.equal(byClass('race-catalog-card').length,canonical.entries.filter(x=>x.faction===f.id&&x.category===cat).length);
  assert.equal(window.scrollY,pos[id]-70);
 }
 document.getElementById('reset-search').click();await flush();
 assert.equal(category.value,'all');assert.equal(byClass('race-catalog-card').length,canonical.entries.filter(x=>x.faction===f.id).length);
 assert(!byClass('chapter-index').length);
}
// All races search, real card click, back, exact saved y/filters and new query.
choose('');await flush();await setQuery('Трутень');await setCategory('unit');
const nurse=entryCard('bastion:nurse');assert(nurse);
window.scrollTo({top:1234});await flush();nurse.click();await flush();
assert.equal(run('route.item.id'),'bastion:nurse');
assert.equal(run('route.faction'),undefined);
assert.equal(query.value,'Трутень');assert.equal(category.value,'unit');
byClass('back-catalog')[0].click();await flush();
assert.equal(run('route.item'),undefined);assert.equal(run('route.faction'),undefined);
assert.equal(query.value,'Трутень');assert.equal(category.value,'unit');assert.equal(window.scrollY,1234);
assert(entryCard('bastion:nurse'));assert.equal(document.activeElement.dataset.entry,'bastion:nurse');
history.go(1);await flush();assert.equal(run('route.item.id'),'bastion:nurse');
history.go(-1);await flush();assert.equal(window.scrollY,1234);assert.equal(query.value,'Трутень');assert.equal(category.value,'unit');
await setQuery('Стриж');assert(entryCard('drift:scout'));assert.equal(run('route.faction'),undefined);
assert.equal(window.scrollY,pos['race-units']-70,'new search after restored deep scroll reveals results');
// A new search while reading maps below the catalogue must not leave its
// results off-screen. Stays in All, preserves the search input and history.
document.getElementById('reset-search').click();await flush();
window.scrollTo({top:pos['race-maps']-70});await flush();query.focus();
const searchSlot=slot;
await setQuery('Трутень');assert(entryCard('bastion:nurse'));assert.equal(run('route.faction'),undefined);
assert.equal(window.scrollY,pos['race-catalog']-70);
assert.equal(document.activeElement,query);assert.equal(slot,searchSlot);
document.getElementById('reset-search').click();await flush();assert.equal(query.value,'');assert.equal(category.value,'all');
// Scope after explicit race switches/filtered card and cross-faction deep links.
choose('forge');await flush();const fold=section('race-features').querySelector('details');fold.open=true;emitDocument('toggle',{target:fold});
await setCategory('building');
window.scrollTo({top:1912});await flush();entryCard('forge:yard').click();await flush();
assert.equal(run('route.faction.id'),'forge');byClass('back-catalog')[0].click();await flush();
assert.equal(window.scrollY,1912);assert.equal(category.value,'building');assert.equal(section('race-features').querySelector('details').open,true);
view('tree');await flush();assert.equal(run('route.tree'),true);choose('drift');await flush();assert.equal(run('route.faction.id'),'drift');assert.equal(run('route.tree'),true);
view('compare');await flush();assert.equal(run('route.compare'),true);
const first=document.getElementById('compare-base');first.value='Стриж';first.emit('input');await flush();
first.emit('keydown',{key:'ArrowDown'});first.emit('keydown',{key:'Enter'});await flush();
assert.equal(run('route.node'),'drift:scout');assert.equal(byClass('comparison').length,1);
const second=document.getElementById('compare-pick');second.value='Искра';second.emit('input');await flush();
second.emit('keydown',{key:'ArrowDown'});second.emit('keydown',{key:'Enter'});await flush();
assert(detail.textContent.includes('Стриж')&&detail.textContent.includes('Искра'));assert(detail.querySelector('table'));
view('catalog');await flush();assert.equal(run('route.compare'),false);
assert.equal(run('route.faction.id'),'drift');assert.equal(byClass('race-catalog-card').length,canonical.entries.filter(e=>e.faction==='drift').length);
// Fresh legacy entry, deleted entry fallback and explicit all scope.
history.pushState({},'','#entry=bastion%3Anurse');run('route={};updateRoute(false, null)');await flush();
assert.equal(run('route.item.id'),'bastion:nurse');assert.equal(run('route.faction'),undefined);
history.pushState({},'','#entry=removed&scope=bastion');run('route={};updateRoute(false, null)');await flush();
assert.equal(run('route.removed'),true);assert.equal(run('route.faction.id'),'bastion');assert(section('race-catalog'));
console.log('PASS actual navigation/DOM witness: all 4 races, 12 section jumps, category/filter reset, all-race Трутень→Back (scope, focus, query, cat, forward/back, open folds and scroll), new search above/below results, faction-specific back, tree race switch, independent comparison keyboard selection, legacy/deleted links. Pixel/sticky layout NOT tested by this DOM witness.');
