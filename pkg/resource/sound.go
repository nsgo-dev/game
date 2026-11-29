package resource

import (
	"fmt"
	"io/fs"
	"math"

	"github.com/nsgo-dev/game/pkg/loaderr"
)

// Sound describes a deterministic randomized sound cue and optional 3D attenuation.
type Sound struct {
	Header   `yaml:",inline"`
	Name     string         `yaml:"name,omitempty"`
	Bus      string         `yaml:"bus,omitempty"`
	Limit    int            `yaml:"limit,omitempty"`
	Mode     string         `yaml:"mode,omitempty"`
	Pitch    [2]float32     `yaml:"pitch,omitempty"`
	Volume   [2]float32     `yaml:"volume,omitempty"`
	Variants []SoundVariant `yaml:"variants"`
	Spatial  *SoundSpatial  `yaml:"spatial,omitempty"`
}

// SoundVariant is one source clip and its relative selection weight.
type SoundVariant struct {
	Source string  `yaml:"source"`
	Weight float32 `yaml:"weight,omitempty"`
}

// SoundSpatial describes optional distance attenuation and a directional cone.
type SoundSpatial struct {
	Near    float32    `yaml:"near,omitempty"`
	Far     float32    `yaml:"far,omitempty"`
	Rolloff string     `yaml:"rolloff,omitempty"`
	Cone    *SoundCone `yaml:"cone,omitempty"`
}

// SoundCone describes the full inner and outer cone angles in radians.
type SoundCone struct {
	Inner     float32 `yaml:"inner,omitempty"`
	Outer     float32 `yaml:"outer,omitempty"`
	OuterGain float32 `yaml:"outerGain,omitempty"`
}

// Kind returns KindSound.
func (s *Sound) Kind() Kind { return KindSound }

// Validate checks the header and that the voice limit, pitch, volume and other ranges are valid, returning a *loaderr.Error naming the field at fault.
func (s *Sound) Validate() error {
	if s == nil {
		return loaderr.Errorf("", "provide sound", "resource: nil sound")
	}
	if err := s.Header.validate(KindSound); err != nil {
		return err
	}
	if s.Limit < 0 {
		return loaderr.Errorf("limit", "set limit to a non-negative voice count", "resource: sound limit %d must be non-negative", s.Limit)
	}
	if err := soundRange("pitch", s.Pitch, false); err != nil {
		return err
	}
	if err := soundRange("volume", s.Volume, true); err != nil {
		return err
	}
	if len(s.Variants) == 0 {
		return loaderr.Errorf("variants", "provide at least one source clip", "resource: sound must have at least one variant")
	}
	for i, v := range s.Variants {
		if v.Source == "" || !fs.ValidPath(v.Source) || v.Source == "." {
			return loaderr.Errorf(fmt.Sprintf("variants[%d].source", i), "set source to a slash-separated project-relative audio path", "resource: sound variant %d source %q is not a valid project path", i, v.Source)
		}
		if math.IsNaN(float64(v.Weight)) || math.IsInf(float64(v.Weight), 0) || v.Weight < 0 {
			return loaderr.Errorf(fmt.Sprintf("variants[%d].weight", i), "set weight to a finite number >= 0", "resource: sound variant %d weight %v must be finite and non-negative", i, v.Weight)
		}
	}
	if s.Mode != "" && s.Mode != "random" && s.Mode != "randomNoRepeat" && s.Mode != "sequential" {
		return loaderr.Errorf("mode", "choose random, randomNoRepeat or sequential", "resource: sound mode %q is invalid", s.Mode)
	}
	if s.Spatial != nil {
		if !finiteNonNegative(s.Spatial.Near) || !finiteNonNegative(s.Spatial.Far) || s.Spatial.Far < s.Spatial.Near {
			return loaderr.Errorf("spatial", "set near and far to finite non-negative distances with far >= near", "resource: sound spatial range is invalid")
		}
		if s.Spatial.Rolloff != "" && s.Spatial.Rolloff != "linear" && s.Spatial.Rolloff != "inverse" && s.Spatial.Rolloff != "exponential" {
			return loaderr.Errorf("spatial.rolloff", "choose linear, inverse or exponential", "resource: sound spatial rolloff %q is invalid", s.Spatial.Rolloff)
		}
		if c := s.Spatial.Cone; c != nil {
			const maxAngle = float32(2 * math.Pi)
			if !finiteNonNegative(c.Inner) || !finiteNonNegative(c.Outer) || c.Inner > c.Outer || c.Outer > maxAngle {
				return loaderr.Errorf("spatial.cone", "set inner and outer to angles in [0, 2π] with inner <= outer", "resource: sound cone angles are invalid")
			}
			if math.IsNaN(float64(c.OuterGain)) || math.IsInf(float64(c.OuterGain), 0) || c.OuterGain < 0 || c.OuterGain > 1 {
				return loaderr.Errorf("spatial.cone.outerGain", "set outerGain to a finite number in [0, 1]", "resource: sound cone outerGain %v is invalid", c.OuterGain)
			}
		}
	}
	return nil
}

func soundRange(field string, values [2]float32, unit bool) error {
	if !finiteNonNegative(values[0]) || !finiteNonNegative(values[1]) || values[1] < values[0] || (unit && values[1] > 1) {
		fix := "set both values to finite non-negative numbers with max >= min"
		if unit {
			fix = "set both values to finite numbers in [0, 1] with max >= min"
		}
		return loaderr.Errorf(field, fix, "resource: sound %s range is invalid", field)
	}
	return nil
}

func finiteNonNegative(v float32) bool {
	return !math.IsNaN(float64(v)) && !math.IsInf(float64(v), 0) && v >= 0
}
