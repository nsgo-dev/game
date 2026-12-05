# Material alpha hash renderer mapping

Material files with `alpha.mode: hash` now retain the opaque depth-writing pipeline while applying deterministic screen-space dither against sampled alpha. The mode is carried as a scene material flag and encoded in the existing draw uniform marker, avoiding changes to glTF alpha modes.

A separate renderer alpha mode was rejected because hash is a material-file extension and must not alter glTF mode semantics or queue blending.
