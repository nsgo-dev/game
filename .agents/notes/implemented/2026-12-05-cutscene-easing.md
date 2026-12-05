# Cutscene timeline easing names

Timeline clip easing now delegates recognized names to `resource.Interp`, keeping legacy curves unchanged while allowing the shared animation easing catalog. Unknown names remain rejected during validation.
