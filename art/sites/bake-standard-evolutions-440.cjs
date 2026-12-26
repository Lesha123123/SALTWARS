// Bake only 4.4 Standard Ostov variants from the exact approved plates.
// The old source sheet supplies byte-equivalent unaffected cells 0/3.
// Run: node art/sites/bake-standard-evolutions-440.cjs <approved-dir> <4.3-sheet> [output-file]
// All silhouette paths are in a 660x440 reference plane. Every foreground
// pixel is sampled from an approved plate, not the photo's background.
const sharp=require('sharp'),fs=require('node:fs/promises'),path=require('node:path'),crypto=require('node:crypto');
if(!process.argv[2]||!process.argv[3])throw Error('usage: approved-dir verified-4.3-sheet [output-file]');
const input=path.resolve(process.argv[2]),baseline=path.resolve(process.argv[3]),
 output=path.resolve(process.argv[4]||'web/assets/visual/standard-evolutions.webp');
if(baseline===output)throw Error('refuse to overwrite the retained 4.3 reference sheet');
const px=192, W=660,H=440;
const sha=b=>crypto.createHash('sha256').update(b).digest('hex');
// Exact entries of SALTWARS-4.4.0-утверждённые-арты-12.zip, independently
// compared with the extracted originals. Refuse a stale draft or wrong variant.
const expectedSources={
 'Остов-Яйцеклад-оригинал.webp':'8d5dea8143b94eb6be502a496e82addff9719d62eeed04eaf7e23082b42e5ea0',
 'Остов-Рассадник.png':'0ef04589a0f72d9064fd1c81c19c5d1f813f30995f01737e7bdc69b173484c2b',
 'Остов-Кузница-плоти.png':'26089dd70c2bb884ee257908156c7d68613c29b7518e6f83ec6bbea544b5edbb',
 'Остов-Королева.png':'a06ad64388af40ad0088d81b3799bafe78673e63125ac4f02459f6404c502c36',
 'Остов-Хребет-v4.png':'b7665b417a72d5e5bbc4eeb08da8b225519d623f4b8a8412d12cc34f3cbf0e0c',
 'Остов-Жало.png':'0178b64a85f892f8b48e49d47bea0a95f09e6a1ac413e5ed40b0ee20b117093d',
};
// A generous root envelope, then a chroma matte follows the actual warm
// root material rather than baking patches of the cool landscape between it.
const commonRoots=`M132 229 Q173 258 224 266 Q269 281 329 280 Q397 278 451 258 Q492 247 518 229 Q519 256 553 270 L588 284 L574 302 Q547 311 526 304 L560 333 Q525 340 492 326 Q474 341 480 355 L458 360 Q427 345 402 335 Q399 352 413 364 L396 369 Q378 358 355 342 Q353 361 363 380 L342 384 Q327 380 317 349 Q302 360 277 372 L254 382 Q235 372 251 354 Q223 364 203 377 L181 379 Q169 372 192 353 Q170 361 150 357 Q146 348 169 333 Q144 337 124 342 L98 338 Q86 330 120 314 Q102 319 83 320 L66 310 Q72 300 119 285 Q92 292 77 291 L61 280 Q112 267 132 229 Z`;
const nest=`M121 163 Q123 132 133 105 Q151 62 198 39 Q238 18 267 20 Q235 42 215 71 Q200 87 214 97 Q222 100 241 87 Q261 74 282 65 Q273 77 277 81 Q287 86 299 75 Q306 82 317 79 Q346 60 369 57 Q371 70 386 78 Q399 88 424 80 Q443 95 464 100 Q469 57 410 13 Q456 11 493 47 Q532 86 531 153 Q542 153 546 138 Q561 167 553 191 Q552 214 527 232 Q516 249 536 253 Q503 260 486 270 Q470 293 449 305 L432 313 Q424 305 418 292 Q399 291 384 310 L342 326 Q333 332 327 325 Q314 304 296 305 Q270 295 253 298 L236 316 Q220 304 210 288 Q188 276 171 278 L150 274 Q149 264 145 251 Q128 245 114 248 Q125 235 120 224 Q98 198 105 174 Q110 152 119 138 Q119 157 121 163 Z`;
const flesh=`M110 145 Q113 112 128 88 Q148 46 208 24 Q251 11 271 13 Q243 30 218 63 Q209 74 218 85 Q229 89 252 69 Q275 52 289 53 Q295 60 305 61 Q327 42 349 42 Q371 40 378 54 Q398 60 412 55 Q435 78 459 76 Q457 45 409 13 Q449 7 489 29 Q546 66 557 123 Q556 146 551 157 Q562 156 561 143 Q578 180 563 209 Q550 237 534 244 Q514 263 501 286 Q476 299 462 304 Q442 309 428 296 Q407 302 390 316 L352 335 L328 333 Q311 318 294 318 Q270 300 249 305 L229 308 Q211 293 195 290 Q168 273 146 272 Q130 256 126 234 Q108 225 100 207 Q83 189 92 160 Q97 143 111 132 Q109 145 110 145 Z`;
const queen=`M139 225 Q110 211 113 182 Q111 138 146 104 L179 80 Q173 93 178 103 Q194 116 218 125 Q227 132 237 138 Q216 103 204 72 L201 45 Q212 76 239 96 Q252 106 259 108 Q245 76 248 40 L250 6 Q265 28 276 42 Q287 54 301 79 Q305 41 316 29 Q319 46 326 61 Q333 28 338 5 Q353 19 367 50 Q375 63 382 67 L407 21 Q405 54 398 70 Q414 65 424 47 Q429 49 434 43 Q434 64 432 80 Q449 67 466 12 Q470 38 468 61 Q465 91 449 116 Q470 105 484 82 L505 59 Q501 86 492 108 Q484 133 470 154 Q503 141 519 114 Q531 98 530 86 Q556 108 573 146 Q592 193 572 220 Q562 226 546 230 Q561 207 565 196 Q567 169 545 153 Q534 156 529 164 Q517 177 502 181 Q521 185 538 210 Q553 238 553 263 Q545 284 532 290 Q522 268 511 263 Q502 274 493 291 Q484 323 479 333 Q464 326 452 312 Q443 298 432 296 Q407 316 387 305 Q370 319 354 309 Q335 301 326 315 Q304 302 290 311 Q268 307 254 295 Q238 304 219 304 Q198 316 184 317 Q167 326 170 303 Q160 284 155 271 Q133 289 113 281 L95 279 Q117 249 139 225 Z`;
const ridge=`M17 225 Q12 218 22 200 Q32 187 44 176 Q45 166 40 162 Q55 132 94 126 Q88 112 92 109 Q112 92 149 94 Q195 96 221 120 Q216 109 202 105 Q235 113 249 133 Q245 125 242 124 Q275 132 293 153 Q288 141 282 137 Q310 151 323 176 Q328 169 319 157 Q348 178 365 201 Q381 217 390 237 Q366 235 349 230 Q331 227 317 218 Q319 235 309 244 Q293 249 267 240 Q267 252 257 264 Q240 267 230 257 Q224 272 214 278 Q188 270 175 275 Q169 288 154 293 Q141 292 131 280 Q112 291 102 286 Q88 273 72 279 Q47 278 35 264 Q22 258 17 245 Q8 240 17 225 Z`;
const stinger=`M132 293 Q123 290 117 285 Q132 275 141 250 Q146 231 155 216 Q145 220 144 216 Q152 192 171 175 L140 181 Q149 151 180 130 Q188 116 202 110 L183 114 Q197 87 229 74 Q264 60 285 64 Q306 67 312 72 Q351 60 402 64 Q459 63 496 59 L548 53 Q527 62 502 68 Q458 78 428 95 Q399 109 370 121 Q333 138 313 150 Q298 169 299 185 Q298 204 325 217 Q366 237 387 270 Q404 289 413 311 Q416 327 441 339 Q461 348 482 364 Q450 358 434 349 Q415 344 396 346 L370 359 Q355 357 347 348 Q330 358 310 363 Q293 368 278 361 Q268 351 251 357 Q226 363 212 348 Q196 345 183 353 Q156 360 137 349 Q141 340 154 329 Q127 336 108 334 Q116 320 132 293 Z`;
const typed=[
 {slot:1,file:'Остов-Хребет-v4.png',body:ridge,transform:'translate(96 93) scale(.42 .53) translate(-205 -205)',root:true},
 {slot:2,file:'Остов-Жало.png',body:stinger,transform:'translate(96 96) scale(.355 .43) translate(-332 -219)',root:true},
 {slot:4,file:'Остов-Королева.png',body:queen,transform:'translate(96 89) scale(.32 .405) translate(-330 -187)'},
 {slot:5,file:'Остов-Рассадник.png',body:nest,transform:'translate(96 87) scale(.33 .415) translate(-330 -180)'},
 {slot:6,file:'Остов-Кузница-плоти.png',body:flesh,transform:'translate(96 87) scale(.33 .415) translate(-330 -180)'},
 {slot:7,file:'Остов-Яйцеклад-оригинал.webp',body:nest,transform:'translate(96 87) scale(.33 .415) translate(-330 -180)'},
];
async function photo(file){const raw=await fs.readFile(path.join(input,file)),sourceSha=sha(raw);if(sourceSha!==expectedSources[file])throw Error('unapproved artwork '+file);return {sourceSha,href:'data:image/png;base64,'+(await sharp(raw).resize(1320,880).png().toBuffer()).toString('base64')};}
const img=href=>`<image xlink:href="${href}" width="${W}" height="${H}"/>`;
const sheetSVG=(defs,body)=>`<svg xmlns="http://www.w3.org/2000/svg" xmlns:xlink="http://www.w3.org/1999/xlink" width="768" height="768" viewBox="0 0 192 192"><defs>${defs}</defs>${body}</svg>`;
const renderRaw=svg=>sharp(Buffer.from(svg)).resize(px,px,{kernel:'lanczos3'}).ensureAlpha().raw().toBuffer();
const clamp=x=>Math.max(0,Math.min(1,x)),smooth=x=>{x=clamp(x);return x*x*(3-2*x);};
function warmRootMatte(raw,underlayOnly=false){
 // The published plates use a copper/red root against a slate/violet salt
 // basin. Apply the matte ONLY to the root underlay, never to any body,
 // plates, bright eggs, shadows, tips or foreground cards. Fade the
 // peripheral ends so the art merges into the existing native ground bed.
 for(let y=0;y<px;y++)for(let x=0;x<px;x++){
  const i=(y*px+x)*4,a=raw[i+3];if(a===0)continue;
  const r=raw[i],g=raw[i+1],b=raw[i+2];
  const warm=Math.min(r-b,(r-g)*1.8);
  const color=smooth((warm-7)/21);
  const taper=smooth(Math.min(x-9,182-x)/15)*smooth((183-y)/14)*(underlayOnly?smooth((y-113)/13):1);
  raw[i+3]=Math.round(a*color*taper);
 }
 return raw;
}
function connectedBody(raw){
 // Remove islands that were sampled through a gap between root branches,
 // while keeping the semi-transparent antialiased edges and short roots.
 const mask=new Uint8Array(px*px),seen=new Uint8Array(px*px);let best=[];
 for(let i=0;i<mask.length;i++)mask[i]=raw[i*4+3]>=20?1:0;
 for(let i=0;i<mask.length;i++){if(!mask[i]||seen[i])continue;
  const q=[i];seen[i]=1;
  for(let j=0;j<q.length;j++){const at=q[j],x=at%px,y=Math.floor(at/px);
   for(let dy=-1;dy<=1;dy++)for(let dx=-1;dx<=1;dx++){if(!dx&&!dy)continue;const xx=x+dx,yy=y+dy;if(xx<0||yy<0||xx>=px||yy>=px)continue;const k=yy*px+xx;if(mask[k]&&!seen[k]){seen[k]=1;q.push(k);}}
  }
  if(q.length>best.length)best=q;
 }
 const keep=new Uint8Array(px*px);for(const p of best){const x=p%px,y=Math.floor(p/px);for(let dy=-2;dy<=2;dy++)for(let dx=-2;dx<=2;dx++){const xx=x+dx,yy=y+dy;if(xx>=0&&yy>=0&&xx<px&&yy<px)keep[yy*px+xx]=1;}}
 for(let p=0;p<keep.length;p++)if(!keep[p])raw[p*4+3]=0;
 return raw;
}
async function tile(t,rootPhoto){
 const p=await photo(t.file),root=t.root?rootPhoto:p;
 const rt=t.root?'translate(96 112) scale(.31 .40) translate(-330 -245)':t.transform;
 const lower=warmRootMatte(await renderRaw(sheetSVG(`<clipPath id="r"><path d="${commonRoots}"/></clipPath>`,`<g transform="${rt}" clip-path="url(#r)">${img(root.href)}</g>`)),t.root);
 const upper=await renderRaw(sheetSVG(`<clipPath id="b"><path d="${t.body}"/></clipPath>`,`<g transform="${t.transform}" clip-path="url(#b)">${img(p.href)}</g>`));
 const merged=await sharp(lower,{raw:{width:px,height:px,channels:4}}).composite([{input:upper,raw:{width:px,height:px,channels:4}}]).raw().toBuffer();
 return {sourceSha:p.sourceSha,raw:connectedBody(merged)};
}
async function main(){
 if(sha(await fs.readFile(baseline))!=='2484a1d3a0bb8b8bac1b295749b7266f0ee3b19cde9847b3251cf464467c1fe7')throw Error('not the verified 4.3 Standard sheet');
 const before=await sharp(baseline).ensureAlpha().raw().toBuffer({resolveWithObject:true});
 if(before.info.width!==768||before.info.height!==384||before.info.channels!==4)throw Error('expected 4.3 sheet 768x384 RGBA');
 const out=Buffer.from(before.data),root=await photo('Остов-Яйцеклад-оригинал.webp');
 const manifest=[];
 for(const t of typed){
  const {raw,sourceSha}=await tile(t,root);const x=(t.slot%4)*px,y=Math.floor(t.slot/4)*px;
  for(let row=0;row<px;row++)raw.copy(out,((y+row)*768+x)*4,row*px*4,(row+1)*px*4);
  manifest.push({slot:t.slot,file:t.file,sourceSha});
 }
 await fs.mkdir(path.dirname(output),{recursive:true});await sharp(out,{raw:{width:768,height:384,channels:4}}).webp({lossless:true,effort:6}).toFile(output);
 console.log(JSON.stringify({baseline:sha(await fs.readFile(baseline)),output:sha(await fs.readFile(output)),cells:manifest},null,2));
}
main().catch(e=>{console.error(e);process.exit(1)});
