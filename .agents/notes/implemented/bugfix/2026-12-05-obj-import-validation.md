# OBJ importer validates face indices before normal generation

## Decision

Validate every parsed face index before deriving normals. Malformed OBJ input is untrusted author data and must return a path-bearing error instead of allowing an indexing panic.

## Alternatives rejected

- Rely on the parser to reject indices: the parser can preserve malformed indices in its output.
- Validate only while encoding groups: normal generation runs earlier and can panic first.
