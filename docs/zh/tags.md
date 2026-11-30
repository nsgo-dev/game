# Gameplay 标签

`pkg/tags` 提供严格的版本化 YAML 注册表、带引用计数的层级标签容器，以及用于技能、AI、物品和 UI 共享词汇的 all/any/none 查询。

## 注册表

`tags.Parse` 读取注册表文件，`tags.Encode` 按名称排序后写回（示例见[文件格式](formats.md#gameplay-标签)）。未知字段、尾随的 YAML 文档、缺失或不支持的版本以及无效或重复的名称都会被拒绝，并返回指明行号的 `*loaderr.Error`。

| 字段 | 类型 | 含义 |
| --- | --- | --- |
| `version` | int | 固定为 `1` |
| `tags[].name` | string | 以点分隔的段，每段以字母开头，后接字母、数字、`_` 或 `-`，例如 `status.debuff.stun`；每一段都是前一段的子标签 |
| `tags[].description` | string，可选 | 标签的含义 |

`Registry.Has(name)` 报告注册表是否精确声明了某个名称。

## 容器与查询

`Container` 保存一个实体拥有的标签，并为每个标签记录引用计数，因此授予同一标签的两个来源不会互相移除对方的授予：`Add` 增加一次引用，`Remove` 减少一次，最后一次引用移除时删除该标签。`Add` 会忽略无效名称。

子标签蕴含其父标签。容器持有 `status.debuff` 或其下的任意标签（例如 `status.debuff.stun`）时，`Container.Has("status.debuff")` 为真；但只持有 `status.debuff` 时不匹配 `status.debuff.stun`。`HasExact` 只匹配名称本身。带 `all`、`any` 和 `none` 列表的 `Query` 按 `Has` 的方式比较每个标签：`Match` 要求具备全部 `all` 标签、在 `any` 非空时至少具备其中一个，且不具备任何 `none` 标签。
