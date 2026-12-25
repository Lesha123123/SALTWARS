"""Reproducible render-only sprite layering from shipped visual art.
No atlas posters or simulation assets are changed. Pillow, authored alpha.
"""
from pathlib import Path
from PIL import Image, ImageDraw, ImageChops, ImageFilter
import math
ROOT=Path(__file__).resolve().parent.parent
DIR=ROOT/'web/assets/visual'; N=192
def cell(name, cols, i):
 im=Image.open(DIR/name).convert('RGBA'); s=im.width//cols
 return im.crop((i%cols*s,i//cols*s,(i%cols+1)*s,(i//cols+1)*s))
def masked(im,poly):
 m=Image.new('L',im.size); ImageDraw.Draw(m).polygon(poly,fill=255)
 out=im.copy();out.putalpha(ImageChops.multiply(im.getchannel('A'),m));return out,m
def erase(im,m):
 out=im.copy();out.putalpha(ImageChops.subtract(im.getchannel('A'),m));return out
def polygon(im,pts,fill,outline=None):
 ImageDraw.Draw(im).polygon(pts,fill=fill,outline=outline)
def walk(name,slot,limbs):
 src=cell(name,4,slot)
 pieces=[]; mask=Image.new('L',src.size)
 for i,(poly,pivot) in enumerate(limbs):
  part,m=masked(src,poly);mask=ImageChops.lighter(mask,m);pieces.append((part,pivot))
 torso=erase(src,mask)
 frames=[]
 for frame in range(4):
  im=Image.new('RGBA',src.size)
  for i,(part,pivot) in enumerate(pieces):
   # Adjacent legs in antiphase; modest sweep at the actual hip.
   theta=8*math.sin(math.pi/2*frame+math.pi/4+(i%4)*math.pi)
   if i>=len(pieces)//2: theta=-theta
   im.alpha_composite(part.rotate(theta,resample=Image.Resampling.BICUBIC,center=pivot))
  im.alpha_composite(torso)
  frames.append(im)
 return frames
def mirror(poly):return [(191-x,y) for x,y in poly]
def sides(parts):return parts+[(mirror(p),(191-q[0],q[1])) for p,q in parts]
spider=sides([
 ([(31,32),(45,28),(76,42),(79,58),(72,66),(42,52),(20,69),(14,64),(25,47)],(73,49)),
 ([(27,48),(44,45),(76,62),(78,77),(71,83),(38,69),(19,86),(12,84)],(72,66)),
 ([(25,72),(43,70),(74,84),(75,99),(65,101),(41,91),(17,132),(12,128)],(68,89)),
 ([(35,101),(49,96),(71,105),(72,123),(63,133),(45,119),(22,165),(14,166),(27,136)],(67,111)),
])
mantis=sides([
 ([(30,70),(49,72),(79,83),(78,101),(66,106),(45,94),(19,124),(14,123)],(69,91)),
 ([(27,109),(49,105),(79,114),(80,132),(65,139),(43,127),(17,165),(12,166)],(70,119)),
])
walksheet=Image.new('RGBA',(4*N,2*N))
for row,(slot,parts) in enumerate([(4,spider),(5,mantis)]):
 for i,img in enumerate(walk('ultra-bastion.png',slot,parts)):walksheet.alpha_composite(img,(i*N,row*N))
walksheet.save(DIR/'ostov-walk.webp',lossless=True,method=6)

# A body/chassis and head on exactly the same anchor; the turret retains
# the original vehicle artwork instead of drawing a second weapon over it.
heavy=cell('ultra-forge.png',4,1)
headPoly=[(62,10),(82,10),(83,53),(101,63),(106,54),(106,10),(126,10),(127,55),(138,59),(143,73),(143,116),(126,136),(66,136),(49,116),(49,75),(55,58),(62,55)]
head,mask=masked(heavy,headPoly)
body=erase(heavy,mask)
# Underlying support deck and rotation bearing, shade sampled from chassis.
d=ImageDraw.Draw(body)
d.polygon([(46,49),(145,49),(145,135),(124,148),(68,148),(46,134)],fill=(177,70,36,255))
d.polygon([(49,50),(143,50),(133,69),(57,69)],fill=(224,109,59,255))
d.ellipse((54,57,139,137),fill='#393f48',outline='#594438',width=2)
d.ellipse((59,61,134,132),fill='#60636a',outline='#9c7e60',width=2)
d.ellipse((68,70,125,125),fill='#353f4a',outline='#242a31',width=2)
# Keep the Buran and Iris fixed crystal structures intact. Velt guard's
# visibly separate blue emitter pods can turn on their own common bearing.
velt=cell('ultra-drift.png',4,5)
# Velt guard has the two directional emitter pods integral to its wings,
# so animate a central turret only on Marten heavy, rather than detach wings.

# Dyrоkol's old stationary round footing is retained. Only the gun and its
# old baked receiver are removed; actual body/metal panels remain original.
tower=cell('sites.png',6,3)
old=[(49,54),(65,38),(120,38),(137,54),(145,86),(134,97),(119,102),(119,134),(94,140),(74,134),(74,102),(59,97),(48,84)]
_,tm=masked(tower,old)
base=erase(tower,tm)
d=ImageDraw.Draw(base)
# Restore the stationary front under the removed barrels, and round deck.
d.polygon([(74,101),(119,101),(120,135),(109,142),(79,141),(73,131)],fill='#846a55',outline='#4b3329')
d.polygon([(74,124),(119,124),(109,140),(80,140)],fill='#69564f')
d.ellipse((46,56,146,110),fill='#272c32',outline='#151c21',width=2)
d.ellipse((53,54,139,101),fill='#53565b',outline='#88817a',width=2)
d.ellipse((60,59,132,95),fill='#35393f',outline='#1c2028',width=2)

# Reproject the existing painted twin-gun assembly in its own bearing.
# Rotate the assembly in the horizontal plane and restore the camera's
# foreshortening. The stationary barrel-free round footing never rotates.
# Original south-facing source retains its authored texture exactly.
roof,rm=masked(tower,[(54,56),(62,42),(72,39),(119,39),(130,54),(137,68),(134,85),(123,94),(67,94),(54,82)])
guns,gm=masked(tower,[(73,59),(92,59),(92,137),(73,137),(69,126),(73,111),(73,59),(99,59),(117,59),(119,128),(113,139),(96,137),(96,124),(99,106),(99,59)])
# The mask above intentionally covers both tubes and the small central
# shadow seam; no base is included beyond the two barrels.
headArt=Image.new('RGBA',(N,N));headArt.alpha_composite(roof);headArt.alpha_composite(guns)
def turret(angle):
 # The canonical source is south. Affine inverse map about the actual
 # circular bearing, with planar y scale .68. Elevation stays fixed rather
 # than rolling the entire isometric base along with the gun.
 a=angle-math.pi/2;co,si=math.cos(a),math.sin(a);cx,cy=96,82
 aa,bb,dd,ee=co,si/.88,-si*.88,co
 return headArt.transform((N,N),Image.Transform.AFFINE,(aa,bb,cx-aa*cx-bb*cy,dd,ee,cy-dd*cx-ee*cy),Image.Resampling.BICUBIC)
art=Image.new('RGBA',(4*N,3*N))
for i,img in enumerate([base,body,head]+[turret(i*math.tau/8) for i in range(8)]):art.alpha_composite(img,(i%4*N,i//4*N))
art.save(DIR/'articulated.webp',lossless=True,method=6)

# Retain the named approved organ as base, add characteristic mature brood
# and real tumor buds derived from the existing authored creature assets.
# Distinct silhouettes without changing the art posters or mechanics.
special=cell('special-actors.webp',3,1)
node=cell('sites.png',6,22)
mother=cell('growth.png',4,0)
# paired swollen brood sacs: use original brood cluster, not flat circles.
egg,_=masked(mother,[(47,139),(60,124),(67,114),(89,116),(107,127),(115,150),(98,167),(59,167)])
def overlay_crop(dst,src,xy,scale):
 box=src.getbbox();p=src.crop(box);p=p.resize((round(p.width*scale),round(p.height*scale)),Image.Resampling.LANCZOS);dst.alpha_composite(p,xy)
# mother already represents a brood chamber; extend egg-bearing sides
# slightly (actual organ image texture), preserving core and shell.
# Open the original hq shell into a mature brood organ. Preserve its
# real outer horns, front claws, root mat; use the shipped brood texture
# for the inside and compose the seam under the shell rather than paint a
# flat oval or add pasted copies outside.
hq=cell('sites.png',6,18)
mature=hq.copy()
opening=[(43,42),(61,28),(80,33),(96,27),(114,34),(138,29),(150,42),(155,60),(146,86),(137,100),(125,113),(108,108),(95,114),(77,107),(64,112),(49,95),(37,64)]
oc=Image.new('L',(N,N));ImageDraw.Draw(oc).polygon(opening,fill=255)
# Inside uses living fibrous texture and light coming from real sprite.
texture=mother.crop((21,105,174,177)).resize((N,130),Image.Resampling.LANCZOS)
bed=Image.new('RGBA',(N,N));bed.alpha_composite(texture,(0,13))
from PIL import ImageEnhance, ImageOps
rgb=ImageOps.colorize(ImageOps.grayscale(bed),black='#241710',white='#aa7037').convert('RGBA')
rgb.putalpha(oc)
# Feather just the interface, retain the visible original shell/context.
soft=oc.filter(ImageFilter.GaussianBlur(1.7));rgb.putalpha(soft);mature.alpha_composite(rgb)
# central original three brood eggs occupy the open cavity; two smaller
# individual eggs sit behind it. Keep irregular natural texture.
single,_=masked(mother,[(63,130),(68,118),(77,115),(86,120),(91,132),(89,143),(81,149),(70,145),(64,139)])
for pos,sc in [((66,39),.86),((94,37),.97),((116,47),.74),((49,62),.86)]:
 overlay_crop(mature,single,pos,sc)
cluster,_=masked(mother,[(56,155),(60,140),(65,126),(74,114),(86,113),(100,118),(111,134),(117,148),(110,157),(95,164),(76,164),(63,159)])
overlay_crop(mature,cluster,(63,61),1.16)
# Front ridged shell and both side spikes cover the soft joins naturally.
frontShell,_=masked(hq,[(17,97),(36,82),(49,91),(62,108),(76,111),(95,104),(117,110),(133,104),(154,82),(176,97),(183,179),(10,179)])
mature.alpha_composite(frontShell)
# Tumor-producing organ: two attached outgrowths visible before spawning.
tumorous=node.copy()
bud=special.copy()
overlay_crop(tumorous,bud,(21,84),.30)
overlay_crop(tumorous,bud,(125,84),.30)
trunk,_=masked(node,[(73,45),(119,45),(132,108),(145,158),(117,173),(83,166),(51,154),(62,107)])
tumorous.alpha_composite(trunk)
evo=Image.new('RGBA',(2*N,N));evo.alpha_composite(mature,(0,0));evo.alpha_composite(tumorous,(N,0))
evo.save(DIR/'evolution-organs.webp',lossless=True,method=6)
