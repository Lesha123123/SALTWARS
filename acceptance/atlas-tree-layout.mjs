// Exact canonical graph and pure browser layout check. No pixel/FPS claim.
import assert from 'node:assert/strict';
import {readFileSync} from 'node:fs';
import {join,dirname} from 'node:path';
import {fileURLToPath} from 'node:url';
import vm from 'node:vm';
import {treeBranches,layoutTree} from '../web/atlas-tree.js';
const root=join(dirname(fileURLToPath(import.meta.url)),'..');
const data=JSON.parse(readFileSync(process.argv[2],'utf8'));
const source=readFileSync(join(root,'web/encyclopedia.js'),'utf8');
const graphSource=source.slice(source.indexOf('function atlasTreeGraph('),source.indexOf('function atlasOverview('));
const context=vm.createContext({data,isEvolution:x=>x.category==='research'&&x.role==='Эволюция'});
vm.runInContext(graphSource,context);
let nBranches=0,nEdges=0,nNodes=0,maxHeight=0,minWidth=Infinity;
const overlaps=[];
for(const faction of data.factions){
 const entries=data.entries.filter(x=>x.faction===faction.id);context.family=entries;
 const edges=JSON.parse(JSON.stringify(vm.runInContext('atlasTreeGraph(family)',context)));
 const branches=treeBranches(entries,edges),drawn=new Map();
 assert.deepEqual(branches.flatMap(b=>b.primary).sort(),entries.map(e=>e.id).sort(),faction.id+' primary node coverage');
 const byEdge=e=>e.from+'|'+e.to;
 for(const b of branches){
  const m=layoutTree(b,entries);
  let segments=[];
  nBranches++;nNodes+=m.positions.size;
  for(const p of m.positions.values()){
   assert(p.w>=164,JSON.stringify({faction:faction.id,b:b.id,p}));
   assert(p.x>=0&&p.y>=0&&p.x+p.w<=m.width&&p.y+p.h<=m.height);
   minWidth=Math.min(minWidth,p.w);
   for(const q of m.positions.values()){
    if(q===p)continue;
    assert(p.x+p.w<=q.x||q.x+q.w<=p.x||p.y+p.h<=q.y||q.y+q.h<=p.y,'cards overlap '+p.id+' '+q.id);
   }
  }
  assert(m.height<=410,JSON.stringify({b:b.id,h:m.height}));
  maxHeight=Math.max(maxHeight,m.height);
  for(const e of m.paths){
   nEdges++;drawn.set(byEdge(e),(drawn.get(byEdge(e))||0)+1);
   const start=m.positions.get(e.from),end=m.positions.get(e.to);
   assert(start&&end,'path has missing endpoint');
   assert(e.points[0][0]===start.x||e.points[0][0]===start.x+start.w,'source not on edge');
   assert(e.points.at(-1)[0]===end.x-2||e.points.at(-1)[0]===end.x+end.w+2,'target not by edge');
   for(let i=1;i<e.points.length;i++){
    const [ax,ay]=e.points[i-1],[bx,by]=e.points[i];
    const horizontal=ay===by,vertical=ax===bx;
    assert(horizontal||vertical,'non-orthogonal path');
    if(ax===bx&&ay===by)continue;
    const low=horizontal?Math.min(ax,bx):Math.min(ay,by),high=horizontal?Math.max(ax,bx):Math.max(ay,by),axis=horizontal?ay:ax;
    for(const p of m.positions.values()){
     const crossing=horizontal?(axis>p.y&&axis<p.y+p.h&&Math.max(low,p.x)<Math.min(high,p.x+p.w)):
       (axis>p.x&&axis<p.x+p.w&&Math.max(low,p.y)<Math.min(high,p.y+p.h));
     assert(!crossing,JSON.stringify({faction:faction.id,branch:b.id,e,segment:[ax,ay,bx,by],p}));
    }
    for(const s of segments)if(s.horizontal===horizontal&&Math.abs(s.axis-axis)<.1&&Math.min(s.high,high)-Math.max(s.low,low)>0.1){
     overlaps.push({faction:faction.id,branch:b.id,a:s.e,other:byEdge(e)});
    }
    segments.push({horizontal,axis,low,high,e:byEdge(e)});
   }
  }
  console.log(faction.id,b.id,'cards',m.positions.size,'arrows',m.paths.length,'board',m.width+'×'+m.height,'width',m.columns[0].w);
 }
 assert.deepEqual([...drawn.keys()].sort(),edges.map(byEdge).sort(),faction.id+' directed edge coverage');
 assert([...drawn.values()].every(n=>n===1),faction.id+' duplicate edge');
}
console.log({nBranches,nEdges,nNodes,maxHeight,minWidth,overlaps:overlaps.length});
if(overlaps.length)console.log(overlaps.slice(0,10));
assert.equal(overlaps.length,0,'collinear arrow overlaps');
