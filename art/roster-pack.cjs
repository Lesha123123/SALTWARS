const sharp=require('sharp'),fs=require('fs');
const {createCanvas,loadImage}=require('@napi-rs/canvas');
const root=process.argv[2]||'vsource/Kald-3.3.0',dest=root+'/web/assets/visual/';
const src=process.argv[3]||'renders/';
(async()=>{
for(const id of ['forge','prism','drift','bastion']){
 const slots=[0,4,5,1,8,9,10,...(id==='forge'?[11]:[])];
 for(const size of [112,192]){
 const path=dest+(size===192?'ultra-':'')+id+'.png';
 const original=fs.readFileSync(path),max=original.length;
 let parts=[];
 for(let slot of slots){
 let img;
 if(id==='bastion'&&slot===9){
 let c=createCanvas(416,416),g=c.getContext('2d');
 for(let [k,x,y] of [[5,0,124],[8,177,49]])g.drawImage(await loadImage(src+id+'-'+k+'.png'),x,y,236,236);
 img=c.toBuffer('image/png')
 }else img=src+id+'-'+slot+'.png';
 let tile=await sharp(img).resize(size,size).png().toBuffer();
 parts.push({input:tile,left:(slot%4)*size,top:Math.floor(slot/4)*size,blend:'source'})
 }
 // Replace full cells, preserving other pixels including all structures.
 let raw=await sharp(original).ensureAlpha().raw().toBuffer()
 for(let p of parts){
 let data=await sharp(p.input).ensureAlpha().raw().toBuffer()
 for(let y=0;y<size;y++)data.copy(raw,((p.top+y)*size*4+p.left)*4,y*size*4,(y+1)*size*4)
 }
 let s=()=>sharp(raw,{raw:{width:size*4,height:size*3,channels:4}});
 let buf=await s().png({compressionLevel:9,palette:true,colours:256,dither:0.23,effort:6}).toBuffer()
 console.log(id,size,buf.length,max)
 fs.writeFileSync(path,buf)
 }
}
})()
