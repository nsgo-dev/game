# 表达式

`github.com/nsgo-dev/game/pkg/expr` 解析并求值一套小而确定性的表达式语言，带命名输入和游戏函数。它是数据驱动公式与条件、控制台命令和作弊码共用的唯一求值器，因此平衡规则或解锁条件可以写在 YAML 里而不是 Go 代码里——这在 iOS 和 Web 上尤其重要，因为内容无法在运行期加载 Go。

```go
e, err := expr.Parse(`hp < 20 && has_item("potion") ? max_hp * 0.25 : hp + 1`, []string{"hp", "max_hp"}, map[string]expr.Func{
	"has_item": {
		Params: []expr.Kind{expr.KindString},
		Result: expr.KindBool,
		Call: func(args []expr.Value) (expr.Value, error) {
			name, _ := args[0].AsString()
			return expr.Bool(inventory.Has(name)), nil
		},
	},
})
if err != nil { /* 带列号的 *expr.ParseError */ }

v, err := e.Eval(&expr.Env{
	Vars: func(name string) (expr.Value, bool) {
		switch name {
		case "hp":     return expr.Number(player.HP), true
		case "max_hp": return expr.Number(player.MaxHP), true
		}
		return expr.Value{}, false
	},
	Funcs: funcs,
})
```

`Parse` 在解析阶段就做整棵树的类型检查，类型错误带列号，而不是等到运行时才失败。`Expr` 不可变，可以并发地对不同 `Env` 求值。`Expr.Number`、`Bool` 和 `String` 求值并要求结果是对应类型。

## 值与输入

有三种类型：`Number`（`float64`）、`Bool` 和 `String`。传给 `Parse` 的名字是变量，且都是数字；游戏通过 `Env.Vars` 读取，找不到名字时返回 `false`，求值就以 `ErrUnknownVariable` 失败。函数来自 `Env.Funcs` 或传给 `Parse` 的映射，参数与返回类型都声明好，因此 `Call` 可以直接依赖它们。

内置函数是 `floor(x)`、`round(x)`（远离零取整）、`abs(x)`、`min(a, b)`、`max(a, b)` 和 `clamp(x, low, high)`，`funcs` 不能替换它们。`clamp` 的下界高于上界时求值失败。

## 运算符

从低到高：

| 运算符 | 含义 |
| --- | --- |
| `c ? a : b` | `c` 为真取 `a`，否则取 `b`；两个分支类型相同，且不求值另一个分支 |
| `\|\|` | 布尔或，短路 |
| `&&` | 布尔与，短路 |
| `==`、`!=` | 同类型值的相等比较 |
| `<`、`<=`、`>`、`>=` | 数字比较 |
| `+`、`-` | 数字加减；字符串拼接刻意不是运算符 |
| `*`、`/`、`%` | 数字乘、除与 `math.Mod` 取余 |
| `-`、`!` | 数字取负与布尔取非 |
| `( )`、字面量、名字、调用 | 分组与基本值 |

数字是十进制，可带小数部分（`1`、`1.5`、`.5`）；字符串用单引号或双引号，支持 `\n`、`\t`、`\\` 和 `\"`；`true` 与 `false` 是布尔。除以零或对零取余以 `ErrDivisionByZero` 失败，而不是得到无穷。

## 限制与确定性

`Parse` 对超过 `MaxNodes`（4096）个节点或嵌套深于 `MaxDepth`（128）的表达式返回 `ErrCostLimit`，因此 mod 的公式无法让游戏解析或求值无界树；语言没有循环、赋值或 I/O，节点数也就限定了求值。每个运算都是固定顺序的单次 IEEE-754 `float64` 运算，不做融合乘加或重结合，所以同一表达式与输入在任何架构上结果一致；舍入边界由 `math.Mod`、`math.Floor` 和 `math.Round` 定义。`&&`、`||` 和 `?:` 只求值需要的分支。

解析错误是带 `Pos` 列号和消息的 `*ParseError`；求值错误会包裹 `ErrUnknownVariable`、`ErrUnknownFunction`、`ErrDivisionByZero` 或被调函数返回的错误，并带上失败节点的列号。
