from .vectors import ART, COLORS, GRADIENTS, VARIANTS, attribute, gradient, number, pair, pieces, save, svg


def mark(variant, ident, transform=""):
    ramp, flat = VARIANTS[variant]
    defs = gradient(ident, GRADIENTS[ramp]) if ramp else ""
    fill = f"url(#{ident})" if ramp else flat
    return defs, f'<g{attribute("transform", transform)} fill="{fill}">{pieces()}</g>'


def word(variant, transform=""):
    letters = "".join(f'<path transform="translate({l["x"]} 0)" d="{l["d"]}"/>' for l in ART["wordmark"]["letters"])
    return f'<g{attribute("transform", transform)} fill="{VARIANTS[variant][1]}" fill-rule="evenodd">{letters}</g>'


def lockup(variant, kind):
    if kind == "small":
        flat = {"primary": COLORS["light"]["accent"], "reverse": COLORS["dark"]["link"]}.get(variant, VARIANTS[variant][1])
        body = f'<g fill="{flat}">{pieces("micro")}</g>' + word(variant, "translate(20 2) scale(.16666)")
        return 49, 16, body, ""
    stacked = kind.startswith("stacked")
    spec = ART["lockup"]["stacked" if stacked else "horizontal"]
    scale = spec["capHeight"] / ART["wordmark"]["capHeight"]
    word_w = ART["wordmark"]["width"] * scale
    if stacked:
        width, height = word_w, 88 + spec["gap"] + spec["capHeight"]
        mark_x, word_x, word_y = (width - 84) / 2, 0, 88 + spec["gap"]
    else:
        width, height = 84 + spec["gap"] + word_w, 88
        mark_x, word_x, word_y = 0, 84 + spec["gap"], (88 - spec["capHeight"]) / 2
    transform = f"translate({number(mark_x + 42)} 44) scale(.954545) translate(-50 -50)"
    defs, body = mark(variant, f"ark-{kind}-{variant}", transform)
    body += word(variant, f"translate({number(word_x)} {word_y}) scale({scale})")
    if kind.endswith("tagline"):
        line = ART["taglineOutline"]
        size = width / line["width"]
        y = height + (9 if stacked else 16)
        height = y + size * line["height"]
        body += f'<path transform="translate(0 {y}) scale({size})" fill="{VARIANTS[variant][1]}" d="{line["d"]}"/>'
    return width, height, body, defs


def export():
    for variant in VARIANTS:
        def asset(layout, source, w, h):
            path = f"logo/{layout}/{variant}"
            if variant == "currentColor":
                save(path + ".svg", source)
            else:
                pair(path, source, w, h)

        defs, group = mark(variant, f"ark-mark-{variant}")
        asset("mark", svg(100, 100, group, defs), 512, 512)
        asset("wordmark", svg(ART["wordmark"]["width"], ART["wordmark"]["capHeight"], word(variant)), 692, 288)
        for layout, w, h in (("horizontal", 1048, 353), ("stacked", 336, 548), ("small", 196, 64), ("tagline", 1048, 492), ("stacked-tagline", 672, 1216)):
            width, height, body, defs = lockup(variant, layout)
            title = f'Ark. {ART["tagline"]}' if layout.endswith("tagline") else "Ark"
            asset(layout, svg(width, height, body, defs, title), w, h)
    for name, size in (("micro", 64), ("compact", 32)):
        box = ART[name]["box"]
        pair(f"logo/mark/{name}", svg(box, box, f'<g fill="currentColor">{pieces(name)}</g>'), size)
    pair("logo/mark/parts", svg(100, 100, f'<g fill="currentColor">{pieces(ids=True)}</g>'), 512)
