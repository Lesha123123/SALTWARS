import assert from 'node:assert/strict';
import {readFileSync} from 'node:fs';
import vm from 'node:vm';
import {hullSlot} from '../web/faction-visual.js';
import {irisVisualRise} from '../web/game-world.js';
const source=readFileSync(new URL('../web/game-world.js',import.meta.url),'utf8');
const body=source.slice(source.indexOf('const factionArt='),source.indexOf('const edge=',source.indexOf('function drawDrone(c,k,faction,blink)')));
const traces=new Set();
for(const [kind,slot,r,working] of [['heavy',1,.47],['guard',5,.35],['pulse',8,.29],['worker',0,.26],['worker',10,.26,true],['scout',4,.30],['observer',9,.28]]){
 assert.equal(hullSlot('prism',kind,!!working),slot);assert(irisVisualRise('prism',kind,r)>0);
 const points=[];let balance=0;
 const canvas={save(){balance++},restore(){balance--},scale(){}};
 const box={canvas,path(c,pts,color){assert(pts.length>=3&&color);assert(pts.flat().every(Number.isFinite));points.push([pts,color]);}};
 vm.runInNewContext(body+'\ndrawDrone(canvas,'+JSON.stringify(kind)+',"prism",'+!!working+');',box);
 assert.equal(balance,0);assert(points.length>=8);traces.add(JSON.stringify(points));
}assert.equal(traces.size,7);
console.log('PASS 6 distinct Iris fallback silhouettes plus working-bead variation, native atlas slots and rise.');
