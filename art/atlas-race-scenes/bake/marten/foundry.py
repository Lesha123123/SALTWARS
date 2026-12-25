"""Marten interactive atlas material study: baked orthographic 3D and real card surfaces. Blender 4.x, CPU 2T."""
import bpy,math,random,os
from mathutils import Vector
from pathlib import Path
from math import sin,cos,pi
random.seed(34); root=Path(__file__).resolve().parent
bpy.ops.wm.read_factory_settings(use_empty=True)
sc=bpy.context.scene; sc.render.engine='CYCLES';sc.cycles.samples=int(os.getenv('M_SAMPLES','8'));sc.cycles.use_denoising=False;sc.cycles.use_adaptive_sampling=True
sc.render.threads_mode='FIXED';sc.render.threads=2
sc.render.resolution_x=1920;sc.render.resolution_y=1080;sc.render.resolution_percentage=int(os.getenv('M_RES','100'));sc.render.image_settings.file_format='PNG'
sc.cycles.max_bounces=4;sc.cycles.diffuse_bounces=2;sc.cycles.glossy_bounces=2;sc.cycles.sample_clamp_indirect=2.0
sc.world=bpy.data.worlds.new('casting shop, diffuse slate twilight');sc.world.use_nodes=True
sc.world.node_tree.nodes['Background'].inputs[0].default_value=(.18,.22,.26,1);sc.world.node_tree.nodes['Background'].inputs[1].default_value=.37
sc.view_settings.view_transform='Standard';sc.view_settings.look='None';sc.view_settings.exposure=0
TH=math.radians(23); UN=.01; ZS=1.45
def xyz(x,y,z=0):return ((x-960)*UN,(540-y-20*ZS*sin(TH))*UN/cos(TH),z*ZS*UN)
def clipping_mark():return {o.as_pointer() for o in bpy.data.objects}
def clipping_store(start):
 for o in bpy.data.objects:
  if o.as_pointer() not in start:o['foreground_clip']=True
def mark_static(start):
 for o in bpy.data.objects:
  if o.as_pointer() not in start:o["static_mount"]=True
def link(h,l):sc.collection.objects.link(h);h.data.materials.append(l);return h
def metal(name,dark,light,metal=.67,rough=.53,scl=2.7,tex=1):
 m=bpy.data.materials.new(name);m.use_nodes=True;n=m.node_tree.nodes;k=m.node_tree.links;bs=n.get('Principled BSDF')
 tc=n.new('ShaderNodeTexCoord');n1=n.new('ShaderNodeTexNoise');n1.inputs['Scale'].default_value=scl;n1.inputs['Detail'].default_value=5.;n1.inputs['Roughness'].default_value=.76
 k.new(tc.outputs['Object'],n1.inputs[0]);r=n.new('ShaderNodeValToRGB');r.color_ramp.elements[0].position=.18;r.color_ramp.elements[0].color=(*dark,1);r.color_ramp.elements[1].position=.82;r.color_ramp.elements[1].color=(*light,1);k.new(n1.outputs['Fac'],r.inputs[0]);k.new(r.outputs['Color'],bs.inputs['Base Color'])
 bs.inputs['Metallic'].default_value=metal
 nr=n.new('ShaderNodeTexNoise');nr.inputs['Scale'].default_value=64;nr.inputs['Detail'].default_value=2.3;k.new(tc.outputs['Object'],nr.inputs[0]);rr=n.new('ShaderNodeValToRGB');rr.color_ramp.elements[0].color=(max(.05,rough-.18),)*3+(1,);rr.color_ramp.elements[1].color=(min(.95,rough+.19),)*3+(1,);k.new(n1.outputs['Fac'],rr.inputs[0]);k.new(rr.outputs[0],bs.inputs['Roughness'])
 bp=n.new('ShaderNodeBump');bp.inputs['Strength'].default_value=.17*tex;bp.inputs['Distance'].default_value=.015;k.new(nr.outputs['Fac'],bp.inputs['Height']);k.new(bp.outputs[0],bs.inputs['Normal']);return m
def em(name,col,s=1):
 m=bpy.data.materials.new(name);m.use_nodes=True;n=m.node_tree.nodes;k=m.node_tree.links;bs=n.get('Principled BSDF');n.remove(bs);e=n.new('ShaderNodeEmission');e.inputs[0].default_value=(*col,1);e.inputs[1].default_value=s;k.new(e.outputs[0],n.get('Material Output').inputs[0]);return m
deck=metal('cold dark rolled steel',(.009,.016,.014),(.042,.057,.053),.43,.61,1.4)
face=metal('furnace black casting',(.016,.023,.023),(.085,.091,.08),.71,.48)
iron=metal('milled iron + oxide',(.032,.031,.023),(.24,.23,.183),.78,.41,3.1)
rus=metal('oxide, umber to orange',(.039,.021,.014),(.14,.076,.036),.62,.55,2.6)
copp=metal('heat aged copper',(.066,.034,.017),(.34,.18,.064),.77,.40)
paint=metal('old industrial ochre enamel',(.105,.050,.014),(.65,.31,.058),.38,.52,4)
rub=metal('braided hydraulic hose',(.005,.008,.009),(.030,.038,.039),.15,.69,6)
black=metal('dark throat',(.002,.003,.003),(.013,.019,.017),.09,.82)
hot=em('heat',(.97,.165,.027),1.8);heat2=em('heat amber',(1,.38,.09),2.6)
def mesh(n,vs,fs,mat,b=0):
 me=bpy.data.meshes.new(n);me.from_pydata(vs,[],fs);me.update()
 ob=link(bpy.data.objects.new(n,me),mat)
 if b:
  mod=ob.modifiers.new('cast & machined edge','BEVEL');mod.width=b*UN;mod.segments=2;mod.harden_normals=True
  mod=ob.modifiers.new('mass normals','WEIGHTED_NORMAL');mod.keep_sharp=True
 return ob
def poly(n,pts,z,h,m,b=1.5):
 vs=[xyz(x,y,zz) for zz in (z,z+h) for x,y in pts];N=len(pts)
 fs=[tuple(range(N)),tuple(range(2*N-1,N-1,-1))]+[(i,i+N,(i+1)%N+N,(i+1)%N) for i in range(N)]
 return mesh(n,vs,fs,m,b)
def plate(n,x,y,w,h,z,d,m,b=2,cut=0):
 t=cut;return poly(n,[(x+t,y),(x+w-t,y),(x+w,y+t),(x+w,y+h-t),(x+w-t,y+h),(x+t,y+h),(x,y+h-t),(x,y+t)],z,d,m,b) if cut else poly(n,[(x,y),(x+w,y),(x+w,y+h),(x,y+h)],z,d,m,b)
def tube(n,pts,r,m,smooth=False):
 cv=bpy.data.curves.new(n,'CURVE');cv.dimensions='3D';cv.resolution_u=12;cv.bevel_depth=r*UN;cv.bevel_resolution=3;cv.resolution_u=10;cv.use_fill_caps=True
 if smooth:
  spl=cv.splines.new('BEZIER');spl.bezier_points.add(len(pts)-1)
  for a,p in zip(spl.bezier_points,pts):a.co=xyz(*p);a.handle_left_type='AUTO';a.handle_right_type='AUTO'
 else:
  spl=cv.splines.new('POLY');spl.points.add(len(pts)-1)
  for a,p in zip(spl.points,pts):a.co=(*xyz(*p),1)
 return link(bpy.data.objects.new(n,cv),m)
def cyl(n,x,y,z,r,h,m,N=32):
 pts=[(x+r*cos(i*2*pi/N),y+r*sin(i*2*pi/N)) for i in range(N)];return poly(n,pts,z,h,m,min(1.3,h*.22))
def ring(n,x,y,z,r,t,m,N=64):
 ps=[(x+r*cos(t*2*pi/N),y+r*sin(t*2*pi/N),z) for t in range(N+1)];return tube(n,ps,t,m)
def bolt(x,y,z,r=5):
 cyl('washer',x,y,z,r*1.4,1.9,face,16);cyl('hex forging',x,y,z+1.6,r,5,iron,6);cyl('socket',x,y,z+6.75,r*.38,.3,black,6)
def rivets(ps,z,r=4):
 for x,y in ps:bolt(x,y,z,r)
# floor, split backing plates and narrow overlapping perforated channels
plate('shop body',-115,-105,2160,1300,-99,32,deck,7)
for i,(x,y,w,h) in enumerate([(-10,55,733,300),(736,52,582,297),(1324,58,635,302),(-100,365,440,680),(343,368,570,646),(920,365,523,667),(1449,367,550,679)]):
 plate('lower chassis plate',x,y,w,h,-70,18,deck,4,12)
 for j in range(3):
  vx=x+w*.12+j*w*.33
  cyl('flush bolt',vx,y+16,-52,3.0,.8,iron,10)
# strong physical infrastructure troughs running between cassettes
for x in [59,636,1217,1787]:
 plate('dovetail guide recess',x-15,335,36,550,-42,17,black,3,5)
 for dx in [-14,14]:plate('rail edges',x+dx,345,4,550,-34,11,iron,1)
 for y in range(375,910,25):plate('guide teeth',x-7,y,17,3,-23,5,rus,.9)
# hero: armored face plate and reinforced rib over its shoulder
poly('headstock cast steel',[(86,88),(1030,88),(1065,122),(1035,247),(1002,279),(85,279),(73,265),(73,105)],-48,68,face,6)
poly('headstock lower return',[(71,278),(1012,278),(1061,241),(1100,243),(1019,292),(76,292)],-54,41,iron,3)
# upper right: a heavy pulley/flywheel with an old yellow safety cover, real blade and axle depth.
wx,wy=1539,40
cyl('wheel housing offset',wx+5,wy+5,-51,245,64,face)
for rad,z,width,mat in [(234,15,14,iron),(214,13,5,rus),(188,19,11,iron),(174,17,3,rus),(90,19,12,face),(75,42,6,iron)]:
 ring('concentric rolled flange',wx,wy,z,rad,width,mat,90)
cyl('fan dark well',wx,wy,-26,204,3,black)
for i in range(17):
 a=i*2*pi/17+.10
 def p(rr,q):return(wx+rr*cos(a+q),wy+rr*sin(a+q))
 pts=[p(82,0),p(98,-.03),p(178,.15),p(187,.245),p(145,.205),p(88,.116)]
 poly('curved turbine impeller',pts,0,15,iron if i%4 else rus,2);tube('burnished vane lip',[(*p(rr,off),17) for rr,off in [(99,-.03),(148,.073),(178,.15)]],1.4,iron)
for i in range(18):
 a=i*2*pi/18+.08;bolt(wx+224*cos(a),wy+224*sin(a),-7,5)
cyl('bearing cap',wx,wy,20,70,23,face,48);cyl('silver keyed collar',wx,wy,42,43,7,iron,48);cyl('large hex boss',wx,wy,49,30,15,rus,6);cyl('axle pocket',wx,wy,65,12,1,black)
def arcPlate(n,x,y,ri,ro,a,b,z,h,m):
 pts=[(x+ro*cos(a+(b-a)*i/26),y+ro*sin(a+(b-a)*i/26)) for i in range(27)]+[(x+ri*cos(a+(b-a)*i/26),y+ri*sin(a+(b-a)*i/26)) for i in range(26,-1,-1)];poly(n,pts,z,h,m,3)
arcPlate('ochre turbine partial guard',wx,wy,209,263,.30,1.47,9,38,paint)
for a in [.38,.67,1.02,1.37]:
 x=wx+240*cos(a);y=wy+240*sin(a);bolt(x,y,48,5)
# right side hot furnace/baffle, not empty wall
poly('furnace mouth',[(1744,43),(1955,71),(1955,344),(1774,288),(1733,207)],-52,26,black,4)
for i in range(7):
 y=57+i*32
 tube('glowing fire slot',[(1762,y,-23),(1916,y+29,-23),(1982,y+28,-23)],3.8,hot)
 tube('covering charred louvers',[(1751,y-8,-9),(1919,y+20,-9),(1985,y+19,-9)],7,face)
# Upper left conduit pack and down the outer edge. Layered clamps cross casings.
for i in range(3):
 o=i*13
 tube('hydraulic feed',[(13+o,-30,-28),(23+o,127,-22),(23+o,278,-20),(34+o,321,-14),(74+o,348,-18),(91+o,402,-20)],6.8,rub if i!=1 else copp,True)
for i in range(4):
 o=i*9
 tube('woven four hose trunk',[(1960,268+o,-20),(1890,270+o,-18),(1830,302+o,-15),(1808+o,370,-10),(1815+o,420,-10),(1850+o,533,-7),(1844+o,727,-12),(1821+o,823,0),(1801+o,944,2)],5.7,rub if i<3 else copp,True)
for x,y in [(39,168),(41,196),(1849,517),(1854,561),(1843,785)]:
 plate('cable collar',x-25,y-4,54,10,-13,12,iron,2,2);bolt(x+21,y+1,0,3)
# clear action positions with large safe zones outside construction art.
for idx,(x,id) in enumerate([(112,'hq'),(690,'yard'),(1268,'lab')]):
 y=395+([0,11,-3][idx]);w=503;h=417
 # Physical cassette/backplate with two industrial cast shoulder lugs at different depths.
 plate('deep shock slab '+id,x-18,y-17,w+36,h+42,-69,60,black,8,18)
 plate('steel panel chassis '+id,x-13,y-11,w+26,h+27,-31,43,iron,4,11)
 plate('cast lip '+id,x-7,y-7,w+14,h+14,7,11,face,3,7)
 # emitting real art for full-frame legibility, no manual retouch and zero cropping.
 me=bpy.data.meshes.new('approved '+id);pts=[(x,y+h),(x+w,y+h),(x+w,y),(x,y)]
 me.from_pydata([xyz(xx,yy,20) for xx,yy in pts],[],[(0,1,2,3)]);me.update();uv=me.uv_layers.new()
 for a,b in zip(uv.data,[(0,0),(1,0),(1,1),(0,1)]):a.uv=b
 m=bpy.data.materials.new('print '+id);m.use_nodes=True;n=m.node_tree.nodes;k=m.node_tree.links;sh=n.new('ShaderNodeEmission');te=n.new('ShaderNodeRGB');te.outputs[0].default_value=(.019,.023,.022,1);ao=n.new('ShaderNodeAmbientOcclusion');ao.inputs['Color'].default_value=(1,1,1,1);ao.inputs['Distance'].default_value=.35;ao.samples=12;mix=n.new('ShaderNodeMixRGB');mix.blend_type='MULTIPLY';mix.inputs[0].default_value=.73;k.new(te.outputs[0],mix.inputs[1]);k.new(ao.outputs['AO'],mix.inputs[2]);k.new(mix.outputs[0],sh.inputs['Color']);k.new(sh.outputs[0],n.get('Material Output').inputs['Surface']);ob=link(bpy.data.objects.new('card '+id,me),m)
 fg=clipping_mark()
 # uneven overhanging physical latches, on safe edges not subject matter.
 for xi,yi,sgn in [(x-16,y+31,1),(x+w+15,y+h-47,-1)]:
  pts=[(xi-8*sgn,yi-13),(xi+12*sgn,yi-13),(xi+30*sgn,yi-4),(xi+28*sgn,yi+8),(xi+9*sgn,yi+11),(xi-8*sgn,yi+10)]
  if sgn<0:pts=pts[::-1]
  poly('overhanging forged dog',pts,21,12,iron,2);bolt(xi+3*sgn,yi,34,4.3)
 # side mounting pins
 for xx in [x-7,x+w+7]:
  for yy in [y+9,y+h-9]:bolt(xx,yy,16,3)
 clipping_store(fg)
 # footer behind panel
 plate('underslung sprung damper',x+54,y+h+19,w-108,20,-42,20,rus,3,4)
 for xx in range(x+65,x+w-60,23):plate('cooling fin',xx,y+h+26,5,23,-37,20,face,1)
# heavy asymmetric plumbing, leads physically behind lower left cassette and OVER one corner.
tube('sweeping low return', [(-30,921,8),(100,916,8),(157,886,3),(219,853,2),(284,845,8),(349,840,9),(431,828,-13)],22,rus,True)
tube('outer dark steel pipe',[(-40,960,22),(87,958,20),(173,932,18),(215,898,21),(308,878,13),(397,876,11),(460,852,-15)],17,iron,True)
# bolted union and coupling seated on pipe
for x in (53,67,81):
 plate('cast pipe band',x,896,6,38,9,16,iron,2)
# gear ring partly visible lower right behind pipe assembly, emboss visual workshop continuity
gx,gy=1856,1084
cyl('cog dark web',gx,gy,-38,180,18,face,80);ring('cog rim',gx,gy,-14,163,17,iron,80)
for i in range(30):
 a=i*2*pi/30;R=183
 pts=[(gx+r*cos(a+da),gy+r*sin(a+da)) for r,da in [(159,-.10),(184,-.06),(186,.055),(160,.10)]];poly('cast tooth',pts,-27,20,iron,2)
for j in range(3):
 o=j*11;tube('return power bundle',[(1961,886+o,1),(1782,906+o,-7),(1712,949+o,0),(1616,964+o,0),(1542,957+o,-2),(1476,920+o,-5),(1424,862+o,-6)],4.7,copp if j==1 else rub,True)
# bottom extrusion, raised backfold and engraved slots
plate('sub-deck lower access',461,912,999,133,-41,63,deck,4,13)
for i in range(30):
 x=1073+i*11
 poly('inset cooling grille',[(x,951),(x+5,951),(x-5,978),(x-10,978)],22,2,black,.7)
for x,y in [(472,925),(1444,924),(472,1030),(1444,1030)]:bolt(x,y,23,4)
# lower left piston terminates at front corner, clevis overlaps real card outer edge.
fg=clipping_mark()
pts=[(31,764,12),(61,775,17),(82,789,25),(105,798,29),(124,795,31)]
tube('forged protection handle',pts,6,iron,True)
for x,y in [(31,764),(124,795)]:cyl('brace foot',x,y,17,10,8,rus,12);bolt(x,y,25,5)
clipping_store(fg)
# accents: visible scraped enamel & steel witness marks as clustered physical flecks
for i in range(72):
 x=random.uniform(76,720);y=random.uniform(259,280);l=random.uniform(2,16);tube('scraped edge',[(x,y,-17.9),(x+l,y-random.uniform(0,1.3),-17.9)],.32,iron)
# Distinct heater on the bridge of right and middle panel, with incandescent slots in a narrow service channel.
plate('protected heater mouth',1212,557,33,157,-34,20,black,3,6)
for i in range(12):
 y=565+i*12;plate('incandescent ceramic',1217,y,20,4,-13,2,hot if i%3 else heat2,.65,1)
 plate('heater grille vane',1215,y+4,25,4,-11,6,iron,1)
fg=clipping_mark()
exec((root/'refinements.py').read_text())
exec((root/'depth_v2.py').read_text())
clipping_store(fg)
# lighting: broad cold softbox across left steel, warm raking sources from mouths to signal actual depth.
def light(n,typ,p,power,col,sz,target=None):
 d=bpy.data.lights.new(n,typ);d.energy=power;d.color=col;o=bpy.data.objects.new(n,d);sc.collection.objects.link(o);o.location=xyz(*p)
 if typ=='AREA':d.shape='DISK';d.size=sz
 else:d.shadow_soft_size=sz
 if target:o.rotation_euler=(Vector(xyz(*target))-o.location).to_track_quat('-Z','Y').to_euler()
light('warehouse windows','AREA',(360,145,580),1010,(.79,.85,.91),5.0,(742,563,0))
light('large broad bounce','AREA',(1882,986,425),390,(.72,.79,.83),3.4,(1225,425,0))
light('furnace kick','AREA',(1874,273,157),104,(1,.30,.065),1.6,(1470,331,0))
light('offscreen forge','AREA',(-65,939,130),120,(1,.34,.095),2,(472,872,0))
light('upper centre edge light','AREA',(1120,280,220),90,(.72,.80,.87),1.66,(1230,413,14))
light('heater spill','POINT',(1227,638,19),3.4,(1,.18,.04),.25)
# tilt the overhead camera slightly to retain visible side walls; convert virtual layout to cast plane exactly once.
camD=bpy.data.cameras.new('overhead exhibition camera');cam=bpy.data.objects.new('overhead exhibition camera',camD);sc.collection.objects.link(cam);cam.location=(0,-30*sin(TH),30*cos(TH));cam.rotation_euler=(TH,0,0);camD.type='ORTHO';camD.ortho_scale=19.2;sc.camera=cam
sc.render.filepath=str(Path(os.getenv('M_OUT',str(root/'foundry-base.png'))))
if os.getenv('M_CROP')=='pipe':
 sc.render.use_border=True;sc.render.use_crop_to_border=True
 sc.render.border_min_x=880/1920;sc.render.border_max_x=1400/1920
 sc.render.border_min_y=(1080-370)/1080;sc.render.border_max_y=(1080-50)/1080
if os.getenv('M_PASS')=='front':
 sc.render.film_transparent=True;sc.render.image_settings.color_mode='RGBA'
 for ob in sc.objects:
  if ob.type in {'MESH','CURVE'} and (not ob.get('foreground_clip') or ob.get('static_mount')):ob.visible_camera=False
elif os.getenv('M_PASS')=='empty':
 for ob in sc.objects:
  if ob.get('foreground_clip') and not ob.get('static_mount') or ob.name.startswith('card '):ob.hide_render=True
bpy.ops.render.render(write_still=True)
