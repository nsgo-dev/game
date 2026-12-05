### Changed

- `render3d.Mesh.GenerateNormals` now honors its crease-angle argument: with smoothing on, an indexed mesh's shared vertices are split across edges sharper than the angle, copying the vertex's UVs, colors, tangents and `UV2s` to the new vertices, so the vertex count can grow (#3325).
