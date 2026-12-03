//go:build !android

package schedule

// Embed IANA time zone data so minimal server containers, iOS, desktop and WebAssembly resolve zones without host zoneinfo. Android is excluded because Go's time package reads the system tzdata there (time/zoneinfo_android.go), so embedding would only add about 450 KB to every APK and AAB.
import _ "time/tzdata"
