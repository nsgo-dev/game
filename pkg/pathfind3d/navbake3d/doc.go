// Package navbake3d is experimental: its API and documented formats may change in a minor release; see https://nsgo.games/docs/stability/.
//
// Package navbake3d bakes 3D navigation meshes from level geometry, so a 3D game no longer authors pathfind3d.NavMesh polygons by hand. Package navbake bakes the 2D pathfind.NavMesh instead.
//
// A Geometry collects the level's triangles from glTF models, scene3d scenes and sceneformat scene files, world3d terrain heightmaps and GridMaps, and physics3d static colliders, each on layers a Settings.LayerMask selects from. Bake rasterizes them into a heightfield, keeps the surfaces an agent type can stand on (no steeper than its MaxSlope, with its Height of clearance), lets it step up and down its MaxClimb, keeps its Radius from walls and ledges, partitions the walkable area into regions, traces and simplifies their outlines and splits them into convex polygons with triangles that follow the height of the ground. Each AgentType gets a mesh of its own.
//
// The result is a File, a versioned YAML document a sceneformat scene names in its navMesh field: Encode writes the same bytes for the same level every time, and Parse then Encode changes nothing. Mesh.NavMesh turns one agent type's mesh into the pathfind3d.NavMesh that finds paths, DrawDebug and Mesh.DebugLines show it, and the game navmesh command bakes a scene from the command line.
package navbake3d
