import {test} from 'node:test';
import assert from 'node:assert/strict';
import fs from 'node:fs';
import {selectionSight} from '../web/game.js';

test('selected building uses public construction rule until readiness, then full sight',()=>{
 const building={speed:0,sight:10},carrier={speed:.6,sight:10},siphon={speed:0,sight:0};
 for(const progress of [0,.5,.998]) assert.equal(selectionSight(building,progress,4),4);
 assert.equal(selectionSight(building,1,4),10);
 assert.equal(selectionSight(carrier,1,4),10);
 assert.equal(selectionSight({speed:2,sight:10},.5,4),0);
 assert.equal(selectionSight(siphon,.5,4),0);
 assert.equal(selectionSight(building,.5,0),10); // no new Classic override
});
test('real HUD reads static rule and refreshes the selected card at completion',()=>{
 const source=fs.readFileSync(new URL('../web/game.js',import.meta.url),'utf8');
 assert.match(source,/const liveSight=selectionSight\(spec,e.build,state\?\.w>89\?rules\.constructionSight:0\);/);
 assert.match(source,/attackDamageOverride\+':'\+\(e\.build<1\)\)\.join/);
 assert.match(source,/carrier:\['Носитель','Летает над скалами, даёт 8 мест и обзор; не атакует'\]/);
});
