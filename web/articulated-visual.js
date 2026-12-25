// Visual-only geometry. Sources are already confirmed/visible shot events.
// No movement, range, damage, target acquisition or networking lives here.
export const TAU=2*Math.PI;
export const gunKind=(f,k)=>f==='forge'&&(k==='tower'||k==='heavy')?k:'';
export function towerHeading(angle){
 return (Math.round((Number.isFinite(angle)?angle:Math.PI/2)/TAU*8)%8+8)%8;
}
export function towerMuzzles(frame,heading){
 const a=heading*TAU/8-Math.PI/2,co=Math.cos(a),si=Math.sin(a);
 // Baked image has gun tips at (81,129) and (108,129), pivot (96,82).
 // Reprojection uses inverse .88 perspective; this exactly matches the
 // source texture's new directional frame, not a nominal unit radius.
 return [81,108].map(x=>{
  const u=x-96,v=(129-82)/.88;
  return {x:frame.x+(co*u-si*v)*frame.size/192,
   y:frame.y+((82-96)+(si*u+co*v)*.88)*frame.size/192};
 });
}
export function heavyMuzzles(x,y,r,angle){
 const a=angle+Math.PI/2,co=Math.cos(a),si=Math.sin(a),s=2.8*r/192;
 return [72,116].map(p=>({x:x+((p-96)*co-(13-96)*si)*s,y:y+((p-96)*si+(13-96)*co)*s}));
}
export const walkFrame=(now,walking,id=0)=>walking?(Math.floor((now+id*47)/135)%4+4)%4:-1;
export const movingPartPhase=(now,id=0)=>((now+id*37)%520+520)%520/520;
