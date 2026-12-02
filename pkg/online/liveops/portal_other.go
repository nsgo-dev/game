//go:build !(js && wasm)

package liveops

func detectCurrentPortalProvider() PortalProvider {
	return PortalNone
}

func newPlatformPortalSDK(PortalProvider, string) PortalSDK {
	return nil
}
