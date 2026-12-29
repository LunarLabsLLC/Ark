import base64
import os
import pathlib
import re
import subprocess
import sys
import tempfile
import xml.etree.ElementTree as ET

sys.path.insert(0, str(pathlib.Path(__file__).resolve().parent))

from art.vectors import ART, COLORS, ROOT, gradient, svg

STYLESHEET = (ROOT.parent / "tokens/tokens.css").read_text()
CROWN, GATE = ART["mark"]["crown"], ART["mark"]["gate"]
MICRO = ART["micro"]["crown"], ART["micro"]["gate"]
GLYPHS = {path.stem: path.read_text().strip() for path in (ROOT / "icons/proof").glob("*.svg")}
ICONS = {path.stem: re.findall(r'<path d="([-0-9a-zA-Z,. ]+)"( opacity="0\.2")?/>', path.read_text()) for path in (ROOT / "tools/phosphor").glob("*.svg")}
RING = "M7 1.5A5.5 5.5 0 1 1 1.5 7"
NAVIGATION = (("Overview", "house"), ("Protected resources", "devices"), ("Backups", "archive"), ("Policies", "clipboard-text"), ("Recovery", "clock-counter-clockwise"), ("Disaster recovery", "path"), ("Repositories", "hard-drives"), ("Activity", "pulse"))
KINDS = {"vm": ("indigo", "cube-duotone"), "guest": ("indigo", "package-duotone"), "database": ("orchid", "database-duotone"), "namespace": ("violet", "bounding-box-duotone"), "container": ("sky", "package-duotone"), "host": ("neutral", "computer-tower-duotone")}
CAUTION_WORDS = ("Partial", "overdue")


def theme(selector):
    block = STYLESHEET.split(selector + " {", 1)[1].split("}", 1)[0]
    return dict(re.findall(r"--ark-([a-z0-9-]+): ([^;]+);", block))


THEMES = {"light": theme('[data-theme="light"]'), "dark": theme('[data-theme="dark"]')}


def text(x, y, value, size=13, weight=400, fill="#05252B", family="Inter", anchor="start", spacing=0):
    return f'<text x="{x}" y="{y}" font-family="{family}" font-size="{size}" font-weight="{weight}" fill="{fill}" text-anchor="{anchor}" letter-spacing="{spacing}">{value}</text>'


def rect(x, y, w, h, fill, radius=0, stroke=None):
    edge = f' stroke="{stroke}"' if stroke else ""
    return f'<rect x="{x}" y="{y}" width="{w}" height="{h}" rx="{radius}" fill="{fill}"{edge}/>'


def shapes(paths, x, y, scale, fill):
    return f'<g transform="translate({x} {y}) scale({scale})" fill="{fill}" fill-rule="evenodd">' + "".join(f'<path d="{d}"/>' for d in paths) + "</g>"


def image(path, x, y, width, height):
    if path.startswith("logo/"):
        source = (ROOT / path).read_text()
        inner = source[source.index("viewBox="):]
        inner = inner.replace("ark-", f"ark-{x}-{y}-")
        return f'<svg x="{x}" y="{y}" width="{width}" height="{height}" {inner}'
    return f'<image href="{path}" x="{x}" y="{y}" width="{width}" height="{height}"/>'


def luminance(colour):
    channels = (int(colour[i:i + 2], 16) / 255 for i in (1, 3, 5))
    r, g, b = (c / 12.92 if c <= 0.04045 else ((c + 0.055) / 1.055) ** 2.4 for c in channels)
    return 0.2126 * r + 0.7152 * g + 0.0722 * b


def tone_colour(theme, tone):
    return theme["text-secondary"] if tone == "neutral" else theme[f"{tone}-text"]


def toned(label, theme):
    for word in CAUTION_WORDS:
        label = label.replace(word, f'<tspan fill="{theme["caution-text"]}">{word}</tspan>')
    return label


def glyph(kind, x, y, size, colour):
    return GLYPHS[kind].replace("<svg ", f'<svg x="{x}" y="{y}" width="{size}" height="{size}" color="{colour}" ', 1)


def icon(name, x, y, size, colour):
    paths = "".join(f'<path d="{d}"{faded}/>' for d, faded in ICONS[name])
    return f'<svg x="{x}" y="{y}" width="{size}" height="{size}" viewBox="0 0 256 256" fill="{colour}">{paths}</svg>'


def stroked(d, x, y, colour, width=1.5):
    return f'<path transform="translate({x} {y})" d="{d}" fill="none" stroke="{colour}" stroke-width="{width}" stroke-linecap="round" stroke-linejoin="round"/>'


def tile(x, y, size, kind, theme):
    tone, drawing = KINDS[kind]
    half, inset = size / 2, size * 0.2
    arch = f'<path d="M{x} {y + size}V{y + half}A{half} {half} 0 0 1 {x + size} {y + half}V{y + size}Z" fill="{theme[f"tile-{tone}-bg"]}"/>'
    return arch + icon(drawing, x + inset, y + inset + 1, size - 2 * inset, theme[f"tile-{tone}-fg"])


def button(x, y, width, label, theme, kind="secondary"):
    fill, edge, ink = {"primary": (theme["accent-solid"], None, theme["accent-on-solid"]), "secondary": ("none", theme["border-control"], theme["text-primary"])}[kind]
    return rect(x, y, width, 32, fill, 8, edge) + text(x + width / 2, y + 21, label, 13, 600, ink, anchor="middle")


def specimen(x, y, name):
    theme = THEMES[name]
    width, height, side, panel_width = 1304, 476, 248, 328
    main = width - side - panel_width
    out = [rect(x, y, width, height, theme["bg-canvas"], 12, theme["border-default"]), f'<clipPath id="clip-{name}"><rect x="{x}" y="{y}" width="{width}" height="{height}" rx="12"/></clipPath>', f'<g clip-path="url(#clip-{name})">', rect(x, y, side, height, theme["bg-sunken"])]
    out.append(image(f'logo/small/{"primary" if name == "light" else "reverse"}.svg', x + 20, y + 16, 73.5, 24))
    for index, (item, drawing) in enumerate(NAVIGATION):
        top = y + 64 + index * 32
        chosen = item == "Backups"
        ink = theme["text-primary"] if chosen else theme["text-secondary"]
        if chosen:
            out.append(rect(x + 8, top - 6, side - 16, 28, theme["bg-active"], 8))
        out.append(icon(f"{drawing}-fill" if chosen else drawing, x + 20, top, 16, ink))
        out.append(text(x + 46, top + 12, item, 13, 600 if chosen else 500, ink))
        if item == "Activity":
            out.append(text(x + side - 20, top + 12, "2", 11, 600, theme["caution-text"], anchor="end"))
    start = x + side
    left, edge = start + 24, start + main
    out.append(text(left, y + 38, "Backups", 18, 700, theme["text-primary"], "Archivo", spacing=-0.3))
    out.append(rect(edge - 332, y + 16, 180, 32, "none", 8, theme["border-control"]))
    out.append(text(edge - 320, y + 37, "Filter by resource", 13, 400, theme["text-tertiary"]))
    out.append(button(edge - 140, y + 16, 116, "Back up now", theme))
    out.append(rect(start, y + 64, main, 32, theme["bg-sunken"]))
    columns = ((0, "Resource"), (140, "Point time"), (216, "Proof"), (572, "Kept"))
    out += [text(left + offset, y + 84, label, 11, 600, theme["text-secondary"], spacing=0.2) for offset, label in columns]
    rows = (
        ("pve1 / vm-104", "vm", "12 min ago", "verified-tested", "success", "Integrity verified · Restore tested", "30 d"),
        ("db-primary", "database", "1 h ago", "verified", "success", "Integrity verified · Restore untested", "30 d"),
        ("web-01", "host", "2 h ago", "created", "neutral", "Partial · Created", "30 d"),
        ("k3s / media", "namespace", "3 h ago", "tested", "success", "Restore tested, in part · No full-read result", "14 d"),
        ("pbs / ct-210", "guest", "5 h ago", "created", "neutral", "Created · Checked by PBS, 28 Dec", "On hold in Ark"),
        ("nas-archive", "host", "3 d ago", "failed", "danger", "Restore test failed 27 Dec · Integrity verified 28 Dec", "30 d"),
        ("mail-01", "host", "41 d ago", "verified", "neutral", "Last verified 40 d ago · overdue", "90 d"),
        ("build-runner", "container", "Never", "none", "neutral", "No backup", ""),
        ("pve2 / vm-311", "vm", "", "hidden", "neutral", "Not visible with read-only access", ""),
    )
    for index, (resource, kind, age, proof, tone, label, kept) in enumerate(rows):
        top = y + 96 + index * 36
        if resource == "db-primary":
            out.append(rect(start, top, main, 36, theme["bg-selected"]) + rect(start, top, 2, 36, theme["accent-text"]))
        out.append(rect(start, top + 35, main, 1, theme["border-subtle"]))
        out.append(tile(left, top + 8, 20, kind, theme))
        out.append(text(left + 28, top + 23, resource, 13, 500, theme["text-primary"]))
        out.append(text(left + 140, top + 23, age, 13, 400, theme["text-secondary"]))
        mark = icon("eye-slash", left + 216, top + 10, 16, tone_colour(theme, tone)) if proof == "hidden" else glyph(proof, left + 216, top + 10, 16, tone_colour(theme, tone))
        out.append(mark + text(left + 238, top + 23, toned(label, theme), 13, 500, theme["text-primary"]))
        held = kept.startswith("On hold")
        if held:
            out.append(icon("push-pin", left + 572, top + 11, 14, theme["text-secondary"]))
        out.append(text(left + (590 if held else 572), top + 23, kept, 13, 400, theme["text-secondary"]))
    base = y + 96 + len(rows) * 36 + 30
    out.append(text(left, base, "Jobs, last 24 h", 12, 500, theme["text-secondary"]))
    for offset, tone, drawing, label in ((112, "success", "check-circle", "212 succeeded"), (236, "info", None, "3 running"), (332, "caution", "warning", "1 partial"), (424, "danger", "x-circle", "2 failed")):
        out.append(icon(drawing, left + offset - 2, base - 11, 14, theme[f"{tone}-text"]) if drawing else stroked(RING, left + offset - 2, base - 11, theme[f"{tone}-text"]))
        out.append(text(left + offset + 18, base, label, 12, 500, theme["text-primary"]))
    panel = start + main
    out.append(rect(panel, y, panel_width, height, theme["bg-surface"]))
    out.append(rect(panel, y, 1, height, theme["border-default"]))
    inner, right = panel + 20, x + width - 20
    out.append(tile(inner, y + 16, 24, "database", theme))
    out.append(text(inner + 34, y + 35, "db-primary", 15, 700, theme["text-primary"], "Archivo", spacing=-0.15))
    out.append(text(inner, y + 62, "Recovery point · 29 Dec 2026, 01:02 UTC", 12, 400, theme["text-secondary"]))
    out.append(text(inner, y + 96, "Evidence", 11, 600, theme["text-secondary"], spacing=0.2))
    evidence = (
        ("created", "neutral", "Created", "29 Dec, 01:06", "Found in the repository by a worker", "Job 48211"),
        ("verified", "success", "Integrity verified", "29 Dec, 01:40", "All data read back, 48.2 GiB", "Job 48219"),
        ("none", "neutral", "Restore untested", "Never", "No restore test has run for this point", ""),
    )
    for index, (kind, tone, label, when, method, job) in enumerate(evidence):
        top = y + 110 + index * 46
        out.append(glyph(kind, inner, top, 16, tone_colour(theme, tone)))
        out.append(text(inner + 22, top + 13, label, 13, 500, theme["text-primary"]))
        out.append(text(right, top + 13, when, 12, 400, theme["text-secondary"], anchor="end"))
        out.append(text(inner + 22, top + 31, method, 12, 400, theme["text-secondary"]))
        out.append(text(right, top + 31, job, 12, 400, theme["text-secondary"], anchor="end"))
    out.append(rect(inner, y + 256, right - inner, 1, theme["border-subtle"]))
    out.append(text(inner, y + 282, "Policy keeps it until about 28 Jan", 12, 400, theme["text-secondary"]))
    out.append(button(inner, y + 304, 92, "Restore", theme, "primary"))
    out.append(button(inner + 104, y + 304, 112, "Test restore", theme))
    out.append(text(inner + 232, y + 325, "Browse", 13, 500, theme["accent-text"]))
    out.append(text(inner, y + 370, "Restore opens with a new place chosen.", 12, 400, theme["text-secondary"]))
    out.append("</g>")
    return "".join(out)


def sketch(name):
    tree = ET.parse(ROOT / f"sketches/{name}.svg")
    return [node.get("d") for node in tree.findall(".//{*}path")]


def pixels(paths, size, x, y, zoom):
    ink = COLORS["light"]["ink"]
    body = shapes(paths, 0, 0, 1, ink)
    svg = f'<svg xmlns="http://www.w3.org/2000/svg" width="{size}" height="{size}">{body}</svg>'
    png = subprocess.check_output(["rsvg-convert"], input=svg.encode())
    larger = subprocess.check_output(["magick", "-", "-sample", str(size * zoom), "png:-"], input=png)
    uri = "data:image/png;base64," + base64.b64encode(larger).decode()
    return image(uri, x, y, size * zoom, size * zoom)


def refinement():
    study = ET.parse(ROOT / "sketches/colour-sheet.svg")
    old = [node.get("stop-color") for node in study.findall(".//{*}linearGradient[@id='patina-mark']/{*}stop")]
    ink, muted = COLORS["light"]["ink"], COLORS["light"]["muted"]
    body = [text(32, 44, "Rook", 26, 700, ink, "Archivo"), text(104, 43, "Patina", 20, 500, muted)]
    body.append(text(768, 42, "Ark", 16, 600, ink, anchor="end"))
    for x, label in ((168, "Master"), (346, "16 px  ·  6×"), (504, "32 px  ·  3×"), (680, "Actual size")):
        body.append(text(x, 84, label, 13, 500, muted, anchor="middle"))
    for i, label in enumerate(("Before", "After")):
        y = 104 + 152 * i
        ramp = COLORS["gradients"]["mark"] if i else old
        paths = (CROWN, GATE) if i else sketch("02-rook")
        body.append(gradient(f"colour{i}", ramp))
        body.append(rect(32, y - 4, 736, 1, COLORS["light"]["border"]))
        body.append(text(32, y + 76, label, 15, 600, ink))
        body.append(shapes(paths, 104, y + 8, 1.28, f"url(#colour{i})"))
        for j, key in enumerate(("micro", "compact")):
            size = ART[key]["box"]
            fitted = (ART[key]["crown"], ART[key]["gate"]) if i else sketch(f"rook-{size}")
            body.append(pixels(fitted, size, 298 + j * 158, y + 24, 6 if j == 0 else 3))
            body.append(shapes(fitted, 636 + j * 56, y + 72 - size / 2, 1, ink))
    body.append(rect(0, 404, 800, 64, COLORS["light"]["sunken"]))
    body.append(text(32, 442, "Equal battlements, softened corners and a continuous cut above the gate.", 14, 500, ink))
    body.append(text(768, 442, COLORS["light"]["accent"], 14, 600, COLORS["light"]["accent"], anchor="end"))
    return 800, 468, "#FFFFFF", "".join(body)


def concepts():
    body = [text(40, 48, "Ark  /  Mark studies", 20, 700, family="Archivo")]
    for i, name in enumerate(("01-haven", "02-rook", "03-return", "04-span", "05-bookmark")):
        x = 164 + 264 * i
        body.append(text(x, 100, name[:2] + "   " + name[3:].title(), 15, 600, anchor="middle"))
        paths = sketch(name)
        for size, y in ((136, 124), (48, 292), (32, 300), (16, 308)):
            offset = {136: 0, 48: -64, 32: 8, 16: 64}[size]
            body.append(shapes(paths, x + offset - size / 2, y, size / 100, COLORS["light"]["accent"]))
    body.append(text(40, 382, "Original drawings at 136, 48, 32 and 16 px", 13, 500, COLORS["light"]["muted"]))
    body.append(text(1340, 382, "Selected   02   Rook", 13, 600, COLORS["light"]["accent"], anchor="end"))
    return 1380, 410, "#FFFFFF", "".join(body)


def construction():
    ink, line, teal = COLORS["light"]["ink"], COLORS["light"]["border"], COLORS["light"]["accent"]
    body = [text(40, 52, "Rook", 24, 700, ink, "Archivo"), text(860, 52, "100 × 100 units", 14, 500, teal, anchor="end")]
    body.append(rect(40, 96, 400, 400, COLORS["light"]["canvas"], stroke=line))
    for pos in range(10, 100, 10):
        body.append(rect(40 + pos * 4, 96, 1, 400, line))
        body.append(rect(40, 96 + pos * 4, 400, 1, line))
    body.append(shapes((CROWN, GATE), 40, 96, 4, ink))
    for x in (64, 200, 336):
        body.append(text(x + 40, 110, "20", 12, 600, teal, anchor="middle"))
    body.append(text(512, 126, "Crown", 18, 600))
    body.append(text(512, 154, "Three 20-unit blocks, two 14-unit gaps.", 15))
    body.append(text(512, 178, "The corners turn over 1.5 units.", 15))
    body.append(text(512, 246, "Cut", 18, 600))
    body.append(text(512, 274, "One continuous opening, about 7.5 units", 15))
    body.append(text(512, 298, "wide through the centre.", 15))
    body.append(text(512, 366, "Gate", 18, 600))
    body.append(text(512, 394, "A centred 25-unit arch. Both feet", 15))
    body.append(text(512, 418, "end on the same baseline at y = 94.", 15))
    body.append(text(40, 544, "The artwork spans 88 units. Leave 22 units clear on every side, measured from the visible shape.", 15, 500, teal))
    return 900, 580, "#FFFFFF", "".join(body)


def guide():
    ink, muted, teal, line = (COLORS["light"][key] for key in ("ink", "muted", "accent", "border"))
    dark = COLORS["dark"]["canvas"]
    body = [image("logo/horizontal/primary.svg", 48, 44, 168, 56)]
    body.append(text(744, 78, "Rook   /   Patina", 17, 600, ink, anchor="end"))
    body.append(rect(48, 132, 696, 1, line))
    body.append(rect(48, 172, 240, 240, COLORS["light"]["sunken"]))
    body.append(rect(88, 212, 160, 160, "none", stroke=line))
    body.append(image("logo/mark/primary.svg", 77.09, 201.09, 181.82, 181.82))
    body.append(text(168, 198, "¼ H", 13, 600, teal, anchor="middle"))
    body.append(text(68, 296, "¼ H", 13, 600, teal, anchor="middle"))
    body.append(text(268, 296, "¼ H", 13, 600, teal, anchor="middle"))
    body.append(text(168, 398, "¼ H", 13, 600, teal, anchor="middle"))
    body.append(text(328, 202, "Clear space", 24, 700, ink, "Archivo"))
    for j, sentence in enumerate(("Measure H from the battlements to the feet.", "Leave at least H ÷ 4 clear on every side of", "the mark or lockup. For a 32 px tower, allow", "8 px between it and the nearest object.")):
        body.append(text(328, 240 + j * 24, sentence, 16, 400, ink))
    body.append(text(328, 360, "Use the supplied spacing between the tower", 16, 400, muted))
    body.append(text(328, 384, "and the lettering. Keep the cut open.", 16, 400, muted))
    body.append(text(48, 476, "Minimum sizes", 24, 700, ink, "Archivo"))
    minima = (("Mark", "mark/micro", 16, 16), ("Small", "small/primary", 49, 16), ("Horizontal", "horizontal/primary", 72, 24), ("Stacked", "stacked/primary", 56, 91), ("Tagline", "tagline/primary", 168, 79))
    for x, (label, path, w, h) in zip((88, 208, 344, 480, 652), minima):
        body.append(image(f"logo/{path}.svg", x - w / 2, 548 - h / 2, w, h))
        body.append(text(x, 624, label, 14, 600, ink, anchor="middle"))
        body.append(text(x, 646, f"{w} px wide" if label in ("Stacked", "Tagline") else f"{h} px tall", 13, 400, muted, anchor="middle"))
    body.append(rect(48, 684, 348, 112, "#FFFFFF", stroke=line))
    body.append(rect(396, 684, 348, 112, dark))
    for x, skin in ((132, "primary"), (480, "reverse")):
        body.append(image(f"logo/horizontal/{skin}.svg", x, 710, 180, 60))
    for x, title, lines in ((48, "Do", ("Use the primary on white and the", "reverse on deep teal. Use flat ink for", "a toolbar and white on Patina 600.", "Use a label and icon for every status.")),
                            (408, "Avoid", ("Never stretch or mirror the tower,", "close the cut or recolour its halves.", "Keep gradients off controls. Never", "use the Rook as proof of recovery."))):
        body.append(text(x, 856, title, 22, 700, ink, "Archivo"))
        for j, sentence in enumerate(lines):
            body.append(text(x, 888 + j * 24, sentence, 16, 400, ink))
    body.append(rect(48, 1000, 696, 1, line))
    body.append(text(48, 1040, "LunarLabs LLC", 14, 600, ink))
    body.append(text(744, 1040, "Patina 600   " + teal + "   /   White text  5.30:1", 14, 500, teal, anchor="end"))
    return 792, 1080, "#FFFFFF", "".join(body)


def overview():
    light, dark = THEMES["light"], THEMES["dark"]
    ink, muted, line = light["text-primary"], light["text-secondary"], light["border-subtle"]
    body = [image("banners/readme-light.svg", 0, 0, 1400, 350)]
    body.append(rect(0, 350, 1400, 1, line))
    for y, label, note in ((406, "Rook", "Patina   /   LunarLabs LLC"), (734, "Lockups", "Archivo Medium tagline   ·   Custom Ark lettering"), (1010, "Banners", "Open Graph   /   Social preview"), (1472, "Backups", "Light and dark design specimens   ·   Illustrative data")):
        body.append(text(48, y, label, 26, 700, ink, "Archivo", spacing=-.5))
        body.append(text(1352, y - 2, note, 14, 500, muted, anchor="end"))
    body.append(rect(48, 432, 1304, 240, light["bg-sunken"], 12))
    body.append(image("icons/app/ark.png", 84, 464, 176, 176))
    for index, (title, path) in enumerate((("iOS Light", "icons/ios/AppIcon.appiconset/light.png"),
                                             ("Dark", "icons/ios/AppIcon.appiconset/dark.png"),
                                             ("Tinted", "icons/ios/AppIcon.appiconset/tinted.png"),
                                             ("macOS", "icons/macos/ark.png"),
                                             ("Android", "icons/android/background.svg"),
                                             ("Themed", "icons/android/monochrome.svg"),
                                             ("Maskable", "web/icon-maskable-192.png"))):
        x = 380 + index * 144
        radius = 48 if title in ("Android", "Themed") else 22 if title in ("iOS Light", "Dark", "Tinted") else 0
        body.append(f'<clipPath id="app{index}"><rect x="{x - 48}" y="480" width="96" height="96" rx="{radius}"/></clipPath><g clip-path="url(#app{index})">')
        if title == "Themed":
            body.append(rect(x - 48, 480, 96, 96, COLORS["palette"]["100"]))
        size = 144 if title in ("Android", "Themed") else 120 if title == "macOS" else 96
        body.append(image(path, x - size / 2, 528 - size / 2, size, size))
        if title == "Android":
            body.append(image("icons/android/foreground.svg", x - 72, 456, 144, 144))
        if title == "Maskable":
            body.append(f'<circle cx="{x}" cy="528" r="38.4" fill="none" stroke="white" stroke-dasharray="3 3" opacity=".7"/>')
        body.append("</g>")
        body.append(text(x, 616, title, 14, 500, muted, anchor="middle"))
    for left, skin, theme, banner in ((48, "primary", light, "og"), (712, "reverse", dark, "social")):
        ground = theme["bg-canvas"]
        body.append(rect(left, 760, 640, 184, ground, 12, line if skin == "primary" else None))
        body.append(image(f"logo/horizontal/{skin}.svg", left + 44, 810, 250, 84))
        body.append(image(f"logo/stacked/{skin}.svg", left + 360, 794, 72, 116))
        body.append(image(f"logo/small/{skin}.svg", left + 504, 820, 74, 24))
        body.append(image(f"icons/tray/{'light' if skin == 'primary' else 'dark'}.png", left + 512, 870, 16, 16))
        body.append(shapes(MICRO, left + 552, 870, 1, theme["accent-text"]))
        body.append(f'<svg x="{left}" y="1032" width="640" height="320" overflow="hidden">')
        body.append(image(f"banners/{banner}.svg", 0, -8 if banner == "og" else 0, 640, 336 if banner == "og" else 320))
        body.append("</svg>")
        if skin == "primary":
            body.append(rect(left, 1032, 640, 320, "none", stroke=line))
    for i, colour in enumerate(COLORS["gradients"]["mark"]):
        x = 48 + i * 160
        foreground = ink if luminance(colour) > .35 else "#FFFFFF"
        body.append(rect(x, 1376, 160, 52, colour))
        body.append(text(x + 80, 1407, colour, 13, 600, foreground, anchor="middle"))
    for i, theme in enumerate((light, dark)):
        for j, role in enumerate(("accent", "danger")):
            x = 712 + i * 320 + j * 160
            fill, label = theme[role + "-solid"], theme[role + "-on-solid"]
            lo, hi = sorted((luminance(fill), luminance(label)))
            body.append(rect(x, 1376, 160, 52, fill))
            body.append(text(x + 80, 1397, role.title() + "   " + fill, 13, 600, label, anchor="middle"))
            body.append(text(x + 80, 1415, f"Label  {(hi + .05) / (lo + .05):.2f}:1", 12, 500, label, anchor="middle"))
    body.append(specimen(48, 1500, "light") + specimen(48, 2000, "dark"))
    body.append(text(48, 2510, "Ark   /   LunarLabs LLC", 13, 600, ink))
    body.append(text(1352, 2510, "Archivo and Inter   ·   Phosphor", 13, 500, muted, anchor="end"))
    return 1400, 2528, "#FFFFFF", "".join(body)


def misuse():
    ink = "#05252B"
    cells = (
        ("Stretched", f'<g transform="translate(34 34) scale(1.5 0.9)" fill="{ink}"><path d="{CROWN}"/><path d="{GATE}"/></g>'),
        ("Rotated or mirrored", f'<g transform="translate(184 30) scale(-1.1 1.1)" fill="{ink}"><path d="{CROWN}"/><path d="{GATE}"/></g>'),
        ("Channel closed", f'<g transform="translate(45 30) scale(1.1)" fill="{ink}"><path d="{CROWN}"/><path d="{GATE}" transform="translate(0 -9)"/></g>'),
        ("Gate removed", f'<g transform="translate(45 30) scale(1.1)" fill="{ink}"><path d="{CROWN}"/></g>'),
        ("Pieces in two colours", f'<g transform="translate(45 30) scale(1.1)"><path d="{CROWN}" fill="#047781"/><path d="{GATE}" fill="#D63B77"/></g>'),
        ("Another hue", f'<g transform="translate(45 30) scale(1.1)" fill="#7132EF"><path d="{CROWN}"/><path d="{GATE}"/></g>'),
        ("Outline", f'<g transform="translate(45 30) scale(1.1)" fill="none" stroke="{ink}" stroke-width="2"><path d="{CROWN}"/><path d="{GATE}"/></g>'),
        ("Shadow or glow", f'<g transform="translate(45 30) scale(1.1)"><g fill="#047781" opacity=".35" transform="translate(5 6)"><path d="{CROWN}"/><path d="{GATE}"/></g><g fill="{ink}"><path d="{CROWN}"/><path d="{GATE}"/></g></g>'),
        ("Low contrast ground", f'<rect width="200" height="170" fill="#52BDC4"/><g transform="translate(45 30) scale(1.1)" fill="#88D7DA"><path d="{CROWN}"/><path d="{GATE}"/></g>'),
        ("Used as a status icon", f'<g transform="translate(30 62) scale(.42)" fill="#377429"><path d="{CROWN}"/><path d="{GATE}"/></g><text x="82" y="92" font-family="Inter" font-size="15" font-weight="600" fill="{ink}">Verified</text>'),
    )
    body = [text(40, 48, "Misuse", 16, 600)]
    for index, (label, art) in enumerate(cells):
        left, top = 40 + (index % 5) * 216, 72 + (index // 5) * 232
        body.append(f'<svg x="{left}" y="{top}" width="200" height="170" viewBox="0 0 200 170"><rect width="200" height="170" fill="#F7FBFC"/>{art}</svg>')
        body.append(rect(left, top, 200, 170, "none", 0, "#DEE8EA"))
        body.append(f'<path d="M{left + 8} {top + 8}l12 12m0 -12l-12 12" stroke="#970911" stroke-width="2" stroke-linecap="round"/>')
        body.append(text(left, top + 192, label, 12, 500, ink))
    return 1160, 540, "#FFFFFF", "".join(body)


def states():
    body = []
    rows = (
        ("none", "neutral", "No backup", "Nothing to restore from."),
        ("none", "neutral", "Reported by the machine", "The machine says it made one. No worker has found it yet, so it counts for nothing."),
        ("created", "neutral", "Created", "A worker found it in the repository. Nothing else is known. Never green."),
        ("created", "neutral", "Created · Checked by PBS, 28 Dec", "Another product's result is text with its name. It never raises the state."),
        ("created", "neutral", "Partial · Created", "A partial point says so first, also after a check. It never counts as complete."),
        ("verified", "success", "Integrity verified · Restore untested", "All of its data was read back after it was made. The fill, without a tick."),
        ("tested", "success", "Restore tested, in part · No full-read result", "A worker restored a named part as a test and compared it. The tick, without the fill."),
        ("verified-tested", "success", "Integrity verified · Restore tested", "Both, each with its own date, scope and job."),
        ("verified", "neutral", "Last verified 40 d ago · overdue", "Old proof keeps its shape and loses its green. Each fact has its own age."),
        ("tested", "neutral", "Last restore test passed 40 d ago · overdue", "A restore test that has aged is never called a verification."),
        ("failed", "danger", "Restore test failed 27 Dec · Integrity verified 28 Dec", "A failed check ends both words. Only a full read that passed after it stands beside it."),
        ("failed", "danger", "Integrity check failed", "Each failure has its own words. Missing is the third."),
    )
    height = 124 + len(rows) * 60
    for column, name in enumerate(("light", "dark")):
        theme = THEMES[name]
        left = column * 700
        body.append(rect(left, 0, 700, height, theme["bg-canvas"]))
        body.append(text(left + 40, 48, "Proof of a recovery point", 16, 600, theme["text-primary"]))
        body.append(text(left + 40, 72, "The fill says all data was read back. The tick says a restore test passed. Neither implies the other.", 12, 400, theme["text-secondary"]))
        for index, (kind, tone, label, note) in enumerate(rows):
            top = 104 + index * 60
            colour = tone_colour(theme, tone)
            body.append(glyph(kind, left + 40, top, 48, colour))
            body.append(glyph(kind, left + 108, top + 8, 24, colour))
            body.append(glyph(kind, left + 148, top + 14, 16, colour))
            body.append(text(left + 188, top + 22, toned(label, theme), 14, 600, theme["text-primary"]))
            body.append(text(left + 188, top + 42, note, 12, 400, theme["text-secondary"]))
    return 1400, height, "#FFFFFF", "".join(body)


def main():
    out = ROOT / "proof"
    out.mkdir(exist_ok=True)
    with tempfile.TemporaryDirectory(dir=out) as scratch:
        config = pathlib.Path(scratch) / "fonts.conf"
        config.write_text(f'<?xml version="1.0"?><!DOCTYPE fontconfig SYSTEM "fonts.dtd"><fontconfig><dir>{ROOT / "design/fonts"}</dir><cachedir>{scratch}</cachedir></fontconfig>')
        env = {**os.environ, "FONTCONFIG_FILE": str(config), "SOURCE_DATE_EPOCH": "1798502400"}
        for name, figure in (("refinement", refinement), ("concepts", concepts), ("construction", construction), ("misuse", misuse), ("proof-states", states), ("kit-sheet", overview), ("guide", guide)):
            width, height, ground, body = figure()
            source = ROOT / f"{name}.proof.svg"
            source.write_text(svg(width, height, rect(0, 0, width, height, ground) + body))
            try:
                target = ROOT / "Ark-Brand-Guide.pdf" if name == "guide" else out / f"{name}.png"
                subprocess.run(["rsvg-convert", "-f", target.suffix[1:], str(source), "-o", str(target)], check=True, env=env, cwd=ROOT)
            finally:
                source.unlink()
    (out / "preview.png").write_bytes((out / "kit-sheet.png").read_bytes())
    print("proofs", out)


if __name__ == "__main__":
    main()
