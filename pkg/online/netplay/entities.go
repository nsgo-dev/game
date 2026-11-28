package netplay

// EntitySpawn describes a replicated prefab spawn request. Kind selects a
// registered prefab and Components carries its initial component payloads.
type EntitySpawn struct {
	ID         uint64
	Kind       string
	Components map[string][]byte
}

// Validate checks that the spawn has a stable ID and registered kind.
func (s EntitySpawn) Validate(registered map[string]bool) error {
	if s.ID == 0 {
		return ErrInvalidEntitySpawn("entity id is zero")
	}
	if s.Kind == "" || !registered[s.Kind] {
		return ErrInvalidEntitySpawn("unknown prefab kind")
	}
	return nil
}

type invalidEntitySpawn string

func (e invalidEntitySpawn) Error() string      { return "netplay: invalid entity spawn: " + string(e) }
// ErrInvalidEntitySpawn returns an error describing an invalid spawn request.
func ErrInvalidEntitySpawn(reason string) error { return invalidEntitySpawn(reason) }
