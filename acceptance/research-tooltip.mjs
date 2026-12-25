import assert from 'node:assert/strict';
import {readFile} from 'node:fs/promises';
import {researchTooltipData,researchDescriptionMarkup,researchAffectedIcon} from '../web/game.js';
const names={repairer:'Сварщик',suppressor:'Залп',interceptor:'Сокол',observer:'Око',guard:'Богомол',shield:'Скарабей',yard:'Роддом',lab:'Щель',depot:'Пузо',bastion_carrier:'Носитель'};
const display=(kind,mod)=>mod==='carrier'?'Носитель':names[kind]||kind;
const tech={id:'field_repair',faction:'forge',name:'Полевая инженерия',desc:'Открывает Залп. Сварщики восстанавливают 7 вместо 4 здоровья.',cost:120,seconds:20,affected:[{kind:'repairer'},{kind:'suppressor'}]};
let tip=researchTooltipData(tech,'U','Не хватает 20 соли',display);
assert.equal(tip.title,tech.name);assert.equal(tip.key,'U');assert.equal(tip.meta,'120 соли · 20 с');
assert.deepEqual(tip.affected.map(x=>x.name),['Сварщик','Залп']);assert.equal(tip.status,'Не хватает 20 соли');
assert.equal(researchDescriptionMarkup(tech.desc,tip.affected),'Открывает <strong>Залп</strong>. <strong>Сварщики</strong> восстанавливают 7 вместо 4 здоровья.');
assert.equal(researchDescriptionMarkup('<script>Око</script> в движении.',[{name:'Око'}]),'&lt;script&gt;<strong>Око</strong>&lt;/script&gt; в движении.');
const gate={id:'gate',faction:'prism',name:'Активная Щель',desc:'Новые юниты выходят через связанную Щель.',cost:0,seconds:0,affected:[{kind:'lab',mod:'gate'}]};
tip=researchTooltipData(gate,'','',display);assert.equal(tip.meta,'Бесплатно · Сразу');assert.equal(tip.key,'');assert(!tip.status);
const sym={id:'bastion_symbiosis',faction:'bastion',name:'Симбиоз',desc:'Открывает Звено.',cost:140,seconds:25,affected:[{kind:'guard'},{kind:'shield'}]};
assert.deepEqual(researchTooltipData(sym,'U','',display).affected.map(x=>x.name),['Богомол','Скарабей']);
const carrier={id:'carrier',faction:'bastion',name:'Носитель',desc:'Пузо превращается в медленный летающий Носитель. 8 мест; обзор 10 м.',cost:100,seconds:12,affected:[{kind:'bastion_carrier'}]};
assert.equal(researchTooltipData(carrier,'','',display).affected[0].name,'Носитель');
assert.deepEqual(researchTooltipData({...tech,affected:[{kind:'repairer'},{kind:'repairer'},{kind:'<bad>'}]},'U','',display).affected.map(x=>x.name),['Сварщик']);
const src=await readFile(new URL('../web/game.js',import.meta.url),'utf8'),css=await readFile(new URL('../web/game.css',import.meta.url),'utf8');
assert(src.includes('researchAttrs(tech,')&&src.includes('researchAttrs(entry,')&&src.includes('rules.specializations'));
assert(src.includes('focusin')&&src.includes('pointerover')&&src.includes('pointerout')&&src.includes('dismissPurchaseTip()'));
assert(src.includes('researchDescriptionMarkup(lines[2]')&&src.includes('researchAffectedIcon(e.kind,target.dataset.purchaseFaction,e.mod,state.w)'));
assert(css.includes('game-purchase-affected')&&css.includes('pointer-events:none')&&css.includes('game-purchase-tip[data-research="true"]'));
console.log('PASS canonical research tooltip content/hash-safe highlighting, affected images metadata, keyboard key/no fabricated key, free toggle and accessibility wiring; no browser pixels claimed.');

if(process.argv[2]){
 const rules=JSON.parse(await readFile(process.argv[2],'utf8'));
 assert.equal(rules.technologies.length,4);assert.equal(rules.specializations.length,13);
 const actual=[...rules.technologies,...rules.specializations];
 for(const entry of actual){
  const lookup=(kind,mod)=>mod&&rules.specializations.find(e=>e.faction===entry.faction&&e.id===mod)?.name||rules.sites[entry.faction]?.[kind]?.name||rules.rosters[entry.faction]?.[kind]?.name||rules.kinds[kind]?.name;
  const t=researchTooltipData(entry,rules.technologies.includes(entry)?'U':'','',lookup);
  assert(t.title&&t.body&&t.meta&&t.affected.length,`${entry.faction}:${entry.id}`);
  assert.equal(t.affected.length,entry.affected.length);
  for(const e of t.affected){assert(lookup(e.kind));assert(researchAffectedIcon(e.kind,entry.faction,e.mod,154).includes('<'));}
 }
 assert(researchAffectedIcon('bastion_larva','bastion',null,154).includes('fc-actual-larva'));
 assert(researchAffectedIcon('bastion_tumor','bastion',null,154).includes('fc-actual-tumor'));
 console.log('PASS all 17 real canonical StandardRules technologies/modules/evolutions, actual affected names/metadata and portrait paths.');
}
