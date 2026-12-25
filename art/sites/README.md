# Three approved building illustrations in the world atlas

Only `sites` slots 1 (Мартен / Роддом), 13 (Ирис / Лоно) and 14 (Ирис / Тайник) are rebuilt here. The runtime keeps using one flat atlas stamp, with the original footprint, anchor, team marker, independent Iris ground shadow and lift. No cinematic poster, simulation rule, live drawing routine or encyclopedia icon is changed.

The baker uses authored UV outlines in front-to-back groups under a fixed projection. The three approved textures are the existing `web/assets/atlas/cinematic-*.webp` masters. The Roddom crane uses its original game texture from the 192 px sheet at f858d3da; its saved 135×58 source rectangle is clipped to the crane. The building beneath uses the lower roofline from the approved art. Lono has a closed central crystal and multiple folded shells with clear negative space; Tainik has five distinct vessel forms. This is a fixed-camera 2.5D illustration technique, not a Blender scene or orbitable model.

Development only: Node + sharp + ImageMagick with libwebp. From repo root:
```sh
node art/sites/bake-approved-structures.cjs /tmp/three-site-art
node art/sites/check-approved-structures.cjs f858d3daa08baa5482e80ccff573ab935ea0b3b9
node acceptance/iris-levitation.mjs
```
The baker defaults to the current checkout if no output directory is passed. Only selected raw RGBA cells are replaced, so later unrelated edits are retained on rebake. Checks compare the source checkout to the supplied parent. WebP is lossless with exact alpha-zero RGB to avoid second-generation loss in untouched cells. This costs 201,388 bytes for that Lite sheet (159,966 → 361,354); the full PNG shrinks by 174,486 bytes (1,486,391 → 1,311,905). Decoded texture dimensions and channels are unchanged.

Independently decoded normal + Lite: 21 untouched cells in each sheet were identical including RGB under zero alpha. Baseline / revised solid (>127 alpha) bottom coordinates for slots 1/13/14: 185→183 / 159→159 / 161→159 of 192; no clipping or change to grid size. A second build produced byte-identical sheets. The existing Canvas dispatcher test covers the 14 Iris forms, including placement/ghost and levitation in its mock; a contact sheet compares the approved art, old sprite, new sprite and a 51px reduced view. These checks are not a physical browser screenshot, fallback redesign, or a hardware performance claim.
