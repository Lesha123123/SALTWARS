"""Offline native 2.5D silhouette/organic material pass of five Ostov bodies.

Usage: blender -b -t 4 -P art/bake-ostov-organic.py -- /tmp/ostov-native
Reference planes are the five existing saved posters. No simulation geometry,
collision, movement or dynamic 3D is used by this offline artwork baker.
"""
import bpy, math, sys
from pathlib import Path
from mathutils import Vector
from math import sin,cos,pi
out=Path(sys.argv[sys.argv.index('--')+1]);out.mkdir(parents=True,exist_ok=True)
bpy.ops.wm.read_factory_settings(use_empty=True)
sc=bpy.context.scene
sc.render.engine='CYCLES';sc.cycles.samples=48;sc.cycles.max_bounces=4;sc.cycles.use_denoising=False
sc.render.resolution_percentage=100;sc.render.resolution_x=sc.render.resolution_y=416
sc.render.film_transparent=True;sc.render.image_settings.color_mode='RGBA';sc.render.image_settings.file_format='PNG'
sc.world=bpy.data.worlds.new('Sky');sc.world.color=(.60,.65,.59)
sc.view_settings.view_transform='AgX';sc.view_settings.look='AgX - Medium High Contrast';sc.view_settings.exposure=-.33
bpy.ops.object.camera_add(location=(0,-6,9));cam=bpy.context.object;sc.camera=cam;cam.data.type='ORTHO';cam.data.ortho_scale=3.45
cam.rotation_euler=Vector((0,6,-9)).to_track_quat('-Z','Y').to_euler()
for xyz,power,size,col in [((-3.3,1.8,5.8),760,3.8,(1,.92,.75)),((3.5,2.4,4.4),280,3,(.72,.84,.68)),((0,-4,2.2),115,3.6,(.85,.78,.62))]:
 bpy.ops.object.light_add(type='AREA',location=xyz);o=bpy.context.object;o.rotation_euler=(-Vector(xyz)).to_track_quat('-Z','Y').to_euler();o.data.energy=power;o.data.size=size;o.data.color=col

def rgba(h):return tuple((int(h[i:i+2],16)/255)**2.2 for i in [0,2,4])+(1,)
def organic(name,colors,scale,rough,bump=.18,sss=.04):
 m=bpy.data.materials.new(name);m.use_nodes=True;n=m.node_tree.nodes;l=m.node_tree.links;p=n.get('Principled BSDF')
 p.inputs['Metallic'].default_value=0;p.inputs['Roughness'].default_value=rough;p.inputs['Subsurface Weight'].default_value=sss;p.inputs['Specular IOR Level'].default_value=.31
 coord=n.new('ShaderNodeTexCoord');noise=n.new('ShaderNodeTexNoise');noise.inputs['Scale'].default_value=scale;noise.inputs['Detail'].default_value=3.5;noise.inputs['Roughness'].default_value=.74;l.new(coord.outputs['Generated'],noise.inputs['Vector'])
 ramp=n.new('ShaderNodeValToRGB');ramp.color_ramp.elements.remove(ramp.color_ramp.elements[1]);ramp.color_ramp.elements[0].position=.16;ramp.color_ramp.elements[0].color=rgba(colors[0]);
 for x,c in zip([.48,.78],colors[1:]):ramp.color_ramp.elements.new(x).color=rgba(c)
 l.new(noise.outputs['Fac'],ramp.inputs['Fac']);l.new(ramp.outputs['Color'],p.inputs['Base Color'])
 grain=n.new('ShaderNodeTexNoise');grain.inputs['Scale'].default_value=38;grain.inputs['Detail'].default_value=2.2;l.new(coord.outputs['Generated'],grain.inputs['Vector']);bn=n.new('ShaderNodeBump');bn.inputs['Strength'].default_value=bump;bn.inputs['Distance'].default_value=.055;l.new(grain.outputs['Fac'],bn.inputs['Height']);l.new(bn.outputs['Normal'],p.inputs['Normal'])
 return m
shell=organic('Moss chitin',('213419','4c5f25','839245'),3.7,.45,.21)
beetle=organic('Dark olive plate',('2e2919','4b5926','879344'),3.9,.45,.20)
armor=organic('Thick scarab shell',('282317','474d26','777346'),3.9,.40,.19)
limb=organic('Worn articulated exoskeleton',('211e16','56462b','8c774d'),5.1,.62,.22)
join=organic('Flexible dark membrane',('171e13','352f20','57482f'),6.3,.73,.22,.07)
edge=organic('Ivory horn with living base',('56482c','9b885a','d6c48c'),4.3,.48,.15)
eye=organic('Amber compound eye',('594515','c59a41','f0d26c'),8,.31,.16)
acid=organic('Amber salt glint',('8b6820','d9b540','e3da83'),6,.48,.15)
objects=[]
def keep(o,m):
 objects.append(o);o.data.materials.append(m)
 if hasattr(o.data,'polygons'):
  for p in o.data.polygons:p.use_smooth=True
 return o

def egg(x,y,z,rx,ry,rz,m,angle=0):
 bpy.ops.mesh.primitive_uv_sphere_add(segments=32,ring_count=20,location=(x,y,z));o=bpy.context.object;o.scale=(rx,ry,rz);o.rotation_euler.z=angle
 bpy.ops.object.transform_apply(location=False,rotation=False,scale=True);return keep(o,m)

def tapered(points,radii,m):
 # A curved, organic tapered tube with no mechanical hinges or bright pins.
 verts=[];faces=[];ring=12
 for i,p in enumerate(points):
  p=Vector(p);dv=Vector(points[min(i+1,len(points)-1)])-Vector(points[max(0,i-1)]);d=dv.normalized();u=d.cross(Vector((0,0,1)))
  if u.length<.05:u=d.cross(Vector((0,1,0)))
  u.normalize();v=d.cross(u);rad=radii[i]
  verts += [tuple(p+u*rad*cos(j*2*pi/ring)+v*rad*sin(j*2*pi/ring)) for j in range(ring)]
 for i in range(len(points)-1):
  for j in range(ring):faces.append((i*ring+j,i*ring+(j+1)%ring,(i+1)*ring+(j+1)%ring,(i+1)*ring+j))
 faces.append(tuple(reversed(range(ring))));faces.append(tuple(range((len(points)-1)*ring,len(points)*ring)))
 me=bpy.data.meshes.new('Tapered organic appendage');me.from_pydata(verts,[],faces);me.update();o=bpy.data.objects.new('Tapered organic appendage',me);sc.collection.objects.link(o);keep(o,m)
 sub=o.modifiers.new('Organic radius interpolation','SUBSURF');sub.levels=1;sub.render_levels=2
 return o

def leg(s,y,inner,w,reach,mat=limb,bulky=False):
 # Angled femur widens at the shoulder then tapering tibia reaches the ground.
 x=s*w;tip=s*reach;th=.115 if bulky else .079
 sweep=.40*y-.10
 p=[(s*inner,y,.30),(x*.70,y+.07,.50),(x,y+.10,.63),(x*1.05,y+sweep*.40,.48),(tip,y+sweep,.10),(tip+s*.045,y+sweep-.05,.048)]
 tapered(p,[th*.88,th*1.45,th*1.10,th*.91,th*.51,.013],mat)
 egg(x*.99,y+.095,.60,th*1.12,th*.89,th*1.0,mat)

def mandibles(s,y,w,l,m=limb):
 tapered([(s*.17,y,.43),(s*w,y+.23,.40),(s*w*.86,y+l*.87,.35),(s*.13,y+l,.31)], [.115,.12,.08,.012],m)

def worker(working):
 # Six legs, an actual narrow thorax, round banded abdomen and two mandibles.
 for s in [-1,1]:
  for y,w,reach in [( .48,.73,1.02),(.02,.84,1.10),(-.49,.77,.94)]:leg(s,y,.20,w,reach,limb)
 egg(0,-.58,.44,.44,.52,.43,shell);egg(0,-.01,.36,.19,.33,.21,join);egg(0,.46,.47,.31,.30,.27,beetle)
 for s in [-1,1]:
  egg(s*.235,.56,.58,.081,.090,.079,eye);mandibles(s,.62,.32,.49,edge)
  y=.84 if working else 1.12
  tapered([(s*.21,.55,.62),(s*.39,.79,.64),(s*.60,y,.50)], [.027,.023,.006],limb)
  if working:egg(s*.11,.91,.30,.05,.07,.045,acid)

def spider():
 # Exactly four articulated pairs. Long curved ground legs, not metal rods.
 for s in [-1,1]:
  for y,w,reach in [(.42,.78,1.02),(.18,.92,1.18),(-.13,.97,1.20),(-.44,.85,1.12)]:leg(s,y,.22,w,reach,limb)
 egg(0,-.39,.45,.53,.59,.43,beetle);egg(0,.35,.46,.36,.34,.30,join)
 for s in [-1,1]:
  egg(s*.22,-.36,.71,.22,.46,.16,shell,-s*.08)
  egg(s*.18,.49,.68,.085,.088,.079,eye);egg(s*.080,.61,.62,.064,.061,.059,eye)
 tapered([(0,.36,.44),(0,.63,.36),(0,.76,.30)],[.092,.062,.015],limb)

def mantis():
 # Four ground legs + long distinct organic forelegs and a clearly forward head.
 for s in [-1,1]:
  for y,w,reach in [(.08,.72,.95),(-.43,.79,.99)]:leg(s,y,.18,w,reach,limb)
 egg(0,-.49,.42,.35,.70,.34,beetle);egg(0,.12,.49,.23,.49,.29,join)
 for s in [-1,1]:
  egg(s*.14,-.43,.63,.22,.60,.16,shell,s*.09)
  tapered([(s*.19,.22,.53),(s*.65,.35,.67),(s*.79,.58,.76),(s*.66,1.24,.67),(s*.43,1.07,.54),(s*.28,.83,.44)], [.10,.135,.13,.087,.07,.014],beetle)
  for j in range(3):
   t=(j+.2)/3.3;y=.76+t*.37;x=s*(.75-.13*t)
   tapered([(x,y,.67),(x-s*.12,y-.04,.57)],[.035,.007],edge)
 egg(0,.51,.57,.30,.23,.23,beetle)
 for s in [-1,1]:
  egg(s*.216,.57,.64,.097,.083,.09,eye)
  tapered([(s*.16,.67,.65),(s*.22,.91,.67),(s*.28,1.15,.59)],[.018,.013,.004],limb)

def hercules():
 # Large paired elytra with a visible seam plus the main forward horn.
 for s in [-1,1]:
  for y,w,reach in [(.41,.70,.91),(-.12,.84,1.04),(-.58,.81,.94)]:leg(s,y,.27,w,reach,limb,True)
 egg(0,-.31,.38,.72,.93,.40,join)
 for s in [-1,1]:egg(s*.34,-.42,.60,.39,.74,.34,beetle,s*.035)
 egg(0,.43,.45,.42,.44,.28,shell)
 for s in [-1,1]:
  egg(s*.29,.61,.53,.067,.080,.067,eye)
  tapered([(s*.27,.56,.47),(s*.30,.92,.41),(s*.38,1.12,.44)],[.105,.075,.016],beetle)
 tapered([(0,.42,.68),(0,.69,.68),(0,1.06,.66),(0,1.38,.81),(0,1.54,.99)],[.18,.165,.117,.070,.005],edge)

def plate(s):
 # A continuous domed carapace half: a narrow midline seam stays near x=0
 # throughout the shell, while the thick outer lip curves down to the legs.
 V=[];F=[];rows=18;cols=13
 for j in range(rows):
  u=j/(rows-1);y=-.78+1.65*u;shape=sin(pi*u)**.52;w=.14+.85*shape*(.83+.24*u)
  for i in range(cols):
   t=i/(cols-1);x=.018+w*t;z=.38+.66*(sin(pi*u)**.44)*(1-t**1.65)+.06*shape*t
   V.append((s*x,y,z))
 for j in range(rows-1):
  for i in range(cols-1):
   a=j*cols+i;face=(a,a+1,a+cols+1,a+cols);F.append(face if s>0 else tuple(reversed(face)))
 mesh=bpy.data.meshes.new('Continuous shield carapace');mesh.from_pydata(V,[],F);mesh.update();o=bpy.data.objects.new('Continuous shield carapace',mesh);sc.collection.objects.link(o);keep(o,armor)
 thick=o.modifiers.new('Thick chitin edge','SOLIDIFY');thick.thickness=.065
 sub=o.modifiers.new('Round organic armor rim','SUBSURF');sub.levels=1;sub.render_levels=2
def scarab():
 # Broad curved defensive plates form one hard dome with a narrow seam.
 # No planar rectangle or plastic hinge: the two elytra curve down to edges.
 for s in [-1,1]:
  for y,w,reach in [(.36,.74,1.04),(-.14,.86,1.11),(-.58,.76,.94)]:leg(s,y,.23,w,reach,limb,True)
 egg(0,-.12,.40,.73,.77,.41,join);egg(0,.53,.38,.31,.32,.21,beetle)
 for s in [-1,1]:
  plate(s)
  # The outer front lip bows outward, follows the thick carapace, and closes
  # the abdominal shield anatomy rather than appearing as a separate sign.
  # Dark thick front seam, not a separate pale plate.
  egg(s*.18,.68,.45,.048,.045,.045,eye)

for slot,fn in [(0,lambda:worker(False)),(10,lambda:worker(True)),(4,spider),(5,mantis),(1,hercules),(8,scarab)]:
 if len(sys.argv)>sys.argv.index('--')+2 and slot!=int(sys.argv[sys.argv.index('--')+2]):continue
 cam.data.ortho_scale=4.05 if slot==1 else 3.45
 fn();bpy.context.view_layer.update();sc.render.filepath=str(out/f'bastion-{slot}.png');bpy.ops.render.render(write_still=True)
 for o in objects:bpy.data.objects.remove(o,do_unlink=True)
 objects.clear()
