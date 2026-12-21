"""Original Dams geometry. Orthographic transparent material modules, not a map.
blender -b -t 2 -P art/bake-dams-cast.py -- OUTPUT_DIRECTORY
Geometry, shutters and contact shadows live inside one blocked row when used.
"""
import bpy
from mathutils import Vector
from pathlib import Path
import math,sys

ARGS=sys.argv[sys.argv.index('--')+1:]
OUT=Path(ARGS[0]).resolve()
ONLY=set(ARGS[1:])
OUT.mkdir(parents=True,exist_ok=True)
def colors(hexcode):
    return tuple(((x/255+0.055)/1.055)**2.4 if x>10 else x/255/12.92 for x in bytes.fromhex(hexcode))+(1.,)

def mat(name,low,high,rough,scale,bump,metal=0,streak=False):
    m=bpy.data.materials.new(name); m.use_nodes=True
    n=m.node_tree.nodes;l=m.node_tree.links; p=n.get('Principled BSDF')
    p.inputs['Metallic'].default_value=metal
    p.inputs['Roughness'].default_value=rough
    pc=n.new('ShaderNodeTexCoord')
    source=pc.outputs['Object']
    if streak:
        vector=n.new('ShaderNodeVectorMath');vector.operation='MULTIPLY'
        l.new(source,vector.inputs[0]);vector.inputs[1].default_value=(1.9,.62,.5)
        source=vector.outputs[0]
    noise=n.new('ShaderNodeTexNoise')
    l.new(source,noise.inputs['Vector'])
    noise.inputs['Scale'].default_value=scale
    noise.inputs['Detail'].default_value=3.7
    noise.inputs['Roughness'].default_value=.7
    ch=n.new('ShaderNodeValToRGB')
    ch.color_ramp.elements[0].position=.26;ch.color_ramp.elements[0].color=colors(low)
    ch.color_ramp.elements[1].position=.75;ch.color_ramp.elements[1].color=colors(high)
    l.new(noise.outputs['Fac'],ch.inputs[0]);l.new(ch.outputs['Color'],p.inputs['Base Color'])
    fine=n.new('ShaderNodeTexNoise');l.new(pc.outputs['Object'],fine.inputs['Vector'])
    fine.inputs['Scale'].default_value=31
    fine.inputs['Detail'].default_value=2.8
    bm=n.new('ShaderNodeBump');bm.inputs['Strength'].default_value=bump
    bm.inputs['Distance'].default_value=.036
    l.new(fine.outputs['Fac'],bm.inputs['Height']);l.new(bm.outputs['Normal'],p.inputs['Normal'])
    return m

def box(name,at,size,material,fillet=.016,shear=0):
    x,y,z=at; a,b,c=(t/2 for t in size)
    v=[(x+i*a,y+j*b+(shear if k else 0),z+(c if k else -c))
       for k in (0,1) for i,j in ((-1,-1),(1,-1),(1,1),(-1,1))]
    f=[(3,2,1,0),(4,5,6,7),(0,1,5,4),(1,2,6,5),(2,3,7,6),(3,0,4,7)]
    mesh=bpy.data.meshes.new(name);mesh.from_pydata(v,[],f);mesh.update()
    o=bpy.data.objects.new(name,mesh);bpy.context.collection.objects.link(o)
    if material:o.data.materials.append(material)
    if fillet:
        mod=o.modifiers.new('soft cast arrises','BEVEL');mod.width=fillet;mod.segments=3
        mod=o.modifiers.new('weighted face normals','WEIGHTED_NORMAL');mod.keep_sharp=True
    return o

def cylinder(name,x,y,z,r,depth,material):
    bpy.ops.mesh.primitive_cylinder_add(vertices=16,radius=r,depth=depth,location=(x,y,z))
    o=bpy.context.object;o.name=name;o.data.materials.append(material)
    return o

def light(name,location,energy,size,color):
    data=bpy.data.lights.new(name,'AREA');data.energy=energy;data.shape='DISK';data.size=size;data.color=color
    o=bpy.data.objects.new(name,data);bpy.context.collection.objects.link(o);o.location=location
    o.rotation_euler=(-Vector(location)).to_track_quat('-Z','Y').to_euler()

def stage(w,h):
    bpy.ops.wm.read_factory_settings(use_empty=True)
    sc=bpy.context.scene;sc.render.engine='CYCLES';sc.cycles.device='CPU'
    sc.cycles.samples=48;sc.cycles.use_denoising=False
    sc.cycles.diffuse_bounces=3;sc.cycles.glossy_bounces=2
    sc.render.threads_mode='FIXED';sc.render.threads=2
    sc.render.resolution_x=w*128;sc.render.resolution_y=h*128;sc.render.resolution_percentage=100
    sc.render.film_transparent=True;sc.render.image_settings.file_format='PNG';sc.render.image_settings.color_mode='RGBA'
    sc.view_settings.view_transform='AgX';sc.view_settings.look='AgX - Medium High Contrast'
    sc.view_settings.exposure=.09
    sc.world=bpy.data.worlds.new('overcast basin fill');sc.world.use_nodes=True
    sc.world.node_tree.nodes['Background'].inputs[0].default_value=(.40,.49,.54,1)
    sc.world.node_tree.nodes['Background'].inputs[1].default_value=.56
    camera=bpy.data.cameras.new('orthographic straight-down UV');co=bpy.data.objects.new('UV camera',camera)
    bpy.context.collection.objects.link(co);co.location=(0,0,13);co.rotation_euler=(0,0,0)
    camera.type='ORTHO';camera.sensor_fit='HORIZONTAL';camera.ortho_scale=w;sc.camera=co
    light('large warm sky opening',(-3.7,4.8,7.6),755,6.0,(1.,.923,.81))
    light('broad blue reflected daylight',(3.8,-5.2,5.6),186,5.2,(.74,.91,1.))
    p=box('baked shadow catcher',(0,0,-.062),(w+6,h+5,.10),None,0)
    p.is_shadow_catcher=True
    return {
      'cast':mat('weathered cast limestone concrete','747267','b2ae9b',.80,2.9,.24,streak=True),
      'cap':mat('pale upper concrete with pores','8c8875','c5bd9e',.78,5.3,.19),
      'base':mat('water-darkened foot','494e46','727366',.88,4.3,.30,streak=True),
      'slot':mat('damp iron in recess','263333','4f5d57',.59,7,.24,.61),
      'rail':mat('oxidised galvanised edge','3a443d','6f7770',.50,11,.15,.72),
      'oxide':mat('weathered ferrous stains','48433a','88634d',.89,7,.31,.43)
    }

def wall(sign,M):
    # Broad real slabs with one top face, sloping fascia and contact.
    for i in range(4):
        x=-1.5+i
        box('tide-stained retaining foundation',(x,-sign*.054,.074),(.99,.88,.154),M['base'],.021)
        box('battered cast face',(x,-sign*.087,.226),(.966,.65,.303),M['cast'],.047,-sign*.095)
        box('coping slab seam',(x,-sign*.23,.405),(.977,.345,.096),M['cap'],.017)
        if i in (0,3):
            box('cast end reinforcement',(x+(.34 if i==0 else -.31),sign*.087,.210),(.13,.41,.234),M['base'],.019,-sign*.064)

def gate(sign,M,south):
    # Same span; straight shutter recesses or tapered drainage slots.
    for i in range(6):
        x=i-2.5
        box('massive dark lower footing',(x,-sign*.035,.081),(.993,.875,.165),M['base'],.024)
        if i in (0,5):
            box('sloped abutment',(x,-sign*.083,.237),(.960,.62,.33),M['cast'],.046,-sign*.092)
            box('coping with a clear cement edge',(x,-sign*.215,.429),(.965,.34,.091),M['cap'],.024)
            continue
        box('hollow gate floor',(x,sign*.031,.181),(.928,.63,.055),M['slot'],.028,-sign*.03)
        if south:
            for k in (-1,1):
                o=box('angled concrete chute shoulder',(x+.35*k,-sign*.016,.243),(.21,.61,.260),M['cast'],.023)
                # a real taper, not a painted arrow
                for v in o.data.vertices:
                    if v.co.y*sign>.08:v.co.x-=k*.07
            box('grate drain under the chute',(x,sign*.17,.210),(.61,.17,.041),M['rail'],.012)
            for off in (-.20,-.11,-.02,.07,.16):
                box('dark span of bar recess',(x+off,sign*.17,.231),(.025,.16,.018),M['slot'],.004)
        else:
            for k in (-1,1):
                box('straight shutter upright',(x+.36*k,sign*.043,.255),(.152,.61,.30),M['cast'],.027,-sign*.07)
            box('weathered sluice shutter',(x,sign*.008,.226),(.53,.31,.081),M['slot'],.012)
            for off in (-.12,0,.115):
                box('single pressed web',(x+off,sign*.018,.270),(.055,.27,.053),M['rail'],.007)
        box('continuous aged header',(x,-sign*.224,.396),(.972,.32,.126),M['cap'],.019)
        box('old iron join',(x+.38,sign*.020,.208),(.073,.34,.053),M['oxide'],.018)
        for side in (-1,1):
            cylinder('cast pin without emissive light',x+.382*side,-sign*.207,.462,.037,.036,M['rail'])

def deck(sign,M):
    for i in range(5):
        y=i-2
        corner=.79 if i in (0,4) else .91
        box('side bank retaining shelf',(-sign*.054,y,.072),(.875,corner,.145),M['base'],.037)
        box('sloped upper work deck',(-sign*.107,y,.216),(.63,corner-.050,.241),M['cast'],.050)
        box('pale worn balcony cap',(-sign*.180,y,.354),(.46,corner-.012,.085),M['cap'],.028)
        box('contact-cut facing recess',(sign*.112,y,.140),(.105,corner-.032,.104),M['base'],.018)
        if i in (0,2,4):
            box('recessed grating at deck edge',(-sign*.18,y,.400),(.30,.23,.028),M['rail'],.016)
            for dx in (-.075,0,.075):
                box('dark cast grating span',(-sign*.18+dx,y,.416),(.023,.21,.015),M['slot'],.006)

for n,w,h in [('north',6,1),('south',6,1),('wall-n',4,1),('wall-s',4,1),('deck-w',1,5),('deck-e',1,5)]:
    if ONLY and n not in ONLY:continue
    m=stage(w,h)
    if n in ('south','wall-s'):
        # At the south rim the wide vertical face is wet, while the horizontal
        # coping remains pale. Same meshes/poses/lights and silhouette.
        m['cast']=mat('dark saturated concrete fascia','252f2c','4a5148',.80,2.9,.24,streak=True)
        m['base']=mat('wet lower retaining plinth','343d37','575b4e',.88,4.3,.30,streak=True)
    if n in ('north','south'):gate(1 if n=='north' else -1,m,n=='south')
    elif n.startswith('wall'):wall(1 if n.endswith('-n') else -1,m)
    else:deck(1 if n.endswith('-w') else -1,m)
    sc=bpy.context.scene;sc.render.filepath=str(OUT/(n+'.png'))
    bpy.ops.render.render(write_still=True)
