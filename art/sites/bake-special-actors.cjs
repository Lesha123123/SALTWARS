// Bake the actual stored Kald reference planes into a small transparent 3×1 sheet.
// This pass contains only authored surface contours: no background, floor shadow,
// reflection, FX or unrelated atlas assets. The game retains its own world anchors.
const sharp=require('sharp'),path=require('node:path'),fs=require('node:fs/promises');
const out=path.resolve(process.argv[2]||'.','web/assets/visual/special-actors.webp');
const shapes=[
 {poster:'cinematic-bastion-bastion_carrier-v1.webp',world:'translate(96 86) scale(.306 .402) translate(-330 -165)',parts:[
 'M44 181 C44 152 74 144 106 132 L168 116 C190 103 209 87 231 78 C266 65 299 47 332 46 Q360 43 377 50 L356 56 Q381 62 399 76 L418 87 Q444 90 458 108 L502 121 C539 135 586 151 604 170 Q618 183 615 193 C607 212 555 224 501 227 Q465 233 443 246 Q425 260 423 271 Q407 288 373 286 Q370 282 385 268 Q396 249 386 242 Q361 237 333 250 Q301 241 274 245 Q255 244 254 259 Q259 273 274 284 Q266 290 248 281 Q226 275 219 258 Q216 239 202 232 C161 218 112 218 79 207 Q44 198 44 181Z'
 ]},
 {poster:'cinematic-bastion-bastion_tumor-v1.webp',world:'translate(96 100) scale(.318 .384) translate(-327 -205)',parts:[
 'M53 287 C50 260 82 238 132 225 Q126 207 128 191 C134 138 178 98 226 88 Q250 82 280 88 Q300 54 327 40 Q376 17 422 25 Q487 26 521 84 C553 132 554 180 537 224 Q574 239 590 260 Q603 277 599 291 Q592 308 569 321 Q550 333 529 339 L539 349 516 343 Q480 355 445 361 L461 370 436 366 Q398 376 363 375 L357 385 346 377 Q314 376 290 378 L281 386 274 377 Q237 378 218 375 L195 384 199 373 Q165 371 143 363 L124 372 130 359 Q101 353 88 340 L68 344 73 334 Q53 311 53 287Z'
 ]},
 {poster:'cinematic-prism-siphon-v1.webp',world:'translate(96 71) scale(.454 .440) translate(-332 -180)',parts:[
  // Floating disc. The beam and ground reflection are left to runtime.
  'M151 268 C163 246 230 233 332 233 C430 234 500 245 514 270 Q520 286 506 297 Q461 331 335 331 Q212 330 164 299 Q143 286 151 268Z',
  'M178 268 L188 245 283 143 300 139 300 146 209 272Z',
  'M365 142 L374 140 471 248 485 269 450 274 366 149Z',
  'M332 37 L381 102 332 173 284 103Z'
 ]}
];
async function main(){
 const size=192,tiles=[];
 for(const actor of shapes){
  const b=await sharp(path.join('web/assets/atlas',actor.poster)).resize(1320,880).png().toBuffer();
  const href='data:image/png;base64,'+b.toString('base64');
  const masks=actor.parts.map((d,i)=>`<clipPath id="m${i}" clipPathUnits="userSpaceOnUse"><path d="${d}"/></clipPath>`).join('');
  const svg=`<svg xmlns="http://www.w3.org/2000/svg" xmlns:xlink="http://www.w3.org/1999/xlink" width="768" height="768" viewBox="0 0 192 192"><defs><g id="uv"><image xlink:href="${href}" width="660" height="440"/></g>${masks}</defs><g transform="${actor.world}">${actor.parts.map((_,i)=>`<g clip-path="url(#m${i})"><use xlink:href="#uv"/></g>`).join('')}</g></svg>`;
  const tile=await sharp(Buffer.from(svg)).resize(size,size,{kernel:'lanczos3'}).png().toBuffer();
  tiles.push(tile);
 }
 await fs.mkdir(path.dirname(out),{recursive:true});
 await sharp({create:{width:size*3,height:size,channels:4,background:{r:0,g:0,b:0,alpha:0}}}).composite(tiles.map((input,i)=>({input,left:i*size,top:0}))).webp({lossless:true,effort:6}).toFile(out);
 console.log('Baked Носитель/Опухоль/Сифон from the 3 actual canonical stored masters; cell size '+size);
}
main().catch(e=>{console.error(e);process.exit(1)});
