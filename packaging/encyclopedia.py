#!/usr/bin/env python3
"""Export the current canonical game catalog and all local Atlas dependencies."""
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
MEDIA_INDEX = re.compile(r"^const index=(.*);\nconst embedded=", re.M)
POSTER = re.compile(r"\./assets/atlas/[a-z0-9_\-]+\.webp\Z")
ASSETS = ("assets/mark.svg", "assets/wordmark.svg")
IMPORT = re.compile(r"(\bfrom\s+|\bimport\s*)(['\"])(\./[a-z0-9-]+\.js)\2")
STYLESHEET = re.compile(r'<link\s+rel="stylesheet"\s+href="(\./[a-z0-9-]+\.css)"\s*/?>')
CSS_URL = re.compile(r'url\(\s*(["\']?)(\./assets/[a-zA-Z0-9_./-]+)\1\s*\)')
LOCAL = re.compile(r"(?:[a-zA-Z0-9_-]+/)*[a-zA-Z0-9_-]+\.[a-zA-Z0-9]+\Z")
FONT_MIMES = {".ttf": "font/ttf", ".otf": "font/otf", ".woff": "font/woff", ".woff2": "font/woff2"}


def data_url(body, content_type):
    return "data:" + content_type + ";base64," + base64.b64encode(body).decode("ascii")


def local_path(name):
    if not LOCAL.fullmatch(name):
        raise ValueError(f"Invalid local Atlas asset: {name}")
    path = WEB / name
    if not path.is_file() or not path.resolve().is_relative_to(WEB.resolve()):
        raise ValueError(f"Missing or unsafe Atlas asset: {name}")
    return path


def asset_url(name, mobile_posters=None):
    kind = FONT_MIMES.get(Path(name).suffix, mimetypes.guess_type(name)[0])
    if not kind or not kind.startswith(("image/", "font/")):
        raise ValueError(f"Unexpected Atlas asset type: {name}")
    path = (mobile_posters / Path(name).name) if mobile_posters is not None else local_path(name)
    return data_url(path.read_bytes(), kind)


def exactly_once(source, old, new):
    if source.count(old) != 1:
        raise ValueError(f"Unexpected encyclopedia template: {old}")
    return source.replace(old, new, 1)


def atlas_index(catalog):
    match = MEDIA_INDEX.search(local_path("atlas-media.js").read_text(encoding="utf-8"))
    if not match:
        raise ValueError("Missing atlas media index")
    index = json.loads(match[1])
    ids = {e["id"] for e in catalog["entries"]}
    if not index or not set(index) <= ids:
        raise ValueError("Atlas media points to unknown catalog entry")
    urls = {x for v in index.values() for x in [v["poster"], *v.get("views", [])]}
    if not all(POSTER.fullmatch(x) for x in urls):
        raise ValueError("Missing or invalid atlas poster")
    for x in urls:
        local_path(x[2:])
    return index, urls


def supplemental_media(catalog):
    """Native square research art and stable-ID compact object portraits.

    These are Atlas-only assets, independent of the graphics preset and of
    the old mobile poster directory. The canonical catalog decides which
    IDs exist; a stale, missing or category-mismatched mapping fails export.
    """
    source = local_path("atlas-media.js").read_text(encoding="utf-8")
    entries = {e["id"]: e for e in catalog["entries"]}
    result = {}
    for name, directory in (("researchIndex", "research-art"), ("objectIndex", "object-icons")):
        match = re.search(rf"^const {name}=(.*);$", source, re.M)
        if not match:
            raise ValueError(f"Missing Atlas {name}")
        mapping = json.loads(match[1])
        if set(mapping) - entries.keys():
            raise ValueError(f"Unknown Atlas {name} ID")
        if name == "researchIndex" and set(mapping) != {k for k,v in entries.items() if v["category"]=="research"}:
            raise ValueError("Atlas research art must cover canonical research IDs")
        if name == "objectIndex" and any(entries[k]["category"] == "research" for k in mapping):
            raise ValueError("Object portrait used for research")
        for k, path in mapping.items():
            expect = f"./assets/atlas/{directory}/{k.replace(':','-')}.webp"
            if path != expect:
                raise ValueError(f"Misrouted Atlas image: {k}")
            local_path(path[2:])
        result[name] = mapping
    urls = {x for mapping in result.values() for x in mapping.values()}
    return result, urls


def module_graph():
    """Collect modules transitively and create one data URI per local source.
    Unsupported, circular, or missing imports fail the export instead of
    generating a file that silently depends on a LAN server.
    """
    sources, inlined, active = {}, {}, set()

    def visit(name):
        if name in inlined:
            return inlined[name]
        if name in active:
            raise ValueError(f"Cyclic Atlas module import: {name}")
        active.add(name)
        src = local_path(name).read_text(encoding="utf-8")
        if re.search(r"</script\b", src, re.I):
            raise ValueError(f"Unsafe script terminator in {name}")
        # Reject unsupported specifiers before substitution. These are literal
        # imports; Atlas has no CDN dependencies or dynamically imported modules.
        for m in re.finditer(r"(?:\bfrom\s+|\bimport\s*)(['\"])(.*?)\1", src):
            if not re.fullmatch(r"\./[a-z0-9-]+\.js", m[2]):
                raise ValueError(f"Unmanaged module specifier {m[2]} in {name}")
        if re.search(r"\bimport\s*\(", src):
            raise ValueError(f"Unmanaged dynamic import in {name}")
        sources[name] = src
        result = IMPORT.sub(lambda m: m[1] + '"' + data_url(visit(m[3][2:]).encode("utf-8"), "text/javascript") + '"', src)
        active.remove(name)
        inlined[name] = result
        return result

    entry = visit("encyclopedia.js")
    return sources, entry


def static_files(export, output, single, mobile=None):
    raw = subprocess.check_output(export, cwd=ROOT, timeout=90)
    catalog = json.loads(raw)
    if catalog.get("schema") != 1 or not catalog.get("version") or not catalog.get("entries"):
        raise ValueError("Invalid game catalog export")
    compact = lambda value: json.dumps(value, ensure_ascii=False, separators=(",", ":"), allow_nan=False).replace("<", "\\u003c")
    payload = compact(catalog)
    index, posters = atlas_index(catalog)
    supplemental, extra_media = supplemental_media(catalog)
    if set(index) | set(supplemental["researchIndex"]) != {e["id"] for e in catalog["entries"]}:
        raise ValueError("Atlas lacks a large poster or native research image")
    html = local_path("encyclopedia.html").read_text(encoding="utf-8")
    static = exactly_once(html, "<body>", '<body data-static data-catalog="./encyclopedia-data.json">')
    links = list(STYLESHEET.finditer(html))
    if not links or len({m[1] for m in links}) != len(links):
        raise ValueError("Missing or duplicate Atlas stylesheet")
    sheets = {m[1][2:]: local_path(m[1][2:]).read_text(encoding="utf-8") for m in links}
    css_assets = {m[2][2:] for css in sheets.values() for m in CSS_URL.finditer(css)}
    # The Atlas uses local relative CSS assets; reject unexpected URL syntax
    # instead of shipping a blank background in an otherwise valid standalone.
    for name, css in sheets.items():
        if re.search(r"@import\s", css, re.I):
            raise ValueError(f"Unmanaged CSS import in {name}")
        for m in re.finditer(r"url\([^)]*\)", css):
            if not CSS_URL.fullmatch(m[0]) and not re.fullmatch(r'url\(\s*["\']?data:[^)]*\)', m[0]):
                raise ValueError(f"Unmanaged CSS URL in {name}: {m[0][:90]}")
    assets = sorted({*ASSETS, *css_assets, *(x[2:] for x in posters | extra_media)})
    for name in assets:
        local_path(name)
    modules, js = module_graph()

    def single_html(phone):
        # Desktop uses the exact approved source posters, never mobile
        # substitutes. The legacy option is explicit, not a silent default.
        mobile_posters = ROOT / "art" / "atlas-mobile" if phone else None
        media = compact({"index": index, **supplemental, "url": {
            url: asset_url(url[2:], mobile_posters if url in posters else None)
            for url in sorted(posters | extra_media)
        }})
        offline = exactly_once(html, "<body>", '<body data-static>\n<script id="encyclopedia-data" type="application/json">' + payload + '</script>\n<script id="atlas-media-data" type="application/json">' + media + '</script>')
        for match in links:
            css = sheets[match[1][2:]]
            inline = CSS_URL.sub(lambda m: 'url("' + asset_url(m[2][2:]) + '")', css)
            if re.search(r"</style\b", inline, re.I):
                raise ValueError(f"Unsafe stylesheet terminator in {match[1]}")
            offline = exactly_once(offline, match[0], "<style>\n" + inline + "\n</style>")
        offline = exactly_once(offline, '<script src="./encyclopedia.js" type="module"></script>', '<script type="module">\n' + js + '\n</script>')
        for name in ASSETS:
            offline = offline.replace("./" + name, asset_url(name))
        return exactly_once(offline, '<meta charset="utf-8">', """<meta charset="utf-8">
  <meta http-equiv="Content-Security-Policy" content="default-src 'none'; script-src 'unsafe-inline' data:; style-src 'unsafe-inline'; img-src data:; font-src data:; base-uri 'none'">""")

    # Require fresh output: never overwrite unrelated user files.
    for target in (output, single, mobile):
        if target and target.exists():
            raise FileExistsError(target)
    output.mkdir(parents=True, exist_ok=False)
    (output / "index.html").write_text(static, encoding="utf-8")
    (output / "encyclopedia-data.json").write_text(payload + "\n", encoding="utf-8")
    (output / ".nojekyll").touch()
    for name in (*sheets, *modules, *assets):
        target = output / name
        target.parent.mkdir(parents=True, exist_ok=True)
        shutil.copyfile(local_path(name), target)
    for target, phone in ((single, False), (mobile, True)):
        if target:
            with target.open("x", encoding="utf-8") as file:
                file.write(single_html(phone))
    print(f"SALTWARS {catalog['version']}: {len(catalog['entries'])} entries, {len(posters)} posters, {len(extra_media)} supplemental media, {len(modules)} modules, {len(sheets)} styles -> {output}")


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("out", type=Path, help="new directory for static hosting")
    parser.add_argument("--single-html", type=Path, help="self-contained desktop HD HTML using current approved master posters")
    parser.add_argument("--mobile-html", type=Path, help="legacy explicit optimized poster export")
    parser.add_argument("--binary", type=Path, help="built from this exact checkout; default: go run")
    args = parser.parse_args()
    cmd = [str(args.binary.resolve())] if args.binary else ["go", "run", "."]
    static_files([*cmd, "-encyclopedia-json"], args.out.resolve(),
                 args.single_html.resolve() if args.single_html else None,
                 args.mobile_html.resolve() if args.mobile_html else None)


if __name__ == "__main__":
    main()
