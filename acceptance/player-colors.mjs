import {test} from 'node:test';
import assert from 'node:assert/strict';
import {playerColor,legacyPlayerColor,colorPickerHTML,paintPlayerRing} from '../web/player-color.js';

// Palette is authoritative in /api/rules; this deliberately small fixture
// proves rendering/occupancy logic without a duplicate production palette.
test('picker marks own selection, disables other seats including bots and preserves all swatches',()=>{
 const palette=Array.from({length:10},(_,i)=>({hex:'#ab00'+String(i).padStart(2,'0'),name:'цвет '+i}));
 const players=[{id:1,color:palette[9].hex},{id:2,color:palette[0].hex,faction:'bastion'},{id:3,color:palette[3].hex,bot:true,faction:'bastion'}];
 const html=colorPickerHTML(palette,players,1);
 assert.equal((html.match(/data-player-color=/g)||[]).length,10);
 assert.equal((html.match(/disabled/g)||[]).length,2);
 assert.match(html,new RegExp('data-player-color="'+palette[9].hex+'".*?aria-pressed="true"'));
 assert.match(html,new RegExp('data-player-color="'+palette[0].hex+'".*?aria-pressed="false" disabled'));
 const changedHTML=colorPickerHTML(palette,players.filter(p=>p.id!==3),1);
 assert.equal((changedHTML.match(/disabled/g)||[]).length,1);
 assert.equal(playerColor({...players[0],faction:'forge'}),playerColor({...players[0],faction:'prism'}));
 assert.notEqual(playerColor(players[1]),playerColor(players[2]));
 assert.equal(legacyPlayerColor(2),'#ff785e');
 assert.equal(playerColor({id:2}),legacyPlayerColor(2));
 assert.equal(playerColor({id:2,color:'" onload=bad'}),legacyPlayerColor(2));
});

function canvasSpy(){
 const strokes=[];let shape;
 const ctx={save(){},restore(){},beginPath(){},ellipse(...a){shape=a},stroke(){strokes.push({path:[...shape],ink:this.strokeStyle,width:this.lineWidth})}};
 return {ctx,strokes};
}
test('selected ground ring has genuine CSS-pixel minimum, owner stripe, and front/back visibility',()=>{
 for(const z of [4,8,18,47,120])for(const r of [.30,.87]){
  const {ctx,strokes}=canvasSpy();
  paintPlayerRing(ctx,10,20,r,z,'#5276da',true,'back');
  paintPlayerRing(ctx,10,20,r,z,'#5276da',true,'front');
  const selection=strokes.filter(x=>x.ink==='#d5fff1'),owner=strokes.filter(x=>x.ink==='#5276da');
  assert.equal(selection.length,2);assert.equal(owner.length,1);
  assert(selection.every(s=>s.width*z>=3.2-1e-8));
  assert(owner[0].width*z>=2.45-1e-8);
  assert.equal(selection[0].path[0],10);assert.equal(selection[0].path[1],20+r*.25);
  assert.equal(selection[0].path[5],Math.PI);assert.equal(selection[1].path[5],0);
  assert(selection.every(s=>s.path[2]*z>=6.6-1e-8&&s.path[3]*z>=4.7-1e-8));
 }
});
test('unselected unit and building have different owner stripes, no false selection',()=>{
 const a=canvasSpy(), b=canvasSpy();
 paintPlayerRing(a.ctx,10,20,.3,8,'#59dfc6',false,'front');
 paintPlayerRing(b.ctx,11,20,.87,8,'#f08dcc',false,'front');
 assert.equal(a.strokes.length,2);assert.equal(b.strokes.length,2);
 assert.equal(a.strokes.at(-1).ink,'#59dfc6');assert.equal(b.strokes.at(-1).ink,'#f08dcc');
 assert(!a.strokes.some(s=>s.ink==='#d5fff1'));
 assert(a.strokes.at(-1).width*8>=1.75);
});
