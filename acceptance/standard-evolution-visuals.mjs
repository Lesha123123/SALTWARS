import assert from 'node:assert/strict';
import {readFileSync} from 'node:fs';
import {hullPortrait,standardEvolutionSlot,standardVisualBoard} from '../web/faction-visual.js';
import {visibleForbiddenSlime} from '../web/game-world.js';
const choices=[['yard','',7],['depot','uterus',0],['tower','ridge',1],['tower','stinger',2],['node','overgrowth',3],['hq','queen',4],['yard','hatch',5],['yard','flesh',6]];
// Current map definitions: Ring/Reservoir/Quarry/Dams are 154, Delta 178;
// Classic sizes come from the historical player-count function. No public
// per-frame ruleset bit exists; the game already uses this width split.
for(const w of [154,154,154,154,178,130]){
 assert(standardVisualBoard(w));
 assert.equal(standardEvolutionSlot('bastion','yard',undefined,w),7);
 assert.equal(standardEvolutionSlot('bastion','yard','unknown',w),-1);
 for(const [kind,mod,idx] of choices){
  assert.equal(standardEvolutionSlot('bastion',kind,mod,w),idx);
  assert.match(hullPortrait(kind,'bastion',mod,w),/fc-standard-evolution/);
  assert.equal(standardEvolutionSlot('forge',kind,mod,w),-1);
  assert.equal(standardEvolutionSlot('bastion','worker',mod,w),-1);
 }
 assert.match(hullPortrait('hq','bastion','mother',w),/fc-evolution-organ/); // new mature brood shape, actual larvae stay separate
 assert.match(hullPortrait('node','bastion','tumors',w),/fc-evolution-organ/); // visible paired buds, actual Tumor actors stay separate
 assert.match(hullPortrait('bastion_carrier','bastion',undefined,w),/fc-ostov-carrier/);
}
for(const w of [65,77,89,undefined]){
 assert(!standardVisualBoard(w));
 assert.match(hullPortrait('yard','bastion',undefined,w),/fc-sites/);
 for(const [kind,mod] of choices)assert.equal(standardEvolutionSlot('bastion',kind,mod,w),-1);
 for(const [kind,mod] of [['hq','mother'],['hq','queen'],['yard','hatch'],['yard','flesh'],['depot','glut'],['depot','stomach'],['tower','acid'],['tower','spike'],['node','fungus'],['node','nerve']]){
  assert.equal(hullPortrait(kind,'bastion',mod,w),hullPortrait(kind,'bastion',mod));assert.match(hullPortrait(kind,'bastion',mod,w),/fc-growth/);
 }
}
const w=154,h=154,seen=81*w+80,hidden=seen+1,remembered=seen+2;
const fog='0'.repeat(seen)+'201'+'0'.repeat(w*h-seen-3);
const a=visibleForbiddenSlime(`${seen},1;`,fog,w,h),b=visibleForbiddenSlime(`${seen},3;${w*h},1;-1,2;${seen},-1;${seen},1,1;`,fog,w,h);
assert(a&&b&&a[seen]===1&&b[seen]===1&&!b[hidden]&&!b[remembered]);assert.deepEqual(a,b);
assert.equal(visibleForbiddenSlime(`${hidden},2;`,fog,w,h),null);
assert.equal(visibleForbiddenSlime(`${seen},1;`,'0'.repeat(w*h),w,h),null);
assert.equal(visibleForbiddenSlime('0,1;','2'.repeat(65*65),65,65),null);
const css=readFileSync(new URL('../web/game.css',import.meta.url),'utf8'),js=readFileSync(new URL('../web/game.js',import.meta.url),'utf8');
assert(css.includes("fc-standard-evolution{background-image:url('./assets/visual/standard-evolutions.webp');background-size:400% 200%}"));
assert(js.includes('hullPortrait(e.kind,player.faction,e.mod,state?.w)'));
console.log('PASS Standard 8 exact kind/mod selectors, unchanged Classic HUD classes, actual Carrier/Tumors/Mother carry-through, all current/historical widths and private visible-cell counterfactual.');
