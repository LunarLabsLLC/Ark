from .logos import lockup
from .vectors import ART, COLORS, GRADIENTS, gradient, pair, svg

FOLDS = (
    ("M0 408C262 398 245 145 495 127C638 117 725 102 812 -84V448H0Z", "mark", (334, 132, 401, 271)),
    ("M196 448C305 344 305 176 518 142C649 121 709 117 812 5V448Z", "tile", (435, 129, 556, 372)),
    ("M202 448C337 363 342 209 532 188C686 171 753 138 812 61C742 224 565 212 515 255C418 337 397 436 202 448Z", "reverse", (510, 169, 566, 284)),
    ("M176 448C427 403 366 226 583 212C669 206 748 156 812 61V448Z", "mark", (808, 109, 505, 360)),
    ("M334 448C495 438 491 301 644 277C743 261 786 200 812 155V448Z", "tile", (734, 205, 812, 399)),
)


def banner(w, h, dark, wide):
    skin = "reverse" if dark else "primary"
    width, height, signature, defs = lockup(skin, "tagline")
    ground = COLORS["dark"]["canvas"] if dark else COLORS["light"]["canvas"]
    body = f'<rect width="{w}" height="{h}" fill="{ground}"/>'
    layers = ""
    for i, (path, key, coords) in enumerate(FOLDS):
        defs += gradient(f"fold{i}", GRADIENTS[key], *coords)
        layers += f'<path d="{path}" fill="url(#fold{i})"/>'
    if wide:
        body += f'<g transform="translate(464 -52) scale(1.04)">{layers}</g>'
        x, scale = 96, 1.24
    else:
        body += f'<g transform="translate(572 327) rotate(180) scale(.83)">{layers}</g>'
        body += f'<g transform="translate({w - 640} {h - 340}) scale(.88)">{layers}</g>'
        scale = w / 760
        x = (w - width * scale) / 2
    y = (h - height * scale) / 2
    body += f'<g transform="translate({x} {y}) scale({scale})">{signature}</g>'
    return svg(w, h, body, defs, "Ark. " + ART["tagline"])


def export():
    for name, w, h, dark in (("readme-light", 1280, 320, False), ("readme-dark", 1280, 320, True),
                             ("social", 1280, 640, True), ("og", 1200, 630, False)):
        pair("banners/" + name, banner(w, h, dark, h == 320), w, h, True)
