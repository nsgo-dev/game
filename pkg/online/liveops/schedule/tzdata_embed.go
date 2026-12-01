//go:build !android

package schedule

// Embed IANA time zone data so minimal server containers, iOS, and WebAssembly
// resolve zones without host zoneinfo. Android reads the system tzdata directly
// via stdlib time/zoneinfo_android.go without paying the ~450 KiB binary cost.
import _ "time/tzdata"
