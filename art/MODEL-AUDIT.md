# Kald native model audit against the stored catalogue artwork

Baseline: `0ac08e6a060d2edc08ce40f800006469b4f201c3`. User's exact Art-18 archive is the approved source for 18 entries; the other 37 current stored cinematic posters are working reference planes, not newly claimed user approvals. The 55 HD/mobile cinematic references, UI atlas icons, simulation, unit stats, technical requirements, game controls and encyclopedia implementation are unchanged.

## What the actual game asset changes

* Five Ostov mobile bodies and the worker's working phase: smooth articulated chitin, six anatomical legs on the ant, four pairs on the spider, separate raptorial forelegs on the mantis, paired beetle wingcases and forward horn on Hercules, broad continuous paired dome on Scarab. Baked offline through Blender only. Same cell dimensions and per-phase body registration; no meshes are loaded at runtime. Six slots per edition, untouched six neighbors decoded identically. The Bastion PNG becomes RGBA rather than quantizing organic surfaces into the old metallic indexed palette.
* Nositel, Tumor and Siphon: exact stored reference planes clipped to authored contours, a common 576×192 lossless WebP (61,514 bytes) shared by both releases. Existing ground anchors / carrier bob / Siphon income cue / selection and shadow stay separate. The old simple shapes are used only while the resource is cold. No ground or cast reflection from the posters enters the sheet. No ground dust underneath the carrier.
* Eight existing fixed-camera buildings: repaired closed material apertures, specifically the Shino­montage white emblem, Razgon housings, Istok crystal surfaces, Proektor and Schyel crystal facets, Yaiceklad eggs, Puzo sacs, Mutator glowing core. Verified 3,385 Full texels; 16 other building atlas slots untouched in each edition. The major Istok ring openings and negative space remain untouched; no blanket alpha fill.
* Salute: actual Art-18 rear / nose correspondence. The existing game body pointed its round nose and blue forward insets backwards while the two outer graphic modules faced north. Reoriented the central body and kept both old lateral graphic modules oriented forward, moved rearward; remove only tiny detached mask fragments. Low visual hover .36r (maximum .25 world units), not aerial pathfinding or changes to combat. Star: actual Art-18 four long concave points and central violet diamond instead of the heavy rounded previous silhouette. Both use the old growth atlas and unchanged visual runtime heading mechanics.

## Reproduction on a fresh checkout of the exact baseline

Development-only dependencies: Blender, Python Pillow/Numpy/SciPy, Node sharp, ImageMagick with lossless WebP. No online API, CDN or 3D rendering needed for game launch.

```sh
blender -b -t 4 -P art/bake-ostov-organic.py -- /tmp/kald-organic
node art/sites/bake-growth-alignment.cjs /tmp/kald-growth
python3 art/pack-model-audit.py /tmp/kald-organic /tmp/kald-growth
node art/sites/bake-special-actors.cjs .
python3 art/sites/repair-site-material-alpha.py
python3 acceptance/model-audit-assets.py 0ac08e6a060d2edc08ce40f800006469b4f201c3
node acceptance/siphon-activity.mjs
node acceptance/iris-levitation.mjs
go test . -run '^(TestModelAuditAssets|TestReleaseStaticNegotiation)$' -count=1 -v
```

The graphics bakers should be run on the original sheet inputs; the exact parent Git object supplies the pre-alignment growth plane. In a source export, pass the old `growth.png` as the second argument to `bake-growth-alignment.cjs`. This keeps re-baking the Salute from ever reversing an already corrected source cell. The pixel test confirms the targeted cells and unchanged other sources/Atlas assets. No browser or performance claims follow from these checks.
