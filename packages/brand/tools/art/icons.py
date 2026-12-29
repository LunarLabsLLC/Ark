import json
import struct
from functools import cache

from .vectors import ART, COLORS, GRADIENTS, ROOT, gradient, pair, pieces, png, raster, save, svg

ICNS = (("icp4", 16), ("icp5", 32), ("ic07", 128), ("ic08", 256), ("ic09", 512), ("ic10", 1024),
        ("ic11", 32), ("ic12", 64), ("ic13", 256), ("ic14", 512))
WINDOWS = (16, 20, 24, 32, 40, 48, 64, 128, 256)
FAVICONS = (16, 32, 48)
PORCELAIN = gradient("porcelain", GRADIENTS["porcelain"], 35, 7, 50, 93, (0, 0.5, 1))


def group(body, transform, fill):
    return f'<g transform="{transform}" fill="{fill}">{body}</g>'


def tile(mode="app", micro=False):
    stops = GRADIENTS["tile"]
    face = PORCELAIN
    shadow = GRADIENTS["shadow"]
    if mode == "dark":
        stops = [COLORS["dark"]["raised"], COLORS["dark"]["surface"], COLORS["dark"]["canvas"], COLORS["dark"]["sunken"]]
        face = gradient("porcelain", GRADIENTS["reverse"])
    if mode == "tinted":
        stops = ["#505050", "#393939", "#282828", "#1D1D1D"]
        face = gradient("porcelain", ["#FFFFFF", "#FFFFFF", "#C7C7C7"], 35, 7, 50, 93, (0, .5, 1))
        shadow = "#000000"
    defs = gradient("tile", stops, 358.4, 20.48, 665.6, 983.04)
    base = f'<path d="{ART["squircle"]}"' if mode in ("app", "mac") else '<rect width="1024" height="1024"'
    body = base + ' fill="url(#tile)"/>'
    if micro:
        body += group(pieces("micro"), "translate(192 192) scale(40)", "#FFFFFF")
    else:
        place = "translate(192 192) scale(6.4)" if mode == "maskable" else "translate(151 155) scale(7.3)"
        defs += face
        for ident, sigma, y in (("soft", 18, 20), ("lift", 7, 7)):
            defs += f'<filter id="{ident}" x="-25%" y="-25%" width="150%" height="150%"><feGaussianBlur stdDeviation="{sigma}"/></filter>'
            body += f'<g transform="translate(0 {y})" filter="url(#{ident})" opacity=".28">{group(pieces(), place, shadow)}</g>'
        body += group(pieces(), place, "url(#porcelain)")
    if mode == "mac":
        if not micro:
            defs += '<filter id="base" x="-25%" y="-25%" width="150%" height="150%"><feGaussianBlur stdDeviation="16"/></filter>'
            body = base + f' transform="translate(0 16)" filter="url(#base)" fill="{shadow}" opacity=".32"/>' + body
        body = f'<g transform="translate(100 100) scale(.8046875)">{body}</g>'
    return svg(1024, 1024, body, defs, "Ark app icon")


def ico(filename, frames):
    header = struct.pack("<HHH", 0, 1, len(frames))
    offset = 6 + len(frames) * 16
    for size, data in frames:
        header += struct.pack("<BBBBHHII", size % 256, size % 256, 0, 0, 1, 32, len(data), offset)
        offset += len(data)
    save(filename, header + b"".join(data for _, data in frames))


def web():
    accent, link = COLORS["light"]["accent"], COLORS["dark"]["link"]
    style = f'<style>@media (prefers-color-scheme:dark){{path{{fill:{link}}}}}</style>'
    frames = []
    for size, key in zip(FAVICONS, ("micro", "compact", "mark"), strict=True):
        box = ART[key]["box"]
        paths = f'<g fill="{accent}">{pieces(key)}</g>'
        if size == 16:
            save("web/favicon.svg", svg(box, box, style + paths))
        frames.append((size, png(f"web/favicon-{size}.png", svg(box, box, paths), size)))
    ico("web/favicon.ico", frames)
    png("web/apple-touch-icon.png", tile("light"), 180, opaque=True)
    icons = []
    for purpose in ("any", "maskable"):
        masked = purpose == "maskable"
        source = tile("maskable") if masked else tile()
        if masked:
            save("web/icon-maskable.svg", source)
        for size in (192, 512):
            name = f"icon-{'maskable-' if masked else ''}{size}.png"
            png(f"web/{name}", source, size, opaque=masked)
            icons.append({"src": name, "sizes": f"{size}x{size}", "type": "image/png", "purpose": purpose})
    save("web/manifest-icons.json", json.dumps({"icons": icons}, indent=2) + "\n")


def apple():
    images = []
    for mode in ("light", "dark", "tinted"):
        source = tile(mode)
        save(f"icons/ios/{mode}.svg", source)
        png(f"icons/ios/AppIcon.appiconset/{mode}.png", source, 1024, opaque=True)
        image = {"filename": f"{mode}.png", "idiom": "universal", "platform": "ios", "size": "1024x1024"}
        if mode != "light":
            image["appearances"] = [{"appearance": "luminosity", "value": mode}]
        images.append(image)
    catalog = {"images": images, "info": {"author": "xcode", "version": 1}}
    save("icons/ios/AppIcon.appiconset/Contents.json", json.dumps(catalog, indent=2) + "\n")
    entries = []
    for code, size in ICNS:
        data = frame("mac", size)
        entries.append(code.encode() + struct.pack(">I", len(data) + 8) + data)
    body = b"".join(entries)
    save("icons/macos/Ark.icns", b"icns" + struct.pack(">I", len(body) + 8) + body)
    pair("icons/macos/ark", tile("mac"), 1024)


def android():
    place = "translate(29 29) scale(.5)"
    layers = {
        "background": svg(108, 108, '<rect width="108" height="108" fill="url(#tile)"/>', gradient("tile", GRADIENTS["tile"], 43, 18, 65, 90)),
        "foreground": svg(108, 108, group(pieces(), place, "url(#porcelain)"), PORCELAIN),
        "monochrome": svg(108, 108, group(pieces(), place, "#000000")),
    }
    for name, source in layers.items():
        save(f"icons/android/{name}.svg", source)
    parts = "".join(f'  <{k} android:drawable="@mipmap/ic_launcher_{k}"/>\n' for k in layers)
    save("icons/android/res/mipmap-anydpi-v26/ic_launcher.xml",
         '<adaptive-icon xmlns:android="http://schemas.android.com/apk/res/android">\n' + parts + '</adaptive-icon>\n')
    for label, size in zip(("mdpi", "hdpi", "xhdpi", "xxhdpi", "xxxhdpi"), (108, 162, 216, 324, 432)):
        path = f"icons/android/res/mipmap-{label}/ic_launcher"
        for name, source in layers.items():
            png(f"{path}_{name}.png", source, size, opaque=name == "background")
        png(path + ".png", tile(), size * 4 // 9)


@cache
def frame(mode, size):
    return raster(tile(mode, size <= 32), size)


def export():
    pair("icons/app/ark", tile(), 1024)
    pair("icons/app/ark-square", tile("light"), 1024, opaque=True)
    for size in (512, 256, 128, 64):
        png(f"icons/app/ark-{size}.png", tile(), size)
    ico("icons/windows/Ark.ico", [(s, frame("app", s)) for s in WINDOWS])
    for size in (16, 22, 24, 32, 48, 64, 128, 256, 512):
        png(f"icons/linux/hicolor/{size}x{size}/apps/ark.png", tile(micro=size <= 32), size)
    save("icons/linux/hicolor/scalable/apps/ark.svg", tile())
    pair("icons/toolbar/ark", svg(20, 20, group(pieces("micro"), "translate(2 2)", "currentColor")), 20)
    for name, color in (("light", COLORS["light"]["ink"]), ("dark", "#FFFFFF")):
        pair(f"icons/tray/{name}", svg(16, 16, f'<g fill="{color}">{pieces("micro")}</g>'), 16)
    web()
    apple()
    android()


def check_containers():
    for file, expected in (("web/favicon.ico", FAVICONS), ("icons/windows/Ark.ico", WINDOWS)):
        data = (ROOT / file).read_bytes()
        assert struct.unpack_from("<HHH", data) == (0, 1, len(expected))
        for index, size in enumerate(expected):
            w, h, *_, length, start = struct.unpack_from("<BBBBHHII", data, 6 + 16 * index)
            assert start + length <= len(data) and (w or 256, h or 256) == (size, size)
            assert struct.unpack_from(">II", data, start + 16) == (size, size)
    data = (ROOT / "icons/macos/Ark.icns").read_bytes()
    assert struct.unpack_from(">4sI", data) == (b"icns", len(data))
    start = 8
    for code, size in ICNS:
        kind, length = struct.unpack_from(">4sI", data, start)
        assert kind.decode() == code and struct.unpack_from(">II", data, start + 24) == (size, size)
        start += length
    assert start == len(data)
    print("Checked the favicon, Windows ICO and macOS ICNS frames.")
