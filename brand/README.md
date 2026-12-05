# Brand

## The name

The name is **TIDED**, in capitals, every time it appears in prose: headings, sentences, tables,
captions, the site, a talk, a commit subject. Never `Tided`, never `tided` in a sentence.

Lowercase `tided` is for what a computer reads, and only there: the command (`tided mcp`,
`tided status`), the file names (`tided.toml`, `tided.sock`), the Go module path, the repository
slug (`tided-io/tided`) and the domain (`tided.io`). In prose those are set in code spans, which
is also how the gate tells them apart.

`hack/brand.py` checks every tracked Markdown file and fails on a lowercase name in prose;
`hack/brand.py --fix` rewrites it. `hack/check.sh` runs the check before every commit.

## The mark

The hammerhead: `hammerhead.svg` is the source, `hammerhead-1024.png` the raster, `hammerhead-white-512.png`
the one-colour version for dark grounds, `favicon.ico` for the site.

## README modules

`brand/readme/` holds the self-hosted, GitHub-safe SVG header, navigation pills, feature panel,
and showcase cards rendered from `brand/readme/spec.json` using the `tided.io` dark plum and heat
palette with `hammerhead.svg` as the lockup mark.

## Icon motion

The [motion reference](motion/README.md) records the approved off, free, and subscribed
appearances, with runnable previews and the other wave concepts saved for future UX work.
