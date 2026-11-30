# 关卡进度

`pkg/progression` 定义了版本化关卡包，包含唯一 ID、1 到 3 星目标以及解锁关卡所需的星数。解析器拒绝未知字段和无效阈值，`Encode` 生成确定性的 YAML。规则只处理数据，因此游戏可以单独保存已得星数，并在选关界面和无头测试中复用同一套检查。

## 关卡包文件

```yaml
version: 1
levels:
  - id: meadow-1
    stars: 3
  - id: meadow-2
    stars: 3
    unlockAt: 2
```

`stars` 是关卡最多能给的星数，取 1 到 3；`unlockAt` 是玩家累计需要多少星才能打开该关卡，省略时为 0。`progression.Parse` 拒绝未知字段、第二个 YAML 文档、不是 1 的版本、空关卡包、空的、带首尾空格或重复的 `id`，以及超出范围的数值，返回指明字段的 `*loaderr.Error`，例如 `levels[1].id`。`Pack.Unlocked(id, stars)` 报告累计拥有 `stars` 颗星的玩家能否进入该关卡。
