"""Retain the authored 4 bridge topology; make the old navigable access
visually readable by baking a local sandy path surface into Standard only.
The historic map and all simulation data remain untouched."""
from pathlib import Path
from PIL import Image,ImageDraw,ImageChops,ImageFilter
import re
ROOT=Path(__file__).resolve().parent.parent
assets=ROOT/'web/assets/visual';src=Image.open(assets/'reservoir.webp').convert('RGB');W=src.width;N=154
scale=W/N
# Read the actual authored collision contour coordinates, not an alternate
# layout. Rasterise only a render-side mask, in the source texture resolution.
raw=(ROOT/'sim/reservoir.go').read_text().split('var shores = [][]vec{')[1].split('\n}')[0]
polys=[]
for group in re.findall(r'\{((?:\{\d+, \d+\},?\s*)+)\}',raw):
 p=[(float(x)/5,float(y)/5) for x,y in re.findall(r'\{(\d+), (\d+)\}',group)]
 if p:polys.append(p)
assert len(polys)==5
def transform(p,rx,ry):
 return [(round((N-x if rx else x)*scale),round((N-y if ry else y)*scale)) for x,y in p]
solid=Image.new('L',src.size);d=ImageDraw.Draw(solid)
for rx in [False,True]:
 for ry in [False,True]:
  for p in polys:d.polygon(transform(p,rx,ry),fill=255)
# Exact author bridge access: only those short path cuts and the apron of
# the existing bridge on each reflected half. Most source map untouched.
lane=Image.new('L',src.size);d=ImageDraw.Draw(lane)
# North corner passes under the visually misleading old painted pipeline,
# then joins the established paved approach and reaches the bridge apron.
routes=[([(29.0,15.2),(34.0,14.3),(37.8,12.8),(40.2,9.5),(46.0,8.7)],3.7),
        ([(64.0,8.2),(68.5,9.5),(70.9,12.8),(72.8,16.8),(73.5,20.3)],3.4)]
for pts,half in routes:
 for rx in [False,True]:
  for ry in [False,True]:
   path=transform(pts,rx,ry);width=round(half*2*scale)
   d.line(path,fill=255,width=width,joint='curve')
   for x,y in path:d.ellipse((x-width/2,y-width/2,x+width/2,y+width/2),fill=255)
# Preserve original rock bodies and bridge metal; no painted stripe on
# impassable contact geometry. Feather into the existing sandy approach.
openmask=ImageChops.invert(solid)
mask=ImageChops.multiply(lane.filter(ImageFilter.GaussianBlur(.75*scale)),openmask.filter(ImageFilter.GaussianBlur(.24*scale)))
# Do not touch the actual bridge span or opposite shore.
protect=Image.new('L',src.size,255);d=ImageDraw.Draw(protect)
for rx in [False,True]:
 for ry in [False,True]:
  p=transform([(67,18.9),(77,18.9),(77,26),(67,26)],rx,ry)
  d.polygon(p,fill=0)
mask=ImageChops.multiply(mask,protect.filter(ImageFilter.GaussianBlur(.4*scale)))
# Existing actual sandy floor is the material, not a flat new color or
# invented rock silhouette. Alternate mirrored tile to keep texture joins.
tile=src.crop((round(10*scale),round(10*scale),round(28*scale),round(31*scale)))
tex=Image.new('RGB',src.size)
for y in range(0,W,tile.height):
 for x in range(0,W,tile.width):
  t=tile
  if (x//tile.width)%2:t=t.transpose(Image.Transpose.FLIP_LEFT_RIGHT)
  if (y//tile.height)%2:t=t.transpose(Image.Transpose.FLIP_TOP_BOTTOM)
  tex.paste(t,(x,y))
out=Image.composite(tex,src,mask)
# Standard map only; existing 1254/627 source resolution, no upscaling.
out.save(assets/'reservoir-standard.webp',quality=93,method=6)
out.resize((627,627),Image.Resampling.LANCZOS).save(ROOT/'art/lite/visual/reservoir-standard.webp',quality=91,method=6)
