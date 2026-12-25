#!/usr/bin/env python3
"""Sync only named encyclopedia portraits from actual Normal game sheets at a pinned Git commit."""
import argparse
import hashlib
import io
import json
import re
import subprocess
from collections import defaultdict
from pathlib import Path
from PIL import Image

ROOT = Path(__file__).resolve().parents[1]
SUMS = ROOT / 'art/atlas-media-SHA256SUMS'
CELL = 80


def sha(raw):
    return hashlib.sha256(raw).hexdigest()


def rect(slot, cols, size):
    x, y = slot % cols * size, slot // cols * size
    return (x, y, x + size, y + size)


def prepare(src, old, cols, rows, slots):
    """Replace authorized cells only. Exact includes hidden RGB at alpha=0."""
    with Image.open(io.BytesIO(src)) as src_im, Image.open(io.BytesIO(old)) as old_im:
        normal, original = src_im.convert('RGBA'), old_im.convert('RGBA')
    size = normal.width // cols
    if normal.size != (cols*size, rows*size) or original.size != (cols*CELL, rows*CELL):
        raise ValueError('Unexpected source or target atlas geometry')
    # Original UI sheets were derived from the matching Normal sheet in this
    # orientation, using a single premultiplied-alpha Lanczos downscale.
    resized = normal.resize(original.size, Image.Resampling.LANCZOS)
    next_im = original.copy()
    for slot in slots:
        r = rect(slot, cols, CELL)
        next_im.paste(resized.crop(r), r[:2])
    if next_im.tobytes() == original.tobytes():
        return old
    result = io.BytesIO()
    next_im.save(result, 'WEBP', lossless=True, quality=80, method=4, exact=True)
    raw = result.getvalue()
    # Stronger than checking a handful of sentinel cells: the entire decoded
    # sheet has to equal the old RGBA with just the selected rectangles pasted.
    with Image.open(io.BytesIO(raw)) as verify:
        if verify.convert('RGBA').tobytes() != next_im.tobytes():
            raise ValueError('Encoder changed RGBA; leave atlas untouched')
    return raw


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument('--model-commit', required=True, help='Exact 40-character accepted game source commit')
    parser.add_argument('--check', action='store_true', help='Verify selected cells and checksum only; never write')
    parser.add_argument('ids', nargs='+', help='Canonical IDs, e.g. drift:heavy')
    args = parser.parse_args()
    if not re.fullmatch('[a-f0-9]{40}', args.model_commit):
        parser.error('Supply the full model commit, not a mutable branch')
    if len(set(args.ids)) != len(args.ids):
        parser.error('Duplicate IDs')
    entries = json.loads(subprocess.check_output(
        ['node', 'packaging/atlas-icon-slots.mjs', *args.ids], cwd=ROOT))
    sheets = defaultdict(list)
    for entry in entries:
        sheets[entry['sheet']].append(entry)
    manifest = SUMS.read_bytes().decode('ascii')
    writes = {}
    for sheet, cells in sorted(sheets.items()):
        relative = 'web/assets/atlas/ui-'+sheet+'.webp'
        src = subprocess.check_output(['git', 'show', args.model_commit+':web/assets/visual/'+sheet+'.png'], cwd=ROOT)
        dst = ROOT / relative
        old = dst.read_bytes()
        line = re.compile('^([a-f0-9]{64})  '+re.escape(relative)+'$', re.M)
        if line.findall(manifest) != [sha(old)]:
            raise SystemExit('Missing, duplicate or stale checksum: '+relative)
        slots = {e['slot'] for e in cells}
        raw = prepare(src,old,cells[0]['cols'],cells[0]['rows'],slots)
        print(f'{relative} slots {sorted(slots)}: {len(old)} -> {len(raw)} bytes; SHA256 {sha(raw)}')
        if raw != old:
            writes[dst] = raw
            manifest = line.sub(sha(raw)+'  '+relative, manifest)
    if args.check and writes:
        raise SystemExit('Selected cells do not yet match the specified source; no files written')
    if writes:
        writes[SUMS]=manifest.encode('ascii')
        for path, body in writes.items():
            path.write_bytes(body)


if __name__ == '__main__':
    main()
