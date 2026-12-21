"""Contour four-family shape pass. Original low-poly geometry baked only offline.

Blender: -b -t 2 -P art/bake-visual-pass.py -- DEST [proof|all] [family ...].
The old mathematical camera, projection, transparent 2.8-unit cell and pivot
remain unchanged. These volumes are drawings, not gameplay shapes.
"""
from importlib.machinery import SourceFileLoader
from pathlib import Path
from mathutils import Vector
import bpy
import math

b = SourceFileLoader('contour_camera25', str(Path(__file__).with_name('bake-factions.py'))).load_module()
SLOTS = (
    'worker', 'heavy', 'hq', 'yard', 'scout', 'guard', 'depot', 'tower',
    'special0', 'special1', 'workerMine', 'suppressor',
)
SPECIALS = {'forge': ('bulwark','repairer'), 'drift': ('guide','interceptor'),
            'prism': ('pulse','observer'), 'bastion': ('shield','bastion_pair')}
PAINT = {
    'forge': ('#a35e3c','#ce916d','#342a25','#33201a','#f5b574',.32,.47),
    'drift': ('#375d73','#79aaa8','#1a303d','#172a3b','#a1dcdf',.48,.36),
    'prism': ('#e0dcd2','#ad9db9','#4f3a68','#2e223d','#d0a1f0',.15,.42),
    'bastion': ('#828b77','#b2af82','#344542','#29403b','#d8d6a1',.31,.52),
}
CAST = [(-.73,-.80),(.73,-.80),(.91,-.56),(.83,.47),(.68,.63),
        (.63,.83),(-.63,.83),(-.68,.63),(-.83,.47),(-.91,-.56)]
DASH = [(-.16,-.88),(.20,-.88),(.30,-.41),(.29,.32),
        (.11,1.05),(0,1.16),(-.15,.93),(-.29,.32),(-.32,-.39)]
POD = [(-.37,-.50),(.21,-.55),(.39,-.37),(.41,.33),
       (.22,.55),(-.24,.52),(-.40,.31)]
POST = [(-.26,-.78),(.15,-.78),(.25,-.57),(.25,.60),
        (.12,.80),(-.17,.78),(-.28,.47),(-.28,-.51)]

def box(name, where, dims, mat='frame', radius=.04, turn=0):
    return b.box(name,where,dims,mat,radius,turn)

def part(name, shape, w=1., l=1., h=.48, z=.05, mat='shell', where=(0,0), turn=0):
    area=sum(ax*by-bx*ay for (ax,ay),(bx,by) in zip(shape,shape[1:]+shape[:1]))
    if area<0: shape=list(reversed(shape))
    o=b.form(name,b.scaled(shape,w,l),
      [(z,.89,.88,0),(z+.065,1,1,0),(h-.065,.96,.97,-.015),(h,.78,.84,-.055)],
      mat,.043)
    o.location.x,o.location.y=where
    o.rotation_euler.z=turn
    return o

def link(name,a,c,w=.075,mat='frame'):
    return b.rod(name,a,c,w,mat,fillet=.015,n=12)

def ring(name, centre, rx, ry, outer=.08, depth=.11, mat='shell'):
    n=24
    v=[]
    x,y,z=centre
    for h,r in [(z,1),(z+depth,.96),(z+depth,1-outer),(z,1-outer)]:
        for i in range(n):
            q=i*math.tau/n
            v.append((x+math.cos(q)*rx*r,y+math.sin(q)*ry*r,h))
    faces=[]
    for j in range(4):
        for i in range(n):
            k=(i+1)%n
            faces.append((j*n+i,j*n+k,((j+1)%4)*n+k,((j+1)%4)*n+i))
    mesh=bpy.data.meshes.new(name)
    mesh.from_pydata(v,[],faces)
    mesh.update()
    o=bpy.data.objects.new(name,mesh)
    bpy.context.collection.objects.link(o)
    return b.bevel(b.attach(o,mat),.013,2,False)

def optic(x,y,z,r,accent=True):
    b.ellipse('Recessed face',(x,y,z),(r,r,.055),'well')
    b.ellipse('Inset optical facet',(x-.02,y+.014,z+.055),(.64*r,.59*r,.037),'accent' if accent else 'bevel')
    b.ellipse('Dark optical axis',(x+.022,y+.015,z+.091),(.27*r,.25*r,.017),'well')

def forge(k):
    w,l={'worker':(.91,.81),'scout':(.57,.76),'guard':(1.01,.83),
         'heavy':(1.07,.88),'repairer':(.84,.78),'bulwark':(1.01,.74),
         'suppressor':(.95,.86)}[k]
    for s in (-1,1):
        box('Black mould rail',(s*(.78 if k=='heavy' else .646)*w,-.07,.148 if k=='heavy' else .11),(.49*w,1.72*l if k=='heavy' else 1.50*l,.24 if k=='heavy' else .16),'frame',.067)
        box('Ground face of rail',(s*.690*w,-.12,.22),(.33*w,.87*l,.10),'bevel',.035)
    part('Continuous thick mould',CAST,w,l,.48 if k!='heavy' else .57,.08)
    box('Sunken old oil channel',(0,-.31,.49),(.49*w,.37*l,.049),'well',.044)
    if k=='worker':
        for s in (-1,1):
            box('Cast rectangular lifting root',(s*.58,.53,.25),(.30,.54,.21),'shell',.061)
            box('Half of the physical fork',(s*.47,.80,.26),(.28,.44,.18),'bevel',.046)
        box('Short warm service seam',(0,.058,.491),(.55,.082,.04),'accent',.022)
    elif k=='scout':
        box('Embedded range visor',(0,.32,.48),(.36,.18,.066),'well',.05)
        box('Two edges visible as one thin eye',(0,.37,.524),(.27,.08,.047),'bevel',.02)
    elif k=='guard':
        box('Single block supporting the forward housing',(0,.18,.49),(.48,.53,.22),'frame',.062)
        link('Long lone forward profile',(0,.25,.59),(0,1.16,.59),.107,'shell')
        link('Lighter terminal face',(0,.92,.59),(0,1.13,.59),.112,'bevel')
    elif k=='heavy':
        # Thick stepped foundry dozer. Only this family has a continuous
        # horizontal upper lip above a broad lower tooth.
        box('Cast upper tier',(0,.58,.445),(1.92,.27,.23),'shell',.057)
        box('Continuous lower scraper',(0,.89,.225),(2.03,.38,.25),'frame',.044)
        box('Wide stepped lip above the lower tooth',(0,.845,.361),(1.78,.25,.12),'bevel',.033)
        for s in (-1,1):
            box('Side tier of the plough',(s*.72,.63,.35),(.36,.52,.28),'shell',.052)
    elif k=='bulwark':
        box('Small chassis-length solid deflector',(0,.47,.45),(1.62,.28,.36),'bevel',.07)
        box('Visible whole deflector lip',(0,.62,.555),(1.43,.058,.066),'accent',.017)
    elif k=='repairer':
        # A broad fork-like open service frame at the back instead of a barrel.
        for s in (-1,1):
            box('Raised service jaw',(s*.36,-.12,.55),(.19,.64,.14),'bevel',.044,s*.20)
        box('Short crossbar of the service fork',(0,.18,.54),(.81,.16,.12),'accent',.036)
    elif k=='suppressor':
        box('Recoil platform crossing the base',(0,.18,.46),(1.72,.56,.14),'frame',.055)
        for s in (-1,1):
            box('Splayed outward foot',(s*.66,.35,.14),(.32,.72,.26),'bevel',.054,-s*.38)
        box('Third tail support',(0,-.68,.16),(.46,.54,.22),'bevel',.05)
        link('Long squared forward beam',(0,.14,.57),(0,1.16,.57),.091,'shell')

def drift(k):
    wide,long={'worker':(.84,.83),'scout':(.52,.88),'guard':(1.04,.86),
               'heavy':(1.,.84),'guide':(.88,.90),'interceptor':(.92,.88)}[k]
    def wing(s,w=1.,short=1.):
        v=[(.18,.33),(.40,.17),(.57,-.17),(.97,-.75),
           (.91,-.88),(.63,-.84),(.31,-.56),(.19,-.46)]
        if s<0:v=[(-x,y) for x,y in reversed(v)]
        return part('Detached swept skid',v,wide*w,long*short,.236,.048,'shell')
    if k=='heavy':
        # Wide divided V: two low forward plough halves, connected aft only.
        for s in (-1,1):
            v=[(.18,-.34),(.72,-.69),(1.01,-.45),(.86,.44),(.46,1.01),(.29,.91),(.43,.25),(.30,-.02)]
            if s<0:v=[(-x,y) for x,y in reversed(v)]
            part('Separated V-cheek plate',v,1,1,.343,.055,'shell')
            link('Exposed low leading edge',(s*.44,.84,.26),(s*.82,.39,.28),.085,'bevel')
        box('Back bridge behind the V opening',(0,-.38,.16),(.94,.29,.16),'frame',.037)
        return
    for s in (-1,1):
        wing(s)
        link('Discontinuous bright skid ridge',(s*.38*wide,-.26*long,.19),(s*.77*wide,-.64*long,.20),.043,'bevel')
    part('One elongated low directional spar',DASH,1 if k!='guard' else 1.25,long,.318,.048)
    if k=='worker':
        for s in (-1,1):
            box('Short separated loader tine',(s*.43,.67,.18),(.24,.67,.19),'bevel',.032,s*.14)
        box('Load seam behind the gap',(0,.037,.328),(.30,.081,.04),'accent',.026)
    elif k=='scout':
        box('Embedded narrow visor',(0,.44,.302),(.19,.26,.055),'bevel',.02)
    elif k=='guard':
        box('Wide low shoulders',(0,.28,.225),(1.19,.36,.22),'frame',.053)
        link('One isolated long striking profile',(0,.39,.30),(0,1.23,.30),.072,'bevel')
    elif k=='guide':
        for s in (-1,1):
            link('Separate conductance rails',(s*.50,.62,.18),(s*.79,-.63,.22),.089,'bevel')
        box('Cold locating seam',(0,-.23,.319),(.23,.16,.04),'accent',.029)
    else:
        for s in (-1,1):
            box('Short twin forward forks',(s*.37,.62,.22),(.19,.59,.17),'frame',.026,s*.16)
            box('Bright fork tip',(s*.40,.83,.24),(.13,.14,.075),'bevel',.025)
        box('Split-nose bridge',(0,-.12,.318),(.42,.11,.046),'bevel',.018)

def prism(k):
    w,dx,l,z={'worker':(.83,.55,.83,.36),'scout':(.60,.38,.84,.31),
              'guard':(1.04,.66,.89,.41),'heavy':(1.14,.57,1.0,.44),
              'pulse':(.84,.58,.89,.36),'observer':(.72,.60,.76,.35)}[k]
    for s in (-1,1):
        y=.12*s
        # Wide real diagonal aperture: two full mesh islands with air
        # between them; bridge runs past the tail, never under glazing.
        small=.84 if k=='heavy' and s>0 else .72 if s>0 else 1.0
        part('Facet around optical unit',POD,w*small,l*small,z*small,.065,'shell',(s*dx,y),s*(-.24 if k=='heavy' else .25))
        optic(s*dx,y-.035,z*small-.018,small*(.18 if k=='scout' else .235),True)
    link('Short hinge at back of paired pods',(-dx,-.26,.15),(-.29,-.44,.27),.075,'frame')
    link('Offset exposed cross-bridge',(-.29,-.44,.27),(.51,-.31,.23),.105,'bevel')
    if k=='worker':
        for s in (-1,1):
            box('Short separate flat tool toe',(s*.54,.64,.21),(.28,.42,.17),'bevel',.039,s*.18)
    elif k=='scout':
        box('Short sensor nose, not a projecting barrel',(0,.37,.23),(.21,.40,.15),'frame',.047)
        optic(0,.54,.30,.103,True)
    elif k=='guard':
        box('Small hanger behind the aperture',(0,-.14,.233),(.29,.44,.15),'frame',.045)
        link('Single extended narrow optical profile',(0,-.06,.34),(0,1.16,.34),.079,'frame')
        link('Pale isolated terminal vane',(0,.70,.34),(0,1.15,.34),.087,'bevel')
    elif k=='heavy':
        for s in (-1,1):
            box('Independent blunt end cap',(s*.57,.55+.10*s,.25),(.58 if s<0 else .47,.28,.26),'bevel',.063,s*.11)
    elif k=='pulse':
        for s in (-1,1):
            optic(s*.49,.51,.42,.255,True)
    elif k=='observer':
        ring('Tall optical instrument, with empty bore',(0,.28,.27),.48,.50,.35,.18)
        ring('Outer lens rim, still open',(0,.28,.42),.46,.48,.27,.06,'bevel')

def bastion(k):
    if k=='bastion_pair':
        for role, offset in [('shield',(-.49,.18)),('guard',(.51,-.16))]:
            before=set(bpy.context.scene.objects)
            bastion(role)
            for o in set(bpy.context.scene.objects)-before:
                if o.type!='MESH':continue
                o.location=o.location*.57+Vector((offset[0],offset[1],0))
                o.scale*=.57
        return
    wide,l={'worker':(.83,.86),'scout':(.49,.82),'guard':(.88,.83),'heavy':(.97,.88),'shield':(1.05,.83)}[k]
    for s in (-1,1):
        part('Load bearing open outrigger',POST,.94,l,.422,.072,'frame',(s*.65*wide,-.06))
        box('Flat weathered leg face',(s*.64*wide,-.06,.388),(.32,.94*l,.12),'shell',.04)
        box('One pale lateral edge',(s*.72*wide,-.18,.449),(.077,.60*l,.048),'bevel',.025)
    box('Transverse girder — open behind',(0,.235,.276),((1.34 if k=='scout' else 1.47)*wide,.24 if k=='scout' else .36,.24),'shell',.065)
    box('Light on the top of the girder',(0,.295,.405),((1.13 if k=='scout' else 1.30)*wide,.073,.067),'bevel',.022)
    if k=='worker':
        for s in (-1,1):
            box('Separate short grapple',(s*.48,.72,.18),(.25,.60,.17),'bevel',.045,-s*.15)
    elif k=='scout':
        box('Low built-in detector housing',(0,.43,.225),(.30,.43,.17),'frame',.047)
        optic(0,.54,.29,.11,False)
    elif k=='guard':
        box('Narrow central mount',(0,.32,.413),(.39,.38,.17),'frame',.05)
        link('Exactly one axial forward shaft',(0,.42,.49),(0,1.18,.49),.093,'shell')
        link('Pale tip separate from shield structure',(0,.88,.49),(0,1.11,.49),.100,'bevel')
    elif k=='heavy':
        # Somewhat narrower than the shield, distinctly lower and blunt.
        box('Short low paired bevel of the plough',(0,.69,.183),(1.49,.35,.23),'frame',.055)
        for s in (-1,1):
            box('Two squat lower teeth',(s*.34,.82,.18),(.64,.21,.17),'bevel',.040,s*.09)
    elif k=='shield':
        box('Single broad tall panel',(0,.62,.479),(2.13,.38,.45),'shell',.059)
        box('Unbroken readable edge all the way across',(0,.748,.554),(2.02,.149,.13),'bevel',.028)

def structure(f,k):
    # Stationary shapes carry the same manufacturing traits, but keep
    # distinct functional footprints: hub/dock/stock/mast.
    if f=='forge':
        part('Cast concrete feet',CAST,1.1,1.04,.18,.035,'frame')
        if k=='hq':
            part('Heavy gate block',CAST,1.02,.81,.65,.12)
            for s in (-1,1):
                box('Square outside casting',(s*.71,.10,.52),(.52,1.36,.78),'shell',.077)
                box('Pale top riser',(s*.71,.10,.91),(.40,.85,.11),'bevel',.040)
            box('Dark arch inset',(0,-.54,.395),(.88,.35,.37),'well',.067)
        elif k=='yard':
            for s in (-1,1):
                box('Heavy side of fabrication dock',(s*.68,.04,.40),(.43,1.49,.60),'shell',.075)
            box('Shop header behind the bed',(0,.68,.48),(1.55,.42,.43),'bevel',.06)
            box('Uncovered deep work bed',(0,-.14,.206),(.89,1.04,.125),'well',.023)
        elif k=='depot':
            for x,y in [(-.37,-.42),(.37,-.42),(-.37,.28),(.37,.28)]:
                box('Four separate lidded bins',(x,y,.36),(.61,.51,.47),'shell',.066)
                box('Square light seal',(x,y,.603),(.35,.31,.052),'bevel',.025)
        else:
            part('Short tapering field mast',CAST,.44,.53,.77,.14)
            link('Tall support vanes',(0,-.13,.49),(0,.16,1.04),.09,'frame')
            box('Angled head above base',(0,.04,.94),(.56,.48,.24),'bevel',.059)
    elif f=='drift':
        part('Long directional platform',DASH,2.67,1.0,.19,.032,'frame')
        for s in (-1,1):
            box('Low slanted strand',(s*.65,-.06,.19),(.37,1.43,.19),'shell',.046,s*.16)
        if k=='hq':
            part('Single stretched low exchange',DASH,2.48,1.10,.69,.14)
            link('Long bright leading ridge',(0,-.48,.66),(0,.61,.74),.064,'bevel')
        elif k=='yard':
            for s in (-1,1): box('Separate assembly pier',(s*.63,-.02,.39),(.41,1.43,.51),'shell',.068,s*.13)
            box('Canted narrow tram deck',(0,.42,.43),(1.34,.33,.29),'bevel',.051)
        elif k=='depot':
            for i in (-1,0,1):box('Narrow aligned load cask',(i*.48,-i*.11,.30),(.32,.96,.38),'shell',.073,.24)
        else:
            link('Low leaning mast',(0,-.37,.18),(0,.39,.95),.155,'shell')
            box('Short arrowhead roof',(0,.36,.83),(.61,.51,.18),'bevel',.067,.30)
    elif f=='prism':
        for s in (-1,1):
            off=s*.15
            part('Separated hexagonal plinth',POD,1.37,1.30,.18,.032,'frame',(s*.57,off))
            if k in ('hq','yard'):
                part('Two separate aperture structures',POD,1.37,1.13,.82 if k=='hq' else .55,.14,'shell',(s*.59,off))
                optic(s*.59,off,.83 if k=='hq' else .57,.24)
            if k=='depot':
                for y in (-.25,.30):
                    part('Separate faceted stock cases',POD,.75,.60,.49,.12,'shell',(s*.50,y+off))
        link('Bridge offset from long opening',(-.60,-.35,.27),(.60,-.29,.33),.104,'frame')
        if k=='tower':
            for s in (-1,1): link('Two separated side braces',(s*.61,-.10,.12),(s*.27,.06,.76),.126,'bevel')
            ring('Raised optical view frame',(0,.11,.74),.47,.49,.30,.20)
    else:
        for s in (-1,1):
            part('Two broad permanent concrete rails',POST,1.55,1.14,.27,.032,'frame',(s*.68,-.06))
            box('Warmer clad supporting rail',(s*.72,-.06,.306),(.51,1.23,.21),'shell',.049)
        if k=='hq':
            box('Immovable high transversal frame',(0,.20,.57),(1.97,.45,.65),'shell',.066)
            for s in (-1,1): box('Anchored block at the far shoulder',(s*.65,.43,.57),(.53,.63,.75),'bevel',.064)
        elif k=='yard':
            box('Open at rear gantry shop header',(0,.52,.48),(1.86,.48,.42),'shell',.067)
            box('Exposed longitudinal dark bed',(0,-.14,.22),(1.05,1.06,.16),'well',.033)
        elif k=='depot':
            for y in (-.48,.10,.59): box('Three spanning pale containers',(0,y,.32),(1.42,.31,.36),'shell',.051)
        else:
            for s in (-1,1):link('Separated tower pillars',(s*.58,-.11,.16),(s*.38,.08,.91),.122,'shell')
            box('Narrow observation parapet',(0,.09,.87),(1.07,.41,.24),'bevel',.052)

def prepare(f,mining):
    # Underlying helper still provides the historical 2.8-unit camera.
    scene=b.setup(f if f!='bastion' else 'forge',mining)
    scene.cycles.samples=32
    scene.cycles.seed=17
    scene.cycles.use_adaptive_sampling=False
    shell,edge,frame,well,accent,metal,rough=PAINT[f]
    b.M={'shell':b.material('Hull skin',shell,metal,rough,.11),
         'bevel':b.material('Exposed facets',edge,metal,rough,.11),
         'frame':b.material('Structural metal',frame,.22,.58),
         'well':b.material('Unlit recess',well,.12,.55),
         'accent':b.material('Small aperture',accent,.08,.29,.1,1.62 if mining else .28)}
    return scene

for f in SPECIALS:
    if b.ONLY and f not in b.ONLY: continue
    for i,role in enumerate(SLOTS):
        k=SPECIALS[f][int(role[-1])] if role.startswith('special') else role
        if k=='suppressor' and f!='forge':continue
        if b.SET=='proof' and k not in {'worker','scout','guard','heavy','shield'}:continue
        scene=prepare(f,k=='workerMine')
        k='worker' if k=='workerMine' else k
        if k in b.STRUCTURES:structure(f,k)
        else:{'forge':forge,'drift':drift,'prism':prism,'bastion':bastion}[f](k)
        scene.render.filepath=str(b.DEST/f'{f}-{i}-{k}.png')
        bpy.ops.render.render(write_still=True)
