//go:build !(js && wasm)

package ngio

func detectSessionID() string {
	return ""
}
