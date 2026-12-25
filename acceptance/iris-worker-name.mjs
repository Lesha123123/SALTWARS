// Narrow non-browser check: actual name selection, guide and help markup.
// Arguments: actual Classic/Expanded Rules export; actual CLI guide export.
import assert from 'node:assert/strict';
import {readFileSync} from 'node:fs';
import vm from 'node:vm';
const rules=JSON.parse(readFileSync(process.argv[2],'utf8'));
const guide=JSON.parse(readFileSync(process.argv[3],'utf8'));
const game=readFileSync(new URL('../web/game.js',import.meta.url),'utf8');
const app=readFileSync(new URL('../web/app.js',import.meta.url),'utf8');
const enc=readFileSync(new URL('../web/encyclopedia.js',import.meta.url),'utf8');
function between(source,a,b){const start=source.indexOf(a),end=source.indexOf(b,start);assert(start>=0&&end>start,[a,b]);return source.slice(start,end);}
const script=between(game,'const guides=[','export function researchTooltipData(')+between(game,' function playsIris()',' function passive(')+between(game,' function name(k',' function allied(')+between(game,' function paintGuide()',' const isThreatEvent=')+between(game,' function modalHtml(kind)',' function openModal(kind)');
const ctx=vm.createContext({rules:rules.expanded,arena:false,you:1,players:new Map([[1,{faction:'prism'}]]),state:{w:130},touch:false,stage:0,helpDone:false,canChoose:()=>true,workers:()=>[],fields:{guide:{hidden:true,innerHTML:'',contains:()=>false}},properties:{},document:{activeElement:null},icon:()=>'',elimination:()=>true,teamSignals:()=>false});
vm.runInContext(script,ctx);
assert.equal(vm.runInContext("name('worker')",ctx),'Ткач');
for(const touch of [false,true])for(const stage of [0,1]){
  ctx.touch=touch;ctx.stage=stage;vm.runInContext('paintGuide()',ctx);
  assert(ctx.fields.guide.innerHTML.includes('Ткача'));
  assert(!ctx.fields.guide.innerHTML.includes('Собирател'));
}
const help=vm.runInContext("modalHtml('help')",ctx);
assert(help.includes('Ткачи закладывают фундамент')&&help.includes('мощность делится между стройками')&&!help.includes('Собирател'));
ctx.rules=rules.classic;ctx.stage=0;assert.equal(vm.runInContext("name('worker')",ctx),'Собиратель');
assert(!vm.runInContext("modalHtml('help')",ctx).includes('Ткачи закладывают фундамент'));
// The independent lobby exercise is a Forge example; its explanatory copy
// gives the correct Iris role without implying Iris workers mine.
const exercises=vm.runInNewContext(between(app,'const lessons = [','  guide.classList')+'\nlessons',{rules:rules.expanded});
assert(exercises[0].text.includes('Ткачи закладывают фундамент')&&exercises[0].text.includes('У Ириса соль добывают Сифоны'));
const items=new Map(guide.entries.map(e=>[e.id,e]));
const worker=items.get('prism:worker');assert.equal(worker.name,'Ткач');assert.equal(worker.stats.cost,50);assert.equal(worker.role,'Строительство');assert.equal(worker.desc,rules.expanded.rosters.prism.worker.desc);
const ec=vm.createContext({URLSearchParams,entries:items,factions:new Map(guide.factions.map(f=>[f.id,f])),location:{hash:'#entry=prism%3Aworker&scope=all'},route:{},history:{state:null},Intl});
vm.runInContext(between(enc,'function href(','const isEvolution')+between(enc,'const isEvolution','const catalogType'),ec);
assert.equal(vm.runInContext('parseRoute().item.id',ec),'prism:worker');
assert.equal(vm.runInContext('parseRoute().item.name',ec),'Ткач');
console.log('PASS actual HUD name and Classic fallback, four guide text variants, current help, lobby lesson, canonical guide name/role/price and unchanged encyclopedia route ID. Mock only, not browser rendering.');
