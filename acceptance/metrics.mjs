import assert from 'node:assert/strict';
globalThis.document={getElementById:()=>({}),hidden:false,addEventListener(){}};
const {setupMetrics,frameMetric,takeMetric,takeMetrics,delay}=await import('../web/metrics.js');
const box={};setupMetrics(box);
function play(gap){
 for(let i=0;i<3000/gap;i++)frameMetric({phase:'game',round:2,code:'SECRET'},{tick:30,entities:[{},{}]},'light',true,{width:1280,height:720},gap,7,i*gap);
 return takeMetric(3000);
}
assert.equal(play(20).frames,150);box.onclick();assert.equal(play(20),undefined);
box.onclick();delay(15);
let a=play(20), b=play(50);
assert.equal(a.frames,150);assert.equal(b.frames,60);assert.equal(b.slow,60);
assert.equal(a.ms,3000);assert.equal(a.rtt,15);assert.equal(a.draw,1050);
assert(!JSON.stringify(a).includes('SECRET'));
console.log('Extra LAN bytes per 3 s:',Buffer.byteLength(JSON.stringify({metric:a}))-2);
document.hidden=true;assert.equal(play(20),undefined);

document.hidden=false;
let tick=90;
function slice(quality,dpr,w,h,from,to,round=3,gap=20){
 for(let at=from;at<to;at+=20)frameMetric({phase:'game',round,code:'SECRET'}, {tick,entities:[]}, quality,false,{width:w,height:h},gap,7,at,dpr);
}
slice('light',.8,800,600,0,500);
slice('ultra',1,1000,750,500,1000);
slice('light',.8,800,600,1000,1500);
slice('light',.71,710,530,1500,2000,3,200);
slice('light',.68,710,530,2000,2500);
const slices=takeMetrics(2500);
assert.deepEqual(slices.map(s=>[s.quality,s.width,s.height,s.dprMilli]), [
 ['light',800,600,800],['ultra',1000,750,1000],['light',800,600,800],['light',710,530,710],['light',710,530,680]
]);
assert.deepEqual(slices.map(s=>s.frames),[25,24,24,24,24]);
assert.equal(new Set(slices.map(s=>s.run)).size,5);
assert(!JSON.stringify(slices).includes('SECRET'));
assert.equal(takeMetrics(2500),undefined);
slice('light',.68,710,530,2500,3000);
const continuation=takeMetrics(3000)[0];assert.equal(continuation.run,slices.at(-1).run);
slice('ultra',1,1000,750,3000,3040); // too short to report; still breaks continuity
slice('light',.68,710,530,3040,3600);
const afterShort=takeMetrics(3600);
assert.equal(afterShort.length,1);assert.notEqual(afterShort[0].run,continuation.run);
slice('light',.68,710,530,3600,4000,3);
slice('light',.68,710,530,4000,4500,4); // no carryover from previous round
assert.deepEqual(takeMetrics(4500).map(s=>s.round),[4]);
slice('light',.68,710,530,4500,5000,4);
const legacy=takeMetric(5000);assert(!('run' in legacy)&&!('dprMilli' in legacy));
slice('light',.68,710,530,5100,5500,4);
box.onclick();assert.equal(takeMetrics(5500),undefined);
console.log('PASS profile return, dynamic DPR, same-width DPR, short segments, drain, opt-out and legacy shape.');
