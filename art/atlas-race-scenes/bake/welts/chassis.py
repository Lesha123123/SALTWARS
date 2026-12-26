import bpy, math, random, os, sys
from mathutils import Vector
from pathlib import Path
from math import sin,cos,pi
random.seed(132)
DIR=Path(__file__).resolve().parent
b=bpy;b.ops.wm.read_factory_settings(use_empty=True)
sc=b.context.scene; N=b.data
def xy(x,y,z):return ((x-960)/100,(540-y)/100,z/100)
def mat(n,col,metal=0,rough=.4,emi=0,texture=0):
 m=N.materials.new(n);m.diffuse_color=(*col,1);m.use_nodes=True;p=m.node_tree.nodes.get('Principled BSDF');p.inputs['Base Color'].default_value=(*col,1);p.inputs['Roughness'].default_value=rough;p.inputs['Metallic'].default_value=metal
 if emi:p.inputs['Emission Color'].default_value=(*col,1);p.inputs['Emission Strength'].default_value=emi
 if texture:
  nodes=m.node_tree.nodes; link=m.node_tree.links; tc=nodes.new('ShaderNodeTexCoord'); no=nodes.new('ShaderNodeTexNoise');no.inputs['Scale'].default_value=80;no.inputs['Detail'].default_value=2;link.new(tc.outputs['Object'],no.inputs[0]);bp=nodes.new('ShaderNodeBump');bp.inputs['Strength'].default_value=texture;bp.inputs['Distance'].default_value=.0016;link.new(no.outputs['Fac'],bp.inputs['Height']);link.new(bp.outputs[0],p.inputs['Normal'])
 return m
steel=mat('brushed titanium',(0.26,.32,.34),.86,.30,texture=.22); pale=mat('satin machined alloy',(.46,.54,.55),.83,.29,texture=.19); dark=mat('heat treated steel',(.053,.083,.103),.8,.36,texture=.25); base=mat('cast graphite',(.034,.055,.066),.7,.47,texture=.25); rubber=mat('rubber dust seals',(.01,.017,.02),.1,.54);chrome=mat('cylinder rods',(.56,.65,.67),.96,.20); cyan=mat('cyan status ceramic',(.07,.70,.78),.37,.21,1.4); oxide=mat('dark phosphorus bronze',(.25,.13,.054),.74,.37);amber=mat('amber lacquer',(.57,.27,.045),.68,.34); recess=mat('deep cavity',(.006,.014,.018),.15,.55)
def snapshot():return {o.as_pointer() for o in N.objects}
def assign(start,key):
 for o in N.objects:
  if o.as_pointer() not in start:o['atlas_contact']=key
def ob(n,verts,faces,m):
 mesh=N.meshes.new(n);mesh.from_pydata(verts,[],faces);mesh.update();o=N.objects.new(n,mesh);sc.collection.objects.link(o);o.data.materials.append(m);return o
def bevel(o,r=2,seg=3):
 if r<=0:return o
 md=o.modifiers.new('Machined edge','BEVEL');md.width=r/100;md.segments=seg;md.affect='EDGES'
 md=o.modifiers.new('Machining normals','WEIGHTED_NORMAL'); return o
def poly(n,pts,bot,top,m,r=2):
 vs=[xy(x,y,z) for z in (bot,top) for x,y in pts];l=len(pts)
 # area in screen; world winding flips
 a=sum(u[0]*v[1]-v[0]*u[1] for u,v in zip(pts,pts[1:]+pts[:1])); 
 if a>0: return poly(n,list(reversed(pts)),bot,top,m,r)
 fs=[tuple(reversed(range(l))),tuple(range(l,2*l))]+[(i,(i+1)%l,(i+1)%l+l,i+l) for i in range(l)]
 return bevel(ob(n,vs,fs,m),r)
def box(n,x,y,w,h,bot,top,m,cut=0,r=2):
 c=cut;return poly(n,[(x+c,y),(x+w-c,y),(x+w,y+c),(x+w,y+h-c),(x+w-c,y+h),(x+c,y+h),(x,y+h-c),(x,y+c)] if c else [(x,y),(x+w,y),(x+w,y+h),(x,y+h)],bot,top,m,r)
def cyl(n,x,y,z,r,h,m,v=48):
 b.ops.mesh.primitive_cylinder_add(vertices=v,radius=r/100,depth=h/100,location=xy(x,y,z+h/2));o=b.context.object;o.name=n;o.data.materials.append(m)
 for f in o.data.polygons:
  if len(f.vertices)==4:f.use_smooth=True
 return bevel(o,min(1.8,r*.13,h*.15),2)
def rod(n,p,q,rad,m,v=20):
 A=Vector(xy(*p));B=Vector(xy(*q));D=B-A
 b.ops.mesh.primitive_cylinder_add(vertices=v,radius=rad/100,depth=D.length,location=(A+B)*.5);o=b.context.object;o.name=n;o.rotation_euler=D.to_track_quat('Z','Y').to_euler();o.data.materials.append(m)
 for f in o.data.polygons:
  if len(f.vertices)==4:f.use_smooth=True
 return bevel(o,min(.8,rad*.12),2)
def cable(n,pts,r,m):
 c=N.curves.new(n,'CURVE');c.dimensions='3D';c.resolution_u=12;c.bevel_depth=r/100;c.bevel_resolution=3;c.resolution_u=12;s=c.splines.new('BEZIER');s.bezier_points.add(len(pts)-1)
 for p,q in zip(s.bezier_points,pts):p.co=xy(*q);p.handle_left_type='AUTO';p.handle_right_type='AUTO'
 o=N.objects.new(n,c);sc.collection.objects.link(o);c.materials.append(m)
def bolt(x,y,z,r=5):
 cyl('socket rim',x,y,z,r*1.22,1.6,dark,24);cyl('captive fastener',x,y,z+1,r,2.2,chrome,24);cyl('socket',x,y,z+3.15,r*.48,.3,recess,6)
def joint(x,y,z,r):
 cyl('pivot seal',x,y,z-9,r+5,9,rubber);cyl('load bearing pivot',x,y,z-1,r,13,steel);cyl('milled shoulder',x,y,z+10,r*.79,4,pale);cyl('inner bearing',x,y,z+14,r*.62,3,dark);cyl('pivot cover',x,y,z+17,r*.47,3,steel);cyl('female hex',x,y,z+20,r*.23,.6,recess,6)
 for k in range(6):
  t=(k+.35)*pi/3;bolt(x+cos(t)*r*.88,y+sin(t)*r*.88,z+12,r*.067)
def arm(n,p,q,w,tip,z,m=steel,style=0):
 dx=q[0]-p[0];dy=q[1]-p[1];L=math.hypot(dx,dy);dx/=L;dy/=L
 def F(a,s):return (p[0]+dx*a-dy*s,p[1]+dy*a+dx*s)
 def outline(k):
  return [F(-w*.32,-w*.36*k),F(w*.22,-w*.53*k),F(L*.42,-w*.47*k),F(L*.65,-tip*.64*k),F(L-tip*.26,-tip*.60*k),F(L+tip*.32,-tip*.27*k),F(L+tip*.32,tip*.27*k),F(L-tip*.16,tip*.58*k),F(L*.62,tip*.48*k),F(L*.34,w*.34*k),F(w*.1,w*.50*k),F(-w*.32,w*.34*k)]
 poly(n+' dark undercut casting',outline(1.12),z-22,z-6,rubber,4)
 # Molded flanks slope toward a satin chamfered upper surface.
 def tier(zv,k):return [xy(x,y,zv) for x,y in outline(k)]
 levels=[(z-8,.87),(z-2,1.10),(z+8,1.04),(z+20,.79),(z+23,.73)]
 v=[p for zz,k in levels for p in tier(zz,k)]
 mlen=len(outline(1));faces=[tuple(reversed(range(mlen)))]
 for j in range(len(levels)-1):
  for i in range(mlen):faces.append((j*mlen+i,j*mlen+(i+1)%mlen,(j+1)*mlen+(i+1)%mlen,(j+1)*mlen+i))
 faces.append(tuple(range((len(levels)-1)*mlen,len(levels)*mlen)))
 o=ob(n+' sculpted shrink-fit shell',v,faces,m);o.data.materials.append(dark);o.data.materials.append(pale)
 for i,face in enumerate(o.data.polygons):
  if i<1+mlen:face.material_index=1
  elif 1+2*mlen<=i<1+3*mlen:face.material_index=2
 bevel(o,1.6,3)
 # Recessed dark channel visually penetrates top, not a sticker.
 inner=[F(w*.40,-w*.22),F(L*.36,-w*.24),F(L*.72,-tip*.235),F(L*.78,tip*.065),F(L*.38,w*.17),F(w*.38,w*.14)]
 poly(n+' deeply segmented pocket',inner,z+22.7,z+23.5,dark,2)
 for i in range(5 if L>125 else 3):
  t=L*(.34+i*.053);wp=w*.17
  poly(n+' restrained fin',[F(t,-wp),F(t+4,-wp),F(t+10,wp*.63),F(t+6,wp*.63)],z+23.5,z+26.5,steel,1.1)
 a1=F(L*.64,-tip*.18);a2=F(L*.76,-tip*.16)
 rod('guarded blade optic',(a1[0],a1[1],z+24.0),(a2[0],a2[1],z+24.0),1.4,cyan,10)
 for t,s in [(.22,-.25),(.28,.25),(.82,-.18)]:
  a=F(L*t,w*s);bolt(*a,z+23.1,3 if w<65 else 4)
 return F
def piston(p,q,r):
 def f(t):return tuple(a+(b-a)*t for a,b in zip(p,q))
 rod('hydraulic body',p,f(.60),r,dark); rod('satin jacket',f(.14),f(.50),r+1.2,steel);rod('pressure gland',f(.55),f(.62),r+2,pale);rod('chromed piston',f(.61),q,r*.53,chrome)
 for t in (.07,.12,.49,.52):rod('band',f(t),f(t+.022),r+1.6,rubber)
def uvdisplay(x,y,w,h,z,num):
 pp=[(x,y+h),(x+w,y+h),(x+w,y),(x,y)];m=N.materials.new('screen '+num);m.use_nodes=True;nd=m.node_tree.nodes;nd.clear();tx=nd.new('ShaderNodeRGB');tx.outputs[0].default_value=(.018,.026,.033,1);em=nd.new('ShaderNodeEmission');em.inputs[1].default_value=1;out=nd.new('ShaderNodeOutputMaterial');m.node_tree.links.new(tx.outputs[0],em.inputs[0]);m.node_tree.links.new(em.outputs[0],out.inputs[0])
 o=ob('laminated display '+num,[xy(a,c,z) for a,c in pp],[(0,1,2,3)],m);uv=o.data.uv_layers.new()
 # Printed art emissive only for colour fidelity; physical parts occlude on top.
 ao=nd.new('ShaderNodeAmbientOcclusion');ao.inputs['Distance'].default_value=.65;ao.samples=4
 vals=nd.new('ShaderNodeMath');vals.operation='MULTIPLY_ADD';vals.inputs[1].default_value=.5;vals.inputs[2].default_value=.5
 m.node_tree.links.new(ao.outputs['AO'],vals.inputs[0]);m.node_tree.links.new(vals.outputs[0],em.inputs[1])
 for i,v in enumerate([(0,0),(1,0),(1,1),(0,1)]):uv.data[i].uv=v
# Workspace: asymmetric stacked cast base panels and interstitial grooves.
box('undertray',-80,-80,2080,1240,-38,-31,base,0,0)
for i,pts in enumerate([[(-30,95),(755,95),(808,143),(760,318),(107,318),(-30,432)],[(69,874),(915,874),(1040,928),(1015,1120),(-40,1120),(-40,955)],[(995,801),(1328,801),(1368,881),(1940,881),(1940,1103),(1120,1103),(1020,931)],[(781,115),(1157,-48),(1618,-48),(1470,138),(1325,169),(1240,267),(879,370),(758,284)],[(917,329),(1271,234),(1388,204),(1326,389),(1279,423),(908,423)],[(1416,380),(1678,324),(1956,392),(1956,484),(1763,532),(1402,513)]]):
 # Actual cast panel relief: adjacent overlapping caps must not be coplanar.
 height=(-15,-15,-17.2,-15,-12.4,-15)[i]
 poly('cast bed in three elevations',pts,-30,height,dark,2.7)
# Unlit submerged cable tracing and fine parallel machining grooves, situated outside cards.
for i in range(7):
 pts=[(-42,800+i*8,-9),(89,754+i*8,-7),(174,863+i*6,-7),(443,883+i*7,-7),(654,874+i*8,-7),(855,845+i*7,-8),(941,805+i*7,-9),(1234,796+i*7,-8),(1361,856+i*6,-6),(1593,869+i*6,-6),(1950,866+i*9,-8)]
 cable('floor buss loom',pts,2.3 if i<5 else 3.3,[rubber,steel,dark,oxide][i%4])
for x,y in [(81,156),(708,290),(716,113),(108,883),(414,915),(868,900),(1103,865),(1455,900),(1840,905),(1401,473),(1355,363),(1262,345),(1095,390)]:
 bolt(x,y,-13.5,4)
# Three plinths: lugs, seals and display cassette.
cards=[(160,358,670,492,'01'),(890,439,427,333,'02'),(1378,540,381,308,'03')]
for x,y,w,h,n in cards:
 box('floating case underside',x-13,y-13,w+26,h+26,-12,15,rubber,13,3);box('milled cassette',x-10,y-10,w+20,h+20,11,26,steel,10,3);box('nitride recessed lip',x-4,y-4,w+8,h+8,26,31,recess,4,.9); uvdisplay(x,y,w,h,31.2,n)
 for xx in (x+37,x+w-37):
  box('cassette load hook',xx-12,y+h+7,24,15,10,20,pale,3,1.5);bolt(xx,y+h+15,20,2.6)
# Main dorsal motor / upper chassis; thick 3D assembly penetrates upper right edge.
for i in range(7):
 t=i*10;cable('braided input harness',[(1770+t,-75,-7),(1700+t,56,7),(1600+t,89,9),(1538+t*.55,192,12),(1488+t*.5,237,15)],4.8,[rubber,dark,oxide,rubber,steel,dark,rubber][i])
poly('tapered backbone',[(1950,-25),(1855,-25),(1694,85),(1520,154),(1424,261),(1428,315),(1490,339),(1609,242),(1830,175),(1950,108)],-3,42,base,10)
arm('gantry shoulder',(1948,-5),(1655,164),156,113,57,pale)
arm('suspended motor housing',(1651,162),(1437,288),124,87,61,steel)
arm('crosshead',(1441,291),(1300,361),77,45,45,pale)
joint(1651,160,81,56);joint(1442,286,72,40)
piston((1686,224,44),(1514,310,42),16);piston((1551,197,39),(1350,298,38),9)
# Split tips of end effector, gripping the top edge of middle cassette at right.
start=snapshot()
arm('wrist fork',(1301,361),(1276,430),46,29,51,steel)
arm('tool jaw',(1276,426),(1267,450),27,19,52,pale);joint(1301,361,66,22)
assign(start,'yard')
cable('robot transit cable',[(1910,190,10),(1793,265,17),(1667,283,29),(1569,342,36),(1445,365,32),(1362,404,40),(1300,426,47)],5,rubber)
cable('robot coolant light',[(1915,207,11),(1797,277,18),(1674,294,30),(1579,351,34),(1448,374,30),(1358,413,38),(1301,436,45)],2.6,cyan)
# Left dock: issue actual physical articulated clamp over the left side of first artwork.
arm('port swing yoke',(-55,749),(39,625),112,80,32,steel);arm('port dogleg',(40,627),(109,570),77,46,55,pale);
start=snapshot()
arm('display retaining pawl',(109,568),(174,534),48,23,56,steel);joint(112,568,73,20)
assign(start,'hq')
joint(37,629,61,38)
piston((-1,734,30),(94,605,31),9)
for i in range(4):cable('insulated left bundle',[(-27,471+i*8,1),(36,483+i*9,1),(58,518+i*7,5),(72,558+i*6,20),(103,571+i*3,47)],3.5,(rubber,oxide,steel,rubber)[i])
# Right-side phase-lock mount dips over third card's upper edge and clips it.
arm('return support',(1978,365),(1845,420),122,76,28,dark);arm('bridge rocker',(1845,418),(1776,507),86,48,47,pale);
start=snapshot()
arm('receiving beak',(1776,507),(1740,555),50,24,53,steel);joint(1776,506,68,22)
assign(start,'node')
joint(1846,420,64,38)
piston((1914,426,32),(1804,514,33),10)
# Mechanical veins connect all three cards; not three isolated rectangular frames.
for i in range(5):
 off=i*6
 cable('interstage bundled lead',[(806+off*.27,322,0),(840+off,347,5),(850+off,408,10),(847+off,566,9),(866+off,645,9),(848+off,728,12),(866+off,784,12),(946+off,803,8)],3.4 if i!=1 else 2.1,[rubber,cyan,oxide,rubber,dark][i])
for i in range(4):
 off=i*7;cable('return conduit',[(1305+off,372,-9),(1341+off,421,1),(1334+off,484,4),(1348+off,540,5),(1332+off,639,8),(1337+off,714,9),(1379+off,804,13)],3.5,[rubber,dark,chrome,oxide][i])
for x,y in [(857,645),(1351,691),(141,857),(1535,875)]:
 box('bundling saddle',x-11,y-5,40,10,6,18,pale,2,1.3);bolt(x-6,y,18,2.4);bolt(x+24,y,18,2.4)
# Lower-right cut away strip of finned heat-exchanger; sets the reference scale.
poly('cooling cassette frame',[(1787,581),(1853,514),(1938,482),(1938,912),(1772,912),(1767,855),(1788,832)],-8,9,base,5)
for i in range(16):
 y=574+17*i;poly('angled cooling grille',[(1811,y),(1918,y-38),(1918,y-31),(1811,y+7)],9,20,dark if i%4 else steel,1.7)
# Impressed service panel near overhead gear; two actual coolant tubes and lock collars.
for i in range(3):
 cable('overhead conduit',[(1935,284+i*9,7),(1843,311+i*9,9),(1758,360+i*9,9),(1644,362+i*9,8),(1524,425+i*8,9),(1481,480+i*7,11),(1398,492+i*7,8)],3.4,[rubber,steel,oxide][i])
# Hand-finished mechanical logic: modular piping, contact keys and compliant fingers.
# Flanged auxiliary motor cylinder inboard of the rail; cap supported by a cradle.
p=(1755,132,47); q=(1837,81,66)
def mixp(A,B,t):return tuple(a+(b-a)*t for a,b in zip(A,B))
rod('secondary servo motor',p,q,23,dark,40)
for i in range(10):rod('flanged motor fin',mixp(p,q,i*.095),mixp(p,q,i*.095+.045),26,pale,40)
rod('drive amber retention ring',mixp(p,q,.945),q,27,amber,40)
for i in range(4):
 t=.20+i*.065
 X=1550+i*6;Y=222-i*4
 rod('factory index ticks',(X,Y,85),(X+4,Y+7,85),1.25,amber,8)
# Engraved split-site panel, rivet pairs & small serial markings for scale.
for x,y in [(1825,525),(1134,830),(742,878),(111,437),(1590,450),(1220,286)]:
 for i in range(3):box('debossed alignment marks',x+i*6,y,2.5,13-i*3,-12,-10,pale,0,.45)
for x,y in [(1486,448),(801,279),(907,854)]:
 for i in range(4):poly('transition hazard chevrons',[(x+i*10,y),(x+i*10+5,y),(x+i*10+15,y+10),(x+i*10+10,y+10)],-15,-13.5,oxide,0)
# Lower return actuator anchored to central and first trays, otherwise bare bridge would have no visible support.
arm('cassette shuttle spine',(968,885),(881,850),59,34,17,dark)
start=snapshot()
arm('locking dog',(882,852),(813,840),41,20,41,pale)
joint(880,850,53,20)
assign(start,'hq')

# === V2: machined AI chassis, darker textured alloys, deep channels, overhanging cassettes ===
# This file is injected at a stable point before lighting in chassis.py.
import math
# Structured PBR roughness and brush micrograin instead of uniform specular.
def material_finish(m, color, scale=18, span=.22, rough0=.37, rough1=.53, grain=.2):
 p=m.node_tree.nodes.get('Principled BSDF');nd=m.node_tree.nodes;lk=m.node_tree.links;tex=nd.new('ShaderNodeTexCoord')
 large=nd.new('ShaderNodeTexNoise');large.inputs['Scale'].default_value=scale;large.inputs['Detail'].default_value=3;large.inputs['Roughness'].default_value=.65;lk.new(tex.outputs['Object'],large.inputs[0])
 ramp=nd.new('ShaderNodeValToRGB');ramp.color_ramp.elements[0].position=.17;ramp.color_ramp.elements[1].position=.86;ramp.color_ramp.elements[0].color=tuple(v*(1-span) for v in color)+(1,);ramp.color_ramp.elements[1].color=tuple(v*(1+span) for v in color)+(1,);lk.new(large.outputs['Fac'],ramp.inputs[0]);lk.new(ramp.outputs[0],p.inputs['Base Color'])
 r=nd.new('ShaderNodeMapRange');r.inputs['To Min'].default_value=rough0;r.inputs['To Max'].default_value=rough1;lk.new(large.outputs['Fac'],r.inputs['Value']);lk.new(r.outputs[0],p.inputs['Roughness'])
 fine=nd.new('ShaderNodeTexNoise');fine.inputs['Scale'].default_value=172;fine.inputs['Detail'].default_value=2;lk.new(tex.outputs['Object'],fine.inputs[0]);bump=nd.new('ShaderNodeBump');bump.inputs['Strength'].default_value=grain;bump.inputs['Distance'].default_value=.0088;lk.new(fine.outputs['Fac'],bump.inputs['Height']);lk.new(bump.outputs[0],p.inputs['Normal'])
material_finish(steel,(.18,.23,.265),9,.19,.28,.43,.15)
material_finish(pale,(.31,.36,.39),10,.15,.32,.46,.13)
material_finish(dark,(.035,.053,.07),13,.26,.44,.56,.26)
material_finish(base,(.021,.041,.055),11,.31,.45,.65,.28)
material_finish(oxide,(.125,.085,.044),6,.21,.38,.47,.19)
material_finish(chrome,(.38,.44,.45),11,.09,.23,.36,.12)
carbon=mat('smoked composite polymer',(.016,.029,.041),.24,.44,texture=.29)
glasslight=mat('recessed pale cyan ceramic',(.06,.42,.48),.32,.28,.85)

def frustum(n, x,y,z, levels, m, v=64):
 verts=[];faces=[]
 for h,r in levels:
  for i in range(v): verts.append(xy(x+r*cos(i*2*pi/v),y-r*sin(i*2*pi/v),z+h))
 for j in range(len(levels)-1):
  a=j*v;bb=(j+1)*v
  for i in range(v): faces.append((a+i,a+((i+1)%v),bb+((i+1)%v),bb+i))
 faces.extend((tuple(reversed(range(v))),tuple(range((len(levels)-1)*v,len(levels)*v))))
 o=ob(n,verts,faces,m)
 for f in o.data.polygons[:-2]: f.use_smooth=True
 return bevel(o,.65,2)

# Three cassette sockets are physical, recessed modules, supported by articulated legs.
# Thin glows sit in protected cutouts rather than a full neon outline.
for x,y,w,h,n in cards:
 # underbody and shroud lips expose a stepped housing at bottom.
 box('suspended thick mounting block',x+13,y+h-5,w-26,33,-17,17,base,10,3)
 box('shadow groove beneath cassette',x+30,y+h-8,w-60,28,-11,21,recess,5,1.5)
 for j in range(max(5,int((w-76)/27))):
  X=x+36+j*27
  box('hollow heat spreader rib',X,y+h-2,15,17,19,23,pale,3,.9)
  box('grip slot in rib',X+4,y+h+1,5,11,23,23.5,recess,1,.4)
 # casette side tabs, metallic milled facets.
 for side in (-1,1):
  X=x-15 if side==-1 else x+w+15
  for j in range(3):
   yy=y+h*.23+j*h*.21
   box('lateral stabilizer cleat',X-8,yy-12,16,24,7,24,steel,3,2)
   box('contact key recess',X-5,yy-9,10,18,24,25,dark,2,0.8)
   bolt(X,yy,25,2.4)
 for j in range(5 if n=='01' else 3):
  X=x+26+j*15
  box('indicator engraved seat',X,y-7,11,5,28,31,rubber,1,.4)
  box('recessed white indicator segment',X+1,y-6,9,3,31,32,glasslight,1,.5)
# Shape of the headline plate physically carries the typography; a frame within an
# isolated title recess, not just a featureless wall.
head=[(-20,80),(766,80),(824,113),(858,198),(811,287),(750,326),(92,326),(-20,393)]
poly('title bay floating plinth',head,-29,0,base,12)
cap=[(-12,101),(750,101),(789,134),(821,201),(782,278),(715,300),(93,300),(-12,349)]
poly('recessed titling plate',cap,-2,10,dark,9)
poly('inner title matte alloy skin',[(3,116),(741,116),(765,135),(789,203),(762,264),(704,288),(100,288),(3,327)],10,14,carbon,5)
# Left rail emerges below top menu, rises from surface and loops behind the title.
cable('headline plate armored trunk',[(-60,118,1),(25,112,3),(68,88,10),(215,83,12),(535,83,12),(754,85,12),(829,110,13),(865,197,13),(829,291,11),(788,317,7)],8,dark)
cable('unlit guide tracer',[(35,105,15),(110,91,15),(232,91,16),(510,91,15),(728,92,15),(814,114,15),(849,196,15),(816,274,14),(792,297,12)],1.7,glasslight)
for x,y in [(101,116),(739,122),(789,202),(738,277)]:
 bolt(x,y,15,4.2)

# Upper-right section: a substantial hexagonal drive casing bolted deep into the
# assembly bridge. Actual interior vanes below the scalloped lid, no floating fan.
X=1132;Y=163;Z=-16
# Open lathed rings: distinct raised metal lip and genuine open interior.
def open_ring(n,x,y,z,profile,m,v=80):
 verts=[];faces=[]
 for height,rad in profile:
  verts.extend(xy(x+rad*cos(i*2*pi/v),y-rad*sin(i*2*pi/v),z+height) for i in range(v))
 for j in range(len(profile)):
  k=(j+1)%len(profile)
  for i in range(v):
   faces.append((j*v+i,j*v+(i+1)%v,k*v+(i+1)%v,k*v+i))
 o=ob(n,verts,faces,m)
 for f in o.data.polygons:
  f.use_smooth=True
 return bevel(o,.6,2)
# Eight-sided cradle under radial housing, anchors and torque sensor pods.
pts=[(X+161*cos(j*pi/4+pi/8),Y+161*sin(j*pi/4+pi/8)) for j in range(8)]
poly('octagonal drive carrier',pts,-23,6,dark,7)
frustum('cold core outer pot',X,Y,-15,[(0,145),(13,149),(26,144),(34,133)],dark)
# bottom of fan bowl is at z=20, below raised vanes.
frustum('shadow floor inside core',X,Y,20,[(0,108),(2,108)],recess)
open_ring('outer heavy motor housing',X,Y,18,[(0,132),(0,145),(14,141),(27,129),(30,119),(18,113),(2,120)],steel)
open_ring('dark cutaway stem beneath cooling rim',X,Y,24,[(0,110),(0,124),(8,126),(15,115),(16,105),(6,102)],dark)
open_ring('milled beveled lip over turbine',X,Y,34,[(0,104),(0,111),(8,123),(15,119),(16,111),(9,105)],pale)
# Radial ring of curved wedge vanes. Create a non-solid ring with ridged radial
# blades and actual troughs between them, black interior not painted arrows.
for j in range(20):
 a=j*2*pi/20;pts=[]
 for r,t in [(45,-.11),(92,-.08),(105,.05),(102,.19),(72,.23),(48,.20)]:pts.append((X+r*cos(a+t),Y+r*sin(a+t)))
 heights=[56,49,44,32,38,52]
 # All vanes are twisted in the direction of the turbine sweep. Sloped
 # undersides and uneven top faces cast a curved shadow on the bowl.
 if sum(u[0]*v[1]-v[0]*u[1] for u,v in zip(pts,pts[1:]+pts[:1]))>0:
  pts=list(reversed(pts));heights=list(reversed(heights))
 v=[xy(xx,yy,23) for xx,yy in pts]+[xy(xx,yy,h) for (xx,yy),h in zip(pts,heights)]
 faces=[tuple(reversed(range(6))),tuple(range(6,12))]+[(i,(i+1)%6,(i+1)%6+6,i+6) for i in range(6)]
 vane=ob('twisted forged turbine blade',v,faces,steel);vane.data.materials.append(dark)
 for j2 in range(2,8):
  if j2%3:vane.data.polygons[j2].material_index=1
 bevel(vane,1.1,2)
 # A slim reinforced edge at swept root on the high side.
 aa=pts[0];bbp=pts[1]
 rod('blade edge reinforcer',(aa[0],aa[1],heights[0]+.3),(bbp[0],bbp[1],heights[1]+.3),1.1,pale,10)
# central dome polished in segments.
frustum('drive core hub',X,Y,34,[(0,47),(9,49),(24,32),(29,21)],dark)
frustum('hub ceramic cap',X,Y,62,[(0,21),(5,19),(12,12)],pale)
for j in range(6):
 t=(j+.15)*pi/3
 xo=X+140*cos(t);yo=Y+140*sin(t)
 bolt(xo,yo,10,5.2)
 # arc marks: embedded in recessed pockets only. Four segments rather than crazy glow.
def torus_arc(n, x,y,z,r,t0,t1,th,m):
 pts=[(x+r*cos(t0+(t1-t0)*i/17),y+r*sin(t0+(t1-t0)*i/17),z) for i in range(18)]
 cable(n,pts,th,m)
for t in (.07,2.16,4.25):
 torus_arc('motor guarded ceramic optical status',X,Y,41,117,t,t+.35,2.8,glasslight)
# shaped external cable from drive output to articulated arm base.
for i in range(4):
 off=i*9
 cable('motor power harness',[(1220+off,267,12),(1270+off,266,22),(1384+off,164,36),(1462+off,143,25),(1544+off,157,12)],5 if i!=1 else 2.6,[rubber,cyan,steel,rubber][i])
# lower structural beams and double channel beneath the mounting cassettes.
for n,(x1,y1),(x2,y2) in [('left',(-65,940),(977,944)),('right',(1000,932),(1968,924))]:
 points=[(x1,y1-19,-13),(x1+90,y1-28,-8),((x1+x2)/2,(y1+y2)/2-14,-10),(x2-70,y2-28,-9),(x2,y2-15,-14)]
 cable('cast recessed longitudinal chassis '+n,points,16,base)
 cable('precision milled upper shoulder '+n,[(x,y-1,z+10) for x,y,z in points],5,steel)
# diagonal lower keels force a visible vertical elevation ahead of the cards.
keel=[(-20,902),(128,872),(245,911),(495,920),(644,908),(778,873),(988,908),(1057,958),(981,981),(811,968),(600,959),(367,965),(145,949),(-20,958)]
poly('shallow sculpted keel',keel,-22,-2,base,8)
# Inboard lower cable rises 24px near corner then returns below the hardware.
power_pts=[(-60,895,-3),(37,892,15),(135,882,23),(224,914,18),(399,922,5),(633,914,12),(721,887,12),(869,888,10),(970,924,-5),(1054,914,-6),(1266,893,5),(1389,914,13),(1583,926,5),(1944,919,-6)]
cable('lower thick spiral braided coolant return',power_pts,8.7,rubber)
# Twist around the centreline using sampled stations from the Blender Bezier path.
def smooth_path(pts):
 out=[]
 for j in range(len(pts)-1):
  A=Vector(pts[max(0,j-1)]);B=Vector(pts[j]);C=Vector(pts[j+1]);D=Vector(pts[min(len(pts)-1,j+2)])
  for k in range(15):
   t=k/15; out.append(.5*((2*B)+(-A+C)*t+(2*A-5*B+4*C-D)*t*t+(-A+3*B-3*C+D)*t*t*t))
 out.append(Vector(pts[-1]));return out
def braid_segment(n,pts,radius=9,pitch=17,th=.73,mat=steel):
 path=smooth_path(pts);Dist=[0]
 for a,b in zip(path,path[1:]):Dist.append(Dist[-1]+(b-a).length)
 # Efficient wave curves rather than thousands of individual meshes. Ribbon
 # branches cross through surface and highlight wire texture.
 for f in (0,pi):
  vertices=[]
  for i,p in enumerate(path):
   d=(path[min(i+1,len(path)-1)]-path[max(i-1,0)]).normalized()
   lateral=Vector((-d.y,d.x,0)).normalized();normal=lateral.cross(d).normalized()
   a=Dist[i]/pitch*2*pi+f
   q=p+radius*(lateral*cos(a)+normal*sin(a));vertices.append(tuple(q))
  cable(n,vertices,th,mat)
braid_segment('visible double helix on insulated harness',power_pts[:6],8.2,24,.68,steel)
braid_segment('visible double helix on insulated harness',power_pts[8:],8.2,24,.68,dark)
# Functional ferrules lock these articulated cables into the chassis.
for ax,ay,az,bx,by,bz in [(142,885,22,165,899,22),(631,914,12,660,907,12),(1129,906,1,1155,903,2),(1623,926,5,1649,925,5)]:
 p=(ax,ay,az);q=(bx,by,bz)
 rod('solid hose lock',p,q,12,steel,32)
 for t in (.10,.78):rod('lock gasket',mixp(p,q,t),mixp(p,q,t+.12),13,dark,32)
# Additional cyan track recessed between top and bottom leads.
for i in range(12):
 a=(245+i*27,936,6);q=(261+i*27,936,6)
 rod('segmented embedded cyan lower run',a,q,1.6,glasslight,12)
# Lower-left and right corner substantial bezelled data rail. Slight overlap of
# blank corners is intentional and does not cover illustrated objects.
cable('port bundled bus',[(0,354,12),(33,389,22),(74,453,30),(65,501,22),(24,529,16)],10,dark)
cable('port conduit armor lead',[(13,351,11),(46,385,22),(86,445,29),(79,500,26),(37,538,16)],5.8,steel)
cable('cyan guided rail',[(7,353,22),(38,390,31),(75,451,39),(66,498,31),(24,529,27)],1.7,cyan)
# Add split support details at top of each contact arm: machined torsion shafts
# with guarded return wires. Keep the crisp faceted construction of the race.
for p,q,r in [((62,642,51),(127,593,50),6.5),((1661,208,67),(1558,270,65),9),((1522,307,67),(1410,350,54),7),((1907,458,48),(1834,510,53),7)]:
 piston(p,q,r)
cable('arm route left cooling duct',[(3,724,15),(38,661,26),(86,602,40),(122,565,38)],4.6,carbon)
# Tiny local cyan LEDs in arm recesses, not around every edge.
for a,bp in [((1667,177,107),(1681,169,107)),((1457,307,99),(1471,299,99)),((1770,513,85),(1780,501,85))]:
 rod('arm active diagnostic',a,bp,1.4,glasslight,12)

# Heavy clevises around three object cards wrap their free edges with visibly
# separated fork teeth, bolted to existing pivots. They cast actual shadows.
def jaw(n,pts,basez,light_mat):
 poly(n+' lower safety casting',pts,basez-9,basez+3,dark,3)
 poly(n+' stepped upper claw',[(x,y) for x,y in pts],basez+3,basez+14,light_mat,3)
# First cassette: thumb/finger pair grips blank edge of image, leaving craft clear.
start=snapshot()
jaw('port upper chevron clevis',[(109,547),(134,536),(146,502),(159,493),(177,501),(177,524),(163,544),(144,562),(118,570)],65,steel)
jaw('port lower chevron clevis',[(119,553),(144,558),(166,576),(179,594),(173,609),(158,610),(141,590),(130,578),(111,570)],65,steel)
bolt(131,553,80,5.1)
cable('return wire behind port claw',[(52,652,41),(72,620,61),(102,585,75),(121,560,79)],3.4,rubber)
assign(start,'hq')
# Upper edge of middle cassette: recessed downward bayonet tool with two forks.
start=snapshot()
jaw('middle lifting jaws',[(1298,411),(1309,427),(1306,446),(1281,466),(1265,465),(1261,452),(1277,436),(1277,418)],67,steel)
jaw('middle retaining finger',[(1266,426),(1277,435),(1261,455),(1244,455),(1238,448),(1255,432)],59,steel)
bolt(1286,431,82,3.9)
assign(start,'yard')
# Right cheek of third card, tucked behind main angled support.
start=snapshot()
jaw('third card locking finger',[(1776,522),(1769,553),(1752,577),(1739,575),(1732,565),(1750,541),(1759,522)],63,steel)
assign(start,'node')
# Tank section around motor exit and broad protective gussets meet the ribbed line.
poly('sloped core bridge foundation',[(1261,90),(1363,61),(1478,72),(1507,108),(1415,174),(1327,192),(1276,157)],-5,9,dark,7)
poly('raised core bracket cap',[(1281,97),(1362,78),(1456,85),(1480,109),(1405,158),(1341,174),(1301,148)],10,18,steel,3)
for j in range(6):
 xx=1324+j*19; yy=114-j*2
 poly('angled crossbeam cooling slot',[(xx,yy),(xx+6,yy-2),(xx+18,yy+24),(xx+11,yy+28)],18,20,dark,1.5)
for xx,yy in [(1296,113),(1348,160),(1442,101)]:
 bolt(xx,yy,21,4)
# Collar sleeves across elevated rail's cyan and return hoses, aligned to line.
for p,q in [((1623,281,17),(1652,283,20)),((1562,352,24),(1591,346,26)),((1418,367,25),(1444,367,31))]:
 rod('reinforced collar',p,q,10,rubber,24)
 for t in (.08,.40,.72):
  rod('thick ferrule rib',mixp(p,q,t),mixp(p,q,t+.12),11.5,steel,24)
# Broad key light plus cool rim and soft specular strips provide rounded metal, contact shadow and bevels.
def light(n,pos,power,color,size,target,shape='DISK',size_y=None):
 ld=N.lights.new(n,'AREA');ld.energy=power;ld.color=color;ld.shape=shape;ld.size=size
 if size_y:ld.size_y=size_y
 obj=N.objects.new(n,ld);sc.collection.objects.link(obj);obj.location=pos;obj.rotation_euler=(Vector(target)-obj.location).to_track_quat('-Z','Y').to_euler()
light('warm strip reflection',(-7.7,6.3,6.8),960,(1,.91,.84),5,(0,0,0),'RECTANGLE',2.1)
light('north light',(4,8.0,9),1570,(.65,.87,1),7.0,(3,0,.2),'RECTANGLE',4.2)
light('blue assembly bay',(8,-5.6,4),580,(.23,.62,1),7.8,(4.5,.4,.1),'RECTANGLE',.75)
light('lower bounce',(-5,-5,6),290,(.75,.90,1),7.2,(-3,.2,0))
sc.world=N.worlds.new('Maintenance bay');sc.world.use_nodes=True;sc.world.node_tree.nodes['Background'].inputs[0].default_value=(.32,.42,.49,1);sc.world.node_tree.nodes['Background'].inputs[1].default_value=.21
cam=N.cameras.new('orthographic atlas');o=N.objects.new('orthographic atlas',cam);sc.collection.objects.link(o);o.location=(0,-10,24);o.rotation_euler=(math.atan2(10,24),0,0);holder=N.objects.new('Compensated elevation master',None);sc.collection.objects.link(holder)
for thing in list(sc.collection.objects):
 if thing!=holder and thing.type in ('MESH','CURVE'):thing.parent=holder
holder.scale=(1,26/24,1)
cam.type='ORTHO';cam.ortho_scale=19.2;sc.camera=o
sc.render.engine='CYCLES';sc.cycles.samples=int(os.getenv('SAMPLES','10'));sc.cycles.use_denoising=False;sc.cycles.sample_clamp_indirect=2.5;sc.cycles.sample_clamp_direct=4;sc.cycles.max_bounces=4;sc.cycles.diffuse_bounces=2;sc.cycles.glossy_bounces=2;sc.cycles.transmission_bounces=1;sc.render.threads_mode='FIXED';sc.render.threads=2;sc.render.resolution_x=1920;sc.render.resolution_y=1080;sc.render.resolution_percentage=int(os.getenv('SIZE','100'));sc.render.image_settings.file_format='PNG';sc.render.film_transparent=False;sc.view_settings.view_transform='Standard';sc.view_settings.look='None';sc.view_settings.exposure=-.08
if os.getenv('CLEAN_PATCH'):
 sc.render.use_border=True;sc.render.use_crop_to_border=False
 sc.render.border_min_x=.455;sc.render.border_max_x=.703;sc.render.border_min_y=.666;sc.render.border_max_y=1.0
# Actual stage layers. Neutral display planes are omitted from both passes.
m=os.getenv('ATLAS_PASS','back')
for obj in sc.objects:
 if obj.name.startswith('laminated display'):obj.hide_render=True
 if m=='back' and obj.get('atlas_contact'):obj.hide_render=True
 if m=='front' and obj.type in ('MESH','CURVE') and not obj.get('atlas_contact'):obj.visible_camera=False
if m=='front':
 sc.render.film_transparent=True;sc.render.image_settings.color_mode='RGBA'
sc.render.filepath=os.getenv('FRAME',str(DIR/'physical.png'));b.ops.render.render(write_still=True)
