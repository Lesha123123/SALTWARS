#!/usr/bin/env python3
"""Build the portable, script-free illustrated handbook from docs/DESIGN.md.

Only the subset of the project's own markup used in that file is supported.
External references live in the source edition, never in the offline booklet.
"""
import base64
import html
from pathlib import Path
import re

ROOT=Path(__file__).resolve().parents[1]
DATA=ROOT/'web'/'assets'
NAV=[('start','Начало'),('ore','Соль'),('sides','Фракции'),('maps','Карты'),('keys','Команды')]


def embed(name):
    mime='font/ttf' if name.endswith('.ttf') else 'image/svg+xml'
    return 'data:'+mime+';base64,'+base64.b64encode((DATA/name).read_bytes()).decode('ascii')


def prose(s):
    return re.sub(r'\*\*(.+?)\*\*',r'<strong>\1</strong>',html.escape(s))


def table(block):
    rows=[[x.strip() for x in l.strip('|').split('|')] for l in block.splitlines()]
    names,div,*body=rows
    assert len(names)==len(div) and all(re.fullmatch('[-:]+',v) for v in div)
    result=['<table><thead><tr>']
    result.extend('<th scope="col">'+prose(v)+'</th>' for v in names)
    result.append('</tr></thead><tbody>')
    for row in body:
        assert len(row)==len(names)
        result.append('<tr><th scope="row">'+prose(row[0])+'</th>')
        result.extend('<td data-label="'+html.escape(k)+'">'+prose(v)+'</td>' for k,v in zip(names[1:],row[1:]))
        result.append('</tr>')
    return ''.join(result)+'</tbody></table>'


def section(data):
    if data.startswith('|'):
        return table(data)
    if data.startswith('- '):
        return '<ul>'+''.join('<li>'+prose(l[2:]).replace('</strong>. ', '</strong> ')+'</li>' for l in data.splitlines())+'</ul>'
    return '<p>'+prose(data)+'</p>'


def generate():
    md=(ROOT/'docs'/'DESIGN.md').read_text(encoding='utf8')
    pages=md.split('## Откуда взялись решения')[0].strip().split('\n## ')
    assert len(pages)==len(NAV)+1
    title,lead=pages[0].strip().split('\n\n')
    assert title.startswith('# ') and 'http:' not in ''.join(pages) and 'https:' not in ''.join(pages)
    nav=''.join(f'<a href="#{key}">{text}</a>' for key,text in NAV)
    chunks=[]
    for i,((key,_),page) in enumerate(zip(NAV,pages[1:]),start=1):
        heading,*items=page.strip().split('\n\n')
        chunks.append(f'<section id="{key}"><h2><i>{i:02}</i>{prose(heading)}</h2>')
        chunks.extend(section(block) for block in items)
        chunks.append('<a class="back" href="#top">Наверх ↑</a></section>')
    result='''<!doctype html>
<html lang="ru"><head>
<meta charset="utf-8"><meta name="viewport" content="width=device-width, initial-scale=1">
<meta http-equiv="Content-Security-Policy" content="default-src 'none'; img-src data:; font-src data:; style-src 'unsafe-inline'; base-uri 'none'; form-action 'none'">
<title>SALTWARS · Полевой справочник</title>
<style>
@font-face{font-family:Manrope;src:url("@FONT") format("truetype");font-style:normal;font-weight:200 800}
:root{background:#071720;color:#d9e9ee;font:16px/1.65 Manrope,Arial,sans-serif}
*{box-sizing:border-box}
body{margin:0 auto;width:min(100%,1040px);padding:30px 28px 46px}
header{--art:url("@HERO");background:linear-gradient(90deg,#061721fc 4%,#061721d9 44%,#06172120 87%),var(--art) 82% 55%/cover;border-radius:20px;overflow:hidden;padding:38px;border:1px solid #274552}
.identity{display:flex;align-items:center;gap:12px}
.identity img{display:block}
.label{color:#71dfc6;font-weight:800;letter-spacing:.13em;text-transform:uppercase;font-size:12px;margin:36px 0 0}
h1,h2,p{margin:0}
h1,h2{color:#f5fbff;font-weight:800;line-height:1.15;letter-spacing:-.02em}
h1{font-size:clamp(29px,4.6vw,47px);max-width:530px;margin:8px 0 17px}
header p{max-width:54%;font-size:15px;line-height:1.65}
nav{display:flex;flex-wrap:wrap;gap:8px 10px;margin:18px 0 42px}
a{color:#83e5cf;text-decoration:none}
nav a{display:block;border:1px solid #365764;border-radius:8px;padding:8px 16px;font-weight:700;font-size:14px}
a:hover,a:focus-visible{color:white;background:#1a3e48}
section{padding:3px 4px 22px;margin-bottom:32px;border-bottom:1px solid #24404b;scroll-margin-top:24px}
h2{display:flex;align-items:center;gap:15px;font-size:26px;margin:0 0 18px}
h2 i{font-style:normal;font-size:15px;color:#6ce7ca;letter-spacing:.06em}
section p{max-width:850px;margin:0 0 1em;color:#cadde4}
strong{color:#f3f9fc}
ul{display:grid;grid-template-columns:repeat(3,minmax(0,1fr));gap:13px;list-style:none;margin:0 0 20px;padding:0}
li{background:#0d252f;border-top:3px solid #65dfc8;border-radius:6px;padding:16px;font-size:15px}
li strong{display:block;font-size:19px;margin-bottom:6px}
li:nth-child(2){border-color:#f5bf75}
li:nth-child(3){border-color:#a29cff}
table{width:100%;border-spacing:0;border-collapse:separate;overflow:hidden;border:1px solid #284650;border-radius:11px;margin-bottom:18px;text-align:left;font-size:15px}
td,th{padding:13px 15px;vertical-align:top}
thead th{color:#a7c7d0;background:#0d232e;font-size:13px}
tbody th{color:#9ff0dd;min-width:145px;font-weight:700}
tbody tr:nth-child(2n){background:#102631}
td{font-variant-numeric:tabular-nums}
#sides tbody th{min-width:120px}
#sides td{overflow-wrap:anywhere}
#sides td:nth-child(3){color:#ffd18b}
#keys tbody th{width:32%}
.back,footer{font-size:13px;color:#97b9c3}
@media(max-width:820px){
 body{padding:14px 15px 32px}
 header{padding:26px;background-position:72% 45%}
 header p{max-width:75%}
 ul{grid-template-columns:1fr}
 li strong{display:block}
 td,th{padding:11px}
 tbody th{min-width:105px}
}
@media(max-width:680px){
 header{padding:19px;background-image:linear-gradient(0deg,#061721fa 28%,#0617219c 65%,#06172147),var(--art)}
 header p{max-width:none;font-size:14px}
 .label{margin-top:70px;font-size:11px}
 nav{margin:14px 0 28px;gap:7px}
 nav a{flex:auto;text-align:center;padding:7px 10px;font-size:13px}
 tbody th{min-width:0}
 section{margin-bottom:20px}h2{font-size:22px;gap:10px}
 section p,li{font-size:15px}
 table,tbody,tr,th,td{display:block}
 thead{display:none}
 tr{padding:13px}
 #keys tbody th{width:100%}
 tbody th{padding:0 0 3px}
 td{padding:2px 0;white-space:normal!important}
 td:before{content:attr(data-label) ": ";color:#a7c7d0;font-size:13px}
 #keys td:before{content:""}
}
@media print{
 :root{background:white;color:#142d37;font-size:11pt}
 body{padding:0}
 header,section,td,th,li,header p,section p,h1,h2,strong,h2 i{background:none!important;color:#142d37!important}
 header{padding:0;border:0}
 nav,.back,.identity,footer{display:none}
 .label{margin:0;color:#365764}
 header p{max-width:none}
 h1{font-size:24pt}h2{font-size:17pt;margin:13px 0}
 section{padding:0 0 8px;margin:0 0 15px}
 tr,li,h2{break-inside:avoid}
 h2{break-after:avoid}
 table,td,th,li{font-size:10pt}td,th{padding:6px}
 ul{display:block}li{padding:5px;border:0}li strong{display:inline;font-size:11pt}
}
</style></head>
<body id="top">
<header>
<div class="identity"><img width="29" height="29" alt="" src="@MARK"><img width="128" alt="SALTWARS" src="@WORD"></div>
<div class="label">Полевой справочник</div>
<h1>@TITLE</h1><p>@LEAD</p>
</header>
<nav aria-label="Содержание">@NAV</nav>
<main>@CHAPTERS</main>
<footer>Для запуска игры на Windows откройте Start-Windows.cmd в распакованной папке.</footer>
</body></html>'''
    for key,value in {'@FONT':embed('Manrope.ttf'),'@HERO':embed('plateau.svg'),
                      '@WORD':embed('wordmark.svg'),'@MARK':embed('mark.svg'),
                      '@TITLE':prose(title[2:]),'@LEAD':prose(lead),'@CHAPTERS':''.join(chunks),'@NAV':nav}.items():
        result=result.replace(key,value)
    return result.encode('utf-8')


if __name__=='__main__':
    import sys
    sys.stdout.buffer.write(generate())
