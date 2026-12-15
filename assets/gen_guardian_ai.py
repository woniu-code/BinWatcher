# -*- coding: utf-8 -*-
"""gen_guardian_ai.py — M6 AI 天兵素材处理管线（v2：角色与气泡分离）
输入: assets/guardian_ai/raw_{alert,sleep,peek}.jpg (AI 生成, 白底贴纸风)
输出: assets/guardian/
  - char_*.png        纯角色帧（160 画布底对齐，Go 侧按图标格大小二次缩放）
  - bubble_*.png      气泡层（160 画布顶部区域，固定尺寸不缩放，保证文字清晰）
  - knock.wav         沿用不动
运行: python gen_guardian_ai.py（需 Pillow）
"""
import os
from PIL import Image, ImageDraw, ImageFilter, ImageFont

BASE = os.path.dirname(os.path.dirname(os.path.abspath(__file__)))
RAW = os.path.join(BASE, "assets", "guardian_ai")
OUT = os.path.join(BASE, "assets", "guardian")
os.makedirs(OUT, exist_ok=True)

CANVAS = 160
CHAR_H = 104          # 角色基准高度（Go 按 cellH*0.8 缩放）
KEY_THRESH = 34
MARKER = (255, 0, 255)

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

def remove_watermark(img):
    """peek 图右下角『AI生成』水印：墙面同色填充覆盖"""
    w, h = img.size
    sample = img.getpixel((int(w * 0.62), int(h * 0.93)))
    d = ImageDraw.Draw(img)
    d.rectangle([int(w * 0.72), int(h * 0.82), w, h], fill=sample)
    return img

def key_out_white(img):
    rgb = img.convert("RGB")
    seeds = [(0, 0), (rgb.width - 1, 0), (0, rgb.height - 1),
             (rgb.width - 1, rgb.height - 1),
             (rgb.width // 2, 0), (rgb.width // 2, rgb.height - 1),
             (0, rgb.height // 2), (rgb.width - 1, rgb.height // 2)]
    for s in seeds:
        ImageDraw.floodfill(rgb, s, MARKER, thresh=KEY_THRESH)
    rgba = rgb.convert("RGBA")
    px = rgba.load()
    for y in range(rgba.height):
        for x in range(rgba.width):
            if px[x, y][:3] == MARKER:
                px[x, y] = (0, 0, 0, 0)
    return rgba

def erode_alpha(img):
    r, g, b, a = img.split()
    a = a.filter(ImageFilter.MinFilter(3)).filter(ImageFilter.MinFilter(3))
    return Image.merge("RGBA", (r, g, b, a))

def fit_character(img, max_h=CHAR_H):
    bbox = img.getbbox()
    if bbox:
        img = img.crop(bbox)
    w, h = img.size
    scale = max_h / h
    return img.resize((max(1, int(w * scale)), max(1, int(h * scale))), Image.LANCZOS)

def compose_canvas(char, dx=0, dy=0):
    canvas = Image.new("RGBA", (CANVAS, CANVAS), (0, 0, 0, 0))
    x = (CANVAS - char.width) // 2 + dx
    y = CANVAS - char.height + dy
    canvas.alpha_composite(char, (x, y))
    return canvas

def draw_zz(img, big=False):
    d = ImageDraw.Draw(img)
    color = (140, 165, 220, 230)
    d.text((112, 40), "z", font=load_font(10 if not big else 14), fill=color)
    if big:
        d.text((122, 30), "Z", font=load_font(17), fill=color)

def bubble_layer(text, font, cx=80, tail_x=54, y0=3):
    """气泡独立层：160x160 透明画布，气泡画在上部（Go 原尺寸合成，不缩放）"""
    c = Image.new("RGBA", (CANVAS, CANVAS), (0, 0, 0, 0))
    d = ImageDraw.Draw(c)
    bbox = d.textbbox((0, 0), text, font=font)
    tw, th = bbox[2] - bbox[0], bbox[3] - bbox[1]
    pad_x, pad_y = 10, 7
    bw, bh = tw + pad_x * 2, th + pad_y * 2 + 4
    x0 = max(2, min(CANVAS - 2 - bw, cx - bw // 2))
    y1 = y0 + bh
    d.rounded_rectangle([x0, y0, x0 + bw, y1], 10, fill=(255, 255, 255, 245),
                        outline=(70, 60, 50, 255), width=2)
    tail_y = min(y1 + 8, 62)
    d.polygon([(tail_x - 6, y1 - 2), (tail_x + 6, y1 - 2), (tail_x, tail_y)],
              fill=(255, 255, 255, 245), outline=(70, 60, 50, 255))
    d.line([(tail_x - 4, y1 - 1), (tail_x + 4, y1 - 1)], fill=(255, 255, 255, 245), width=2)
    d.text((x0 + pad_x - bbox[0], (y0 + y1) / 2 - th / 2 - bbox[1]),
           text, font=font, fill=(60, 50, 40, 255))
    return c

def save(img, name):
    img.save(os.path.join(OUT, name))
    print("saved", name)

# ---------- 处理原图 ----------
# raw_alert2/raw_peek2：锁定 sleep 角色特征（黑短发/大耳/腮红/鳞甲黑袖）重生成，姿态一致性更好
# alert 原图构图（长枪横向伸出）导致 bbox 宽、人物本体偏小 → 高度单独调大补偿
alert_char = fit_character(erode_alpha(key_out_white(
    Image.open(os.path.join(RAW, "raw_alert2.jpg")).convert("RGB"))), max_h=112)
sleep_char = fit_character(erode_alpha(key_out_white(
    Image.open(os.path.join(RAW, "raw_sleep.jpg")).convert("RGB"))))
peek_char = fit_character(erode_alpha(key_out_white(
    remove_watermark(Image.open(os.path.join(RAW, "raw_peek2.jpg")).convert("RGB")))))

# 清理旧烘焙帧（协议已改为 char_/bubble_ 前缀）
for f in os.listdir(OUT):
    if f.endswith(".png") and not f.startswith(("char_", "bubble_")):
        os.remove(os.path.join(OUT, f))
        print("removed old", f)

# ---------- 角色帧（无气泡；缩放合成在 Go 侧） ----------
s0 = compose_canvas(sleep_char)
draw_zz(s0, big=False)
save(s0, "char_sleep0.png")
s1 = compose_canvas(sleep_char, dy=1)
draw_zz(s1, big=True)
save(s1, "char_sleep1.png")

save(compose_canvas(alert_char), "char_alert0.png")
save(compose_canvas(alert_char, dy=-1), "char_alert1.png")
save(compose_canvas(alert_char, dx=1, dy=0), "char_alert2.png")
save(compose_canvas(peek_char), "char_peek0.png")
save(compose_canvas(peek_char, dy=1), "char_peek1.png")

# ---------- 气泡层 ----------
font = load_font(13)
for lang, text in (("zh", "回收站满啦！点我清理"), ("en", "Bin is full! Click me")):
    save(bubble_layer(text, font), f"bubble_full_{lang}.png")
for lang, text in (("zh", "回收站半满啦"), ("en", "Bin is half full")):
    save(bubble_layer(text, font), f"bubble_caution_{lang}.png")
for lang, text in (("zh", "空的啦，我看着呢"), ("en", "All empty! I'm watching")):
    save(bubble_layer(text, font), f"bubble_empty_{lang}.png")

print("ALL DONE ->", OUT)
