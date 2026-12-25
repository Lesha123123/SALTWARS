// Run from repo root. This check compares only this batch with the parent supplied,
// e.g. node art/sites/check-approved-structures.cjs f858d3daa08baa5482e80ccff573ab935ea0b3b9
const assert=require('node:assert/strict'), crypto=require('node:crypto'), sharp=require('sharp');
const {execFileSync}=require('node:child_process'), fs=require('node:fs/promises');
const base=process.argv[2]||'f858d3daa08baa5482e80ccff573ab935ea0b3b9';
const git=p=>execFileSync('git',['show',base+':'+p],{maxBuffer:12<<20});
const hash=p=>crypto.createHash('sha256').update(p).digest('hex');
const wanted=new Set([1,13,14]);
async function check(p,n){
 const after=await sharp(p).ensureAlpha().raw().toBuffer({resolveWithObject:true}),before=await sharp(git(p)).ensureAlpha().raw().toBuffer({resolveWithObject:true});
 assert.equal(after.info.width,n*6);assert.equal(after.info.height,n*4);assert.deepEqual(before.info,after.info);
 const changed=[],anchored=[];
 for(let k=0;k<24;k++){
  const tile=b=>{let cell=Buffer.alloc(n*n*4);for(let y=0;y<n;y++){
    let i=4*((Math.floor(k/6)*n+y)*(n*6)+(k%6)*n);b.copy(cell,4*y*n,i,i+4*n);
  }return cell};
  const a=tile(after.data),b=tile(before.data);
  if(!a.equals(b))changed.push(k);if(!wanted.has(k))continue;
  const bbox=t=>{let l=n,r=-1,u=n,d=-1;for(let y=0;y<n;y++)for(let x=0;x<n;x++)if(t[4*(y*n+x)+3]>=128){l=Math.min(l,x);r=Math.max(r,x);u=Math.min(u,y);d=Math.max(d,y)}return [l,u,r,d]};
  const old=bbox(b),now=bbox(a);assert.ok(now[0]>=2 && now[2]<n-2 && now[1]>=2 && now[3]<n-2,'clipping');
  assert.ok(Math.abs((now[0]+now[2])-(old[0]+old[2]))<=.09*n);
  assert.ok(Math.abs(now[3]-old[3])<=.045*n);
  anchored.push([k,old,now]);
  if(k===14){for(const [x,y] of [[252,194],[285,155],[347,130],[410,155],[436,194]]){
   const px=Math.round((96+.315*(x-337))*n/192),py=Math.round((105+.382*(y-190))*n/192);
   let purple=0,all=0;const rad=Math.max(2,Math.round(4*n/192));for(let dy=-rad;dy<=rad;dy++)for(let dx=-rad;dx<=rad;dx++){const o=4*((py+dy)*n+px+dx),[r,g,bl,al]=a.subarray(o,o+4);all++;if(al>240 && bl>g+8 && r>g+6)purple++}assert.ok(purple>all*.5, 'vessel has violet shell around bright core '+[px,py,purple,all]);
  }}
 }
 assert.deepEqual(changed,[1,13,14]);
 console.log(p, 'exact neighbours 21/21, changed:',changed, 'base/tip alpha>=128 boxes:', JSON.stringify(anchored));
}
(async()=>{for(const t of ['forge-yard','prism-yard-v1','prism-depot-v1']){const p='web/assets/atlas/cinematic-'+t+'.webp';assert.equal(hash(await fs.readFile(p)),hash(git(p)))}
await check('web/assets/visual/sites.png',192);await check('art/lite/visual/sites.webp',96)})().catch(e=>{console.error(e);process.exit(1)});
