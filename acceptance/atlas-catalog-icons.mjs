// Real current JS markup/handler witness, against exact CLI JSON. Not pixels.
import assert from 'node:assert/strict';
import {readFileSync,statSync,existsSync} from 'node:fs';
import {dirname,join} from 'node:path';
import {fileURLToPath} from 'node:url';
import vm from 'node:vm';
import {atlasCatalogMatches,atlasSections} from '../web/atlas-nav.js';
const root=join(dirname(fileURLToPath(import.meta.url)),'..');
const data=JSON.parse(readFileSync(process.argv[2],'utf8'));
const entries=new Map(data.entries.map(x=>[x.id,x])),factions=new Map(data.factions.map(x=>[x.id,x])),modes=new Map(data.modes.map(x=>[x.id,x]));
const research=data.entries.filter(x=>x.category==='research');
assert.equal(research.length,17);assert.equal(factions.size,4);
const js=readFileSync(join(root,'web/encyclopedia.js'),'utf8'),css=readFileSync(join(root,'web/encyclopedia.css'),'utf8');
const media=readFileSync(join(root,'web/atlas-media.js'),'utf8'),visual=readFileSync(join(root,'web/faction-visual.js'),'utf8');
function between(a,b){const i=js.indexOf(a),j=js.indexOf(b,i);assert(i>=0&&j>i,[a,b]);return js.slice(i,j);}
class Node{
 constructor(tag){this.tagName=tag.toUpperCase();this.dataset={};this.attributes={};this.children=[];this._text='';this._html='';this.className='';this.listeners={};this.value='';this.scrollTop=0;this.style={setProperty(k,v){this[k]=v}};this.classList={contains:c=>this.className.split(/\s+/).includes(c),add:(...cs)=>{this.className=[...new Set([...this.className.split(/\s+/).filter(Boolean),...cs])].join(' ')},remove:c=>{this.className=this.className.split(/\s+/).filter(x=>x!==c).join(' ')},toggle:(c,on)=>{let want=on===undefined?!this.classList.contains(c):on;want?this.classList.add(c):this.classList.remove(c);return want}}}
 set textContent(t){this._text=String(t);this._html='';this.children=[]}
 get textContent(){return this._text+this.children.map(x=>typeof x==='string'?x:x.textContent).join('')}
 set innerHTML(t){this._html=t;this._text='';this.children=[]}
 get innerHTML(){return this._html}
 append(...nodes){for(const x of nodes){if(x?.tagName==='#FRAGMENT')this.append(...x.children);else this.children.push(x)}}
 prepend(...nodes){this.children.unshift(...nodes)}
 replaceChildren(...nodes){this._text='';this._html='';this.children=[];this.append(...nodes)}
 insertBefore(a,b){const i=this.children.indexOf(b);assert(i>=0);this.children.splice(i,0,a)}
 setAttribute(k,v){this.attributes[k]=String(v)}
 getAttribute(k){return this.attributes[k]??null}
 removeAttribute(k){delete this.attributes[k]}
 addEventListener(k,f){(this.listeners[k]??=[]).push(f)}
 emit(k,event={}){for(const f of this.listeners[k]||[])f({preventDefault(){},...event})}
 focus(){} select(){} scrollIntoView(){}
 contains(n){return n===this||this.all(x=>x===n).length>0}
 get lastElementChild(){return this.children.filter(x=>x instanceof Node).at(-1)||null}
 get childElementCount(){return this.children.filter(x=>x instanceof Node).length}
 all(predicate){let hits=[];for(const x of this.children)if(x instanceof Node){if(predicate(x))hits.push(x);hits.push(...x.all(predicate));}return hits}
 querySelector(q){return this.all(x=>q.startsWith('.')?x.classList.contains(q.slice(1)):x.tagName===q.toUpperCase())[0]||null}
 createTHead(){const x=new Node('thead');this.append(x);return x}
 createTBody(){const x=new Node('tbody');this.append(x);return x}
 insertRow(){const x=new Node('tr');this.append(x);return x}
}
class Img extends Node{constructor(){super('img')}}
class Opt extends Node{constructor(label,value){super('option');this.textContent=label;this.value=value}}
const detail=new Node('article'),catalog=new Node('nav'),query=new Node('input'),category=new Node('select'),count=new Node('span'),body=new Node('body');
category.value='all';
const document={body,createElement:t=>new Node(t),createElementNS:(_,t)=>new Node(t),createTextNode:t=>String(t),createDocumentFragment:()=>new Node('#fragment'),getElementById:id=>id==='count'?count:id==='race-catalog'?catalog:null};
const ctx=vm.createContext({atlasCatalogMatches,atlasSections,decorateCatalogCard:a=>a,document,Image:Img,Option:Opt,URLSearchParams,entries,factions,modes,data,Intl,detail,catalog,query,category,front:true,captions:{},location:{hash:''},route:{},searchIndex:[],byId:id=>document.getElementById(id),history:{state:null,replaceState(next,_,hash){this.state=next;if(hash)ctx.location.hash=hash}}});
const treePath=join(root,'web/atlas-tree.js');
if(js.includes('atlas-tree.js'))assert(existsSync(treePath),'tree module missing');
const treeModule=existsSync(treePath)?readFileSync(treePath,'utf8').replace(/\bexport /g,''):'';
vm.runInContext(treeModule+visual.replace(/\bexport /g,'')+media.replace('export const atlasMedia','const atlasMedia')+
 between('const labels=', 'let data, entries')+between('function raceCopy(', 'function href(')+between('function href(', '// Display only.')+
 between('const visibleUnitStats','function showStats')+between('function photo(', "if('scrollRestoration'")+between('function intro(', 'function highlights(')+
 between('function compareEntry(', '// Navigation is real document flow.')+between('function techLinks(', 'function compareEntry(')+between('function catalogCard(', 'function renderCatalog('),ctx);
vm.runInContext(between('searchIndex=data.entries.map(entry=>', "byId('version')"),ctx);
const run=(text)=>vm.runInContext(text,ctx);
const glyphIds=n=>[...(n.dataset.atlasResearch?[n]:[]),...n.all(x=>!!x.dataset.atlasResearch)].map(x=>x.dataset.atlasResearch);
const logoIds=n=>[...(n.dataset.atlasLogo?[n]:[]),...n.all(x=>!!x.dataset.atlasLogo)].map(x=>x.dataset.atlasLogo);
const one=(n,cls)=>{const a=n.all(x=>x.classList.contains(cls));assert(a.length>0,cls);return a[0]};
const iconSelector=/\.(atlas-race-logo|atlas-research-glyph)\[data-atlas-(logo|research)="([^"]+)"\]\{background-image:url\("\.\/(assets\/(?:atlas\/catalog-icons\/logo-[a-z]+\.svg|research-icons\/[a-z0-9_-]+\.webp))"\)\}/g;
const cssMap=new Map([...css.matchAll(iconSelector)].map(m=>[m[3],m[4]]));
assert.equal(cssMap.size,21);
assert.deepEqual([...cssMap.keys()].sort(),[...factions.keys(),...research.map(e=>e.id)].sort());
assert.equal(new Set(cssMap.values()).size,21);for(const path of cssMap.values())assert(statSync(join(root,'web',path)).isFile());
const index=run('atlasMedia');assert.equal(Object.keys(index).length,71);assert.equal(new Set(Object.values(index).map(x=>x.poster)).size,70);
assert.equal(index["bastion:carrier"].poster,index["bastion:bastion_carrier"].poster);
for(const f of factions.values()){
 ctx.f=f;ctx.route={faction:f};
 assert.deepEqual(logoIds(run('factionLink(f)')),[f.id]);
 const h=run('intro(null,f).head');assert(logoIds(h).includes(f.id));
}
assert.deepEqual(logoIds(run('factionDeck()')).sort(),[...factions.keys()].sort());
// Detail hero keeps cinematic art; all ten approved evolution IDs now have
// real posters, including the shared carrier. Legacy atlas bitmap fallback
// remains available without replacing the newly approved cinematic hero.
let heroCount=0,legacyCount=0,supersededCount=0;
for(const e of data.entries){
 ctx.e=e;ctx.route={item:e,faction:factions.get(e.faction)};
 const h=run('intro(e,factions.get(e.faction)).head');
 if(index[e.id]?.poster){const im=one(h,'hero-poster');assert.equal(im.src,index[e.id].poster);heroCount++;}
 if(e.category==='research'){
  assert.deepEqual(glyphIds(run('portrait(e)')),[e.id]);
  assert(glyphIds(one(h,'atlas-research-role')).includes(e.id));
  const old=run('hullPortrait(e.key,e.faction,isEvolution(e)?e.key:undefined)');
  if(old&&index[e.id]?.poster){assert(one(h,'hero-poster'));supersededCount++;}
  if(!index[e.id]?.poster){const large=one(h,'hero-research-art');assert.equal(large.src,run('atlasResearchArt')[e.id]);assert.equal(large.dataset.atlasResearch,e.id);legacyCount++;}
 }
}
assert.equal(heroCount,71);assert.equal(supersededCount,4);assert.equal(legacyCount,7);
const masters=run('atlasResearchArt'),objects=run('atlasObjectIcon');
assert.deepEqual(Object.keys(masters).sort(),research.map(e=>e.id).sort());for(const src of Object.values(masters))assert(statSync(join(root,'web',src)).isFile());
for(const [id,src] of Object.entries(objects)){assert(entries.has(id));assert(statSync(join(root,'web',src)).isFile());ctx.e=entries.get(id);const icon=one(run('portrait(e)'),'atlas-object-icon');assert.equal(icon.src,src);}
// Every canonical compact subject must be recognizable in search, requirements,
// comparison and the tree; a race emblem is not a unit/building portrait.
for(const e of data.entries){
 ctx.e=e;const icon=run('portrait(e)');
 assert.equal(logoIds(icon).length,0,e.id+' incorrectly replaced by race mark');
 assert(icon.innerHTML.includes('fc-portrait')||icon.innerHTML.includes('<svg')||icon.all(x=>x.tagName==='IMG').length||glyphIds(icon).length,e.id+' missing subject portrait');
}

// Actual compare filter and click handler: all 17 research entries in both
// columns across pairwise choices. Match existing names and stable IDs.
for(let i=0;i<research.length;i++){
 const a=research[i],b=research[(i+1)%research.length];ctx.e=a;ctx.route={item:a,faction:factions.get(a.faction)};
 detail.replaceChildren();run('compareEntry(e)');
 const s=detail.all(x=>x.tagName==='INPUT')[0];s.value=b.name;s.emit('input');
 const opts=detail.all(x=>x.classList.contains('compare-option'));const selected=opts.find(o=>glyphIds(o).includes(b.id));assert(selected,b.id);
 assert.deepEqual(glyphIds(selected),[b.id]);selected.emit('click');
 const headers=detail.all(x=>x.tagName==='TH'&&x.scope==='col');
 assert.deepEqual(headers.flatMap(glyphIds),[a.id,b.id]);
 assert(detail.textContent.includes(a.name)&&detail.textContent.includes(b.name));
}
// Full existing technology tree and overview are executed, select each
// actual research node and inspect its stable glyph and card link.
for(const f of factions.values()){
 ctx.f=f;ctx.route={faction:f,tree:true};detail.replaceChildren();run('techTree(f)');
 for(const e of research.filter(x=>x.faction===f.id)){
  const tree=detail.all(x=>x.classList.contains('atlas-tree-node')&&x.dataset.id===e.id);
  assert(tree.length);tree[0].emit('click');
  const ov=detail.all(x=>x.classList.contains('atlas-overview-node')&&x.dataset.id===e.id);
  assert(ov.length);for(const n of [...tree,...ov])assert.deepEqual(glyphIds(n),[e.id]);
  const selected=one(detail,'atlas-tree-focus-picture');
  if(index[e.id]?.poster)assert.equal(one(selected,'atlas-tree-cinematic').src,index[e.id].poster);else assert.deepEqual(glyphIds(selected),[e.id]);
  const link=one(detail,'tree-open');assert.equal(new URLSearchParams(link.href.slice(1)).get('entry'),e.id);
  assert.equal(new URLSearchParams(ctx.location.hash.slice(1)).get('node'),e.id);
 }
}
// Real catalog renderer: research list all stable IDs; All search preserves
// both carrier IDs and preserves all/faction scope independently of owner.
ctx.route={};query.value='';category.value='research';run("renderCatalogueSections(atlasCatalogMatches(searchIndex,{scope:route.faction?.id||'',query:query.value,category:category.value}))");
assert.deepEqual(glyphIds(catalog).sort(),research.map(e=>e.id).sort());
for(const e of research){const card=catalog.all(x=>x.dataset.entry===e.id)[0];assert(card,e.id);const large=one(card,'atlas-research-large');assert.equal(large.src,masters[e.id]);assert(!card.all(x=>x.classList.contains('race-catalog-role')&&x.textContent===e.role&&['Исследование','Эволюция'].includes(e.role)).length,e.id+' repeated category');}
category.value='all';query.value='Носитель';ctx.route={};run("renderCatalogueSections(atlasCatalogMatches(searchIndex,{scope:route.faction?.id||'',query:query.value,category:category.value}))");
assert(catalog.all(x=>x.href&&new URLSearchParams(x.href.slice(1)).get('entry')==='bastion:bastion_carrier').length===1);
assert(glyphIds(catalog).includes('bastion:carrier'));assert.equal(ctx.route.faction,undefined);
ctx.route={faction:factions.get('prism')};category.value='research';query.value='Дальний дозор';run("renderCatalogueSections(atlasCatalogMatches(searchIndex,{scope:route.faction?.id||'',query:query.value,category:category.value}))");
assert.deepEqual(glyphIds(catalog),['prism:deep_sight']);assert.equal(ctx.route.faction.id,'prism');
assert(css.includes('body[data-house=bastion] .ostov-intro .chapter-crest{display:none}'));
console.log('PASS 4 stable faction logos; 17 stable research glyphs, actual detail/compare/filter/tree and overview clicks; 71 cinematic hero IDs/70 distinct posters, '+supersededCount+' previous fallback sprites remain available but no longer displace approved evolution art; all 21 CSS assets exist. DOM witness only, no browser pixels.');
