// Pure catalogue/navigation helpers. No game data duplication or DOM global state.
export const atlasSections=Object.freeze([
 {id:'unit',anchor:'race-units',title:'Юниты'},
 {id:'building',anchor:'race-buildings',title:'Постройки'},
 {id:'research',anchor:'race-research',title:'Исследования и эволюции'},
 {id:'other',anchor:'race-other',title:'Объекты карты'},
]);
export const atlasNormalize=value=>String(value??'').toLocaleLowerCase('ru').replaceAll('ё','е').trim();
export function atlasCatalogMatches(searchIndex,{scope='',query='',category='all'}={}){
 const needle=atlasNormalize(query),terms=needle.split(/\s+/).filter(Boolean);
 const result=searchIndex.filter(({entry,haystack})=>
  (!scope||entry.faction===scope)&&(category==='all'||entry.category===category)&&terms.every(t=>haystack.includes(t)));
 if(terms.length){
  const rank=({entry})=>atlasNormalize(entry.name)===needle?0:atlasNormalize(entry.name).includes(needle)?1:atlasNormalize(entry.role).includes(needle)?2:3;
  result.sort((a,b)=>rank(a)-rank(b));
 }
 return result.map(x=>x.entry);
}
export function atlasRestoreNav(value,validCategories=['all',...atlasSections.map(x=>x.id)]){
 if(!value||typeof value!=='object')return {q:'',cat:'all',y:0,active:'race-overview',focus:'',folds:[],anchorTop:null};
 const finite=n=>Number.isFinite(n)?Math.max(0,n):0;
 return {q:typeof value.q==='string'?value.q:'',cat:validCategories.includes(value.cat)?value.cat:'all',
   y:finite(value.y),active:typeof value.active==='string'?value.active:'race-overview',focus:typeof value.focus==='string'?value.focus:'',
   folds:Array.isArray(value.folds)?value.folds.filter(x=>typeof x==='string').slice(0,64):[],
   anchorTop:Number.isFinite(value.anchorTop)?value.anchorTop:null};
}
export function atlasActiveSection(sections,offset,atBottom=false){
 if(!sections.length)return '';
 if(atBottom)return sections[sections.length-1].id;
 let active=sections[0].id;
 for(const x of sections){if(x.top<=offset+20)active=x.id;else break;}
 return active;
}
