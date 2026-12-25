"""Pack only the approved model-audit cells; all neighboring decoded RGBA is exact.
Run from canonical parent resources using independently reviewed offline renders.
The indexed legacy Bastion sheets become RGBA so real chitin isn't forced into
an artificial metallic palette. Atlas UI icons and reference posters are untouched.
"""
from pathlib import Path
from PIL import Image,ImageEnhance
from scipy import ndimage as ndi
import numpy as np
import sys,subprocess,tempfile
root=Path(__file__).resolve().parents[1];organic=Path(sys.argv[1]);growth=Path(sys.argv[2]);
slots=[0,1,4,5,8,10]
def bounds(im):return im.getchannel('A').point(lambda x:255 if x>16 else 0).getbbox()
def get(im,i,n,cols):return im.crop((i%cols*n,i//cols*n,i%cols*n+n,i//cols*n+n))
def place(tile,src,source,target):
 # A common phase transform for idle/working ant prevents any body jitter.
 x,y,u,v=target;b=src.crop(source).resize((u-x,v-y),Image.Resampling.LANCZOS)
 out=Image.new('RGBA',tile.size);out.paste(b,(x,y));return out
src={s:Image.open(organic/f'bastion-{s}.png').convert('RGBA') for s in slots}
assert all(0<bounds(v)[0]<bounds(v)[2]<v.width and 0<bounds(v)[1]<bounds(v)[3]<v.height for v in src.values()),'native render clipped'
union=lambda a,b:(min(a[0],b[0]),min(a[1],b[1]),max(a[2],b[2]),max(a[3],b[3]))
workerSrc=union(bounds(src[0]),bounds(src[10]))
for n in (112,192):
 p=root/'web/assets/visual'/f"{'ultra-' if n==192 else ''}bastion.png"
 old=Image.open(p).convert('RGBA');new=old.copy();size=p.stat().st_size
 workerDest=union(bounds(get(old,0,n,4)),bounds(get(old,10,n,4)))
 for i in slots:
  old_tile=get(old,i,n,4)
  tile=place(old_tile,src[i],workerSrc if i in (0,10) else bounds(src[i]),workerDest if i in (0,10) else bounds(old_tile))
  # Retain exact old cell span, anchor and relative sprite dimensions.
  new.paste(tile,(i%4*n,i//4*n))
 new.save(p,optimize=True);actual=Image.open(p).convert('RGBA')
 for i in range(12):assert (get(old,i,n,4).tobytes()!=get(actual,i,n,4).tobytes())==(i in slots),(p,i)
 print(p.name,size,'→',p.stat().st_size,'bytes; 6 material cells only')
# Correct confirmed reverse front of Salute and thin star tips. Neither
# reference poster nor any adjacent growth cell changes.
a=Image.open(growth/'salute.png').convert('RGBA');arr=np.array(a);labels,count=ndi.label(arr[:,:,3]>16);counts=np.bincount(labels.ravel());counts[0]=0;main=labels==counts.argmax();keep=ndi.binary_dilation(main,iterations=2);arr[~keep]=[0,0,0,0];salute=Image.fromarray(arr,'RGBA');star=Image.open(growth/'star.png').convert('RGBA')
for p,n in [(root/'web/assets/visual/growth.png',192),(root/'art/lite/visual/growth.webp',96)]:
 old=Image.open(p).convert('RGBA');new=old.copy();size=p.stat().st_size
 for i,sp in [(12,salute),(13,star)]:
  # Direct UV output already matches existing ~same dimensions. Keep both
  # axes and orientation; tiny outline variation is an actual design fix.
  new.paste(sp if n==192 else sp.resize((n,n),Image.Resampling.LANCZOS),(i%4*n,i//4*n))
 if p.suffix=='.png':new.save(p,optimize=True)
 else:
  with tempfile.NamedTemporaryFile(suffix='.png') as temp:
   new.save(temp.name);subprocess.run(['convert',temp.name,'-define','webp:lossless=true','-define','webp:exact=true','-define','webp:method=6',str(p)],check=True)
 actual=Image.open(p).convert('RGBA')
 for i in range(16):assert (get(old,i,n,4).tobytes()!=get(actual,i,n,4).tobytes())==(i in (12,13)),(p,i)
 assert actual.tobytes()==new.tobytes()
 print(p.name,size,'→',p.stat().st_size,'bytes; cells 12 and 13 only')
