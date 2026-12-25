"""Replace one native roster cell without altering any other decoded pixels.

Usage: python3 art/pack-roster-slot.py drift 1 renders/drift-1.png
Keeps the existing indexed PNG palette, including alpha and dimensions.
Only a baked nonfunctional game sprite is mapped to that existing palette.
"""
from pathlib import Path
import sys
import numpy as np
from PIL import Image

faction, slot, render = sys.argv[1:]
slot = int(slot)
assert faction in ('forge','drift','prism','bastion') and 0 <= slot < 12
root = Path(__file__).resolve().parents[1]
src = Image.open(render).convert('RGBA')
for size in (112,192):
    path = root/'web/assets/visual'/f"{'ultra-' if size==192 else ''}{faction}.png"
    old = Image.open(path)
    assert old.mode=='P' and old.size==(size*4,size*3)
    palette = np.asarray(old.getpalette(), dtype=np.float64).reshape(-1,3)
    alpha = old.info.get('transparency',255)
    if isinstance(alpha,bytes):
        al = np.full(len(palette),255,dtype=np.float64)
        al[:len(alpha)] = np.frombuffer(alpha,dtype=np.uint8)
    else:
        al = np.full(len(palette),255,dtype=np.float64)
        if isinstance(alpha,int) and 0 <= alpha < len(al): al[alpha] = 0
    candidate = np.column_stack((palette*al[:,None]/255,al))
    cell = np.asarray(src.resize((size,size),Image.Resampling.LANCZOS),dtype=np.float64).reshape(-1,4)
    colors = np.column_stack((cell[:,:3]*cell[:,3,None]/255,cell[:,3]))
    # Alpha-aware mapping with the old palette: exact pixels outside the slot.
    new_idx = np.empty(len(colors),dtype=np.uint8)
    for i in range(0,len(colors),1024):
        dst = colors[i:i+1024,None,:] - candidate[None,:,:]
        dst[:,:,3] *= 1.5
        new_idx[i:i+1024] = np.argmin(np.sum(dst**2,axis=2),axis=1)
    original_idx=np.asarray(old).copy()
    x,y=slot%4*size,slot//4*size
    changed=original_idx.copy()
    changed[y:y+size,x:x+size]=new_idx.reshape(size,size)
    before=path.stat().st_size
    output=Image.fromarray(changed,mode='P')
    output.putpalette(old.getpalette())
    output.save(path,optimize=True,**{k:v for k,v in old.info.items() if k in ('transparency','dpi')})
    actual=Image.open(path)
    check=np.asarray(actual).copy()
    check[y:y+size,x:x+size]=original_idx[y:y+size,x:x+size]
    assert np.array_equal(check,original_idx)
    assert actual.getpalette()==old.getpalette() and actual.info.get('transparency')==old.info.get('transparency')
    print(path.name, old.size, before, '→',path.stat().st_size,'only one cell changed, old palette/alpha intact')
