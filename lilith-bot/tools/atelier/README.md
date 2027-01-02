# 绵雪 · 像素摄影棚

从本目录运行 `python3 -m unittest && python3 bake.py`。需要 Python 3 和 Pillow。提交配置及 internal/arcade/snow 中的产物，再构建 Go。服务器无需 Python。不要手工修改材质图。

## 动作

在 poses.json 复制相近模板，键是群指令中的名字。使用中文短名，新增动作后同步 snowHelp。angles 依次为骨盆、肩、头的目标偏航角，单位为度。以正面为 0，向画面左侧转为正，另一侧用成片镜像。肩跟随骨盆，头跟随肩，按最短角差截断到 30° 和 55°。回眸的 [158,131,0] 解算成 [158,131,76]。视图在 42°、116° 切换。roll 是头部平面倾角。

arms 每项为肘 x、肘 y、腕 x、腕 y。腿部站姿用膝 x、踝 x、踝 y。原点在 144×200 画布的 (20,34)，抱膝与雨伞有整体偏移。模板决定远近手和道具的遮挡次序。新接触关系需要在 bake.py 绘制模板。骨架投影和领部网格辅助定位，头部、手脚和衣物是分视图的像素画。角度用于已绘制视图之间的选取，不支持自由相机。

## 部件

parts.json 定义 joint、三维锚点 anchor、像素偏移 origin 与按顺序绘制的 layers。图元格式为 [polygon 或 line, 填色, 描边或 null, 平铺坐标]。在姿势里使用 hair 选择长发层，用 ornaments 数组设置侧面或背面饰品。正脸沿用 sample.py。短发与波波头使用 0 图，其余使用 1 图。

材质 hjrwkegum 分别为发、外套、辅色、白布、肤、眼、金、帽、领结，后缀 0 到 5 由暗至亮。烘焙保留 RGB (1..54,0,0) 作为槽位，其余原色保留。运行时由 snowColors 读取玩家配色。preview.png 用样板色，实际颜色以 Go 输出为准。

## 绵雪衣橱 v0.11

执行 `python3 wardrobe.py` 生成运行时图集。每块 144×200，列号对应 snowChoices。前景、后发、服装、表情和饰品独立烘焙。拍照模板使用 photo 前缀，角色卡使用 card 前缀。修改样板后须重新生成并提交 PNG。仅执行 bake.py 不会更新正式衣橱。

`ATELIER_PREVIEW=/已有目录 go test ./internal/arcade -run TestSnowGallery` 从 lilith-bot 目录生成真实 Go 渲染预览。帮助图使用 internal/guide 的 Theme 设置字号、行距、缩进和颜色。medium.ttf 为 Google Fonts 的 Noto Sans SC wght=500 中文子集，随附 OFL.txt。

## v0.11.1 佩戴和遮挡

编辑 `mounts.json` 后运行 `python3 wardrobe.py`，提交该配置和生成的 snow/mount* 文件。无需在线运行三维软件。默认测试用 `ATELIER_PREVIEW=/已有目录 go test ./internal/arcade -run TestSnowMounts`。

- skull 使用头部局部坐标。center 是椭球中心，radii 分别为左右、上下、前后的半径，pivot 是随头转动的颈部枢轴。耳根的高度由曲面求得，前后由投影深度判断。动作偏航沿用 poses.json，倾斜角与绘制头部时一致。
- jewels 按饰品编号配置 [佩戴点, 优先级]。sockets 给出佩戴点三维坐标。镜片按眼线修正，背面隐藏。caps 按从帽檐到帽顶的顺序列出 [横向半径, 高度坐标, 横移]，每圈 24 段。tuckUnder 列出收起兽耳的帽子。grips 是各道具原画中的握点，烘焙时对齐手腕。
- priority 数值小的先绘制，同值按声明的合成顺序稳定排序。far 在身体和头部之前，near 在刘海之后。开孔帽下的近耳优先级由 ears.underCap 覆盖。饰色仅影响饰品层。
- 图集列依次为常规远近耳与帽下远近耳（4×6）、饰品（24）、前发（24）、脸型与表情（5+5）、仅角色卡有的手持物（6）、后发（24）。角色卡共 112 列，场景共 106 列。
