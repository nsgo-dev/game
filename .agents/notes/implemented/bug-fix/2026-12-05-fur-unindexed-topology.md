# Reject incomplete unindexed fur base meshes

`GenerateFurMesh` rejects unindexed position buffers whose length is not a multiple of three, preventing trailing vertices from being silently ignored.
