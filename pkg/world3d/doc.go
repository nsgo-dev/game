// Package world3d is experimental: its API and documented formats may change in a minor release; see https://nsgo.games/docs/stability/.
//
// Package world3d provides 3D world-building primitives for NSGo 3D games: heightmap terrain, 3D GridMaps of modular mesh tiles, procedural foliage/scattered instance fields, and large-world chunk streaming with floating-origin rebasing. Package pathfind3d builds 3D navigation meshes and path-corridor navigation agents on its chunk coordinates.
//
// All positions, normals, rays, and bounding volumes follow package math3d's right-handed Y-up conventions (+X right, +Y up, -Z forward).
package world3d
