//go:build js

package portmap

func defaultTargetProvider() Provider {
	return unsupportedProvider{}
}

func closeAllActive() error {
	return nil
}
