# -*- coding: utf-8 -*-
"""
gen_icon.py — 生成 BinWatcher 托盘图标 assets/icon.ico

用法: & "D:\Program Files\Python312\python.exe" assets/gen_icon.py
依赖: Pillow（仅生成期使用，产物 ico 已嵌入 exe，运行期零依赖）

设计: 琥珀色桶盖 + 深灰桶身 + 三条浅色竖纹，透明背景，
      16px 下仍可辨识"垃圾桶"轮廓。
"""
from PIL import Image, ImageDraw

AMBER = (245, 158, 11, 255)   # 桶盖
SLATE = (55, 71, 90, 255)     # 桶身
LIGHT = (229, 231, 235, 255)  # 竖纹

S = 256  # 基准画布
img = Image.new("RGBA", (S, S), (0, 0, 0, 0))
d = ImageDraw.Draw(img)

# 桶盖提手
d.rounded_rectangle([104, 28, 152, 56], radius=10, fill=SLATE)
# 桶盖
d.rounded_rectangle([56, 48, 200, 84], radius=16, fill=AMBER)
# 桶身（上宽下略窄的圆角矩形，用普通矩形 + 大圆角近似）
d.rounded_rectangle([68, 100, 188, 224], radius=24, fill=SLATE)
# 三条竖纹
for x in (96, 120, 144):
    d.rounded_rectangle([x, 116, x + 16, 208], radius=8, fill=LIGHT)

img.save("assets/icon.ico", sizes=[(256, 256), (48, 48), (32, 32), (16, 16)])
img.resize((32, 32), Image.LANCZOS).save("assets/icon_preview.png")
print("OK: assets/icon.ico")
