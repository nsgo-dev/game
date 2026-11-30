# 生成导演

`spawn.Document` 与 `spawn.Director` 为射击和幸存者类游戏提供确定性的带版本波次计划。`Director.Step` 只输出 `Spawn` 而不创建实体，让存活数不超过 `maxLive`，并用 `RingPosition` 把事件放在摄像机矩形外。把 `Director.State` 与游戏存档或回放一起保存。

## 波次文件

```yaml
version: 1
maxLive: 40
maxPerStep: 3
waves:
  - at: 0
    groups:
      - {enemy: bat, count: 6, interval: 0.5, ringRadius: 32}
  - at: 30
    groups:
      - {enemy: slime, count: 3}
```

`at` 是波次开始的秒数。一个分组生成 `count` 个 `enemy`：波次开始时生成第一个，之后每隔 `interval` 秒再生成一个；`interval` 为 0 或省略时一次全部生成。`ringRadius` 让它们出现在视野外这么远的地方。`maxPerStep` 可选，表示一次 `Step` 最多输出多少个事件，为 0 或省略时不限。`spawn.Parse` 拒绝未知字段、第二个 YAML 文档、不是 1 的版本、小于 1 的 `maxLive`、为负数的 `maxPerStep`、没有敌人或数量小于 1 的分组，以及为负数、NaN 或无穷大的时间、间隔和半径，返回指明字段的 `*loaderr.Error`。`Document.Encode` 先校验，再按固定顺序写出字段，因此解析后重新编码的文件每次都得到相同的字节。

## 运行

`Director.Step(dt, view, target)` 把计划推进 `dt` 秒，返回到期的生成事件，较早的波次在前。每个事件由 `RingPosition` 定位：位于以 `target` 为圆心的圆上，半径是 `target` 到视野最远角的距离加上分组的 `ringRadius`，因此即使 `target` 不在视野中心，位置也在视野外。`Spawn.Wave` 是该波次在文件中的索引。

每个输出的事件都计入 `Director.Live`，一步之内不会让它超过 `maxLive`；被上限挡住的事件会在之后的步骤中输出。敌人死亡后用 `Director.SetLive(n)` 报告仍存活的敌人数。

不设 `maxPerStep` 时，被上限挡住的事件会在第一个有空位的步骤里全部输出，在同一帧落在同一个圆上。设置 `maxPerStep` 可以让补充的敌人分几步陆续出现；它按每次调用计数，所以允许的速率取决于游戏推进导演的频率。如果想丢弃被挡住的事件而不是推迟它们，例如地图另一片区域的导演不该在玩家回来时一次补齐，就调用 `Director.SkipDue()`：它把到目前为止已到期的事件都标记为已完成，不消耗随机数，也不改变 `Live`，之后才到期的事件照常输出。

`Step` 每次返回新的切片。在固定步长循环中可以用 `buf = director.AppendStep(buf[:0], dt, view, target)` 复用同一个缓冲区，缓冲区长到足够大以后，推进就不再分配内存。
