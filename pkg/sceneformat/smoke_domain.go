package sceneformat

import (
	"fmt"
	"slices"
	"strconv"

	"github.com/nsgo-dev/nsgo/core"
)

// SmokeBoundary selects how a smoke domain treats its outer faces (SmokeDomainDoc.Boundary).
type SmokeBoundary string

const (
	// SmokeBoundaryClosed makes the domain's faces solid walls: smoke stays inside and velocity normal to a wall is zero.
	SmokeBoundaryClosed SmokeBoundary = "closed"
	// SmokeBoundaryOpen lets smoke and heat leave the domain through its faces.
	SmokeBoundaryOpen SmokeBoundary = "open"
)

// SmokeSourceShape selects the region a smoke source fills inside the source object's local [-0.5, 0.5]^3 box (SmokeSourceDoc.Shape).
type SmokeSourceShape string

const (
	// SmokeSourceSphere fills the ellipsoid inscribed in the source object's local box, sized by its 3D scale.
	SmokeSourceSphere SmokeSourceShape = "sphere"
	// SmokeSourceBox fills the source object's local box, sized by its 3D scale.
	SmokeSourceBox SmokeSourceShape = "box"
)

// MaxSmokeResolution is the largest SmokeDomainDoc.Resolution. Resolution counts cells along the domain's longest axis and the other axes have at most as many, so a domain has at most MaxSmokeResolution^3 = 2^21 cells.
const MaxSmokeResolution = 128

// DefaultSmokeStepRate is the simulation rate in steps per second when SmokeDomainDoc.StepRate is 0.
const DefaultSmokeStepRate float32 = 24

// SmokeSourceDoc injects smoke, heat and velocity into a smoke domain from the region of another scene object (SmokeDomainDoc.Sources).
type SmokeSourceDoc struct {
	// Object is the ID of the scene object whose 3D transform and scale place the source; required. Moving that object, for example with a cutscene actor track, moves the source.
	Object string `yaml:"object"`
	// Shape selects SmokeSourceSphere ("sphere") or SmokeSourceBox ("box"); empty defaults to sphere.
	Shape SmokeSourceShape `yaml:"shape,omitempty" schema:"enum=sphere|box"`
	// Rate is the smoke density added per second inside the source region; must be finite and non-negative.
	Rate float32 `yaml:"rate,omitempty" schema:"minimum=0"`
	// Temperature is the temperature the source sets inside its region; must be finite and non-negative.
	Temperature float32 `yaml:"temperature,omitempty" schema:"minimum=0"`
	// Velocity is the velocity in world units per second the source adds inside its region; every component must be finite.
	Velocity [3]float32 `yaml:"velocity,omitempty,flow"`
	// Start is the scene time in seconds at which the source starts emitting; must be finite and non-negative.
	Start float32 `yaml:"start,omitempty" schema:"minimum=0"`
	// End is the scene time in seconds at which the source stops emitting; 0 emits forever, otherwise it must be finite and greater than Start.
	End float32 `yaml:"end,omitempty" schema:"minimum=0"`
}

// SmokeFireDoc makes a smoke domain glow where it is hot (SmokeDomainDoc.Fire).
type SmokeFireDoc struct {
	// Ignition is the temperature above which cells emit light; must be finite and non-negative.
	Ignition float32 `yaml:"ignition,omitempty" schema:"minimum=0"`
	// EmissionRamp lists CSS colors (sRGB) spread evenly from the ignition temperature to the hottest temperature, mapping temperature to emitted light.
	EmissionRamp []string `yaml:"emissionRamp,omitempty,flow"`
}

// SmokeDomainDoc configures a smoke and fire simulation domain attached to an object (ObjectDoc.SmokeDomain). The domain is the object's local [-0.5, 0.5]^3 box, placed and sized by the object's 3D transform and scale. Version 4.
type SmokeDomainDoc struct {
	// Resolution is the number of simulation cells along the domain's longest axis, from 2 to 128; the other axes get cells in proportion to their length.
	Resolution int `yaml:"resolution" schema:"minimum=2,maximum=128"`
	// StepRate is the number of fixed simulation steps per second; 0 defaults to 24. Must be finite and non-negative.
	StepRate float32 `yaml:"stepRate,omitempty" schema:"minimum=0"`
	// Substeps splits every step into this many equal solver substeps; 0 defaults to 1. Must be non-negative.
	Substeps int `yaml:"substeps,omitempty" schema:"minimum=0"`
	// Seed seeds the generator behind any noise the solver uses, so the same document always simulates the same way.
	Seed int64 `yaml:"seed,omitempty"`
	// Boundary selects SmokeBoundaryClosed ("closed") or SmokeBoundaryOpen ("open"); empty defaults to closed.
	Boundary SmokeBoundary `yaml:"boundary,omitempty" schema:"enum=closed|open"`
	// Buoyancy is the upward force per unit of smoke density; must be finite and non-negative.
	Buoyancy float32 `yaml:"buoyancy,omitempty" schema:"minimum=0"`
	// HeatBuoyancy is the upward force per unit of temperature; must be finite and non-negative.
	HeatBuoyancy float32 `yaml:"heatBuoyancy,omitempty" schema:"minimum=0"`
	// Vorticity is the vorticity confinement strength that keeps small swirls alive; must be finite and non-negative.
	Vorticity float32 `yaml:"vorticity,omitempty" schema:"minimum=0"`
	// Dissipation is the fraction of smoke density lost per second; must be finite and non-negative.
	Dissipation float32 `yaml:"dissipation,omitempty" schema:"minimum=0"`
	// Cooling is the fraction of temperature lost per second; must be finite and non-negative.
	Cooling float32 `yaml:"cooling,omitempty" schema:"minimum=0"`
	// Density is the volumetric extinction in inverse world units per unit of simulated smoke density; must be finite and non-negative.
	Density float32 `yaml:"density,omitempty" schema:"minimum=0"`
	// Color is the optional CSS scattering albedo color of the smoke (sRGB); empty defaults to "#ffffff".
	Color string `yaml:"color,omitempty"`
	// Anisotropy is the Henyey-Greenstein scattering phase asymmetry in [-1, 1] (0 is isotropic, positive favors forward scattering).
	Anisotropy float32 `yaml:"anisotropy,omitempty" schema:"minimum=-1,maximum=1"`
	// Fire optionally makes hot cells emit light.
	Fire *SmokeFireDoc `yaml:"fire,omitempty"`
	// Sources lists the objects that inject smoke, heat and velocity into the domain.
	Sources []SmokeSourceDoc `yaml:"sources,omitempty"`
}

// EffectiveStepRate returns s.StepRate, defaulting to DefaultSmokeStepRate (24) when 0.
func (s *SmokeDomainDoc) EffectiveStepRate() float32 {
	if s == nil || s.StepRate == 0 {
		return DefaultSmokeStepRate
	}
	return s.StepRate
}

// EffectiveSubsteps returns s.Substeps, defaulting to 1 when 0.
func (s *SmokeDomainDoc) EffectiveSubsteps() int {
	if s == nil || s.Substeps == 0 {
		return 1
	}
	return s.Substeps
}

// EffectiveBoundary returns s.Boundary, defaulting to SmokeBoundaryClosed when empty.
func (s *SmokeDomainDoc) EffectiveBoundary() SmokeBoundary {
	if s == nil || s.Boundary == "" {
		return SmokeBoundaryClosed
	}
	return s.Boundary
}

// EffectiveColor returns s.Color, defaulting to "#ffffff" when empty.
func (s *SmokeDomainDoc) EffectiveColor() string {
	if s == nil || s.Color == "" {
		return "#ffffff"
	}
	return s.Color
}

// Clone returns a deep copy of s, or nil when s is nil.
func (s *SmokeDomainDoc) Clone() *SmokeDomainDoc {
	if s == nil {
		return nil
	}
	out := *s
	out.Sources = slices.Clone(s.Sources)
	if s.Fire != nil {
		f := *s.Fire
		f.EmissionRamp = slices.Clone(s.Fire.EmissionRamp)
		out.Fire = &f
	}
	return &out
}

// validateSmokeDomain checks an object's SmokeDomain field at path p (pointing to the object or override). Source object references are checked separately, by validateSmokeSourceRefs, once every object ID of the scene is known.
func validateSmokeDomain(version int, p []string, where string, s *SmokeDomainDoc) error {
	if s == nil {
		return nil
	}
	fp := at(p, "smokeDomain")
	if version < 4 {
		return fieldErr(fp, "sceneformat: %s: smokeDomain needs version 4, not %d", where, version)
	}
	if s.Resolution < 2 || s.Resolution > MaxSmokeResolution {
		return fieldErr(at(fp, "resolution"), "sceneformat: %s smokeDomain resolution %d must be in [2, %d]", where, s.Resolution, MaxSmokeResolution)
	}
	if !isFinite(s.StepRate) || s.StepRate < 0 {
		return fieldErr(at(fp, "stepRate"), "sceneformat: %s smokeDomain stepRate %v must be finite and non-negative", where, s.StepRate)
	}
	if s.Substeps < 0 {
		return fieldErr(at(fp, "substeps"), "sceneformat: %s smokeDomain substeps %d must be non-negative", where, s.Substeps)
	}
	switch s.Boundary {
	case "", SmokeBoundaryClosed, SmokeBoundaryOpen:
	default:
		return fieldErr(at(fp, "boundary"), "sceneformat: %s smokeDomain boundary %q is invalid (want closed or open)", where, s.Boundary)
	}
	for _, f := range []struct {
		name string
		v    float32
	}{{"buoyancy", s.Buoyancy}, {"heatBuoyancy", s.HeatBuoyancy}, {"vorticity", s.Vorticity}, {"dissipation", s.Dissipation}, {"cooling", s.Cooling}, {"density", s.Density}} {
		if !isFinite(f.v) || f.v < 0 {
			return fieldErr(at(fp, f.name), "sceneformat: %s smokeDomain %s %v must be finite and non-negative", where, f.name, f.v)
		}
	}
	if s.Color != "" {
		if _, err := core.ParseColor(s.Color); err != nil {
			return fieldErr(at(fp, "color"), "sceneformat: %s smokeDomain color %q: %w", where, s.Color, err)
		}
	}
	if !isFinite(s.Anisotropy) || s.Anisotropy < -1 || s.Anisotropy > 1 {
		return fieldErr(at(fp, "anisotropy"), "sceneformat: %s smokeDomain anisotropy %v must be finite and in [-1, 1]", where, s.Anisotropy)
	}
	if s.Fire != nil {
		firep := at(fp, "fire")
		if !isFinite(s.Fire.Ignition) || s.Fire.Ignition < 0 {
			return fieldErr(at(firep, "ignition"), "sceneformat: %s smokeDomain fire ignition %v must be finite and non-negative", where, s.Fire.Ignition)
		}
		for i, c := range s.Fire.EmissionRamp {
			if _, err := core.ParseColor(c); err != nil {
				return fieldErr(at(firep, "emissionRamp", strconv.Itoa(i)), "sceneformat: %s smokeDomain fire emissionRamp color %q: %w", where, c, err)
			}
		}
	}
	for i := range s.Sources {
		src := &s.Sources[i]
		sp := at(fp, "sources", strconv.Itoa(i))
		if src.Object == "" {
			return fieldErr(at(sp, "object"), "sceneformat: %s smokeDomain source %d has an empty object", where, i)
		}
		switch src.Shape {
		case "", SmokeSourceSphere, SmokeSourceBox:
		default:
			return fieldErr(at(sp, "shape"), "sceneformat: %s smokeDomain source %d shape %q is invalid (want sphere or box)", where, i, src.Shape)
		}
		for _, f := range []struct {
			name string
			v    float32
		}{{"rate", src.Rate}, {"temperature", src.Temperature}, {"start", src.Start}} {
			if !isFinite(f.v) || f.v < 0 {
				return fieldErr(at(sp, f.name), "sceneformat: %s smokeDomain source %d %s %v must be finite and non-negative", where, i, f.name, f.v)
			}
		}
		for axis, v := range src.Velocity {
			if !isFinite(v) {
				return fieldErr(at(sp, "velocity", strconv.Itoa(axis)), "sceneformat: %s smokeDomain source %d velocity %v must be finite", where, i, src.Velocity)
			}
		}
		if !isFinite(src.End) || (src.End != 0 && src.End <= src.Start) {
			return fieldErr(at(sp, "end"), "sceneformat: %s smokeDomain source %d end %v must be 0 or finite and greater than start %v", where, i, src.End, src.Start)
		}
	}
	return nil
}

// validateSmokeSourceRefs checks that every smoke domain source in objs and their descendants names an object among ids. path points to objs in the document.
func validateSmokeSourceRefs(path []string, layer string, objs []ObjectDoc, ids map[string]struct{}) error {
	for j := range objs {
		o := &objs[j]
		op := at(path, strconv.Itoa(j))
		if o.SmokeDomain != nil {
			for i := range o.SmokeDomain.Sources {
				ref := o.SmokeDomain.Sources[i].Object
				if _, ok := ids[ref]; !ok {
					return fieldErr(at(op, "smokeDomain", "sources", strconv.Itoa(i), "object"), "sceneformat: layer %q object %q smokeDomain source %d object %q names no object of the scene", layer, o.ID, i, ref)
				}
			}
		}
		if err := validateSmokeSourceRefs(at(op, "children"), layer, o.Children, ids); err != nil {
			return err
		}
	}
	return nil
}

// CheckObjectSmokeDomain checks o.SmokeDomain as Validate checks it in a version 4 scene, except for source object references, which need the whole scene.
func CheckObjectSmokeDomain(o *ObjectDoc) error {
	if o == nil {
		return nil
	}
	return validateSmokeDomain(CurrentVersion, nil, fmt.Sprintf("object %q", o.ID), o.SmokeDomain)
}
