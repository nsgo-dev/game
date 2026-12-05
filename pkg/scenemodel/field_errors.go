package scenemodel

import (
	"errors"
	"slices"

	"github.com/nsgo-dev/game/pkg/sceneformat"
)

// objectFieldError records the object field responsible for a build failure.
// Build attaches the object's document path before returning the error.
type objectFieldError struct {
	field string
	err   error
}

func (e *objectFieldError) Error() string { return e.err.Error() }
func (e *objectFieldError) Unwrap() error { return e.err }

// materialBuildError marks a material load failure so model build errors can
// point at an object's material override instead of its model field.
type materialBuildError struct{ err error }

func (e *materialBuildError) Error() string { return e.err.Error() }
func (e *materialBuildError) Unwrap() error { return e.err }

// materialFieldError is a material file's value that Build cannot draw, at the field path leads to in the material file, such as ["toon", "bands"]. locateBuildError and locateCSGError append path to the document path of the object's material field.
type materialFieldError struct {
	path []string
	err  error
}

func (e *materialFieldError) Error() string { return e.err.Error() }
func (e *materialFieldError) Unwrap() error { return e.err }

// withMaterialField returns path followed by the material file field of a *materialFieldError in err, or path itself when err holds none.
func withMaterialField(path []string, err error) []string {
	var me *materialFieldError
	if !errors.As(err, &me) {
		return path
	}
	return append(slices.Clone(path), me.path...)
}

func locateBuildError(err error, root []string) error {
	var oe *objectFieldError
	if errors.As(err, &oe) {
		if root == nil {
			return oe.err
		}
		return &sceneformat.FieldError{Path: withMaterialField(append(slices.Clone(root), oe.field), oe.err), Err: oe.err}
	}
	return locateCSGError(err, root)
}
