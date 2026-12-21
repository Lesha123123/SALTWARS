"""Own world-coordinate UV materials and published PNG, no map/mask/actors.
python art/bake-dams-uv.py BAKES OUTPUT_ATLAS
Source fields have no gameplay topology. Blender modules are independent clips.
"""
from pathlib import Path
from PIL import Image
import numpy as np
import math,sys

DIR=Path(sys.argv[1])
OUT=Path(sys.argv[2])
MICRO_RELIEF=.56 # height only; keep the broad terrace and shore colour
def smooth(t):t=np.clip(t,0,1);return t*t*(3-2*t)
def rand(i,j,s):
    i=i.astype(np.uint32);j=j.astype(np.uint32)
    v=i*np.uint32(374761393)+j*np.uint32(668265263)+np.uint32(s*69+1093)
    v=(v^(v>>np.uint32(13)))*np.uint32(1274126177)
    return ((v^(v>>np.uint32(16)))>>np.uint32(8)).astype(np.float32)/16777216.
def noise(x,y,f,s):
    u=x*f;v=y*f;i=np.floor(u);j=np.floor(v)
    tx=smooth(u-i);ty=smooth(v-j)
    return (rand(i,j,s)*(1-tx)+rand(i+1,j,s)*tx)*(1-ty)+(rand(i,j+1,s)*(1-tx)+rand(i+1,j+1,s)*tx)*ty
def fract(x,y,f,s):
    return .59*noise(x,y,f,s)+.25*noise(x,y,f*2.09,s+31)+.11*noise(x,y,f*4.22,s+59)+.05*noise(x,y,f*8.73,s+83)
def mix(a,b,t):return np.asarray(a,dtype=np.float32)*(1-t[...,None])+np.asarray(b,dtype=np.float32)*t[...,None]
# Three-level RGB rounding bounds the per-channel error to one full byte
# relative to 8-bit rounding; this preserves true colour and continuous UV.
def cov(p):
    byte=np.clip(np.rint(p),0,255).astype(np.uint16)
    return (((byte+1)//3)*3).astype(np.uint8)
def base(n,silt=False):
    a=np.linspace(-40+40/n,40-40/n,n,dtype=np.float32)
    x,y=np.meshgrid(a,a)
    coarse=fract(x,y,.052,51);mid=fract(x,y,.216,13);fine=fract(x,y,.87,149);grit=noise(x,y,2.63,77)
    side=np.where(y<0,-1.,1.)
    terrace=np.abs(y)-6.3 + 1.36*np.sin(x*.115+.9)+2.8*(coarse-.50)+.48*np.sin(x*.393-y*.104)
    shore=smooth((6.55-np.abs(terrace))/5.11)
    ripple=fract(x*.59,terrace*2.7,.45,97)
    creek=smooth((.105-np.abs(fract(x*.44,y*1.07,.176,211)-.42))/.102)
    damp=np.clip(.095+.74*shore+.18*(mid-.4)+.13*creek*shore,0,1)
    ridge=smooth((terrace-2.5+1.71*(mid-.5))/1.19)
    # Hillshade includes broad contour, medium texture and small original aggregate.
    bed=.49*(1-shore)+.17*ridge+(coarse-.5)*.57+.144*(mid-.5)+MICRO_RELIEF*.058*(fine-.5)
    cracks=np.clip((.17-np.abs(fract(x*.76,y*1.10,.74,193)-.50))/.17,0,1)**10
    gritLumps=smooth((grit-.81)/.19)
    bed+=MICRO_RELIEF*(.021*gritLumps - .024*cracks) + .029*(ripple-.5)*shore
    gy,gx=np.gradient(bed,80/n,80/n)
    shade=np.clip((gx*.62+gy*.79)*.57,-.22,.22)
    if silt:
        hue=mix((37,59,58),(74,94,86),np.clip(.25+.59*coarse+.19*mid,0,1))
        ripple2=fract(x*.48,(y+.8*np.sin(x*.18))*2,.52,295)
        hue+=np.asarray([15,19,14],dtype=np.float32)*np.clip(.25*creek+.75*ripple2,0,1)[...,None]
        hue+=(shade*68+(fine-.5)*8+2*creek)[...,None]
    else:
        dry=mix((154,142,117),(195,181,151),np.clip(.28+.63*coarse+.21*mid,0,1))
        wet=mix((103,117,109),(151,146,120),np.clip(.28+.57*mid+.20*coarse,0,1))
        hue=dry*(1-damp[...,None])+wet*damp[...,None]
        pale=smooth((.61-np.abs(terrace-3.7+2.1*(mid-.5)))/.63)*shore
        # subtle efflorescence and wet-silt specular near natural depressions
        dust=(.34+fine*.66)*np.clip(.6*pale+.15*gritLumps,0,1)
        hue=hue*(1-.23*dust[...,None])+np.array([214,202,169],dtype=np.float32)*.23*dust[...,None]
        sheen=(ripple-.38)*10.0*shore+12*(creek-.42)*shore+(fine-.48)*9
        hue+=(shade*111+sheen+girt(pale,side))[...,None]
    return Image.fromarray(cov(hue),'RGB')
def girt(pale,side):return np.where(side>0,-1.5,1.5)*pale

im=Image.new('RGBA',(1280,1760),(0,0,0,0))
im.paste(base(1280),(0,0));im.paste(base(480,True),(0,1280))
uv={
 'north':(496,1290,6,1),'south':(496,1364,6,1),'wall-n':(496,1438,4,1),
 'wall-s':(496,1512,4,1),'deck-w':(900,1420,1,5),'deck-e':(974,1420,1,5)
}
for name,(x,y,w,h) in uv.items():
    with Image.open(DIR/(name+'.png')) as source:
        source=source.convert('RGBA')
        assert source.size==(w*128,h*128),(name,source.size)
        im.paste(source.resize((w*64,h*64),Image.Resampling.LANCZOS),(x,y))
OUT.parent.mkdir(parents=True,exist_ok=True)
im.save(OUT,compress_level=9,optimize=True)
print('original atlas',im.size,OUT.stat().st_size)
