"""Repair verified pinholes in existing fixed-camera Kald site materials.

Only closed alpha components identified against the actual reference plane are
edited. Intentional negative space (especially the Istok rings) remains open.
Colors come from the retained RGB or the nearest intact material, never from
scene/background. Compiled output is the existing sites atlas, not artwork.
"""
from pathlib import Path
import subprocess, tempfile
from PIL import Image
import numpy as np
from scipy import ndimage as ndi

root=Path(__file__).resolve().parents[2];n=192
paths=(root/'web/assets/visual/sites.png',root/'art/lite/visual/sites.webp')
full=np.array(Image.open(paths[0]).convert('RGBA'));lite=np.array(Image.open(paths[1]).convert('RGBA'))
oldfull=full.copy();oldlite=lite.copy()
# The explicit material islands below were read in the actual 192x192 raw
# cells and checked against the old saved posters. Ring openings excluded.
# Accepted authored planes 1,13,14,16 are intentionally untouched.
slots={4:lambda x,y,k:84<=x<=111 and 64<=y<=150 and k<=100, # cross/sign, not jaws
       10:lambda x,y,k:k<=110, # solid fan housings, blades and side tread highlights
       12:lambda x,y,k:k<=200, # glass, facets & satellites, never the two open rings (>900)
       15:lambda x,y,k:k<=200, # glowing gem, vertical beam & two wings
       17:lambda x,y,k:k<=190, # folded solid crystal surfaces, not the transparent background
       19:lambda x,y,k:55<=x<=136 and 52<=y<=101 and k<=24, # egg surfaces only
       20:lambda x,y,k:45<=x<=144 and 49<=y<=101 and k<=24, # golden sac interiors only
       23:lambda x,y,k:73<=x<=121 and 33<=y<=123 and k<=24} # green living core

def get(sheet,slot,size):
 return sheet[slot//6*size:slot//6*size+size,slot%6*size:slot%6*size+size]
for slot,select in slots.items():
 a=get(full,slot,n);before=a.copy();alpha=before[:,:,3];solid=alpha>=128
 labels,count=ndi.label(ndi.binary_fill_holes(solid)&~solid)
 repair=np.zeros((n,n),dtype=bool)
 for i in range(1,count+1):
  region=labels==i;y,x=np.nonzero(region)
  if select(float(x.mean()),float(y.mean()),len(x)):repair|=region
 if not repair.any():raise RuntimeError(('empty material patch',slot))
 # Recover neighboring RGB on the solid side of each small aperture.
 # Existing colored partial-alpha highlights are preserved. Fully erased
 # texels use a smooth locally weighted hue, biased only to nearby material.
 known=(alpha>=200).astype(float);dist,indices=ndi.distance_transform_edt(~(known>0),return_indices=True)
 if dist[repair].max()>9:raise RuntimeError(('not a small local matte defect',slot,float(dist[repair].max())))
 close=before[indices[0],indices[1],:3].astype(float)
 denom=ndi.gaussian_filter(known,2.1,mode='nearest')
 smooth=np.stack([ndi.gaussian_filter(before[:,:,ch]*known,2.1,mode='nearest')/np.maximum(denom,1e-8) for ch in range(3)],-1)
 rgb=.50*close+.50*smooth
 rgb[denom<.02]=close[denom<.02]
 # RGB often survives the old matte even at tiny alpha: retain it exactly
 # wherever present, including the source crystal/egg highlight.
 kept=(alpha>0)&(before[:,:,:3].max(axis=2)>0)
 rgb[kept]=before[:,:,:3][kept]
 if slot==4:
  # The emblem is a white medical cross in the reference, not an opening.
  yy,xx=np.indices((n,n));mark=repair&(yy>=132)&(yy<=151)&(xx>=88)&(xx<=108)
  rgb[mark]=np.maximum(rgb[mark],[230,225,209])
 a[repair,:3]=np.clip(np.rint(rgb[repair]),0,255).astype(np.uint8)
 a[repair,3]=255
 assert np.array_equal(a[~repair],before[~repair])
 get(lite,slot,96)[:]=np.array(Image.fromarray(a,'RGBA').resize((96,96),Image.Resampling.LANCZOS))
 print(f'slot {slot:2}: {repair.sum():4} actual closed material pixels restored; intact Full pixels exact; distance <= {dist[repair].max():.1f}')
for i in range(24):
 if i not in slots:
  assert np.array_equal(get(full,i,n),get(oldfull,i,n))
  assert np.array_equal(get(lite,i,96),get(oldlite,i,96))
Image.fromarray(full,'RGBA').save(paths[0],optimize=True)
with tempfile.NamedTemporaryFile(suffix='.png') as temp:
 Image.fromarray(lite,'RGBA').save(temp.name)
 subprocess.run(['convert',temp.name,'-define','webp:lossless=true','-define','webp:exact=true','-define','webp:method=6',str(paths[1])],check=True)
assert np.array_equal(np.array(Image.open(paths[0]).convert('RGBA')),full)
assert np.array_equal(np.array(Image.open(paths[1]).convert('RGBA')),lite)
print('PASS exact lossless packing; 16 untouched slots identical in Full and Lite.')
