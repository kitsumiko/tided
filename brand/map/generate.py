#!/usr/bin/env python3
"""Generate GitHub-safe CSS-animated Space-Ocean Plum Glass & Porcelain flow map SVGs for TIDED.

Outputs 8 self-contained pure SVG files (4 flows x dark/light):
  flow-topic.svg, flow-topic-light.svg
  flow-spa.svg, flow-spa-light.svg
  flow-relocate.svg, flow-relocate-light.svg
  flow-dig.svg, flow-dig-light.svg

Zero <script>, zero <foreignObject>, zero external URLs — safe for GitHub READMEs.
"""

import html
import os
import sys
import xml.etree.ElementTree as ET

W, H = 1400, 624
NODE_W = 218

HAMMERHEAD_PATH = (
    "M 173 345 L 183 392 L 190 411 L 203 436 L 221 460 L 237 476 L 271 503 "
    "L 287 518 L 297 531 L 304 545 L 308 558 L 311 558 L 313 551 L 312 515 "
    "L 305 490 L 297 474 L 288 461 L 275 448 L 227 417 L 202 394 L 185 370 Z "
    "M 245 291 L 232 337 L 244 339 L 257 344 L 277 356 L 277 347 L 272 329 "
    "L 260 308 L 250 295 Z "
    "M 157 291 L 149 298 L 134 321 L 127 338 L 125 355 L 144 344 L 161 338 L 170 337 Z "
    "M 273 151 L 278 179 L 279 204 L 277 224 L 271 247 L 290 241 L 309 241 "
    "L 328 245 L 348 252 L 366 261 L 384 272 L 405 289 L 403 277 L 394 255 "
    "L 372 224 L 348 200 L 325 182 L 302 167 Z "
    "M 131 151 L 107 164 L 79 182 L 54 202 L 34 222 L 10 255 L 2 274 L 0 286 "
    "L 16 273 L 33 262 L 55 251 L 69 246 L 93 241 L 115 241 L 134 247 L 129 233 "
    "L 125 212 L 125 183 Z "
    "M 32 44 L 24 53 L 22 66 L 26 81 L 31 90 L 37 96 L 52 101 L 116 101 "
    "L 125 105 L 135 116 L 133 107 L 130 102 L 124 96 L 115 91 L 102 89 "
    "L 61 95 L 48 95 L 43 89 L 42 79 L 48 72 L 98 57 L 117 49 L 154 29 L 156 30 "
    "L 147 44 L 125 64 L 150 63 L 157 66 L 166 75 L 171 90 L 171 103 L 167 121 "
    "L 152 163 L 146 188 L 145 216 L 147 234 L 148 235 L 150 212 L 152 204 "
    "L 154 203 L 165 271 L 175 313 L 187 352 L 194 368 L 209 391 L 231 411 "
    "L 225 401 L 219 384 L 217 372 L 218 348 L 241 250 L 248 206 L 252 206 "
    "L 256 236 L 259 213 L 256 180 L 234 113 L 232 100 L 233 87 L 239 73 "
    "L 245 67 L 251 64 L 280 64 L 257 43 L 249 30 L 251 29 L 276 43 L 300 54 "
    "L 329 64 L 356 71 L 360 73 L 364 78 L 364 88 L 358 95 L 348 95 L 308 89 "
    "L 297 89 L 282 95 L 275 102 L 271 109 L 270 117 L 277 107 L 288 101 "
    "L 356 100 L 368 97 L 377 89 L 384 74 L 386 60 L 382 49 L 375 43 L 368 40 "
    "L 301 25 L 249 6 L 217 0 L 190 0 L 169 3 L 148 9 L 106 25 L 39 41 Z"
)

THEMES = {
    "dark": {
        "outer_bg": "#0e0914",
        "chrome": "#181020",
        "chrome_border": "#3a2748",
        "board_stops": ("#110a17", "#180f24", "#0d1522"),
        "glow_plum": "#5c2766",
        "glow_plum_op": "0.34",
        "glow_ocean": "#24546e",
        "glow_ocean_op": "0.24",
        "glow_heat": "#f28a4a",
        "glow_heat_op": "0.12",
        "dot": "#dfa6eb",
        "dot_op": "0.18",
        "text": "#f1eaf5",
        "muted": "#a699b2",
        "heat": "#f28a4a",
        "plum_hi": "#dfa6eb",
        "fresh": "#7fcf8e",
        "node_bg": "#1d1425",
        "node_bg_op": "0.94",
        "node_border": "#432e54",
        "node_head_line": "rgba(255,255,255,0.08)",
        "chip_bg": "#2b1f36",
        "chip_border": "#3e2e4d",
        "chip_hot_bg": "#36201a",
        "chip_hot_border": "#7a4327",
        "chip_ok_bg": "#1a2f24",
        "chip_ok_border": "#386b47",
        "pill_open_bg": "#1a3324",
        "pill_plug_bg": "#3b2119",
        "pill_out_bg": "#341e3c",
        "sandbox_fill": "#4a2150",
        "sandbox_fill_op": "0.10",
        "sandbox_stroke": "#dfa6eb",
        "sandbox_stroke_op": "0.38",
        "wire_inactive": "#3a2748",
        "wire_pulse": "#fff4ec",
        "seg_bg": "#0e0914",
        "seg_active_from": "#59295e",
        "seg_active_to": "#3a173d",
        "seg_active_fg": "#fcf9ff",
        "port_ring": "#0e0914",
        "pulse_shadow": "#7fcf8e",
    },
    "light": {
        "outer_bg": "#f3f1f6",
        "chrome": "#ffffff",
        "chrome_border": "#d8d1e0",
        "board_stops": ("#faf9fc", "#f3eff7", "#eef2f6"),
        "glow_plum": "#7b4a80",
        "glow_plum_op": "0.11",
        "glow_ocean": "#24546e",
        "glow_ocean_op": "0.07",
        "glow_heat": "#d9480f",
        "glow_heat_op": "0.08",
        "dot": "#4a2150",
        "dot_op": "0.14",
        "text": "#1c1424",
        "muted": "#5d5368",
        "heat": "#c9410a",
        "plum_hi": "#6c3474",
        "fresh": "#1f6a32",
        "node_bg": "#ffffff",
        "node_bg_op": "0.96",
        "node_border": "#cfc4db",
        "node_head_line": "rgba(27,21,35,0.09)",
        "chip_bg": "#f2edf7",
        "chip_border": "#dcd2e6",
        "chip_hot_bg": "#fdf0ea",
        "chip_hot_border": "#e8b39a",
        "chip_ok_bg": "#eaf6ee",
        "chip_ok_border": "#a4d4b2",
        "pill_open_bg": "#e3f4e8",
        "pill_plug_bg": "#fbece4",
        "pill_out_bg": "#f0e5f5",
        "sandbox_fill": "#4a2150",
        "sandbox_fill_op": "0.04",
        "sandbox_stroke": "#6c3474",
        "sandbox_stroke_op": "0.35",
        "wire_inactive": "#d0c5db",
        "wire_pulse": "#ffffff",
        "seg_bg": "#f2eef6",
        "seg_active_from": "#5a2861",
        "seg_active_to": "#3d1842",
        "seg_active_fg": "#ffffff",
        "port_ring": "#ffffff",
        "pulse_shadow": "#246b35",
    },
}

NODES = [
    # Col 1: Start
    {
        "id": "search", "x": 38, "y": 152,
        "kicker": "BYOK SEARCH", "pill": "PLUG-IN", "pill_kind": "plug", "seam": True,
        "title": "Seed Search",
        "chips": [("Brave · Google · SearXNG", "hot"), ("tided-search-<slug>", ""), ("0 snippets · SSRF safe", "ok")],
        "in_port": False, "out_port": True,
    },
    {
        "id": "seedurl", "x": 38, "y": 352,
        "kicker": "DIRECT SEED", "pill": "OPEN", "pill_kind": "open", "seam": False,
        "title": "URL / Portal / 404",
        "chips": [("govinfo.gov/app/…", ""), ("uscode.house.gov", ""), ("or -module M", "")],
        "in_port": False, "out_port": True,
    },
    # Col 2: Sandbox & Drivers
    {
        "id": "worker", "x": 314, "y": 184,
        "kicker": "POLITE PROBER", "pill": "SANDBOX", "pill_kind": "open", "seam": False,
        "title": "discover-worker",
        "chips": [("robots.txt RFC 9309", "ok"), ("ETag / 304 hop-0", "ok"), ("Cookie values stripped", "")],
        "in_port": True, "out_port": True,
    },
    {
        "id": "driver", "x": 314, "y": 374,
        "kicker": "EXTERNAL DRIVER", "pill": "PLUG-IN", "pill_kind": "plug", "seam": True,
        "title": "Browser / Rust CDP",
        "chips": [("tided-driver-<slug>", "hot"), ("OxiBrowser · Lightpanda", ""), ("Chrome · Playwright", "")],
        "in_port": True, "out_port": True,
    },
    # Col 3: Discovery Engine
    {
        "id": "surface", "x": 592, "y": 110,
        "kicker": "MODE 1", "pill": "SURFACE", "pill_kind": "open", "seam": False,
        "title": "Surface & Feed Radar",
        "chips": [("thin_spa_shell: true", "hot"), ("RSS / Atom probe", "ok"), ("Seed-ranked sitemaps", "ok")],
        "in_port": True, "out_port": True,
    },
    {
        "id": "relocate", "x": 592, "y": 264,
        "kicker": "MODE 2", "pill": "RELOCATE", "pill_kind": "open", "seam": False,
        "title": "404 Relocation",
        "chips": [("download.shtml → .html", "ok"), ("Score 79 #1", "hot"), ("0 files mutated", "ok")],
        "in_port": True, "out_port": True,
    },
    {
        "id": "dig", "x": 592, "y": 414,
        "kicker": "MODE 3", "pill": "DIG", "pill_kind": "open", "seam": False,
        "title": "Bounded Deep Dig",
        "chips": [("rel=\"next\" · <main>", "ok"), ("245 ZIP/PDF leads", "hot"), ("max-depth · max-pages", "")],
        "in_port": True, "out_port": True,
    },
    # Col 4: Lenses & Gates
    {
        "id": "lenses", "x": 872, "y": 184,
        "kicker": "STRUCTURAL", "pill": "M2.5", "pill_kind": "open", "seam": False,
        "title": "HTML5 Lenses",
        "chips": [("pagecomp byte spans", ""), ("Static JS api_hints[]", "hot"), ("Honest JSON null", "ok")],
        "in_port": True, "out_port": True,
    },
    {
        "id": "gate", "x": 872, "y": 374,
        "kicker": "POLICY GATE", "pill": "PLUG-IN", "pill_kind": "plug", "seam": True,
        "title": "Formula Gate",
        "chips": [("probe | tided gate", ""), ("graphula/v1", "hot"), ("Escalate vs. Accept", "ok")],
        "in_port": True, "out_port": True,
    },
    # Col 5: Output & MCP
    {
        "id": "toml", "x": 1146, "y": 164,
        "kicker": "PROPOSAL", "pill": "OUT", "pill_kind": "out", "seam": False,
        "title": "tided.toml + JSON",
        "chips": [("tided.discovery/v1", "ok"), ("-emit-toml", "hot"), ("Review before sync", "")],
        "in_port": True, "out_port": False,
    },
    {
        "id": "mcp", "x": 1146, "y": 362,
        "kicker": "FRESH CONTEXT", "pill": "MCP", "pill_kind": "out", "seam": False,
        "title": "Local Model / Agent",
        "chips": [("21/24 grounded", "ok"), ("1,932 avg tok", "ok"), ("fresh_as_of · sha256", "")],
        "in_port": True, "out_port": False,
    },
]

EDGES = [
    {"from": "search",   "to": "worker",   "flows": ["topic"]},
    {"from": "seedurl",  "to": "worker",   "flows": ["spa", "relocate", "dig"]},
    {"from": "worker",   "to": "driver",   "flows": ["spa", "dig"], "dashed": True},
    {"from": "worker",   "to": "surface",  "flows": ["topic", "spa"]},
    {"from": "worker",   "to": "relocate", "flows": ["relocate"]},
    {"from": "worker",   "to": "dig",      "flows": ["dig"]},
    {"from": "driver",   "to": "surface",  "flows": ["spa"], "dashed": True},
    {"from": "surface",  "to": "lenses",   "flows": ["topic", "spa"]},
    {"from": "relocate", "to": "lenses",   "flows": ["relocate"]},
    {"from": "dig",      "to": "lenses",   "flows": ["dig"]},
    {"from": "lenses",   "to": "gate",     "flows": ["topic", "spa", "relocate", "dig"]},
    {"from": "lenses",   "to": "toml",     "flows": ["topic", "spa", "relocate", "dig"]},
    {"from": "gate",     "to": "mcp",      "flows": ["topic", "spa", "dig"]},
    {"from": "toml",     "to": "mcp",      "flows": ["topic", "spa", "dig"]},
]

FLOW_TABS = [
    ("topic", "Topic → Feed"),
    ("spa", "Crack Thin SPA"),
    ("relocate", "Recover 404"),
    ("dig", "Bounded Dig"),
]

FLOWS = {
    "topic": {
        "label": "Topic → Feed",
        "active": ["search", "worker", "surface", "lenses", "gate", "toml", "mcp"],
        "seq": ["search", "worker", "surface", "lenses", "toml", "mcp"],
        "cmd": 'TIDED_SEARCH_BRAVE_API_KEY=... tided discover -query "us code title 26" -search brave -emit-toml',
        "meta": "LIVE VERIFIED · 2 origins → rss/uscode.xml + download.html",
    },
    "spa": {
        "label": "Crack Thin SPA",
        "active": ["seedurl", "worker", "driver", "surface", "lenses", "gate", "toml", "mcp"],
        "seq": ["seedurl", "worker", "surface", "lenses", "gate", "toml", "mcp"],
        "cmd": "tided discover -mode surface -emit-toml https://www.govinfo.gov/app/collection/USCODE",
        "meta": "LIVE VERIFIED · thin_spa_shell → /rss/uscode.xml (Last-Modified 304)",
    },
    "relocate": {
        "label": "Recover 404",
        "active": ["seedurl", "worker", "relocate", "lenses", "gate", "toml"],
        "seq": ["seedurl", "worker", "relocate", "lenses", "toml"],
        "cmd": "tided discover -mode relocate https://uscode.house.gov/download/download.shtml",
        "meta": "LIVE VERIFIED · 404 → /download.html #1 (score 79) · 0 files changed",
    },
    "dig": {
        "label": "Bounded Dig",
        "active": ["seedurl", "worker", "driver", "dig", "lenses", "gate", "toml", "mcp"],
        "seq": ["seedurl", "worker", "dig", "lenses", "toml", "mcp"],
        "cmd": "tided discover -mode dig -max-depth 2 -max-pages 6 https://uscode.house.gov/download.html",
        "meta": "LIVE VERIFIED · 6 pages · 245 ZIP/PDF leads · 0 binaries downloaded",
    },
}


def esc(s: str) -> str:
    return html.escape(s, quote=True)


def chip_width(text: str) -> int:
    # Monospace 9.5px ~5.8px/char + 12px horizontal padding
    return max(44, int(round(len(text) * 5.85)) + 14)


def layout_chips(chips):
    """Wrap chips neatly inside NODE_W - 22 = 196px content width."""
    max_w = NODE_W - 22
    rows = []
    cur_row = []
    cur_x = 0
    for txt, kind in chips:
        cw = chip_width(txt)
        if cw > max_w:
            cw = max_w
        if cur_row and cur_x + 5 + cw > max_w:
            rows.append(cur_row)
            cur_row = [(txt, kind, 0, cw)]
            cur_x = cw
        else:
            x = 0 if not cur_row else cur_x + 5
            cur_row.append((txt, kind, x, cw))
            cur_x = x + cw
    if cur_row:
        rows.append(cur_row)
    return rows


def node_height(n) -> int:
    rows = layout_chips(n["chips"])
    # head=30 + title area=26 + rows*(20+4) + bottom pad=10
    return 30 + 26 + len(rows) * 23 + 8


def render_svg(flow_id: str, mode: str) -> str:
    t = THEMES[mode]
    f = FLOWS[flow_id]
    by_id = {n["id"]: n for n in NODES}
    heights = {n["id"]: node_height(n) for n in NODES}

    # Build CSS keyframes for sequential node pulses + continuous wire flow
    seq = f["seq"]
    n_steps = len(seq)
    cycle_s = n_steps * 1.15
    step_pct = 100.0 / n_steps

    css_lines = [
        "@keyframes wireFlow { to { stroke-dashoffset: -56; } }",
        "@keyframes dotPulse { 0%,100% { opacity: 0.95; } 50% { opacity: 0.35; } }",
        ".wf { stroke-dasharray: 9 19; animation: wireFlow 1.35s linear infinite; }",
        ".dp { animation: dotPulse 2.2s ease-in-out infinite; }",
    ]
    for idx, nid in enumerate(seq):
        p0 = idx * step_pct
        p1 = p0 + step_pct * 0.14
        p2 = p0 + step_pct * 0.72
        p3 = min(100.0, p0 + step_pct * 0.92)
        if idx == 0:
            kf = (
                f"@keyframes np{idx} {{ "
                f"0% {{ opacity: 0; }} "
                f"{p1:.1f}% {{ opacity: 1; }} "
                f"{p2:.1f}% {{ opacity: 1; }} "
                f"{p3:.1f}% {{ opacity: 0; }} "
                f"100% {{ opacity: 0; }} }}"
            )
        else:
            kf = (
                f"@keyframes np{idx} {{ "
                f"0%,{p0:.1f}% {{ opacity: 0; }} "
                f"{p1:.1f}% {{ opacity: 1; }} "
                f"{p2:.1f}% {{ opacity: 1; }} "
                f"{p3:.1f}%,100% {{ opacity: 0; }} }}"
            )
        css_lines.append(kf)
        css_lines.append(
            f".np-{nid} {{ opacity: 0; animation: np{idx} {cycle_s:.2f}s ease-in-out infinite; }}"
        )

    parts = []
    parts.append(
        f'<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 {W} {H}" width="{W}" height="{H}" '
        f'role="img" aria-label="TIDED Discovery Engine — {esc(f["label"])} animated flow map">'
    )
    parts.append("<defs>")
    parts.append(f"""
  <linearGradient id="boardGrad" x1="0" y1="0" x2="1" y2="1">
    <stop offset="0%" stop-color="{t['board_stops'][0]}"/>
    <stop offset="55%" stop-color="{t['board_stops'][1]}"/>
    <stop offset="100%" stop-color="{t['board_stops'][2]}"/>
  </linearGradient>
  <radialGradient id="glowPlum" cx="46%" cy="40%" r="48%">
    <stop offset="0%" stop-color="{t['glow_plum']}" stop-opacity="{t['glow_plum_op']}"/>
    <stop offset="100%" stop-color="{t['glow_plum']}" stop-opacity="0"/>
  </radialGradient>
  <radialGradient id="glowOcean" cx="14%" cy="84%" r="40%">
    <stop offset="0%" stop-color="{t['glow_ocean']}" stop-opacity="{t['glow_ocean_op']}"/>
    <stop offset="100%" stop-color="{t['glow_ocean']}" stop-opacity="0"/>
  </radialGradient>
  <radialGradient id="glowHeat" cx="88%" cy="22%" r="36%">
    <stop offset="0%" stop-color="{t['glow_heat']}" stop-opacity="{t['glow_heat_op']}"/>
    <stop offset="100%" stop-color="{t['glow_heat']}" stop-opacity="0"/>
  </radialGradient>
  <linearGradient id="heatLine" x1="0" y1="0" x2="1" y2="0">
    <stop offset="0%" stop-color="{t['heat']}" stop-opacity="0.95"/>
    <stop offset="30%" stop-color="{t['heat']}" stop-opacity="0.28"/>
    <stop offset="70%" stop-color="{t['heat']}" stop-opacity="0"/>
  </linearGradient>
  <linearGradient id="medGrad" x1="0" y1="0" x2="1" y2="1">
    <stop offset="0%" stop-color="#75446f"/>
    <stop offset="100%" stop-color="#351333"/>
  </linearGradient>
  <linearGradient id="segActive" x1="0" y1="0" x2="1" y2="1">
    <stop offset="0%" stop-color="{t['seg_active_from']}"/>
    <stop offset="100%" stop-color="{t['seg_active_to']}"/>
  </linearGradient>
  <pattern id="dotGrid" width="22" height="22" patternUnits="userSpaceOnUse">
    <circle cx="11" cy="11" r="1.25" fill="{t['dot']}" fill-opacity="{t['dot_op']}"/>
  </pattern>
  <filter id="wireGlow" x="-20%" y="-40%" width="140%" height="180%">
    <feGaussianBlur stdDeviation="3.8"/>
  </filter>
  <filter id="nodeGlow" x="-15%" y="-20%" width="130%" height="140%">
    <feGaussianBlur stdDeviation="5.5" result="b"/>
    <feMerge><feMergeNode in="b"/><feMergeNode in="SourceGraphic"/></feMerge>
  </filter>
  <clipPath id="frameClip"><rect x="1" y="1" width="{W-2}" height="{H-2}" rx="15"/></clipPath>
""")
    parts.append("</defs>")
    parts.append("<style>\n" + "\n".join(css_lines) + "\n</style>")

    sans = "-apple-system, BlinkMacSystemFont, 'Segoe UI', Helvetica, Arial, sans-serif"
    mono = "ui-monospace, SFMono-Regular, Menlo, Monaco, Consolas, monospace"

    parts.append('<g clip-path="url(#frameClip)">')
    # Board background + ambient glows + dot grid
    parts.append(f'<rect x="0" y="0" width="{W}" height="{H}" fill="url(#boardGrad)"/>')
    parts.append(f'<rect x="0" y="56" width="{W}" height="{H-106}" fill="url(#glowPlum)"/>')
    parts.append(f'<rect x="0" y="56" width="{W}" height="{H-106}" fill="url(#glowOcean)"/>')
    parts.append(f'<rect x="0" y="56" width="{W}" height="{H-106}" fill="url(#glowHeat)"/>')
    parts.append(f'<rect x="0" y="56" width="{W}" height="{H-106}" fill="url(#dotGrid)"/>')

    # Top Header Bar (y=0..56)
    parts.append(f'<rect x="0" y="0" width="{W}" height="56" fill="{t["chrome"]}"/>')
    parts.append(f'<line x1="0" y1="56" x2="{W}" y2="56" stroke="{t["chrome_border"]}" stroke-width="1"/>')
    parts.append(f'<rect x="0" y="55" width="{W}" height="1.5" fill="url(#heatLine)"/>')

    # Hammerhead Medallion
    parts.append('<g transform="translate(18, 10)">')
    parts.append('<rect width="36" height="36" rx="10" fill="url(#medGrad)" stroke="#8d5d88" stroke-opacity="0.7" stroke-width="1"/>')
    parts.append('<g transform="translate(8, 5) scale(0.048)">')
    parts.append(f'<path fill="#fcf9ff" fill-rule="evenodd" d="{HAMMERHEAD_PATH}"/>')
    parts.append('</g></g>')

    # Brand Title + Tag + Subtitle
    parts.append(f'<text x="66" y="27" fill="{t["text"]}" font-family="{sans}" font-size="15" font-weight="700" letter-spacing="-0.2">TIDED</text>')
    parts.append(f'<rect x="118" y="13" width="118" height="19" rx="9.5" fill="{t["pill_plug_bg"]}" stroke="{t["heat"]}" stroke-opacity="0.45" stroke-width="1"/>')
    parts.append(f'<text x="177" y="26" text-anchor="middle" fill="{t["heat"]}" font-family="{mono}" font-size="10" font-weight="700">Discovery Engine</text>')
    parts.append(f'<text x="66" y="43" fill="{t["muted"]}" font-family="{mono}" font-size="11">Space-Ocean flow map · Open full draggable canvas at tided.io/map</text>')

    # Segmented 4-Flow Bar in top right
    tab_x = 816
    tab_widths = [118, 130, 114, 114]
    total_seg_w = sum(tab_widths) + 12
    parts.append(f'<rect x="{tab_x}" y="11" width="{total_seg_w}" height="34" rx="10" fill="{t["seg_bg"]}" stroke="{t["chrome_border"]}" stroke-width="1"/>')
    cx = tab_x + 4
    for (tid, tlabel), tw in zip(FLOW_TABS, tab_widths):
        if tid == flow_id:
            parts.append(f'<rect x="{cx}" y="15" width="{tw}" height="26" rx="7" fill="url(#segActive)"/>')
            parts.append(f'<text x="{cx + tw/2:.1f}" y="32" text-anchor="middle" fill="{t["seg_active_fg"]}" font-family="{sans}" font-size="12" font-weight="700">{esc(tlabel)}</text>')
        else:
            parts.append(f'<text x="{cx + tw/2:.1f}" y="32" text-anchor="middle" fill="{t["muted"]}" font-family="{sans}" font-size="12" font-weight="600">{esc(tlabel)}</text>')
        cx += tw + 1

    # Live pulse indicator pill at far right
    parts.append(f'<rect x="1312" y="14" width="70" height="28" rx="9" fill="{t["pill_open_bg"]}" stroke="{t["fresh"]}" stroke-opacity="0.4" stroke-width="1"/>')
    parts.append(f'<circle class="dp" cx="1326" cy="28" r="4" fill="{t["fresh"]}"/>')
    parts.append(f'<text x="1337" y="32" fill="{t["fresh"]}" font-family="{mono}" font-size="10.5" font-weight="700">LIVE</text>')

    # Column Zone Labels
    col_labels = [
        (40, "01 · START"),
        (316, "02 · SANDBOX & DRIVERS"),
        (594, "03 · DISCOVERY ENGINE"),
        (874, "04 · LENSES & GATES"),
        (1148, "05 · OUTPUT & MCP"),
    ]
    for lx, ltxt in col_labels:
        parts.append(
            f'<text x="{lx}" y="80" fill="{t["muted"]}" fill-opacity="0.88" '
            f'font-family="{mono}" font-size="10.5" font-weight="700" letter-spacing="1.4">{esc(ltxt)}</text>'
        )

    # Sandbox Security Halo enclosing Col 2 + Col 3
    sb_x, sb_y, sb_w, sb_h = 294, 96, 536, 466
    parts.append(
        f'<rect x="{sb_x}" y="{sb_y}" width="{sb_w}" height="{sb_h}" rx="18" '
        f'fill="{t["sandbox_fill"]}" fill-opacity="{t["sandbox_fill_op"]}" '
        f'stroke="{t["sandbox_stroke"]}" stroke-opacity="{t["sandbox_stroke_op"]}" '
        f'stroke-width="1.5" stroke-dasharray="6 5"/>'
    )
    parts.append(
        f'<rect x="{sb_x + 16}" y="{sb_y - 10}" width="332" height="20" rx="10" '
        f'fill="{t["chrome"]}" stroke="{t["plum_hi"]}" stroke-opacity="0.45" stroke-width="1"/>'
    )
    parts.append(
        f'<text x="{sb_x + 182}" y="{sb_y + 3.5}" text-anchor="middle" fill="{t["plum_hi"]}" '
        f'font-family="{mono}" font-size="9.5" font-weight="700" letter-spacing="0.8">'
        f'ISOLATED SUBPROCESS · $TIDED_HOME &amp; KEYS STRIPPED</text>'
    )

    # Cubic Bezier Wires Layer
    for e in EDGES:
        a = by_id[e["from"]]
        b = by_id[e["to"]]
        ah = heights[a["id"]]
        bh = heights[b["id"]]
        x1 = a["x"] + NODE_W
        y1 = a["y"] + ah / 2.0
        x2 = b["x"]
        y2 = b["y"] + bh / 2.0
        dx = max(48.0, abs(x2 - x1) * 0.45)
        d = f"M {x1:.1f} {y1:.1f} C {x1 + dx:.1f} {y1:.1f}, {x2 - dx:.1f} {y2:.1f}, {x2:.1f} {y2:.1f}"

        is_active = flow_id in e["flows"]
        dashed = e.get("dashed", False)
        if is_active:
            stroke = t["plum_hi"] if dashed else t["heat"]
            if not dashed:
                parts.append(
                    f'<path d="{d}" fill="none" stroke="{t["heat"]}" stroke-width="5.5" '
                    f'stroke-linecap="round" opacity="0.42" filter="url(#wireGlow)"/>'
                )
            dash_attr = ' stroke-dasharray="5 5"' if dashed else ""
            parts.append(
                f'<path d="{d}" fill="none" stroke="{stroke}" stroke-width="2.2" '
                f'stroke-linecap="round" opacity="0.92"{dash_attr}/>'
            )
            if not dashed:
                parts.append(
                    f'<path class="wf" d="{d}" fill="none" stroke="{t["wire_pulse"]}" '
                    f'stroke-width="2.1" stroke-linecap="round" opacity="0.86"/>'
                )
        else:
            dash_attr = ' stroke-dasharray="5 5"' if dashed else ""
            parts.append(
                f'<path d="{d}" fill="none" stroke="{t["wire_inactive"]}" stroke-width="1.3" '
                f'stroke-linecap="round" opacity="0.34"{dash_attr}/>'
            )

    # Floating Glass Node Cards Layer
    for n in NODES:
        nid = n["id"]
        nx, ny = n["x"], n["y"]
        nh = heights[nid]
        is_active = nid in f["active"]
        op = "1" if is_active else "0.34"

        parts.append(f'<g opacity="{op}">')

        # Base glass card
        parts.append(
            f'<rect x="{nx}" y="{ny}" width="{NODE_W}" height="{nh}" rx="13" '
            f'fill="{t["node_bg"]}" fill-opacity="{t["node_bg_op"]}" '
            f'stroke="{t["node_border"]}" stroke-width="1.5"/>'
        )

        # Animated emerald sequential step-pulse halo if node is in flow sequence
        if nid in seq:
            parts.append(
                f'<rect class="np-{nid}" x="{nx - 1}" y="{ny - 1}" width="{NODE_W + 2}" height="{nh + 2}" rx="14" '
                f'fill="none" stroke="{t["fresh"]}" stroke-width="2.4" filter="url(#nodeGlow)"/>'
            )

        # Header divider line
        parts.append(
            f'<line x1="{nx + 1}" y1="{ny + 29}" x2="{nx + NODE_W - 1}" y2="{ny + 29}" '
            f'stroke="{t["node_head_line"]}" stroke-width="1"/>'
        )

        # Kicker text
        kicker_col = t["heat"] if n["seam"] else t["plum_hi"]
        parts.append(
            f'<text x="{nx + 11}" y="{ny + 19}" fill="{kicker_col}" font-family="{mono}" '
            f'font-size="9.5" font-weight="700" letter-spacing="0.8">{esc(n["kicker"])}</text>'
        )

        # Right pill badge
        pk = n["pill_kind"]
        if pk == "open":
            p_bg, p_fg = t["pill_open_bg"], t["fresh"]
        elif pk == "plug":
            p_bg, p_fg = t["pill_plug_bg"], t["heat"]
        else:
            p_bg, p_fg = t["pill_out_bg"], t["plum_hi"]
        pw = max(36, int(round(len(n["pill"]) * 6.0)) + 14)
        px = nx + NODE_W - 10 - pw
        parts.append(f'<rect x="{px}" y="{ny + 7}" width="{pw}" height="16" rx="8" fill="{p_bg}"/>')
        parts.append(
            f'<text x="{px + pw/2:.1f}" y="{ny + 18}" text-anchor="middle" fill="{p_fg}" '
            f'font-family="{mono}" font-size="8.8" font-weight="700">{esc(n["pill"])}</text>'
        )

        # Node title
        parts.append(
            f'<text x="{nx + 11}" y="{ny + 48}" fill="{t["text"]}" font-family="{sans}" '
            f'font-size="13.5" font-weight="700">{esc(n["title"])}</text>'
        )

        # Wrapped mono chips
        rows = layout_chips(n["chips"])
        cy = ny + 56
        for row in rows:
            for ctxt, ckind, cx_off, cw in row:
                if ckind == "hot":
                    cbg, cbd, cfg = t["chip_hot_bg"], t["chip_hot_border"], t["heat"]
                elif ckind == "ok":
                    cbg, cbd, cfg = t["chip_ok_bg"], t["chip_ok_border"], t["fresh"]
                else:
                    cbg, cbd, cfg = t["chip_bg"], t["chip_border"], t["muted"]
                rx_pos = nx + 11 + cx_off
                parts.append(
                    f'<rect x="{rx_pos}" y="{cy}" width="{cw}" height="18" rx="5.5" '
                    f'fill="{cbg}" stroke="{cbd}" stroke-width="1"/>'
                )
                parts.append(
                    f'<text x="{rx_pos + cw/2:.1f}" y="{cy + 12.5}" text-anchor="middle" '
                    f'fill="{cfg}" font-family="{mono}" font-size="9.2">{esc(ctxt)}</text>'
                )
            cy += 23

        # Left / Right circular ports
        py = ny + nh / 2.0
        if n["in_port"]:
            parts.append(
                f'<circle cx="{nx}" cy="{py:.1f}" r="5.5" fill="{t["plum_hi"]}" '
                f'stroke="{t["port_ring"]}" stroke-width="2"/>'
            )
        if n["out_port"]:
            parts.append(
                f'<circle cx="{nx + NODE_W}" cy="{py:.1f}" r="5.5" fill="{t["heat"]}" '
                f'stroke="{t["port_ring"]}" stroke-width="2"/>'
            )

        parts.append("</g>")

    # Sleek Bottom HUD Bar (y=574..624)
    hud_y = H - 50
    parts.append(f'<rect x="0" y="{hud_y}" width="{W}" height="50" fill="{t["chrome"]}"/>')
    parts.append(f'<line x1="0" y1="{hud_y}" x2="{W}" y2="{hud_y}" stroke="{t["chrome_border"]}" stroke-width="1"/>')
    parts.append(f'<circle class="dp" cx="24" cy="{hud_y + 25}" r="4.5" fill="{t["fresh"]}"/>')
    parts.append(
        f'<text x="38" y="{hud_y + 29}" fill="{t["text"]}" font-family="{mono}" font-size="11.5">'
        f'$ {esc(f["cmd"])}</text>'
    )
    parts.append(
        f'<text x="{W - 20}" y="{hud_y + 29}" text-anchor="end" fill="{t["muted"]}" '
        f'font-family="{mono}" font-size="11">{esc(f["meta"])}</text>'
    )

    parts.append("</g>")
    # Crisp outer border frame
    parts.append(
        f'<rect x="1" y="1" width="{W - 2}" height="{H - 2}" rx="15" '
        f'fill="none" stroke="{t["chrome_border"]}" stroke-width="1.2"/>'
    )
    parts.append("</svg>\n")
    return "\n".join(parts)


def main():
    out_dir = sys.argv[1] if len(sys.argv) > 1 else os.path.dirname(os.path.abspath(__file__))
    os.makedirs(out_dir, exist_ok=True)
    count = 0
    for flow_id in FLOWS:
        for mode, suffix in [("dark", ""), ("light", "-light")]:
            svg = render_svg(flow_id, mode)
            # Validate XML well-formedness & GitHub safety
            ET.fromstring(svg)
            lower = svg.lower()
            for forbidden in ("<script", "<foreignobject", "onload=", "onclick=", "javascript:", "@import"):
                assert forbidden not in lower, f"forbidden token {forbidden} in {flow_id}{suffix}"
            path = os.path.join(out_dir, f"flow-{flow_id}{suffix}.svg")
            with open(path, "w", encoding="utf-8") as fh:
                fh.write(svg)
            count += 1
    print(f"generated {count} verified GitHub-safe animated SVGs in {out_dir}")


if __name__ == "__main__":
    main()
