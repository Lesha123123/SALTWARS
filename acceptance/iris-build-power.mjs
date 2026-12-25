import assert from 'node:assert/strict';
import {readFile} from 'node:fs/promises';
// Actual pure HUD label and client decoder, no browser/live UI.
const game=await readFile(new URL('../web/game.js',import.meta.url),'utf8');
const a=game.indexOf('export function irisConstructionWarning'),b=game.indexOf('const buildApproachRadius=',a);assert(a>=0&&b>a);
const {irisConstructionWarning,irisBuildDisplayPercent}=await import('data:text/javascript;base64,'+Buffer.from(game.slice(a,b)).toString('base64'));
assert.equal(irisConstructionWarning(undefined),'');assert.equal(irisConstructionWarning({workers:0,sites:0}),'');
assert.equal(irisConstructionWarning({workers:3,sites:3}),'');assert.equal(irisConstructionWarning({workers:3,sites:1}),'');
assert(irisConstructionWarning({workers:2,sites:3}).includes('67%'));assert(irisConstructionWarning({workers:1,sites:3}).includes('33%'));assert(irisConstructionWarning({workers:0,sites:3}).includes('стройка приостановлена'));
assert.equal(irisConstructionWarning({workers:-1,sites:1}),'');
assert.equal(irisBuildDisplayPercent(.998,true),99);assert.equal(irisBuildDisplayPercent(.9995,true),99);assert.equal(irisBuildDisplayPercent(1,true),100);
assert.equal(irisBuildDisplayPercent(.994,true),99);assert.equal(irisBuildDisplayPercent(.5,true),50);
assert.equal(irisBuildDisplayPercent(.998,false),100); // unchanged old/other-race path
assert(game.includes('irisBuildDisplayPercent(e.build,ownOrdinary&&!!state.irisConstruction)'));
const {applyDelta}=await import('../web/net.js');
const old={phase:'game',viewRev:0,you:1,players:[{id:1,faction:'prism'}],host:1,game:{tick:4,w:2,h:2,fog:'2222',terrain:'....',entities:[],events:[],scores:[{id:1,out:false}]}};
const msg={base:1,seq:2,t:4};
const oldResult=applyDelta(old,1,msg,false,false,false);assert.equal(oldResult.game.irisConstruction,undefined);assert.equal(irisConstructionWarning(oldResult.game.irisConstruction),'');
const own=applyDelta(old,1,{...msg,ic:{workers:1,sites:3}},false,false,false);assert.deepEqual(own.game.irisConstruction,{workers:1,sites:3});assert.equal(old.game.irisConstruction,undefined);
const zero=applyDelta(own,1,{...msg,ic:{workers:0,sites:3}},false,false,false);assert.deepEqual(zero.game.irisConstruction,{workers:0,sites:3});assert(irisConstructionWarning(zero.game.irisConstruction).includes('Нет Ткачей'));assert.deepEqual(own.game.irisConstruction,{workers:1,sites:3});
const next=applyDelta(zero,2,{base:2,seq:3,t:5},false,false,false);assert.deepEqual(next.game.irisConstruction,zero.game.irisConstruction);
const out=applyDelta(next,3,{base:3,seq:4,t:6,ic:null,s:[{id:1,out:true}]},true,true,true);assert(!('irisConstruction' in out.game));assert.equal(irisConstructionWarning(out.game.irisConstruction),'');assert.deepEqual(next.game.irisConstruction,{workers:0,sites:3});
const stillOut=applyDelta(out,4,{base:4,seq:5,t:8},true,true,true);assert(!('irisConstruction' in stillOut.game));
assert.throws(()=>applyDelta(old,1,{...msg,ic:null},false,false,false));
for(const ic of [{workers:-1,sites:3},{workers:1.5,sites:3},{workers:0,sites:5},{workers:0},true])assert.throws(()=>applyDelta(own,1,{...msg,ic},false,false,false));
const foreign={...old,players:[{id:1,faction:'forge'},{id:2,faction:'prism'}]};
for(const previous of [foreign,{...old,disposition:'watching'},out])assert.throws(()=>applyDelta(previous,1,{...msg,t:previous.game.tick,ic:{workers:0,sites:1}},false,false,false));
assert(game.includes('irisConstructionWarning(state.irisConstruction)')&&game.includes('Кристаллический поток'));
console.log('PASS actual warning 1/3, 2/3, zero, full/absent; real private delta introduce/change/zero/null-clear, old/no-field and malformed/out/foreign; own frozen .998=99%, completion/other labels unchanged. Mock only.');
