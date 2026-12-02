//go:build !((darwin && !ios) || (linux && !android) || windows)

package eos

func openNativeDriver(_ Config) (Driver, error) {
	return nil, ErrUnavailable
}
