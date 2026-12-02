package rhythm

// SchemaURL is where the JSON Schema of version 1 beat maps is published. EncodeBeatMap names it in a yaml-language-server comment on the file's first line, so editors and AI tools validate and complete beat maps as they are written.
const SchemaURL = "https://nsgo.games/schemas/beatmap.v1.json"

// SchemaComment is the first line EncodeBeatMap writes: a YAML comment that points a YAML language server at SchemaURL. ParseBeatMap ignores it like any other comment.
const SchemaComment = "# yaml-language-server: $schema=" + SchemaURL
