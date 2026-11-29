# 发布

打标签前，更新 `README.md`、两个文档索引、编辑器与模板中的 `go.mod` 以及固定的 NSGo 版本引用，并为每项用户可见变更在 `changelog.d/` 下添加片段。在仓库根目录运行 `go run ./tools/changelog check`、`collect`、`release X.Y.Z` 和 `verify-release X.Y.Z`。审查生成的 `CHANGELOG.md`、稳定性表、API 兼容性说明、Schema 与发布产物，然后针对支持的目标运行 `go tool nsgo check` 和完整的 `go tool nsgo test` 矩阵，再推送标签。记录实验性路径变化，以及 NSGo 升级影响的稳定签名。
