#!/usr/bin/env python3
"""Check standalone and static files against actual CLI data and exact masters.
Pass paths produced by packaging/encyclopedia.py; no graphics/browser claim.
"""
import base64
import hashlib
import json
import re
import sys
from html.parser import HTMLParser
from pathlib import Path
ROOT=Path(__file__).resolve().parents[1]
web=ROOT/'web'
folder=Path(sys.argv[1])
single=Path(sys.argv[2])
canonical=json.loads(Path(sys.argv[3]).read_text())
class Parse(HTMLParser):
    def __init__(self):
        super().__init__();self.data={};self.tag=None;self.key=None;self.styles=[];self.module=[];self.csp=None
    def handle_starttag(self,tag,attrs):
        a=dict(attrs)
        if tag=='meta' and a.get('http-equiv')=='Content-Security-Policy':
            self.csp=a.get('content')
        if tag=='script':
            self.tag='script';self.key=a.get('id') or ('module' if a.get('type')=='module' else None)
            assert not a.get('src'),a
        if tag=='style':
            self.tag='style';self.key=None
        if tag in ('link','img'):
            for k in ('href','src'):
                if k in a:assert a[k].startswith('data:'),a
    def handle_endtag(self,tag):
        if self.tag==tag:self.tag=None;self.key=None
    def handle_data(self,d):
        if self.tag=='style':self.styles.append(d)
        if self.tag=='script' and self.key:
            if self.key=='module':self.module.append(d)
            else:self.data[self.key]=self.data.get(self.key,'')+d
p=Parse();p.feed(single.read_text())
assert json.loads(p.data['encyclopedia-data'])==canonical
assert json.loads((folder/'encyclopedia-data.json').read_text())==canonical
media=json.loads(p.data['atlas-media-data'])
posters={u for m in media['index'].values() for u in [m['poster'],*m.get('views',[])]}
research=set(media['researchIndex'].values())
objects=set(media['objectIndex'].values())
assert len(media['index'])==71 and len(posters)==70
assert len(research)==17 and len(objects)==9
assert set(media['url'])==posters|research|objects
assert set(media['index'])|set(media['researchIndex'])=={e['id'] for e in canonical['entries']}
assert set(media['researchIndex'])=={e['id'] for e in canonical['entries'] if e['category']=='research'}
def decode(url):
    typ,b64=url.split(';base64,',1);assert typ.startswith('data:')
    return base64.b64decode(b64,validate=True)
for url,data in media['url'].items():
    name=url[2:];approved=(web/name).read_bytes()
    assert decode(data)==approved== (folder/name).read_bytes(),name
    mobile=ROOT/'art/atlas-mobile'/Path(name).name
    if mobile.exists() and mobile.read_bytes()!=approved: assert decode(data)!=mobile.read_bytes(),name
html=(web/'encyclopedia.html').read_text()
styles=re.findall(r'<link\s+rel="stylesheet"\s+href="\./([a-z0-9-]+\.css)"',html)
assert len(p.styles)==len(styles),(len(p.styles),styles)
count_css=0
for name,inline in zip(styles,p.styles):
    css=(web/name).read_text()
    assert (folder/name).read_text()==css
    originals=list(re.finditer(r'url\(\s*(["\']?)(\./assets/[a-zA-Z0-9_./-]+)\1\s*\)',css))
    urls=re.findall(r'url\("(data:[^"]+)"\)',inline)
    count_css+=len(originals)
    # Current source uses no pre-inlined data urls.
    assert len(originals)==len(urls),(name,len(originals),len(urls))
    for original,uri in zip(originals,urls):
        path=original[2][2:]
        assert decode(uri)==(web/path).read_bytes()==(folder/path).read_bytes(),path
mods=set()
imp=re.compile(r'(\bfrom\s+|\bimport\s*)(["\'])(\./[a-z0-9-]+\.js)\2')
packed=re.compile(r'(\bfrom\s+|\bimport\s*)"((?:data:text/javascript;base64,)[a-zA-Z0-9+/=]+)"')
def verify_module(name,inline):
    raw=(web/name).read_text()
    assert (folder/name).read_text()==raw,name
    mods.add(name)
    original=list(imp.finditer(raw));encoded=list(packed.finditer(inline))
    assert len(original)==len(encoded),(name,len(original),len(encoded))
    assert imp.sub('MODULE',raw).strip()==packed.sub('MODULE',inline).strip(),name
    for source,uri in zip(original,encoded):
        verify_module(source[3][2:],decode(uri[2]).decode())
verify_module('encyclopedia.js',''.join(p.module))
assert "font-src data:" in p.csp
assert "default-src 'none'" in p.csp
print(f'PASS: {len(canonical["entries"])} exact CLI entries; {len(posters)} exact master posters; {len(research)} native research images, {len(objects)} item portraits; {count_css} CSS asset references; {len(styles)} styles; {len(mods)} transitive JS modules; embedded fonts allowed.')
print('HTML:',single.stat().st_size,'bytes',hashlib.sha256(single.read_bytes()).hexdigest())
