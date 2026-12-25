// Actual scene module, canonical catalog/media and deterministic DOM witness.
// A browser is separate acceptance; this does not claim rendered CSS or FPS.
import assert from 'node:assert/strict';
import fs from 'node:fs';
import path from 'node:path';
import {fileURLToPath} from 'node:url';
const root=path.resolve(path.dirname(fileURLToPath(import.meta.url)),'..'),web=path.join(root,'web');
const {createRaceScene,decorateCatalogCard,observeRaceLights,sceneGeometry}=await import('../web/atlas-scene.js');
if(!process.argv[2])throw new Error('Pass a fresh SALTWARS --encyclopedia-json export');
const catalog=JSON.parse(fs.readFileSync(process.argv[2],'utf8'));
const entries=new Map(catalog.entries.map(e=>[e.id,e]));
const media=JSON.parse(fs.readFileSync(path.join(web,'atlas-media.js'),'utf8').match(/^const index=(.*);\nconst embedded=/m)[1]);
class Node{
 constructor(tag){this.tagName=tag.toUpperCase();this.children=[];this.dataset={};this.attrs={};this.className='';this.value='';this.style={values:new Map,setProperty:(k,v)=>this.style.values.set(k,v)};this.classList={add:(c)=>{const n=new Set(this.className.split(/\s+/).filter(Boolean));n.add(c);this.className=[...n].join(' ')}};}
 append(...nodes){this.children.push(...nodes)}
 replaceChildren(...nodes){this.children=[...nodes]}
 setAttribute(k,v){this.attrs[k]=v}
 get textContent(){return this.value+this.children.map(n=>typeof n==='string'?n:n.textContent).join('')}
 set textContent(v){this.value=String(v);this.children=[]}
 get childElementCount(){return this.children.filter(x=>x&&typeof x==='object').length}
 querySelector(q){const names=q.split(',').map(x=>x.trim().slice(1));return this.children.find(e=>names.some(c=>e?.className?.split(' ').includes(c)))||null}
}
globalThis.document={createElement:t=>new Node(t)};
function link(e){const a=new Node('a');a.href='#race='+e.faction+'&entry='+e.id;return a}
function photo(url,cls,alt,p){const im=new Node('img');im.className=cls;im.src=url;im.alt=alt;im.fetchPriority=p?'high':'auto';return im}
const labels={building:'Постройка'},role=e=>e.role;
for(const [race,g] of Object.entries(sceneGeometry)){
 const liveHeader=new Node('header');liveHeader.id='race-overview';
 const chapter=createRaceScene({house:race,head:liveHeader,entries,media,entryLink:link,photo,publicRole:role,labels});
 assert.equal(chapter.id,'race-chapter');assert.equal(chapter.children[0],liveHeader,'the real banner must be preserved by identity');
 const stage=chapter.children[1],nav=stage.children.find(e=>e.className==='race-scene-features');
 assert(stage&&nav);assert.equal(nav.children.length,3);
 for(let i=0;i<3;i++){
  const c=g.cards[i],card=nav.children[i],id=race+':'+c.key,e=entries.get(id);
  assert.equal(card.dataset.specimen,c.key);assert.equal(card.dataset.entry,id);assert.equal(card.href,'#race='+race+'&entry='+id);assert(card.className.includes('race-feature-card'));
  const surface=card.children[0],front=card.children[1],poster=surface.children[0].children.find(e=>e.className==='race-scene-poster');
  assert.equal(poster.src,media[id].poster);assert.equal(poster.alt,'');assert.equal(surface.children[1].children[0].textContent,e.role);assert.equal(surface.children[1].children[1].textContent,e.name);
  assert.equal(front.className,'race-scene-front');assert.equal(front.attrs['aria-hidden'],'true');
  assert.equal(card.style.values.size,5);assert.equal(front.style.values.size,4);
  assert.equal(g.cards.length,3);
  const [x0,y0,x1,y1]=g.crop,[x,y,w,h]=c.rect,[cx,cy,cw,ch]=c.contact;
  assert(x>=x0&&y>=y0&&x+w<=x1&&y+h<=y1);assert(cx>=x0&&cy>=y0&&cx+cw<=x1&&cy+ch<=y1);
  assert(fs.statSync(path.join(web,'assets/atlas/race-scenes',race,'contact-'+c.key+'.webp')).isFile());
 }
 const omitted=entries.get(race+':'+g.cards[1].key);
 entries.delete(omitted.id);const no=createRaceScene({house:race,head:new Node('header'),entries,media,entryLink:link,photo,labels});
 assert.equal(no.children[1].children.find(e=>e.className==='race-scene-features').children.length,2);
 entries.set(omitted.id,omitted);
}
for(const race of ['forge','drift','prism','bastion']){
 const e=entries.get(race+':hq'),a=link(e);a.className='race-catalog-card';
 assert.equal(decorateCatalogCard(a,e),a);decorateCatalogCard(a,e);
 assert.equal(a.dataset.sceneHouse,race);assert.equal(a.children.length,2,'no duplicate contact layers when refreshed');
 assert(a.children.every(x=>x.attrs['aria-hidden']==='true'));
}
// Verify visibility changes do not animate geometry or leave an old observer active.
let watcher=null;
globalThis.IntersectionObserver=class{
 constructor(cb){this.cb=cb;this.disconnected=false;}
 observe(target){this.target=target;watcher=this}
 disconnect(){this.disconnected=true}
};
const testChapter=new Node('section'),testStage=new Node('section');
testStage.className='ostov-stage';testStage.isConnected=true;testChapter.append(testStage);
observeRaceLights(testChapter);assert.equal(watcher.target,testStage);watcher.cb([{isIntersecting:true}]);assert.equal(testStage.dataset.sceneVisible,'true');
watcher.cb([{isIntersecting:false}]);assert.equal(testStage.dataset.sceneVisible,'false');
testStage.isConnected=false;watcher.cb([{isIntersecting:false}]);assert(watcher.disconnected);
delete globalThis.IntersectionObserver;
const css=fs.readFileSync(path.join(web,'atlas-scene.css'),'utf8'),js=fs.readFileSync(path.join(web,'atlas-scene.js'),'utf8');
for(const [,src] of css.matchAll(/url\(['"](\.\/assets\/[^'"]+)['"]\)/g))assert(fs.statSync(path.join(web,src.slice(2))).isFile(),src);
assert(!/\.\/assets\/atlas\/race-scenes\//.test(js),'scene URLs must only be in CSS for offline bundle');
assert(css.includes('pointer-events:none')&&css.includes('prefers-reduced-motion:reduce'));
assert(!/animation-timeline|scroll\(\)|url\(["']?(https?:|\/\/)/i.test(css));
assert(!/canvas|WebGL|requestAnimationFrame/.test(js.replace(/\/\*[\s\S]*?\*\//g,'')));
console.log('PASS live scene module: 9 real canonical links/posters/roles, missing-record handling, preserved live banner, distinct physical layers/transform parent, catalogue decoration idempotent across four races, CSS asset paths and reduced-motion. Browser pixels/FPS separate.');
