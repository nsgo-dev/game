# Validate OBJ material textures during import

OBJ material libraries may reference diffuse textures with `map_Kd`. The importer now resolves each path relative to the MTL file and fails with the source filename when the texture is missing, preventing silently incomplete scene models. Existing embedded material color handling remains unchanged.
