"""Pack only four role sheets, preserving the old embedded neutral sheet."""
import argparse
from pathlib import Path
from PIL import Image

P=argparse.ArgumentParser(description=__doc__)
P.add_argument('source',type=Path);P.add_argument('destination',type=Path);args=P.parse_args()
args.destination.mkdir(parents=True,exist_ok=True)
N=112
for f in ('forge','drift','prism','bastion'):
    sheet=Image.new('RGBA',(4*N,3*N))
    was=set()
    required=set(range(12 if f=='forge' else 11))
    for p in sorted(args.source.glob(f'{f}-*.png')):
        slot=int(p.stem.split('-')[1])
        if slot not in required or slot in was:raise ValueError((f,slot))
        was.add(slot)
        cell=Image.open(p).convert('RGBA').resize((N,N),Image.Resampling.LANCZOS)
        box=cell.getchannel('A').point(lambda a:255 if a>=96 else 0).getbbox()
        if not box or min(box[:2])<2 or max(box[2:])>110:
            raise ValueError(f'empty or touching the safety edge: {p}, {box}')
        sheet.paste(cell,(slot%4*N,(slot//4)*N))
    if was!=required:raise ValueError((f,required-was))
    sheet.save(args.destination/(f+'.png'),optimize=True)
