// Actual rendering functions against the authoritative current game export.
// A tiny deterministic DOM witness verifies structure/content, not pixels.
import assert from 'node:assert/strict';
import {readFileSync,statSync} from 'node:fs';
import {fileURLToPath} from 'node:url';
import {dirname,join} from 'node:path';
import vm from 'node:vm';
const root=join(dirname(fileURLToPath(import.meta.url)),'..');
const canonical=JSON.parse(readFileSync(process.argv[2],'utf8'));
const js=readFileSync(join(root,'web/encyclopedia.js'),'utf8'),css=readFileSync(join(root,'web/encyclopedia.css'),'utf8');
const media=readFileSync(join(root,'web/atlas-media.js'),'utf8');
const entries=new Map(canonical.entries.map(e=>[e.id,e])),factions=new Map(canonical.factions.map(f=>[f.id,f]));
assert.equal(entries.size,78);assert.equal(factions.size,4);
class DOMNode{
 constructor(tag){this.tagName=tag.toUpperCase();this.children=[];this.dataset={};this.attributes={};this.className='';this._text='';}
 set textContent(value){this._text=String(value);this.children=[];}
 get textContent(){return this._text+this.children.map(x=>typeof x==='string'?x:x.textContent).join('');}
 setAttribute(k,v){this.attributes[k]=String(v);}
 append(...nodes){this.children.push(...nodes);}
 replaceChildren(...nodes){this._text='';this.children=nodes;}
 get childElementCount(){return this.children.filter(n=>n instanceof DOMNode).length;}
}
class DOMImage extends DOMNode{constructor(){super('img');}}
const document={createElement:tag=>new DOMNode(tag),getElementById:()=>null};
const ctx=vm.createContext({document,Image:DOMImage,URLSearchParams,entries,factions,location:{hash:''},route:{faction:factions.get('bastion')},history:{state:null,replaceState(next,_,hash){this.state=next;if(hash)ctx.location.hash=hash;}},data:canonical,Intl,labels:{building:'Постройка'}});
function between(a,b){const i=js.indexOf(a),j=js.indexOf(b,i);assert(i>=0&&j>i,[a,b]);return js.slice(i,j);}
vm.runInContext(between('function photo(', 'function sourceLink(')+between('function raceCopy(', 'const plurals=')+between('const make=', 'const fragment=')+between('function href(', 'const isEvolution')+between('function entryLink(', '// Display only.')+between('function playerText(', 'function publicRole(')+between('function publicRole(', 'function publicDescription(')+between('function publicDescription(', 'function publicAvailability(')+media.replace('export const atlasMedia','const atlasMedia')+between('const ostovFirstSentence=', 'function coverImage('),ctx);
const stage=vm.runInContext("ostovChapter(make('header','dossier ostov-intro'))",ctx);
assert.equal(stage.tagName,'SECTION');assert.equal(stage.children[0].className,'dossier ostov-intro');
assert.equal(stage.children[1].textContent,'Постройки');
const grid=stage.children[2];assert.equal(grid.tagName,'NAV');assert.equal(grid.children.length,3);
const index=vm.runInContext('atlasMedia',ctx);assert.equal(Object.keys(index).length,71);assert.equal(new Set(Object.values(index).map(x=>x.poster)).size,70);
for(const [i,key] of ['hq','yard','depot'].entries()){
 const id='bastion:'+key,e=entries.get(id),card=grid.children[i];
 assert.equal(card.tagName,'A');assert.equal(card.dataset.specimen,key);assert.equal(card.dataset.open,'');
 const query=new URLSearchParams(card.href.slice(1));assert.equal(query.get('entry'),id);assert.equal(query.get('scope'),'bastion');
 ctx.location.hash=card.href;assert.equal(vm.runInContext('parseRoute().item.id',ctx),id);assert.equal(vm.runInContext('parseRoute().faction.id',ctx),'bastion');
 const [surface,...tissue]=card.children;assert.equal(surface.className,'ostov-surface');assert.equal(tissue.length,3);assert(tissue.every(x=>x.attributes['aria-hidden']==='true'));
 const [picture,caption]=surface.children;const im=picture.children[0];assert.equal(im.tagName,'IMG');assert.equal(im.src,index[id].poster);assert(statSync(join(root,'web',im.src)).isFile());
 assert.equal(caption.children[0].children[1].textContent,e.role);assert.equal(caption.children[1].textContent,e.name);assert.equal(caption.children[3].textContent,e.desc.match(/^[^.!?]+[.!?]?/)[0].trim());
 if(i===0)assert.equal(im.fetchPriority,'high');else assert.equal(im.loading,'lazy');
}
// All card links preserve the existing race scope/deleted-entry route behavior;
// no duplicate records or mobile-specific copy. Guard the real dispatch point.
assert(js.includes("if(isLanding()&&faction)")&&js.includes("stage.append(ostovChapter(head))")&&js.includes("else stage=createRaceScene"));
assert(js.includes("atlasCatalogMatches(searchIndex,{scope:route.faction?.id||'',query:query.value,category:category.value})"));
assert(js.includes('compareEntry(x,results,true)')&&js.includes('techTree(faction,route.node)')&&js.includes('fetch(catalogURL)'));
const missing=entries.get('bastion:yard');entries.delete('bastion:yard');
assert.equal(vm.runInContext("ostovChapter(make('header')).children[2].childElementCount",ctx),2);entries.set(missing.id,missing);
const sceneCSS=readFileSync(join(root,'web/atlas-scene.css'),'utf8');
const themeAssets=[...(css+sceneCSS).matchAll(/url\(["'](\.\/assets\/atlas\/ostov-v4\/[a-z0-9-]+\.webp)["']\)/g)].map(m=>m[1]);
assert.equal(new Set(themeAssets).size,11);for(const asset of new Set(themeAssets))assert(statSync(join(root,'web',asset)).isFile());
assert(css.includes('object-fit:contain')&&css.includes('prefers-reduced-motion:reduce')&&css.includes('pointer-events:none')&&css.includes('overflow-x:clip'));
assert(sceneCSS.includes('aspect-ratio:1920/1080')&&sceneCSS.includes('overflow:visible;z-index:1;padding:0;pointer-events:none'));
assert(!/\.ostov-features\s*\{[^}]*overflow:clip/.test(sceneCSS));
assert(!/\.ostov-surface\s*\{[^}]*mask-image:/.test(css+sceneCSS));
assert(!/url\(["']?(https?:|\/\/)/i.test(css));
console.log(`PASS actual V4 markup: three canonical cards (dynamic links to same race/records, exact existing posters, actual role/summary), record removal fallback, article/search/tree/compare unchanged; ${new Set(themeAssets).size} theme files. DOM witness only; not a visual browser test.`);
