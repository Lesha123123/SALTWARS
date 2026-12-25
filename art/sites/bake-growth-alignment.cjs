// Two exact Art-18 references, visual-only proposals before integration.
// Outputs transparent 192px sprites to a supplied directory; no atlas edits.
const sharp=require('sharp'),path=require('node:path'),fs=require('node:fs/promises');
const {execFileSync}=require('node:child_process');
const out=path.resolve(process.argv[2]||'/tmp/kald-growth-check');
const svgImage=(href,w,h)=>`<image xlink:href="${href}" width="${w}" height="${h}"/>`;
async function main(){
 await fs.mkdir(out,{recursive:true});
 const master=await sharp('web/assets/atlas/cinematic-prism-star-v3.webp').resize(1320,880).png().toBuffer();
 const href='data:image/png;base64,'+master.toString('base64');
 // In the archived art the points are long and gently concave, framing the
 // central violet diamond. The four recesses are shaded material, not cuts.
 const contour='M328 35 C337 79 354 107 392 128 C445 153 505 174 586 177 C520 186 476 201 437 224 C409 242 387 269 377 301 Q369 336 373 371 C360 334 340 297 318 278 C288 252 245 233 208 216 C159 197 103 187 53 187 C115 180 173 166 221 150 C276 131 311 101 323 63 Q328 45 328 35Z';
 const star=`<svg xmlns="http://www.w3.org/2000/svg" xmlns:xlink="http://www.w3.org/1999/xlink" width="768" height="768" viewBox="0 0 192 192"><defs><clipPath id="m"><path d="${contour}"/></clipPath></defs><g transform="translate(96 88) scale(.310 .470) translate(-320 -201)"><g clip-path="url(#m)">${svgImage(href,660,440)}</g></g></svg>`;
 await sharp(Buffer.from(star)).resize(192,192).png().toFile(path.join(out,'star.png'));
 // Salute's existing genuine game cell has the long front nose and two
 // cyan forward insets at the bottom, but its side artwork points north.
 // Reorient only the central fuselage, retaining the two existing lateral
 // side pods, their pixel detailing and the game heading convention.
 const cell=await sharp(process.argv[3]||execFileSync('git',['show','0ac08e6a060d2edc08ce40f800006469b4f201c3:web/assets/visual/growth.png'])).extract({left:0,top:576,width:192,height:192}).png().toBuffer();
 const src='data:image/png;base64,'+cell.toString('base64');
 const leftPod='M0 22 L77 22 77 45 71 61 74 78 76 94 71 101 58 110 0 114Z';
 const rightPod='M192 22 L115 22 115 45 121 61 118 78 116 94 121 101 134 110 192 114Z';
 const center='M0 0 H192 V192 H0Z '+leftPod+' '+rightPod;
 const salute=`<svg xmlns="http://www.w3.org/2000/svg" xmlns:xlink="http://www.w3.org/1999/xlink" width="768" height="768" viewBox="0 0 192 192"><defs><g id="cell">${svgImage(src,192,192)}</g><clipPath id="pods"><path d="${leftPod} ${rightPod}"/></clipPath><clipPath id="body"><path d="${center}" clip-rule="evenodd"/></clipPath></defs><g transform="translate(0 37)"><g clip-path="url(#pods)"><use xlink:href="#cell"/></g></g><g transform="translate(192 170) rotate(180)"><g clip-path="url(#body)"><use xlink:href="#cell"/></g></g></svg>`;
 await sharp(Buffer.from(salute)).resize(192,192).png().toFile(path.join(out,'salute.png'));
}
main().catch(e=>{console.error(e);process.exit(1)});
