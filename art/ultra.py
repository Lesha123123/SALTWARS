"""Blender 4.2 -b -t 4 -P art/ultra.py -- OUT all"""
import sys, bpy, math
from importlib.machinery import SourceFileLoader
from pathlib import Path
from mathutils import Vector
sys.argv.append('skip-base-loop')
v=SourceFileLoader('shapes',str(Path(__file__).with_name('bake-visual-pass.py'))).load_module()
b=v.b
box,link,ring=v.box,v.link,v.ring
colors={'forge':('#b95225','#ffad54','#ffb54b'),'drift':('#235593','#62cacc','#4cffff'),'prism':('#eee8dd','#ad82ea','#ed83ff'),'bastion':('#63765a','#d7bd75','#e5ff86')}
def prepare(f,blink):
    sc=v.prepare(f,blink)
    sc.render.resolution_x=sc.render.resolution_y=256
    sc.render.threads=4
    sc.cycles.samples=42
    a,t,g=colors[f]
    b.M.update(shell=b.material('Enamel',a,.42,.29,.45),bevel=b.material('Anodised',t,.56,.27,.25),
        frame=b.material('Titanium','#394554',.7,.32),well=b.material('Vents','#101626',.46,.39),
        accent=b.material('Lens',g,.15,.23,.3,4 if blink else 1.65),silver=b.material('Chrome','#c2d0db',.76,.21,.23),
        salt=b.material('Halite','#ffd272',.19,.25,.35,.4),white=b.material('Crystal','#fffbee',.17,.23,.5,.5))
    sc.camera.location=(0,-5.65,8.35)
    sc.camera.rotation_euler=(Vector((0,0,.24))-sc.camera.location).to_track_quat('-Z','Y').to_euler()
    for o in sc.objects:
        if o.type=='LIGHT' and o.location.x<0:o.data.size=1.6
    bpy.ops.object.light_add(type='AREA',location=(1,-4,2))
    o=bpy.context.object
    o.data.energy=155;o.data.size=3;o.data.color=(.67,.82,1)
    o.rotation_euler=(-o.location).to_track_quat('-Z','Y').to_euler()
    return sc

def detail(f,k,sc):
    # Find actual roof planes before attaching hardware to the different hulls.
    bpy.context.view_layer.update()
    dg=bpy.context.evaluated_depsgraph_get()
    roof=[]
    large=k in b.STRUCTURES
    for s in [-1,1]:
        for y in ([-.35,.27] if large else [-.29]):
            for d in ([.65,.53,.42,.29] if large else [.48,.36,.25,.19]):
                x=s*d
                hit,p,n,*_=sc.ray_cast(dg,(x,y,3),(0,0,-1))
                if hit and n.z>.76:
                    roof.append((x,y,p.z,s));break
    for x,y,z,s in roof:
        if large and y>0:
            ring('Armoured fan collar',(x,y,z-.025),.162,.162,.22,.078,'silver')
            b.ellipse('Fan recess',(x,y,z+.016),(.14,.14,.026),'well')
            for j in range(4):box('Cooling impeller',(x,y,z+.044),(.237,.028,.022),'frame',.009,j*math.pi/4)
            b.ellipse('Hub',(x,y,z+.066),(.043,.043,.023),'accent')
        else:
            box('Louver seat',(x,y,z),(.23,.36,.095),'well',.026)
            for i in range(4):box('Louver',(x,y-.105+.072*i,z+.05),(.186,.037,.036),'silver' if i==3 else 'frame',.009)
            box('Running lamp',(x,y-.15,z+.061),(.156,.044,.024),'accent',.008)
    def top(x,y):
        hit,p,*_=sc.ray_cast(dg,(x,y,3),(0,0,-1))
        return p.z if hit else 0
    if k in ('hq','worker','scout','heavy','guard','guide','repairer','interceptor','observer','bulwark','shield','suppressor'):
        x,y=(0,-.045) if k=='hq' else (0,-.18)
        z=top(x,y)
        if z>.1:
            if k=='hq':
                ring('Command deck',(x,y,z-.05),.41,.41,.19,.15,'silver')
                b.ellipse('Glazed canopy',(x,y,z+.035),(.34,.34,.155),'well')
                ring('Guide light',(x,y,z+.12),.256,.256,.14,.044,'accent')
                b.ellipse('Reactor',(x,y,z+.174),(.126,.126,.05),'accent')
            else:
                box('Cockpit rim',(x,y,z),(.39,.39,.148),'bevel',.054)
                box('Cockpit',(x,y,z+.066),(.32,.33,.13),'well',.052)
                box('Gunsight',(x,y+.089,z+.134),(.244,.061,.036),'accent',.014)
    if k=='worker':
        for s in [-1,1]:
            link('Hydraulic ram',(s*.49,.14,.33),(s*.42,.75,.41),.072,'silver')
            box('Bucket tooth',(s*.39,.82,.39),(.15,.43,.2),'bevel',.04,s*.24)
            box('Loading beacon',(s*.39,.8,.50),(.105,.18,.04),'accent',.016,s*.24)
        box('Bucket brace',(0,.52,.33),(.86,.13,.11),'frame',.023)
    if k in ('tower','hq'):
        x,y,z,s=max(roof,key=lambda a:a[2]) if roof else (0,0,.8,1)
        link('Radio stalk',(x+.1,y,z),(x+.1,y,z+.44),.029,'silver')
        b.ellipse('Radio lamp',(x+.1,y,z+.44),(.064,.064,.06),'accent')
    if k=='yard':
        for s in [-1,1]:
            for i in range(3):box('Hazard marking',(s*.47,-.61+.106*i,.24),(.22,.064,.05),'salt',.009,s*.45)

def neutral(k):
    if k=='salt':
        b.ellipse('Basalt',(0,0,.04),(1.02,.8,.18),'frame')
        for i,(x,y,h,r) in enumerate([(0,.14,1.14,.55),(-.58,.04,.69,.36),(.58,.14,.78,.38),(.31,-.42,.51,.34),(-.32,-.48,.45,.28),(.06,-.6,.27,.21)]):
            o=box('Halite',(x,y,h*.44),(r*1.23,r,h),'white' if i in (2,4) else 'salt',.035,i*.72)
            o.rotation_euler.x=.25;o.rotation_euler.y=x*.83-.14
    else:
        for i in range(8):
            a=i*math.pi/4
            box('Pier',(.76*math.cos(a),.76*math.sin(a),.15),(.55,.53,.32),'frame',.06,a)
        ring('Outer rim',(0,0,.27),.94,.94,.13,.09,'silver')
        ring('Antenna',(0,0,.28),.59,.59,.22,.12,'bevel')
        for s in [-1,1]:link('Mast',(s*.41,0,.15),(s*.10,0,1.57),.107,'silver')
        link('Signal core',(0,0,.22),(0,0,1.79),.09,'accent')
        ring('Signal cap',(0,0,1.48),.29,.29,.29,.14,'frame')
def save(sc,name):
    sc.render.filepath=str(b.DEST/(name+'.png'))
    bpy.ops.render.render(write_still=True)
for f in v.SPECIALS:
    for i,role in enumerate(v.SLOTS):
        k=v.SPECIALS[f][int(role[-1])] if role.startswith('special') else role
        if k=='suppressor' and f!='forge':continue
        sc=prepare(f,i==10)
        if i==10:k='worker'
        if k in b.STRUCTURES:v.structure(f,k)
        else:getattr(v,f)(k)
        detail(f,k,sc)
        save(sc,f'{f}-{i}-{k}')
for i,k in enumerate(['salt','relay']):
    sc=prepare('forge',False)
    neutral(k)
    save(sc,f'neutral-{i}-{k}')
