# -*- coding: utf-8 -*-
"""
gen_icon.py — 生成 BinWatcher 三态托盘图标（M2）

用法: & "D:\Program Files\Python312\python.exe" assets/gen_icon.py
依赖: Pillow（仅生成期使用，产物 ico 已嵌入 exe，运行期零依赖）

三态:
  icon_normal.ico   正常：琥珀色桶盖 + 深灰桶身 + 三条浅色竖纹
  icon_caution.ico  预警(>=50% 阈值)：黄色桶盖 + 深灰桶身
  icon_alert.ico    告警(>=100% 阈值)：红色桶盖 + 红色桶身 + 白色感叹号
"""
import os
from PIL import Image, ImageDraw

SLATE = (55, 71, 90, 255)      # 桶身（正常/预警）
AMBER = (245, 158, 11, 255)    # 正常盖
YELLOW = (250, 204, 21, 255)   # 预警盖
RED_BODY = (200, 30, 40, 255)  # 告警身
RED_LID = (239, 68, 68, 255)   # 告警盖
LIGHT = (229, 231, 235, 255)   # 竖纹
WHITE = (255, 255, 255, 255)   # 感叹号

S = 256  # 基准画布


def draw_base(lid_color, body_color):
    """公共骨架：提手 + 桶盖 + 桶身，返回画布与画笔"""
    img = Image.new("RGBA", (S, S), (0, 0, 0, 0))
    d = ImageDraw.Draw(img)
    # 提手
    d.rounded_rectangle([104, 26, 152, 56], radius=12, fill=body_color)
    # 桶盖（略宽于身，圆角更饱满）
    d.rounded_rectangle([48, 50, 208, 90], radius=20, fill=lid_color)
    # 桶身：梯形（上宽下窄），用宽线 polygon + joint=curve 得到圆角效果
    body = [(74, 108), (182, 108), (170, 226), (86, 226)]
    d.polygon(body, fill=body_color)
    d.line(body + [body[0]], fill=body_color, width=16, joint="curve")
    return img, d


def make_normal():
    img, d = draw_base(AMBER, SLATE)
    # 三条竖纹
    for x in (98, 121, 144):
        d.rounded_rectangle([x, 124, x + 14, 208], radius=7, fill=LIGHT)
    return img


def make_caution():
    img, d = draw_base(YELLOW, SLATE)
    for x in (98, 121, 144):
        d.rounded_rectangle([x, 124, x + 14, 208], radius=7, fill=LIGHT)
    return img


def make_alert():
    img, d = draw_base(RED_LID, RED_BODY)
    # 白色感叹号替代竖纹
    d.rounded_rectangle([120, 122, 136, 172], radius=8, fill=WHITE)
    d.ellipse([120, 186, 136, 202], fill=WHITE)
    return img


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
    print(f"OK: assets/{name}.ico")
