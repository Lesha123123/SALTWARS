// Build a small separate Standard-only 2.5D RGBA texture from the checked V2
// reference set. The historical Classic growth atlas remains byte-exact.
// Usage: node art/sites/bake-standard-evolutions.cjs /path/to/delivery [out-dir]
const sharp=require('sharp'),path=require('node:path'),fs=require('node:fs/promises'),crypto=require('node:crypto');
const delivery=path.resolve(process.argv[2]||'.'),out=path.resolve(process.argv[3]||'.','web/assets/visual/standard-evolutions.webp');
const svgImage=(href,w,h)=>`<image xlink:href="${href}" width="${w}" height="${h}"/>`;
const specs=[
 {id:'uterus',world:'translate(96 86) scale(.308 .435) translate(-322 -190)',paths:[
'M50 313 Q80 297 112 281 Q129 271 136 259 Q108 247 113 211 Q91 167 115 131 Q137 91 183 66 Q218 43 245 44 Q220 56 210 68 Q258 32 304 18 Q349 7 376 14 Q359 25 349 33 Q421 24 452 48 L427 57 Q470 72 503 97 Q539 119 550 147 Q567 175 558 204 Q567 202 571 172 L561 151 Q588 168 593 207 Q602 242 577 272 L561 295 Q586 307 609 317 L578 324 Q591 337 591 346 Q573 343 559 331 Q536 319 509 325 Q522 347 551 369 L523 372 Q505 355 483 354 Q464 353 451 345 Q416 357 383 342 Q365 358 337 346 Q318 360 294 349 Q272 362 250 376 Q236 390 216 389 Q219 373 232 361 Q242 349 256 342 Q229 343 219 325 Q200 325 177 339 Q145 353 117 360 Q126 341 145 333 Q113 340 96 337 Q112 318 131 315 Q113 317 98 319 Q73 332 48 325Z']},
 {id:'ridge',world:'translate(96 88) scale(.326 .431) translate(-325 -190)',paths:[
'M43 319 Q94 295 135 276 Q149 250 163 226 L185 202 Q175 190 185 167 L198 149 L180 152 Q184 122 210 100 L194 105 Q207 76 252 54 L257 45 L285 39 L252 38 Q282 22 329 20 L352 20 L348 10 Q389 6 416 17 L426 8 Q447 10 462 23 Q501 16 519 42 Q536 80 509 111 Q492 130 489 143 L485 177 Q482 195 473 198 Q465 191 468 181 L468 155 L459 164 Q451 179 446 166 L448 144 Q430 135 419 118 Q402 109 369 107 Q333 108 321 129 Q312 150 331 171 Q339 192 357 210 Q397 229 427 257 Q453 274 466 291 Q506 306 567 320 L540 326 Q521 321 502 321 Q527 332 554 349 Q520 348 493 338 Q470 333 458 326 Q436 333 417 324 Q437 339 464 357 L448 361 Q416 347 389 338 Q352 342 338 331 Q322 350 314 363 L289 374 Q301 356 308 343 Q266 354 246 361 L211 366 Q225 352 251 341 Q218 342 203 335 Q162 347 136 353 L107 351 Q131 335 159 323 Q124 325 93 335 L60 337 Q71 328 91 322Z']},
 {id:'stinger',world:'translate(96 89) scale(.293 .431) translate(-335 -190)',paths:[
'M48 318 Q98 296 137 278 Q154 253 173 229 L211 204 Q204 194 207 174 L212 147 L200 149 Q202 119 222 103 L212 105 Q220 72 267 54 L293 39 L267 36 Q302 17 352 17 L347 8 Q383 5 417 17 L425 8 Q449 9 463 22 Q507 17 521 44 L525 60 Q566 63 600 73 L621 88 Q581 84 551 85 L518 95 Q513 114 490 138 L494 172 Q501 192 494 209 Q485 212 485 193 L486 166 Q478 158 476 147 Q468 147 467 172 Q465 188 461 189 Q452 185 455 175 L459 145 Q438 132 424 120 Q393 113 368 120 Q341 121 334 148 Q322 168 340 190 Q364 217 399 238 Q432 261 451 288 Q501 309 564 320 L540 328 Q520 322 502 324 Q536 336 561 351 Q527 348 493 338 Q472 333 455 326 Q434 332 413 327 Q434 343 467 360 L451 365 Q421 354 388 339 Q354 347 335 334 Q322 348 313 367 L288 375 Q297 356 309 341 Q268 352 245 363 L214 368 Q233 349 251 342 Q219 345 203 335 Q162 347 135 356 L104 353 Q129 337 160 325 Q124 325 94 335 L58 339 Q71 329 91 323Z']},
 {id:'overgrowth',world:'translate(96 96) scale(.291 .394) translate(-330 -213)',paths:[
'M31 304 Q70 284 98 252 Q117 234 144 217 Q158 190 177 161 Q198 126 197 98 L180 88 Q172 81 186 73 L246 66 L274 57 L297 33 Q318 46 349 56 L385 49 L406 35 Q415 46 422 57 L470 73 L492 79 Q498 87 486 99 Q474 109 470 126 Q478 166 515 206 L550 234 Q579 248 608 260 L625 277 Q595 275 573 264 Q602 285 636 300 L629 316 Q610 311 590 300 Q580 317 603 335 L631 349 Q602 354 581 337 Q568 322 543 323 Q521 319 497 307 Q521 341 560 354 L542 367 Q513 354 492 345 Q459 326 427 325 Q450 355 482 373 L465 384 Q427 374 399 354 Q379 338 356 343 Q350 360 366 378 L347 389 Q330 377 320 353 Q300 369 273 378 L250 375 Q267 359 283 349 Q246 351 218 373 L191 372 Q218 354 237 333 Q209 335 188 348 Q160 362 134 367 L116 355 Q147 344 167 326 Q136 328 107 346 L81 346 Q101 326 122 315 Q93 314 77 327 L45 326 Q62 317 76 304Z']},
 {id:'queen',world:'translate(96 87) scale(.306 .421) translate(-342 -190)',paths:[
'M111 164 Q110 123 143 84 Q182 42 252 8 Q223 34 202 66 Q191 88 194 113 L203 122 Q230 91 267 74 L282 44 L291 70 Q317 43 333 29 L350 15 L365 40 L394 43 L407 35 L416 53 Q440 36 469 42 L432 6 Q484 18 510 51 Q548 81 563 122 L568 157 Q565 166 547 178 Q541 185 526 192 L529 184 Q552 198 571 233 Q591 266 583 285 L566 289 Q578 306 606 320 L587 326 Q550 316 527 315 Q519 329 510 344 Q498 358 474 363 Q484 343 485 333 Q451 339 428 327 Q427 347 455 361 L439 370 Q414 363 387 349 Q363 359 342 346 Q329 362 315 373 L294 382 Q300 367 310 352 Q259 361 226 372 L207 371 Q214 360 236 345 Q205 344 189 331 Q169 348 142 349 L111 346 Q141 329 148 315 Q113 323 83 331 L45 332 Q73 311 95 293 L95 272 Q91 246 104 221 Q127 183 154 180 Q136 169 111 164Z']},
 // In the V2 plates the foreground spiders and borer are illustration-only.
 // Project just the actual parent crest and integrated growth organs above
 // authentic base roots. Excluded lower faces are supplied by the existing
 // native parent cell rather than drawing permanent child actors.
 {id:'hatch',base:true,world:'translate(96 85) scale(.339 .399) translate(-330 -178)',paths:[
'M98 208 Q95 174 109 144 L114 147 Q125 100 149 77 Q185 37 268 21 Q220 54 205 87 Q201 100 230 96 Q255 80 280 66 L273 84 Q295 87 323 78 L368 59 Q389 93 415 85 Q447 84 467 99 Q458 45 410 15 Q472 12 508 48 Q526 76 540 125 L543 150 L554 140 Q569 163 563 187 L551 213 Q537 214 523 207 L493 202 Q475 215 456 218 L450 222 L410 228 Q398 226 388 227 Q367 237 343 244 Q314 240 289 228 Q277 219 263 216 L234 228 L215 232 Q193 232 180 230 L160 239 L126 237Z',
'M104 241 Q105 205 127 201 Q154 189 178 203 Q188 216 184 234 L177 247 Q153 254 129 248 Q117 247 104 241Z',
'M477 239 Q474 218 490 202 Q516 188 537 202 Q553 218 549 241 Q540 254 519 252 L497 248Z',
'M107 260 L119 254 143 257 155 249 175 258 L164 269 Q131 274 121 267Z',
'M474 251 Q489 260 516 259 L546 251 L545 269 529 282 505 279Z',
'M282 225 Q306 236 342 244 L382 230 L391 243 350 263 329 300 Q310 274 291 264 L285 258Z']},
 {id:'flesh',base:true,world:'translate(96 85) scale(.339 .399) translate(-330 -178)',paths:[
'M101 210 Q101 172 114 145 L119 141 Q128 96 157 74 Q203 33 269 22 Q220 56 206 87 Q201 98 226 94 L280 66 276 82 Q302 88 327 76 L369 56 Q390 94 422 85 Q450 84 468 97 Q455 43 413 13 Q479 14 511 51 Q532 85 541 124 L543 150 L554 143 Q570 163 561 190 L549 210 Q542 229 519 232 L495 225 Q466 229 446 233 L405 235 Q382 236 354 244 Q328 241 300 227 L265 218 Q249 224 238 234 L222 239 L200 241 L175 238 151 229Z',
'M130 236 Q123 213 135 179 Q150 149 178 133 L202 119 Q215 123 216 136 Q208 146 207 161 Q202 181 200 198 Q189 223 194 246 L195 270 Q176 278 157 267 Q137 254 130 236Z',
'M484 236 Q496 234 508 242 L518 259 505 278 Q487 277 471 269 Q466 252 484 236Z',
'M289 223 Q315 238 340 245 L381 232 L390 242 350 264 331 292 Q312 271 291 263Z']}
];
async function main(){
 const manifest=JSON.parse(await fs.readFile(path.join(delivery,'manifest.json'),'utf8'));
 const baseRaw=await sharp('web/assets/visual/sites.png').extract({left:(19%6)*192,top:Math.floor(19/6)*192,width:192,height:192}).ensureAlpha().raw().toBuffer();
 // The old fixed-camera parent image contains pale external matte. Apply the
 // same native alpha rule before using its lower roots as a supporting plane.
 for(let i=3;i<baseRaw.length;i+=4){const a=baseRaw[i];if(a&&a<238){const t=Math.max(0,Math.min(1,(a-66)/164));baseRaw[i]=Math.round(a*t*t*(3-2*t));}}
 const base=await sharp(baseRaw,{raw:{width:192,height:192,channels:4}}).png().toBuffer();
 const baseHref='data:image/png;base64,'+base.toString('base64');
 const tiles=[];
 for(const a of specs){
  const entry=manifest.entries.find(e=>e.stable_id==='bastion:'+a.id);if(!entry)throw Error(a.id);const master=await fs.readFile(path.join(delivery,entry.image.path));
  if(crypto.createHash('sha256').update(master).digest('hex')!==entry.image.sha256)throw Error('wrong approved master '+a.id);
  const tex=await sharp(master).resize(1320,880).png().toBuffer(),href='data:image/png;base64,'+tex.toString('base64');
  const clips=a.paths.map((d,i)=>`<clipPath id="m${i}" clipPathUnits="userSpaceOnUse"><path d="${d}"/></clipPath>`).join('');
  const baseLayer=a.base?`<g clip-path="url(#rootClip)">${svgImage(baseHref,192,192)}</g>`:'';
  const svg=`<svg xmlns="http://www.w3.org/2000/svg" xmlns:xlink="http://www.w3.org/1999/xlink" width="768" height="768" viewBox="0 0 192 192"><defs><g id="uv">${svgImage(href,660,440)}</g>${clips}<clipPath id="rootClip"><path d="M0 70H192V192H0Z"/></clipPath></defs>${baseLayer}<g transform="${a.world}">${a.paths.map((_,i)=>`<g clip-path="url(#m${i})"><use xlink:href="#uv"/></g>`).join('')}</g></svg>`;
  const raw=await sharp(Buffer.from(svg)).resize(192,192,{kernel:'lanczos3'}).ensureAlpha().raw().toBuffer();
  // Edge-only matte cleanup for the obviously sky-colored fragments at the
  // upper crest outline. Flood from actual transparent pixels; interior
  // material, amber highlights, and dark chitin cannot be selected.
  if(['ridge','stinger','queen','hatch','flesh'].includes(a.id)){
   const N=192,seen=new Uint8Array(N*N),queue=[];
   for(let p=0;p<N*N;p++)if(raw[p*4+3]<8){seen[p]=1;queue.push(p);}
   for(let j=0;j<queue.length;j++){
    const p=queue[j],x=p%N,y=Math.floor(p/N);
    for(const q of [x>0?p-1:-1,x+1<N?p+1:-1,y>0?p-N:-1,y+1<N?p+N:-1]){
     if(q<0||seen[q])continue;
     const k=q*4,r=raw[k],g=raw[k+1],b=raw[k+2],al=raw[k+3];
     if(Math.floor(q/N)<120&&al&&b>=g*.95&&b>=r*.66){raw[k+3]=0;seen[q]=1;queue.push(q);}
    }
   }
  }
  if(a.base){
   // Only the four low-alpha inherited pixels at the old parent cell's
   // extreme left margin are external matte, not a cropped solid root.
   for(let y=0;y<192;y++){const p=y*192*4;if(raw[p+3]>16&&raw[p+3]<=100)raw[p+3]=0;}
  }
  tiles.push(await sharp(raw,{raw:{width:192,height:192,channels:4}}).png().toBuffer());
 }
 await fs.mkdir(path.dirname(out),{recursive:true});
 await sharp({create:{width:768,height:384,channels:4,background:{r:0,g:0,b:0,alpha:0}}}).composite(tiles.map((input,i)=>({input,left:(i%4)*192,top:Math.floor(i/4)*192}))).webp({lossless:true,effort:6}).toFile(out);
 console.log('PASS seven separate exact-reference Standard visual cells; Classic and canonical media untouched.');
}
main().catch(e=>{console.error(e);process.exit(1)});
