import assert from 'node:assert/strict';
globalThis.document={getElementById:()=>({}),hidden:false,addEventListener(){}};
const {setupMetrics,frameMetric,takeMetric,delay}=await import('../web/metrics.js');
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
