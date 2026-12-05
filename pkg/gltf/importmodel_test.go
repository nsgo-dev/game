package gltf

import (
	"testing"
	"testing/fstest"
)

func TestLoadModelFSOBJGroupsMaterialsAndNormals(t *testing.T) {
	fsys := fstest.MapFS{
		"models/tri.obj": {Data: []byte("mtllib tri.mtl\no Body\nv 0 0 0\nv 1 0 0\nv 0 1 0\nvt 0 0\nvt 1 0\nvt 0 1\nusemtl red\nf 1/1 2/2 3/3\n")},
		"models/tri.mtl": {Data: []byte("newmtl red\nKd 1 0 0\n")},
	}
	doc, err := LoadModelFS(fsys, "models/tri.obj")
	if err != nil {
		t.Fatal(err)
	}
	if len(doc.Nodes) != 1 || doc.Nodes[0].Name != "Body" {
		t.Fatalf("nodes = %+v", doc.Nodes)
	}
	prim := doc.Meshes[0].Primitives[0]
	if len(prim.Positions) != 3 || len(prim.Normals) != 3 || len(prim.TexCoords0) != 3 {
		t.Fatalf("primitive = %+v", prim)
	}
	if len(doc.Materials) != 1 || doc.Materials[0].BaseColorFactor.X != 1 {
		t.Fatalf("materials = %+v", doc.Materials)
	}
}

func TestLoadModelFSSTLASCII(t *testing.T) {
	data := []byte("solid tri\n facet normal 0 0 1\n  outer loop\n   vertex 0 0 0\n   vertex 1 0 0\n   vertex 0 1 0\n  endloop\n endfacet\nendsolid tri\n")
	doc, err := LoadModelFS(fstest.MapFS{"tri.stl": {Data: data}}, "tri.stl")
	if err != nil {
		t.Fatal(err)
	}
	if len(doc.Meshes) != 1 || len(doc.Meshes[0].Primitives[0].Positions) != 3 {
		t.Fatalf("meshes = %+v", doc.Meshes)
	}
}

func TestLoadModelFSKeepsGLTFLoader(t *testing.T) {
	data := []byte(`{"asset":{"version":"2.0"},"scenes":[{"nodes":[]}],"scene":0}`)
	if _, err := LoadModelFS(fstest.MapFS{"empty.gltf": {Data: data}}, "empty.gltf"); err != nil {
		t.Fatal(err)
	}
}

func TestLoadModelFSOBJGeneratesFlatNormals(t *testing.T) {
	data := []byte("o x\nv 0 0 0\nv 1 0 0\nv 0 1 0\nv 0 0 1\nf 1 2 3\nf 1 4 2\n")
	doc, err := LoadModelFS(fstest.MapFS{"x.obj": {Data: data}}, "x.obj")
	if err != nil { t.Fatal(err) }
	p := doc.Meshes[0].Primitives[0]
	if len(p.Positions) != 6 || len(p.Normals) != 6 { t.Fatalf("expanded vertices = %d normals = %d", len(p.Positions), len(p.Normals)) }
	if p.Normals[0] == p.Normals[3] { t.Fatalf("shared corner normals were not kept flat: %#v", p.Normals[0]) }
}
