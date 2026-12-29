import json
import pathlib
import subprocess

ROOT = pathlib.Path(__file__).resolve().parent.parent.parent
ART = json.loads((ROOT / "tools/art.json").read_text())
COLORS = json.loads((ROOT / "design/colors.json").read_text())
GRADIENTS = COLORS["gradients"]
VARIANTS = {
    "primary": ("mark", COLORS["light"]["ink"]),
    "reverse": ("reverse", COLORS["dark"]["ink"]),
    "black": (None, "#000000"),
    "white": (None, "#FFFFFF"),
    "currentColor": (None, "currentColor"),
}


def number(value):
    return f"{round(value, 2):g}"


def gradient(ident, colours, x1=35, y1=2, x2=65, y2=96, offsets=GRADIENTS["offsets"]):
    stops = "".join(f'<stop offset="{o}" stop-color="{c}"/>' for o, c in zip(offsets, colours))
    return f'<linearGradient id="{ident}" gradientUnits="userSpaceOnUse" x1="{x1}" y1="{y1}" x2="{x2}" y2="{y2}">{stops}</linearGradient>'


def svg(width, height, body, defs="", title=ART["name"]):
    w, h = number(width), number(height)
    head = f'<svg xmlns="http://www.w3.org/2000/svg" width="{w}" height="{h}" viewBox="0 0 {w} {h}" role="img"><title>{title}</title>'
    return f"{head}{f'<defs>{defs}</defs>' if defs else ''}{body}</svg>\n"


def attribute(name, value):
    return f' {name}="{value}"' if value else ""


def pieces(source="mark", ids=False):
    return "".join(f'<path{attribute("id", name if ids else "")} d="{ART[source][name]}"/>' for name in ("crown", "gate"))


SIZES = {}


def save(name, data):
    path = ROOT / name
    path.parent.mkdir(parents=True, exist_ok=True)
    path.write_bytes(data if isinstance(data, bytes) else data.encode())


def raster(source, width, opaque=False):
    data = subprocess.check_output(["rsvg-convert", "-w", str(width)], input=source.encode())
    if opaque:
        data = subprocess.check_output(["magick", "-", "-alpha", "off", "-strip", "png24:-"], input=data)
    return data


def png(name, source, width, height=None, opaque=False):
    data = raster(source, width, opaque)
    SIZES[name] = (width, height or width, opaque)
    save(name, data)
    return data


def pair(name, source, width, height=None, opaque=False):
    save(name + ".svg", source)
    return png(name + ".png", source, width, height, opaque)


def check_sizes():
    result = subprocess.check_output(["magick", "identify", "-format", "%w %h %[channels] %[opaque]\n", *SIZES], cwd=ROOT, text=True)
    for path, row in zip(SIZES, result.splitlines(), strict=True):
        w, h, channels, *_, opaque = row.split()
        assert (int(w), int(h), opaque == "True") == SIZES[path], (path, row, SIZES[path])
        assert channels.endswith("a") != SIZES[path][2], (path, channels)
    for path in (ROOT / "icons/ios/AppIcon.appiconset").glob("*.png"):
        assert path.read_bytes()[25] == 2, path
    for size in (16, 32):
        pixels = subprocess.check_output(["magick", f"web/favicon-{size}.png", "-alpha", "extract", "-depth", "8", "gray:-"], cwd=ROOT)
        for x in range(size // 4, 3 * size // 4):
            col = pixels[x::size]
            upper = col.index(255, size // 4)
            gap = col.index(0, upper)
            assert col.index(255, gap) < 3 * size // 4, (size, x)
    print(f"Checked {len(SIZES)} PNGs, opaque RGB iOS icons and both favicon cuts.")
