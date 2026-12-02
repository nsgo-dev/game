package worldsync

import (
	"bytes"
	"cmp"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"reflect"
	"slices"
	"strings"

	"github.com/nsgo-dev/game/pkg/entities"
	"github.com/nsgo-dev/game/pkg/online/netplay"
)

// SyncMode controls when a synced component is transmitted by WorldReplicator.
type SyncMode = netplay.LayoutSyncMode

const (
	// Always replicates the component on every Sync tick (or every N ticks when WithEvery is set).
	Always SyncMode = netplay.SyncAlways
	// OnChange replicates the component only when its encoded bytes differ from the last replicated state.
	OnChange SyncMode = netplay.SyncOnChange
	// OnSpawn replicates the component once at spawn time (and in full snapshots for late joiners).
	OnSpawn SyncMode = netplay.SyncSpawn
	// Never excludes the component from replication so it remains purely local.
	Never SyncMode = netplay.SyncNever
)

// InterpolationMode controls how WorldMirror blends a synced component between snapshots.
type InterpolationMode = netplay.LayoutInterpolation

const (
	InterpolateNone   InterpolationMode = netplay.InterpolateNone
	InterpolateLinear InterpolationMode = netplay.InterpolateLinear
	InterpolateSlerp  InterpolationMode = netplay.InterpolateSlerp
	InterpolateAngle  InterpolationMode = netplay.InterpolateAngle
	InterpolateStep   InterpolationMode = netplay.InterpolateStep
)

// FieldOwner controls which side may author a synced component.
type FieldOwner = netplay.LayoutFieldOwner

const (
	// OwnerServer means only the authoritative server may author this component (the default).
	OwnerServer FieldOwner = netplay.OwnerServer
	// OwnerClient means the entity's owning client may publish updates for this component,
	// subject to server validation via ReplicatorConfig.OnOwnerComponent.
	OwnerClient FieldOwner = netplay.OwnerClient
)

var (
	// ErrInvalidConfig reports an invalid ReplicatorConfig, WorldReplicator, or WorldMirror setup.
	ErrInvalidConfig = errors.New("worldsync: invalid replicator config")
	// ErrUnknownKind reports spawning or receiving an entity kind that is not registered in Prefabs.
	ErrUnknownKind = errors.New("worldsync: unknown prefab kind")
	// ErrSpawnLimitReached reports a server Spawn that would exceed ReplicatorConfig.SpawnLimit.
	ErrSpawnLimitReached = errors.New("worldsync: spawn limit reached")
	// ErrPrefabTableMismatch reports a client snapshot whose prefab table fingerprint differs from the client's registered Prefabs.
	ErrPrefabTableMismatch = errors.New("worldsync: prefab table mismatch")
	// ErrCodecNotFound reports syncing a component that has neither a LayoutCodec nor an entities.RegisterCodec registration on the world.
	ErrCodecNotFound = errors.New("worldsync: component codec not found")
	// ErrDuplicateComponent reports registering the same component name or Go type twice on one replicator or mirror.
	ErrDuplicateComponent = errors.New("worldsync: duplicate synced component")
	// ErrNotOwner reports publishing a client-owned component for an entity this client does not own.
	ErrNotOwner = errors.New("worldsync: client does not own entity")
)

// ReplicatorConfig configures both WorldReplicator (server) and WorldMirror (client).
// Both ends must register identical kind -> prefab-name tables; mismatches are reported
// via ErrPrefabTableMismatch rather than spawning the wrong prefab.
type ReplicatorConfig struct {
	// Prefabs maps each non-zero wire kind to the prefab spawned on server and clients.
	Prefabs map[uint16]*entities.Prefab
	// SpawnLimit caps the maximum number of live replicated entities the server may spawn;
	// 0 means unlimited, and negative values are refused.
	SpawnLimit int
	// Layouts optionally provides #1442 netplay.LayoutDocument metadata for quantized binary
	// layout codecs and default per-component sync, interpolation, cadence, and owner rules.
	Layouts *netplay.LayoutDocument
	// Document optionally provides a parsed net/replication.yaml document. When set, its
	// kind-to-prefab table is cross-checked against Prefabs, its SpawnLimit applies when
	// SpawnLimit is 0, and its component rules act as defaults for Sync and SyncFromDocument.
	Document *netplay.ReplicationDocument
	// OnSpawnData, when set on a WorldMirror, is invoked with the server's custom spawnData
	// immediately after spawning the prefab and applying initial synced components. Returning
	// an error destroys the newly spawned entity and reports the error from Poll.
	OnSpawnData func(kind uint16, entity entities.Entity, id netplay.EntityID, data []byte) error
	// OnOwnerComponent, when set on a WorldReplicator, validates a client-authored update to
	// an OwnerClient component after it is decoded onto entity in the server world. Returning
	// false restores the previous value and sends an authoritative correction to the owner;
	// mutating the component on entity and returning true clamps it and sends the clamped value.
	OnOwnerComponent func(peer netplay.PeerID, id netplay.EntityID, entity entities.Entity, component string) bool
}

// PrefabsFromDocument builds a ReplicatorConfig from a parsed net/replication.yaml document
// and a map of prefab names to *entities.Prefab templates. It returns ErrInvalidConfig if
// doc is invalid or if any prefab named in doc is missing from byName.
func PrefabsFromDocument(doc *netplay.ReplicationDocument, byName map[string]*entities.Prefab) (ReplicatorConfig, error) {
	if doc == nil {
		return ReplicatorConfig{}, fmt.Errorf("%w: nil replication document", ErrInvalidConfig)
	}
	if err := doc.Validate(); err != nil {
		return ReplicatorConfig{}, fmt.Errorf("%w: %w", ErrInvalidConfig, err)
	}
	prefabs := make(map[uint16]*entities.Prefab, len(doc.Prefabs))
	for _, entry := range doc.Prefabs {
		p := byName[entry.Prefab]
		if p == nil {
			return ReplicatorConfig{}, fmt.Errorf("%w: prefab %q (kind %d) not provided", ErrInvalidConfig, entry.Prefab, entry.Kind)
		}
		if p.Name() != entry.Prefab {
			return ReplicatorConfig{}, fmt.Errorf("%w: prefab for kind %d has name %q, want %q", ErrInvalidConfig, entry.Kind, p.Name(), entry.Prefab)
		}
		prefabs[entry.Kind] = p
	}
	return ReplicatorConfig{
		Prefabs:    prefabs,
		SpawnLimit: doc.SpawnLimit,
		Document:   doc,
	}, nil
}

type validatedConfig struct {
	prefabs     map[uint16]*entities.Prefab
	prefabNames map[uint16]string
	tableHash   uint64
	spawnLimit  int
	layouts     *netplay.LayoutDocument
	doc         *netplay.ReplicationDocument
}

func validateConfig(cfg ReplicatorConfig) (validatedConfig, error) {
	if cfg.SpawnLimit < 0 {
		return validatedConfig{}, fmt.Errorf("%w: spawn limit must be non-negative", ErrInvalidConfig)
	}
	if cfg.Layouts != nil {
		if err := cfg.Layouts.Validate(); err != nil {
			return validatedConfig{}, fmt.Errorf("%w: invalid layouts: %w", ErrInvalidConfig, err)
		}
	}
	if cfg.Document != nil {
		if err := cfg.Document.Validate(); err != nil {
			return validatedConfig{}, fmt.Errorf("%w: invalid replication document: %w", ErrInvalidConfig, err)
		}
	}

	prefabs := make(map[uint16]*entities.Prefab, len(cfg.Prefabs))
	names := make(map[uint16]string, len(cfg.Prefabs))
	for kind, p := range cfg.Prefabs {
		if kind == 0 {
			return validatedConfig{}, fmt.Errorf("%w: prefab kind 0 is reserved", ErrInvalidConfig)
		}
		if p == nil {
			return validatedConfig{}, fmt.Errorf("%w: prefab kind %d is nil", ErrInvalidConfig, kind)
		}
		if p.Name() == "" {
			return validatedConfig{}, fmt.Errorf("%w: prefab kind %d has empty name", ErrInvalidConfig, kind)
		}
		prefabs[kind] = p
		names[kind] = p.Name()
	}

	spawnLimit := cfg.SpawnLimit
	if cfg.Document != nil {
		docNames := cfg.Document.ReplicatorConfig().Prefabs
		if len(docNames) != len(names) {
			return validatedConfig{}, fmt.Errorf("%w: Prefabs has %d entries, replication document declares %d", ErrInvalidConfig, len(names), len(docNames))
		}
		for k, want := range docNames {
			if got, ok := names[k]; !ok || got != want {
				return validatedConfig{}, fmt.Errorf("%w: kind %d maps to %q, replication document declares %q", ErrInvalidConfig, k, got, want)
			}
		}
		if spawnLimit == 0 {
			spawnLimit = cfg.Document.SpawnLimit
		}
	}

	return validatedConfig{
		prefabs:     prefabs,
		prefabNames: names,
		tableHash:   netplay.PrefabTableHash(names),
		spawnLimit:  spawnLimit,
		layouts:     cfg.Layouts,
		doc:         cfg.Document,
	}, nil
}

// SyncTarget is implemented by both *WorldReplicator and *WorldMirror so a game can
// share one component registration helper between server and client.
type SyncTarget interface {
	registerSpec(spec *syncedComponent) error
	hasComponent(name string) bool
	ecsWorld() *entities.World
	replicationDoc() *netplay.ReplicationDocument
	layoutDoc() *netplay.LayoutDocument
}

type syncedComponent struct {
	name            string
	goType          reflect.Type
	mode            SyncMode
	interpolateMode InterpolationMode
	every           uint32
	owner           FieldOwner
	binary          bool

	has     func(w *entities.World, e entities.Entity) bool
	encode  func(w *entities.World, e entities.Entity) ([]byte, bool, error)
	decode  func(w *entities.World, e entities.Entity, data []byte) error
	remove  func(w *entities.World, e entities.Entity)
	capture func(w *entities.World, e entities.Entity) (any, bool)
	restore func(w *entities.World, e entities.Entity, val any, had bool)
	// decodeValue decodes wire bytes into an arbitrary Go value (used for interpolation buffers).
	decodeValue func(data []byte) (any, error)
	// applyValue writes a decoded or interpolated Go value to e in w.
	applyValue func(w *entities.World, e entities.Entity, val any)
	// blend interpolates between two decoded values a and b at alpha in [0, 1].
	blend func(a, b any, alpha float32) any
}

type syncOptions[T any] struct {
	name            string
	codec           LayoutCodec[T]
	hasCodec        bool
	owner           FieldOwner
	hasOwner        bool
	every           uint32
	hasEvery        bool
	interpolateMode InterpolationMode
	hasInterpolate  bool
	lerp            func(a, b T, alpha float32) T
}

// SyncOption configures a single synced component registered with Sync[T].
type SyncOption[T any] func(*syncOptions[T])

// WithName overrides the wire component name (defaults to entities.CodecName[T] or the Go type name).
func WithName[T any](name string) SyncOption[T] {
	return func(o *syncOptions[T]) {
		o.name = name
	}
}

// WithCodec registers an explicit binary LayoutCodec[T] (such as a #1442 layout or wire codec)
// that takes precedence over entities.RegisterCodec[T].
func WithCodec[T any](codec LayoutCodec[T]) SyncOption[T] {
	return func(o *syncOptions[T]) {
		o.codec = codec
		o.hasCodec = true
	}
}

// WithOwner sets the per-component authority owner (OwnerServer by default, or OwnerClient).
func WithOwner[T any](owner FieldOwner) SyncOption[T] {
	return func(o *syncOptions[T]) {
		o.owner = owner
		o.hasOwner = true
	}
}

// WithEvery limits replication of this component to at most once every ticks Sync ticks.
func WithEvery[T any](ticks uint32) SyncOption[T] {
	return func(o *syncOptions[T]) {
		o.every = ticks
		o.hasEvery = true
	}
}

// Interpolate enables client-side interpolation for this component using InterpolateLinear
// (or an explicit InterpolationMode via WithInterpolation).
func Interpolate[T any]() SyncOption[T] {
	return func(o *syncOptions[T]) {
		o.interpolateMode = InterpolateLinear
		o.hasInterpolate = true
	}
}

// WithInterpolation sets the client-side interpolation mode (InterpolateLinear, InterpolateAngle,
// InterpolateSlerp, InterpolateStep, or InterpolateNone).
func WithInterpolation[T any](mode InterpolationMode) SyncOption[T] {
	return func(o *syncOptions[T]) {
		o.interpolateMode = mode
		o.hasInterpolate = true
	}
}

// WithLerp enables client-side interpolation with a custom blend function (for example
// quaternion slerp or custom shortest-arc blending).
func WithLerp[T any](fn func(a, b T, alpha float32) T) SyncOption[T] {
	return func(o *syncOptions[T]) {
		o.lerp = fn
		o.interpolateMode = InterpolateLinear
		o.hasInterpolate = true
	}
}

// Sync registers component type T for replication on target (a *WorldReplicator or *WorldMirror).
//
// Codec selection order:
//  1. Explicit binary LayoutCodec[T] supplied with WithCodec.
//  2. Deterministic binary layout codec derived from ReplicatorConfig.Layouts when a matching LayoutField exists.
//  3. Registered entities component codec from entities.RegisterCodec[T] on target's world.
//
// If none exists, Sync returns ErrCodecNotFound. Components not registered with Sync stay local.
func Sync[T any](target SyncTarget, mode SyncMode, opts ...SyncOption[T]) error {
	if target == nil || target.ecsWorld() == nil {
		return fmt.Errorf("%w: nil sync target", ErrInvalidConfig)
	}
	var cfg syncOptions[T]
	for _, opt := range opts {
		if opt != nil {
			opt(&cfg)
		}
	}

	w := target.ecsWorld()
	t := reflect.TypeFor[T]()
	codecName, hasECSCodec := entities.CodecName[T](w)

	name := cfg.name
	if name == "" {
		if hasECSCodec {
			name = codecName
		} else {
			name = t.Name()
		}
	}
	if name == "" {
		return fmt.Errorf("%w: component type %s requires WithName or entities.RegisterCodec", ErrInvalidConfig, t)
	}
	if strings.TrimSpace(name) != name {
		return fmt.Errorf("%w: component name %q must not have surrounding whitespace", ErrInvalidConfig, name)
	}

	// Merge defaults from ReplicationDocument (net/replication.yaml) if declared.
	if doc := target.replicationDoc(); doc != nil {
		if entry, ok := doc.Component(name); ok {
			if mode == "" && entry.Sync != "" {
				mode = entry.Sync
			}
			if !cfg.hasInterpolate && entry.Interpolate != "" {
				cfg.interpolateMode = entry.Interpolate
				cfg.hasInterpolate = true
			}
			if !cfg.hasEvery && entry.Every != 0 {
				cfg.every = entry.Every
				cfg.hasEvery = true
			}
			if !cfg.hasOwner && entry.Owner != "" {
				cfg.owner = entry.Owner
				cfg.hasOwner = true
			}
		}
	}

	// Merge defaults and optional quantized binary layout codec from LayoutDocument (#1442).
	var layoutField *netplay.LayoutField
	if layouts := target.layoutDoc(); layouts != nil {
		if f, ok := findLayoutField(layouts, name); ok {
			layoutField = &f
			if mode == "" && f.Sync != "" {
				mode = f.Sync
			}
			if !cfg.hasInterpolate && f.Interpolate != "" {
				cfg.interpolateMode = f.Interpolate
				cfg.hasInterpolate = true
			}
			if !cfg.hasEvery && f.Every != 0 {
				cfg.every = f.Every
				cfg.hasEvery = true
			}
			if !cfg.hasOwner && f.Owner != "" {
				cfg.owner = f.Owner
				cfg.hasOwner = true
			}
		}
	}

	if mode == "" {
		mode = OnChange
	}
	switch mode {
	case Always, OnChange, OnSpawn, Never:
	default:
		return fmt.Errorf("%w: unknown sync mode %q", ErrInvalidConfig, mode)
	}

	owner := cfg.owner
	if owner == "" {
		owner = OwnerServer
	}
	switch owner {
	case OwnerServer, OwnerClient:
	default:
		return fmt.Errorf("%w: unknown owner %q", ErrInvalidConfig, owner)
	}
	switch cfg.interpolateMode {
	case "", InterpolateNone, InterpolateLinear, InterpolateSlerp, InterpolateAngle, InterpolateStep:
	default:
		return fmt.Errorf("%w: unknown interpolation mode %q", ErrInvalidConfig, cfg.interpolateMode)
	}

	var codec LayoutCodec[T]
	useBinary := false
	if cfg.hasCodec {
		if !cfg.codec.valid() {
			return fmt.Errorf("%w: component %q layout codec requires both Encode and Decode", ErrInvalidConfig, name)
		}
		codec = cfg.codec
		useBinary = true
	} else if layoutField != nil {
		if lc, ok := layoutCodecFromField[T](*layoutField); ok {
			codec = lc
			useBinary = true
		}
	}

	if !useBinary && !hasECSCodec {
		return fmt.Errorf("%w: component %q (%s) has no layout codec or entities.RegisterCodec registration", ErrCodecNotFound, name, t)
	}

	lerpFn := cfg.lerp
	if lerpFn == nil && cfg.hasInterpolate && cfg.interpolateMode != "" && cfg.interpolateMode != InterpolateNone {
		lerpFn = buildDefaultInterpolator[T](cfg.interpolateMode)
	}

	spec := &syncedComponent{
		name:            name,
		goType:          t,
		mode:            mode,
		interpolateMode: cfg.interpolateMode,
		every:           cfg.every,
		owner:           owner,
		binary:          useBinary,
		has: func(w *entities.World, e entities.Entity) bool {
			return entities.Has[T](w, e)
		},
		remove: func(w *entities.World, e entities.Entity) {
			entities.Remove[T](w, e)
		},
		capture: func(w *entities.World, e entities.Entity) (any, bool) {
			v, ok := entities.Get[T](w, e)
			if !ok {
				return nil, false
			}
			return *v, true
		},
		restore: func(w *entities.World, e entities.Entity, val any, had bool) {
			if !had {
				entities.Remove[T](w, e)
				return
			}
			entities.Set[T](w, e, val.(T))
		},
		applyValue: func(w *entities.World, e entities.Entity, val any) {
			entities.Set[T](w, e, val.(T))
		},
	}

	if useBinary {
		spec.encode = func(w *entities.World, e entities.Entity) ([]byte, bool, error) {
			v, ok := entities.Get[T](w, e)
			if !ok {
				return nil, false, nil
			}
			data, err := codec.Encode(*v)
			if err != nil {
				return nil, false, err
			}
			return data, true, nil
		}
		spec.decode = func(w *entities.World, e entities.Entity, data []byte) error {
			v, err := codec.Decode(data)
			if err != nil {
				return err
			}
			entities.Set[T](w, e, v)
			return nil
		}
		spec.decodeValue = func(data []byte) (any, error) {
			return codec.Decode(data)
		}
	} else {
		ecsName := codecName
		spec.encode = func(w *entities.World, e entities.Entity) ([]byte, bool, error) {
			raw, ok, err := w.EncodeComponent(e, ecsName)
			if err != nil || !ok {
				return nil, ok, err
			}
			return []byte(raw), true, nil
		}
		spec.decode = func(w *entities.World, e entities.Entity, data []byte) error {
			return w.DecodeComponent(e, ecsName, json.RawMessage(data))
		}
	}

	if lerpFn != nil {
		spec.blend = func(a, b any, alpha float32) any {
			return lerpFn(a.(T), b.(T), alpha)
		}
	}

	return target.registerSpec(spec)
}

// SyncFromDocument registers every component declared in target's ReplicatorConfig.Document
// that is not already registered on target, using its registered entities.RegisterCodec
// codec on target's world. Call Sync[T] first for any component that needs a binary LayoutCodec
// or typed interpolation function, then call SyncFromDocument for the rest.
func SyncFromDocument(target SyncTarget) error {
	if target == nil || target.ecsWorld() == nil {
		return fmt.Errorf("%w: nil sync target", ErrInvalidConfig)
	}
	doc := target.replicationDoc()
	if doc == nil {
		return nil
	}
	w := target.ecsWorld()
	knownCodecs := make(map[string]bool)
	for _, n := range w.CodecNames() {
		knownCodecs[n] = true
	}
	for _, entry := range doc.Components {
		if target.hasComponent(entry.Name) {
			continue
		}
		if !knownCodecs[entry.Name] {
			return fmt.Errorf("%w: document component %q is not registered with entities.RegisterCodec", ErrCodecNotFound, entry.Name)
		}
		mode := entry.Sync
		if mode == "" {
			mode = OnChange
		}
		owner := entry.Owner
		if owner == "" {
			owner = OwnerServer
		}
		compName := entry.Name
		spec := &syncedComponent{
			name:            compName,
			mode:            mode,
			interpolateMode: entry.Interpolate,
			every:           entry.Every,
			owner:           owner,
			has: func(w *entities.World, e entities.Entity) bool {
				return w.HasCodec(e, compName)
			},
			encode: func(w *entities.World, e entities.Entity) ([]byte, bool, error) {
				raw, ok, err := w.EncodeComponent(e, compName)
				if err != nil || !ok {
					return nil, ok, err
				}
				return []byte(raw), true, nil
			},
			decode: func(w *entities.World, e entities.Entity, data []byte) error {
				return w.DecodeComponent(e, compName, json.RawMessage(data))
			},
			remove: func(w *entities.World, e entities.Entity) {
				_, _ = w.RemoveComponent(e, compName)
			},
			capture: func(w *entities.World, e entities.Entity) (any, bool) {
				raw, ok, err := w.EncodeComponent(e, compName)
				if err != nil || !ok {
					return nil, false
				}
				return slices.Clone([]byte(raw)), true
			},
			restore: func(w *entities.World, e entities.Entity, val any, had bool) {
				if !had {
					_, _ = w.RemoveComponent(e, compName)
					return
				}
				_ = w.DecodeComponent(e, compName, json.RawMessage(val.([]byte)))
			},
		}
		if err := target.registerSpec(spec); err != nil {
			return err
		}
	}
	return nil
}

func findLayoutField(doc *netplay.LayoutDocument, name string) (netplay.LayoutField, bool) {
	if doc == nil {
		return netplay.LayoutField{}, false
	}
	for _, layout := range doc.Layouts {
		for _, f := range layout.Fields {
			if f.Name == name {
				return f, true
			}
		}
	}
	return netplay.LayoutField{}, false
}

// SpawnOption configures a server-side WorldReplicator.Spawn call.
type SpawnOption func(*spawnParams)

type spawnParams struct {
	owner netplay.PeerID
	setup func(w *entities.World, e entities.Entity)
}

// WithOwnerPeer assigns initial client ownership to peer when spawning an entity.
// PeerID(0) (the default) leaves authority with the server.
func WithOwnerPeer(peer netplay.PeerID) SpawnOption {
	return func(p *spawnParams) {
		p.owner = peer
	}
}

// WithSetup runs fn on the newly spawned entity before its initial synced components
// are encoded and sent to peers.
func WithSetup(fn func(w *entities.World, e entities.Entity)) SpawnOption {
	return func(p *spawnParams) {
		prev := p.setup
		if prev == nil {
			p.setup = fn
			return
		}
		p.setup = func(w *entities.World, e entities.Entity) {
			prev(w, e)
			if fn != nil {
				fn(w, e)
			}
		}
	}
}

type compCache struct {
	present      bool
	data         []byte
	hasLastTick  bool
	lastSentTick uint32
}

type serverRecord struct {
	netID         netplay.EntityID
	entity        entities.Entity
	kind          uint16
	hasSpawnData  bool
	spawnData     []byte
	compState     map[string]*compCache
	clientSeq     uint32
	hasClientSeq  bool
	correctionSeq uint32
	lastProps     []byte
}

// WorldReplicator bridges an authoritative entities.World onto a netplay.ServerWorld.
// It spawns registered prefabs locally and replicates chosen components to connected peers,
// enforcing ReplicatorConfig.SpawnLimit and per-component owner rules.
type WorldReplicator struct {
	server *netplay.ServerWorld
	world  *entities.World
	cfg    validatedConfig

	onOwnerComponent func(peer netplay.PeerID, id netplay.EntityID, entity entities.Entity, component string) bool

	specs       []*syncedComponent
	specsByName map[string]*syncedComponent
	specsByType map[reflect.Type]*syncedComponent

	byNet map[netplay.EntityID]*serverRecord
	byECS map[entities.Entity]netplay.EntityID

	unhookDestroy func()
	despawning    bool
}

// NewWorldReplicator creates an authoritative WorldReplicator bridging world onto server.
func NewWorldReplicator(server *netplay.ServerWorld, world *entities.World, cfg ReplicatorConfig) (*WorldReplicator, error) {
	if server == nil {
		return nil, fmt.Errorf("%w: nil ServerWorld", ErrInvalidConfig)
	}
	if world == nil {
		return nil, fmt.Errorf("%w: nil entities.World", ErrInvalidConfig)
	}
	vcfg, err := validateConfig(cfg)
	if err != nil {
		return nil, err
	}
	r := &WorldReplicator{
		server:           server,
		world:            world,
		cfg:              vcfg,
		onOwnerComponent: cfg.OnOwnerComponent,
		specsByName:      make(map[string]*syncedComponent),
		specsByType:      make(map[reflect.Type]*syncedComponent),
		byNet:            make(map[netplay.EntityID]*serverRecord),
		byECS:            make(map[entities.Entity]netplay.EntityID),
	}
	r.unhookDestroy = world.OnDestroy(func(e entities.Entity) {
		if r.despawning {
			return
		}
		if id, ok := r.byECS[e]; ok {
			delete(r.byECS, e)
			delete(r.byNet, id)
			r.server.Despawn(id)
		}
	})
	server.OnOwnerUpdate = r.handleOwnerUpdate
	return r, nil
}

func (r *WorldReplicator) ecsWorld() *entities.World                    { return r.world }
func (r *WorldReplicator) replicationDoc() *netplay.ReplicationDocument { return r.cfg.doc }
func (r *WorldReplicator) layoutDoc() *netplay.LayoutDocument           { return r.cfg.layouts }
func (r *WorldReplicator) hasComponent(name string) bool {
	_, ok := r.specsByName[name]
	return ok
}

func (r *WorldReplicator) registerSpec(spec *syncedComponent) error {
	if _, dup := r.specsByName[spec.name]; dup {
		return fmt.Errorf("%w: %q", ErrDuplicateComponent, spec.name)
	}
	if spec.goType != nil {
		if _, dup := r.specsByType[spec.goType]; dup {
			return fmt.Errorf("%w: %s", ErrDuplicateComponent, spec.goType)
		}
		r.specsByType[spec.goType] = spec
	}
	r.specsByName[spec.name] = spec
	r.specs = append(r.specs, spec)
	slices.SortFunc(r.specs, func(a, b *syncedComponent) int {
		return cmp.Compare(a.name, b.name)
	})
	return nil
}

// TableHash returns the deterministic 64-bit fingerprint of the registered prefab table.
func (r *WorldReplicator) TableHash() uint64 { return r.cfg.tableHash }

// Count returns the number of currently tracked live replicated entities.
func (r *WorldReplicator) Count() int { return len(r.byNet) }

// Entity returns the local entities.Entity mapped to netID.
func (r *WorldReplicator) Entity(netID netplay.EntityID) (entities.Entity, bool) {
	rec, ok := r.byNet[netID]
	if !ok {
		return entities.Zero, false
	}
	return rec.entity, true
}

// NetID returns the replicated netplay.EntityID mapped to e.
func (r *WorldReplicator) NetID(e entities.Entity) (netplay.EntityID, bool) {
	id, ok := r.byECS[e]
	return id, ok
}

// Kind returns the registered prefab kind of netID.
func (r *WorldReplicator) Kind(netID netplay.EntityID) (uint16, bool) {
	rec, ok := r.byNet[netID]
	if !ok {
		return 0, false
	}
	return rec.kind, true
}

// Spawn instantiates the registered prefab for kind in the server's entities.World,
// attaches optional custom spawnData and SpawnOptions (such as WithOwnerPeer or WithSetup),
// encodes initial synced components, and registers the entity in ServerWorld.
//
// Returns ErrUnknownKind if kind is not registered, or ErrSpawnLimitReached if spawning
// would exceed ReplicatorConfig.SpawnLimit.
func (r *WorldReplicator) Spawn(kind uint16, spawnData []byte, opts ...SpawnOption) (entities.Entity, netplay.EntityID, error) {
	prefab, ok := r.cfg.prefabs[kind]
	if !ok {
		return entities.Zero, 0, fmt.Errorf("%w: kind %d", ErrUnknownKind, kind)
	}
	if r.cfg.spawnLimit > 0 && len(r.byNet) >= r.cfg.spawnLimit {
		return entities.Zero, 0, fmt.Errorf("%w: limit %d", ErrSpawnLimitReached, r.cfg.spawnLimit)
	}
	var params spawnParams
	for _, opt := range opts {
		if opt != nil {
			opt(&params)
		}
	}

	e := prefab.Spawn(r.world)
	if e == entities.Zero {
		return entities.Zero, 0, fmt.Errorf("%w: prefab %q returned zero entity", ErrInvalidConfig, prefab.Name())
	}
	if params.setup != nil {
		params.setup(r.world, e)
		if !r.world.Alive(e) {
			return entities.Zero, 0, fmt.Errorf("%w: entity destroyed during spawn setup", ErrInvalidConfig)
		}
	}

	rec := &serverRecord{
		entity:       e,
		kind:         kind,
		hasSpawnData: len(spawnData) > 0,
		spawnData:    slices.Clone(spawnData),
		compState:    make(map[string]*compCache, len(r.specs)),
	}
	for _, spec := range r.specs {
		if spec.mode == Never {
			continue
		}
		data, present, err := spec.encode(r.world, e)
		if err != nil {
			r.world.Destroy(e)
			return entities.Zero, 0, fmt.Errorf("worldsync: encode initial %q on kind %d: %w", spec.name, kind, err)
		}
		rec.compState[spec.name] = &compCache{
			present: present,
			data:    slices.Clone(data),
		}
	}

	props := r.buildProps(rec)
	rec.lastProps = props

	var netOpts []netplay.SpawnOption
	if params.owner != 0 {
		netOpts = append(netOpts, netplay.Owner(params.owner))
	}
	netID := r.server.Spawn(netplay.EntityState{
		ComponentState: netplay.ComponentState{
			Kind:  kind,
			Props: props,
		},
	}, netOpts...)
	rec.netID = netID
	r.byNet[netID] = rec
	r.byECS[e] = netID
	return e, netID, nil
}

// Despawn removes e from both ServerWorld and the server's entities.World.
func (r *WorldReplicator) Despawn(e entities.Entity) bool {
	id, ok := r.byECS[e]
	if !ok {
		return false
	}
	return r.DespawnID(id)
}

// DespawnID removes netID from ServerWorld and destroys its mapped entity in entities.World.
func (r *WorldReplicator) DespawnID(netID netplay.EntityID) bool {
	rec, ok := r.byNet[netID]
	if !ok {
		return false
	}
	delete(r.byNet, netID)
	delete(r.byECS, rec.entity)
	r.server.Despawn(netID)
	if r.world.Alive(rec.entity) {
		r.despawning = true
		r.world.Destroy(rec.entity)
		r.despawning = false
	}
	return true
}

// SetOwner transfers client ownership of netID to owner (PeerID(0) returns authority to server).
func (r *WorldReplicator) SetOwner(netID netplay.EntityID, owner netplay.PeerID) bool {
	if _, ok := r.byNet[netID]; !ok {
		return false
	}
	return r.server.SetOwner(netID, owner)
}

// SetEntityOwner transfers client ownership of entity e to owner (PeerID(0) returns authority to server).
func (r *WorldReplicator) SetEntityOwner(e entities.Entity, owner netplay.PeerID) bool {
	id, ok := r.byECS[e]
	if !ok {
		return false
	}
	return r.SetOwner(id, owner)
}

func (r *WorldReplicator) buildProps(rec *serverRecord) []byte {
	f := wireFrame{
		tableHash:        r.cfg.tableHash,
		hasSpawnData:     rec.hasSpawnData,
		spawnData:        rec.spawnData,
		hasClientSeq:     rec.hasClientSeq,
		clientSeq:        rec.clientSeq,
		hasCorrectionSeq: rec.correctionSeq > 0,
		correctionSeq:    rec.correctionSeq,
	}
	for _, spec := range r.specs {
		if spec.mode == Never {
			continue
		}
		cc := rec.compState[spec.name]
		if cc == nil {
			continue
		}
		if !cc.present {
			f.components = append(f.components, wireComponent{
				name:        spec.name,
				removed:     true,
				binary:      spec.binary,
				clientOwned: spec.owner == OwnerClient,
			})
			continue
		}
		f.components = append(f.components, wireComponent{
			name:        spec.name,
			removed:     false,
			binary:      spec.binary,
			clientOwned: spec.owner == OwnerClient,
			data:        cc.data,
		})
	}
	return encodeWireFrame(f)
}

// Sync reads dirty or due synced components from the server's entities.World and updates
// ServerWorld. Dead entities are automatically despawned. Call Step to run Sync followed
// by ServerWorld.Step.
func (r *WorldReplicator) Sync(tick uint32) error {
	ids := make([]netplay.EntityID, 0, len(r.byNet))
	for id := range r.byNet {
		ids = append(ids, id)
	}
	slices.Sort(ids)

	for _, id := range ids {
		rec := r.byNet[id]
		if !r.world.Alive(rec.entity) {
			delete(r.byNet, id)
			delete(r.byECS, rec.entity)
			r.server.Despawn(id)
			continue
		}
		curState, exists := r.server.Entity(id)
		if !exists {
			delete(r.byNet, id)
			delete(r.byECS, rec.entity)
			continue
		}

		changed := false
		ownerCompServerOverride := false
		for _, spec := range r.specs {
			if spec.mode == Never || spec.mode == OnSpawn {
				continue
			}
			cc := rec.compState[spec.name]
			if cc == nil {
				cc = &compCache{}
				rec.compState[spec.name] = cc
			}
			if spec.every > 1 && cc.hasLastTick && tick-cc.lastSentTick < spec.every {
				continue
			}
			data, present, err := spec.encode(r.world, rec.entity)
			if err != nil {
				return fmt.Errorf("worldsync: encode %q on entity %d: %w", spec.name, id, err)
			}
			differs := present != cc.present || (present && !bytes.Equal(data, cc.data))
			if spec.mode == OnChange && !differs {
				continue
			}
			if differs || spec.mode == Always {
				if differs && spec.owner == OwnerClient && curState.Owner != 0 {
					ownerCompServerOverride = true
				}
				cc.present = present
				cc.data = slices.Clone(data)
				cc.hasLastTick = true
				cc.lastSentTick = tick
				if differs {
					changed = true
				}
			}
		}

		if ownerCompServerOverride {
			rec.correctionSeq++
			changed = true
		}
		if !changed {
			continue
		}
		props := r.buildProps(rec)
		if bytes.Equal(props, rec.lastProps) {
			continue
		}
		rec.lastProps = props
		curState.Props = props
		r.server.Update(id, curState)
	}
	return nil
}

// Step synchronizes entities.World into ServerWorld and then executes ServerWorld.Step(tick),
// processing incoming client acknowledgments and validated owner component updates and
// broadcasting full/delta snapshots to connected peers.
func (r *WorldReplicator) Step(tick uint32) error {
	if err := r.Sync(tick); err != nil {
		return err
	}
	return r.server.Step(tick)
}

func (r *WorldReplicator) handleOwnerUpdate(peer netplay.PeerID, id netplay.EntityID, next *netplay.EntityState) bool {
	rec, ok := r.byNet[id]
	if !ok || !r.world.Alive(rec.entity) {
		return false
	}
	cur, exists := r.server.Entity(id)
	if !exists {
		return false
	}
	// Preserve every authoritative EntityState field outside Props (including Kind)
	// so an owning client cannot forge entity kind or non-Props state.
	base := cur.ComponentState
	base.Kind = rec.kind

	rejectWithCorrection := func() bool {
		rec.correctionSeq++
		props := r.buildProps(rec)
		rec.lastProps = props
		next.ComponentState = base
		next.Props = props
		return true
	}

	frame, err := decodeWireFrame(next.Props)
	if err != nil || frame.tableHash != r.cfg.tableHash || len(frame.components) == 0 {
		return rejectWithCorrection()
	}

	// Reject any attempt by a client to write an unknown, server-owned, or wire-format-mismatched component.
	for _, wc := range frame.components {
		spec, exists := r.specsByName[wc.name]
		if !exists || spec.owner != OwnerClient || spec.mode == Never || spec.mode == OnSpawn {
			return rejectWithCorrection()
		}
		if !wc.removed && wc.binary != spec.binary {
			return rejectWithCorrection()
		}
	}

	anyCorrected := false
	for _, wc := range frame.components {
		spec := r.specsByName[wc.name]
		prevVal, prevHad := spec.capture(r.world, rec.entity)
		if wc.removed {
			spec.remove(r.world, rec.entity)
		} else {
			if err := spec.decode(r.world, rec.entity, wc.data); err != nil {
				spec.restore(r.world, rec.entity, prevVal, prevHad)
				anyCorrected = true
				continue
			}
		}

		if r.onOwnerComponent != nil && !r.onOwnerComponent(peer, id, rec.entity, spec.name) {
			spec.restore(r.world, rec.entity, prevVal, prevHad)
			anyCorrected = true
			continue
		}

		encoded, present, err := spec.encode(r.world, rec.entity)
		if err != nil {
			spec.restore(r.world, rec.entity, prevVal, prevHad)
			anyCorrected = true
			continue
		}
		// If OnOwnerComponent clamped or modified the component, flag a correction so the
		// owning client snaps to the server's clamped value.
		if wc.removed != !present || (present && !bytes.Equal(encoded, wc.data)) {
			anyCorrected = true
		}

		cc := rec.compState[spec.name]
		if cc == nil {
			cc = &compCache{}
			rec.compState[spec.name] = cc
		}
		cc.present = present
		cc.data = slices.Clone(encoded)
	}

	if frame.hasClientSeq {
		rec.hasClientSeq = true
		rec.clientSeq = frame.clientSeq
	}
	if anyCorrected {
		rec.correctionSeq++
	}
	props := r.buildProps(rec)
	rec.lastProps = props
	next.ComponentState = base
	next.Props = props
	return true
}

// Close detaches lifecycle hooks installed on world and server.
func (r *WorldReplicator) Close() {
	if r == nil {
		return
	}
	if r.unhookDestroy != nil {
		r.unhookDestroy()
		r.unhookDestroy = nil
	}
	if r.server != nil {
		r.server.OnOwnerUpdate = nil
	}
}

const maxInterpSnapshots = 32

type interpSample struct {
	tick   uint32
	ext    int64
	values map[string]any
}

type mirrorRecord struct {
	netID             netplay.EntityID
	entity            entities.Entity
	kind              uint16
	lastOwner         netplay.PeerID
	lastCorrectionSeq uint32
	clientSeq         uint32
	samples           []interpSample
}

// WorldMirror mirrors a netplay.ClientWorld into a client entities.World, spawning
// registered prefabs by kind, applying synced components with optional interpolation,
// publishing client-owned components, and reporting unknown kinds or prefab table
// mismatches rather than silently dropping entities.
type WorldMirror struct {
	client *netplay.ClientWorld
	world  *entities.World
	cfg    validatedConfig

	onSpawnData func(kind uint16, entity entities.Entity, id netplay.EntityID, data []byte) error

	specs       []*syncedComponent
	specsByName map[string]*syncedComponent
	specsByType map[reflect.Type]*syncedComponent

	byNet map[netplay.EntityID]*mirrorRecord
	byECS map[entities.Entity]netplay.EntityID

	pendingSpawns      map[netplay.EntityID]netplay.EntityState
	pendingDespawns    []netplay.EntityID
	pendingOwnerChange map[netplay.EntityID]bool

	applied   int
	lastErr   error
	hasEpoch  bool
	lastEpoch uint32
	hasTick   bool
	lastTick  uint32
	lastExt   int64

	unhookDestroy func()
}

// NewWorldMirror creates a client WorldMirror mirroring client into world.
func NewWorldMirror(client *netplay.ClientWorld, world *entities.World, cfg ReplicatorConfig) (*WorldMirror, error) {
	if client == nil {
		return nil, fmt.Errorf("%w: nil ClientWorld", ErrInvalidConfig)
	}
	if world == nil {
		return nil, fmt.Errorf("%w: nil entities.World", ErrInvalidConfig)
	}
	vcfg, err := validateConfig(cfg)
	if err != nil {
		return nil, err
	}
	m := &WorldMirror{
		client:             client,
		world:              world,
		cfg:                vcfg,
		onSpawnData:        cfg.OnSpawnData,
		specsByName:        make(map[string]*syncedComponent),
		specsByType:        make(map[reflect.Type]*syncedComponent),
		byNet:              make(map[netplay.EntityID]*mirrorRecord),
		byECS:              make(map[entities.Entity]netplay.EntityID),
		pendingSpawns:      make(map[netplay.EntityID]netplay.EntityState),
		pendingOwnerChange: make(map[netplay.EntityID]bool),
	}
	m.unhookDestroy = world.OnDestroy(func(e entities.Entity) {
		if id, ok := m.byECS[e]; ok {
			delete(m.byECS, e)
			delete(m.byNet, id)
		}
	})
	client.OnSpawn = func(st netplay.EntityState) {
		m.pendingSpawns[st.ID] = st.Clone()
	}
	client.OnDespawn = func(id netplay.EntityID) {
		delete(m.pendingSpawns, id)
		m.pendingDespawns = append(m.pendingDespawns, id)
	}
	client.OnOwnerChanged = func(id netplay.EntityID, _, _ netplay.PeerID) {
		m.pendingOwnerChange[id] = true
	}
	return m, nil
}

func (m *WorldMirror) ecsWorld() *entities.World                    { return m.world }
func (m *WorldMirror) replicationDoc() *netplay.ReplicationDocument { return m.cfg.doc }
func (m *WorldMirror) layoutDoc() *netplay.LayoutDocument           { return m.cfg.layouts }
func (m *WorldMirror) hasComponent(name string) bool {
	_, ok := m.specsByName[name]
	return ok
}

func (m *WorldMirror) registerSpec(spec *syncedComponent) error {
	if _, dup := m.specsByName[spec.name]; dup {
		return fmt.Errorf("%w: %q", ErrDuplicateComponent, spec.name)
	}
	if spec.goType != nil {
		if _, dup := m.specsByType[spec.goType]; dup {
			return fmt.Errorf("%w: %s", ErrDuplicateComponent, spec.goType)
		}
		m.specsByType[spec.goType] = spec
	}
	m.specsByName[spec.name] = spec
	m.specs = append(m.specs, spec)
	slices.SortFunc(m.specs, func(a, b *syncedComponent) int {
		return cmp.Compare(a.name, b.name)
	})
	return nil
}

// TableHash returns the deterministic 64-bit fingerprint of the client's registered prefab table.
func (m *WorldMirror) TableHash() uint64 { return m.cfg.tableHash }

// Count returns the number of currently mirrored live entities.
func (m *WorldMirror) Count() int { return len(m.byNet) }

// Applied returns the number of snapshots applied during the most recent Poll call.
func (m *WorldMirror) Applied() int { return m.applied }

// Err returns the most recent error encountered by Poll, or nil when healthy.
func (m *WorldMirror) Err() error { return m.lastErr }

// Entity returns the local entities.Entity mapped to netID.
func (m *WorldMirror) Entity(netID netplay.EntityID) (entities.Entity, bool) {
	rec, ok := m.byNet[netID]
	if !ok {
		return entities.Zero, false
	}
	return rec.entity, true
}

// NetID returns the replicated netplay.EntityID mapped to e.
func (m *WorldMirror) NetID(e entities.Entity) (netplay.EntityID, bool) {
	id, ok := m.byECS[e]
	return id, ok
}

// Kind returns the registered prefab kind of netID.
func (m *WorldMirror) Kind(netID netplay.EntityID) (uint16, bool) {
	rec, ok := m.byNet[netID]
	if !ok {
		return 0, false
	}
	return rec.kind, true
}

// Poll drains snapshots from ClientWorld, spawns registered prefabs for new entities,
// applies synced components, despawns removed entities, and maintains the EntityID <-> entities.Entity
// mapping. Unknown kinds, prefab table mismatches, decode failures, and OnSpawnData errors
// are returned explicitly (and stored in Err) rather than silently dropped.
func (m *WorldMirror) Poll() error {
	m.applied = m.client.Poll()

	var firstErr error
	recordErr := func(err error) {
		if err != nil && firstErr == nil {
			firstErr = err
		}
	}

	if err := m.client.Err(); err != nil {
		recordErr(err)
	}

	// 1. Apply despawns first (including epoch resets and ClientWorld.Reset).
	for _, id := range m.pendingDespawns {
		if rec, ok := m.byNet[id]; ok {
			delete(m.byNet, id)
			delete(m.byECS, rec.entity)
			if m.world.Alive(rec.entity) {
				m.world.Destroy(rec.entity)
			}
		}
	}
	m.pendingDespawns = m.pendingDespawns[:0]

	epoch, hasEpoch := m.client.Epoch()
	tick, hasLatest := m.client.LatestTick()
	if !hasLatest {
		// ClientWorld has no snapshots (initial state or after ClientWorld.Reset).
		m.resetEpochState()
		m.lastErr = firstErr
		return firstErr
	}

	if m.hasEpoch && (!hasEpoch || epoch != m.lastEpoch) {
		// Server epoch changed (restart/new match): reset tick timeline and clear any leftover entities.
		m.resetEpochState()
	}
	m.hasEpoch = hasEpoch
	m.lastEpoch = epoch

	if m.applied == 0 && len(m.pendingSpawns) == 0 && len(m.pendingOwnerChange) == 0 {
		m.lastErr = firstErr
		return firstErr
	}

	var ext int64
	if !m.hasTick {
		ext = int64(tick)
		m.hasTick = true
	} else {
		ext = m.lastExt + int64(int32(tick-m.lastTick))
	}
	m.lastTick = tick
	m.lastExt = ext

	// Collect all live entity IDs to process in deterministic EntityID order:
	// newly spawned IDs plus currently mirrored IDs.
	idSet := make(map[netplay.EntityID]struct{}, len(m.byNet)+len(m.pendingSpawns))
	for id := range m.pendingSpawns {
		idSet[id] = struct{}{}
	}
	for id := range m.byNet {
		idSet[id] = struct{}{}
	}
	ids := make([]netplay.EntityID, 0, len(idSet))
	for id := range idSet {
		ids = append(ids, id)
	}
	slices.Sort(ids)

	for _, id := range ids {
		st, exists := m.client.Entity(id)
		if !exists {
			delete(m.pendingSpawns, id)
			delete(m.pendingOwnerChange, id)
			continue
		}

		frame, err := decodeWireFrame(st.Props)
		if err != nil {
			delete(m.pendingSpawns, id)
			recordErr(fmt.Errorf("entity %d: %w", id, err))
			continue
		}
		if frame.tableHash != m.cfg.tableHash {
			delete(m.pendingSpawns, id)
			recordErr(fmt.Errorf("%w: server table hash 0x%016x != client table hash 0x%016x (entity %d)", ErrPrefabTableMismatch, frame.tableHash, m.cfg.tableHash, id))
			continue
		}

		rec, mirrored := m.byNet[id]
		isNew := !mirrored
		if isNew {
			prefab, known := m.cfg.prefabs[st.Kind]
			if !known {
				delete(m.pendingSpawns, id)
				recordErr(fmt.Errorf("%w: kind %d (entity %d)", ErrUnknownKind, st.Kind, id))
				continue
			}
			e := prefab.Spawn(m.world)
			if e == entities.Zero {
				delete(m.pendingSpawns, id)
				recordErr(fmt.Errorf("%w: prefab %q returned zero entity", ErrInvalidConfig, prefab.Name()))
				continue
			}
			rec = &mirrorRecord{
				netID:             id,
				entity:            e,
				kind:              st.Kind,
				lastOwner:         st.Owner,
				lastCorrectionSeq: frame.correctionSeq,
			}
			if err := m.applyComponents(rec, st, frame, true, false, tick, ext); err != nil {
				if m.world.Alive(e) {
					m.world.Destroy(e)
				}
				delete(m.pendingSpawns, id)
				recordErr(err)
				continue
			}
			if frame.hasSpawnData && m.onSpawnData != nil {
				if err := m.onSpawnData(st.Kind, e, id, slices.Clone(frame.spawnData)); err != nil {
					if m.world.Alive(e) {
						m.world.Destroy(e)
					}
					delete(m.pendingSpawns, id)
					recordErr(err)
					continue
				}
			}
			delete(m.pendingSpawns, id)
			delete(m.pendingOwnerChange, id)
			if !m.world.Alive(e) {
				continue
			}
			m.byNet[id] = rec
			m.byECS[e] = id
			continue
		}

		// Existing mirrored entity.
		ownerChanged := m.pendingOwnerChange[id] || rec.lastOwner != st.Owner
		delete(m.pendingOwnerChange, id)
		delete(m.pendingSpawns, id)
		if !m.world.Alive(rec.entity) {
			delete(m.byNet, id)
			delete(m.byECS, rec.entity)
			continue
		}
		if err := m.applyComponents(rec, st, frame, false, ownerChanged, tick, ext); err != nil {
			recordErr(err)
		}
		rec.lastOwner = st.Owner
		if int32(frame.correctionSeq-rec.lastCorrectionSeq) > 0 {
			rec.lastCorrectionSeq = frame.correctionSeq
		}
	}

	m.lastErr = firstErr
	return firstErr
}

func (m *WorldMirror) resetEpochState() {
	if len(m.byNet) > 0 {
		ids := make([]netplay.EntityID, 0, len(m.byNet))
		for id := range m.byNet {
			ids = append(ids, id)
		}
		slices.Sort(ids)
		for _, id := range ids {
			rec := m.byNet[id]
			delete(m.byNet, id)
			delete(m.byECS, rec.entity)
			if m.world.Alive(rec.entity) {
				m.world.Destroy(rec.entity)
			}
		}
	}
	clear(m.pendingOwnerChange)
	m.hasEpoch = false
	m.lastEpoch = 0
	m.hasTick = false
	m.lastTick = 0
	m.lastExt = 0
}

func (m *WorldMirror) applyComponents(rec *mirrorRecord, st netplay.EntityState, frame wireFrame, isNew, ownerChanged bool, tick uint32, ext int64) error {
	locallyOwned := m.client.Owns(rec.netID)
	serverCorrected := int32(frame.correctionSeq-rec.lastCorrectionSeq) > 0

	var interpVals map[string]any
	for _, wc := range frame.components {
		spec, registered := m.specsByName[wc.name]
		if !registered || spec.mode == Never {
			// Non-synced components stay local.
			continue
		}
		// Keep locally authored OwnerClient components on the owning peer unless this is
		// initial spawn, an ownership transition, or an authoritative server correction.
		if spec.owner == OwnerClient && locallyOwned && !isNew && !ownerChanged && !serverCorrected {
			continue
		}
		if wc.removed {
			spec.remove(m.world, rec.entity)
			if spec.blend != nil {
				for i := range rec.samples {
					delete(rec.samples[i].values, spec.name)
				}
			}
			continue
		}
		if wc.binary != spec.binary {
			return fmt.Errorf("%w: component %q wire format mismatch (entity %d)", ErrMalformedPayload, spec.name, rec.netID)
		}
		if spec.blend != nil && spec.applyValue != nil {
			var val any
			if spec.decodeValue != nil {
				var err error
				val, err = spec.decodeValue(wc.data)
				if err != nil {
					return fmt.Errorf("worldsync: decode %q on entity %d: %w", spec.name, rec.netID, err)
				}
				spec.applyValue(m.world, rec.entity, val)
			} else {
				if err := spec.decode(m.world, rec.entity, wc.data); err != nil {
					return fmt.Errorf("worldsync: decode %q on entity %d: %w", spec.name, rec.netID, err)
				}
				var ok bool
				val, ok = spec.capture(m.world, rec.entity)
				if !ok {
					continue
				}
			}
			if interpVals == nil {
				interpVals = make(map[string]any)
			}
			interpVals[spec.name] = val
			continue
		}
		if err := spec.decode(m.world, rec.entity, wc.data); err != nil {
			return fmt.Errorf("worldsync: decode %q on entity %d: %w", spec.name, rec.netID, err)
		}
	}

	if len(interpVals) > 0 {
		n := len(rec.samples)
		switch {
		case n > 0 && rec.samples[n-1].ext == ext:
			rec.samples[n-1].values = interpVals
		case n > 0 && ext < rec.samples[n-1].ext:
			// Ignore out-of-order stale sample so samples remain strictly monotonic by ext.
		default:
			rec.samples = append(rec.samples, interpSample{
				tick:   tick,
				ext:    ext,
				values: interpVals,
			})
			if len(rec.samples) > maxInterpSnapshots {
				drop := len(rec.samples) - maxInterpSnapshots
				copy(rec.samples, rec.samples[drop:])
				clear(rec.samples[maxInterpSnapshots:])
				rec.samples = rec.samples[:maxInterpSnapshots]
			}
		}
	}
	return nil
}

// Interpolate blends all interpolated synced components of mirrored entities at renderTick
// across buffered authoritative snapshots and writes the blended values into the client's
// entities.World. Client-owned components currently owned by this client are not overwritten.
func (m *WorldMirror) Interpolate(renderTick float64) {
	if !m.hasTick || math.IsNaN(renderTick) || math.IsInf(renderTick, 0) {
		return
	}
	delta := math.Remainder(renderTick-float64(m.lastTick), 1<<32)
	if math.IsNaN(delta) || math.IsInf(delta, 0) {
		return
	}
	at := float64(m.lastExt) + delta

	ids := make([]netplay.EntityID, 0, len(m.byNet))
	for id := range m.byNet {
		ids = append(ids, id)
	}
	slices.Sort(ids)

	for _, id := range ids {
		rec := m.byNet[id]
		if !m.world.Alive(rec.entity) || len(rec.samples) == 0 {
			continue
		}
		locallyOwned := m.client.Owns(id)
		samples := rec.samples
		n := len(samples)

		var s0, s1 interpSample
		var alpha float32
		switch {
		case n == 1 || at <= float64(samples[0].ext):
			s0, s1, alpha = samples[0], samples[0], 0
		case at >= float64(samples[n-1].ext):
			s0, s1, alpha = samples[n-1], samples[n-1], 1
		default:
			idx := 0
			for idx+1 < n && float64(samples[idx+1].ext) < at {
				idx++
			}
			s0 = samples[idx]
			s1 = samples[idx+1]
			if s1.ext <= s0.ext {
				alpha = 1
			} else {
				alpha = float32(clampAlpha((at - float64(s0.ext)) / float64(s1.ext-s0.ext)))
			}
		}

		for _, spec := range m.specs {
			if spec.blend == nil || spec.applyValue == nil {
				continue
			}
			if spec.owner == OwnerClient && locallyOwned {
				continue
			}
			v1, ok1 := s1.values[spec.name]
			if !ok1 {
				continue
			}
			v0, ok0 := s0.values[spec.name]
			if !ok0 {
				spec.applyValue(m.world, rec.entity, v1)
				continue
			}
			spec.applyValue(m.world, rec.entity, spec.blend(v0, v1, alpha))
		}
	}
}

// Publish encodes and sends all OwnerClient components for every mirrored entity currently
// owned by this client through ClientWorld.Publish. Returns how many entities were published.
func (m *WorldMirror) Publish() (int, error) {
	ids := make([]netplay.EntityID, 0, len(m.byNet))
	for id := range m.byNet {
		if m.client.Owns(id) {
			ids = append(ids, id)
		}
	}
	slices.Sort(ids)
	sent := 0
	for _, id := range ids {
		if err := m.PublishEntity(id); err != nil {
			return sent, err
		}
		sent++
	}
	return sent, nil
}

// PublishEntity encodes and sends all OwnerClient components of netID from the client's
// entities.World to the server via ClientWorld.Publish. Returns ErrNotOwner if this client
// does not currently own netID.
func (m *WorldMirror) PublishEntity(netID netplay.EntityID) error {
	rec, ok := m.byNet[netID]
	if !ok || !m.world.Alive(rec.entity) || !m.client.Owns(netID) {
		return fmt.Errorf("%w: entity %d", ErrNotOwner, netID)
	}
	var comps []wireComponent
	for _, spec := range m.specs {
		if spec.owner != OwnerClient || spec.mode == Never || spec.mode == OnSpawn {
			continue
		}
		data, present, err := spec.encode(m.world, rec.entity)
		if err != nil {
			return fmt.Errorf("worldsync: encode owner component %q on entity %d: %w", spec.name, netID, err)
		}
		if !present {
			comps = append(comps, wireComponent{
				name:        spec.name,
				removed:     true,
				binary:      spec.binary,
				clientOwned: true,
			})
			continue
		}
		comps = append(comps, wireComponent{
			name:        spec.name,
			binary:      spec.binary,
			clientOwned: true,
			data:        data,
		})
	}
	if len(comps) == 0 {
		return nil
	}
	rec.clientSeq++
	payload := encodeWireFrame(wireFrame{
		tableHash:    m.cfg.tableHash,
		hasClientSeq: true,
		clientSeq:    rec.clientSeq,
		components:   comps,
	})
	st, ok := m.client.Entity(netID)
	if !ok {
		return fmt.Errorf("%w: entity %d", ErrNotOwner, netID)
	}
	st.Props = payload
	if !m.client.Publish(netID, st) {
		return fmt.Errorf("%w: publish refused for entity %d", ErrNotOwner, netID)
	}
	return nil
}

// Close detaches callbacks installed on client and world.
func (m *WorldMirror) Close() {
	if m == nil {
		return
	}
	if m.unhookDestroy != nil {
		m.unhookDestroy()
		m.unhookDestroy = nil
	}
	if m.client == nil {
		return
	}
	m.client.OnSpawn = nil
	m.client.OnDespawn = nil
	m.client.OnOwnerChanged = nil
}
