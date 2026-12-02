package loot

// SchemaURL is where the JSON Schema of version 1 loot documents is published. Encode names it in a yaml-language-server comment on the document's first line, so editors and AI tools validate and complete loot tables as they are written.
const SchemaURL = "https://nsgo.games/schemas/loot.v1.json"

// SchemaComment is the first line Encode writes: a YAML comment that points a YAML language server at SchemaURL. Parse ignores it like any other comment.
const SchemaComment = "# yaml-language-server: $schema=" + SchemaURL
