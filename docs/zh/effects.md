 # effects

`examples/features/effects-chain` 提供最小的效果链功能示例。

### 读取屏幕的扭曲区域

`postfx.NewDistortion` 保存有界的视图空间 `DistortRegion`，用于冲击波、热浪、法线贴图折射和镜像带。`Set` 会复制并确定性限制区域数量，渲染器可读取而不会改变模拟状态。
