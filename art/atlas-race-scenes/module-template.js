/*
 * Live race scenes. Geometry is generated from separate Cycles layers.
 * Only coordinates/faction identifiers here; all asset URLs in atlas-scene.css
 * to allow the standalone atlas exporter to embed the same exact files.
 */
const sceneGeometry=/* GENERATED_GEOMETRY */Object.freeze({});
const validHouse=new Set(['forge','drift','prism','bastion']);
const cssPercent=(n,d)=>`${(n/d*100).toFixed(5)}%`;
function element(name,classes,text){
 const e=document.createElement(name);
 if(classes)e.className=classes;
 if(text!==undefined)e.textContent=text;
 return e;
}
function xywh(el,rect,frame,prefix='scene'){
 const [x,y,w,h]=rect,[fx,fy,fw,fh]=frame;
 el.style.setProperty(`--${prefix}-x`,cssPercent(x-fx,fw));
 el.style.setProperty(`--${prefix}-y`,cssPercent(y-fy,fh));
 el.style.setProperty(`--${prefix}-w`,cssPercent(w,fw));
 el.style.setProperty(`--${prefix}-h`,cssPercent(h,fh));
}
let activeSceneObserver=null;
// A single, lightweight visibility observer for the active chapter. Offscreen
// glow animations are stopped. Engines without IO get the static light.
export function observeRaceLights(chapter){
 activeSceneObserver?.disconnect();activeSceneObserver=null;
 if(typeof globalThis.IntersectionObserver!=='function'||!chapter)return;
 const scene=chapter.querySelector('.race-scene-stage,.ostov-stage');
 if(!scene)return;
 const watcher=new IntersectionObserver(entries=>{
  for(const e of entries){
   if(!scene.isConnected){watcher.disconnect();break}
   scene.dataset.sceneVisible=e.isIntersecting?'true':'false';
  }
 },{threshold:.08});
 activeSceneObserver=watcher;watcher.observe(scene);
}
export function createRaceScene({house,head,entries,media,entryLink,photo,publicRole,publicDescription,labels}){
 const id=typeof house==='string'?house:house?.id;
 const scene=sceneGeometry[id];
 const chapter=element('section','race-chapter');
 chapter.id='race-chapter';chapter.dataset.sceneHouse=id||'';
 if(head)chapter.append(head); // The original approved banner stays a live heading and picture.
 if(!scene)return chapter;
 const [x0,y0,x1,y1]=scene.crop,frame=[x0,y0,x1-x0,y1-y0];
 const stage=element('section','race-scene-stage');
 stage.dataset.sceneHouse=id;stage.setAttribute('aria-label','Ключевые постройки расы');
 stage.style.setProperty('--scene-aspect',`${frame[2]} / ${frame[3]}`);
 const label=element('h3','race-scene-label','Ключевые постройки');
 xywh(label,[scene.label[0],scene.label[1],800,36],frame,'label');
 stage.append(label);
 if(scene.glow){
  const glow=element('span','race-scene-light'); glow.setAttribute('aria-hidden','true');
  xywh(glow,scene.glow,frame,'scene');stage.append(glow);
 }
 const nav=element('nav','race-scene-features');nav.setAttribute('aria-label','Ключевые постройки');
 const get=id=>typeof entries?.get==='function'?entries.get(id):entries?.[id];
 for(const item of scene.cards){
  const key=item.key, obj=get(`${id}:${key}`);
  if(!obj||obj.faction!==id||!media?.[obj.id]?.poster)continue;
  const a=entryLink(obj);a.className='race-feature-card race-scene-feature';
  a.dataset.specimen=key;a.dataset.sceneHouse=id;a.dataset.entry=obj.id;
  xywh(a,item.rect,frame);
  // CSS can choose proportionate padding, not fixed pixels. Every actual
  // poster is contained with no crop, and the real link stays the hit target.
  a.style.setProperty('--scene-caption',String(scene.caption*100)+'%');
  const surface=element('span','race-scene-surface'),picture=element('span','race-scene-picture');
  const poster=photo?photo(media[obj.id].poster,'race-scene-poster','',key==='hq'):element('img','race-scene-poster');
  poster.alt='';poster.src=media[obj.id].poster;poster.decoding='async';
  // Current scene assets are only mounted for the active race.
  if(key==='hq'){poster.loading='eager';poster.fetchPriority='high';}else poster.loading='lazy';
  const fill=element('img','race-scene-ambient-art');fill.alt='';fill.setAttribute('aria-hidden','true');fill.decoding='async';fill.loading='lazy';fill.src=media[obj.id].poster;
  picture.append(fill,poster);
  const role=(publicRole?.(obj)||obj.role||labels?.[obj.category]||'Постройка');
  const cap=element('span','race-scene-caption');
  cap.append(element('span','race-scene-role',role), element('strong','race-scene-title',obj.name));
  const arrow=element('span','race-scene-arrow','→');arrow.setAttribute('aria-hidden','true');cap.append(arrow);
  a.setAttribute('aria-label',`${obj.name}: ${role}`);
  surface.append(picture,cap);
  const contact=element('span','race-scene-front');contact.setAttribute('aria-hidden','true');
  xywh(contact,item.contact,item.rect,'contact');
  a.replaceChildren(surface,contact);
  if(item.glow){
   const lamp=element('span','race-scene-front-light');lamp.setAttribute('aria-hidden','true');
   xywh(lamp,item.glow,item.rect,'contact');a.append(lamp);
  }
  nav.append(a);
 }
 if(nav.childElementCount){stage.append(nav);chapter.append(stage);observeRaceLights(chapter);}
 return chapter;
}
export function decorateCatalogCard(a,entry){
 const id=entry?.faction;
 if(!a||!validHouse.has(id))return a;
 a.dataset.sceneHouse=id;
 a.classList.add('race-card-decorated');
 if(!a.querySelector('.race-card-contact')){
  const fore=element('span','race-card-contact');fore.setAttribute('aria-hidden','true');a.append(fore);
 }
 if(!a.querySelector('.race-card-foot')){
  const foot=element('span','race-card-foot');foot.setAttribute('aria-hidden','true');a.append(foot);
 }
 return a;
}
// Pure data for static geometry acceptance. The source files do not depend on this export.
export {sceneGeometry};
