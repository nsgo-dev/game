# cues

`github.com/nsgo-dev/game/pkg/cues` 将玩法表现映射保存在有版本的 YAML 文件中，玩法代码只写提示标签，从不引用资源。包本身负责确定性的解析和提示生命周期记录，游戏通过 `cues.Hooks` 将映射连接到粒子、音频、镜头和精灵系统。

```yaml
version: 1
cues:
  - tag: cue.hit.fire
    once: true
    particles:
      file: fx/hit.yaml
      attach: chest
      offset:
        x: 0.5
        "y": -1
    sound:
      file: sfx/hit.yaml
    shake:
      amplitude: 0.5
      duration: 100ms
    flash:
      color: '#ff8800'
      duration: 50ms
  - tag: cue.status.burning
    whileActive: true
    particles:
      file: fx/burning.yaml
    sound:
      file: sfx/burning.yaml
      loop: true
    animation: burning
```

每个提示都有唯一的点分隔 `tag`，设置 `once`、`whileActive` 之一或两者，并至少声明一个处理器：`particles`（特效文件，可选挂点与偏移）、`sound`（文件，可循环）、`shake`（非负振幅与时长）、`flash`（目标精灵上的颜色与时长）或 `animation`（动画状态）。`cues.Parse` 会以指明字段的 `*loaderr.Error` 拒绝未知字段、重复键、尾随文档和无效的处理器，`cues.Encode` 写回时内容不变。该格式列在[文件格式](formats.md)中。

## 播放提示

`NewPlayer` 校验集合并建立客户端分发器。`Dispatch` 接收一个 `Event`：

- `EventExecuted` 触发 `once` 提示。单次提示由标签、目标、实例和模拟步共同确定，因此回滚后重新模拟时再次分发同一事件不会重复播放。`Forget` 丢弃回滚已无法回到的步的记录。
- `EventAdded` 在目标上启动 `whileActive` 提示，提示已在该目标上激活时忽略。`EventRemoved` 停止它，并调用一次 `Hooks.Stop`。

回滚后照常分发重新模拟产生的事件，再用修正后当前状态中的持续提示调用 `Reconcile`。该状态中缺失的提示按标签、再按目标的顺序停止，新出现的提示按输入顺序启动；回滚前后都处于激活的提示会继续播放，不会重新开始。`Reset` 停止所有活动提示并清除单次提示记录。

`Hooks` 回调会收到解析后的处理器和原始事件。资源加载、对象池和目标挂接由游戏层负责。该包不导入声音、渲染或场景代码，服务端可以解析提示文件而无需建立播放器。
