# 3D model assets

`A2687.glb` is the base Anker Prime 160 W charger model.

The application also recognizes `A2687-WUKONG.glb` for the Black Myth:
Wukong special edition. It is selected automatically when the connected
charger reports a product code or device name containing `WUKONG`,
`BLACKMYTH`, `黑神话`, or `悟空`.

The generated wrap design used to author that asset is stored at
`internal/assets/textures/a2687-wukong-wrap.png`.

Until a textured `A2687-WUKONG.glb` is exported, copy `A2687.glb` to
`A2687-WUKONG.glb` as a functional fallback. Replace only the latter with
the final textured model.
