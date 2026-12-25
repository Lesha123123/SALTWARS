// Historic replays and snapshots did not carry a swatch. Retain the old
// per-seat colour instead of consulting the currently open lobby.
const legacy=['#b5b4a1','#59dfc6','#ff785e','#9a92ff','#e5c558','#70bfff','#f08dcc','#abdb68','#ffa65d'];
const validHex=x=>typeof x==='string'&&/^#[a-f0-9]{6}$/i.test(x);
export const legacyPlayerColor=id=>legacy[id]||legacy[0];
export function playerColor(p,id=p?.id, fallback=legacyPlayerColor){
 if(validHex(p?.color))return p.color.toLowerCase();
 const old=fallback(id);
 return validHex(old)?old:legacyPlayerColor(id);
}
const escape=s=>String(s??'').replace(/[&<>"']/g,c=>({'&':'&amp;','<':'&lt;','>':'&gt;','"':'&quot;',"'":'&#39;'}[c]));
export function colorPickerHTML(palette,players,you){
 if(!Array.isArray(palette)||palette.length===0)return '';
 const own=players.find(p=>p.id===you),current=playerColor(own);
 const used=new Set(players.filter(p=>p.id!==you).map(p=>playerColor(p)));
 const swatches=palette.filter(c=>validHex(c.hex)).map((c,i)=>{
  const ink=c.hex.toLowerCase(),selected=ink===current,occupied=used.has(ink),label=escape(c.name)+(occupied?' (занят)':'');
  return `<button id="player-color-${i}" type="button" class="player-swatch" data-player-color="${ink}" style="--swatch:${ink}" title="${label}" aria-label="${label}" aria-pressed="${selected}" ${occupied?'disabled':''}>${selected?'✓':occupied?'×':''}</button>`;
 }).join('');
 const name=palette.find(c=>c.hex===current)?.name;
 return `<div class="player-color-picker" role="group" aria-label="Ваш цвет"><span class="shell-label">Ваш цвет${name?' · '+escape(name):''}</span><div class="player-swatches">${swatches}</div></div>`;
}

/** Ground ring in world units. The transform already multiplies by zoom*dpr,
 * so the minimum stroke widths below are in CSS pixels at every camera zoom.
 * Selected: thick light border plus dark contrast edge and owner front stripe.
 * Unselected: smaller, dark-backed owner stripe only; no selection-like halo.
 */
export function paintPlayerRing(c,x,y,r,z,ink,selected,pass){
 const ay=y+r*.25, rx=Math.max(r*1.24,(selected?6.6:4.2)/z), ry=Math.max(r*.83,(selected?4.7:2.9)/z);
 const front=pass==='front',tone=validHex(ink)?ink:'#b5b4a1';
 c.save();c.lineCap='round';
 if(selected){
  c.beginPath();c.ellipse(x,ay,rx,ry,0,front?0:Math.PI,front?Math.PI:2*Math.PI);
  c.lineWidth=Math.max(.16*r,5.2/z);c.strokeStyle='#13262f';c.stroke();
  c.lineWidth=Math.max(.095*r,3.2/z);c.strokeStyle='#d5fff1';c.stroke();
 }
 if(front){
  // Separate inset ownership band, with more obvious thickness when selected.
  const pad=selected?Math.max(.18*r,2.1/z):0;
  c.beginPath();c.ellipse(x,ay,Math.max(1/z,rx-pad),Math.max(1/z,ry-pad*.7),0,.22*Math.PI,.78*Math.PI);
  c.lineWidth=Math.max(.1*r,(selected?3.7:3.1)/z);c.strokeStyle='#14232b';c.stroke();
  c.lineWidth=Math.max(.063*r,(selected?2.45:1.75)/z);c.strokeStyle=tone;c.stroke();
 }
 c.restore();
}
