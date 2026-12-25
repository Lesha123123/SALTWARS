# Deliberately non-repeating silhouettes: hinged casting claw, spring-loaded clamp, wheel gauges.
# Bridge between the first two cassettes. The keep-out rectangles of the artwork start ~50px below and to the right.
# Longest drop goes over the black matte of the hq, never the building silhouette.
def prism_arr(name,pts,z,d,m,b=2):
 a=sum(pts[i][0]*pts[(i+1)%len(pts)][1]-pts[(i+1)%len(pts)][0]*pts[i][1] for i in range(len(pts)))
 return poly(name,pts if a>0 else pts[::-1],z,d,m,b)
prism_arr('service hinge bolted support',[(590,338),(648,328),(680,354),(675,391),(645,413),(611,399),(590,369)],-39,57,face,5)
prism_arr('reinforced cantilever',[(542,362),(586,343),(611,348),(630,364),(658,371),(659,386),(631,391),(594,377),(577,376),(557,397),(548,406),(532,403),(532,393)],18,29,iron,4)
prism_arr('ochre wear plate on clamp lever',[(555,363),(586,352),(602,353),(619,365),(608,370),(588,361),(570,374),(553,380)],47,3,paint,2)
cyl('hinge sleeve',632,368,46,13,9,rus,24);bolt(632,368,55,7)
cyl('flex foot',540,399,20,11,12,rub,20)
# A keyway is aligned with the moving jaw. No glyph sculptures on the hero print.
tube('latch slave line',[(668,355,4),(685,352,3),(704,368,-2),(744,383,-3),(778,394,-12)],4.4,copp,True)
# Right cast clamp: spring stack with helical geometry carried along a slanting hydraulic ram.
ax,ay,bx,by=1182,789,1268,852
tube('spring inner stem',[(ax,ay,16),(bx,by,16)],6,iron)
dx,dy=bx-ax,by-ay;ln=(dx*dx+dy*dy)**.5;nx,ny=-dy/ln,dx/ln
ps=[]
for j in range(161):
 t=j/160;arg=t*2*pi*9;ps.append((ax+t*dx+nx*10*cos(arg),ay+t*dy+ny*10*cos(arg),17+10*sin(arg)))
tube('genuine nine-turn spring',ps,2.7,iron)
for xx,yy in [(ax,ay),(bx,by)]:
 cyl('return spring collar',xx,yy,13,11,11,rus,22);bolt(xx,yy,24,5)
prism_arr('left cast spring foot',[(1163,774),(1174,770),(1191,784),(1193,795),(1186,802),(1179,797),(1164,791)],16,12,face,3)
# A large cast fork and a compressible pad just touching lower right border of the lab screen.
prism_arr('lab cast corner shoe',[(1739,825),(1768,798),(1775,778),(1785,762),(1800,758),(1815,769),(1809,795),(1782,833),(1750,849),(1734,842)],6,30,iron,5)
prism_arr('shoe oxide insert',[(1755,821),(1775,802),(1786,797),(1767,824),(1752,831)],36,3,copp,2)
bolt(1796,776,38,6);bolt(1744,838,36,6)
mount_start=clipping_mark()
# Genuine tucked flex ram at the left. piston, collars and seal do not form another frame.
tube('hydraulic cylinder',[(18,551,2),(23,600,4),(49,648,16)],11,rus,True)
tube('chrome piston shaft',[(49,647,16),(71,684,26)],6,iron);tube('return feed',[(8,545,-4),(2,623,-5),(25,657,-4),(52,661,2)],3.8,copp,True)
for t in [.34,.60,.79]:
 x,y=24+t*25,600+t*48;tube('cast seal bands',[(x-9,y+4,9),(x+8,y-3,10)],4.5,iron)
# Enclosed bridge casting: actual paired tubular reinforcements dipping behind wheel, into background.
for j in range(2):
 off=j*12;tube('bearing feed line',[(1085,274+off,-42),(1136,249+off,-28),(1167,169+off,-21),(1183,119+off,-18),(1211,97+off,-20),(1306,91+off,-27)],5.7,copp if j==0 else rub,True)
mark_static(mount_start)
# Machine-number identification etched on existing equipment is omitted to keep playable data clean.
