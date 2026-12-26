import re,json,hashlib,sys,os
from pathlib import Path
from PIL import Image
from collections import Counter
from zipfile import ZipFile
canonical=Path(sys.argv[1]).resolve()
archive=Path(sys.argv[2]).resolve()
os.chdir(Path(__file__).resolve().parents[1])
j=json.loads(canonical.read_text())
text=Path('web/atlas-media.js').read_text()
decode=lambda n:json.loads(re.search(r'const '+n+r'=(.*?);',text)[1])
posters=decode('index'); research=decode('researchIndex'); icons=decode('objectIndex')
entries={x['id']:x for x in j['entries']}
assert set(posters)|set(research)==set(entries)
assert len(research)==17
sizes=Counter(); hashes={}
for id in sorted(entries):
    for role, mapping in [('poster',posters),('research',research),('object',icons)]:
        if id not in mapping:continue
        raw=mapping[id]['poster'] if role=='poster' else mapping[id]
        file=Path('web')/raw
        with Image.open(file) as im:
            im.load()
            assert im.width>0 and im.height>0
            sizes[role,im.size]+=1
        hashes.setdefault(hashlib.sha256(file.read_bytes()).hexdigest(),[]).append((id,role))
print('All 78 stable entries have large asset; decoded sizes:',sizes)
print('Identical large image content:',[v for v in hashes.values() if len(v)>1 and any(x[1]=='poster' for x in v)])
for id in research:
    assert entries[id]['category']=='research'
    with Image.open(Path('web')/research[id]) as im:
        assert im.size==(768,768)
print('Exact research IDs:',', '.join(sorted(research)))
# Compare approved source art bytes semantically via independently specified ID ↔ exact source filename.

print('Archive files:',ZipFile(archive).namelist())
import numpy as np,io
expected={
 'bastion:bastion_larva':'Остов-Личинка-v2.png','bastion:bastion_cocoon':'Остов-Кокон.png',
 'bastion:bastion_pair':'Остов-Звено-v2.png','bastion:spider_pair':'Остов-Пара-Пауков-v2.png',
 'neutral:ore':'Жила-соли.png','neutral:relay':'Точка-контроля.png','bastion:yard':'Остов-Яйцеклад-оригинал.webp',
 'bastion:hatch':'Остов-Рассадник.png','bastion:flesh':'Остов-Кузница-плоти.png',
 'bastion:queen':'Остов-Королева.png','bastion:ridge':'Остов-Хребет-v4.png','bastion:stinger':'Остов-Жало.png'}
with ZipFile(archive) as z:
    for id,name in expected.items():
        approved=z.read('art/'+name);target=Path('web')/posters[id]['poster']
        prev=Image.open(io.BytesIO(approved)).convert('RGB')
        now=Image.open(target).convert('RGB')
        assert prev.size==now.size,(id,prev.size,now.size)
        err=float(np.abs(np.asarray(now).astype('int16')-np.asarray(prev).astype('int16')).mean())
        assert err<3.5,(id,err)
        print(f'{id} {now.size}, MAE={err:.3f}')
