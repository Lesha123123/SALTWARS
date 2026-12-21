# Blender 4.3: blender -b -t 4 -P hulls.py -- renders
import bpy, math, sys, os
from mathutils import Vector
from math import sin,cos,pi
from pathlib import Path
argv=sys.argv[sys.argv.index('--')+1:]; out=Path(argv[0]).resolve();out.mkdir(exist_ok=True)
bpy.ops.wm.read_factory_settings(use_empty=True)
sc=bpy.context.scene
sc.render.engine='CYCLES';sc.cycles.samples=10;sc.cycles.max_bounces=3;sc.cycles.use_denoising=False
sc.render.resolution_percentage=100;sc.render.resolution_x=sc.render.resolution_y=416
sc.render.film_transparent=True;sc.render.image_settings.color_mode='RGBA';sc.render.image_settings.file_format='PNG'
sc.world=bpy.data.worlds.new('Sky');sc.world.color=(.54,.63,.79)
sc.view_settings.view_transform='AgX';sc.view_settings.look='AgX - Medium High Contrast'
bpy.ops.object.camera_add(location=(0,-6,9));cam=bpy.context.object;sc.camera=cam;cam.data.type='ORTHO'
cam.rotation_euler=Vector((0,6,-9)).to_track_quat('-Z','Y').to_euler()
for xyz,power,size,col in [((-4,3,7),850,4,(1,.91,.78)),((4,1,4),490,3,(.65,.83,1)),((0,-5,2),210,4,(.7,.79,1))]:
 bpy.ops.object.light_add(type='AREA',location=xyz);o=bpy.context.object;o.rotation_euler=(-Vector(xyz)).to_track_quat('-Z','Y').to_euler();o.data.energy=power;o.data.size=size;o.data.color=col
pal={'forge':['df5416','ffab37','ffcf50','74341c'],'drift':['1563c9','50afff','45faff','193078'],'prism':['f2eadc','ac75ff','fc48fa','5e32ab'],'bastion':['74962b','c1de51','dfff59','324525']}
def mat(code,i):
 m=bpy.data.materials.new(str(i));m.use_nodes=True;p=m.node_tree.nodes['Principled BSDF']
 rgb=tuple((int(code[j:j+2],16)/255)**2.2 for j in (0,2,4))+(1,)
 p.inputs['Base Color'].default_value=rgb;p.inputs['Metallic'].default_value=.55 if i in (4,5,6) else .26;p.inputs['Roughness'].default_value=.24 if i in (2,7) else .36
 if i==2:p.inputs['Emission Color'].default_value=rgb;p.inputs['Emission Strength'].default_value=2.2
 return m
def loft(rings,m):
 n=len(rings[0]);k=len(V)
 for r in rings:V.extend(r)
 def face(indices):F.append(indices);M.append(m)
 face(list(reversed(range(k,k+n))))
 for j in range(len(rings)-1):
  a=k+j*n
  for i in range(n):
   b=(i+1)%n;face([a+i,a+b,a+n+b,a+n+i])
 a=k+(len(rings)-1)*n;face(list(range(a,a+n)))
def poly(points,z,h,m,t=.88):
 if sum(x*v-y*u for (x,y),(u,v) in zip(points,points[1:]+points[:1]))<0:points=points[::-1]
 x,y=[sum(q)/len(q) for q in zip(*points)]
 loft([[(x+(u-x)*s,y+(v-y)*s,z+h*k) for u,v in points] for s,k in [(1,0),(1,.68),(t,1)]],m)
def box(x,y,z,w,l,h,m=0,c=.23,a=0,t=.88):
 pts=[(-1+c,-1),(1-c,-1),(1,-1+c),(1,1-c),(1-c,1),(-1+c,1),(-1,1-c),(-1,-1+c)]
 poly([(x+(i*w*cos(a)-j*l*sin(a))*.5,y+(i*w*sin(a)+j*l*cos(a))*.5) for i,j in pts],z,h,m,t)
def disk(x,y,z,r,h,m=0,n=12,t=.88):
 poly([(x+cos(i*2*pi/n)*r,y+sin(i*2*pi/n)*r) for i in range(n)],z,h,m,t)
def oval(x,y,z,w,l,h,m=0,a=0):
 loft([[(x+q*(w*cos(u)*cos(a)-l*sin(u)*sin(a)),y+q*(w*cos(u)*sin(a)+l*sin(u)*cos(a)),z+h*b) for u in [i*pi/8 for i in range(16)]] for q,b in [(.5,-.88),(.94,-.4),(1,0),(.9,.48),(.62,.83),(.25,1)]],m)
def rod(p,q,r,m=5,end=None):
 p,q=Vector(p),Vector(q);d=(q-p).normalized();u=d.orthogonal().normalized();v=d.cross(u)
 loft([[tuple(pos+R*(u*cos(i*pi/4)+v*sin(i*pi/4))) for i in range(8)] for pos,R in [(p,r),(q,end or r)]],m)
def gun(x,y,z,l,r=.09):
 for a,b,w,m in [(0,.45,1.35,4),(.38,.93,.8,6),(.79,1,1.14,5),(.94,.99,1.18,2)]:rod((x,y+a*l,z),(x,y+b*l,z),r*w,m)
def vent(x,y,z,w,n):
 for i in range(n):box(x,y-i*.085,z,w,.049,.035,4,.1)
def eye(x,y,z,r):
 disk(x,y,z,r,.085,4);disk(x,y,z+.08,r*.78,.042,6);oval(x,y,z+.12,r*.61,r*.61,r*.38,2)
S=(-1,1)
def forge(k):
 width={0:.56,4:.39,1:.78,8:.84,11:.68}.get(k,.62)
 length={0:1.32,4:1.42,1:2.08,8:1.38,11:1.86}.get(k,1.65)
 for s in S:
  x=s*width;w=.28 if k==4 else .41
  box(x,0,0,w,length,.37,4,.28)
  for j in range(9):box(x,(j-4)*length/10,.33,w+.018,length*.076,.08,5,.12)
  box(x,0,.4,w*.9,length*.68,.13,0);box(x,length*.24,.53,w*.76,.084,.026,1)
  vent(x,-.22,.53,w*.52,3)
 box(0,0,.12,width*1.72,length*.91,.38,3)
 box(0,0,.42,width*1.54,length*.8,.18,0);vent(0,-length*.26,.6,width*.83,3)
 if k==0:
  box(0,-.08,.57,.74,.7,.27,1);box(0,.12,.84,.53,.18,.04,7)
  for s in S:
   rod((s*.48,.18,.55),(s*.36,.95,.43),.105,6)
   box(s*.32,.95,.3,.28,.52,.27,1,.28,-s*.28);box(s*.32,.96,.57,.2,.11,.025,4)
 elif k==4:
  oval(0,.04,.62,.31,.51,.19,7);box(0,.33,.76,.35,.08,.04,2)
  rod((-.22,-.31,.61),(-.39,-.68,1.08),.035);disk(-.39,-.68,1.06,.08,.08,2)
 elif k==8:
  for s in S:
   box(.58*s,.58,.35,1.23,.52,.86,0,.14,-s*.28);box(.58*s,.58,1.21,1,.22,.038,1,.16,-s*.28)
   for j in range(3):box(s*(.29+j*.24),.67-j*.07,1.25,.126,.22,.014,4,.1,-.38)
  eye(0,-.12,.6,.34)
 elif k==9:
  disk(0,0,.57,.49,.25,5,8);box(0,0,.82,.62,.16,.07,8);box(0,0,.82,.16,.62,.07,8)
  for s in S:
   rod((s*.55,0,.55),(s*.92,.39,.82),.12,1);rod((s*.92,.39,.82),(s*.73,.96,.64),.083,5)
   for a in S:rod((s*.73,.96,.64),(s*.73+a*.12,1.18,.64),.058,1)
 elif k==11:
  for s in S:
   box(s*.45,.09,.63,.74,1.17,.54,0);box(s*.45,.12,1.17,.56,.81,.04,4)
   for a in S:
    for j in range(3):disk(s*.45+a*.13,.37-j*.26,1.21,.097,.06,1,8)
 else:
  big=k==1;disk(0,0,.57,width*.86,.16,5)
  box(0,.03,.69,width*1.38,.93,.28,0,.51);box(0,-.12,.97,.45,.37,.09,1)
  for x in ([-.21,.21] if big else [0]):gun(x,.34,.85,1.15 if big else .88,.136 if big else .101)
def drift(k):
 nose={0:.56,4:1.55,5:1.04,1:.63,8:.79,9:1.34}[k]
 w={0:.45,4:.26,5:.36,1:.55,8:.32,9:.32}[k]
 poly([(-w,-.89),(-w,.18),(0,nose),(w,.18),(w,-.89)],.18,.34,0,.73)
 box(0,-.55,.47,w*1.35,.67,.13,3);vent(0,-.44,.61,w,3)
 for s in S:
  tip={0:.87,4:.83,5:1.15,1:1.24,8:1.29,9:1.42}[k]
  front={0:.43,4:-.65,5:.63,1:.42,8:.07,9:-.6}[k]
  poly([(s*.14,.55),(s*tip,front),(s*tip,front-.32),(s*.19,-.81)],.18,.13,0)
  poly([(s*tip,front),(s*(tip-.27),front+( .55-front)*.27/tip),(s*(tip-.26),front-.34),(s*tip,front-.32)],.31,.04,1)
  tx=s*(w+.15);box(tx,-.32,.19,.3,1.34,.32,3,.44)
  box(tx,-.38,.42,.29,1,.19,1,.43);box(tx,-.87,.55,.25,.12,.08,2)
  if k==0:
   rod((tx,0,.39),(s*.73,.89,.34),.091,6);box(s*.51,.92,.28,.61,.29,.26,1,.28,s*.45)
   box(s*.32,.99,.52,.21,.08,.04,2)
  elif k==1:
   box(s*.87,-.06,.28,.55,1.38,.49,0);gun(s*.87,.43,.48,1.01,.147);vent(s*.87,.25,.77,.34,5)
  elif k==5:
   gun(s*.84,.23,.37,.83);box(s*.84,.14,.28,.31,.57,.23,1)
  elif k==8:
   disk(.91*s,-.06,.28,.36,.15,3);eye(.91*s,-.06,.43,.29)
  elif k==9:
   poly([(s*.29,.11),(s*.84,1.09),(s*.78,-.31)],.32,.16,1)
   gun(.69*s,.36,.48,.96,.066)
  elif k==4:box(s*.54,-.54,.53,.12,.98,.17,0,.48,-s*.38)
 oval(0,.1,.54,w*.72,nose*.5,.21,7);box(0,.14,.744,.065,nose*.48,.023,2)
 if k==8:
  rod((0,-.39,.51),(0,-.42,1.01),.065,6);disk(0,-.42,1,.36,.09,1);disk(0,-.42,1.09,.24,.048,2)
def gem(x,y,z,r):
 disk(x,y,z,r*1.18,.12,3,8);disk(x,y,z+.12,r*1.03,.057,2,8)
 loft([[(x+q*r*cos(i*pi/3),y+q*r*sin(i*pi/3),z+h*r+.17)for i in range(6)]for h,q in [(0,.8),(.44,.94),(1.2,.37)]],1)
 disk(x,y,z+.17+r*1.2,r*.31,.041,2,6)
def arc(x,y,r,w,a,b,z,m):
 for j in range(12):
  u=a+(b-a)*j/12;v=a+(b-a)*(j+1.02)/12
  poly([(x+q*cos(t),y+q*sin(t)) for q,t in [(r,u),(r,v),(r-w,v),(r-w,u)]],z,.132,m,.94)
def prism(k):
 disk(0,-.07,.15,.57,.21,4,8)
 gem(0,-.07,.36,{0:.31,4:.24,5:.37,1:.46,8:.35,9:.31}[k])
 for s in S:
  def fin(pts,z=.27,m=0,h=.32):poly([(s*x,y) for x,y in pts],z,h,m,.78)
  if k==0:
   fin([(.22,-.61),(.89,-.27),(.8,.71),(.28,1.04),(.58,.42),(.49,-.13)])
   fin([(.72,.62),(.33,.93),(.56,.45)],.59,1,.08)
   box(s*.25,-.68,.22,.35,.38,.28,1,.55)
  elif k==4:
   fin([(.06,1.36),(.97,-.64),(.68,-.81),(.35,.07)],.23)
   fin([(.16,.88),(.85,-.54),(.71,-.63)],.55,1,.055)
   rod((0,-.4,.28),(s*.28,-1.03,.34),.091,3,.043)
  elif k==5:
   fin([(.45,.92),(.96,.54),(.91,-.76),(.51,-.47)])
   fin([(.51,.68),(.84,.44),(.78,-.33)],.6,1,.061)
   gun(.235*s,.33,.32,1.05,.094)
  elif k==1:
   fin([(.49,.65),(1.12,.33),(1.21,-.51),(.46,-.94)],.27,0,.47)
   vent(.83*s,.13,.74,.36,5)
   box(.29*s,1.02,.29,.31,1.22,.31,3,.36);box(.29*s,1.1,.6,.096,.88,.04,2)
  elif k==8:
   for j in range(3):
    fin([(.39,.19-j*.49),(.69+j*.31,.99-j*.33),(.84+j*.29,.36-j*.37),(.55,-.03-j*.46)],.22+j*.065,0 if j!=1 else 1)
   rod((s*.19,.28,.32),(s*.11,1.07,.4),.088,3);disk(s*.11,1.07,.41,.091,.115,2)
  else:
   box(.73*s,-.2,.29,.37,.8,.36,0,.73,-s*.32)
 if k==9:
  arc(0,0,1.16,.19,0,2*pi,.2,0);arc(0,0,.95,.056,0,2*pi,.36,2)
  for j in range(3):gem(1.05*sin(j*2*pi/3),1.05*cos(j*2*pi/3),.32,.18)
def bastion(k):
 if k==9:return
 n=4 if k==4 else 3
 for s in S:
  for i in range(n):
   u=i*2/(n-1)-1
   x=.91 if k==4 else .8
   knee=(s*(x-.09*abs(u)),u*.68,.48)
   toe=(s*(x+.26-.19*abs(u)),u*1.06,.07)
   rod((s*.19,u*.31,.33),knee,.111,4);rod(knee,toe,.113,5,.048);oval(*knee,.135,.146,.119,1)
   rod(knee,tuple((a+b)*.5 for a,b in zip(knee,toe)),.124,0,.079)
 if k==0:
  oval(0,-.69,.41,.42,.55,.39,0);oval(0,0,.4,.32,.34,.28,5)
  oval(0,.52,.45,.48,.39,.33,0)
  for s in S:
   rod((s*.19,.68,.44),(s*.43,1.08,.38),.107,6)
   rod((s*.43,1.08,.38),(s*.19,1.34,.38),.09,1,.028)
   rod((s*.31,.46,.53),(s*.78,.99,.67),.038,4)
  vent(0,-.58,.8,.41,3)
 elif k==4:
  oval(0,-.35,.49,.61,.69,.43,3)
  for s in S:oval(s*.22,-.38,.67,.24,.56,.26,0,s*.14)
  oval(0,.36,.48,.42,.38,.32,4);eye(0,.42,.74,.195)
 elif k==5:
  oval(0,-.56,.42,.38,.77,.32,0);oval(0,.19,.52,.36,.56,.36,3)
  for s in S:
   rod((s*.23,.11,.39),(s*.94,.34,.65),.14,1);rod((s*.94,.34,.65),(s*.69,1.36,.74),.154,0,.08)
   rod((s*.69,1.36,.74),(s*.44,.65,.76),.112,6,.034)
   gun(s*.3,.4,.58,.87,.073)
  oval(0,.51,.75,.41,.29,.23,0)
 elif k==1:
  oval(0,-.24,.39,.81,1.01,.44,4)
  for s in S:
   oval(.346*s,-.41,.56,.36,.8,.43,0,.095*s)
   box(.343*s,-.53,.975,.14,.53,.034,1,.41,.095*s)
   rod((s*.31,.48,.52),(s*.52,1.22,.58),.137,1,.037)
  oval(0,.44,.49,.62,.44,.37,3)
  rod((0,.41,.75),(0,1.37,1),.213,6,.095);rod((0,1.37,1),(0,1.63,1.29),.105,1,.017)
 else:
  oval(0,-.32,.39,.73,.77,.37,3)
  for s in S:
   oval(.31*s,-.43,.57,.316,.58,.246,0)
   poly([(s*.03,.08),(s*.93,-.33),(s*1.09,.5),(s*.05,1.1)],.46,.46,0,.84)
   box(.54*s,.67,.919,1.02,.15,.043,1,.24,-s*.48)
  eye(0,.23,.69,.21)
 for s in S:oval(s*.19,.62 if k!=8 else .87,.76 if k!=5 else .947,.082,.11,.065,2)
for faction,colors in pal.items():
 if len(argv)>1 and faction not in argv[1:]:continue
 mats=[mat(code,i) for i,code in enumerate(colors+['151d2c','435367','a3b4be','092139','fffbe8'])]
 for k in [0,4,5,1,8,9,10]+([11] if faction=='forge' else []):
  if faction=='bastion' and k==9:continue
  V=[];F=[];M=[]
  globals()[faction](0 if k==10 else k)
  if k==10:
   for s in S:oval(.31*s,.91,.61,.09,.13,.09,2)
  me=bpy.data.meshes.new('hull');me.from_pydata(V,[],F);me.update()
  obj=bpy.data.objects.new('hull',me);sc.collection.objects.link(obj)
  for m in mats:me.materials.append(m)
  for p,idx in zip(me.polygons,M):p.material_index=idx
  mod=obj.modifiers.new('Edges','BEVEL');mod.width=.015;mod.segments=2;mod.harden_normals=True
  bpy.context.view_layer.update()
  inv=cam.matrix_world.inverted()
  xx,yy=zip(*[(inv@Vector(v))[:2] for v in V])
  cam.data.ortho_scale=max(max(xx)-min(xx),max(yy)-min(yy))*1.12
  cam.data.shift_y=(min(yy)+max(yy))*.5/cam.data.ortho_scale
  cam.data.shift_x=(min(xx)+max(xx))*.5/cam.data.ortho_scale
  sc.render.filepath=str(out/f'{faction}-{k}.png');bpy.ops.render.render(write_still=True)
  bpy.data.objects.remove(obj,do_unlink=True);bpy.data.meshes.remove(me)
