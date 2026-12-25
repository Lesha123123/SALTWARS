// The rendering edition is a local preference, never a room/server setting.
// Distinct URLs ensure a Lite response can never masquerade as Full in cache.
const prefix='contour-v2-game-';
const profiles=Object.freeze({
 ultra:Object.freeze({name:'Ультра',note:'Детальные корпуса, объёмный рельеф, тени и подсветка.',scale:1,ceiling:1.5,pixels:2073600,radarMS:75}),
 normal:Object.freeze({name:'Обычный',note:'Мягкий туман, рельеф и все эффекты.',scale:1,ceiling:1.35,pixels:2073600,radarMS:75}),
 light:Object.freeze({name:'Лёгкий',note:'Туман без размытия, меньше мелких деталей и эффектов.',scale:.82,ceiling:1,pixels:1900000,radarMS:85}),
 minimal:Object.freeze({name:'Минимальный',note:'Ниже разрешение поля и проще эффекты. Интерфейс и радар остаются чёткими.',scale:.65,ceiling:.85,pixels:1250000,radarMS:95})
});
const liteProfiles=Object.freeze({
 light:Object.freeze({...profiles.light,scale:.75,pixels:1340000,radarMS:110}),
 minimal:Object.freeze({...profiles.minimal,scale:.58,pixels:930000,radarMS:130})
});
export const graphicsFor=isLite=>isLite?liteProfiles:profiles;
export function createGraphicsPreferences(storage){
 const read=k=>{try{return storage?.getItem(prefix+k)??null;}catch{return null;}};
 const write=(k,v)=>{try{storage?.setItem(prefix+k,v);}catch{}};
 const saved=read('edition'),fullSaved=read('quality'),oldLight=read('light'),liteSaved=read('lite-quality');
 // Migrate an unambiguous old Lite-only profile. If both editions were
 // used (same LAN origin), keep Full unless there is an explicit edition.
 let mode=saved==='full'||saved==='lite'?saved:(liteSaved==='light'||liteSaved==='minimal')&&!Object.hasOwn(profiles,fullSaved)&&oldLight===null?'lite':'full';
 const quality={
  full:Object.hasOwn(profiles,fullSaved)?fullSaved:oldLight==='1'?'light':'normal',
  lite:liteSaved==='minimal'?'minimal':'light'
 };
 return Object.freeze({
  mode:()=>mode,quality:()=>quality[mode],
  selectEdition(next){
   if(next!=='full'&&next!=='lite'||next===mode)return false;
   mode=next;write('edition',mode);return true;
  },
  selectQuality(next){
   if(!Object.hasOwn(graphicsFor(mode==='lite'),next)||quality[mode]===next)return false;
   quality[mode]=next;
   if(mode==='lite')write('lite-quality',next);
   else{write('quality',next);write('light',next==='normal'||next==='ultra'?'0':'1');}
   // A saved quality choice also makes the current edition unambiguous.
   write('edition',mode);
   return true;
  }
 });
}
function localStore(){try{return globalThis.localStorage;}catch{return undefined;}}
const preference=createGraphicsPreferences(localStore());
export let lite=preference.mode()==='lite';
function applyEdition(){globalThis.document?.documentElement?.setAttribute?.('data-graphics-edition',lite?'lite':'full');}
applyEdition();
export function setEdition(mode){
 if(!preference.selectEdition(mode))return false;
 lite=preference.mode()==='lite';applyEdition();return true;
}
export const preferredQuality=()=>preference.quality();
export const setQualityPreference=id=>preference.selectQuality(id);
export const variantAsset=(relative,isLite=lite)=>'./assets/'+(isLite?'lite/':'')+relative;
