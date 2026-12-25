// Orthographic 2.5D site sprite baker. UVs refer to the approved built-in site paintings;
// only authored mesh islands render. No photograph, sky, flat backdrop or cast shadow
// quad is shipped to the match. The existing camera & platform draw the ground pass.
// Usage from repository root: node art/sites/bake-approved-structures.cjs [output-dir]
const sharp = require('sharp'), path = require('node:path'), fs = require('node:fs/promises')
const {execFileSync} = require('node:child_process')
const norm='web/assets/visual/sites.png',lite='art/lite/visual/sites.webp'
const slots=[1,13,14]
const out=path.resolve(process.argv[2]||'.')
const pngsrc=b=>'data:image/png;base64,'+b.toString('base64')
const img=(href,w,h)=>'<image xlink:href="'+href+'" width="'+w+'" height="'+h+'"/>'
const D=({id,d},i)=>'<clipPath id="m'+i+'" clipPathUnits="userSpaceOnUse"><path d="'+d+'"/></clipPath>'
const face=(d,warp='')=>({d,warp})
// The reference plane uses 660 x 440 UV units, regardless of original texture resolution.
// Depth planes move independently under the RTS projection: exposed top faces sit
// further from the viewer than the two foreground lips. Crests keep empty negative space.
const geo={
 14:{master:'cinematic-prism-depot-v1.webp',world:'translate(96 105) scale(.315 .382) translate(-337 -190)',
 parts:[
  // Prismatic ventral frame and both blade-shaped flanks. Follow the inside edges too.
  face('M284 50 Q231 106 209 146 Q197 184 228 209 L240 209 260 195 284 191 302 188 311 175 324 169 360 169 372 166 383 175 389 193 420 203 453 209 Q473 186 478 164 Q476 123 436 35 Q466 46 499 76 L550 136 554 185 533 228 505 263 468 304 422 309 378 323 352 333 347 303 329 325 309 335 273 319 228 306 221 313 190 288 160 257 145 241 138 178 148 132 183 97 Q223 71 284 50Z'),
  // Geometric carrying bed and five separate vessel sockets.
  face('M196 214 L225 205 261 194 264 182 291 176 305 172 324 161 363 160 383 172 402 181 430 185 433 201 461 203 475 213 462 253 411 280 354 292 289 282 213 245Z'),
  // Rear-most vessel is high; the inner two sit behind front edge.
  face('M323 95 L331 85 341 83 362 85 369 93 370 163 363 171 341 175 324 169Z','translate(0 -3)'),
  face('M264 121 L273 114 299 114 306 121 307 190 300 196 278 200 264 194Z','translate(-1 -2)'),
  face('M388 121 L397 114 423 114 432 121 433 190 425 198 398 197 388 190Z','translate(1 -2)'),
  face('M228 159 L238 151 263 151 273 158 275 227 269 234 242 237 228 229Z'),
  face('M412 159 L421 151 449 151 459 159 460 227 451 235 426 236 412 229Z'),
  // Front faces overlap the sockets; dark recess is open between the points.
  face('M182 225 L228 238 270 243 309 250 344 222 365 253 433 238 495 225 493 249 452 281 403 300 353 332 349 285 338 289 310 334 279 313 237 290 206 272Z'),
  face('M126 185 Q99 220 83 245 L125 291 187 302 147 267 126 237Z','translate(-1 0)'),
  face('M556 206 L590 257 549 300 490 307 512 280 539 248Z','translate(1 0)')
 ]},
 13:{master:'cinematic-prism-yard-v1.webp',world:'translate(97 99) scale(.353 .370) translate(-329 -177)',
 parts:[
  // Rear crescent and inner vanes. No contour threshold, no punched-out highlights.
  face('M313 8 Q243 14 197 44 Q145 83 128 149 Q129 183 154 211 L217 245 252 249 236 218 Q210 175 226 137 Q239 99 266 73 Q233 89 214 121 Q208 58 313 8Z'),
  face('M389 21 Q454 37 501 88 Q529 128 530 160 Q524 203 501 229 L447 255 418 250 453 207 Q472 169 452 123 Q438 94 413 77 Q449 94 470 126 Q455 65 389 21Z'),
  // Egg-shaped inner core with broad shoulders; keep jewel vein a separate depth plane.
  face('M344 43 Q299 54 278 93 Q249 144 255 184 Q263 215 302 235 L343 257 386 234 Q428 213 433 177 Q432 122 396 75 Q366 47 344 43Z','translate(0 -3)'),
  face('M303 96 L326 124 330 105 341 98 355 98 366 106 370 125 391 96 375 149 351 202 328 165Z','translate(0 -2)'),
  // Left and right outer lower petals; central open V, and separate folded fronts.
  face('M109 164 Q119 202 166 224 L214 246 252 250 286 272 314 302 310 320 Q281 302 242 300 Q186 295 155 268 Q115 235 109 187Z'),
  face('M542 166 Q534 203 500 222 Q472 240 434 251 L402 269 373 307 384 318 Q403 303 450 294 Q500 280 524 242 Q546 204 542 166Z'),
  face('M241 143 Q223 190 259 220 Q277 236 310 250 Q336 263 347 287 L351 308 330 316 311 307 Q308 284 271 266 Q223 243 221 207 Q222 167 241 143Z'),
  face('M446 147 Q465 185 447 208 Q433 227 392 247 Q364 258 348 283 L341 300 354 321 375 302 Q385 279 421 259 Q467 236 470 205 Q470 170 446 147Z'),
  face('M311 303 L338 289 350 271 362 295 386 308 367 318 351 342 334 322Z')
 ]},
 1:{master:'cinematic-forge-yard.webp',world:'translate(98 116.5) scale(.297 .486) translate(-340 -257)',
 parts:[
  // Rear shallow roof horizontals and fixed industrial base. A flattened rear roof is
  // projected separately from the vertical front. Keep the original swinging hook.
  face('M56 348 L60 303 67 294 70 274 82 269 88 254 98 249 99 225 100 203 113 190 130 188 136 161 151 135 175 128 218 128 242 127 281 127 285 120 316 117 325 126 430 126 435 118 464 117 474 126 489 129 508 126 553 127 558 132 559 147 579 150 587 152 606 181 609 185 611 254 616 261 621 289 620 299 596 311 582 312 568 332 551 336 550 349 540 362 492 363 483 378 434 381 429 377 377 374 364 395 235 391 242 371 197 369 194 375 150 372 152 357 58 350Z'),
  // Don't inherit the illustrated yellow crane or its hook in addition to the gameplay crane.
  // Overlap those roof recesses with other, coplanar portions of the same steel material.
  {d:'M171 127 L231 127 227 170 168 170Z',uv:'translate(-61 0)'},
  {d:'M482 131 L544 131 544 182 484 182Z',uv:'translate(54 0)'}
 ]}
}
async function raw(b){return sharp(b).ensureAlpha().raw().toBuffer({resolveWithObject:true})}
function writecell(base,src,slot,n){const w=n*6,x=(slot%6)*n,y=Math.floor(slot/6)*n;for(let i=0;i<n;i++)src.copy(base,4*((y+i)*w+x),4*i*n,4*(i+1)*n)}
async function main(){const hi=await raw(norm),lo=await raw(lite);
 for(const slot of slots){
  const g=geo[slot];const tex=pngsrc(await sharp(path.join('web/assets/atlas',g.master)).resize(990,660).png().toBuffer());const oldHref=slot===1?pngsrc(await fs.readFile("art/sites/forge-yard-crane.png")):null
  const crane='M53 39 L70 39 71 43 162 43 164 39 170 39 175 48 173 59 170 61 167 61 168 70 168 72 172 74 178 80 181 85 179 90 177 88 176 82 171 79 168 76 164 78 159 82 158 89 155 89 154 84 156 78 161 74 164 72 165 61 162 60 160 57 70 57 70 82 67 84 51 84 51 81 53 81 53 60 51 58 51 43Z'
  const instances=g.parts.map((p,i)=>'<g transform="'+(p.warp||'')+'"><g clip-path="url(#m'+i+')"><use xlink:href="#uv" transform="'+(p.uv||'')+'"/></g></g>').join('')
  const svg='<svg xmlns="http://www.w3.org/2000/svg" xmlns:xlink="http://www.w3.org/1999/xlink" width="768" height="768" viewBox="0 0 192 192"><defs><g id="uv">'+img(tex,660,440)+'</g>'+g.parts.map(D).join('')+'<clipPath id="cr"><path d="'+crane+'"/></clipPath></defs><g transform="'+g.world+'">'+instances+'</g>'+(slot===1?'<g clip-path="url(#cr)">'+'<g transform="translate(49 36)">'+img(oldHref,135,58)+'</g>'+'</g>':'')+'</svg>'
  // Downsample in premultiplied RGBA; transparent silhouette outside every authored face.
  const tile=await sharp(Buffer.from(svg)).resize(192,192,{kernel:'lanczos3'}).ensureAlpha().raw().toBuffer()
  const tiny=await sharp(tile,{raw:{width:192,height:192,channels:4}}).resize(96,96,{kernel:'lanczos3'}).raw().toBuffer()
  writecell(hi.data,tile,slot,192);writecell(lo.data,tiny,slot,96);
 }
 for(const [p,data,n] of [[norm,hi,192],[lite,lo,96]]){
  const target=path.join(out,p);await fs.mkdir(path.dirname(target),{recursive:true})
  const opts={raw:{width:6*n,height:4*n,channels:4}}
  if(p===norm)await sharp(data.data,opts).png({compressionLevel:9,adaptiveFiltering:true}).toFile(target);
  else {
   // libwebp defaults to discarding colors under transparent pixels. exact=true
   // is necessary here to preserve ALL unchanged cells' decoded RGBA verbatim.
   const png=await sharp(data.data,opts).png().toBuffer();
   execFileSync('convert',['png:-','-define','webp:lossless=true','-define','webp:exact=true','-define','webp:method=6',target],{input:png})
  }
  const dec=await raw(target);if(!dec.data.equals(data.data))throw Error('non-exact packing: '+p)
 }
}
main().catch(e=>{console.error(e);process.exit(1)})
