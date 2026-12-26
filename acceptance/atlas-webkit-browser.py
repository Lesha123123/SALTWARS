#!/usr/bin/env python3
import ctypes as c, gi, time, json, sys, os
from pathlib import Path
gi.require_version('Gtk','3.0')
from gi.repository import Gtk,GLib,Gdk
from gi._gi import pygobject_new_full
P=c.c_void_p; C=c.c_char_p; I=c.c_int; D=c.c_double
webkit=c.CDLL('libwebkit2gtk-4.1.so.0')
jsc=c.CDLL('libjavascriptcoregtk-4.1.so.0')
gobj=c.CDLL('libgobject-2.0.so.0'); glib=c.CDLL('libglib-2.0.so.0')
xlib=c.CDLL('libX11.so.6'); xtest=c.CDLL('libXtst.so.6')
def proto(lib,n,args,ret=None):
 f=getattr(lib,n);f.argtypes=args;f.restype=ret;return f
view_new=proto(webkit,'webkit_web_view_new',[],P)
load_uri=proto(webkit,'webkit_web_view_load_uri',[P,C])
zoom=proto(webkit,'webkit_web_view_set_zoom_level',[P,D])
is_loading=proto(webkit,'webkit_web_view_is_loading',[P],I)
ready_cb=c.CFUNCTYPE(None,P,P,P)
eval_js=proto(webkit,'webkit_web_view_evaluate_javascript',[P,C,c.c_ssize_t,C,C,P,ready_cb,P])
eval_finish=proto(webkit,'webkit_web_view_evaluate_javascript_finish',[P,P,c.POINTER(P)],P)
value_json=proto(jsc,'jsc_value_to_json',[P,c.c_uint],P)
unref=proto(gobj,'g_object_unref',[P])
free=proto(glib,'g_free',[P])
xopen=proto(xlib,'XOpenDisplay',[C],P)
xsync=proto(xlib,'XSync',[P,I],I)
xkeysym=proto(xlib,'XStringToKeysym',[C],c.c_ulong)
xkeycode=proto(xlib,'XKeysymToKeycode',[P,c.c_ulong],c.c_uint8)
xmotion=proto(xtest,'XTestFakeMotionEvent',[P,I,I,I,c.c_ulong],I)
xbutton=proto(xtest,'XTestFakeButtonEvent',[P,c.c_uint,I,c.c_ulong],I)
xkey=proto(xtest,'XTestFakeKeyEvent',[P,c.c_uint,I,c.c_ulong],I)
def pump(n=.10):
 end=time.monotonic()+n
 while time.monotonic()<end:
  while Gtk.events_pending():Gtk.main_iteration_do(False)
  time.sleep(.006)
class Browser:
 def __init__(self,w,h,z=1):
  self.w,self.h,self.z=w,h,z
  self.ptr=view_new();self.obj=pygobject_new_full(self.ptr,False)
  self.win=Gtk.Window();self.win.set_decorated(False);self.win.set_resizable(False);self.win.move(0,0);self.win.set_default_size(w,h);self.obj.set_size_request(w,h);self.win.add(self.obj);self.win.show_all();self.win.present()
  self.x=xopen(None);assert self.x
  zoom(self.ptr,z);pump(.3)
 def eval(self,src,timeout=15):
  ans=[]
  @ready_cb
  def callback(a,res,user):
   err=P();v=eval_finish(self.ptr,res,c.byref(err))
   if not v:
    ans.append((False,'WebKit evaluation failed: '+str(err.value)));return
   q=value_json(v,0)
   try:
    ans.append((True,json.loads(c.string_at(q).decode()) if q else None))
   except Exception as e:ans.append((False,str(e)))
   finally:
    if q:free(q)
    unref(v)
  b=src.encode()
  eval_js(self.ptr,b,len(b),None,None,None,callback,None)
  until=time.monotonic()+timeout
  while not ans and time.monotonic()<until:pump(.025)
  if not ans:raise RuntimeError('evaluation timeout')
  if not ans[0][0]:raise RuntimeError(ans[0][1]+' | '+src[:150])
  return ans[0][1]
 def wait(self,expr,timeout=25):
  until=time.monotonic()+timeout
  while time.monotonic()<until:
   try:
    if self.eval(expr):return
   except RuntimeError:pass
   pump(.12)
  raise AssertionError('timeout '+expr)
 def goto(self,url):
  load_uri(self.ptr,url.encode());pump(.5)
  self.wait("!!document.getElementById('atlas')&&!document.getElementById('atlas').hidden")
  pump(.2)
 def zoom(self,z):self.z=z;zoom(self.ptr,z);pump(.25)
 def screenshot(self,target):
  pump(.45)
  pix=Gdk.pixbuf_get_from_window(self.obj.get_window(),0,0,self.w,self.h)
  assert pix;pix.savev(str(target),'png',[],[])
 def click(self,selector):
  q=json.dumps(selector)
  self.eval(f"document.querySelector({q}).scrollIntoView({{block:'center',behavior:'instant'}});true");pump(.22)
  xy=self.eval(f"(()=>{{let r=document.querySelector({q}).getBoundingClientRect();return [r.left+r.width/2,r.top+r.height/2]}})()")
  self.move(*xy)
  xbutton(self.x,1,1,0);xbutton(self.x,1,0,0);xsync(self.x,0);pump(.32)
 def move(self,x,y):
  xmotion(self.x,0,round(x*self.z),round(y*self.z),0);xsync(self.x,0);pump(.18)
 def key(self,name):
  k=xkeycode(self.x,xkeysym(name.encode()));assert k
  xkey(self.x,k,1,0);xkey(self.x,k,0,0);xsync(self.x,0);pump(.22)
 def close(self):self.win.destroy();pump(.15)
# The local WebKitGTK runtime is an alternative real engine when the bundled
# Chromium executable is missing. This runner uses actual native XTest mouse
# and key events, evaluates live element geometry, and captures real pixels.
# It creates no browser credentials or external tabs. Start local Xorg dummy
# and SALTWARS in the same execution environment. This is not Chrome evidence.
RASES=('forge','drift','prism','bastion')
SAMPLES={
 'forge':('forge:field_repair','forge:suppressor','forge:yard'),
 'drift':('drift:interception','drift:interceptor','drift:yard'),
 'prism':('prism:deep_sight','prism:observer','prism:yard'),
 'bastion':('bastion:mother','bastion:bastion_larva','bastion:hq')
}
def check(b,expr,desc):
 value=b.eval(expr)
 assert value,desc
 return value
def box_checks(b,stage):
 result=b.eval("""(()=>{
  const bad=[],overflow=document.documentElement.scrollWidth-innerWidth;
  for(const host of document.querySelectorAll('.detail h2,.race-scene-title,.ostov-name,.race-catalog-name')){
   const parent=host.closest('.dossier-copy,.race-scene-caption,.ostov-caption,.race-catalog-copy')||host.parentElement;
   const hb=host.getBoundingClientRect(),pb=parent.getBoundingClientRect();
   if(!hb.width||!hb.height)continue;
   const r=document.createRange();r.selectNodeContents(host);
   if(host.matches('.art-dossier h2')&&host.textContent.trim().split(/\\s+/).length===1&&r.getClientRects().length>1)bad.push(['SPLIT WORD',host.textContent]);
   for(const box of r.getClientRects()){
    if(box.left<pb.left-2||box.right>pb.right+2)bad.push([host.textContent,pb.left,pb.right,box.left,box.right]);
    if(host.matches('.art-dossier h2')){
     const poster=host.closest('.art-dossier').querySelector('.hero-poster,.hero-research-art'),p=poster?.getBoundingClientRect();
     if(p&&Math.min(box.right,p.right)-Math.max(box.left,p.left)>2&&Math.min(box.bottom,p.bottom)-Math.max(box.top,p.top)>2)bad.push(['ART OVERLAP',host.textContent]);
    }
   }
  }
  return {width:innerWidth,height:innerHeight,overflow,bad}
 })()""")
 assert result['overflow']<=2,(stage,result)
 assert not result['bad'],(stage,result)
 return result
def jump(b,anchor,click=True):
 if click:
  b.click('#catalog [data-section="'+anchor+'"]')
  b.wait(f"document.querySelector('#catalog [data-section={json.dumps(anchor)}]').getAttribute('aria-current')==='location'")
 b.eval(f"document.getElementById({json.dumps(anchor)}).scrollIntoView({{block:'start',behavior:'instant'}});true");pump(.16)
 b.wait(f"(()=>{{let r=document.getElementById({json.dumps(anchor)}).getBoundingClientRect(),tools=document.getElementById('tools'),bar=getComputedStyle(tools).position==='sticky'?tools.getBoundingClientRect().bottom:0;return r.top>=bar-3&&r.top<innerHeight}})()")
def open_entry(b,id,scope,mouse=False):
 if mouse:b.click('.race-catalog-card[data-entry="'+id+'"]')
 else:
  h='#entry='+id.replace(':','%3A')+'&scope='+scope
  b.eval(f"location.hash={json.dumps(h)};true")
 b.wait("document.body.classList.contains('is-entry')&&new URLSearchParams(location.hash.slice(1)).get('entry')==="+json.dumps(id))
 b.wait("!!document.querySelector('.detail .dossier h2')")
 pump(.1)
def close_entry(b,scope):
 b.eval("location.hash="+json.dumps('#faction='+scope if scope!='all' else '#')+";true")
 b.wait("!document.body.classList.contains('is-entry')&&!!document.getElementById('race-catalog')")
def ready_images(b,selector,expected=None):
 q=json.dumps(selector)
 b.wait(f"(()=>{{let a=[...document.querySelectorAll({q})].filter(x=>{{const r=x.getBoundingClientRect();return r.top<innerHeight&&r.bottom>0}});return a.length&&a.every(x=>x.complete&&x.naturalWidth>0)}})()")
 sizes=b.eval(f"[...document.querySelectorAll({q})].filter(x=>x.complete&&x.naturalWidth>0).map(x=>[x.naturalWidth,x.naturalHeight])")
 if expected:assert all(x==expected for x in sizes),(selector,sizes)
 return sizes
def run_matrix(out,url,catalog):
 rows,counts=[],{'race':0,'research':0,'entry':0,'keyboard':0}
 configurations=[(1366,768,1),(1366,768,1.25),(1366,768,1.5),
                 (1920,1080,1),(1920,1080,1.25),(1920,1080,1.5),
                 (740,680,1)]
 if os.environ.get("ATLAS_TEST_CONFIGS"):
  requested=set(os.environ["ATLAS_TEST_CONFIGS"].split(","))
  configurations=[(w,h,z) for w,h,z in configurations if f"{w}x{h}-{int(z*100)}" in requested]
  assert configurations,requested
 for width,height,z in configurations:
  tag=f'{width}x{height}-{int(z*100)}'
  b=Browser(width,height,z);b.goto(url)
  if not rows:print(b.eval("navigator.userAgent"),flush=True)
  # Real mouse activation of each race tab. Every enabled high-resolution
  # square image must also keep a matching intrinsic 768px media asset.
  for race in RASES:
   b.click('#factions [data-house="'+race+'"]')
   b.wait("document.body.dataset.house==="+json.dumps(race)+"&&!document.body.classList.contains('is-entry')")
   b.eval('scrollTo(0,0);true');pump(.15)
   counts['race']+=1
   rows.append({'stage':tag+' '+race+' overview',**box_checks(b,tag+' overview '+race)})
   b.screenshot(out/f'{tag}-{race}-overview.png')
   if race=='bastion':
    geometry=b.eval("""(()=>{const stage=document.querySelector('.ostov-stage'),grid=stage.querySelector('.ostov-features'),w=stage.clientWidth;
     return {width:w,overflow:getComputedStyle(grid).overflow,rect:[stage.clientWidth,stage.clientHeight],cards:[...grid.children].map(e=>[e.offsetLeft,e.offsetTop,e.offsetWidth,e.offsetHeight]),visible:[...grid.querySelectorAll('.ostov-lobe')].map(e=>getComputedStyle(e).display)}})()""")
    if geometry['width']>870:
     assert geometry['overflow']=='visible',geometry
     assert geometry['visible'][0]!='none' and geometry['visible'][2]!='none',geometry
     assert all(y+h<=geometry['rect'][1]+1 and x+w<=geometry['rect'][0]+1 for x,y,w,h in geometry['cards']),geometry
    else:assert all(x=='none' for x in geometry['visible']),geometry
    rows[-1]['ostov']=geometry
   jump(b,'race-research')
   expected=sum(x['category']=='research' and x['faction']==race for x in catalog['entries'])
   check(b,f"document.querySelectorAll('#race-research .race-catalog-card[data-category=research]').length==={expected}",'research count '+race)
   ready_images(b,'#race-research img.atlas-research-large',[768,768])
   shapes=b.eval("""[...document.querySelectorAll('#race-research .race-catalog-art')].map(e=>[Math.round(e.getBoundingClientRect().width),Math.round(e.getBoundingClientRect().height)])""")
   assert all(abs(w-h)<=2 for w,h in shapes),(tag,race,shapes)
   check(b,"[...document.querySelectorAll('#race-research .race-catalog-card')].every(e=>!e.querySelector('.race-catalog-role')||!['Исследование','Эволюция'].includes(e.querySelector('.race-catalog-role').textContent))",'duplicate role')
   counts['research']+=expected
   rows.append({'stage':tag+' '+race+' research',**box_checks(b,tag+' research '+race),'squares':shapes})
   b.screenshot(out/f'{tag}-{race}-research.png')
   # A real pointer-opened card must not focus a static heading or show a
   # bright border. At least one actual ordinary detail per race and viewport.
   key=SAMPLES[race][0];open_entry(b,key,race,mouse=True)
   counts['entry']+=1
   check(b,"document.body.dataset.atlasInput==='pointer'&&document.activeElement.tagName!=='H2'&&getComputedStyle(document.querySelector('.detail h2')).outlineStyle==='none'",'pointer focus '+race)
   rows.append({'stage':tag+' '+key,**box_checks(b,tag+' '+key)})
   ready_images(b,'.detail .hero-poster,.detail img.hero-research-art')
   b.screenshot(out/f'{tag}-{race}-detail.png')
   if race=='bastion':
    b.eval("document.querySelector('.requirements').scrollIntoView({block:'center',behavior:'instant'});true");pump(.25)
    requirements=b.eval("""(()=>{const q=document.querySelector('.requirements');return {text:q.textContent,links:[...q.querySelectorAll('.requirement-link')].map(e=>({height:e.getBoundingClientRect().height,text:e.textContent}))}})()""")
    assert '«Мутатор»' not in requirements['text'] and 'Мутатор' in requirements['text'],requirements
    assert all(x['height']<=34 for x in requirements['links']),requirements
    b.screenshot(out/f'{tag}-bastion-requirements.png')
   b.click('.back-catalog');b.wait("!document.body.classList.contains('is-entry')")
   check(b,"document.body.dataset.atlasInput==='pointer'&&getComputedStyle(document.activeElement).outlineStyle==='none'",'mouse back focus '+race)
   # Actual native keyboard navigation from restored catalog link.
   b.key('Tab');b.wait("document.body.dataset.atlasInput==='keyboard'")
   # A one-card research section is the last tab stop; native browser focus
   # may visit the webview/viewport before wrapping to the next link.
   for attempt in range(5):
    k=b.eval("({tag:document.activeElement.tagName,style:getComputedStyle(document.activeElement).outlineStyle})")
    if k['tag'] not in ('BODY','HTML') and k['style']!='none':break
    b.key('Tab')
   assert k['tag'] not in ('BODY','HTML') and k['style']!='none',(tag,race,k)
   counts['keyboard']+=1
   # Exercise regular nonresearch long/short cards, not just the new art.
   if z==1:
    for id in SAMPLES[race][1:]:
     open_entry(b,id,race);counts['entry']+=1;box_checks(b,tag+' '+id)
     ready_images(b,'.detail img.hero-poster,.detail img.hero-research-art')
     b.screenshot(out/f'{tag}-{id.replace(":","-")}.png');close_entry(b,race)
  b.close()
  print('PASS',tag,flush=True)
 # Every canonical record via the real hash route on the actual server.
 b=Browser(1366,768,1);b.goto(url)
 for item in catalog['entries']:
  id=item['id'];open_entry(b,id,item.get('faction') or 'all')
  check(b,"document.querySelector('.detail h2').textContent==="+json.dumps(item['name']),id+' canonical title')
  box_checks(b,id)
  real=b.eval("!!document.querySelector('.detail .hero-poster,.detail .hero-research-art,.detail .atlas-pair-pictures')")
  assert real,id+' has no large subject'
  counts['entry']+=1
 b.close()
 (out/'browser-result.json').write_text(json.dumps({'engine':'WebKitGTK 4.1','configurations':configurations,'counts':counts,'geometry':rows},ensure_ascii=False,indent=2))
 print('PASS real browser',counts,flush=True)
if __name__=='__main__':
 out=Path(sys.argv[1]);out.mkdir(exist_ok=True,parents=True)
 run_matrix(out,sys.argv[2],json.loads(Path(sys.argv[3]).read_text()))
