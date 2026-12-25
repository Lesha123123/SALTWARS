#!/usr/bin/env python3
"""Build a static and optionally single-file SALTWARS encyclopedia from this checkout."""
import argparse
import base64
import json
import mimetypes
import re
import shutil
import subprocess
from pathlib import Path

ROOT = Path(__file__).resolve().parents[1]
WEB = ROOT / "web"
MODULES = ("faction-visual.js", "lore.js", "edition.js", "atlas-media.js")
MEDIA_INDEX = re.compile(r"^const index=(.*);\nconst embedded=", re.M)
POSTER = re.compile(r"\./assets/atlas/[a-z0-9_\-]+\.webp\Z")
ASSETS = ("assets/mark.svg", "assets/wordmark.svg")
IMPORT = re.compile(r"(\bfrom\s+)(['\"])\./([a-z-]+\.js)\2")
CSS_URL = re.compile(r"url\((['\"])(\./assets/[^'\"]+)\1\)")


def data_url(body, content_type):
    return "data:" + content_type + ";base64," + base64.b64encode(body).decode("ascii")


def asset_url(name, mobile_posters=None):
    kind = mimetypes.guess_type(name)[0]
    if not kind or not kind.startswith("image/"):
        raise ValueError(f"Unexpected image type: {name}")
    path = (mobile_posters / Path(name).name) if mobile_posters is not None else (WEB / name)
    return data_url(path.read_bytes(), kind)


def exactly_once(source, old, new):
    if source.count(old) != 1:
        raise ValueError(f"Unexpected encyclopedia template: {old}")
    return source.replace(old, new, 1)


def atlas_index(catalog):
    match = MEDIA_INDEX.search((WEB / "atlas-media.js").read_text(encoding="utf-8"))
    if not match:
        raise ValueError("Missing atlas media index")
    index = json.loads(match[1])
    ids = {e["id"] for e in catalog["entries"]}
    if not index or not set(index) <= ids:
        raise ValueError("Atlas media points to unknown catalog entry")
    urls = {x for v in index.values() for x in [v["poster"], *v.get("views", [])]}
    if not all(POSTER.fullmatch(x) and (WEB / x[2:]).is_file() for x in urls):
        raise ValueError("Missing or invalid atlas poster")
    return index, urls


def static_files(export, output, single, mobile=None):
    raw = subprocess.check_output(export, cwd=ROOT, timeout=90)
    catalog = json.loads(raw)
    if catalog.get("schema") != 1 or not catalog.get("version") or not catalog.get("entries"):
        raise ValueError("Invalid game catalog export")
    # JSON in HTML must never be able to close its script element.
    compact = lambda value: json.dumps(value, ensure_ascii=False, separators=(",", ":"), allow_nan=False).replace("<", "\\u003c")
    payload = compact(catalog)
    index, posters = atlas_index(catalog)
    html = (WEB / "encyclopedia.html").read_text(encoding="utf-8")
    static = exactly_once(html, "<body>", '<body data-static data-catalog="./encyclopedia-data.json">')
    css = (WEB / "encyclopedia.css").read_text(encoding="utf-8")
    css_assets = {m[2][2:] for m in CSS_URL.finditer(css)}
    images = sorted({*ASSETS, *css_assets, *(x[2:] for x in posters)})
    for name in images:
        if not (WEB / name).is_file():
            raise ValueError(f"Missing atlas or icon: {name}")

    def single_html(phone):
        def inline_import(match):
            filename = match[3]
            if filename not in MODULES:
                raise ValueError(f"Unmanaged import: {filename}")
            blob = data_url((WEB / filename).read_bytes(), "text/javascript")
            return match[1] + '"' + blob + '"'
        def inline_img(match):
            name = match[2][2:]
            if name not in css_assets:
                raise ValueError(f"Unmanaged CSS image: {name}")
            return 'url("' + asset_url(name) + '")'
        inline_css = CSS_URL.sub(inline_img, css)
        js = (WEB / "encyclopedia.js").read_text(encoding="utf-8")
        js, count = IMPORT.subn(inline_import, js)
        if count != len(MODULES) or re.search(r"</script\b", js, re.IGNORECASE):
            raise ValueError("Unexpected encyclopedia module graph")
        mobile_posters = ROOT / "art" / "atlas-mobile" if phone else None
        media = compact({"index": index, "url": {url: asset_url(url[2:], mobile_posters) for url in sorted(posters)}})
        offline = exactly_once(html, "<body>", '<body data-static>\n<script id="encyclopedia-data" type="application/json">' + payload + '</script>\n<script id="atlas-media-data" type="application/json">' + media + '</script>')
        offline = exactly_once(offline, '<link rel="stylesheet" href="./encyclopedia.css">', "<style>\n" + inline_css + "\n</style>")
        offline = exactly_once(offline, '<script src="./encyclopedia.js" type="module"></script>', '<script type="module">\n' + js + '\n</script>')
        for name in ASSETS:
            offline = offline.replace("./" + name, asset_url(name))
        return exactly_once(offline, '<meta charset="utf-8">', """<meta charset="utf-8">
  <meta http-equiv="Content-Security-Policy" content="default-src 'none'; script-src 'unsafe-inline' data:; style-src 'unsafe-inline'; img-src data:; base-uri 'none'">""")

    # Require fresh output: never overwrite unrelated user files.
    for target in (output, single, mobile):
        if target and target.exists():
            raise FileExistsError(target)
    output.mkdir(parents=True, exist_ok=False)
    (output / "index.html").write_text(static, encoding="utf-8")
    (output / "encyclopedia-data.json").write_text(payload + "\n", encoding="utf-8")
    (output / ".nojekyll").touch()
    for name in ("encyclopedia.js", "encyclopedia.css", *MODULES, *images):
        target = output / name
        target.parent.mkdir(parents=True, exist_ok=True)
        shutil.copyfile(WEB / name, target)
    for target, phone in ((single, False), (mobile, True)):
        if target:
            with target.open("x", encoding="utf-8") as file:
                file.write(single_html(phone))
    print(f"SALTWARS {catalog['version']}: {len(catalog['entries'])} entries, {len(posters)} posters -> {output}")


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("out", type=Path, help="new directory for static hosting")
    parser.add_argument("--single-html", type=Path, help="also export one self-contained HTML file")
    parser.add_argument("--mobile-html", type=Path, help="also export self-contained mobile atlas with approved optimized posters")
    parser.add_argument("--binary", type=Path, help="built from this exact checkout; default: go run")
    args = parser.parse_args()
    cmd = [str(args.binary.resolve())] if args.binary else ["go", "run", "."]
    static_files([*cmd, "-encyclopedia-json"], args.out.resolve(),
                 args.single_html.resolve() if args.single_html else None,
                 args.mobile_html.resolve() if args.mobile_html else None)


if __name__ == "__main__":
    main()
