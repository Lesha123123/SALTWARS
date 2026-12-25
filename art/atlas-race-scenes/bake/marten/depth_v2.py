"""Volumetric additions: wide cast yokes, heavy bent pipe, machined flanges, staggered depth."""
# Physical cylindrical flanges aligned along adjoining pipes, not circles glued onto surfaces.
def spindle(n,p,q,r,m,verts=32,b=.7):
 a,bv=Vector(xyz(*p)),Vector(xyz(*q))
 k=bv-a;L=k.length
 bpy.ops.mesh.primitive_cylinder_add(vertices=verts,radius=r*UN,depth=L,end_fill_type='NGON',location=(a+bv)*.5)
 ob=bpy.context.object;ob.name=n;ob.rotation_euler=k.to_track_quat('Z','Y').to_euler();ob.data.materials.append(m)
 be=ob.modifiers.new('turned bevel','BEVEL');be.width=b*UN;be.segments=2;be.harden_normals=True
 no=ob.modifiers.new('weighted polished edges','WEIGHTED_NORMAL')
 return ob
def sleeve(n,p,q,rs,mat):
 return spindle(n,p,q,rs,mat,32,1)
def flanges(n,p,q,r,mat):
 # twin rings and bolts around actual cylindrical joining axis.
 b,c=Vector(p),Vector(q);di=(c-b).normalized();center=(b+c)/2;normal=Vector((0,0,1))
 if abs(di.dot(normal))>.95:normal=Vector((1,0,0))
 tangent=di.cross(normal).normalized();normal=tangent.cross(di).normalized()
 sleeve(n,b,c,r,mat)
 lo=center-di*7;hi=center+di*7
 sleeve(n+' flange lower',lo-di*2,lo+di*3,r+4,iron);sleeve(n+' flange upper',hi-di*3,hi+di*2,r+4,iron)
 for i in range(8):
  t=i*2*pi/8
  off=(normal*cos(t)+tangent*sin(t))*(r+1)
  spindle('circumferential throughbolt',lo+off-di*3,hi+off+di*3,2.6,iron,6,.5)
# LEFT: big elbow/armour from offscreen into left bottom edge of enclosure, with different actual height.
# Its projection stays outside building art and labels.
tube('huge pressure elbow forward', [(-44,1014,62),(19,977,64),(53,927,63),(65,865,54),(58,827,41),(28,801,20)],19,rus,True)
tube('return elbow rib highlight', [(-34,1026,67),(29,989,69),(62,940,65),(74,872,54),(71,826,38)],3.2,copp,True)
flanges('reinforced left pipe union', (37,946,65),(45,924,62),24,face)
flanges('upper reducer joint',(64,879,58),(63,856,51),22,rus)
# Thick fork/jaw anchored at bottom-left edge, touching only card metal.
left_block=clipping_mark()
prism_arr('cast left mounting turret', [(22,813),(68,798),(100,814),(116,838),(107,856),(69,871),(18,856),(-3,833)],-24,65,face,6)
prism_arr('rising left tension jaw',[(53,852),(72,815),(108,791),(134,805),(140,818),(124,832),(107,826),(89,848),(74,864)],35,34,iron,5)
# Rubber catch under steel tip, above surface and non-obstructive.
prism_arr('seated replaceable shoe',[(110,804),(130,798),(140,806),(132,819),(112,819),(104,814)],32,8,rub,3)
cyl('left fork eccentric pivot',65,847,62,17,12,rus,28);bolt(65,847,74,8)
for ob in bpy.data.objects:
 if ob.as_pointer() not in left_block:ob.location.x-=.26
# Top jaw over upper-right black matte of first cassette, deeper L-shaped casting with visible vertical foot.
prism_arr('upper retaining saddle',[(604,345),(637,335),(665,352),(669,398),(646,436),(612,441),(595,417),(599,388)],-22,76,face,6)
prism_arr('upper arched holding yoke',[(607,365),(638,355),(655,374),(653,399),(636,416),(625,427),(596,434),(563,432),(554,420),(565,402),(585,403),(608,390)],51,30,iron,5)
prism_arr('jaw pad blackened elastomer',[(554,420),(566,417),(581,422),(580,434),(564,439),(553,433)],24,25,rub,3)
cyl('upper hinge pin',634,383,78,14,8,rus,24);bolt(634,383,86,6.5)
# Mid gap: overhead steel cooling bridge narrowing into a tapered foot. Thick cable sweeps from frame to cassette edge.
prism_arr('central rail pillar',[(1197,370),(1238,364),(1259,383),(1256,444),(1244,466),(1212,460),(1197,443)],-32,66,face,5)
prism_arr('central neck cast bracket',[(1220,395),(1242,385),(1250,408),(1243,436),(1230,444),(1192,450),(1179,439),(1181,425),(1213,416)],34,23,iron,3)
prism_arr('central cast worn top',[(1200,431),(1219,425),(1232,408),(1243,415),(1235,435),(1219,441),(1200,441)],57,3,iron,2)
cyl('central hinge',1233,413,54,12,7,rus,24);bolt(1233,413,62,5.4)
mount_start=clipping_mark()
tube('upper shunt from turbine',[(1410,232,13),(1385,261,20),(1342,280,29),(1307,303,35),(1281,339,31),(1252,402,14)],8,rus,True)
# Raised pipe feeds the flywheel; actual flange provides a distinct foreground-over-background silhouette.
tube('upper warm coolant supply',[(1003,250,-44),(1035,281,-35),(1067,304,-12),(1130,277,10),(1175,235,34),(1186,164,39),(1225,119,24),(1291,104,14)],11,rus,True)
flanges('upper feed pipe reducer',(1173,240,32),(1180,220,36),14,face)
# Dramatic right edge: stout heavy pressure jacket, fitted into furnace, with a close foreground flanged elbow.
tube('large right front thermal exhaust',[(1950,229,60),(1901,292,66),(1876,362,71),(1889,449,67),(1888,526,60),(1881,594,51),(1897,651,41),(1948,700,17)],19,iron,True)
tube('dark oxidation in right exhaust',[(1948,240,66),(1901,299,71),(1879,365,74),(1894,450,71),(1893,521,67)],2.0,rus,True)
flanges('upper exhaust coupling',(1877,339,71),(1878,360,71),25,rus)
flanges('lower exhaust collar',(1885,514,61),(1884,538,59),23,face)
# two bolts to hold and cast bracket with wide gusset under the genuine radial tube along viewport edge
prism_arr('long right gusset',[(1841,592),(1872,577),(1897,583),(1912,600),(1909,624),(1889,632),(1870,616),(1851,623),(1833,615)],-9,60,face,4)
bolt(1856,612,55,7)
mark_static(mount_start)
# Wide right diagonal shoe clearly above cartridge edge: fit only side black gutter and frame.
prism_arr('right angled cast clamp',[(1829,758),(1859,751),(1872,778),(1852,816),(1824,848),(1787,857),(1760,848),(1755,833),(1782,813),(1807,782)],25,46,iron,5)
prism_arr('right clamp inner contact',[(1760,835),(1772,824),(1786,824),(1790,836),(1776,846),(1764,844)],24,24,rub,3)
cyl('right tension boss',1839,787,67,17,10,rus,28);bolt(1839,787,76,8)
mount_start=clipping_mark()
# High tension wires bend down behind the lower clamps. Thick black ribbed bellows beneath the right cassette.
tube('substantial low right corrugated return',[(1767,873,32),(1752,921,31),(1704,956,37),(1648,975,51),(1578,978,42),(1531,948,21)],15,rub,True)
# circumferential ridges along a short straight section form actual rubber bellows.
for j in range(10):
 t=j/10;x=1702-(52*t);y=955+(20*t);z=37+14*t
 p=(x+2,y-1,z);q=(x-2,y+1,z)
 spindle('bellows raised rib',p,q,18,rub,28,.7)
flanges('right bellows coupling',(1760,899,31),(1755,920,31),20,iron)

mark_static(mount_start)
