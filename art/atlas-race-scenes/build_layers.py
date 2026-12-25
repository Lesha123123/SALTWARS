"""Build static facade assets from the approved Blender reference geometry.
This script never reads a rendered UI screenshot. Only clean physically rendered
matte backplanes and alpha geometry passes are input; posters and text stay HTML.
Uses generated, cropped WebP layers; the original reference files are read-only.
"""
from pathlib import Path
from PIL import Image, ImageFilter, ImageDraw
from scipy.ndimage import label,binary_dilation,find_objects,gaussian_filter
import numpy as np, json, hashlib, sys
P=Path(__file__).resolve().parent
WEB=P.parents[1]/'web'
ROOT=P.parents[3]
IRIS=P/'bake/iris'
R=P/'render'
OUT=WEB/'assets/atlas/race-scenes'
OUT.mkdir(parents=True,exist_ok=True)
W,H=1920,1080
# Original scene card positions (projected, no texture planes). The display
# offset for Welts is z*sin(theta): 31.2*10/26 = 12 pixels.
SCENES={
 'forge':{'crop':[0,165,1920,1010],'label':[112,265], 'cards':[
  ['hq',112,395,503,417],['yard',690,406,503,417],['lab',1268,392,503,417]],
  'caption':.29,'material':[140,122,620,242]},
 'drift':{'crop':[0,98,1920,1000],'label':[160,230], 'cards':[
  ['hq',160,346,670,492],['yard',890,427,427,333],['node',1378,528,381,308]],
  'caption':.235,'material':[80,122,580,245]},
 'prism':{'crop':[0,80,1920,1060],'label':[126,235], 'cards':[
  ['hq',126,335,670,566],['yard',883,419,420,391],['node',1390,366,420,391]],
  'caption':.245,'material':[355,74,710,250]}
}
def sha(path):return hashlib.sha256(path.read_bytes()).hexdigest()
def read(path):return Image.open(path).convert('RGBA')
def save(im,path,alpha=False):
 path.parent.mkdir(parents=True,exist_ok=True)
 if alpha: im.convert('RGBA').save(path,'WEBP',lossless=True,method=6)
 else: im.convert('RGB').save(path,'WEBP',quality=91,method=6)
 return path
def guided(rgb):
 # Conservative self-guided edge-preserving removal of low-sample Cycles speckle.
 a=np.asarray(rgb.convert('RGB')).astype(np.float32)/255
 y=.25*a[:,:,0]+.60*a[:,:,1]+.15*a[:,:,2]
 ga=lambda v:gaussian_filter(v,1.26,mode='nearest');u=ga(y);v=np.maximum(0,ga(y*y)-u*u)
 out=[]
 for k in range(3):
  z=a[:,:,k];m=ga(z);coef=(ga(y*z)-u*m)/(v+.0007);out.append(.80*(ga(coef)*y+ga(m-coef*u))+.20*z)
 return Image.fromarray(np.uint8(np.clip(np.stack(out,axis=2),0,1)*255+.5),'RGB').convert('RGBA')
def layers_by_components(full,race,keys):
 # Partition genuine alpha into connected physical contact pieces; no
 # rectangular scraps of the original backdrop or artwork travel with cards.
 a=np.asarray(full);alpha=a[:,:,3]
 lab,n=label(binary_dilation(alpha>0,iterations=2))
 groups={k:np.zeros(alpha.shape,bool) for k in (*keys,'static')}
 # Marten's source alpha layer contains rest of the exhaust/hoses too.
 # Classify each by projected geometric region; small isolated fasteners
 # included. The central coolant line/high exhaust stay static.
 for idx,slices in enumerate(find_objects(lab),1):
  if slices is None:continue
  ys,xs=slices; x=(xs.start+xs.stop)/2;y=(ys.start+ys.stop)/2
  if race=='forge':
   if x<850 and (y>350 and (x>80 or y>730)): k='hq'
   elif x>1080 and x<1430 and y>350 and (x>1120):k='yard'
   elif x>1670 and (y>700 and y<875 or 380<y<435):k='lab'
   else:k='static'
  elif race=='drift':
   k='hq' if x<1000 else 'yard' if x<1460 else 'node'
  else: # Iris front cutouts, independent crystals
   k='hq' if x<900 else 'yard' if x<1390 else 'node'
  groups[k][slices] |= lab[slices]==idx
 # Restore exact alpha and RGB under its partition; preserve all pixels.
 out={}
 for k,m in groups.items():
  arr=a.copy();arr[~m]=0;out[k]=Image.fromarray(arr,'RGBA')
 reconstructed=sum(np.asarray(im)[:,:,3].astype(np.uint16) for im in out.values())
 assert np.array_equal(reconstructed,alpha.astype(np.uint16)),race
 return out

def layer_crop(full,clip):
 # Stay within scene so absolutely positioned contacts can't push page width.
 arr=np.asarray(full).copy();x0,y0,x1,y1=clip
 arr[:y0]=0;arr[y1:]=0;arr[:,:x0]=0;arr[:,x1:]=0
 im=Image.fromarray(arr,'RGBA');bb=im.getchannel('A').getbbox()
 if not bb:return None,None
 return im.crop(bb),bb

def pixelmask_glow(back,race):
 # Locally baked emission from already lit material; no browser blur/filter.
 # Gate by exact known emitters and hue to avoid pulsing general geometry.
 a=np.asarray(back)[:,:,:3].astype(np.float32)/255;r,g,b=a.transpose(2,0,1)
 y,x=np.mgrid[:a.shape[0],:a.shape[1]]
 if race=='forge':
  mask=((x>1700)&(y<340))|((x>1190)&(x<1255)&(y>490)&(y<740))
  q=np.clip((r-np.maximum(g,b)-.17)*3,0,1)*np.clip((r-.30)*2,0,1)*mask
  colour=(255,124,42)
 else:
  mask=((x>1230)&(y<480))|((x<340)&(y>720)&(y<980))|((x>790)&(x<930)&(y>230)&(y<820))|((x>20)&(y<160))
  q=np.clip((np.minimum(g,b)-r-.12)*3,0,1)*np.clip((np.minimum(g,b)-.28)*2,0,1)*mask
  colour=(67,204,232)
 q=np.maximum(gaussian_filter(q,4)*.62,q*.20)
 arr=np.zeros((a.shape[0],a.shape[1],4),np.uint8);arr[:,:,:3]=colour;arr[:,:,3]=np.uint8(np.clip(q*120,0,255))
 return Image.fromarray(arr,'RGBA')
def build_all(light=False):
 config={}
 for race,s in SCENES.items():
  scene=dict(s);clip=tuple(s['crop']);keys=[c[0] for c in s['cards']]
  if race=='forge':
   backpath=R/'marten-back.png';frontpath=R/'marten-front.png'
  elif race=='drift':
   backpath=R/'welts-back.png';frontpath=R/'welts-front.png'
  else:
   backpath=IRIS/'back-denoised.png';frontpath=IRIS/'front-denoised.png'
  if not backpath.exists() or not frontpath.exists():raise FileNotFoundError((backpath,frontpath))
  folder=OUT/race;folder.mkdir(exist_ok=True)
  back=guided(read(backpath)) if race!='prism' else read(backpath)
  fore=read(frontpath);assert back.size==fore.size==(W,H)
  group=layers_by_components(fore,race,keys)
  back.alpha_composite(group['static'])
  save(back.crop(clip),folder/'back.webp')
  material=back.crop(tuple(s['material'])).resize((512,256),Image.Resampling.LANCZOS)
  save(material,folder/'catalog-material.webp')
  # Preserve an entire physical recess as a reusable catalogue mount; the
  # catalogue poster sits over its neutral centre, never over a baked card.
  mount={'forge':(86,371,640,853),'drift':(137,324,856,867),'prism':(104,311,819,928)}[race]
  slot=back.crop(mount);slot.thumbnail((640,480),Image.Resampling.LANCZOS);save(slot,folder/'catalog-slot.webp')
  scene['cards']=[]
  for key,x,y,w,h in s['cards']:
   cropped,bb=layer_crop(group[key],clip)
   assert cropped is not None,(race,key)
   save(cropped,folder/f'contact-{key}.webp',True)
   scene['cards'].append({'key':key,'rect':[x,y,w,h],'contact':[bb[0],bb[1],bb[2]-bb[0],bb[3]-bb[1]]})
  # Catalog decoration is one real compact claw or crystal, not the entire scene.
  if race=='forge': mini=group['hq'].crop((526,314,785,465))
  elif race=='drift':
   mini=group['yard'].crop((1200,297,1365,476))
  else: mini=group['node'].crop((1770,690,1890,830))
  mini=mini.crop(mini.getchannel('A').getbbox());mini.thumbnail((320,200),Image.Resampling.LANCZOS);save(mini,folder/'catalog-contact.webp',True)
  if race=='forge': foot=group['lab'].crop((1725,700,1886,870))
  elif race=='drift': foot=group['hq'].crop((795,790,925,884))
  else: foot=group['hq'].crop((35,730,145,945))
  foot=foot.crop(foot.getchannel('A').getbbox());foot.thumbnail((200,150),Image.Resampling.LANCZOS);save(foot,folder/'catalog-foot.webp',True)
  if light:
   if race=='prism':
    gl=read(IRIS/'back-glow.png')
    # Front glow follows each corresponding HTML card, not the static stage.
    fg=read(IRIS/'front-glow.png')
    # Restrict glows to that card's saved geometry bbox expanded by 16 px,
    # and bind to the same anchor; overlap can be transparent.
    for c in scene['cards']:
     k=c['key'];x,y,w,h=c['contact'];bb=(max(clip[0],x-16),max(clip[1],y-16),min(clip[2],x+w+16),min(clip[3],y+h+16))
     fi=fg.crop(bb);save(fi,folder/f'glow-{k}.webp',True)
     c['glow']=[bb[0],bb[1],bb[2]-bb[0],bb[3]-bb[1]]
   else:gl=pixelmask_glow(back,race)
   gc,gb=layer_crop(gl,clip)
   if gc:
    save(gc,folder/'glow.webp',True);scene['glow']=[gb[0],gb[1],gb[2]-gb[0],gb[3]-gb[1]]
  scene['source']={'back_sha256':sha(backpath),'front_sha256':sha(frontpath),'frame':list(back.size),'card_art':'HTML, canonical atlas-media.js','type':'Cycles geometry, static independent alpha'}
  config[race]=scene
 if light:
  # Existing Ostov V4 membrane: isolate live green veins along narrow
  # painted ridges. No regeneration of the accepted flesh geometry.
  mem=read(WEB/'assets/atlas/ostov-v4/ostov-membrane.webp')
  mm=np.array(mem).astype(np.float32)/255;rr,gg,bb=mm[:,:,:3].transpose(2,0,1)
  zone=Image.new('L',(W,H));dz=ImageDraw.Draw(zone)
  for pts in [[(775,389),(819,323),(910,318),(1030,360),(1200,411),(1326,373),(1490,285),(1744,165),(1910,114)],
              [(775,400),(790,568),(782,717),(816,846),(930,928),(1150,981)],
              [(1470,456),(1400,545),(1380,700),(1410,827),(1500,901)],
              [(234,922),(393,843),(576,810),(776,783)]]:
   dz.line(pts,fill=255,width=70,joint='curve')
  z=np.asarray(zone.filter(ImageFilter.GaussianBlur(18)))/255
  q=np.clip((gg-rr-.022)*7,0,1)*np.clip((gg-bb-.035)*5,0,1)*np.clip((gg-.20)*2,0,1)*z
  q=np.maximum(gaussian_filter(q,6)*.75,q*.14)
  arr=np.zeros((H,W,4),np.uint8);arr[:,:,:3]=(138,207,68);arr[:,:,3]=np.uint8(np.clip(q*175,0,255))
  save(Image.fromarray(arr,'RGBA'),OUT/'bastion/membrane-glow.webp',True)
 (P/'geometry.json').write_text(json.dumps(config,ensure_ascii=False,indent=2)+'\n',encoding='utf-8')
 (P/'MANIFEST.json').write_text(json.dumps({'source':'approved Marten V2, Welts V2; Iris V3 candidate accepted direction','files':{str(f.relative_to(WEB)): {'bytes':f.stat().st_size,'sha256':sha(f),'pixels':list(Image.open(f).size)} for f in sorted(OUT.rglob('*.webp'))}},indent=2,ensure_ascii=False)+'\n')
 print('Assets:',len(list(OUT.rglob('*.webp'))),'bytes:',sum(p.stat().st_size for p in OUT.rglob('*.webp')))
 print(json.dumps({k:{'crop':v['crop'],'cards':v['cards']} for k,v in config.items()},ensure_ascii=False))
if __name__=='__main__':build_all('--light' in sys.argv)
