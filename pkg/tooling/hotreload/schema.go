package hotreload

// MaterialSchemaURL is where the JSON Schema of version 1 shader material files is published. EncodeMaterial names it in a yaml-language-server comment on the file's first line, so editors and AI tools validate and complete materials as they are written.
const MaterialSchemaURL = "https://nsgo.games/schemas/material.v1.json"

// MaterialSchemaComment is the first line EncodeMaterial writes: a YAML comment that points a YAML language server at MaterialSchemaURL. ParseMaterial ignores it like any other comment.
const MaterialSchemaComment = "# yaml-language-server: $schema=" + MaterialSchemaURL
