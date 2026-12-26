# Current Standard Ostov evolutionary render variants

Parent: `30bcb75ce1e288740e9c0d3568968e884a7b10a5`. Source is the exact `saltwars-evolution-art-v2/delivery/manifest.json` and its checked cinematic reference files, not a reconstruction of missing images. The replay/Classic `growth` and every earlier sites/hull texture are byte-identical. No simulation, combat, economy, FOW, canonical stats, atlas icons, research descriptions or posters were edited.

## Slots

One transparent, lossless WebP shared by Full and Lite (`768×384`, seven `192×192` active cells; eighth empty). Standard only: `depot/uterus` 0, `tower/ridge` 1, `tower/stinger` 2, `node/overgrowth` 3, `hq/queen` 4, `yard/hatch` 5, `yard/flesh` 6. The seven authored 2.5D contours are derived from exact V2 reference planes. Hatch and flesh use only the integrated organs/upper structure from the artwork, and existing native parent roots below; no Paouk/Koroed body is part of the static texture. Carrier uses its already accepted real flying actor sprite. Tumors uses the existing node, because the real independent Tumor actors are spawned by the server, not depicted in the parent mesh. Mother retains the accepted existing growth slot (functional larvae/capsules; old green body differs aesthetically from golden V2). Unfinished evolutions still use the existing cocoon, and the Classic aliases `glut, stomach, acid, spike, fungus, nerve` keep their exact previous texture slots and HUD.

The actual wire `State` has no ruleset flag and `Config.Expanded` is explicitly not serialized. `rules` is the current server's Rules for old replays as well; it cannot safely choose historical art. Use the already established match HUD discriminator `w > 89` only. Real current fixed Standard Ring/Reservoir/Quarry/Dams are 154, Delta 178; historic Classic is 65/77/89. Historical Expanded replay frames have no independent rule version in the wire, so no promise of prior pixel appearance for that specific category. Named Standard branch + parent kind + faction are required; old aliases and unknown mods never select new atlas cells. Completed Standard models have private cache keys outside the historic range, with cold-load fallback to the previous native texture. Existing world position, radius and selection anchor never change.

Visible hostile special slime is tinted only from the preexisting `forbiddenBuild` personal-view union of currently seen server-authorized cells, with an independent check of both `fog == '2'` and walkable terrain at draw time. No identity, source entity, center, range, hidden location or lifetime inferred. No tint for undisclosed or stale remembered cells, no new player data. The decoded mask is cached for unchanged view state, and drawing is clipped to the current viewport.

## Reproduction and focused verification

```sh
node art/sites/bake-standard-evolutions.cjs /path/to/verified/V2/delivery .
node acceptance/standard-evolution-visuals.mjs
python3 acceptance/standard-evolution-assets.py 30bcb75ce1e288740e9c0d3568968e884a7b10a5
node acceptance/slime-b2.mjs
node acceptance/iris-levitation.mjs
go test . -run '^TestStandardEvolutionVisual(MapWidths|HTTPAsset)$' -count=1 -v
```

The external QA package contains the real production native Canvas renderer fixture and permissioned reference contact sheets (Full and Lite at 59 and 26 pixels per world cell), historical comparisons and the visibility counterfactual. Native evidence is not a physical browser screenshot or a hardware performance claim. The actual old/after Canvas comparison checks all ten legacy mods and widths, both editions: 60 legacy exact; 56 changed Standard samples across 154/178 and both zoom levels; 24 unchanged samples for the three accepted forms, 18 unchanged morph frames. The native visibility test changes exactly 676 pixels in one disclosed 26px cell, with counterfactual hidden/remembered/terrain-blocked pixels and loss of visibility equal byte-for-byte to the no-overlay view.

## 4.4 Standard approved visual update

The 4.4 plate archive contains exact approved Nest, Hatch, Flesh, Queen, Ridge v4 and Stinger references. Replaced cells 1,2,4,5,6 and formerly unused cell7 (unmodified Standard Bastion yard). Cells0/3 retain identical alpha and visible RGB. The original `sites`, `growth`, every historic texture, and both accepted extra-organ cells remain byte-identical. Cell7 is selected only for Standard Bastion yard with empty/no mod. Cold load still uses its old parent site until the shared sheet is ready; unfinished forms still use the previous cocoon. Both Full/Lite use the same shared lossless WebP and native selection anchor. The art has no permanently attached combat unit, no permanently emitted spike/needle. The new Ridge silhouette is closed, and the combat renderer projects the existing bounded ground wave's spines upward (same timing, impact, teeth budget), not across the flat surface. Stinger stays the existing single needle.

Reproduction from the approved ZIP's art directory and verified 4.3 sheet:
```sh
node art/sites/bake-standard-evolutions-440.cjs /path/to/approved/art /path/to/4.3/web/assets/visual/standard-evolutions.webp
node acceptance/standard-evolution-visuals.mjs
node acceptance/ostov-visual-native.mjs /path/to/4.3-or-current/rules.json /path/to/proofs /path/to/4.3-source
```
The new baker checks all six approved source hashes and the 4.3 sheet hash, refuses to overwrite the retained reference, and clips/follows actual photo silhouettes on compact 660×440 UV planes. A chroma/edge matte is applied only to the warm root underlay; body pixels keep the approved reference. Output: 768×384 lossless WebP, SHA256 `afa453fa3020808355528bc2946a3902d4fe17956d2a4d536421ac4c3775221a`, 258962 bytes. Two independent bakes byte-identical. `@napi-rs/canvas` witness invokes actual Battlefield.draw and makeCombat on native RGBA, checks Full/Lite, 59/26 px/cell, cold fallback, actual morph completion and live edition switching. Historical Classic and untouched Standard composite building/soil pixels match 4.3; old tower variants and Stinger combat effects match at three sampled ages in both editions. Native screenshots are neither browser screenshots nor an FPS claim.
