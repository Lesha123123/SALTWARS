// Presentation-only technology graph. IDs and directed edges come from the
// current catalog; branches never invent a requirement or a production link.
const keys = (entries, ...names) => entries.filter(x => names.includes(x.key));
const treeIsEvolution = x => x.category === 'research' && x.role === 'Эволюция';

export function treeBranches(entries, edges) {
 const byId = new Map(entries.map(x => [x.id,x]));
 const assigned = new Set(), branches = [];
 const add = (id,label,list,columns) => {
  const primary = list.filter(x => !assigned.has(x.id));
  if (!primary.length) return;
  primary.forEach(x=>assigned.add(x.id));
  branches.push({id,label,primary:primary.map(x=>x.id),columns});
 };
 const worker = entries.find(x=>x.key==='worker');
 // Only ordinary worker/HQ construction belongs here. A derived tumor is a
 // result of evolution, not an independently constructed base building.
 const build = entries.filter(x=>x.category==='building' && (x.key==='hq'||(x.producers||[]).some(id=>byId.get(id)?.key==='worker'||byId.get(id)?.key==='hq')));
 add('base','Строительство',[...build,...(worker?[worker]:[])],true);
 if(entries[0]?.faction==='bastion'){
  add('army','Войска',keys(entries,'scout','borer','nurse','heavy'));
  add('brood','Выводок',keys(entries,'bastion_larva','bastion_cocoon','spider_pair'));
  add('pair','Звено',keys(entries,'bastion_symbiosis','bastion_pair','guard','shield'));
  // Split by canonical producer so unrelated systems do not share a board.
  const broodEvolution=entries.filter(x=>treeIsEvolution(x)&&(x.producers||[]).some(id=>['hq','yard'].includes(byId.get(id)?.key)));
  const storageEvolution=entries.filter(x=>treeIsEvolution(x)&&(x.producers||[]).some(id=>byId.get(id)?.key==='depot'));
  const defence=entries.filter(x=>treeIsEvolution(x)&&(x.producers||[]).some(id=>['tower','node'].includes(byId.get(id)?.key)));
  const outcomes=list=>entries.filter(x=>x.category!=='research'&&(x.producers||[]).some(id=>list.some(e=>e.id===id)));
  add('evolution-base','Матка и Яйцеклад',[...broodEvolution,...outcomes(broodEvolution)]);
  add('evolution-storage','Эволюции Пуза',[...storageEvolution,...outcomes(storageEvolution)]);
  add('evolution-defence','Эволюции защиты',[...defence,...outcomes(defence)]);
 } else {
  add('army','Войска',entries.filter(x=>x.category==='unit'&&x.key!=='worker'));
 }
 add('research','Исследования',entries.filter(x=>x.category==='research'));
 // Unknown future canonical entries must remain visible instead of silently
 // disappearing. Split any residual nodes into screen-sized groups.
 const rest=entries.filter(x=>!assigned.has(x.id));
 for(let i=0;i<rest.length;i+=6)add('other-'+i,'Другие объекты'+(rest.length>6?' '+(i/6+1):''),rest.slice(i,i+6));
 const owner = new Map(branches.flatMap(b=>b.primary.map(id=>[id,b.id])));
 return branches.map(b=>{
  const primary=new Set(b.primary);
  const local=edges.filter(e=>primary.has(e.to));
  const ids=new Set([...b.primary,...local.map(e=>e.from)]);
  return {...b,ids:[...ids],edges:local,owner};
 });
}

const W=1120,H=52,ROW=58,PAD=14,LANE=8;
export function layoutTree(branch, entries) {
 const byId=new Map(entries.map(x=>[x.id,x])), primary=new Set(branch.primary);
 const by=(id)=>byId.get(id);
 const depth=new Map();
 if(branch.columns){
  for(const id of branch.ids)depth.set(id,by(id).key==='hq'?0:by(id).key==='worker'?1:2);
 } else {
  // External sources are always in column 0. Internal primary depth follows
  // only true dependency edges; bounded relaxation terminates even on cycles.
  for(const id of branch.ids)depth.set(id,primary.has(id)?1:0);
  for(let step=0;step<branch.ids.length;step++){
   let changed=false;
   for(const e of branch.edges){
    if(!primary.has(e.to))continue;
    const n=Math.min(3,depth.get(e.from)+1);
    if(n>depth.get(e.to)){depth.set(e.to,n);changed=true;}
   }
   if(!changed)break;
  }
 }
 const unique=[...new Set(depth.values())].sort((a,b)=>a-b);
 const levels=unique.map(n=>branch.ids.filter(id=>depth.get(id)===n));
 const col=id=>unique.indexOf(depth.get(id));
 // Order neighboring rows by actual parent/target grouping before layout;
 // multiple rules remain distinct and carry their original semantics.
 for(let c=1;c<levels.length;c++){
  const parentIndex=id=>{
   const preds=branch.edges.filter(e=>e.to===id&&col(e.from)<c)
    .map(e=>levels[col(e.from)].indexOf(e.from));
   return preds.length?preds.reduce((a,b)=>a+b,0)/preds.length:100;
  };
  levels[c].sort((a,b)=>parentIndex(a)-parentIndex(b)||by(a).name.localeCompare(by(b).name,'ru'));
 }
 if(branch.columns){
  // Headquarter and its worker stay central; sorted buildings preserve the
  // stable game catalog order (not the unrelated order of incoming arrows).
  levels[2]?.sort((a,b)=>entries.indexOf(by(a))-entries.indexOf(by(b)));
 }
 const ports=new Map(),lanes=new Map();
 const push=(map,key,obj)=>{const a=map.get(key)||[];a.push(obj);map.set(key,a);return a.length-1};
 const routes=branch.edges.map((e,i)=>{
  const a=col(e.from),b=col(e.to),dir=b<a?-1:1,as=dir,bs=a===b?1:-dir;
  const ag=as===1?a+1:a,bg=bs===1?b+1:b;
  const r={e,a,b,as,bs,ag,bg,i,bus:ag!==bg};
  r.al=push(lanes,ag,r);r.bl=r.bus?push(lanes,bg,r):r.al;
  r.ap=push(ports,e.from+'|'+as,r);r.bp=push(ports,e.to+'|'+bs,r);
  return r;
 });
 const buses=routes.filter(x=>x.bus);
 // Guarantee every path's vertical segment lives in a dedicated gutter;
 // every cross-column segment runs through its own upper bypass lane.
 const gaps=Array.from({length:levels.length+1},(_,i)=>Math.max(i===0||i===levels.length?PAD:54,PAD*2+(lanes.get(i)?.length||0)*LANE));
 const cardW=Math.min(320,Math.floor((W-gaps.reduce((a,b)=>a+b,0))/levels.length));
 // Avoid excessively wide blank cards on sparse branches: distribute unused
 // width between columns/outer margins, keeping gutters' unique lanes.
 const extra=(W-gaps.reduce((a,b)=>a+b,0)-levels.length*cardW)/(levels.length+1);
 for(let i=0;i<gaps.length;i++)gaps[i]+=extra;
 const left=[];let x=gaps[0];
 for(let c=0;c<levels.length;c++){left[c]=x;x+=cardW+gaps[c+1];}
 const maxRows=Math.max(...levels.map(l=>l.length)),top=34+buses.length*LANE;
 const height=top+(maxRows-1)*ROW+H+10;
 const positions=new Map();
 levels.forEach((level,c)=>level.forEach((id,i)=>positions.set(id,{id,c,x:left[c],y:top+Math.floor((maxRows-level.length)*ROW/2)+i*ROW,w:cardW,h:H,context:!primary.has(id)})));
 const gutter=(g,l)=>(g===0?0:left[g-1]+cardW)+Math.max(PAD,(gaps[g]-(lanes.get(g)?.length||0)*LANE)/2)+l*LANE;
 const portY=(id,side,num)=>positions.get(id).y+6+(num+1)*(H-12)/((ports.get(id+'|'+side)?.length||1)+1);
 function makePaths(){
 const tracks=[];
 function endpointTrack(preferred,p,x0,x1){
  const lo=Math.min(x0,x1),hi=Math.max(x0,x1);
  const free=y=>y>=p.y+5&&y<=p.y+H-5&&tracks.every(t=>Math.abs(t.y-y)>=3||Math.min(hi,t.hi)<=Math.max(lo,t.lo));
  let chosen=preferred;
  for(let i=0;i<=H;i++){
   if(free(preferred+i)){chosen=preferred+i;break}
   if(i&&free(preferred-i)){chosen=preferred-i;break}
  }
  tracks.push({lo,hi,y:chosen});
  return chosen;
 }
 return routes.map(r=>{
  const a=positions.get(r.e.from),b=positions.get(r.e.to);
  const ax=gutter(r.ag,r.al),bx=gutter(r.bg,r.bl);
  const sx=r.as===1?a.x+a.w:a.x,ex=r.bs===1?b.x+b.w+2:b.x-2;
  const y1=endpointTrack(portY(a.id,r.as,r.ap),a,sx,ax);
  const y2=endpointTrack(portY(b.id,r.bs,r.bp),b,bx,ex);
  const start=[sx,y1],end=[ex,y2];
  const bus=22+buses.indexOf(r)*LANE;
  return {...r.e,points:r.bus?[start,[ax,y1],[ax,bus],[bx,bus],[bx,y2],end]:
     [start,[ax,y1],[ax,y2],end]};
 });
 }
 // Crossing minimization is purely presentational. Start from the same
 // canonical arrows and exchange adjacent gutter/endpoint lane positions.
 // Small bounded search makes dense prerequisite branches substantially
 // clearer, while the geometry still forbids paths over any card.
 function score(paths){
  const segments=[];let cost=0;
  for(const e of paths)for(let i=1;i<e.points.length;i++){
   const [ax,ay]=e.points[i-1],[bx,by]=e.points[i];
   if(ax===bx&&ay===by)continue;
   const h=ay===by,axis=h?ay:ax,lo=h?Math.min(ax,bx):Math.min(ay,by),hi=h?Math.max(ax,bx):Math.max(ay,by);
   for(const s of segments){
    if(s.e===e)continue;
    if(s.h===h){
     if(Math.abs(s.axis-axis)<.05&&Math.min(s.hi,hi)>Math.max(s.lo,lo)+.05)cost+=1000;
    }else if(s.axis>lo&&s.axis<hi&&axis>s.lo&&axis<s.hi)cost++;
   }
   segments.push({e,h,axis,lo,hi});
  }
  return cost;
 }
 let paths=makePaths(),best=score(paths);
 function trySwap(a,b,get,set){
  const x=get(a),y=get(b);if(x===y)return;
  set(a,y);set(b,x);
  const trial=makePaths(),cost=score(trial);
  if(cost<best){paths=trial;best=cost;}
  else {set(a,x);set(b,y);}
 }
 // At most two passes. Current data has at most 13 paths per branch.
 for(let pass=0;pass<2&&best;pass++){
  const initial=best;
  for(const [g,rs] of lanes){
   const get=r=>r.ag===g?r.al:r.bl;
   const set=(r,n)=>{if(r.ag===g)r.al=n;if(r.bg===g)r.bl=n;};
   for(let i=0;i<rs.length;i++)for(let j=i+1;j<rs.length;j++)trySwap(rs[i],rs[j],get,set);
  }
  for(const [key,rs] of ports){
   const get=r=>(r.e.from+'|'+r.as===key?r.ap:r.bp);
   const set=(r,n)=>{if(r.e.from+'|'+r.as===key)r.ap=n;else r.bp=n;};
   for(let i=0;i<rs.length;i++)for(let j=i+1;j<rs.length;j++)trySwap(rs[i],rs[j],get,set);
  }
  if(best===initial)break;
 }
 const labels=branch.columns?['Главное здание','Рабочий','Постройки']:
  levels.map((ids,i)=>ids.every(id=>!primary.has(id))?'Источники и условия':i===levels.length-1&&i>1?'Результат':'Развитие');
 return {width:W,height,positions,paths,columns:levels.map((ids,i)=>({x:left[i],w:cardW,label:labels[i]}))};
}

const KIND={
 build:['строит','#e6b875'],
 produce:['производит','#8fd9e8'],
 research:['изучает','#bdb2ed'],
 evolve:['эволюционирует в','#c4e798'],
 unlock:['открывает','#d6e1ec'],
 requires:['нужен для','#d6e1ec'],
};
export function mountBranchTree(entries,edges,{make,portrait,name,choose,faction}){
 const branches=treeBranches(entries,edges),byId=new Map(entries.map(x=>[x.id,x]));
 const owner=branches[0]?.owner;
 const root=make('section','atlas-overview atlas-tree-branch');
 root.setAttribute('aria-label','Дерево расы');
 const title=make('div','atlas-branch-heading');
 title.append(make('h3',null,(faction?.name||'Раса')+' · дерево развития'),make('span','atlas-branch-hint','Выберите узел для подробностей'));
 const tabs=make('nav','atlas-branch-tabs');tabs.setAttribute('aria-label','Ветви дерева');
 const board=make('div','atlas-overview-board atlas-branch-board');board.setAttribute('aria-label','Схема связей выбранной ветви');
 const related=make('div','atlas-branch-related');
 const legend=make('div','atlas-branch-legend');legend.setAttribute('aria-label','Обозначения связей');
 root.append(title,tabs,legend,board,related);
 const nav=new Map(),layouts=new Map();let active=null,buttons=new Map(),drawn=[];
 // Choosing a cross-branch link rebuilds the board and may remove the
 // focused button. Transfer keyboard focus to that same canonical target.
 function restoreNodeFocus(id){
  const node=buttons.get(id);if(!node)return;
  node.focus({preventScroll:true});
  const rect=node.getBoundingClientRect?.();
  const toolbar=document.getElementById?.('tools')?.getBoundingClientRect?.();
  if(rect&&typeof window!=='undefined'&&window.innerHeight>0&&
    (rect.top<Math.max(0,toolbar?.bottom||0)||rect.bottom>window.innerHeight)){
   node.scrollIntoView?.({block:'nearest',inline:'nearest'});
  }
 }
 for(const branch of branches){
  const tab=make('button','atlas-branch-tab',branch.label);tab.type='button';tab.dataset.branch=branch.id;
  tab.setAttribute('aria-pressed','false');tab.addEventListener('click',()=>choose(byId.get(branch.primary[0])));
  tabs.append(tab);nav.set(branch.id,tab);
 }
 const svgNode=(tag,attrs={})=>{
  const node=document.createElementNS('http://www.w3.org/2000/svg',tag);
  for(const [k,v] of Object.entries(attrs))node.setAttribute(k,String(v));
  return node;
 };
 function draw(branch){
  active=branch;buttons=new Map();drawn=[];
  legend.replaceChildren();
  const descriptions={build:'Строительство',produce:'Производство',research:'Исследование',evolve:'Эволюция',unlock:'Открытие',requires:'Условие'};
  for(const kind of Object.keys(KIND))if(branch.edges.some(e=>e.kind===kind)){
   const item=make('span','atlas-branch-legend-item',descriptions[kind]);item.dataset.kind=kind;item.style.color=KIND[kind][1];legend.append(item);
  }
  const ghost=make('span','atlas-branch-legend-context','Пунктирная карточка — другая ветвь');legend.append(ghost);
  for(const [id,tab] of nav)tab.setAttribute('aria-pressed',String(id===branch.id));
  if(!layouts.has(branch.id))layouts.set(branch.id,layoutTree(branch,entries));
  const model=layouts.get(branch.id),pc=v=>(v/model.width*100)+'%';
  board.style.height=model.height+'px';board.dataset.branch=branch.id;
  const svg=svgNode('svg',{viewBox:'0 0 '+model.width+' '+model.height,preserveAspectRatio:'none','aria-hidden':'true'});
  svg.classList.add('atlas-branch-lines');
  const defs=svgNode('defs');svg.append(defs);
  for(const [kind,[_,color]] of Object.entries(KIND)){
   const m=svgNode('marker',{id:'atlas-branch-arrow-'+kind,viewBox:'0 0 8 8',refX:8,refY:4,markerWidth:6,markerHeight:6,orient:'auto'});
   m.append(svgNode('path',{d:'M0 0 L8 4 L0 8 Z',fill:color}));defs.append(m);
  }
  for(const e of model.paths){
   const d=e.points.map((p,i)=>(i?'L':'M')+p.join(' ')).join(' ');
   const path=svgNode('path',{d,'marker-end':'url(#atlas-branch-arrow-'+e.kind+')','vector-effect':'non-scaling-stroke'});
   path.dataset.kind=e.kind;path.dataset.from=e.from;path.dataset.to=e.to;
   const tt=svgNode('title');tt.textContent=name(byId.get(e.from))+' '+KIND[e.kind][0]+' '+name(byId.get(e.to));path.append(tt);svg.append(path);drawn.push({e,path});
  }
  board.replaceChildren(svg);
  for(const c of model.columns){
   const label=make('span','atlas-branch-column',c.label);Object.assign(label.style,{left:pc(c.x),width:pc(c.w)});board.append(label);
  }
  for(const [id,r] of model.positions){
   const x=byId.get(id),node=make('button','atlas-overview-node');node.type='button';node.dataset.id=id;
   if(r.context){node.classList.add('is-context');node.setAttribute('title','Перейти к ветви «'+branches.find(b=>b.id===owner.get(id))?.label+'»');}
   Object.assign(node.style,{left:pc(r.x),top:r.y+'px',width:pc(r.w),height:r.h+'px'});
   node.setAttribute('aria-label','Показать связи: '+name(x));
   node.append(portrait(x),make('strong',null,name(x)));
   node.addEventListener('click',()=>{const moved=owner.get(id)!==active.id;const focused=document.activeElement===node;choose(x);if(moved&&focused)restoreNodeFocus(id);});board.append(node);buttons.set(id,node);
  }
 }
 function update(x){
  if(!x||!owner?.has(x.id))return;
  const branch=branches.find(b=>b.id===owner.get(x.id));
  if(!active||branch.id!==active.id)draw(branch);
  const direct=edges.filter(e=>e.from===x.id||e.to===x.id);
  const selected=new Set(direct.map(e=>e.from===x.id?e.to:e.from));
  for(const {e,path} of drawn)path.classList.toggle('is-current',e.from===x.id||e.to===x.id);
  for(const [id,b] of buttons){
   b.classList.toggle('is-related',selected.has(id));b.setAttribute('aria-pressed',String(id===x.id));
  }
  const elsewhere=new Map();
  for(const id of selected){if(!buttons.has(id)){const target=owner.get(id);if(!elsewhere.has(target))elsewhere.set(target,[]);elsewhere.get(target).push(id);}}
  const label=make('span','atlas-branch-related-label','Связанные ветви:');
  related.replaceChildren(label);
  if(!elsewhere.size){related.append(make('span','atlas-branch-related-empty','Все прямые связи на схеме.'));}
  for(const [id,links] of elsewhere){
   const target=branches.find(b=>b.id===id),button=make('button','atlas-branch-jump',target.label+' · '+links.length);
   button.type='button';button.setAttribute('title',links.map(id=>name(byId.get(id))).join(', '));button.addEventListener('click',()=>{const next=links[0],focused=document.activeElement===button;choose(byId.get(next));if(focused)restoreNodeFocus(next);});related.append(button);
  }
 }
 update(entries.find(x=>x.key==='hq')||entries[0]);
 return {element:root,update};
}
