/* Fictional faction identity. Team / ownership colours never come from here. */
const crests={
 bastion:'M3 4h18v7c0 5-4 9-9 11-5-2-9-6-9-11V4zm2 3v3h14V7H5zm6 5v6h2v-6h-2z',
 forge:'M3 8h18v8h-3v4h-3v-4H9v4H6v-4H3z M6 4h12v2H6z M8 10h8v4H8z',
 drift:'M12 2 22 20l-8-4-2 2-2-2-8 4 10-18z M12 7l-4 8 4-2 4 2-4-8z',
 prism:'M10 3c5-1 9 2 10 5 1 4-1 9-5 12-4 1-9 0-12-4l3-2c2 2 5 3 8 2 2-1 4-5 3-7-1-2-4-3-7-2z M12 9a3 3 0 1 1 0 6 3 3 0 0 1 0-6z'
};
export const hullCell=112,hullColumns=4,hullRows=3;
const sharedSlots={worker:0,heavy:1,hq:2,yard:3,scout:4,guard:5,depot:6,tower:7};
const specificSlots={forge:{bulwark:8,repairer:9,suppressor:11},drift:{guide:8,interceptor:9},prism:{pulse:8,observer:9},bastion:{shield:8,bastion_pair:9}};
export function hullSlot(faction,kind,blink=false){
 if(!Object.hasOwn(specificSlots,faction))return undefined;
 if(blink&&kind==='worker')return 10;
 if(Object.hasOwn(sharedSlots,kind))return sharedSlots[kind];
 return Object.hasOwn(specificSlots[faction],kind)?specificSlots[faction][kind]:undefined;
}
export function crest(faction,size=24){
 const id=Object.hasOwn(crests,faction)?faction:null;
 if(!id)return '';
 return `<svg class="fc-crest" data-house="${id}" aria-hidden="true" width="${size}" height="${size}" viewBox="0 0 24 24"><path fill="currentColor" fill-rule="evenodd" d="${crests[id]}"/></svg>`;
}
// Live Standard boards use the same public width discriminator as the match
// HUD. Classic is 65/77/89; current fixed Standard boards are 154/178.
// Historic Expanded frames have no independent ruleset bit in the wire.
const standardEvolutionSlots={uterus:['depot',0],ridge:['tower',1],stinger:['tower',2],overgrowth:['node',3],queen:['hq',4],hatch:['yard',5],flesh:['yard',6]};
export const standardVisualBoard=width=>Number.isSafeInteger(width)&&width>89;
export function standardEvolutionSlot(faction,kind,mod,width){
 if(faction!=='bastion'||!standardVisualBoard(width))return -1;
 // The eighth shared Standard-only cell is the unmodified Nest. Keep
 // old Classic sites and every historic evolution slot unchanged.
 if(kind==='yard'&&(mod==null||mod===''))return 7;
 if(!Object.hasOwn(standardEvolutionSlots,mod))return -1;
 const [parent,cell]=standardEvolutionSlots[mod];return kind===parent?cell:-1;
}
export function hullPortrait(kind,faction,mod,boardWidth){
 if(faction==='bastion'&&standardVisualBoard(boardWidth)&&((kind==='hq'&&mod==='mother')||(kind==='node'&&mod==='tumors')))return `<span aria-hidden="true" class="fc-portrait fc-evolution-organ" style="background-position:${mod==='mother'?0:100}% 0%"></span>`;
 const modern=standardEvolutionSlot(faction,kind,mod,boardWidth);
 if(modern>=0)return `<span aria-hidden="true" class="fc-portrait fc-standard-evolution" style="background-position:${modern%4*100/3}% ${Math.floor(modern/4)*100}%"></span>`;
 if(standardVisualBoard(boardWidth)&&faction==='bastion'&&kind==='bastion_carrier')return '<span aria-hidden="true" class="fc-portrait fc-ostov-carrier"></span>';
 const stage=['mother','queen','hatch','flesh','glut','stomach','acid','spike','fungus','nerve'].indexOf(mod);
 if(stage>=0)return `<span class="fc-portrait fc-growth" style="background-position:${stage%4*100/3}% ${Math.floor(stage/4)*100/3}%"></span>`;
 const k=['hq','yard','depot','tower','node','lab'].indexOf(kind),f=['forge','drift','prism','bastion'].indexOf(faction),u=['rocket','star','borer','nurse'].indexOf(kind);
 if(k>=0&&f>=0||u>=0)return `<span aria-hidden="true" class="fc-portrait fc-${u>=0?'growth':'sites'}" style="background-position:${u>=0?u*100/3:k*20}% ${u>=0?100:f*100/3}%"></span>`;
 const cell=hullSlot(faction,kind);
 if(cell===undefined)return '';
 const x=(cell%hullColumns)*100/(hullColumns-1),y=Math.floor(cell/hullColumns)*100/(hullRows-1);
 return `<span aria-hidden="true" class="fc-portrait${faction==='bastion'&&kind==='hq'?' fc-bastion-hq':''}" data-house="${faction}" style="--portrait-x:${x}%;--portrait-y:${y}%"></span>`;
}
