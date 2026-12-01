package assets

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"path"
	"strings"
	"sync"

	"github.com/nsgo-dev/game/pkg/loaderr"
	"github.com/nsgo-dev/game/pkg/particles"
	"github.com/nsgo-dev/game/pkg/resource"
	"github.com/nsgo-dev/game/pkg/sceneformat"
	"github.com/nsgo-dev/game/pkg/skeletal"
	"github.com/nsgo-dev/game/pkg/sprite"
	"github.com/nsgo-dev/game/pkg/tilemap"
	"github.com/nsgo-dev/nsgo/audio"
	"github.com/nsgo-dev/nsgo/core"
)

type scenePlan struct {
	specName string
	sceneURI string
	scenes   sceneformat.SceneResolver
	resolved *sceneformat.SceneDoc
	depSpecs []string
}

// AddScene registers a YAML scene file to be parsed, resolved, and built as part
// of the group.
//
// During Load, the scene file and any scenes it instances or inherits are read
// and resolved off the engine goroutine, every resource the scene depends on
// (atlases, images, tilemaps, tilesets, materials, particles, models, sounds,
// and skeletal rigs) is added to the group so progress counts it and loaded off
// the engine goroutine, and sceneformat.Build runs on the engine goroutine once
// all dependencies are ready without reading any file synchronously.
//
// scenes may be nil to read scene files through the group's file system or
// Manager.ReadAsset; when non-nil it resolves instanced and inherited scenes
// (and, if it also implements sceneformat.FileResolver, AssetResolver,
// MaterialResolver, or LDtkOptionsResolver, supplies fallback lookups for them).
func (g *Group) AddScene(name, path string, scenes sceneformat.SceneResolver) *Group {
	return g.addSpec(assetSpec{
		name:   name,
		kind:   kindScene,
		uri:    path,
		scenes: scenes,
	})
}

// Scene returns the built scene named name, if present in the group.
func (g *Group) Scene(name string) (*sceneformat.BuiltScene, bool) {
	sc, ok := g.scenes[name]
	return sc, ok
}

func sceneRelPath(uri string) string {
	rel := strings.TrimPrefix(uri, "asset:")
	return strings.TrimPrefix(rel, "/")
}

func sceneAssetURI(baseURI, relPath string) string {
	if strings.HasPrefix(relPath, "asset:") {
		return relPath
	}
	clean := strings.TrimPrefix(relPath, "/")
	if strings.HasPrefix(baseURI, "asset:") {
		return "asset:" + clean
	}
	return clean
}

func depSpecName(kind, depPath string) string {
	return "scene_dep:" + kind + ":" + depPath
}

func (g *Group) stripGeneratedSpecs() {
	if len(g.specs) == 0 {
		return
	}
	kept := g.specs[:0]
	for _, spec := range g.specs {
		if !spec.generated {
			kept = append(kept, spec)
		}
	}
	// Zero trailing slots so GC can reclaim dropped specs.
	for i := len(kept); i < len(g.specs); i++ {
		g.specs[i] = assetSpec{}
	}
	g.specs = kept
	g.index = make(map[string]int, len(g.specs))
	for i, spec := range g.specs {
		g.index[spec.name] = i
	}
}

func (g *Group) readSceneFile(
	ctx context.Context,
	gen uint64,
	readFn func(context.Context, string) ([]byte, error),
	specName string,
	baseURI string,
	relPath string,
	scenes sceneformat.SceneResolver,
) ([]byte, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	uri := sceneAssetURI(baseURI, relPath)
	hasGroupReader := g.fs != nil || g.m.fs != nil || g.m.ReadAsset != nil || (g.m.remote != nil && g.m.remote.has(uri))
	fr, hasFR := scenes.(sceneformat.FileResolver)

	if hasGroupReader {
		data, err := g.readSpecBytes(ctx, gen, readFn, specName, uri, 0)
		if err == nil {
			return data, nil
		}
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		if errors.Is(err, fs.ErrNotExist) && hasFR {
			if fdata, ferr := fr.ReadFile(relPath); ferr == nil {
				return fdata, nil
			}
		}
		return nil, err
	}
	if hasFR {
		return fr.ReadFile(relPath)
	}
	return g.readSpecBytes(ctx, gen, readFn, specName, uri, 0)
}

// sceneWorkerResolver runs off the engine goroutine to parse, resolve, and
// collect dependencies of a scene file while respecting context cancellation.
type sceneWorkerResolver struct {
	g        *Group
	gen      uint64
	ctx      context.Context
	readFn   func(context.Context, string) ([]byte, error)
	specName string
	baseURI  string
	scenes   sceneformat.SceneResolver

	mu        sync.Mutex
	docCache  map[string]*sceneformat.SceneDoc
	fileCache map[string][]byte
	rawBytes  int64
}

func (r *sceneWorkerResolver) Scene(p string) (*sceneformat.SceneDoc, error) {
	if err := r.ctx.Err(); err != nil {
		return nil, err
	}
	r.mu.Lock()
	if doc, ok := r.docCache[p]; ok {
		r.mu.Unlock()
		return doc, nil
	}
	r.mu.Unlock()

	var (
		doc *sceneformat.SceneDoc
		err error
	)
	if r.g.m.ReadAsset != nil {
		var data []byte
		data, err = r.g.readSceneFile(r.ctx, r.gen, r.readFn, r.specName, r.baseURI, p, r.scenes)
		if err == nil {
			r.mu.Lock()
			r.rawBytes += int64(len(data))
			r.mu.Unlock()
			doc, err = sceneformat.Parse(data)
			if err != nil {
				err = loaderr.WithFile(err, p)
			}
		} else if errors.Is(err, fs.ErrNotExist) && r.scenes != nil && r.ctx.Err() == nil {
			doc, err = r.scenes.Scene(p)
		}
	} else if r.scenes != nil {
		doc, err = r.scenes.Scene(p)
	} else {
		var data []byte
		data, err = r.g.readSceneFile(r.ctx, r.gen, r.readFn, r.specName, r.baseURI, p, nil)
		if err == nil {
			r.mu.Lock()
			r.rawBytes += int64(len(data))
			r.mu.Unlock()
			doc, err = sceneformat.Parse(data)
			if err != nil {
				err = loaderr.WithFile(err, p)
			}
		}
	}
	if err != nil {
		return nil, err
	}
	r.mu.Lock()
	r.docCache[p] = doc
	r.mu.Unlock()
	return doc, nil
}

func (r *sceneWorkerResolver) ReadFile(p string) ([]byte, error) {
	if err := r.ctx.Err(); err != nil {
		return nil, err
	}
	r.mu.Lock()
	if data, ok := r.fileCache[p]; ok {
		r.mu.Unlock()
		return data, nil
	}
	r.mu.Unlock()

	data, err := r.g.readSceneFile(r.ctx, r.gen, r.readFn, r.specName, r.baseURI, p, r.scenes)
	if err != nil {
		return nil, err
	}
	r.mu.Lock()
	r.fileCache[p] = data
	r.mu.Unlock()
	return data, nil
}

func (g *Group) startScene(gen uint64, loadCtx context.Context, readFn func(context.Context, string) ([]byte, error), ratio float32, spec assetSpec) {
	if plan, ok := g.scenePlans[spec.name]; ok && plan.resolved != nil {
		// Retry after a partial dependency failure: dependencies are already registered
		// and started by startSpecs; build immediately if every dependency is now loaded.
		g.tryBuildReadyScenes(gen)
		return
	}

	go func() {
		wr := &sceneWorkerResolver{
			g:         g,
			gen:       gen,
			ctx:       loadCtx,
			readFn:    readFn,
			specName:  spec.name,
			baseURI:   spec.uri,
			scenes:    spec.scenes,
			docCache:  make(map[string]*sceneformat.SceneDoc),
			fileCache: make(map[string][]byte),
		}
		rel := sceneRelPath(spec.uri)
		rawDoc, err := wr.Scene(rel)
		var (
			resolved *sceneformat.SceneDoc
			deps     []sceneformat.Dependency
		)
		if err == nil {
			resolved, err = sceneformat.Resolve(rawDoc, wr)
		}
		if err == nil {
			deps, err = sceneformat.Dependencies(rawDoc, wr)
		}
		if err == nil && loadCtx.Err() != nil {
			err = loadCtx.Err()
		}
		rawLen := wr.rawBytes

		g.m.postWithCleanup(nil, func() {
			if !g.isActive(gen) {
				return
			}
			if err != nil {
				g.failLoad(gen, fmt.Errorf("assets: scene %q: %w", spec.name, err))
				return
			}
			g.rawBytes[spec.name] = rawLen
			plan := &scenePlan{
				specName: spec.name,
				sceneURI: spec.uri,
				scenes:   spec.scenes,
				resolved: resolved,
			}

			var newSpecs []assetSpec
			for _, dep := range deps {
				if dep.Kind == sceneformat.DependencyScene {
					continue
				}
				if depName, alreadyDone, existing := g.bindExistingSceneDep(dep); existing {
					if !alreadyDone && depName != "" {
						plan.depSpecs = append(plan.depSpecs, depName)
					}
					continue
				}
				depName := depSpecName(dep.Kind, dep.Path)
				plan.depSpecs = append(plan.depSpecs, depName)
				if _, exists := g.index[depName]; !exists {
					depSpec := assetSpec{
						name:      depName,
						kind:      kindSceneDep,
						uri:       sceneAssetURI(spec.uri, dep.Path),
						scenes:    spec.scenes,
						generated: true,
						depKind:   dep.Kind,
						depPath:   dep.Path,
						sceneURI:  spec.uri,
					}
					g.index[depName] = len(g.specs)
					g.specs = append(g.specs, depSpec)
					newSpecs = append(newSpecs, depSpec)
				}
			}

			g.scenePlans[spec.name] = plan

			if len(newSpecs) > 0 {
				g.prepareWeights(ratio)
				bytesLoaded, progress := g.computeProgress(true)
				g.bytesLoaded = bytesLoaded
				g.m.cx.Batch(func() {
					g.totalSig.Set(len(g.specs))
					g.bytesTotalSig.Set(g.bytesTotal)
					g.bytesLoadedSig.Set(bytesLoaded)
					g.progressSig.Set(progress)
				})
				for _, ds := range newSpecs {
					if !g.isActive(gen) {
						return
					}
					g.startSpec(gen, loadCtx, readFn, ratio, ds)
				}
			}

			g.tryBuildReadyScenes(gen)
		})
	}()
}

// bindExistingSceneDep checks whether an explicit spec on g or an already-loaded
// asset on g.m already supplies dep.
func (g *Group) bindExistingSceneDep(dep sceneformat.Dependency) (specName string, alreadyDone bool, existing bool) {
	switch dep.Kind {
	case sceneformat.DependencyAtlas:
		if idx, ok := g.index[dep.Path]; ok && !g.specs[idx].generated && g.specs[idx].kind == kindAtlas {
			return dep.Path, g.loadedSpecs[dep.Path], true
		}
		if _, ok := g.m.Atlas(dep.Path); ok {
			return "", true, true
		}
	case sceneformat.DependencySound:
		if idx, ok := g.index[dep.Path]; ok && !g.specs[idx].generated && g.specs[idx].kind == kindSound {
			return dep.Path, g.loadedSpecs[dep.Path], true
		}
		if _, ok := g.m.Sound(dep.Path); ok {
			return "", true, true
		}
	case sceneformat.DependencyImage:
		if idx, ok := g.index[dep.Path]; ok && !g.specs[idx].generated && g.specs[idx].kind == kindImage {
			return dep.Path, g.loadedSpecs[dep.Path], true
		}
		if _, ok := g.m.Image(dep.Path); ok {
			return "", true, true
		}
	}
	return "", false, false
}

func (g *Group) startSceneDep(gen uint64, loadCtx context.Context, readFn func(context.Context, string) ([]byte, error), spec assetSpec) {
	switch spec.depKind {
	case sceneformat.DependencyAtlas:
		g.startSceneAtlasDep(gen, loadCtx, readFn, spec)
	case sceneformat.DependencySound:
		g.startSceneSoundDep(gen, loadCtx, readFn, spec)
	case sceneformat.DependencyImage:
		g.startSceneImageDep(gen, loadCtx, readFn, spec)
	case sceneformat.DependencyMaterial:
		g.startSceneMaterialDep(gen, loadCtx, readFn, spec)
	case sceneformat.DependencyParticles:
		g.startSceneParticlesDep(gen, loadCtx, readFn, spec)
	case sceneformat.DependencySkeleton:
		g.startSceneSkeletonDep(gen, loadCtx, readFn, spec)
	default:
		// tilemap, tileset, model: load raw bytes off-thread and cache in sceneFiles/bytes.
		g.startSceneFileDep(gen, loadCtx, readFn, spec)
	}
}

func (g *Group) startSceneAtlasDep(gen uint64, loadCtx context.Context, readFn func(context.Context, string) ([]byte, error), spec assetSpec) {
	go func() {
		atlas, rawLen, err := g.loadSceneAtlasDep(loadCtx, gen, readFn, spec)
		g.m.postWithCleanup(nil, func() {
			if !g.isActive(gen) {
				return
			}
			if err != nil {
				g.failLoad(gen, fmt.Errorf("assets: atlas %q: %w", spec.depPath, err))
				return
			}
			g.atlases[spec.depPath] = atlas
			g.rawBytes[spec.name] = rawLen
			g.m.trackAtlasMemory(g, assetSpec{name: spec.depPath})
			g.completeItem(gen, spec.name)
		})
	}()
}

func (g *Group) loadSceneAtlasDep(ctx context.Context, gen uint64, readFn func(context.Context, string) ([]byte, error), spec assetSpec) (*sprite.Atlas, int64, error) {
	if err := ctx.Err(); err != nil {
		return nil, 0, err
	}
	if ar, ok := spec.scenes.(sceneformat.AssetResolver); ok && g.m.ReadAsset == nil {
		if a, err := ar.Atlas(spec.depPath); err == nil && a != nil {
			return a, 0, nil
		}
	}

	jsonPath := spec.depPath
	if !strings.HasSuffix(strings.ToLower(jsonPath), ".json") {
		jsonPath += ".json"
	}
	data, err := g.readSceneFile(ctx, gen, readFn, spec.name, spec.sceneURI, jsonPath, spec.scenes)
	if err != nil {
		if ar, ok := spec.scenes.(sceneformat.AssetResolver); ok && ctx.Err() == nil {
			if a, aerr := ar.Atlas(spec.depPath); aerr == nil && a != nil {
				return a, 0, nil
			}
		}
		return nil, 0, fmt.Errorf("read %q: %w", jsonPath, err)
	}

	var meta struct {
		Meta struct {
			Image string `json:"image"`
		} `json:"meta"`
	}
	if err := json.Unmarshal(data, &meta); err != nil {
		return nil, 0, loaderr.WithFile(err, jsonPath)
	}

	var (
		img    core.ImageSource
		imgLen int64
	)
	if ref := meta.Meta.Image; ref != "" {
		if strings.ContainsRune(ref, '\\') || path.IsAbs(ref) {
			return nil, 0, fmt.Errorf("%s: invalid meta.image %q", jsonPath, ref)
		}
		imgPath := path.Join(path.Dir(jsonPath), ref)
		if !fs.ValidPath(imgPath) {
			return nil, 0, fmt.Errorf("%s: meta.image %q leads outside project root", jsonPath, ref)
		}
		imgData, err := g.readSceneFile(ctx, gen, readFn, spec.name, spec.sceneURI, imgPath, spec.scenes)
		if err != nil {
			return nil, 0, fmt.Errorf("%s: meta.image %q: %w", jsonPath, imgPath, err)
		}
		img = core.ImageSource{
			URI:  sceneAssetURI(spec.sceneURI, imgPath),
			Data: imgData,
		}
		imgLen = int64(len(imgData))
	}

	atlas, err := sprite.LoadAtlas(img, data)
	if err != nil {
		return nil, 0, loaderr.WithFile(err, jsonPath)
	}
	return atlas, int64(len(data)) + imgLen, nil
}

func (g *Group) startSceneSoundDep(gen uint64, loadCtx context.Context, readFn func(context.Context, string) ([]byte, error), spec assetSpec) {
	go func() {
		data, err := g.readSceneFile(loadCtx, gen, readFn, spec.name, spec.sceneURI, spec.depPath, spec.scenes)
		g.m.postWithCleanup(nil, func() {
			if !g.isActive(gen) {
				return
			}
			if err != nil {
				g.failLoad(gen, fmt.Errorf("assets: sound %q: read %q: %w", spec.depPath, spec.depPath, err))
				return
			}
			g.m.cx.Run(func() {
				audio.LoadSound(g.m.cx, audio.Source{Data: data}, func(s *audio.Sound, lerr error) {
					if !g.isActive(gen) {
						if s != nil {
							s.Close()
						}
						return
					}
					if lerr != nil {
						if s != nil {
							s.Close()
						}
						g.failLoad(gen, fmt.Errorf("assets: sound %q: %w", spec.depPath, lerr))
						return
					}
					g.sounds[spec.depPath] = s
					g.rawBytes[spec.name] = int64(len(data))
					g.m.trackSoundMemory(g, assetSpec{name: spec.depPath})
					g.completeItem(gen, spec.name)
				})
			})
		})
	}()
}

func (g *Group) startSceneImageDep(gen uint64, loadCtx context.Context, readFn func(context.Context, string) ([]byte, error), spec assetSpec) {
	go func() {
		data, err := g.readSceneFile(loadCtx, gen, readFn, spec.name, spec.sceneURI, spec.depPath, spec.scenes)
		g.m.postWithCleanup(nil, func() {
			if !g.isActive(gen) {
				return
			}
			if err != nil {
				g.failLoad(gen, fmt.Errorf("assets: image %q: %w", spec.depPath, err))
				return
			}
			g.images[spec.depPath] = core.ImageSource{URI: spec.uri, Data: data}
			g.rawBytes[spec.name] = int64(len(data))
			g.m.trackImageMemory(g, assetSpec{name: spec.depPath}, core.Size{})
			g.completeItem(gen, spec.name)
		})
	}()
}

func (g *Group) startSceneMaterialDep(gen uint64, loadCtx context.Context, readFn func(context.Context, string) ([]byte, error), spec assetSpec) {
	go func() {
		var (
			mat    *resource.Material
			rawLen int64
			err    error
		)
		data, rerr := g.readSceneFile(loadCtx, gen, readFn, spec.name, spec.sceneURI, spec.depPath, spec.scenes)
		if rerr == nil {
			rawLen = int64(len(data))
			mat, err = resource.ParseAs[*resource.Material](data)
			if err != nil {
				err = loaderr.WithFile(err, spec.depPath)
			}
		} else if mr, ok := spec.scenes.(sceneformat.MaterialResolver); ok && loadCtx.Err() == nil && errors.Is(rerr, fs.ErrNotExist) {
			mat, err = mr.Material(spec.depPath)
		} else {
			err = rerr
		}
		g.m.postWithCleanup(nil, func() {
			if !g.isActive(gen) {
				return
			}
			if err != nil {
				g.failLoad(gen, fmt.Errorf("assets: material %q: %w", spec.depPath, err))
				return
			}
			g.sceneMaterials[spec.depPath] = mat
			g.rawBytes[spec.name] = rawLen
			g.completeItem(gen, spec.name)
		})
	}()
}

func (g *Group) startSceneParticlesDep(gen uint64, loadCtx context.Context, readFn func(context.Context, string) ([]byte, error), spec assetSpec) {
	go func() {
		var (
			cfg    particles.Config
			rawLen int64
			err    error
		)
		data, rerr := g.readSceneFile(loadCtx, gen, readFn, spec.name, spec.sceneURI, spec.depPath, spec.scenes)
		if rerr == nil {
			rawLen = int64(len(data))
			cfg, err = particles.UnmarshalConfigYAML(data)
			if err != nil {
				err = loaderr.WithFile(err, spec.depPath)
			}
		} else if pr, ok := spec.scenes.(sceneformat.ParticlesResolver); ok && loadCtx.Err() == nil && errors.Is(rerr, fs.ErrNotExist) {
			cfg, err = pr.Particles(spec.depPath)
		} else {
			err = rerr
		}
		g.m.postWithCleanup(nil, func() {
			if !g.isActive(gen) {
				return
			}
			if err != nil {
				g.failLoad(gen, fmt.Errorf("assets: particles %q: %w", spec.depPath, err))
				return
			}
			g.sceneParticles[spec.depPath] = cfg
			g.rawBytes[spec.name] = rawLen
			g.completeItem(gen, spec.name)
		})
	}()
}

func (g *Group) startSceneSkeletonDep(gen uint64, loadCtx context.Context, readFn func(context.Context, string) ([]byte, error), spec assetSpec) {
	go func() {
		var (
			sd     *skeletal.SkeletonData
			rawLen int64
			err    error
		)
		data, rerr := g.readSceneFile(loadCtx, gen, readFn, spec.name, spec.sceneURI, spec.depPath, spec.scenes)
		if rerr == nil {
			rawLen = int64(len(data))
			sd, err = skeletal.Load(data)
			if err != nil {
				err = loaderr.WithFile(err, spec.depPath)
			}
		} else if sr, ok := spec.scenes.(sceneformat.SkeletonResolver); ok && loadCtx.Err() == nil && errors.Is(rerr, fs.ErrNotExist) {
			sd, err = sr.Skeleton(spec.depPath)
		} else {
			err = rerr
		}
		g.m.postWithCleanup(nil, func() {
			if !g.isActive(gen) {
				return
			}
			if err != nil {
				g.failLoad(gen, fmt.Errorf("assets: skeleton %q: %w", spec.depPath, err))
				return
			}
			g.sceneSkeletons[spec.depPath] = sd
			g.rawBytes[spec.name] = rawLen
			g.completeItem(gen, spec.name)
		})
	}()
}

func (g *Group) startSceneFileDep(gen uint64, loadCtx context.Context, readFn func(context.Context, string) ([]byte, error), spec assetSpec) {
	go func() {
		data, err := g.readSceneFile(loadCtx, gen, readFn, spec.name, spec.sceneURI, spec.depPath, spec.scenes)
		if err == nil && spec.depKind == sceneformat.DependencyTileset &&
			(strings.HasSuffix(strings.ToLower(spec.depPath), ".yaml") || strings.HasSuffix(strings.ToLower(spec.depPath), ".yml")) {
			if _, perr := tilemap.ParseTileset(data); perr != nil {
				err = loaderr.WithFile(perr, spec.depPath)
			}
		}
		g.m.postWithCleanup(nil, func() {
			if !g.isActive(gen) {
				return
			}
			if err != nil {
				g.failLoad(gen, fmt.Errorf("assets: %s %q: %w", spec.depKind, spec.depPath, err))
				return
			}
			g.sceneFiles[spec.depPath] = data
			g.bytes[spec.depPath] = data
			g.rawBytes[spec.name] = int64(len(data))
			g.m.trackBytesMemory(g, assetSpec{name: spec.depPath})
			g.completeItem(gen, spec.name)
		})
	}()
}

func (g *Group) tryBuildReadyScenes(gen uint64) {
	if !g.isActive(gen) || len(g.scenePlans) == 0 {
		return
	}
	for _, spec := range g.specs {
		if !g.isActive(gen) {
			return
		}
		if spec.kind != kindScene || g.loadedSpecs[spec.name] {
			continue
		}
		plan, ok := g.scenePlans[spec.name]
		if !ok || plan.resolved == nil {
			continue
		}
		ready := true
		for _, depName := range plan.depSpecs {
			if !g.loadedSpecs[depName] {
				ready = false
				break
			}
		}
		if !ready {
			continue
		}
		built, err := sceneformat.Build(plan.resolved, &memSceneResolver{g: g, plan: plan})
		if err != nil {
			g.failLoad(gen, fmt.Errorf("assets: scene %q: %w", spec.name, err))
			return
		}
		g.scenes[spec.name] = built
		g.completeItem(gen, spec.name)
	}
}

// memSceneResolver serves sceneformat.Build purely from assets already loaded
// into memory on the Group (or Manager), so Build never performs synchronous
// file I/O on the engine goroutine.
type memSceneResolver struct {
	g    *Group
	plan *scenePlan
}

func (r *memSceneResolver) Atlas(name string) (*sprite.Atlas, error) {
	if a, ok := r.g.atlases[name]; ok && a != nil {
		return a, nil
	}
	if a, ok := r.g.m.Atlas(name); ok && a != nil {
		return a, nil
	}
	return nil, fmt.Errorf("atlas %q not preloaded", name)
}

func (r *memSceneResolver) ReadFile(p string) ([]byte, error) {
	if data, ok := r.g.sceneFiles[p]; ok {
		return data, nil
	}
	if data, ok := r.g.bytes[p]; ok {
		return data, nil
	}
	return nil, fmt.Errorf("file %q not preloaded", p)
}

func (r *memSceneResolver) Image(p string) (core.ImageSource, error) {
	if img, ok := r.g.images[p]; ok {
		return img, nil
	}
	if img, ok := r.g.m.Image(p); ok {
		return img, nil
	}
	return core.ImageSource{}, fmt.Errorf("image %q not preloaded", p)
}

func (r *memSceneResolver) Material(p string) (*resource.Material, error) {
	if mat, ok := r.g.sceneMaterials[p]; ok && mat != nil {
		return mat, nil
	}
	return nil, fmt.Errorf("material %q not preloaded", p)
}

func (r *memSceneResolver) Particles(p string) (particles.Config, error) {
	if cfg, ok := r.g.sceneParticles[p]; ok {
		return cfg, nil
	}
	return particles.Config{}, fmt.Errorf("particles %q not preloaded", p)
}

func (r *memSceneResolver) Skeleton(p string) (*skeletal.SkeletonData, error) {
	if sd, ok := r.g.sceneSkeletons[p]; ok && sd != nil {
		return sd, nil
	}
	return nil, fmt.Errorf("skeleton %q not preloaded", p)
}

func (r *memSceneResolver) LDtkOptions() tilemap.LDtkOptions {
	if lr, ok := r.plan.scenes.(sceneformat.LDtkOptionsResolver); ok {
		return lr.LDtkOptions()
	}
	return tilemap.LDtkOptions{}
}
