// Actual module event handlers against canonical CLI entries. Simulates DOM
// focus removal on replaceChildren; an actual browser check is separate.
import assert from 'node:assert/strict';
import {readFileSync} from 'node:fs';
import vm from 'node:vm';
import {mountBranchTree,treeBranches} from '../web/atlas-tree.js';
const canonical=JSON.parse(readFileSync(process.argv[2],'utf8'));
const source=readFileSync(new URL('../web/encyclopedia.js',import.meta.url),'utf8');
const graph=source.slice(source.indexOf('function atlasTreeGraph('),source.indexOf('function atlasOverview('));
const context=vm.createContext({isEvolution:x=>x.category==='research'&&x.role==='Эволюция'});
vm.runInContext(graph,context);
const documentMock={activeElement:null,createElement:tag=>new Element(tag),createElementNS:(_,tag)=>new Element(tag),getElementById:id=>id==='tools'?{getBoundingClientRect:()=>({bottom:70})}:null};
globalThis.document=documentMock;
globalThis.window={innerHeight:768};
let chosenRect={top:100,bottom:152};
class Element{
 constructor(tag){
  this.tagName=tag;this.className='';this.children=[];this.dataset={};this.style={};this.attrs={};this.listeners={};
  this.classList={add:c=>this.className+=' '+c,toggle:(c,on)=>{const classes=new Set(this.className.split(' ').filter(Boolean));if(on)classes.add(c);else classes.delete(c);this.className=[...classes].join(' ');}};
 }
 append(...nodes){this.children.push(...nodes)}
 contains(el){return this===el||this.children.some(x=>x?.contains?.(el))}
 replaceChildren(...nodes){if(this.children.some(x=>x?.contains?.(documentMock.activeElement)))documentMock.activeElement=null;this.children=nodes}
 setAttribute(k,v){this.attrs[k]=String(v)}
 addEventListener(k,fn){this.listeners[k]=fn}
 click(){this.listeners.click?.()}
 focus(options){documentMock.activeElement=this;this.focusOptions=options;}
 getBoundingClientRect(){return chosenRect}
 scrollIntoView(options){this.scrollOptions=options}
}
const make=(tag,cls='',text='')=>{const x=new Element(tag);x.className=cls||'';x.textContent=text;return x;};
function nodes(root,cls){return [...(root.className.split(' ').includes(cls)?[root]:[]),...root.children.flatMap(x=>nodes(x,cls))]}
let cases=0;
for(const race of canonical.factions){
 const family=canonical.entries.filter(x=>x.faction===race.id),edges=context.atlasTreeGraph(family);
 const branches=treeBranches(family,edges);
 const owner=branches[0].owner;
 // A real outgoing edge to another primary branch, not present in the
 // source branch as an incoming-context node.
 const edge=edges.find(e=>owner.get(e.from)!==owner.get(e.to)&&!branches.find(b=>b.id===owner.get(e.from)).ids.includes(e.to));
 assert(edge,race.id+' must have cross-branch jump');
 const id=edge.from;
 let selected=null,view=mountBranchTree(family,edges,{make,portrait:()=>make('span'),name:x=>x.name,choose:x=>{selected=x.id;view.update(x);},faction:race});
 view.update(family.find(x=>x.id===id));
 let buttons=nodes(view.element,'atlas-branch-jump');assert(buttons.length,race.id);
 for(const [scenario,rect,focus] of [['visible',{top:100,bottom:152},true],['below',{top:800,bottom:852},true],['under-toolbar',{top:32,bottom:84},true],['unfocused',{top:800,bottom:852},false]]){
  chosenRect=rect;view.update(family.find(x=>x.id===id));
  buttons=nodes(view.element,'atlas-branch-jump');
  const source=buttons[0],outside=new Element('button');
  assert(source);
  if(focus)source.focus();else outside.focus();
  source.click();
  const target=nodes(view.element,'atlas-overview-node').find(b=>b.dataset.id===selected);
  assert(target,race.id+' selected canonical node exists in new branch');
  if(focus){
   assert.equal(documentMock.activeElement,target,race.id+' lost focus in '+scenario);
   assert.deepEqual(target.focusOptions,{preventScroll:true});
   if(scenario==='visible')assert.equal(target.scrollOptions,undefined);
   else assert.deepEqual(target.scrollOptions,{block:'nearest',inline:'nearest'});
  }else{
   assert.equal(documentMock.activeElement,outside,race.id+' stole unfocused click');
   assert.equal(target.scrollOptions,undefined);
  }
  cases++;
 }
}
console.log('PASS '+cases+' selected/cross-branch focus cases over all four races; visible target, below viewport, sticky toolbar, unfocused click (DOM witness only).');
