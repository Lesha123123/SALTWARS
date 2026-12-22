"""Build the portable server and source archives from this tree."""
from pathlib import Path
import tempfile, hashlib, subprocess, os, sys, json, zipfile, shutil
root = Path(__file__).resolve().parents[1]
os.chdir(root)
edition = 'Lite' if '--lite' in sys.argv else 'Full'
release = 'SALTWARS-3.10.0-'+edition
def digest(path):
    return hashlib.sha256(path.read_bytes()).hexdigest()

def pack(folder, name):
    output = root.parent / (release+'-'+name+'.zip')
    paths = sorted(p for p in folder.rglob('*') if p.is_file())
    checks = ''.join(f'{digest(p)}  {p.relative_to(folder).as_posix()}\n' for p in paths)
    with zipfile.ZipFile(output, 'w', compression=zipfile.ZIP_DEFLATED) as z:
        for p in paths:
            z.write(p, Path(release)/p.relative_to(folder))
        z.writestr(release+'/SHA256SUMS', checks)
    with zipfile.ZipFile(output) as z:
        assert z.testzip() is None
    print(output, output.stat().st_size, digest(output))

with tempfile.TemporaryDirectory(dir=root.parent) as temp:
    lan = Path(temp)/'lan'
    src = Path(temp)/'src'
    src.mkdir()
    for item in ['sim','web','packaging','acceptance','docs','art']:
        shutil.copytree(root/item,src/item,ignore=shutil.ignore_patterns('__pycache__','*.pyc'))
    for item in [*root.glob('*.go'),root/'go.mod',root/'README.md']:
        shutil.copy2(item,src/item.name)
    if edition=='Lite':
        visual=src/'web/assets/visual'
        for file in [*visual.glob('ultra-*.png'),*visual.glob('*-stone.webp'),visual/'growth.png',visual/'sites.png']:
            file.unlink()
        shutil.copytree(src/'art/lite',src/'web/assets',dirs_exist_ok=True)
        (src/'web/edition.js').write_text('export const lite=true;\n',encoding='utf-8')
        css=src/'web/game.css'
        css.write_text(css.read_text(encoding='utf-8').replace('sites.png','sites.webp').replace('growth.png','growth.webp'),encoding='utf-8')
        main=src/'main.go'
        main.write_text(main.read_text(encoding='utf-8').replace('SALTWARS " + appVersion','SALTWARS Lite " + appVersion'),encoding='utf-8')
    subprocess.run(['go','test','-p','2','./sim','.','-run','^TestEncyclopedia','-count=1'],
                   cwd=src,check=True)
    files = sorted(p for p in src.rglob('*') if p.is_file())
    sources = {p.relative_to(src).as_posix():digest(p) for p in files}
    binaries = {}
    for platform, target in [('windows','Windows/SALTWARS.exe'),('linux','Linux/saltwars-linux-amd64')]:
        exe = lan / target
        exe.parent.mkdir(parents=True, exist_ok=True)
        subprocess.run(['go','build','-p','4','-trimpath','-buildvcs=false','-ldflags=-s -w','-o',str(exe),'.'],
                       cwd=src,env=dict(os.environ,GOOS=platform,GOARCH='amd64',CGO_ENABLED='0'),check=True)
        binaries[exe.name]=digest(exe)
    for name in ['Start-Windows.cmd','start-linux.sh']:
        shutil.copy2(src/'packaging'/name,lan/name)
    license_dir=lan/'Лицензии'
    license_dir.mkdir()
    goroot=Path(os.fsdecode(subprocess.check_output(['go','env','GOROOT']).strip()))
    shutil.copy2(goroot/'LICENSE',license_dir/'GO-LICENSE.txt')
    shutil.copy2(src/'web/assets/Manrope-OFL.txt',license_dir)
    shutil.copy2(src/'docs/START.txt',lan/'Как играть.txt')
    guide=subprocess.check_output([sys.executable,'-B','acceptance/field_guide.py'],cwd=src)
    assert '3.10.0' in guide.decode() and 'соли' in guide.decode()
    (lan/'Полевой справочник.html').write_bytes(guide)
    meta=dict(title='SALTWARS',edition=edition,version='3.10.0',compiler=subprocess.check_output(['go','version']).decode().strip(),binary_sha256=binaries)
    for d in [lan,src]:
        (d/'VERSION.json').write_text(json.dumps(meta,ensure_ascii=False,indent=2),encoding='utf-8')
    (lan/'manifest.json').write_text(json.dumps(dict(meta,source_sha256=sources),ensure_ascii=False,indent=2),encoding='utf-8')
    pack(lan,'LAN')
    if edition=='Full':pack(src,'source')
