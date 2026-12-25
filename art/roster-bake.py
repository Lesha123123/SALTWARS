# Blender 4.3: blender -b -t 4 -P hulls.py -- renders
import bpy, math, sys, os
from mathutils import Vector
from math import sin,cos,pi
from pathlib import Path
argv=sys.argv[sys.argv.index('--')+1:]; out=Path(argv[0]).resolve();out.mkdir(exist_ok=True)
wanted=argv[1:]; only_slot=None
if '--slot' in wanted:
 i=wanted.index('--slot'); only_slot=int(wanted[i+1]);del wanted[i:i+2]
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
def forge_archive(k):
 # Four approved cinematic portraits: shared material vocabulary, distinct hulls.
 # Extra pigments belong only to these baked cells; the existing indexed game
 # palettes, ownership rings, anchor and simulation are left alone.
 if len(mats)==9:
  for code,metal,rough in [('a84c22',.48,.46),('63351e',.42,.51),('d89456',.46,.39),
                           ('242832',.25,.68),('4c4a49',.51,.52),('101a24',.41,.22),
                           ('ffc13a',.26,.41),('a82d13',.32,.37),('b4c6cc',.56,.31)]:
   pigment=mat(code,len(mats));sh=pigment.node_tree.nodes['Principled BSDF']
   sh.inputs['Metallic'].default_value=metal;sh.inputs['Roughness'].default_value=rough
   mats.append(pigment)
 copper,oxide,edge,coal,iron,glass,ochre,ember,steel=range(9,18)
 # Track ends taper at the floor; slats cross the top and wrap the two ends.
 def track(x,w,l,z=.31):
  box(x,0,.025,w*.90,l*.9,.12,coal,.37)
  box(x,0,.11,w,l,z-.13,coal,.38)
  for i in range(11):
   y=(i-5)*l/11.9
   box(x,y,z-.012,w*1.035,l*.061,.065,iron,.2)
  for a in S:
   for j in range(2):
    box(x,a*(l*.48-j*.035),.13+j*.075,w*.91,.06,.04,iron,.21)
 def grille(x,y,z,w,l,n):
  box(x,y,z,w,l,.02,coal,.16)
  for i in range(n):
   box(x,y+(i-(n-1)/2)*l/n,z+.022,w*.85,l/(n*3.1),.012,iron,.14)
 def wedge(w0,w1,y0,y1,b,back,front,m):
  # Chamfered front and gently sloping deck using one continuous side wall.
  pts=[(-w0*.79,y0),(-w0,y0+.11),(-w1,y1-.14),(-w1*.72,y1),(w1*.72,y1),(w1,y1-.14),(w0,y0+.11),(w0*.79,y0)]
  pts.reverse()
  loft([[(x,y,b) for x,y in pts],[(x*.98,y,back+(front-back)*(y-y0)/(y1-y0)) for x,y in pts]],m)
 def lens(x,y,z,rx,ry,m):oval(x,y,z,rx,ry,.025,m)
 def rear_bolts(w,y,z):
  for s in S:disk(s*w,y,z,.035,.02,steel,8)
 if k==1:
  for s in S:track(.90*s,.54,2.48,.37)
  wedge(.73,.79,-1.05,1.10,.10,.46,.30,oxide)
  wedge(.82,.90,-1.07,1.14,.29,.62,.40,copper)
  for s in S:
   box(.86*s,-.09,.41,.39,1.22,.13,copper,.21)
   box(.87*s,-.48,.54,.39,.115,.025,oxide,.14)
   box(.87*s,.4,.54,.36,.065,.028,edge,.24)
   grille(.81*s,-.20,.55,.24,.31,4)
  disk(0,-.17,.54,.72,.10,iron,14);disk(0,-.17,.64,.65,.16,oxide,10)
  # Offset, faceted upper shell; twin blunt front silhouettes, near-black tips.
  poly([(-.68,-.46),(-.39,-.76),(.40,-.76),(.69,-.43),(.64,.23),(.36,.44),(-.37,.44),(-.64,.24)],.73,.26,copper,.79)
  box(0,-.36,1.0,.62,.48,.06,oxide,.58);box(0,-.40,1.064,.43,.22,.036,edge,.54)
  for s in S:
   x=.335*s
   box(x,.34,.75,.49,.59,.22,iron,.31)
   rod((x,.39,.81),(x,1.33,.79),.155,coal,.131)
   for yy,rr in [(.49,.173),(.91,.149),(1.27,.151)]:
    rod((x,yy,.8),(x,yy+.065,.8),rr,iron)
   rod((x,1.31,.80),(x,1.40,.80),.141,edge,.143)
   rod((x,1.401,.80),(x,1.406,.80),.112,coal,.111)
  grille(0,-.90,.615,.69,.19,3);rear_bolts(.72,.74,.46)
 elif k==4:
  for s in S:track(s*.58,.32,2.55,.25)
  wedge(.57,.53,-1.16,1.23,.11,.39,.30,oxide)
  wedge(.59,.55,-1.16,1.22,.28,.46,.35,copper)
  for s in S:
   box(.52*s,-.08,.40,.15,1.50,.055,oxide,.16)
   grille(s*.50,.31,.456,.16,.48,4)
   box(.49*s,-.78,.44,.28,.34,.06,oxide)
  oval(0,-.11,.48,.36,.87,.23,coal);oval(0,-.16,.54,.30,.71,.22,glass)
  # Cockpit has a rear hood and a transverse dashboard to give the nose direction.
  box(0,-.79,.55,.36,.13,.06,edge,.32)
  box(0,.61,.55,.39,.105,.05,iron,.30)
  grille(.03,.89,.375,.46,.22,2)
  disk(-.50,.83,.395,.115,.047,iron,12);lens(-.50,.83,.45,.090,.081,ochre)
  rod((.46,-.82,.51),(.62,-1.44,.81),.029,iron,.020)
  oval(.62,-1.44,.812,.047,.047,.04,edge)
 elif k==8:
  for s in S:track(s*.70,.39,1.98,.32)
  wedge(.75,.73,-1.02,.92,.16,.41,.43,oxide)
  wedge(.78,.76,-1.0,.90,.38,.54,.57,copper)
  grille(0,-.77,.55,.7,.21,3)
  for s in S:grille(s*.60,-.34,.565,.24,.48,4)
  disk(0,-.14,.53,.30,.07,iron,16);oval(0,-.14,.59,.25,.25,.14,edge)
  for s in S:
   # Two distinct panel faces and supports, not one stripe across the nose.
   rod((s*.48,-.64,.58),(s*.52,.60,.92),.093,iron)
   rod((s*.52,.15,.78),(s*.52,.56,.90),.064,steel)
   local=len(V)
   pts=[(-.54,-.20),(.44,-.20),(.56,-.11),(.56,.12),(.39,.21),(-.45,.21),(-.54,.08)]
   poly(pts,0,.11,iron,.96)
   # x/y below are the visual face of the upturned shield before folding into pose.
   poly([(a*.87,b*.72) for a,b in pts],.105,.04,copper,.95)
   box(0,.12,.15,.83,.11,.022,ochre,.14)
   for j in [-1,0,1]:box(j*.23,.12,.173,.088,.108,.015,coal,.10,-.31)
   # Artwork's panels have an angled orange face under the rim, visible from rear.
   for i in range(local,len(V)):
    x,y,z=V[i];u=x*1.02+.56;V[i]=(s*(u+.10*y),.65-(u-.56)*.32+y*.65-z*.78,.87+y*1.55+z*.58)
 elif k==11:
  for s in S:track(s*.80,.39,2.52,.32)
  wedge(.76,.67,-1.16,1.24,.15,.43,.39,oxide)
  wedge(.79,.70,-1.12,1.27,.36,.54,.45,copper)
  grille(0,.91,.482,.68,.38,4)
  for s in S:
   x=s*.42
   box(x,-.18,.54,.49,.95,.15,coal,.34)
   rod((x-.27,-.32,.72),(x+.27,-.32,.72),.13,iron)
   local=len(V)
   box(x,-.17,.73,.77,1.40,.25,oxide,.28)
   box(x,-.17,.94,.75,1.39,.105,copper,.27)
   # A single inset dark panel. Each graphic recess has a thick dark bezel and
   # a small convex rust-red highlight; six per side as in the master.
   box(x,-.17,1.045,.64,1.20,.025,coal,.29)
   for u in [-.15,.15]:
    for j in [-.40,0,.40]:
     disk(x+u,-.17+j,1.069,.145,.022,iron,12)
     disk(x+u,-.17+j,1.091,.122,.012,coal,12)
     oval(x+u,-.17+j-.012,1.105,.077,.089,.056,ember)
   for i in range(local,len(V)):
    xx,yy,zz=V[i];V[i]=(x+(xx-x)*.93,yy*.91-.11,zz-(yy+.17)*.25)

def forge(k):
 if k in (1,4,8,11):
  forge_archive(k);return
 width=.56 if k==0 else .62
 length=1.32 if k==0 else 1.65
 for s in S:
  x=s*width;w=.41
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
 elif k==9:
  disk(0,0,.57,.49,.25,5,8);box(0,0,.82,.62,.16,.07,8);box(0,0,.82,.16,.62,.07,8)
  for s in S:
   rod((s*.55,0,.55),(s*.92,.39,.82),.12,1);rod((s*.92,.39,.82),(s*.73,.96,.64),.083,5)
   for a in S:rod((s*.73,.96,.64),(s*.73+a*.12,1.18,.64),.058,1)
 else:
  disk(0,0,.57,width*.86,.16,5)
  box(0,.03,.69,width*1.38,.93,.28,0,.51);box(0,-.12,.97,.45,.37,.09,1)
  gun(0,.34,.85,.88,.101)
def round_art_form(p,q,r,m,end=None):
 # A solid round mesh for the game's purely visual baked silhouette.
 p,q=Vector(p),Vector(q);d=(q-p).normalized();u=d.orthogonal().normalized();v=d.cross(u)
 loft([[tuple(pos+R*(u*cos(i*pi/8)+v*sin(i*pi/8))) for i in range(16)] for pos,R in [(p,r),(q,end or r)]],m)
def drift_front_badge(x):
 # Pitched graphic face: at the roster's oblique camera a flat end is
 # hidden behind the cylinder. Paint the dark inset as a series of
 # concentric facets; this mesh and its lighting are baked into the icon.
 co,si=cos(1.11),sin(1.11)
 def ring(rad,y,tilt,dz=0):
  return [(x+rad*cos(a),y-rad*sin(a)*si*tilt,.35+dz+rad*sin(a)*(1+(co-1)*tilt)) for a in [2*pi*j/24 for j in range(24)]]
 section=[(ring(.315,.18,0),4),(ring(.338,.82,.22),4),
          (ring(.354,1.08,.84),4),(ring(.361,1.09,.84),5),
          (ring(.360,1.23,1),5),(ring(.351,1.27,1),6),
          (ring(.313,1.265,1),5),(ring(.30,1.255,1),4),
          (ring(.219,1.23,1,-.050),9)]
 start=len(V)
 for r,_ in section:V.extend(r)
 for j,(_,material) in enumerate(section[1:],1):
  a=start+24*(j-1)
  for k in range(24):
   k2=(k+1)%24
   F.append([a+k,a+24+k,a+24+k2,a+k2]);M.append(material)
 a=start+24*(len(section)-1)
 F.append(list(reversed(range(a,a+24))));M.append(9)
def drift_buran():
 # Fictional visual silhouette only: low, broad blue armor, rounded
 # dark canopy, two oversized stylized forward emission housings.
 # This art has no functional weapon, physics or collision geometry.
 box(0,-.18,.08,2.22,1.62,.28,3,.32,.0,.88)
 box(0,-.13,.31,1.24,1.54,.27,0,.26)
 box(0,.27,.54,.88,.72,.065,1,.28,0,.93)
 for s in S:
  x=s*.77
  box(x,-.25,.18,.84,1.25,.56,0,.28)
  box(x,-.48,.61,.68,.67,.085,3,.18)
  vent(x,-.22,.73,.55,4)
  box(x+s*.29,-.13,.61,.038,.74,.035,3,.08)
  box(x,-.79,.65,.38,.20,.11,6,.22)
  drift_front_badge(x)
  round_art_form((x,.16,.35),(x,.36,.35),.381,5)
  box(x,-.85,.29,.45,.11,.08,2,.18)
  box(s*.43,.01,.58,.067,.65,.022,6,.15)
 oval(0,-.24,.60,.43,.43,.25,7)
 box(0,-.24,.84,.065,.30,.028,6,.15)
 for i in range(3):box(0,.43+i*.09,.62,.56,.042,.022,2,.1)
def drift_strizh():
 # Distinct swept narrow scout silhouette from the approved artwork.
 # An unbroken glass drop and two clean side fairings at native zoom.
 poly([(-.42,-.98),(.42,-.98),(.45,-.60),(.28,.29),(0,1.58),(-.28,.29),(-.45,-.60)],.14,.28,3,.91)
 poly([(-.34,-.94),(.34,-.94),(.35,-.52),(.27,.29),(0,1.54),(-.27,.29),(-.35,-.52)],.37,.16,0,.92)
 for s in S:
  def fair(points,z,h,m,t=.88):poly([(s*x,y) for x,y in points],z,h,m,t)
  fair([(.28,-1.04),(.58,-1.10),(.72,-.84),(.68,-.46),(.57,.30),(.28,.52),(.20,-.35)],.12,.27,3)
  fair([(.28,-.92),(.54,-1.03),(.65,-.78),(.60,-.41),(.49,.27),(.29,.50),(.26,-.32)],.39,.18,6,.86)
  fair([(.49,.22),(.64,.39),(.83,.22),(.60,-.11),(.49,-.13)],.33,.095,0)
  fair([(.27,-.88),(.53,-.90),(.59,-.76),(.53,-.57),(.31,-.54)],.57,.055,0,.94)
  box(s*.4,.26,.56,.11,.24,.055,2,.28,-s*.20)
  box(s*.44,-1.04,.23,.22,.11,.075,2,.3)
  box(s*.36,-.37,.56,.036,.34,.018,5,.12)
 oval(0,.15,.53,.27,.68,.19,7)
 box(0,.16,.71,.038,.66,.024,2,.38)
 vent(0,-.62,.55,.44,3)

def drift_sokol():
 # Compact sports-car-like visual proportions, not a wide wing.
 # Low silver side surfaces and dark visible wheel scallops.
 poly([(-.65,-1.06),(.65,-1.06),(.79,-.67),(.74,.13),(.43,.58),(0,1.52),(-.43,.58),(-.74,.13),(-.79,-.67)],.10,.28,3,.90)
 poly([(-.55,-.96),(.55,-.96),(.70,-.66),(.61,.11),(.35,.52),(0,1.50),(-.35,.52),(-.61,.11),(-.70,-.66)],.32,.22,0,.92)
 for s in S:
  def panel(points,z,h,m,t=.88):poly([(s*x,y) for x,y in points],z,h,m,t)
  # Exposed dark wheel scallops set against silver paint.
  for y in (-.73,-.29,.15):
   round_art_form((s*.64,y,.20),(s*.83,y,.20),.19,4)
   round_art_form((s*.83,y,.20),(s*.855,y,.20),.105,5)
  panel([(.31,-1.01),(.65,-1.08),(.74,-.72),(.72,-.12),(.59,.39),(.31,.53),(.20,-.34)],.29,.21,0,.94)
  panel([(.35,-.84),(.62,-.82),(.69,-.59),(.63,-.39),(.32,-.32)],.50,.055,6,.93)
  panel([(.38,-.16),(.67,-.16),(.63,.15),(.55,.365),(.33,.31)],.49,.045,0,.93)
  # Two pale raised body sweeps flank the thin dark nose.
  panel([(.25,.79),(.34,1.26),(.46,1.38),(.59,1.29),(.65,.39),(.58,.13),(.35,.26)],.48,.21,6,.83)
  panel([(.31,.82),(.43,1.23),(.53,1.23),(.54,.44),(.44,.30),(.36,.38)],.69,.035,5,.96)
  box(s*.48,.18,.51,.27,.25,.16,0,.40)
  box(s*.50,.18,.67,.15,.13,.025,5,.22)
  box(s*.58,-.99,.48,.21,.17,.1,3,.32)
  box(s*.58,-1.065,.52,.13,.06,.045,2,.26)
  box(s*.53,-.62,.554,.044,.33,.025,5,.12)
 oval(0,.04,.57,.29,.56,.25,7)
 box(0,.08,.815,.035,.43,.018,2,.40)
 vent(0,-.58,.565,.42,3)

def drift(k):
 if k==1:
  drift_buran();return
 if k==4:
  drift_strizh();return
 if k==9:
  drift_sokol();return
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
 # The approved Iris designs are cut stones, not white steel or pink glass
 # tubes. Baked facets carry the silhouette; ownership ink and hovering are
 # applied independently by the world renderer.
 if len(mats)==9:
  for rgb,metal,rough,emit in [
   ('190d29',.21,.38,0),('431d60',.31,.27,0),('791ba3',.28,.25,.03),
   ('a477b4',.36,.29,0),('e4d7dc',.32,.27,0),('bb47ea',.25,.18,.20),
   ('675066',.40,.28,0),('c3b9c1',.38,.29,0),('886994',.29,.29,0)]:
   mm=mat(rgb,len(mats)); bs=mm.node_tree.nodes.get('Principled BSDF')
   bs.inputs['Metallic'].default_value=metal;bs.inputs['Roughness'].default_value=rough
   bs.inputs['Emission Color'].default_value=bs.inputs['Base Color'].default_value
   bs.inputs['Emission Strength'].default_value=emit;mats.append(mm)
 night,dusk,amethyst,lilac,pearl,fire,smoke,shell,mauve=range(9,18)
 # Long convex stones, intentionally different from blunt extruded plates.
 # A sloping spine breaks up each broad face at RTS zoom.
 def cut(points,z,ridge,colors,wall=smoke):
  pts=list(points)
  if sum(x*v-y*u for (x,y),(u,v) in zip(pts,pts[1:]+pts[:1]))<0:pts.reverse()
  n=len(pts);idx=len(V);x,y,zr=ridge
  V.extend([(u,v,z) for u,v in pts]);V.extend([(u*.96+x*.04,v*.96+y*.04,z+(zr-z)*.34) for u,v in pts]);V.append((x,y,zr))
  F.append(list(reversed(range(idx,idx+n))));M.append(wall)
  for j in range(n):
   jj=(j+1)%n;F.append([idx+j,idx+jj,idx+n+jj,idx+n+j]);M.append(wall)
   F.append([idx+n+j,idx+n+jj,idx+2*n]);M.append(colors[j%len(colors)])
 def stone(x,y,z,rx,ry,h,colors,rot=0,n=8):
  base=len(V)
  for a,t,tw in [(.53,0,0),(.97,.23,0),(1,.49,0),(.74,.78,.28),(.36,1,.28)]:
   for j in range(n):
    v=(j+tw)*2*pi/n+rot
    V.append((x+rx*a*cos(v),y+ry*a*sin(v),z+h*t))
  F.append(list(reversed(range(base,base+n))));M.append(colors[0])
  for b in range(4):
   for j in range(n):
    u=base+b*n+j;v=base+b*n+(j+1)%n
    F.append([u,v,v+n,u+n]);M.append(colors[[0,1,1,2][b]] if b<3 else colors[2+j%2])
  F.append(list(range(base+4*n,base+5*n)));M.append(colors[3])
 def mirrored(s,points,z,rx,ry,rz,colors,wall=smoke):
  cut([(s*x,y) for x,y in points],z,(s*rx,ry,rz),colors,wall)
 dark=(night,dusk,amethyst,dusk)
 bright=(night,dusk,amethyst,fire)
 pale=(shell,pearl,lilac,mauve)
 if k==1: # Obelisk: twin long hollow-faced amethyst scabbards, tall split sail.
  stone(0,-.26,.19,.80,.74,.34,dark)
  for s in S:
   mirrored(s,[(.10,-1.02),(.36,-.79),(.59,-.34),(.47,.39),(.19,.62),(.075,-.18)],.31,.27,-.55,1.34,
            [dusk,amethyst,night,dusk,amethyst],night)
   mirrored(s,[(.46,-.65),(.95,-.83),(1.17,-.37),(1.07,.33),(.78,1.48),(.60,1.49),(.41,.21)],.24,.86,-.12,.84,
            [shell,lilac,mauve,pearl,mauve,shell],smoke)
   mirrored(s,[(.52,-.30),(.80,-.48),(.90,.02),(.75,1.49),(.64,1.50),(.51,.32)],.44,.72,-.05,.82,
            [amethyst,dusk,amethyst,lilac,amethyst],dusk)
   mirrored(s,[(.63,1.35),(.78,1.34),(.75,1.49),(.64,1.50)],.48,.71,1.40,.55,[night,dusk,night],dusk)
  stone(0,-.49,.74,.15,.28,.59,(dusk,amethyst,fire,lilac),pi/2,4)
 elif k==5: # Spectre: shoulder shells and paired, stepped, dark shard clusters.
  stone(0,-.21,.17,.80,.88,.40,dark)
  stone(0,-.24,.50,.40,.48,.41,bright)
  for s in S:
   mirrored(s,[(.32,-.78),(.80,-.93),(1.11,-.44),(1.14,.28),(.68,.77),(.48,.43)],.22,.81,-.15,.85,
            [shell,pearl,mauve,lilac,shell],smoke)
   mirrored(s,[(.58,-.59),(.83,-.63),(.98,-.10),(.72,.49),(.67,.18)],.51,.80,-.13,.862,[amethyst,dusk,lilac],dusk)
   for xx,yy,w,span in [(.24,.23,.26,1.18),(.48,.12,.19,.98)]:
    mirrored(s,[(xx-w*.46,yy-.16),(xx+w*.25,yy-.23),(xx+w,yy),(xx+w*.42,yy+span*.85),(xx+w*.18,yy+span),(xx-w*.41,yy+.27)],.28,xx+w*.24,yy+.14,.56,
             [dusk,night,amethyst,dusk,lilac],night)
   mirrored(s,[(.15,.31),(.49,.27),(.43,.50),(.22,.61)],.45,.31,.38,.60,[mauve,dusk,amethyst],night)
 elif k==8: # Pulse: six rising fan petals, low dome, one luminous front orb.
  stone(0,-.12,.18,.72,.83,.50,dark)
  stone(0,-.30,.53,.46,.49,.30,bright,pi/8)
  for s in S:
   for j,(xx,yy,col) in enumerate([(.75,1.08,lilac),(1.17,.77,amethyst),(1.52,.23,pearl)]):
    # Petals taper away from the core, leaving transparent notches between six tips.
    rootx=.29+.13*j;rooty=.08-.23*j
    mirrored(s,[(rootx,rooty-.12),(rootx+.24,rooty-.22),(xx+.12,yy-.17),(xx,yy+.24),(xx-.22,yy+.04),(rootx-.09,rooty+.12)],.28,xx*.70,yy*.70,.87-j*.10,
             [col,mauve,col,lilac if j!=1 else amethyst],smoke)
  stone(0,.63,.24,.31,.33,.41,(night,amethyst,fire,lilac))
  arc(0,.63,.33,.041,0,2*pi,.51,lilac)
 elif k in (0,10): # Collector: open crescent around a low faceted sphere + paired beads.
  stone(0,-.12,.27,.68,.67,.47,dark)
  stone(0,-.13,.69,.36,.33,.18,bright)
  for s in S:
   mirrored(s,[(.31,.64),(.59,.68),(.96,.21),(1.04,-.20),(.85,-.59),(.56,-.92),(.21,-1.06),(.50,-.63),(.64,-.24),(.64,.13)],.28,.78,-.20,.69,
            [shell,lilac,pearl,mauve,shell,pearl,lilac],smoke)
   stone(s*.25,.62,.20,.205,.23,.34,(dusk,amethyst,fire,pearl) if k==10 else (dusk,amethyst,lilac,fire),pi/8)
 elif k==4: # Ray: a long taper, narrow bridge, rear core joined to both outer rails.
  stone(0,-.23,.20,.39,.66,.28,dark)
  for s in S:
   mirrored(s,[(.02,1.34),(.21,.76),(.92,-.61),(.86,-.92),(.62,-.85),(.36,-.14)],.27,.64,-.25,.67,
            [pearl,lilac,shell,mauve,pearl,amethyst],smoke)
   mirrored(s,[(.19,-.24),(.70,-.47),(.67,-.59),(.18,-.46)],.31,.42,-.42,.50,[dusk,mauve,amethyst],night)
   mirrored(s,[(.13,-.54),(.29,-.58),(.37,-1.28),(.23,-.94)],.27,.23,-.76,.42,[dusk,amethyst,lilac],night)
  stone(0,-.28,.43,.27,.30,.23,(dusk,amethyst,fire,lilac),pi/6,6)
 elif k==9: # Eye: three separate pearl arcs, three satellite stones, inner spiral.
  for j in range(3):
   a=pi*.50+j*2*pi/3
   for i in range(3):
    u=a+.22+i*.55
    # chamfered sections taper into the gaps; not a single white tyre
    pts=[(rr*cos(u+dt),rr*sin(u+dt)) for rr,dt in [(1.13,0),(1.15,.39),(1.09,.53),(.85,.51),(.83,.23),(.88,.02)]]
    cut(pts,.27,(.99*cos(u+.25),.99*sin(u+.25),.45),[shell,pearl,lilac,mauve],smoke)
   stone(1.02*cos(a),1.02*sin(a),.24,.16,.17,.30,bright,pi/4)
   pts=[(rr*cos(a+tt),rr*sin(a+tt)) for rr,tt in [(.47,.08),(.66,.68),(.60,1.35),(.42,1.85),(.49,1.05),(.39,.56)]]
   cut(pts,.32,(.50*cos(a+.83),.50*sin(a+.83),.49),[amethyst,lilac,dusk],night)
  stone(0,0,.26,.32,.34,.50,bright,pi/6,6)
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
 if wanted and faction not in wanted:continue
 mats=[mat(code,i) for i,code in enumerate(colors+['151d2c','435367','a3b4be','092139','fffbe8'])]
 for k in [0,4,5,1,8,9,10]+([11] if faction=='forge' else []):
  if faction=='bastion' and k==9:continue
  if only_slot is not None and k!=only_slot:continue
  cell_mats=mats
  if faction=='drift' and k==1:
   cell_mats=[mat(code,i) for i,code in enumerate(['18365b','436d95','59b7d4','102238','131b29','3f4e62','8da8be','071426','fffbe8'])]
   # Matte inner graphic stays visibly darker than the glossy cabin.
   inner=mat('070b11',9);shader=inner.node_tree.nodes['Principled BSDF'];shader.inputs['Roughness'].default_value=.94;shader.inputs['Metallic'].default_value=0;shader.inputs['Specular IOR Level'].default_value=.05
   cell_mats.append(inner)
  elif faction=='drift' and k in (4,9):
   cell_mats=[mat(code,i) for i,code in enumerate(['244d82','4c82b1','67d5f3','101b2c','161b25','516877','a9b5c2','06172b','fffbe8'])]
  V=[];F=[];M=[]
  globals()[faction](0 if k==10 and faction!='prism' else k)
  if k==10 and faction!='prism':
   for s in S:oval(.31*s,.91,.61,.09,.13,.09,2)
  me=bpy.data.meshes.new('hull');me.from_pydata(V,[],F);me.update()
  obj=bpy.data.objects.new('hull',me);sc.collection.objects.link(obj)
  for m in cell_mats:me.materials.append(m)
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
