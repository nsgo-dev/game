# 团队协作

NSGo 项目按 Git 的审查和合并流程设计。场景、预制件、资源、设置和数据都保存在可审查的文本文件中，仓库还记录稳定文件 ID，以及所有队友都应审查的权限规则。

## 提交项目文件

把这些文件和游戏代码、资源一起提交。

| 文件 | 用途 |
| --- | --- |
| `game.yaml` | 项目身份、场景、输入、音频、资源和导出预设 |
| `nsgo.yaml` | NSGo 构建、开发和签名设置 |
| `game.index.yaml` | 项目文件和引用的稳定 UID 与哈希 |
| `permissions.yaml` | 项目使用编辑器和智能体时共享的权限 |
| `.gitattributes` | LF 文本文件、二进制媒体和场景合并驱动 |
| `go.mod`、`go.sum` | 项目使用的 Go 与 NSGo 版本 |

不要把 `.nsgo/`、`.game/`、`dist/` 和构建输出提交到 Git。编辑器把检查点、线程和每个人的状态放在 `.nsgo/`，资源缓存和本机编辑器状态放在 `.game/`。生成的发布目录应作为 CI 工件或发布上传内容保存。

Starter 模板带有 `.gitattributes`。旧项目克隆后运行一次合并设置命令：

```sh
go tool game merge -setup
```

它会写入本地 `merge.nsgo-scene.driver` 配置，并把规范的文本、二进制和场景规则加入 `.gitattributes`。用 `go tool game merge -check` 可以检查设置而不修改文件。

## 让每个克隆保持一致

使用 `go.mod` 中的 Go 版本，以及模块 `tool` 和 `require` 行锁定的 NSGo 版本。在游戏仓库根目录运行 `go tool nsgo test ./...`，不要使用全局安装的版本。合并驱动属于本地 Git 配置，所以每位队友和每个 CI checkout 都要运行 `go tool game merge -setup` 或等效步骤。

模板的属性文件强制文本使用 LF。即使 Windows 队友启用了 `core.autocrlf`，也要保留这条规则，避免 YAML 和 `game.index.yaml` 只因克隆使用 CRLF 就发生变化。不要手动修改换行符来解决冲突。

## 二进制美术与大文件

Git 可以按行合并 YAML 和 Go，NSGo 场景驱动可以按对象 ID 合并场景。图片、音频、字体、模型和压缩纹理仍是二进制文件。把分层美术、3D 制作文件和长音频等大型源文件放在 Git LFS 中，并跟踪项目实际使用的扩展名：

```sh
git lfs install
git lfs track "*.psd" "*.blend" "*.wav"
git add .gitattributes
```

把 LFS 指针和 `.gitattributes` 的改动一起提交。无法并行编辑的资源启用 LFS 锁定，编辑前锁定，合并后解锁：

```sh
git lfs lock assets/hero.blend
git lfs unlock assets/hero.blend
```

图集、KTX2 纹理和发布包应能从文本项目设置和源美术可重复生成。除非项目把它们作为源文件发布，或平台要求提交产物，否则只在构建工件中保存它们。

## 避免同时修改同一内容

大型场景一次交给一位负责人。多人需要并行工作时，把关卡拆成更小的场景或预制件。场景合并驱动按稳定 ID 合并对象、子对象和连接。它报告冲突时，在编辑器或生成的冲突报告中解决，然后运行 `game check`。

让 `game.index.yaml` 和它描述的文件一起维护。文件由 Git 或其他工具移动后，从项目根目录运行 `go tool game index`，并提交索引更新。不要在索引冲突时直接选择一边，场景和资源合并后再次运行命令，让路径、UID 和内容哈希描述合并后的树。

`permissions.yaml` 中涉及全项目的权限改动应像代码一样审查。本机的智能体设置和编辑器偏好放在 `.nsgo/`，不要在克隆之间复制。

## 审查门槛

修改场景、地图、资源或项目设置的拉取请求应包含文本差异和改动原因。审查者可以直接检查对象 ID 与 YAML 字段，然后运行与 CI 相同的门槛：

```sh
go tool game check .
go tool game index -check .
go tool nsgo test ./...
go tool nsgo check -target macos,windows,linux,android,web
```

`game check` 检查缺失引用和格式错误的地图。`game index -check` 在不写入索引的情况下报告 UID 过期或缺失，并在索引过期时失败。场景变化影响玩法时，加入针对性的测试或确定性 playtest。CI 应使用项目锁定的 Go 与 NSGo 版本运行这些命令。

## 持续集成

从模板生成的 workflow 开始，并把项目专用检查放在旁边。小型项目通常检查格式、`go tool nsgo test ./...`，以及发布目标的 `go tool nsgo check`。项目提交场景或索引时，再加入 `game check` 和 `game index -check`；使用实验性导出预设时加入 `game release -strict`。可以缓存 Go 模块和 NSGo 构建缓存，但不要缓存 `.nsgo/` 检查点或权限文件。

## 发布与热修复

让 `main` 持续前进，版本进入最终测试时切出发布分支，例如 `release/1.4`。为通过所有目标检查的提交打标签。紧急发布修复在该分支上完成、构建和测试，再把修复 cherry-pick 回 `main`，让下个版本也包含它。每次商店发布都增加 `game.yaml` 的 `appVersion`，保持反向 DNS `id` 不变，并让 `game release` 生成各平台包和构建元数据。

把发布说明和资源署名记录在项目中，把签名凭据放在 CI secret 或平台钥匙串中。[构建与发布](shipping.md)指南介绍各目标的签名和上传。场景合并边界、项目级 CI 检查和二进制锁定等待解决问题见 [#1532](https://github.com/nsgo-dev/game/issues/1532)、[#1534](https://github.com/nsgo-dev/game/issues/1534) 和 [#1535](https://github.com/nsgo-dev/game/issues/1535)。
