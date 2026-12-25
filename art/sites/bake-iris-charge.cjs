// Fixed-camera 2.5D asset bake of Зарядка from the approved v4 painting.
// Same 192/96px atlas workflow as bake-approved-structures.cjs. Only slot 16.
// The scene and its cast reflection are excluded; the world already owns the
// ground contact and faction lift. All contours are authored reference UVs.
// Usage: from checkout root, node art/sites/bake-iris-charge.cjs [output-dir]
const sharp=require('sharp'),path=require('node:path'),fs=require('node:fs/promises');
const {execFileSync}=require('node:child_process');
const norm='web/assets/visual/sites.png',lite='art/lite/visual/sites.webp';
const master='web/assets/atlas/cinematic-prism-node-v4.webp';
const slot=16,out=path.resolve(process.argv[2]||'.');
const pngsrc=b=>'data:image/png;base64,'+b.toString('base64');
const raw=b=>sharp(b).ensureAlpha().raw().toBuffer({resolveWithObject:true});
// The UV plane is 660×440, independent of the actual 1920×1280 texture.
// Three disconnected ring bands, the curved inner core and four different
// faceted crystal anchors. The orbit bands intentionally have empty centres.
const rings=[
 'M178.7 118 C179.5 94.7 247 79.4 330 78.6 C415 78.4 476.2 95 477.1 118 C476.1 140.6 414 153.0 330 153.0 C246 153.4 178.6 141.1 178.7 118 Z M184.9 118 C185.7 137.3 247 148.4 330 148.7 C412.2 148.7 471.3 136.6 471.1 118 C471.1 99.0 412.8 83.3 330 83.2 C247.4 83.9 184.8 97.4 184.9 118 Z',
 'M150 190 C150 169.2 231.7 154.6 330 155.2 C428 155.0 508 170 510 190 C509.3 211.7 430.4 227.8 330 228.0 C229.7 227.4 150.4 212.7 150 190Z M156 190 C157.1 208.7 230.1 223.1 330 223.1 C429.4 223.0 503.4 208.5 504 190 C503.7 172.3 428 160.7 330 160 C232 159.3 156 172.5 156 190Z',
 'M178.7 261 C178.9 238.8 247.2 224.7 330 224.8 C414 224.7 480.3 239.0 481.6 261.1 C480.8 283.9 413.9 297.7 330 297.8 C247 298.2 178.6 284 178.7 261Z M184.8 261 C185.2 280.1 247.9 293.4 330 293.3 C412.4 293.3 475.4 279.8 475.7 261 C475.4 242.6 412.6 230.0 330 230.0 C247.7 230.1 185.0 243 184.8 261Z'
];
const core='M329.4 94.4 C385.2 94.3 429.7 136.4 430.3 190.6 C430.4 244.1 386.5 285.9 332.0 286.1 C276.3 285.8 228.2 242.2 228.2 191.1 C228.0 135.7 273.0 94.9 329.4 94.4Z';
const anchors=[
 'M330.2 15.5 L350.9 53.2 L330.3 90.3 L308.4 53.2Z',
 'M154.6 154.3 L175.7 189.3 L154.4 226.3 L126.1 189.3Z',
 'M503.7 154.2 L530.3 189.0 L504.5 225.2 L484.0 189.0Z',
 'M330.0 282.9 L353.2 320.9 L330.1 365.0 L307.9 320.6Z'
];
// Narrow high-contrast backing for the actual faceted rim. At the smallest
// RTS scale the poster rim alone can fall below one pixel. This is geometry
// beneath the reference surface, not a crop of the poster's atmospheric halo.
const bandCentres=[
 'M181.8 118 C182.6 96.0 247 81.5 330 80.9 C414 80.8 473.7 97.0 474.0 118 C473.7 139.4 413 150.6 330 150.7 C247 150.5 181.9 139.2 181.8 118Z',
 'M153 190 C153 171 232 157.4 330 157.6 C428 157.1 505.5 171.5 507 190 C506.4 210.0 430 225.2 330 225.5 C230 225.2 153 210.5 153 190Z',
 'M181.8 261 C182 241 247 227.5 330 227.4 C414 227.4 478 240 478.6 261 C478 282 413 295.5 330 295.6 C247.3 295.7 182 282 181.8 261Z'
];
const faces=[...rings,core,...anchors];
function put(base,tile,n){
 const x=slot%6*n,y=Math.floor(slot/6)*n,w=n*6;
 for(let row=0;row<n;row++)tile.copy(base,4*((y+row)*w+x),4*row*n,4*(row+1)*n);
}
async function bake(){
 const tex=pngsrc(await sharp(master).resize(1320,880).png().toBuffer());
 const clips=faces.map((d,i)=>`<clipPath id="m${i}" clipPathUnits="userSpaceOnUse"><path d="${d}" clip-rule="evenodd"/></clipPath>`).join('');
 const band=bandCentres.map(d=>`<path d="${d}" fill="none" stroke="#573079" stroke-width="10" stroke-opacity=".62"/><path d="${d}" fill="none" stroke="url(#rim)" stroke-width="7.9" stroke-opacity=".93"/>`).join('');
 const uv=faces.map((_,i)=>`<g clip-path="url(#m${i})"><use xlink:href="#uv"/></g>`).join('');
 // Matches the original alpha-128 anchor: left 14, top 13, right 176,
 // bottom 159. The atlas runtime keeps the same projection and sprite span.
 const svg=`<svg xmlns="http://www.w3.org/2000/svg" xmlns:xlink="http://www.w3.org/1999/xlink" width="768" height="768" viewBox="0 0 192 192"><defs><linearGradient id="rim"><stop stop-color="#df9bcc"/><stop offset=".32" stop-color="#ac69d5"/><stop offset=".68" stop-color="#de8fef"/><stop offset="1" stop-color="#be96f1"/></linearGradient><g id="uv"><image xlink:href="${tex}" width="660" height="440"/></g>${clips}</defs><g transform="translate(96 86) scale(.400 .420) translate(-330 -190)">${band}${uv}</g></svg>`;
 const tile=await sharp(Buffer.from(svg)).resize(192,192,{kernel:'lanczos3'}).ensureAlpha().raw().toBuffer();
 const tiny=await sharp(tile,{raw:{width:192,height:192,channels:4}}).resize(96,96,{kernel:'lanczos3'}).raw().toBuffer();
 for(const [p,n,img] of [[norm,192,tile],[lite,96,tiny]]){
  const before=await raw(p);if(before.info.width!==6*n||before.info.height!==4*n||before.info.channels!==4)throw Error('wrong input '+p);
  put(before.data,img,n);const target=path.join(out,p);await fs.mkdir(path.dirname(target),{recursive:true});
  const opts={raw:{width:6*n,height:4*n,channels:4}};
  if(p===norm)await sharp(before.data,opts).png({compressionLevel:9,adaptiveFiltering:true}).toFile(target);
  else {
   const png=await sharp(before.data,opts).png().toBuffer();
   execFileSync('convert',['png:-','-define','webp:lossless=true','-define','webp:exact=true','-define','webp:method=6',target],{input:png});
  }
  if(!(await raw(target)).data.equals(before.data))throw Error('non-exact packing: '+p);
 }
}
bake().catch(e=>{console.error(e);process.exit(1)});
