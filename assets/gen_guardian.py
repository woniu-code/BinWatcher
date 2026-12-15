# -*- coding: utf-8 -*-
"""gen_guardian.py — M6 看门人小蜗牛帧图 + 敲门声生成
像素风小蜗牛，160x160 画布（80x80 逻辑像素 x2 nearest 放大）。
产物: assets/guardian/*.png + assets/guardian/knock.wav
运行: python gen_guardian.py（需 Pillow，与 gen_icon.py 同管线）
"""
import math
import os
import struct
import wave

from PIL import Image, ImageDraw, ImageFont

OUT = os.path.join(os.path.dirname(__file__), "guardian")
os.makedirs(OUT, exist_ok=True)

L = 80          # 逻辑画布
S = 2           # 放大倍数
CANVAS = L * S  # 160

# 调色板
SHELL   = (198, 140, 78, 255)    # 蜗壳棕
SHELL_D = (128, 82, 38, 255)     # 蜗壳深描边
SPIRAL  = (158, 106, 52, 255)    # 壳纹
BODY    = (242, 217, 160, 255)   # 身体奶油色
BODY_D  = (200, 170, 110, 255)   # 身体描边
EYE     = (40, 34, 30, 255)      # 眼睛
WHITE   = (255, 255, 255, 255)
ZZZ     = (150, 170, 220, 255)   # 睡眠气泡字
SIGN    = (166, 110, 55, 255)    # 木牌
SIGN_D  = (110, 68, 28, 255)
TRANS   = (0, 0, 0, 0)

FONT_CANDIDATES = [
    "C:/Windows/Fonts/msyh.ttc",
    "C:/Windows/Fonts/msyhbd.ttc",
    "C:/Windows/Fonts/simhei.ttf",
]

def load_font(size):
    for p in FONT_CANDIDATES:
        if os.path.exists(p):
            return ImageFont.truetype(p, size)
    return ImageFont.load_default()

def px(d, x, y, w, h, color):
    d.rectangle([x, y, x + w - 1, y + h - 1], fill=color)

def draw_snail(img, head_dy=0, eyes="closed", pose="sleep", tilt=0):
    """在 80x80 逻辑画布上画蜗牛。pose: sleep|peek|alert"""
    d = ImageDraw.Draw(img)
    if pose == "sleep":
        # 蜗壳
        d.ellipse([34, 44, 62, 72], fill=SHELL, outline=SHELL_D, width=2)
        d.arc([40, 50, 56, 66], 90, 360, fill=SPIRAL, width=2)
        # 身体（壳下方趴着）
        d.rounded_rectangle([18, 60, 56, 69], 4, fill=BODY, outline=BODY_D, width=1)
        # 头部贴地，闭眼
        d.ellipse([14, 56, 26, 68], fill=BODY, outline=BODY_D, width=1)
        d.line([17, 62, 21, 62], fill=EYE, width=1)
        d.line([23, 62, 25, 62], fill=EYE, width=1)
        # 触角收起
    elif pose == "peek":
        # 蜗壳 + 头从壳顶探出
        d.ellipse([34, 48, 62, 76], fill=SHELL, outline=SHELL_D, width=2)
        d.arc([40, 54, 56, 70], 90, 360, fill=SPIRAL, width=2)
        hx = 26 + head_dy
        d.rounded_rectangle([hx - 5, 40, hx + 5, 56], 4, fill=BODY, outline=BODY_D, width=1)
        # 触角 + 眼睛（睁开）
        d.line([hx - 3, 40, hx - 4, 32], fill=BODY_D, width=2)
        d.line([hx + 3, 40, hx + 4, 32], fill=BODY_D, width=2)
        d.ellipse([hx - 6, 29, hx - 2, 33], fill=BODY, outline=BODY_D, width=1)
        d.ellipse([hx + 2, 29, hx + 6, 33], fill=BODY, outline=BODY_D, width=1)
        look = 0 if head_dy == 0 else 1
        d.ellipse([hx - 5 + look, 30, hx - 3 + look, 32], fill=EYE)
        d.ellipse([hx + 3 + look, 30, hx + 5 + look, 32], fill=EYE)
    elif pose == "alert":
        # 站起：身体竖直 + 头顶触角 + 木牌
        bx = 24 + tilt
        d.rounded_rectangle([bx - 4, 46, bx + 4, 68], 4, fill=BODY, outline=BODY_D, width=1)
        d.ellipse([bx - 6, 38, bx + 6, 50], fill=BODY, outline=BODY_D, width=1)
        d.line([bx - 3, 38, bx - 5, 30], fill=BODY_D, width=2)
        d.line([bx + 3, 38, bx + 5, 30], fill=BODY_D, width=2)
        d.ellipse([bx - 7, 27, bx - 3, 31], fill=BODY, outline=BODY_D, width=1)
        d.ellipse([bx + 3, 27, bx + 7, 31], fill=BODY, outline=BODY_D, width=1)
        for ex in (bx - 5, bx + 5):
            d.ellipse([ex - 1, 28, ex + 1, 30], fill=EYE)
        d.ellipse([bx - 2, 43, bx + 2, 46], fill=EYE)  # 张嘴喊
        # 蜗壳背在身后
        d.ellipse([bx + 2, 50, bx + 24, 70], fill=SHELL, outline=SHELL_D, width=2)
        d.arc([bx + 8, 55, bx + 18, 66], 90, 360, fill=SPIRAL, width=2)
        # 木牌
        d.rectangle([bx + 14, 24, bx + 34, 40], fill=SIGN, outline=SIGN_D, width=2)
        d.rectangle([bx + 22, 40, bx + 25, 46], fill=SIGN_D)
        d.line([bx + 24, 28, bx + 24, 34], fill=WHITE, width=2)
        d.rectangle([bx + 23, 36, bx + 25, 38], fill=WHITE)

def draw_zz(img, big=False):
    d = ImageDraw.Draw(img)
    x0, y0 = (56, 34) if not big else (58, 30)
    s = 3 if not big else 4
    px(d, x0, y0, s, 1, ZZZ); px(d, x0, y0 + 1, 1, 1, ZZZ)
    for i in range(s):
        px(d, x0 + i, y0 + 2 + i * 0, 1, 1, ZZZ)
    # 简化 Z：三横一斜
    d.rectangle([x0, y0, x0 + s, y0], fill=ZZZ)
    d.rectangle([x0, y0 + s, x0 + s, y0 + s], fill=ZZZ)
    d.line([x0 + s, y0 + 1, x0, y0 + s - 1], fill=ZZZ, width=1)
    if big:
        x1, y1 = x0 + 7, y0 - 7
        d.rectangle([x1, y1, x1 + 2, y1], fill=ZZZ)
        d.rectangle([x1, y1 + 2, x1 + 2, y1 + 2], fill=ZZZ)
        d.line([x1 + 2, y1 + 1, x1, y1 + 1], fill=ZZZ, width=1)

def canvas():
    return Image.new("RGBA", (L, L), TRANS)

def to_physical(img):
    return img.resize((CANVAS, CANVAS), Image.NEAREST)

def bubble(d, text, font, cx=80, tail_x=54, y0=4):
    """物理分辨率气泡：宽度按文字自适应，水平中心 cx，尾巴指向 tail_x。
    调用前画布已放大到 160。"""
    bbox = d.textbbox((0, 0), text, font=font)
    tw, th = bbox[2] - bbox[0], bbox[3] - bbox[1]
    pad_x, pad_y = 10, 8
    bw, bh = tw + pad_x * 2, th + pad_y * 2 + 4
    x0 = max(2, min(CANVAS - 2 - bw, cx - bw // 2))
    y1 = y0 + bh
    d.rounded_rectangle([x0, y0, x0 + bw, y1], 10, fill=WHITE,
                        outline=(70, 60, 50, 255), width=2)
    tail_y = min(y1 + 8, 62)
    d.polygon([(tail_x - 6, y1 - 2), (tail_x + 6, y1 - 2), (tail_x, tail_y)],
              fill=WHITE, outline=(70, 60, 50, 255))
    d.line([(tail_x - 4, y1 - 1), (tail_x + 4, y1 - 1)], fill=WHITE, width=2)
    d.text((x0 + pad_x - bbox[0], (y0 + y1) / 2 - th / 2 - bbox[1]),
           text, font=font, fill=(60, 50, 40, 255))
    return y1

def save(img, name):
    img.save(os.path.join(OUT, name))
    print("saved", name)

# ---------- 帧：睡觉（无气泡） ----------
f = canvas(); draw_snail(f, pose="sleep", eyes="closed"); draw_zz(f, big=False)
save(to_physical(f), "sleep0.png")
f = canvas(); draw_snail(f, pose="sleep", eyes="closed", head_dy=1); draw_zz(f, big=True)
save(to_physical(f), "sleep1.png")

# ---------- 帧：告警（无气泡 rise + 双语举牌） ----------
f = canvas(); draw_snail(f, pose="alert", tilt=0)
save(to_physical(f), "alert0.png")
for lang, text in (("zh", "回收站满啦！点我清理"), ("en", "Bin is full! Click me")):
    font = load_font(13)
    for fi, tilt in ((1, 0), (2, 1)):
        f = canvas(); draw_snail(f, pose="alert", tilt=tilt)
        big = to_physical(f)
        bubble(ImageDraw.Draw(big), text, font, cx=80, tail_x=54)
        save(big, f"alert{fi}_{lang}.png")

# ---------- 帧：预警探头（双语气泡） ----------
for lang, text in (("zh", "回收站半满啦"), ("en", "Bin is half full")):
    font = load_font(13)
    for fi, dy in ((0, 0), (1, 1)):
        f = canvas(); draw_snail(f, pose="peek", head_dy=dy)
        big = to_physical(f)
        bubble(ImageDraw.Draw(big), text, font, cx=80, tail_x=54)
        save(big, f"peek{fi}_{lang}.png")

# ---------- knock.wav：咚、咚 ----------
SR = 44100
def knock(t0, buf):
    dur = 0.09
    n = int(SR * dur)
    start = int(t0 * SR)
    for i in range(n):
        t = i / SR
        env = math.exp(-t * 28)
        v = 0.55 * env * math.sin(2 * math.pi * 92 * t * (1 - t * 1.4))
        if i < int(0.006 * SR):
            v += (1 - i / (0.006 * SR)) * 0.35 * (2 * ((i * 7919) % 255) / 255 - 1)
        idx = start + i
        if idx < len(buf):
            buf[idx] = max(-1, min(1, buf[idx] + v))

total = int(SR * 0.55)
buf = [0.0] * total
knock(0.00, buf)
knock(0.24, buf)
with wave.open(os.path.join(OUT, "knock.wav"), "wb") as w:
    w.setnchannels(1)
    w.setsampwidth(2)
    w.setframerate(SR)
    frames = b"".join(struct.pack("<h", int(s * 32767)) for s in buf)
    w.writeframes(frames)
print("saved knock.wav")

print("ALL DONE ->", OUT)
