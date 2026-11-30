# 生成导演

`spawn.Document` 与 `spawn.Director` 为射击和幸存者类游戏提供确定性的带版本波次计划。`Director.Step` 只输出 `Spawn` 而不创建实体，让存活数不超过 `maxLive`，并用 `RingPosition` 把事件放在摄像机矩形外。把 `Director.State` 与游戏存档或回放一起保存。

## 波次文件

```yaml
version: 1
maxLive: 40
waves:
  - at: 0
    groups:
      - {enemy: bat, count: 6, interval: 0.5, ringRadius: 32}
  - at: 30
    groups:
      - {enemy: slime, count: 3}
```

`at` 是波次开始的秒数。一个分组生成 `count` 个 `enemy`：波次开始时生成第一个，之后每隔 `interval` 秒再生成一个；`interval` 为 0 或省略时一次全部生成。`ringRadius` 让它们出现在视野外这么远的地方。`spawn.Parse` 拒绝未知字段、第二个 YAML 文档、不是 1 的版本、小于 1 的 `maxLive`、没有敌人或数量小于 1 的分组，以及为负数、NaN 或无穷大的时间、间隔和半径，返回指明字段的 `*loaderr.Error`。`Document.Encode` 先校验，再按固定顺序写出字段，因此解析后重新编码的文件每次都得到相同的字节。

## 运行

`Director.Step(dt, view, target)` 把计划推进 `dt` 秒，返回到期的生成事件，较早的波次在前。每个事件由 `RingPosition` 定位：位于以 `target` 为圆心的圆上，半径是 `target` 到视野最远角的距离加上分组的 `ringRadius`，因此即使 `target` 不在视野中心，位置也在视野外。`Spawn.Wave` 是该波次在文件中的索引。

每个输出的事件都计入 `Director.Live`，一步之内不会让它超过 `maxLive`；被上限挡住的事件会在之后的步骤中输出。敌人死亡后用 `Director.SetLive(n)` 报告仍存活的敌人数。

`Director.SetMaxLive(n)` 在游戏运行时替换文档里的 `maxLive`，让上限可以随难度、时间或玩家数量增减；`0` 或更小的值恢复文档里的值，`Director.MaxLive()` 返回步骤实际使用的上限。把它调到低于 `Live` 时，在足够多的敌人死亡之前不会输出任何事件。它和 `MaxPerStep` 一样是运行时配置，不属于 `Director.State`，恢复快照后由游戏重新设置。

`Director.SetMaxPerStep(n)` 限制一步最多输出几个事件，因此上限被占满一段时间后，补位会分散到多步，而不会在某一帧里把积压的事件全放在同一个圆上一次性放出；`0` 取消限制。这样被挡住的事件仍然算到期，之后的步骤有空间时继续输出。`Director.SkipDue()` 把当前时刻已到期的所有事件标记为已完成，包括被上限或每步限制挡住的那些，并返回丢弃的数量：当导演在游戏不想生成敌人的那段时间里仍在步进时调用它，就不会在之后一次性放出积压。

每帧都步进的游戏应调用 `Director.AppendStep(dst, dt, view, target)`：它是 `Step` 写入 `dst` 并返回扩展后的切片，复用同一个缓冲区即可让固定步进不产生分配；`Step` 用 `nil` 缓冲区调用它。`MaxPerStep` 与波次文件一样属于运行期配置，所以不在 `Director.State` 里。
