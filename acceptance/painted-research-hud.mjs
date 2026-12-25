import assert from 'node:assert/strict';import fs from 'node:fs';import vm from 'node:vm';
const js=fs.readFileSync(new URL('../web/game.js',import.meta.url),'utf8'),css=fs.readFileSync(new URL('../web/game.css',import.meta.url),'utf8'),atlas=fs.readFileSync(new URL('../web/encyclopedia.css',import.meta.url),'utf8');
const research=JSON.parse(fs.readFileSync(process.argv[2],'utf8')).entries.filter(x=>x.category==='research').map(e=>e.id);
const src=js.slice(js.indexOf(' const paintedResearch='),js.indexOf(' function button(action,symbol,'));
assert(src.includes(' function researchMark('));const render=vm.runInNewContext(src+';researchMark',{safe:s=>s});
for(const id of research){const [f,k]=id.split(':');assert(render(f,k).includes('data-game-research="'+id+'"'));const path='url("./assets/research-icons/'+f+'-'+k+'.webp")';assert(css.includes('[data-game-research="'+id+'"]{background-image:'+path+'}'));assert(atlas.includes('[data-atlas-research="'+id+'"]{background-image:'+path+'}'));}
for(const k of ['glut','stomach','acid','spike','fungus','nerve'])assert.equal(render('bastion',k),'');
assert(js.includes("mark|| (action.startsWith('build:')?hullPortrait(symbol,players.get(you)?.faction)||icon(symbol):icon(symbol))"));
assert(js.includes("researchMark(tech.faction,tech.id)||icon('tech')"));console.log('PASS 17 exact image keys shared between game controls and encyclopedia; six Classic branches preserve old vector symbol.');
