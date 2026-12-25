import assert from 'node:assert/strict';
import {readFile} from 'node:fs/promises';
import {irisConstructionStatus,paintIrisConstructionStatus,irisConstructionWarning} from '../web/game.js';

const cases=[
 {workers:4,sites:2,tempo:100,state:'full',caption:''},
 {workers:1,sites:2,tempo:50,state:'limited',caption:''},
 {workers:3,sites:5,tempo:60,state:'limited',caption:''},
 {workers:2,sites:3,tempo:67,state:'limited',caption:''},
 {workers:0,sites:2,tempo:0,state:'paused',caption:'Нет Ткачей'},
 {workers:3,sites:0,tempo:null,state:'idle',caption:'Нет обычных строек'},
 {workers:0,sites:0,tempo:null,state:'idle',caption:'Нет обычных строек'},
];
for(const {workers,sites,...rest} of cases)assert.deepEqual(irisConstructionStatus({workers,sites}),{workers,sites,...rest});
for(const info of [undefined,null,{}, {workers:-1,sites:4},{workers:1,sites:-1},{workers:0.5,sites:2}])assert.equal(irisConstructionStatus(info),null);
assert.equal(irisConstructionStatus({workers:199,sites:200}).tempo,99); // no false full
assert.equal(irisConstructionStatus({workers:1,sites:500}).tempo,1); // no false pause

function panelMock(){
 const child=new Map(['workers','sites','tempo','caption'].map(k=>[k,{textContent:'',hidden:k==='caption'}]));
 return {hidden:true,dataset:{},child,querySelector(sel){return child.get(sel.slice('[data-flow-'.length,-1))}};
}
const panel=panelMock();
for(const c of cases){
 paintIrisConstructionStatus(panel,c,true);
 assert(!panel.hidden);
 assert.deepEqual(['workers','sites','tempo'].map(k=>panel.child.get(k).textContent),[String(c.workers),String(c.sites),c.tempo===null?'—':c.tempo+'%']);
 assert.equal(panel.dataset.flowState,c.state);
 assert.equal(panel.child.get('caption').textContent,c.caption);
 assert.equal(panel.child.get('caption').hidden,!c.caption);
}
paintIrisConstructionStatus(panel,{workers:1,sites:2},false);
assert(panel.hidden);assert(!('flowKey' in panel.dataset));assert([...panel.child.values()].every(e=>e.textContent===''));
paintIrisConstructionStatus(panel,undefined,true);assert(panel.hidden);
paintIrisConstructionStatus(null,{workers:3,sites:4},true); // old arena has no macro

// Drive the actual production HUD dispatcher with a minimal DOM harness.
// Contextual placement instructions must remain independent from capacity.
const game=await readFile(new URL('../web/game.js',import.meta.url),'utf8');
const body=game.slice(game.indexOf(' function paintHUD(){'),game.indexOf(' function paintStations('));
const construct=new Function('paintIrisConstructionStatus','irisConstructionWarning','panelMock',`
 const irisFlow=panelMock(),macro={hidden:false},mouseTip={textContent:''},state={irisConstruction:{workers:3,sites:1}},fields={commandhint:{hidden:true,innerHTML:''},guide:{classList:{toggle(){}}}},properties={};
 let mode=null,allowed=true,race='prism',buildMenu=false,touchOrders=false,homeCue=null,queueOpen=false,hover={placement:'bad',mixed:null};
 const canChoose=()=>allowed,playsIris=()=>race==='prism',producers=()=>[],workers=()=>[],movers=()=>[],picked=()=>[];
 const updateSelection=()=>{},updateActions=()=>{},updateGroups=()=>{},markActions=()=>{},paintGuide=()=>{},clearPlacementToast=()=>{},hideHomeCue=()=>{};
 const teamSignals=()=>false,findPingChoice=()=>null,safe=String,icon=x=>x,name=x=>x,buildHintText=()=>'Запрещённая клетка',label={},opText={},pingChoices=[];
 ${body}
 return {paintHUD,irisFlow,macro,fields,state,setMode:v=>{mode=v},setAllowed:v=>{allowed=v},setRace:v=>{race=v}};
`);
const h=construct(paintIrisConstructionStatus,irisConstructionWarning,panelMock);
h.paintHUD();assert(!h.irisFlow.hidden);assert.equal(h.irisFlow.child.get('tempo').textContent,'100%');assert(h.fields.commandhint.hidden);
h.setMode({kind:'yard'});h.state.irisConstruction={workers:2,sites:3};h.paintHUD();
assert.equal(h.irisFlow.child.get('tempo').textContent,'67%');assert(!h.fields.commandhint.hidden);assert(h.fields.commandhint.innerHTML.includes('Запрещённая клетка'));
h.state.irisConstruction={workers:0,sites:3};h.paintHUD();
assert.equal(h.irisFlow.child.get('tempo').textContent,'0%');assert.equal(h.irisFlow.child.get('caption').textContent,'Нет Ткачей');
assert(h.fields.commandhint.innerHTML.includes('Запрещённая клетка'));
h.setMode(null);h.paintHUD();assert(h.fields.commandhint.innerHTML.includes('стройка приостановлена'));
h.setAllowed(false);h.paintHUD();assert(h.irisFlow.hidden);assert(h.fields.commandhint.hidden);
h.setAllowed(true);h.setRace('forge');h.paintHUD();assert(h.irisFlow.hidden);assert(h.fields.commandhint.hidden);
h.setRace('prism');h.state.irisConstruction=undefined;h.paintHUD();assert(h.irisFlow.hidden); // old rules/replays
assert(game.includes('data-iris-flow role="status"'));assert(game.includes('data-flow-caption hidden'));
console.log('PASS production private Iris flow reads 100/67/60/50/0/no construction; actual HUD mode retains red-placement guidance and capacity, hides stale private data for other factions/out/old.');
