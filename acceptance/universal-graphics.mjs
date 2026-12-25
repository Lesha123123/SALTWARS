import assert from 'node:assert/strict';
import {readFileSync} from 'node:fs';
import {createGraphicsPreferences,graphicsFor,variantAsset,fieldPixelRatio} from '../web/edition.js';
const prefix='contour-v2-game-';
class Store{
 constructor(entries={}){this.values=new Map(Object.entries(entries));}
 get length(){return this.values.size;}
 key(i){return [...this.values.keys()][i]??null;}
 getItem(k){return this.values.get(k)??null;}
 setItem(k,v){this.values.set(k,String(v));}
 removeItem(k){this.values.delete(k);}
}
const make=(old={})=>new Store(Object.fromEntries(Object.entries(old).map(([k,v])=>[prefix+k,v])));
const A=make({quality:'ultra'}),B=make(),a=createGraphicsPreferences(A),b=createGraphicsPreferences(B);
assert.equal(a.mode(),'full');assert.equal(a.quality(),'ultra');assert.equal(b.mode(),'full');assert.equal(b.quality(),'normal');
assert(a.selectEdition('lite'));assert(a.selectQuality('minimal'));assert(!a.selectQuality('ultra'));assert.equal(a.quality(),'minimal');
assert.equal(b.mode(),'full');assert.equal(b.quality(),'normal');assert.equal(B.getItem(prefix+'edition'),null);
assert(a.selectEdition('full'));assert.equal(a.quality(),'ultra');assert(a.selectEdition('lite'));assert.equal(a.quality(),'minimal');
assert.equal(createGraphicsPreferences(A).mode(),'lite');assert.equal(createGraphicsPreferences(A).quality(),'minimal');
assert.equal(createGraphicsPreferences(make({'lite-quality':'minimal'})).mode(),'lite');
assert.equal(createGraphicsPreferences(make({'quality':'normal','lite-quality':'minimal'})).mode(),'full');
assert.equal(createGraphicsPreferences(make({'light':'1'})).quality(),'light');
assert.equal(createGraphicsPreferences(make({'edition':'lite','quality':'ultra'})).quality(),'light');
const denied=createGraphicsPreferences({getItem(){throw Error('denied')},setItem(){throw Error('denied')}});
assert(denied.selectEdition('lite'));assert(denied.selectQuality('minimal'));assert.equal(denied.quality(),'minimal');
const full=graphicsFor(false),lite=graphicsFor(true);
assert.deepEqual(Object.keys(full),['ultra','normal','light','minimal']);assert.deepEqual(Object.keys(lite),['light','minimal']);
assert.deepEqual([lite.light.radarMS,lite.minimal.radarMS],[110,130]);
for(const p of [...Object.values(full),...Object.values(lite)])assert.equal(fieldPixelRatio(1920,952,1,p),1,'all editions use a CSS-native field at observed desktop size');
assert.equal(variantAsset('visual/dams77.webp',true),'./assets/lite/visual/dams77.webp');
assert.equal(variantAsset('visual/dams77.webp',false),'./assets/visual/dams77.webp');
// Real diagnostics functions: same quality and canvas size, only edition
// changes. Both the legacy LAN envelope and the detailed local JSON must
// separate the intervals so Full Light is never merged with Lite Light.
globalThis.localStorage=new Store();globalThis.sessionStorage=new Store();globalThis.document={hidden:false,addEventListener(){}};
const {frameMetric,takeMetrics}=await import('../web/metrics.js');
const {localMetrics}=await import('../web/local-metrics.js');
assert(localMetrics.enable());
const snap={phase:'game',round:1,you:1,code:'SECRET_ROOM',config:{map:'dams',mode:'teams',objective:'elimination'},game:{tick:1,entities:[],scores:[],over:false}};
let at=0;
for(const isLite of [false,true,false]){
 for(let i=0;i<30;i++){at+=20;frameMetric(snap,snap.game,'light',isLite,{width:800,height:600},20,5,at,1);}
}
const legacy=takeMetrics(at);
assert.deepEqual(legacy.map(x=>[x.lite,x.quality,x.frames]),[[false,'light',30],[true,'light',29],[false,'light',29]]);
assert(legacy.every(x=>Object.keys(x).length===17));
const local=JSON.parse(localMetrics.exportJSON()),windows=local.matches[0].windows;
assert.deepEqual(windows.map(x=>[x.edition,x.quality,x.frames]),[['full','light',30],['lite','light',29],['full','light',29]]);
assert(!JSON.stringify(legacy).includes(local.installation));assert(!JSON.stringify(local).includes('SECRET_ROOM'));
localMetrics.disable();
const load=n=>readFileSync(new URL('../web/'+n,import.meta.url),'utf8');
assert(load('game.js').includes('data-action="edition:lite"')&&load('game.js').includes('painter.setEdition(lite)'));
assert(load('game.css').includes('assets/lite/visual/sites.webp')&&load('game.css').includes('assets/lite/visual/growth.webp'));
for(const map of ['ring','delta','quarry','dams','reservoir'])assert(load('lobby.css').includes('assets/lite/visual/'+map+'-mini.webp'));
// The game still switches art variants, but the Atlas uses the approved
// full-resolution originals and disables continuous lighting in Lite.
assert(load('encyclopedia.js').includes('const atlasMedia=originalAtlasMedia;'));
assert(!load('encyclopedia.js').includes('./assets/lite/atlas/'));
console.log('PASS isolated/persisted Full/Lite preferences, legacy migration and storage denial; Lite radar intervals and sharp field and distinct asset paths; actual edition-only profile splits, unchanged legacy envelope and local privacy.');
