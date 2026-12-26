#!/usr/bin/env python3
"""Build Atlas 4.4.0 media from the exact user-approved archive and native icon masters.

Never generate or overwrite any unapproved original. All output filenames, stable
IDs and three approved glyph exceptions are explicit. The input archives are
external Library source material; release contains the ready media and locks.
"""
import argparse
import hashlib
import io
import json
import re
from pathlib import Path
from zipfile import ZipFile

from PIL import Image, ImageChops, ImageDraw, ImageEnhance, ImageFilter, ImageOps, ImageStat

ROOT = Path(__file__).resolve().parents[1]
APPROVED_ZIP = '8938969942fe432d3bc9f58a91cbdb6eefeb9fe77274eae10d7ba29c1f7cc92a'
SIZES = (768, 192)
POSTERS = {
    'bastion:bastion_larva': ('Остов-Личинка-v2.png', 'cinematic-bastion-larva-v2.webp'),
    'bastion:bastion_cocoon': ('Остов-Кокон.png', 'cinematic-bastion-cocoon-v1.webp'),
    'bastion:bastion_pair': ('Остов-Звено-v2.png', 'cinematic-bastion-pair-v2.webp'),
    'bastion:spider_pair': ('Остов-Пара-Пауков-v2.png', 'cinematic-bastion-spider-pair-v2.webp'),
    'neutral:ore': ('Жила-соли.png', 'cinematic-neutral-ore-v1.webp'),
    'neutral:relay': ('Точка-контроля.png', 'cinematic-neutral-relay-v1.webp'),
    'bastion:yard': ('Остов-Яйцеклад-оригинал.webp', 'cinematic-bastion-yard-v1.webp'),
    'bastion:hatch': ('Остов-Рассадник.png', 'cinematic-bastion-hatch-evolution-v3.webp'),
    'bastion:flesh': ('Остов-Кузница-плоти.png', 'cinematic-bastion-flesh-evolution-v3.webp'),
    'bastion:queen': ('Остов-Королева.png', 'cinematic-bastion-queen-evolution-v2.webp'),
    'bastion:ridge': ('Остов-Хребет-v4.png', 'cinematic-bastion-ridge-evolution-v4.webp'),
    'bastion:stinger': ('Остов-Жало.png', 'cinematic-bastion-stinger-evolution-v2.webp'),
}
MASTERS = {
    'forge:field_repair': ('Мартен и Остов — рисованные иконки и исходники.zip','marten-field-repair.png','b04aa6f1bebe01345e72643008246ab9a38e62641bf651ce5067b4fe0448a462'),
    'forge:armor': ('Мартен — два модуля — рисунки и исходники.zip','forge-armor.png','c93854a9c4780e2e393097fd515b0833efa65e295a3463958e2b052e238adf4f'),
    'forge:line': ('Три эволюции Остова и новый Конвейер — исходники.zip','forge-line.png','ea635c41597cffd79bfe5e8f7351626882dacab3ec740ed9551aaa5831c100fe'),
    'drift:interception': ('Вельты — Скоростная рама. Рисунок и исходник.zip','welts-speed-frame.png','99ff7706bde3aed7ae0a599d55297d9d87ee76c17d612b4154237b504f48930d'),
    'prism:deep_sight': ('Ирис — Дальний дозор — исходники.zip','iris-deep-sight.png','be39dfd7599d5e21e56731449db7d8d097b2a5b22d61a0dee624dbe2037c4ab2'),
    'prism:gate': ('Ирис — Активная Щель — исходники.zip','iris-active-slit.png','aa0bf1ad08a558d0e50f55836408fdef1ebf4c1149b4cb469b70d94763a2759d'),
    'bastion:bastion_symbiosis': ('Мартен и Остов — рисованные иконки и исходники.zip','ostov-symbiosis.png','90d9ab86c333bc00a26d5fd5e8f0bf9706da1dff722d06aea733e2eeafd9a6ab'),
    'bastion:mother': ('Три эволюции Остова и новый Конвейер — исходники.zip','bastion-mother.png','456c24551a399c6dadc76506d2945c0e8ae2366e358a6bf4a5b38c320160e273'),
    'bastion:queen': ('Queen-Crown-Source.zip','queen-crown.png','0225d3cf2bf30b9ef5edd220929fc64b215245602fceafc0cf061753d064c4c1'),
    'bastion:hatch': ('Остов — четыре эволюции — исходники.zip','ostov-hatch.png','87234ae141d2029db5bd5495a08fe3c9f734b33a58ea164ccd0945b280274296'),
    'bastion:flesh': ('Остов — четыре эволюции — исходники.zip','ostov-flesh.png','56553d3bafba35bea9e2fc3475d49aa1bc46e74ea7b1bb48cbcba3bda12881fe'),
    'bastion:carrier': ('Остов — Носитель, Хребет, Жало — PNG и исходники.zip','bastion-carrier.png','60dbe030bbb406e1ce0da02561796052be099db320785189fa9ff314122fc4f5'),
    'bastion:uterus': ('Три эволюции Остова и новый Конвейер — исходники.zip','bastion-uterus.png','83756d40e6c5c89f4c54c6806317bd44c71935536716fa4a4ac1ad5320ee42bb'),
    'bastion:ridge': ('Остов — Хребет и Жало — новые PNG и исходники.zip','bastion-ridge.png','a03250ad1f88b3c753a0d1511e6f22bd974a98506a5a18f100e1da532cdaaa05'),
    'bastion:stinger': ('Остов — Хребет и Жало — новые PNG и исходники.zip','bastion-stinger.png','9368c8a44b5b9c79b4875e5aea2abbf405e1194d8d86bdbdbb07bc062c2c8aed'),
    'bastion:tumors': ('Остов — четыре эволюции — исходники.zip','ostov-tumors.png','99749adaf426a6cf74862e6a8ea0fd2f3e2d520094ff40b1af186d174811b420'),
    'bastion:overgrowth': ('Остов — четыре эволюции — исходники.zip','ostov-overgrowth.png','63d7a9d8c45c77454d1a883897c92be264e7b8c5daaca5f39fe2de01096ecf17'),
}
EXCEPTIONS = {'bastion:hatch','bastion:flesh','bastion:ridge'}
# Crop real game sheets rather than expand a tiny old Atlas sheet. Pair and
# brood use their newly approved item-specific imagery.
OBJECT_SPRITES = {
    'prism:siphon': ('web/assets/visual/special-actors.webp',2),
    'bastion:bastion_tumor': ('web/assets/visual/special-actors.webp',1),
    'bastion:bastion_carrier': ('web/assets/visual/special-actors.webp',0),
    'neutral:ore': ('web/assets/visual/ultra-neutral.png',0),
    'neutral:relay': ('web/assets/visual/ultra-neutral.png',1),
}
OBJECT_ART = {
    'bastion:bastion_larva', 'bastion:bastion_cocoon', 'bastion:spider_pair',
    'bastion:yard',
}


def digest(blob):
    return hashlib.sha256(blob).hexdigest()


def open_image(blob):
    with Image.open(io.BytesIO(blob)) as im:
        return im.convert('RGBA' if im.mode == 'RGBA' else 'RGB')


def webp(im, quality=None):
    buf=io.BytesIO()
    if quality is None:
        im.save(buf, 'WEBP', lossless=True, quality=90, method=6, exact=True)
        out=buf.getvalue()
        assert open_image(out).tobytes()==im.tobytes(), 'lossless WebP differs from source'
        return out
    im.save(buf, 'WEBP', quality=quality, method=6, exact=True)
    return buf.getvalue()


def mae(a,b):
    return sum(ImageStat.Stat(ImageChops.difference(a.convert('RGB'),b.convert('RGB'))).mean)/3


def square_scene(scene, wide=False):
    """Crop a compact square or fit a wide subject without distortion."""
    if not wide:
        return ImageOps.fit(scene.convert('RGB'),(768,768),Image.Resampling.LANCZOS)
    # Small icons are intentionally contained on transparent padding; do not
    # smear the landscape into fake top and bottom bands.
    fg=ImageOps.contain(scene.convert('RGBA'),(768,768),Image.Resampling.LANCZOS)
    icon=Image.new('RGBA',(768,768))
    icon.paste(fg,((768-fg.width)//2,(768-fg.height)//2))
    return icon


def ridge_scene(scene, native):
    """Fit the complete attack/body, using the original icon's atmosphere.

    Top and bottom are painted atmosphere sampled from the native glyph
    (only clean background strips, not its old tower, mouth or beam).
    The approved new artwork stays undistorted; smoothly absorb its exterior
    terrain into those surroundings rather than stretch or blur its edges.
    """
    # Coordinates follow the accepted art at 768x512. Keep all organic
    # structures and their local contact ground; only the empty landscape
    # transitions into the drawn background rather than form a rectangle.
    fg=scene.convert('RGB').resize((768,512),Image.Resampling.LANCZOS)
    silhouette=Image.new('L',fg.size); brush=ImageDraw.Draw(silhouette)
    brush.polygon([(0,272),(20,253),(40,216),(24,241),(32,217),(60,190),
      (48,192),(70,175),(106,153),(128,142),(102,143),(116,126),(149,109),
      (172,110),(198,117),(224,129),(238,142),(254,143),(263,155),
      (284,153),(313,166),(333,183),(345,183),(367,202),(393,225),
      (420,245),(449,271),(486,277),(532,297),(604,323),(490,345),
      (397,363),(340,386),(274,413),(219,439),(175,450),(137,435),
      (85,434),(50,416),(0,407)],fill=255)
    brush.polygon([(408,275),(438,251),(454,236),(474,221),(508,206),
      (494,235),(480,258),(513,257),(540,228),(561,216),(550,248),
      (578,249),(596,230),(610,221),(605,248),(632,234),(643,224),
      (640,248),(655,239),(671,229),(668,254),(682,263),(665,277),
      (603,294),(543,304),(486,300),(410,294)],fill=255)
    edge= silhouette.filter(ImageFilter.MaxFilter(41)).filter(ImageFilter.GaussianBlur(21))
    fg.putalpha(ImageChops.lighter(silhouette,edge))
    # Slight close-up fills the framed square, while all five attack spikes
    # remain inside it. The blank far-right landscape may be cropped.
    fg=fg.resize((820,547),Image.Resampling.LANCZOS)
    top=ImageOps.fit(native.crop((410,45,725,178)),(768,768),Image.Resampling.BICUBIC)
    ground=ImageOps.fit(native.crop((420,620,725,725)),(768,768),Image.Resampling.BICUBIC)
    split=Image.new('L',(768,768));pix=split.load()
    for y in range(768):
        t=max(0,min(1,(y-255)/290))
        alpha=int(255*t*t*(3-2*t))
        for x in range(768):pix[x,y]=alpha
    bg=Image.composite(ground,top,split)
    bg.paste(fg,(2,95),fg)
    return bg


def framed_approved_scene(scene, native, ridge=False):
    """Adapt three authorized glyphs, retaining their actual native frame.

    This uses the approved large illustration rather than inventing anatomy,
    and keeps the exact outer frame pixels. Color/softness is adapted only for
    the new small icon, never for the approved cinematic image itself.
    """
    plate=ridge_scene(scene,native) if ridge else square_scene(scene)
    plate=ImageEnhance.Color(plate).enhance(.82)
    plate=ImageEnhance.Contrast(plate).enhance(1.08)
    plate=plate.filter(ImageFilter.GaussianBlur(.48))
    # Damp the edge and leave the detailed central subject in warm daylight.
    vignette=Image.new('L',(768,768)); v=vignette.load()
    inside=Image.new('L',(768,768)); m=inside.load()
    for y in range(768):
        for x in range(768):
            n=min(x,y,767-x,767-y)
            # Smooth blending; old icon is completely replaced inside.
            t=max(0,min(1,(n-17)/33))
            m[x,y]=int(255*t*t*(3-2*t))
            # The frame's muted palette and the warm scene meet in shadow.
            rad=((x-383.5)/535)**2+((y-383.5)/535)**2
            v[x,y]=int(255*(1-.22*min(1,rad)**1.25))
    plate=ImageChops.multiply(plate,Image.merge('RGB',(vignette,vignette,vignette)))
    return Image.composite(plate,native.convert('RGB'),inside)


def get_index(p):
    src=(p/'web/atlas-media.js').read_text()
    return json.loads(re.search(r'^const index=(.*);$',src,re.M)[1])


def relative_asset(kind, id):
    return f'./assets/atlas/{kind}/{id.replace(":","-")}.webp'


def build(base, master_dir, approved_zip):
    assert digest(approved_zip.read_bytes())==APPROVED_ZIP, 'wrong approval archive'
    index=get_index(base)
    outputs={}
    retired=set()
    originals={}
    with ZipFile(approved_zip) as z:
        for id,(source,name) in POSTERS.items():
            raw=z.read('art/'+source)
            im=open_image(raw)
            originals[id]=im
            old=index.get(id,{}).get('poster')
            target='./assets/atlas/'+name
            hd='web/'+target[2:]
            low='art/atlas-mobile/'+name
            if id=='bastion:yard':
                assert raw==(base/hd).read_bytes(), 'accepted Yard not identical to baseline'
            else:
                assert im.size==(1536,1024)
                outputs[hd]=webp(im,94)
                assert open_image(outputs[hd]).size==im.size
                assert mae(open_image(outputs[hd]),im)<3.5, id
                outputs[low]=webp(im.resize((840,560),Image.Resampling.LANCZOS),81)
                if old and old!=target:
                    retired|={'web/'+old[2:],'art/atlas-mobile/'+Path(old).name}
            index[id]={'poster':target}

    research={}
    for id,(archive,source,sha) in MASTERS.items():
        with ZipFile(master_dir/archive) as z:
            raw=z.read(source)
        assert digest(raw)==sha, (id,'wrong master')
        native=open_image(raw).convert('RGB')
        assert native.size==(768,768), (id,native.size)
        gamefile=f'web/assets/research-icons/{id.replace(":","-")}.webp'
        original=open_image((base/gamefile).read_bytes())
        assert original.size==(192,192)
        assert mae(native.resize((192,192),Image.Resampling.LANCZOS),original)<3.2, (id,'not matched to approved game glyph')
        if id in EXCEPTIONS:
            native=framed_approved_scene(originals[id],native,ridge=id.endswith(':ridge'))
            outputs[gamefile]=webp(native.resize((192,192),Image.Resampling.LANCZOS),92)
        research[id]=relative_asset('research-art',id)
        # Native 768x768 source, never an upscale of the game icon. Visually
        # high quality, bounded encoding error keeps the standalone smaller.
        raw=webp(native,96)
        assert mae(open_image(raw),native)<2.6, (id,'excessive encoding error')
        outputs['web/'+research[id][2:]]=raw
    objects={}
    for id in sorted(OBJECT_SPRITES.keys()|OBJECT_ART):
        objects[id]=relative_asset('object-icons',id)
        if id in OBJECT_SPRITES:
            path,slot=OBJECT_SPRITES[id]
            sheet=open_image((base/path).read_bytes())
            assert sheet.height==192
            im=sheet.crop((slot*192,0,(slot+1)*192,192))
        else:
            # For a portrait choose a close native crop without changing
            # anatomy; long bodies and pair keep the full horizontal image.
            if id in {'bastion:yard','bastion:bastion_cocoon'}:
                im=square_scene(originals[id])
            else:
                im=square_scene(originals[id],True)
            im=im.resize((192,192),Image.Resampling.LANCZOS)
        assert im.size==(192,192)
        outputs['web/'+objects[id][2:]]=webp(im)
    # Old poster names are deliberately retired, not shipped unreferenced.
    for path in retired:
        assert path not in outputs and (base/path).is_file()
    src=(base/'web/atlas-media.js').read_text()
    compact=lambda data:json.dumps(data,ensure_ascii=False,separators=(',',':'))
    src=re.sub(r'^const index=.*;$',lambda _:f'const index={compact(index)};',src,flags=re.M)
    old='export const atlasMedia='
    additions=f'const researchIndex={compact(research)};\nconst objectIndex={compact(objects)};\nconst mapped=source=>Object.freeze(Object.fromEntries(Object.entries(source).map(([id,path])=>[id,urls[path]||path])));\n'
    src=src.replace(old,additions+old).rstrip()
    assert src.endswith(');')
    src=src[:-1]+',atlasResearchArt=mapped(researchIndex),atlasObjectIcon=mapped(objectIndex);\n'
    outputs['web/atlas-media.js']=src.encode()

    # Preserve all unrelated hashes byte-exact. This lock excludes the new
    # nested media class; it has its own precise versioned file list.
    sums={}
    for line in (base/'art/atlas-media-SHA256SUMS').read_text().splitlines():
        sha,path=line.split('  ',1)
        assert digest((base/path).read_bytes())==sha
        if path not in retired:sums[path]=sha
    for path,raw in outputs.items():
        p=Path(path)
        if (p.parent.as_posix() in ('web/assets/atlas','art/atlas-mobile') and p.suffix=='.webp'):
            sums[path]=digest(raw)
    outputs['art/atlas-media-SHA256SUMS']=''.join(f'{sums[path]}  {path}\n' for path in sorted(sums)).encode('ascii')

    lines=[]
    for line in (base/'art/atlas-catalog-icons-SHA256SUMS.txt').read_text().splitlines():
        sha,size,path=line.split()
        orig=(base/'web'/path).read_bytes()
        assert digest(orig)==sha and len(orig)==int(size)
        raw=outputs.get('web/'+path,orig)
        lines.append(f'{digest(raw)}  {len(raw)}  {path}\n')
    outputs['art/atlas-catalog-icons-SHA256SUMS.txt']=''.join(lines).encode('ascii')

    further=sorted('web/'+url[2:] for url in [*research.values(),*objects.values()])
    outputs['art/atlas-440-extra-SHA256SUMS.txt']=''.join(
        f'{digest(outputs[path])}  {len(outputs[path])}  {path[4:]}\n' for path in further).encode('ascii')
    assert len(index)==71 and len({v['poster'] for v in index.values()})==70
    print(f'{len(index)} poster-backed IDs, 70 unique posters; {len(research)} native framed glyphs, {len(objects)} compact item icons; {len(retired)} retired HD/mobile paths')
    return outputs,retired


def main():
    p=argparse.ArgumentParser(description=__doc__)
    p.add_argument('--baseline',type=Path,required=True)
    p.add_argument('--approved-zip',type=Path,required=True)
    p.add_argument('--master-archives',type=Path,required=True)
    p.add_argument('--check',action='store_true')
    a=p.parse_args()
    base=a.baseline.resolve()
    assert base!=ROOT and base.is_dir(), 'read-only separate 4.3.0 baseline required'
    outputs,retired=build(base,a.master_archives,a.approved_zip)
    differences=[]
    for path,raw in outputs.items():
        dest=ROOT/path
        if not dest.exists() or dest.read_bytes()!=raw:
            differences.append(path)
            if not a.check:
                dest.parent.mkdir(parents=True,exist_ok=True)
                dest.write_bytes(raw)
    for path in retired:
        dest=ROOT/path
        if dest.exists():
            differences.append(path)
            if not a.check:dest.unlink()
    if a.check and differences:
        raise SystemExit('Media differs: '+', '.join(differences))
    print(f'{len(outputs)} outputs, {len(differences)} '+('differ' if a.check else 'updated'))


if __name__=='__main__':
    main()
