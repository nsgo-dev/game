// Package lagcomp is experimental: its API and documented formats may change in a minor release; see https://nsgo.games/docs/stability/.
//
// Package lagcomp provides bounded server-side lag compensation queries for
// replicated 2D and 3D hit volumes. It keeps recent authoritative snapshots,
// rewinds a client's rendered tick within that history, and answers raycast or
// overlap queries while excluding the supplied shooter entity.
package lagcomp
