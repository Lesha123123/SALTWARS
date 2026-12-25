import assert from 'node:assert/strict';
import {readFileSync} from 'node:fs';
import {createHash} from 'node:crypto';
import {gunzipSync} from 'node:zlib';
import {validElevation} from '../web/net.js';
import {flatBuildElevation,buildCells} from '../web/game.js';
import {paintElevation,Battlefield,miniBounds} from '../web/game-world.js';

const w=100,h=100,n=w*h;
const s={w,h,terrain:'.'.repeat(n),fog:'2'.repeat(n),entities:[]};
assert(validElevation(s));assert(flatBuildElevation(s,50.5,50.5,.87));
const tags=Array(n).fill('l');
for(let y=0;y<h;y++)for(let x=51;x<w;x++)tags[y*w+x]=x===51?'r':'h';
tags[51+49*w]='c';
const height={...s,elevation:tags.join('')};
assert(validElevation(height));assert(!validElevation({...height,elevation:'h'}));assert(!validElevation({...height,elevation:'z'+height.elevation.slice(1)}));
assert(flatBuildElevation(height,49.5,50.5,.87));assert(flatBuildElevation(height,53.5,50.5,.87));
assert(!flatBuildElevation(height,51.5,50.5,.87));
assert(!flatBuildElevation(height,50.9,50.5,.101));assert(flatBuildElevation(height,50.9,50.5,.099));
const rules={kinds:{depot:{radius:.69}}};
const blocked=buildCells(height,50.5,50.5,'depot',rules,[],1,new Set());
assert.equal(blocked.find(c=>c.x===51&&c.y===50).blocked,true);
assert.equal(blocked.find(c=>c.x===50&&c.y===50).blocked,false);
assert(buildCells(height,51.5,50.5,'depot',rules,[],1).every(c=>c.blocked));
assert(buildCells(height,53.5,50.5,'depot',rules,[],1).every(c=>!c.blocked));
const raw=[];
const draw={fillStyle:'',fillRect(x,y,w,h){raw.push([this.fillStyle,x,y,w,h])}};
paintElevation(draw,'hlcr',2,2);
assert(raw.some(v=>v[0]==='#31445032'));
assert(raw.some(v=>v[0]==='#25364238'));
assert(raw.some(v=>v[0]==='#c7c28c42'));
const source=readFileSync(new URL('../web/game-world.js',import.meta.url),'utf8');
const ground=source.slice(source.indexOf(' drawGround(c,'),source.indexOf(' drawMini('));
assert(ground.indexOf('drawImage(this.elevationLayer')>=0&&ground.indexOf('drawImage(this.elevationLayer')<ground.indexOf('this.fogPixels:this.softFog()'));
const overview=source.slice(source.indexOf(' drawMini('),source.indexOf('export function actorBlend('));
assert(overview.indexOf('drawImage(this.elevationLayer')>=0&&overview.indexOf('drawImage(this.elevationLayer')<overview.indexOf('drawImage(this.fogPixels'));
console.log('PASS actual placement flat/ramp/one-pixel overlap, exposed red cells; static layer low/cliff/ramp, malformed fields rejected, no-field legacy accepted. Node mock only.');

// Actual fixed Quarry154's tag geometry, compared to the exact native
// SHA256 witness. Same 16 map markers overlay the personal fog, not actors.
// Compressed exact native combined tag witness from the authoritative
// Quarry154 constructor. It is test data only, not a second map source.
const N=154, fixedTags=gunzipSync(Buffer.from('H4sIAAAAAAAA/+zYsW7DMAxF0Y/lkiGT/n8o7KRFo9oWaUDvCcW9i4cg0NlE8UFERERERERERERERERERERTinALur49sbV/zKB3cZybdQqz005dbtoVzGobwGy2sctjy7kMtDRMTesOfz7fnz0nrXcd5JENWZ3NATt3fdjksGvXb5tWNnaJaSWYlFaDCWlV2I9NJKvARLTXIa0mazJZq8oUtLbDyrKtubDH6xBkyJAh+xeyO3fA9qfZsmVv9HZ7CtLMGncmx+kDWpWme9sVZaGTlWgRSlmBJoalX8IRalmSZoClFhthgY2XVL3Lsg365P39QQurbUPN+9B1YAsvt9M0PSxHc7gyNpdrRDO6Lm1m15nNbepa0UREREREREREREREREREJOgrAAD//4OOr3ukXAAA','base64')).toString('ascii');
assert.equal(createHash('sha256').update(fixedTags).digest('hex'),'61dd9c53bf978ee5cf89b24015b8792a4033058e80f5bd615c48de0244eb0b62');
const centres=[[49.5,17.5,49.5,36.5],[104.5,17.5,104.5,36.5],[136.5,63.5,117.5,63.5],[136.5,90.5,117.5,90.5],[104.5,136.5,104.5,117.5],[49.5,136.5,49.5,117.5],[17.5,90.5,36.5,90.5],[17.5,63.5,36.5,63.5]];
const fixedSites=[...centres.map(([x,y])=>({x,y})),...centres.map(([a,b,x,y])=>({x,y}))];
const full={w:N,h:N,terrain:'?'.repeat(N*N),fog:'0'.repeat(N*N),elevation:fixedTags,baseSites:fixedSites,entities:[],events:[],scores:[],tick:24};
assert(validElevation(full));
for(const p of fixedSites)assert(flatBuildElevation(full,p.x,p.y,1.43));
assert(!flatBuildElevation(full,49.5,79.5,.87));
const net=readFileSync(new URL('../web/net.js',import.meta.url),'utf8');
const decoder=net.replace(/^import[^\n]*\n/,'const takeMetric=()=>{},takeMetrics=()=>{},delay=()=>{};\n')+'\nexport {applyDelta,validBaseSites};';
const {validBaseSites,applyDelta}=await import('data:text/javascript;base64,'+Buffer.from(decoder).toString('base64'));
assert(validBaseSites(full));
const patched=applyDelta({phase:'game',viewRev:0,players:[],host:1,game:full},1,{base:1,seq:2,t:25},false,false,false);
assert.equal(patched.game.elevation,fixedTags);assert.deepEqual(patched.game.baseSites,fixedSites);
const images=[],markers=[],noop=()=>{};
const ctx={setTransform:noop,fillRect:noop,drawImage(img){images.push(img)},save:noop,restore:noop,beginPath:noop,rect:noop,clip:noop,strokeRect(...args){if(this.strokeStyle==='#e7e2ca')markers.push(args)}};
const mapLayer={},elevLayer={},fogLayer={};
const b=Object.create(Battlefield.prototype);Object.assign(b,{mc:ctx,w:N,h:N,theme:{mini:'#000'},overview:mapLayer,elevationLayer:elevLayer,fogPixels:fogLayer,baseSites:fixedSites,deposits:[],objectives:[],prevFog:full.fog,displayed:new Map(),color:()=>{throw new Error('marker attempted owner lookup')}});
const opts={W:200,H:200,dpr:1,camera:{x:77,y:77,z:26},rules:{},you:1,relation:()=>0,selected:new Set(),effects:[],now:0,sceneW:1000,sceneH:700};
b.drawMini(opts);assert.deepEqual(images,[mapLayer,elevLayer,fogLayer]);assert.equal(markers.length,16);
const a=miniBounds(200,200,N,N);
for(const p of fixedSites)assert(markers.some(v=>Math.abs(v[0]-(a.x+a.s*p.x-3.1))<1e-8&&Math.abs(v[1]-(a.y+a.s*p.y-3.1))<1e-8));
images.length=markers.length=0;delete b.elevationLayer;delete b.baseSites;b.drawMini(opts);assert.deepEqual(images,[mapLayer,fogLayer]);assert.equal(markers.length,0);
console.log('PASS fixed Quarry154 exact native tag hash, all 16 client pad footprints, height+site delta preservation, actual minimap layer below fog and public markers; old replay no height or markers. Node mock only.');
