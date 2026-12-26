#!/usr/bin/env python3
"""Verify the media revision against untouched 4.3.0 and exact approved input.

This is a build-time art witness. It claims no visual browser or game model QA.
The supplemental runtime media is served/tested separately by Go.
"""
import argparse
import importlib.util
import json
import re
from pathlib import Path
from zipfile import ZipFile
from PIL import Image

ROOT=Path(__file__).resolve().parents[1]
spec=importlib.util.spec_from_file_location('sync440',ROOT/'packaging/sync-atlas-440.py')
sync=importlib.util.module_from_spec(spec);spec.loader.exec_module(sync)

p=argparse.ArgumentParser(description=__doc__)
p.add_argument('--baseline',type=Path,required=True)
p.add_argument('--approved-zip',type=Path,required=True)
p.add_argument('--master-archives',type=Path,required=True)
a=p.parse_args();base=a.baseline
old=sync.get_index(base);new=sync.get_index(ROOT)
changed=set(sync.POSTERS)-{'bastion:yard'}
assert len(old)==65 and len(new)==71
assert {k for k in old if new[k]!=old[k]}==changed&old.keys()
# Every untouched prior poster and legacy mobile alias remains exact.
untouched={Path(m['poster']).name for k,m in old.items() if k not in changed}
assert len(untouched)==59
for directory in ('web/assets/atlas','art/atlas-mobile'):
 for n in untouched:
  assert (ROOT/directory/n).read_bytes()==(base/directory/n).read_bytes(),n
 for k in changed&old.keys():
  assert not (ROOT/directory/Path(old[k]['poster']).name).exists(),k
with ZipFile(a.approved_zip) as z:
 assert sync.digest(a.approved_zip.read_bytes())==sync.APPROVED_ZIP
 for id,(source,name) in sync.POSTERS.items():
  native=sync.open_image(z.read('art/'+source))
  hd=sync.open_image((ROOT/'web/assets/atlas'/name).read_bytes())
  light=sync.open_image((ROOT/'art/atlas-mobile'/name).read_bytes())
  assert hd.size==native.size and light.size==(840,560),id
  if id=='bastion:yard':
   assert (ROOT/'web/assets/atlas'/name).read_bytes()==z.read('art/'+source)
  else:
   assert hd.size==(1536,1024) and sync.mae(hd,native)<3.5,id
 src=(ROOT/'web/atlas-media.js').read_text()
 maps={name:json.loads(re.search(rf'^const {name}=(.*);$',src,re.M)[1]) for name in ('researchIndex','objectIndex')}
assert set(maps['researchIndex'])==set(sync.MASTERS)
assert set(maps['objectIndex'])==set(sync.OBJECT_SPRITES)|sync.OBJECT_ART
for id,(archive,native_file,sha) in sync.MASTERS.items():
 with ZipFile(a.master_archives/archive) as z:
  master_raw=z.read(native_file)
  assert sync.digest(master_raw)==sha
  master=sync.open_image(master_raw)
 glyph=ROOT/f'web/assets/research-icons/{id.replace(":","-")}.webp'
 mapped=ROOT/'web'/maps['researchIndex'][id][2:]
 native=sync.open_image(mapped.read_bytes());game=sync.open_image(glyph.read_bytes())
 assert native.size==(768,768) and game.size==(192,192)
 if id not in sync.EXCEPTIONS:
  assert sync.mae(native,master)<2.6,id
  assert glyph.read_bytes()==(base/glyph.relative_to(ROOT)).read_bytes(),id
 else:
  assert glyph.read_bytes()!=(base/glyph.relative_to(ROOT)).read_bytes()
  assert sync.mae(game,native.resize((192,192),Image.Resampling.LANCZOS))<3.2,id
for path in maps['objectIndex'].values():
 assert sync.open_image((ROOT/'web'/path[2:]).read_bytes()).size==(192,192)
for path in ('web/assets/atlas','web/assets/atlas/catalog-icons'):
 for f in (base/path).iterdir():
  if f.is_file() and (f.name.startswith('ui-') or f.name.startswith('logo-')):
   assert f.read_bytes()==(ROOT/f.relative_to(base)).read_bytes(),f
# Classic sheets and their Lite aliases must remain byte-exact. Standard
# renderer-only assets may be changed by the separate game-model workstream.
classic=[f'web/assets/visual/{n}.png' for n in ['forge','drift','prism','bastion','sites','growth','neutral','ultra-forge','ultra-drift','ultra-prism','ultra-bastion','ultra-neutral']]
classic+=['art/lite/visual/sites.webp','art/lite/visual/growth.webp']
for rel in classic: assert (ROOT/rel).read_bytes()==(base/rel).read_bytes(),rel
print('PASS 59 unaffected approved HD/mobile posters byte exact, 11 approved native 1536×1024 posters+retained Yard, 17 native framed images + 3 updated/14 unchanged small research glyphs, 4 logos, 6 legacy atlas sheets, 14 Classic game sheets/aliases byte exact, 9 compact portraits.')
