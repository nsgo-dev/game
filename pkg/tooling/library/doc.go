// Package library is experimental: its API and documented formats may change in a minor release; see https://nsgo.games/docs/stability/.
//
// Package library finds shared asset packs, editor plugin packs and templates in a library and installs them into a game project.
//
// # The Index
//
// A library is a text index anyone can add a pack or a Go plugin to with a pull request: a versioned YAML file (index.yaml, IndexFileName) listing each pack's name, kind, version, description, tags, license, source and digest and, from version 2 on, its optional authors, homepage, icon and screenshots, and each Go plugin's name, module, latest version, engine constraint, the same metadata and the digest of its plugin.yaml. A plugin entry holds metadata only, as its code stays in its Go module. ParseIndex reads versions 1 and 2 and refuses unknown fields, fields a version 1 index cannot hold, other versions, duplicate names and sources that leave the library, and EncodeIndex writes the deterministic form ParseIndex reads back unchanged, in the index's own version. Index.Search finds packs by kind and by words in their names, descriptions and tags, and Index.SearchPlugins finds plugins by words in their names, modules, descriptions and tags.
//
// # Packs
//
// A pack is a directory holding a manifest, pack.yaml (ManifestFileName), and the files it lists. The manifest names the pack, gives its kind (asset, plugin or template, as project.PackKinds names them), its version and license, the project directory its files go to (into, by default packs/<name>), and the references installing it adds to game.yaml: autoload scenes and resources, and, for a plugin pack, the editor plugins it turns on. A pack's digest (Digest) is the SHA-256 of a sha256sum-style listing of its files, pack.yaml included, so the index pins the exact bytes of every file whatever form they were fetched in.
//
// # Fetching
//
// Open reads an index from a directory, a file or an http(s) URL, and Library.Fetch fetches a pack from its source, relative to the index or an absolute URL, file by file as its manifest lists them, and refuses one whose digest, name, kind or version differs from its index entry. Plain http is accepted only for a loopback host, for the index and for a pack's absolute source alike; anything else must use https, every file is limited to MaxFileSize bytes, and without a Library.Client a request gives up on a server that stalls.
//
// # Installing
//
// PlanInstall works out what installing a fetched pack does to a project, without writing anything: the files to write and remove, and the project.File afterwards, which records the pack under packs with the files it wrote and the references it added. Installing a pack again updates it, replacing its files and references with the new version's; a file that is already in the project and is not the pack's is refused rather than overwritten. A pack's files and the directory they go to must stay inside the project, outside hidden directories such as .github, with names every platform can hold and no two differing only in case, and may not be Go source or another file the Go toolchain builds. PlanRemove undoes an install. Change.Apply then writes the files and game.yaml, restoring what it changed when a write fails. Install and Remove do both for a project directory, and the game library command and the scene editor's library panel run them.
package library
