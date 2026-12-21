"""Original Contour hulls. Bake clear world sprites, with no side colours/shadows.
Usage: blender -b -t 2 -P art/bake-factions.py -- /tmp/kontur-renders proof
Use "all" for all ordinary and faction-specific kinds; each RGBA cell has same pivot.
"""
import bpy
import math
import sys
from pathlib import Path
from mathutils import Vector

DEST = Path(sys.argv[sys.argv.index('--') + 1])
SET = sys.argv[sys.argv.index('--') + 2] if len(sys.argv) > sys.argv.index('--') + 2 else "proof"
ONLY = set(sys.argv[sys.argv.index('--') + 3:])
DEST.mkdir(parents=True, exist_ok=True)
FACTIONS = ("forge","drift","prism")
PALETTES = {
    "forge": ("#a85230","#da8b50","#30282a","#321f1d","#ffd487"),
    "drift": ("#164675","#36699d","#162535","#0d1d39","#80e8ff"),
    "prism": ("#e6d9d4","#bdb6d2","#39304f","#311c52","#b989ff"),
}
ALL = ("worker","heavy","hq","yard","scout","guard","depot","tower","special0","special1","workerMine","suppressor")
STRUCTURES = ("hq","yard","depot","tower")
SPECIALS={"forge":("bulwark","repairer"),"drift":("guide","interceptor"),"prism":("pulse","observer")}
PROOF=("worker","heavy","hq")


def srgb(h):
    s=[int(h[i:i+2],16)/255 for i in [1,3,5]]
    return tuple([(x/12.92 if x<.04045 else ((x+.055)/1.055)**2.4) for x in s]+[1])


def material(name,color,metal=0.,rough=.34,coat=0.,power=0.):
    m=bpy.data.materials.new(name)
    m.diffuse_color=srgb(color)
    m.use_nodes=True
    p=m.node_tree.nodes.get('Principled BSDF')
    p.inputs['Base Color'].default_value=m.diffuse_color
    p.inputs['Metallic'].default_value=metal
    p.inputs['Roughness'].default_value=rough
    p.inputs['Coat Weight'].default_value=coat
    p.inputs['Emission Color'].default_value=m.diffuse_color
    p.inputs['Emission Strength'].default_value=power
    return m


def attach(o, mat):
    o.data.materials.append(M[mat])
    return o


def bevel(o, width, segments=3, normal=True):
    if width:
        b=o.modifiers.new("Machined radius","BEVEL")
        b.width=width
        b.segments=segments
        b.harden_normals=normal
        b.affect='EDGES'
        if normal:
            n=o.modifiers.new("Surface normals","WEIGHTED_NORMAL")
            n.keep_sharp=True
    return o


def form(name, shape, rings, mat="shell", fillet=.045, smooth=False):
    # CCW local XY outline. Each ring defines height, width scale, length scale
    # and setback. Asymmetric rings form one continuous volume, not plates.
    n=len(shape)
    vertices=[(x*w,y*l+dy,h) for h,w,l,dy in rings for x,y in shape]
    faces=[tuple(range(n-1,-1,-1))]
    for j in range(len(rings)-1):
        for i in range(n):
            a=n*j+i;b=n*j+(i+1)%n
            faces.append((a,b,b+n,a+n))
    faces.append(tuple((len(rings)-1)*n+i for i in range(n)))
    mesh=bpy.data.meshes.new(name)
    mesh.from_pydata(vertices,[],faces)
    mesh.update()
    o=bpy.data.objects.new(name,mesh)
    bpy.context.collection.objects.link(o)
    attach(o,mat)
    if smooth:
        for poly in mesh.polygons:poly.use_smooth=True
    return bevel(o,fillet,segments=5 if smooth else 3,normal=not smooth)


def box(name, pos, dims, mat, fillet=.05, rot=0):
    bpy.ops.mesh.primitive_cube_add(size=1,location=pos, rotation=(0,0,rot))
    o=bpy.context.object
    o.name=name
    o.dimensions=dims
    bpy.ops.object.transform_apply(location=False,rotation=False,scale=True)
    return bevel(attach(o,mat),fillet)


def rod(name, a,b,r,mat, r2=None, fillet=.015, n=20):
    aa,bb=Vector(a),Vector(b)
    v=bb-aa
    bpy.ops.mesh.primitive_cone_add(vertices=n,radius1=r,radius2=r if r2 is None else r2,depth=v.length,location=(aa+bb)/2)
    o=bpy.context.object
    o.name=name
    o.rotation_euler=v.to_track_quat('Z','Y').to_euler()
    return bevel(attach(o,mat),fillet)


def ellipse(name,pos,dims,mat):
    bpy.ops.mesh.primitive_uv_sphere_add(segments=24,ring_count=12,location=pos)
    o=bpy.context.object
    o.name=name
    o.scale=dims
    for p in o.data.polygons:p.use_smooth=True
    return attach(o,mat)


def mirrored(half):
    # XY path from tail centre via right edge up to the nose centre.
    return half+[(-x,y) for x,y in half[-2:0:-1]]


def scaled(shape,w,l):
    return [(x*w,y*l) for x,y in shape]


CAST = mirrored([(0,-.96),(.60,-.96),(.89,-.77),(.91,.54),(.71,.86),(.48,.97),(0,.97)])
CASTWORK = mirrored([(0,-.82),(.62,-.82),(.9,-.60),(.91,.51),(.77,.74),(.43,.88),(0,.88)])
CASTSCOUT = mirrored([(0,-.84),(.53,-.82),(.78,-.56),(.69,.26),(.44,.8),(.20,1.02),(0,1.04)])
CASTGUARD = mirrored([(0,-.89),(.53,-.87),(.89,-.58),(1.,.51),(.82,.83),(.36,.95),(0,.96)])
FLOW = mirrored([(0,-.84),(.38,-.86),(.68,-.68),(.96,-.41),(.84,-.14),(.62,.27),(.40,.66),(.15,.94),(0,1.07)])
FLOWWORK = mirrored([(0,-.82),(.39,-.83),(.69,-.61),(.89,-.11),(.84,.34),(.65,.61),(.39,.8),(0,.91)])
FLOWHEAVY = mirrored([(0,-.82),(.36,-.84),(.70,-.64),(.94,-.35),(.89,.18),(.71,.68),(.49,1.10),(.35,1.18),(.22,.91),(0,.87)])
FLOWSPEED = mirrored([(0,-.83),(.23,-.83),(.49,-.69),(.94,-.46),(.82,-.26),(.47,.02),(.26,.65),(.08,1.08),(0,1.18)])
FLOWGUARD = mirrored([(0,-.82),(.41,-.81),(.78,-.58),(.96,-.19),(.76,.19),(.62,.69),(.36,.96),(0,.98)])
CERAMIC = mirrored([(0,-1.03),(.4,-.92),(.74,-.70),(.89,-.38),(.96,.04),(.89,.46),(.58,.79),(.28,.99),(0,1.03)])
CERAMICWORK = mirrored([(0,-.78),(.53,-.75),(.83,-.44),(.92,-.10),(.84,.4),(.59,.71),(.28,.9),(0,.94)])
CERAMICSPEED = mirrored([(0,-.87),(.38,-.77),(.78,-.51),(.85,-.16),(.60,.24),(.48,.56),(.19,.97),(0,1.12)])
CERAMICGUARD = mirrored([(0,-.92),(.55,-.84),(.87,-.53),(.96,-.05),(.95,.39),(.65,.73),(.28,.9),(0,.92)])


def plank(length, width):
    return scaled(mirrored([(0,-.96),(.72,-.96),(1.,-.66),(1.,.69),(.72,.96),(0,.96)]),width,length)


def track(cx, length=.85, width=.42):
    o=form("Recessed tread",plank(length,width/2),[(.045,.92,.95,0),(.11,1,1,0),(.245,.98,1,0)],"frame",.025)
    o.location.x=cx
    # Only two material faces, no pixel-sized tread noise.
    o=form("Cast side guard",plank(length*.89,width*.54),[(.198,1,1,0),(.28,1,.97,0),(.332,.86,.92,0)],"bevel",.043)
    o.location.x=cx


def barrel(x,y,z,length, collar="frame",tip="accent"):
    rod("Mantlet",(x,y-.11,z),(x,y+.22,z),.14,collar,.13)
    rod("Barrel",(x,y,z),(x,y+length,z),.092,"bevel",.079)
    rod("Dark bore",(x,y+length-.11,z),(x,y+length+.035,z),.107,collar,.097)
    rod("Muzzle aperture",(x,y+length+.025,z),(x,y+length+.041,z),.063,tip,.05,fillet=.006)


def turret(name, shape, width=.48, depth=.53, h=.48, my=-.12, mat="shell"):
    return form(name,scaled(shape,width,depth),[(h-.1,.95,.94,my),(h,1,1,my),(h+.12,.73,.77,my-.03)],mat,.042)


def cast_rover(k):
    if k=="worker":
        for s in (-1,1):track(s*.64,.71,.43)
        form("Copper foreman",scaled(CASTWORK,.82,.87),[(.105,.98,.91,.01),(.27,1,1,0),(.43,.85,.82,-.11),(.51,.68,.55,-.16)],"shell",.078)
        box("Black sealed windscreen",(0,.05,.465),(.50,.25,.13),"well",.054)
        box("Deployed intake",(0,.64,.20),(.66,.39,.19),"frame",.055)
        for s in (-1,1):
            box("Copper loader jaw",(s*.41,.68,.26),(.30,.61,.23),"bevel",.072,rot=-s*.12)
        box("Amber intake",(0,.80,.265),(.35,.15,.062),"accent",.024)
    elif k=="heavy":
        for s in (-1,1):track(s*.77,.86,.52)
        form("Cast siege hull",scaled(CAST,.87,.96),[(.15,1,1,0),(.36,1.02,.98,.01),(.49,.82,.83,-.02)],"shell",.073)
        turret("Wide cast gun cradle",CASTGUARD,.65,.60,.535,-.14)
        box("Full-width siege plough",(0,.72,.24),(1.86,.42,.27),"shell",.11)
        box("Hardened leading edge",(0,.90,.207),(1.69,.13,.158),"bevel",.043)
        for s in (-1,1):
            barrel(s*.26,.08,.56,.87,tip="frame")
        box("Service inset",(0,-.53,.653),(.51,.20,.045),"well",.04)
        box("Ammunition lamp",(0,-.55,.682),(.23,.054,.03),"accent",.017)
    elif k=="suppressor":
        # Mobile emplacement with three low feet, a transverse pressure panel
        # and a dark central well rather than the Taran's two long barrels.
        tripod=mirrored([(0,-.88),(.24,-.91),(.32,-.55),(.78,-.28),(.97,.23),(.80,.58),(.38,.73),(0,.64)])
        form("Three-point armoured base",tripod,[(.06,.92,.93,0),(.18,1,1,0),(.26,.88,.86,0)],"frame",.080)
        for sx in (-1,1):
            box("Swing foot",(sx*.70,.39,.19),(.40,.48,.22),"bevel",.074,-sx*.17)
        box("Trailing stability foot",(0,-.66,.15),(.47,.37,.20),"bevel",.059)
        form("Sintered suppression saddle",scaled(CASTGUARD,.75,.67),[(.18,.74,.88,0),(.39,1,1,0),(.56,.85,.77,-.08)],"shell",.096)
        box("Recessed field aperture",(0,.22,.52),(1.19,.47,.19),"well",.088)
        box("Leading amber telltale",(0,.36,.598),(1.0,.11,.08),"accent",.047)
        box("Brass tension lip",(0,-.29,.544),(.62,.17,.12),"bevel",.057)
    elif k=="scout":
        for s in (-1,1):track(s*.43,.59,.31)
        form("Cast scout",scaled(CASTSCOUT,.74,.92),[(.12,.91,.93,0),(.27,1,1,0),(.41,.70,.74,-.10)],"shell",.086)
        box("Pilot visor",(0,.30,.379),(.37,.21,.115),"well",.058)
        box("Amber marker",(0,.42,.424),(.21,.068,.025),"accent",.021)
    elif k in ("guard","bulwark"):
        for s in (-1,1):track(s*.71,.76,.44)
        form("Cast shield plate",scaled(CASTGUARD,.95,.89),[(.13,1,1,0),(.35,1,1,0),(.50,.80,.88,.04)],"shell",.085)
        if k=="guard":
            turret("Single gun turret",CASTGUARD,.48,.56,.481,-.08)
            barrel(0,.12,.58,.90,tip="frame")
        else:
            box("Forward protective barrier",(0,.66,.42),(1.41,.30,.27),"bevel",.085)
            box("Barrier signal",(0,.788,.49),(.80,.12,.09),"accent",.04)
            box("Recessed cooling port",(0,-.22,.501),(.50,.35,.052),"well",.040)
    else:
        for s in (-1,1):track(s*.62,.70,.43)
        form("Service carrier",scaled(CASTWORK,.84,.83),[(.115,1,1,0),(.30,1,1,0),(.45,.82,.86,-.10)],"shell",.075)
        box("Inlaid service panel",(0,.07,.45),(.74,.67,.10),"well",.084)
        box("Service cross horizontal",(0,.07,.510),(.47,.126,.055),"neutral",.034)
        box("Service cross vertical",(0,.07,.510),(.129,.47,.055),"neutral",.034)


def flow_rover(k):
    shapes={"worker":(FLOWWORK,1,.89),"scout":(FLOWSPEED,.85,.94),"heavy":(FLOWHEAVY,1.03,1),
            "guard":(FLOW,1,.91),"guide":(FLOW,.78,.99),"interceptor":(FLOWSPEED,.97,1.)}
    shape,w,l=shapes[k]
    form("Continuous pressure shell",scaled(shape,w,l),[(.115,.86,.88,-.04),(.205,1,1,0),(.35,.91,.91,.015),(.47,.55,.72,-.025 if k=="worker" else -.12)],"shell",.091,smooth=True)
    if k=="heavy":
        turret("Twin thrust saddle",FLOWGUARD,.72,.68,.46,-.20)
        for s in (-1,1):barrel(s*.28,.14,.53,.73,tip="accent")
        box("Air intake in rear saddle",(0,-.48,.577),(.52,.20,.070),"well",.044)
    elif k=="guard":
        turret("Low single thrust saddle",FLOW,.48,.59,.45,-.08)
        barrel(0,.10,.55,.87,tip="accent")
    elif k=="worker":
        ellipse("Panoramic sensor",(0,.09,.43),(.31,.19,.096),"well")
        box("Crescent loader recess",(0,.70,.27),(.70,.40,.16),"well",.071)
        for s in (-1,1):box("Rounded loader edge",(s*.39,.62,.27),(.22,.51,.18),"bevel",.092,-s*.20)
        box("Cyan loader pilot",(0,.73,.35),(.44,.135,.046),"accent",.033)
    elif k=="guide":
        ellipse("Comms inset",(0,.19,.44),(.24,.43,.115),"well")
        for y in (-.11,.13,.37):box("Path beacon",(0,y,.556),(.30,.10,.039),"accent",.028)
    else:
        ellipse("Canopy",(0,.07,.43),(.26,.37,.11),"well")
        if k=="interceptor":
            for s in (-1,1):barrel(s*.34,.13,.29,.64,tip="accent")
        box("Pilot strip",(0,.37,.493),(.15,.14,.045),"accent",.043)
    for s in (-1,1):
        box("Ion slit",(s*.31,-.62,.39),(.21,.09,.042),"accent",.036,rot=s*.30)


def ceramic_rover(k):
    sh,w,l={"worker":(CERAMICWORK,1,.86),"scout":(CERAMICSPEED,.90,.96),"guard":(CERAMICGUARD,1.,.95),
          "heavy":(CERAMIC,1.03,.96),"pulse":(CERAMICGUARD,1.,.94),"observer":(CERAMICSPEED,.97,.88)}[k]
    form("Ceramic belly",scaled(sh,w,l),[(.105,.83,.83,0),(.22,.95,.91,0),(.30,.85,.86,0)],"frame",.075)
    form("Single sintered outer shell",scaled(sh,w,l),[(.18,.87,.87,-.025),(.30,1,1,0),(.45,.86,.86,-.02),(.54,.55,.60,-.045)],"shell",.105)
    if k=="heavy":
        turret("Armoured two-emitter cavity",CERAMICGUARD,.59,.65,.54,-.11,"well")
        for s in (-1,1):barrel(s*.28,.14,.58,.70,tip="accent")
        ellipse("Violet aperture glass",(0,-.48,.63),(.33,.17,.058),"accent")
    elif k=="guard":
        turret("One shielded emitter",CERAMICGUARD,.47,.55,.50,-.13,"well")
        barrel(0,.12,.58,.78,tip="accent")
    elif k=="worker":
        ellipse("Protective intake glass",(0,-.05,.47),(.33,.25,.11),"well")
        box("Loader recess",(0,.65,.27),(.58,.36,.18),"well",.085)
        for s in (-1,1):box("Ceramic loader jaw",(s*.37,.59,.30),(.27,.49,.25),"shell",.108,-s*.22)
        box("Purple intake pilot",(0,.68,.37),(.36,.14,.048),"accent",.030)
    elif k=="pulse":
        ellipse("Resonator bridge",(0,.02,.49),(.41,.40,.12),"well")
        for s in (-1,1):
            box("Ceramic resonator wing",(s*.46,.42,.42),(.36,.65,.30),"shell",.10,rot=s*.18)
            ellipse("Loaded resonator",(s*.43,.50,.572),(.14,.20,.055),"accent")
    elif k=="observer":
        ellipse("Sensed focal circle",(0,.04,.47),(.46,.47,.15),"well")
        ellipse("Optical violet crown",(0,.06,.584),(.286,.290,.064),"accent")
        ellipse("Iris pupil",(0,.07,.635),(.14,.14,.029),"well")
    else:
        ellipse("Recessed violet canopy",(0,.12,.51),(.32,.43,.105),"well")
        box("Leading optics",(0,.4,.551),(.28,.15,.035),"accent",.043)


def hub_structure(f,k):
    if f=="forge":
        q=scaled(CAST,1.05,.90)
        form("Cast foundation",q,[(.025,.99,.96,0),(.095,1,1,0),(.145,.95,.94,0)],"frame",.046)
        if k=="hq":
            form("Induction command citadel",scaled(CASTGUARD,.99,.82),[(.11,1,1,0),(.36,1,1,0),(.74,.91,.94,.055),(.89,.76,.80,.12)],"shell",.105)
            turret("Inset command bay",CAST,.59,.60,.79,-.08,"well")
            box("Amber glass threshold",(0,-.63,.65),(1.11,.14,.124),"accent",.045)
            box("Command window",(0,-.47,.91),(.78,.28,.065),"well",.073)
            box("Command glazing",(0,-.52,.953),(.57,.118,.044),"accent",.046)
        elif k=="yard":
            form("Casting hall shell",scaled(CASTWORK,1.03,.94),[(.10,1,1,0),(.38,1,1,0),(.66,.91,.95,.07),(.81,.80,.82,.16)],"shell",.087)
            box("Horizontal service door",(0,-.71,.32),(1.41,.29,.48),"well",.068)
            box("Workshop transom",(0,-.75,.58),(1.34,.14,.092),"accent",.033)
            box("Service roof seam",(0,-.12,.796),(1.15,.52,.09),"bevel",.05)
        elif k=="depot":
            form("Single pressure store",scaled(CASTWORK,.91,.87),[(.10,1,1,0),(.34,1,1,0),(.58,.85,.86,.02)],"shell",.088)
            for x in (-.43,.43):
                box("Lock band",(x,.04,.58),(.20,1.21,.13),"bevel",.063)
            box("Store latch",(0,-.49,.56),(.38,.25,.11),"accent",.041)
        else:
            form("Integrated gun post",scaled(CASTGUARD,.62,.61),[(.12,1,1,0),(.39,.92,.95,0),(.80,.68,.75,0),(.98,.74,.82,0)],"shell",.07)
            turret("Cast turret cap",CASTWORK,.69,.59,1.05,-.05)
            barrel(0,.10,1.13,.77,tip="frame")
            box("Post window",(0,-.43,1.03),(.48,.135,.11),"accent",.04)
    elif f=="drift":
        q=scaled(FLOWGUARD,1.13,.96)
        form("Aerodynamic plinth",q,[(.025,.98,.96,0),(.10,1,1,0),(.15,.96,.96,0)],"frame",.061)
        if k=="hq":
            form("Cobalt command wing",scaled(FLOW,1.14,1.03),[(.11,.97,.99,0),(.27,1,1,0),(.49,.90,.94,.02),(.72,.68,.81,.09),(.86,.43,.66,.17)],"shell",.105,smooth=True)
            form("Swept panoramic recess",scaled(FLOWSPEED,.54,.66),[(.60,1,1,-.15),(.80,.85,.81,-.12),(.85,.76,.72,-.10)],"well",.059)
            for s in (-1,1):box("Flush command uplink",(s*.32,-.43,.72),(.13,.56,.042),"accent",.034,rot=-s*.79)
        elif k=="yard":
            form("Swept assembly hangar",scaled(FLOWGUARD,1.11,.96),[(.10,.99,.99,0),(.32,1,1,0),(.51,.93,.95,.06),(.72,.72,.78,.15)],"shell",.092,smooth=True)
            box("Open hangar mouth",(0,-.589,.28),(1.06,.40,.39),"well",.098)
            box("Wide landing strip",(0,-.77,.47),(1.10,.12,.067),"accent",.037)
            box("Upper engine glazing",(0,-.09,.696),(.34,.72,.10),"bevel",.072)
        elif k=="depot":
            form("Streamline container",scaled(FLOWWORK,.95,.94),[(.11,.96,.98,0),(.25,1,1,0),(.43,.92,.86,0),(.59,.61,.59,.012)],"shell",.106,smooth=True)
            for dy in (-.28,.27):box("Capacity band",(0,dy,.55),(.78,.17,.07),"bevel",.072)
            box("Capacity latch",(0,-.42,.563),(.27,.16,.08),"accent",.05)
        else:
            form("Swept aero mast",scaled(FLOWSPEED,.70,.77),[(.09,1,1,0),(.40,.79,.87,0),(.81,.54,.66,.10),(1.01,.57,.69,.17)],"shell",.075)
            turret("Aero gimbal",FLOWGUARD,.48,.55,.98,.16)
            barrel(0,.28,1.10,.65,tip="accent")
            box("Mast pilot",(0,-.15,.87),(.20,.29,.055),"accent",.055)
    else:
        q=scaled(CERAMIC,1.07,.90)
        form("Vitrified plinth",q,[(.024,.97,.96,0),(.096,1,1,0),(.15,.93,.92,0)],"frame",.06)
        if k=="hq":
            form("Sintered command shell",scaled(CERAMIC,1.06,.95),[(.10,.92,.91,0),(.32,1,1,0),(.60,.93,.89,.06),(.86,.68,.72,.105),(.95,.43,.50,.13)],"shell",.11,smooth=True)
            ellipse("Set-in central observatory",(0,-.20,.83),(.46,.48,.15),"well")
            ellipse("Violet command lens",(0,-.21,.95),(.33,.34,.078),"accent")
            ellipse("Dark optical centre",(0,-.20,1.015),(.19,.19,.042),"well")
            box("Violet ingress threshold",(0,-.77,.46),(.73,.15,.15),"accent",.058)
        elif k=="yard":
            form("Vitrified arched shop",scaled(CERAMICGUARD,1.06,.95),[(.11,.96,.97,0),(.32,1,1,0),(.55,.92,.87,.05),(.75,.77,.71,.145),(.84,.61,.59,.17)],"shell",.112)
            box("Violet assembly mouth",(0,-.66,.25),(1.14,.42,.38),"well",.113)
            box("Workshop violet lintel",(0,-.76,.49),(1.06,.10,.11),"accent",.043)
            ellipse("Roof inlay",(0,.03,.795),(.47,.35,.085),"bevel")
        elif k=="depot":
            form("Single lidded cell",scaled(CERAMICGUARD,.96,.85),[(.11,.96,.97,0),(.30,1,1,0),(.51,.92,.84,.02),(.63,.61,.54,.04)],"shell",.12)
            for x in (-.30,.30):
                ellipse("Protected store window",(x,.03,.594),(.19,.32,.073),"well")
                ellipse("Violet window",(x,.04,.653),(.113,.25,.037),"accent")
        else:
            form("Ceramic tower column",scaled(CERAMIC,.69,.70),[(.10,.92,.92,0),(.32,1,1,0),(.51,.63,.64,.06),(.91,.53,.58,.14),(1.04,.55,.63,.19)],"shell",.085)
            turret("Protected optical crown",CERAMIC,.55,.53,1.00,.20,"well")
            ellipse("Optical shield eye",(0,.20,1.14),(.31,.33,.109),"accent")
            ellipse("Optical aperture",(0,.22,1.222),(.15,.16,.046),"well")


def lighting(scene):
    bpy.ops.object.camera_add(location=(0,-4.5,8.85))
    camera=bpy.context.object
    camera.rotation_euler=(Vector((0,0,.20))-camera.location).to_track_quat('-Z','Y').to_euler()
    camera.data.type='ORTHO'
    camera.data.ortho_scale=2.8
    scene.camera=camera
    for xyz,energy,size,color in [((-3.9,3.8,6.0),610,2.4,(1.,.87,.71)),((3.1,-.8,5.2),210,4.,(.60,.76,1.)),((.9,4.2,3.4),335,2.1,(.82,.91,1.))]:
        bpy.ops.object.light_add(type='AREA',location=xyz)
        obj=bpy.context.object
        obj.data.energy=energy
        obj.data.size=size
        obj.data.color=color
        obj.rotation_euler=(-obj.location).to_track_quat('-Z','Y').to_euler()


def setup(faction,mining=False):
    bpy.ops.wm.read_factory_settings(use_empty=True)
    scene=bpy.context.scene
    scene.render.engine='CYCLES'
    scene.cycles.device='CPU'
    scene.cycles.samples=64
    scene.cycles.use_denoising=False
    scene.cycles.max_bounces=4
    scene.cycles.diffuse_bounces=2
    scene.cycles.glossy_bounces=2
    scene.render.threads_mode='FIXED'
    scene.render.threads=2
    scene.render.film_transparent=True
    scene.render.resolution_x=scene.render.resolution_y=160
    scene.render.resolution_percentage=100
    scene.render.image_settings.file_format='PNG'
    scene.render.image_settings.color_mode='RGBA'
    scene.render.image_settings.compression=25
    scene.view_settings.view_transform='AgX'
    scene.view_settings.look='AgX - Medium High Contrast'
    scene.world=bpy.data.worlds.new("Neutral dome")
    scene.world.use_nodes=True
    bg=scene.world.node_tree.nodes.get('Background')
    bg.inputs['Color'].default_value=(.51,.59,.71,1.)
    bg.inputs['Strength'].default_value=.21
    shell,exposed,frame,well,accent=PALETTES[faction]
    metal={"forge":.50,"drift":.40,"prism":.14}[faction]
    rough={"forge":.42,"drift":.27,"prism":.28}[faction]
    global M
    M={"shell":material("Chassis",shell,metal,rough,.18 if faction=="forge" else .31),"bevel":material("Trim",exposed,metal,rough,.28),
       "frame":material("Support",frame,.26,.43),"well":material("Optical cavity",well,.32,.25,.27),
       "accent":material("Active aperture",accent,.12,.28,.22,1.8 if mining else .85),
       "neutral":material("Service insignia","#f0f3db",.09,.32,.05,.15)}
    lighting(scene)
    return scene


def bake(faction,k,index):
    scene=setup(faction,k=="workerMine")
    if k=="workerMine":k="worker"
    if k in STRUCTURES:
        hub_structure(faction,k)
    else:
        {"forge":cast_rover,"drift":flow_rover,"prism":ceramic_rover}[faction](k)
    scene.render.filepath=str(DEST / f"{faction}-{index}-{k}.png")
    bpy.ops.render.render(write_still=True)

if __name__ == '__main__':
    for f in FACTIONS:
        if ONLY and f not in ONLY:continue
        for i,k in enumerate(ALL):
            if SET=="proof" and k not in PROOF:continue
            if SET=="new" and k!="suppressor":continue
            if k=="suppressor" and f!="forge":continue
            if k=="special0":k=SPECIALS[f][0]
            if k=="special1":k=SPECIALS[f][1]
            bake(f,k,i)
