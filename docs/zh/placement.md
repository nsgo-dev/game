# 建造网格

`game/placement` 放置占据多个格子的物体，例如建筑、塔、围栏、洒水器和家具：足迹由格子遮罩、枢轴和允许的旋转组成，从带版本的 YAML 加载；在方格或六边形格上记录占用；按物体下方和周围格子的标签判断能否放置；变更可撤销；已放置的物体保存为确定性的 YAML 列表。

```go
import "github.com/nsgo-dev/game/pkg/placement"
```

## 足迹

足迹文档列出游戏在一种网格上放置的形状：

```yaml
version: 1
lattice: square
footprints:
  - name: farmhouse
    mask:
      - xx
      - x.
    rotations: [0, 1, 2, 3]
    requires: [soil]
    forbids: [water]
    adjacent: [road]
```

- `lattice` 为 `square` 或 `hex`。方格是正交和等距瓦片地图的列与行，也是 3D 网格地图的 X 与 Z 格；等距地图就是画成菱形的方格。六边形格使用轴向坐标，`x` 为 q，`y` 为 r。
- `mask` 由等长的行组成：`x` 表示占据该格，`.` 表示空格。不要用 `#`，它在 YAML 里开始一段注释。
- `pivot` 是遮罩中的一格（按列和行），物体放置时它落在目标格上，旋转也绕它进行；默认为左上角的格子，不要求被占据。
- `rotations` 是物体允许的顺时针旋转：方格上为 0 到 3 个四分之一圈，六边形格上为 0 到 5 个六分之一圈，按升序排列。省略时只允许 0。
- `requires` 是每个被占格子都必须有的标签，`forbids` 是任何被占格子都不能有的标签，`adjacent` 中的每个标签都必须出现在物体旁边的至少一个格子上：方格指共享一条边的四个格子，六边形格指周围的六个格子。

`placement.Parse` 读取文档，`placement.Encode` 写出文档；未知字段、缺失或不支持的版本以及上述每条规则的违反都会被拒绝，并返回指明字段的 `*loaderr.Error`。格式说明见[文件格式](formats.md#建造足迹)。

## 地形

网格通过 `Terrain` 查询哪些格子存在以及每格有哪些标签：

```go
type Terrain interface {
	Contains(c placement.Cell) bool
	HasTag(c placement.Cell, tag string) bool
}
```

游戏可以基于瓦片地图的瓦片标志或自定义数据、3D 网格地图或自身状态来实现它，例如给玩家修好的道路旁边的格子打上标签。`placement.Area` 是保存在内存中的地形，提供 `Add`、`AddRect`、`Untag` 和 `Delete`。

## 放置物体

`placement.NewGrid[ID](doc, terrain)` 返回一个空网格，其中物体的形状取自该文档。`ID` 可以是游戏选择的任意有序类型，例如字符串或实体编号。

```go
grid, err := placement.NewGrid[string](doc, &area)
if err != nil {
	return err
}
res := grid.CanPlace("farmhouse", placement.Cell{X: 3, Y: 2}, 1)
for _, c := range res.Cells {
	drawGhostCell(c, res.Blocked(c))
}
if res.OK() {
	err = grid.Place("house-1", "farmhouse", placement.Cell{X: 3, Y: 2}, 1)
}
```

- `CanPlace(footprint, cell, rotation)` 返回 `Result`：`Cells` 是物体将占据的格子，`Problems` 是被拒绝的全部原因。问题包括格子在地形之外（`Outside`）、已被其他物体占据（`Occupied`）、缺少必需标签（`MissingTag`）或带有禁止标签（`ForbiddenTag`），以及针对整个物体的缺少相邻标签（`NotAdjacent`）、足迹不允许的旋转（`RotationNotAllowed`）或未知足迹。`Blocked(c)` 报告是否有问题拒绝了格子 `c` 本身，预览可据此把它画成红色、其余画成绿色。
- 旋转可以是任意整数，按网格的旋转步数取模，因此旋转按钮可以一直加一。
- `CanMove(id, cell, rotation)` 检查移动；物体离开的格子不会阻挡它。
- `Place`、`Move` 和 `Remove` 修改网格。被拒绝的放置或移动返回带有 `Result` 的 `*RefusedError`；ID 已存在时返回 `ErrDuplicateID`，ID 不存在时返回 `ErrUnknownID`。
- `At(cell)`、`Get(id)`、`Cells(id)`、`Len()` 和按 ID 顺序遍历物体的 `All()` 用于读取网格。

## 撤销

`PlanPlace`、`PlanMove` 和 `PlanRemove` 检查一项变更并把它作为 `Change[ID]` 返回，但不应用它。`Change` 是 [undo](undo.md) 的一个操作，因此撤销历史可以应用、撤销和重做它：

```go
history := undo.New[*placement.Grid[string], placement.Change[string]](grid)
change, err := grid.PlanMove("house-1", placement.Cell{X: 4, Y: 2}, 0)
if err != nil {
	return err
}
history.Do(change)
history.Undo()
```

## 保存

`grid.Layout()` 以 `Layout` 返回已放置的物体，`placement.EncodeLayout` 按 ID 升序写出，因此同一个网格总是保存出相同的字节：

```yaml
version: 1
objects:
  - id: house-1
    footprint: farmhouse
    at: {x: 3, "y": 2}
    rotation: 1
```

`placement.ParseLayout[ID]` 读回布局，`grid.Load(layout)` 恢复它，并按足迹、地形和排在前面的物体检查每个物体；任何物体被拒绝时都不做任何修改，错误中会指明该物体。格式说明见[文件格式](formats.md#建造布局)。
