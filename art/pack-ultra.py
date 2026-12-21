"""Pack Blender output into five lazy-loaded PNG sheets. python art/pack-ultra.py DIR"""
from pathlib import Path
from PIL import Image
import sys
dest=Path(__file__).resolve().parents[1]/'web/assets/visual'
n=192
for f in ('forge','drift','prism','bastion','neutral'):
    cols,rows,slots=(2,1,2) if f=='neutral' else (4,3,12 if f=='forge' else 11)
    sheet=Image.new('RGBA',(cols*n,rows*n))
    for i in range(slots):
        p,=Path(sys.argv[1]).glob(f'{f}-{i}-*.png')
        cell=Image.open(p).convert('RGBA')
        x,y,a,b=cell.getbbox()
        assert min(x,y,cell.width-a,cell.height-b)>1,p
        sheet.paste(cell.resize((n,n),Image.Resampling.LANCZOS),(i%cols*n,i//cols*n))
    sheet.save(dest/('ultra-'+f+'.png'),optimize=True)
