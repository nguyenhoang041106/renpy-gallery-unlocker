"""Draw the test game's pictures: python tools/make_images.py (needs Pillow)."""
import pathlib
from PIL import Image, ImageDraw

out = pathlib.Path(__file__).resolve().parent.parent / "testgame/game/images"
W, H = 640, 360


def scene(name, sky, sea, sun, extra=None):
    im = Image.new("RGB", (W, H), sky)
    d = ImageDraw.Draw(im)
    if sun:
        x, y, r, c = sun
        d.ellipse((x - r, y - r, x + r, y + r), fill=c)
    d.rectangle((0, 220, W, H), fill=sea)
    if extra:
        extra(d)
    im.save(out / name, optimize=True)


def boat(d):
    d.polygon([(250, 230), (400, 230), (375, 262), (275, 262)], fill="#8a4b2d")
    d.polygon([(322, 110), (322, 222), (395, 222)], fill="#f3efe4")


def lighthouse(d):
    d.polygon([(470, 225), (485, 90), (525, 90), (540, 225)], fill="#f3efe4")
    d.rectangle((480, 135, 530, 160), fill="#c24d3a")
    d.rectangle((488, 68, 522, 90), fill="#ffd75e")


def crab(d):
    d.ellipse((280, 270, 370, 325), fill="#d2553c")
    for x in (270, 355):
        d.ellipse((x, 250, x + 28, 278), fill="#d2553c")


scene("bg harbour.png", "#bcdcec", "#3f7f9f", None)
scene("cg sunrise.png", "#f6c79a", "#4b7793", (320, 215, 60, "#fff0b8"))
scene("cg boat.png", "#bcdcec", "#3f7f9f", (90, 70, 30, "#fff6c9"), boat)
scene("cg lighthouse day.png", "#a9d3ea", "#3a7694", None, lighthouse)
scene("cg lighthouse night.png", "#14213d", "#0b1a30", (100, 70, 24, "#e9ecf5"), lighthouse)
scene("cg crab.png", "#efe1b8", "#dcc48d", None, crab)
