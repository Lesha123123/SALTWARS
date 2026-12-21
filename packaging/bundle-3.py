#!/usr/bin/env python3
"""Reproducible offline game and source ZIP; no repository/Git access required."""
import argparse
import hashlib
import http.client
import importlib.util
import json
from pathlib import Path,PurePosixPath
import re
import signal
import stat
import subprocess
import sys
import tempfile
from urllib.parse import urlsplit
import zipfile

ROOT=Path(__file__).resolve().parents[1]
VERSION='3.2.3'
BASE='f34fec63e16f0a7bed529cd4d7ddd9ac819709dba39b6a8df6b8518618db7d80'
BASE_MANIFEST='0cd64c5ef6112280e33b3dc6d0cdc8405163ca05c31761966a6d08211ec80073'
PREVIOUS_RELEASE='97b28192bb84e5d353d4683e07b854a382f396188e2a7ad312ae44fe41ca062e'
PREVIOUS_SOURCE='4406817d9a2ec41beb34bb603fca7d28ec9e98ad317907536f4037aaa1ee8d65'
DATE=(2026,12,18,0,0,0)
PREFIX='Kald-'+VERSION
LINUX='Linux/kald-linux-amd64'
WINDOWS='Windows/Kald.exe'

def require(ok,what):
    if not ok:raise RuntimeError(what)

def mod(name,path):
    spec=importlib.util.spec_from_file_location(name,ROOT/path)
    obj=importlib.util.module_from_spec(spec);spec.loader.exec_module(obj)
    return obj

release=mod('release3_base','packaging/build-release.py')
guide=mod('release3_guide','acceptance/field_guide.py')
def digest(blob):return hashlib.sha256(blob).hexdigest()
def js(val):return (json.dumps(val,ensure_ascii=False,indent=2,sort_keys=True)+'\n').encode()
def filenames(f):return {k:digest(v) for k,v in sorted(f.items())}
def summed(f):return ''.join(f'{h}  {k}\n' for k,h in filenames(f).items()).encode()

def portable(name):
    p=PurePosixPath(name)
    return not p.is_absolute() and all(t not in ('.','..') for t in p.parts) and '\\' not in name

def writezip(path,files,execute):
    require(len(files)==len({name.casefold() for name in files}),'case collision')
    with zipfile.ZipFile(path,'x') as z:
        for name,body in sorted({**files,'SHA256SUMS':summed(files)}.items()):
            require(portable(name),name)
            f=zipfile.ZipInfo(PREFIX+'/'+name,DATE)
            f.create_system=3
            f.external_attr=(stat.S_IFREG|(0o755 if name in execute else 0o644))<<16
            z.writestr(f,body,compress_type=zipfile.ZIP_DEFLATED,compresslevel=9)

def verified(path,folder):
    with zipfile.ZipFile(path) as z:
        require(z.testzip() is None,'bad CRC')
        require(all(portable(n) and n.startswith(PREFIX+'/') for n in z.namelist()),'unsafe ZIP path')
        files={e.filename.split('/',1)[1]:z.read(e) for e in z.infolist()}
        require(len(files)==len(z.infolist()),'duplicate ZIP path')
        checks=files.pop('SHA256SUMS')
        require(checks==summed(files),'checksum mismatch')
        z.extractall(folder)
        for name,body in files.items():
            require((folder/PREFIX/name).read_bytes()==body,name)
    return folder/PREFIX,files

def clean_run(archive,expected):
    # Normal extraction without execute bits, from a path containing spaces.
    with tempfile.TemporaryDirectory(prefix='Release Clean Extraction ') as temp:
        d,files=verified(archive,Path(temp))
        exe=d/LINUX
        exe.chmod(0o644)
        ver=subprocess.run(['sh',str(d/'start-linux.sh'),'--version','-addr','not-an-address','-open=true'],cwd=Path(temp),
                           stdin=subprocess.DEVNULL,capture_output=True,text=True,encoding='utf-8',timeout=4)
        require(ver.returncode==0 and ver.stdout=='Кальд '+VERSION+'\n' and not ver.stderr,
                f'unexpected version output: {ver}')
        require(exe.stat().st_mode&stat.S_IXUSR,'version launcher did not recover executable bit')
        exe.chmod(0o644)
        process=subprocess.Popen(['sh',str(d/'start-linux.sh'),'-addr','127.0.0.1:0','-open=false'],cwd=Path(temp),
                                 stdin=subprocess.DEVNULL,stdout=subprocess.PIPE,stderr=subprocess.STDOUT,text=True,
                                 encoding='utf-8')
        try:
            banner=process.stdout.readline()
            addr=process.stdout.readline()
            require(banner.startswith('КАЛЬД '+VERSION+' '),banner)
            url=re.search(r'http://127\.0\.0\.1:\d+',addr)[0]
            up=urlsplit(url)
            require(exe.stat().st_mode&stat.S_IXUSR,'launcher did not recover executable bit')
            con=http.client.HTTPConnection(up.hostname,up.port,timeout=5)
            try:
                for name in sorted(release.WEB):
                    con.request('GET','/'+name)
                    rsp=con.getresponse()
                    require(rsp.status==200 and rsp.read()==expected['web/'+name],name)
                con.request('GET','/')
                rsp=con.getresponse();home=rsp.read()
                require(rsp.status==200 and b'<title>'+('Кальд ·'.encode()) in home,'brand not on actual entry page')
            finally:con.close()
        finally:
            if process.poll() is None:process.send_signal(signal.SIGINT)
            try:process.wait(timeout=8)
            except subprocess.TimeoutExpired:
                process.kill();process.wait();raise
            process.stdout.close()
        require(process.returncode==0,'server refused normal shutdown')
        return {'local_url_used':url,'launch':'sh ./start-linux.sh','started_from_clean_extraction_with_spaces':True,'launch_from_other_cwd':True,
                'execute_bit_recovered':True,'matching_static_GETs':len(release.WEB)+1,'graceful_exit':True,
                'files_verified':len(files),'version_flag':ver.stdout.strip(),'version_using_invalid_bind':True,'version_stderr_empty':True}

def source_files(expected,version):
    # Curated exact build inputs plus portable sources of this release only.
    current={**expected}
    for folder in ('','sim','acceptance/defense','acceptance/economy','acceptance/muster'):
        for p in (ROOT/folder).glob('*.go'):
            if 'profile' not in p.stem:current[p.relative_to(ROOT).as_posix()]=p.read_bytes()
    for path in ('README.md','docs/START.txt','docs/DESIGN.md','docs/RELEASE-3.2.3.md','docs/MAPS.md','docs/SKIRMISH.md',
                 'packaging/build-release.py','packaging/bundle-3.py','packaging/start-linux.sh','packaging/Start-Windows.cmd',
                 'acceptance/field_guide.py','art/bake-visual-pass.py','art/bake-factions.py','art/pack-visual-pass.py',
                 'art/bake-dams-cast.py','art/bake-dams-uv.py','art/DAMS-BAKE.md'):
        current[path]=(ROOT/path).read_bytes()
    current['VERSION.json']=version
    private=(b'/workspace/'+b'scratch/',b'/home/'+b'agent/',b'.codex/'+b'sessions/')
    require(not any(t in b for k,b in current.items() if k.endswith(('.py','.go','.sh','.md','.txt')) for t in private),
            'private path in source')
    return current

def bundle(out,port):
    require(not out.exists() or not any(out.iterdir()),'use a new empty output folder')
    out.mkdir(parents=True,exist_ok=True)
    expected=release.select_sources()
    with tempfile.TemporaryDirectory(prefix='release-3-build-') as td:
        staging=Path(td)/'engine'
        release.build(staging,port)
        staged=json.loads((staging/'manifest.json').read_text())
        version=js({'title':'Кальд','version':VERSION,'platforms':{'windows':WINDOWS,'linux':LINUX},
                    'base_binary_sha256':BASE,'base_manifest_sha256':BASE_MANIFEST,'previous_release_lan_sha256':PREVIOUS_RELEASE,'previous_release_source_sha256':PREVIOUS_SOURCE,'assets':'Visual Pass V1; Dams terrain','dams_png_sha256':digest(expected['web/assets/visual/dams-baked.png']),
                    'compiler':staged['go'],'binary_sha256':staged['binary_sha256']})
        manifest={**staged,'release':VERSION,'title':'Кальд','base_binary_sha256':BASE,
                  'base_manifest_sha256':BASE_MANIFEST,'previous_release_lan_sha256':PREVIOUS_RELEASE,'previous_release_source_sha256':PREVIOUS_SOURCE,'lan_archive_targets':[WINDOWS,LINUX]}
        gamefiles={WINDOWS:(staging/'Kald.exe').read_bytes(),LINUX:(staging/'kald-linux-amd64').read_bytes(),
                   'Start-Windows.cmd':(ROOT/'packaging/Start-Windows.cmd').read_bytes(),
                   'start-linux.sh':(ROOT/'packaging/start-linux.sh').read_bytes(),
                   'Как начать.txt':b'\xef\xbb\xbf'+(ROOT/'docs/START.txt').read_bytes(),
                   'Полевой справочник.html':guide.generate(),'VERSION.json':version,'manifest.json':js(manifest),
                   'Лицензии/GO-LICENSE.txt':(staging/'GO-LICENSE.txt').read_bytes(),
                   'Лицензии/Manrope-OFL.txt':(staging/'Manrope-OFL.txt').read_bytes()}
        source=source_files(expected,version)
        game=out/(PREFIX+'-LAN.zip');src=out/(PREFIX+'-source.zip')
        writezip(game,gamefiles,{LINUX,'start-linux.sh'})
        writezip(src,source,{'packaging/start-linux.sh'})
        run=clean_run(game,expected)
        # Verify every source byte after extraction, then rebuild both
        # binaries using only the exported release inputs.
        with tempfile.TemporaryDirectory(prefix='Release Clean Source ') as fresh:
            work,checked=verified(src,Path(fresh))
            subprocess.run([sys.executable,'-B','packaging/build-release.py',str(Path(fresh)/'engine'),'--port',str(port)],
                           cwd=work,check=True,stdout=subprocess.PIPE)
            rebuilt=json.loads((Path(fresh)/'engine/manifest.json').read_text())
            require(rebuilt['binary_sha256']==staged['binary_sha256'],'both clean source builds must reproduce exact binaries')
            for name in (LINUX,WINDOWS):
                require((Path(fresh)/'engine'/Path(name).name).read_bytes()==gamefiles[name], 'clean source bytes differ: '+name)
            require(rebuilt['source_sha256']==staged['source_sha256'],'build inputs differ')
        (out/'VERSION.json').write_bytes(version)
        report={'title':'Кальд','version':VERSION,'base_binary_sha256':BASE,'base_manifest_sha256':BASE_MANIFEST,'previous_release_lan_sha256':PREVIOUS_RELEASE,'previous_release_source_sha256':PREVIOUS_SOURCE,
                'files':{f.name:{'bytes':f.stat().st_size,'sha256':digest(f.read_bytes())} for f in (game,src)},
                'binaries':{k:v for k,v in staged['binary_sha256'].items()},'source_entries':len(checked),
                'linux_actual':run,'windows_cross_build':{'target':'GOOS=windows GOARCH=amd64','format':'PE32+ AMD64 console',
                'embedded_files_verified':len(release.WEB),'exe_not_run_on_windows':True},
                'both_binaries_reproduced_from_source_zip':True,'physical_lan_checked':False,'radeon_r7_checked':False}
        (out/'release-proof.json').write_bytes(js(report))
        (out/'SHA256SUMS').write_bytes(summed({f.name:f.read_bytes() for f in (game,src)}))
        print(js(report).decode())

if __name__=='__main__':
    p=argparse.ArgumentParser(description=__doc__)
    p.add_argument('out',type=Path);p.add_argument('--port',type=int,default=31930)
    a=p.parse_args();bundle(a.out.resolve(),a.port)
