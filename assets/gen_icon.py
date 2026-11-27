# -*- coding: utf-8 -*-
r"""
gen_icon.py — 生成 BinWatcher 三态托盘图标（v2 高辨识度版）

用法: & "D:\Program Files\Python312\python.exe" assets/gen_icon.py
依赖: Pillow（仅生成期使用，产物 ico 已嵌入 exe，运行期零依赖）

设计原则（v2）：托盘实际渲染仅 16px，能感知的是整体色调而非细节。
  1. 三态主色调完全不同：正常=琥珀盖+深灰蓝身 / 预警=整体明黄 / 告警=整体亮红
  2. 右下角状态徽标圆点（badge）：预警黄点 / 告警红点带白描边——双保险
  3. 粗描边轮廓，小尺寸下轮廓清晰
"""
import os
from PIL import Image, ImageDraw

S = 256  # 基准画布

# 配色
OUTLINE = (30, 41, 59, 255)      # 深色描边
SLATE = (71, 85, 105, 255)       # 正常桶身
AMBER = (245, 158, 11, 255)      # 正常盖
YELLOW = (250, 204, 21, 255)     # 预警整体
YELLOW_DARK = (202, 138, 4, 255) # 预警竖纹
RED = (239, 68, 68, 255)         # 告警整体
RED_DARK = (185, 28, 28, 255)    # 告警描边
WHITE = (255, 255, 255, 255)
GREEN_BADGE = (34, 197, 94, 255)


def draw_bin(lid, body, stripes, stripe_color):
    """画垃圾桶骨架：提手+盖+身+竖纹，带粗描边"""
    img = Image.new("RGBA", (S, S), (0, 0, 0, 0))
    d = ImageDraw.Draw(img)
    # 提手（描边+填充）
    d.rounded_rectangle([100, 22, 156, 58], radius=14, fill=OUTLINE)
    d.rounded_rectangle([108, 30, 148, 52], radius=8, fill=lid)
    # 桶盖（大色块 + 描边）
    d.rounded_rectangle([42, 48, 214, 94], radius=22, fill=OUTLINE)
    d.rounded_rectangle([52, 58, 204, 84], radius=14, fill=lid)
    # 桶身（梯形 + 粗描边）
    body_poly = [(70, 110), (186, 110), (172, 228), (84, 228)]
    d.polygon(body_poly, outline=OUTLINE, width=14)
    d.polygon([(78, 118), (178, 118), (167, 220), (89, 220)], fill=body)
    # 竖纹
    if stripes:
        for x in (100, 122, 144):
            d.rounded_rectangle([x, 128, x + 12, 206], radius=6, fill=stripe_color)
    return img


def add_badge(img, color):
    """右下角状态徽标：白描边圆点，任何背景下都醒目"""
    d = ImageDraw.Draw(img)
    cx, cy, r = 208, 208, 36
    d.ellipse([cx - r - 8, cy - r - 8, cx + r + 8, cy + r + 8], fill=WHITE)
    d.ellipse([cx - r, cy - r, cx + r, cy + r], fill=color)
    return img


def make_normal():
    img = draw_bin(AMBER, SLATE, True, (148, 163, 184, 255))
    return add_badge(img, GREEN_BADGE)  # 绿点=运行正常


def make_caution():
    img = draw_bin(YELLOW, YELLOW, True, YELLOW_DARK)
    return add_badge(img, YELLOW)  # 黄点（黄桶+黄点双强调）


def make_alert():
    img = draw_bin(RED, RED, False, None)
    d = ImageDraw.Draw(img)
    # 白色大感叹号（粗、短，16px 可见）
    d.rounded_rectangle([116, 118, 140, 176], radius=12, fill=WHITE)
    d.ellipse([116, 190, 140, 214], fill=WHITE)
    return add_badge(img, RED_DARK)  # 深红点


ICONS = {
    "icon_normal": make_normal,
    "icon_caution": make_caution,
    "icon_alert": make_alert,
}

os.makedirs("assets", exist_ok=True)
for name, fn in ICONS.items():
    img = fn()
    img.save(f"assets/{name}.ico", sizes=[(256, 256), (48, 48), (32, 32), (16, 16)])
    img.resize((32, 32), Image.LANCZOS).save(f"assets/{name}_preview.png")
print("OK: 3 icons generated")
