// Execute actual public media mappings and fallback path with canonical CLI data.
import assert from "node:assert/strict";
import fs from "node:fs";
import {hullPortrait} from "../web/faction-visual.js";
const data=JSON.parse(fs.readFileSync(process.argv[2],"utf8"));
const root=new URL("../web/",import.meta.url);
globalThis.document={getElementById(){return null}};
const {atlasMedia,atlasResearchArt,atlasObjectIcon}=await import("../web/atlas-media.js");
const items=new Map(data.entries.map(e=>[e.id,e]));
assert.equal(items.size,78);
assert.equal(Object.keys(atlasMedia).length,71);
assert.equal(new Set(Object.values(atlasMedia).map(m=>m.poster)).size,70);
assert.deepEqual(Object.keys(atlasResearchArt).sort(),data.entries.filter(e=>e.category==="research").map(e=>e.id).sort());
assert.deepEqual(Object.keys(atlasObjectIcon).sort(),[
 "prism:siphon","bastion:bastion_tumor","bastion:bastion_carrier","bastion:bastion_larva",
 "bastion:bastion_cocoon","bastion:spider_pair","bastion:yard","neutral:ore","neutral:relay"
].sort());
assert.equal(atlasMedia["bastion:carrier"].poster,atlasMedia["bastion:bastion_carrier"].poster);
const allPaths=new Set();
for(const [id,m] of Object.entries(atlasMedia)){
 assert(items.has(id));allPaths.add(m.poster);
 for(const url of m.views)allPaths.add(url);
}
for(const map of [atlasResearchArt,atlasObjectIcon]){
 for(const [id,url] of Object.entries(map)){
  assert(items.has(id));allPaths.add(url);
 }
}
for(const e of data.entries){
 assert(atlasMedia[e.id]?.poster||atlasResearchArt[e.id],e.id+" full-size");
 assert(atlasResearchArt[e.id]||atlasObjectIcon[e.id]||hullPortrait(e.key,e.faction),e.id+" small portrait");
}
assert.equal(allPaths.size,96);
for(const path of allPaths)assert(fs.statSync(new URL(path,root)).size>0,path);
// Standalone consumes exactly the per-asset URLs supplied by the exporter.
const urls=Object.fromEntries([...allPaths].map((p,i)=>[p,"data:image/webp;base64,TEST-"+i]));
globalThis.document={getElementById(id){return id==="atlas-media-data"?{textContent:JSON.stringify({url:urls})}:null;}};
const offline=await import("../web/atlas-media.js?atlas-static-witness");
for(const [id,m] of Object.entries(atlasMedia))assert.equal(offline.atlasMedia[id].poster,urls[m.poster]);
for(const [id,m] of Object.entries(atlasResearchArt))assert.equal(offline.atlasResearchArt[id],urls[m]);
for(const [id,m] of Object.entries(atlasObjectIcon))assert.equal(offline.atlasObjectIcon[id],urls[m]);
console.log("PASS 78 canonical item IDs, 71 poster-backed (70 distinct); 17 native research, 9 object portraits and remaining compact game sprite routes; 96 exact asset paths in live/standalone maps");
