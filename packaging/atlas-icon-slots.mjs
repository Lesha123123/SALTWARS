// Build tool only. Resolve the cells the encyclopedia actually uses; do not
// derive IDs from filenames or maintain a second table of object → cell.
import fs from 'node:fs';
import { hullPortrait } from '../web/faction-visual.js';
const media = fs.readFileSync(new URL('../web/atlas-media.js', import.meta.url), 'utf8');
const ids = JSON.parse(media.match(/^const index=(.*);$/m)[1]);
const dedicated = {
  ...JSON.parse(media.match(/^const researchIndex=(.*);$/m)?.[1] ?? '{}'),
  ...JSON.parse(media.match(/^const objectIndex=(.*);$/m)?.[1] ?? '{}')
};
export function resolve(id) {
  if (Object.hasOwn(dedicated,id)) throw Error('Dedicated Atlas image: '+id+'; use the dedicated media sync instead of altering an unused legacy cell');
  if (!Object.hasOwn(ids, id)) throw Error('Not a poster-backed object: '+id);
  const [race, key] = id.split(':');
  const html = hullPortrait(key, race);
  if (!html) throw Error('No native portrait for '+id+'; keep fallback');
  const sheet = html.includes('fc-sites')?'sites':html.includes('fc-growth')?'growth':race;
  const cols = sheet==='sites'?6:4, rows = ['sites','growth'].includes(sheet)?4:3;
  const match = html.match(/background-position:([.\d]+)% ([.\d]+)%/) ??
                html.match(/--portrait-x:([.\d]+)%;--portrait-y:([.\d]+)%/);
  if (!match) throw Error('Unrecognized native portrait mapping: '+id);
  const position=(pc,n)=>{
    const x=Number(pc)*(n-1)/100, i=Math.round(x);
    if(Math.abs(x-i)>1e-8||i<0||i>=n) throw Error('Non-cell position: '+id);
    return i;
  };
  return {id,sheet,cols,rows,slot:position(match[1],cols)+cols*position(match[2],rows)};
}
console.log(JSON.stringify(process.argv.slice(2).map(resolve)));
