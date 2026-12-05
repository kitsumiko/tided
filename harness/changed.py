#!/usr/bin/env python3
"""The changed-since test: which of these sources changed since a moment, and which did not.

This is the question only a keeper answers, because it needs two fetches and the state between
them. No memory file holds the past and no live page says what it used to say.

  python3 harness/changed.py snapshot --label mon       fetch every source, store text + hash under the label
  python3 harness/changed.py truth --since mon           fetch again, say per source: changed or same since mon
  python3 harness/changed.py check --since mon --answer "..."   grade an answer against that truth

Snapshots live in harness/results/snapshots/<label>/ (ignored by git). The truth is a JSON object
{source_id: "changed" | "same"}, with the byte counts and hashes behind it. An answer is graded per
source: it is right on a source when it names the source and says changed or same correctly, wrong
when it says the other, and missing when it does not mention the source. The harness arm that asks a
model this question lands with M0; this script is the truth it will be graded against.

Sources come from usecases/tasks.json (the same eight) unless --tasks points elsewhere. With
--manifest tided.toml each source takes the shape its module declares, and the comparison is on the
shaped text (what a module holds), not the raw bytes: a feed whose only change is its lastBuildDate
header is "same", because TIDED's feed shape never stored that header. Stdlib only.
"""
import argparse, datetime, hashlib, json, os, re, sys, urllib.request

HERE = os.path.dirname(os.path.abspath(__file__))
UA = "tided-harness/0.1 (+https://tided.io)"


def get(url, timeout=60):
    req = urllib.request.Request(url, headers={"User-Agent": UA, "Accept": "*/*"})
    with urllib.request.urlopen(req, timeout=timeout) as r:
        return r.read()


def render(body, shape):
    """Render a source the way TIDED's shapes do, so a hash of it matches what a module holds."""
    text = body.decode("utf-8", "replace")
    if shape == "feed":
        # entries as title / link / date / summary lines; the channel header (lastBuildDate) is not an entry
        items = re.findall(r"<(?:item|entry)\b.*?</(?:item|entry)>", text, re.S)
        out = []
        for it in items:
            t = re.search(r"<title[^>]*>(.*?)</title>", it, re.S)
            d = re.search(r"<(?:pubDate|updated|published|dc:date)[^>]*>(.*?)</", it, re.S)
            s_ = re.search(r"<(?:description|summary|content)[^>]*>(.*?)</", it, re.S)
            for m in (t, d, s_):
                if m:
                    v = m.group(1).replace("<![CDATA[", "").replace("]]>", "")
                    v = re.sub(r"<[^>]+>", " ", v)
                    out.append(v)
        return "\n".join(out)
    if shape == "json":
        try:
            return json.dumps(json.loads(text), indent=1)
        except Exception:
            return text
    return text


def shapes_from(manifest_path):
    """source URL -> shape, from a tided.toml."""
    toml = open(manifest_path).read()
    return {m.group(1): (m.group(2) or "raw") for m in re.finditer(
        r'source\s*=\s*"([^"]+)"(?:\s*schedule\s*=\s*"[^"]+")?(?:\s*shape\s*=\s*"([^"]+)")?', toml)}


def with_shapes(tasks, manifest_path):
    if not manifest_path:
        return tasks
    sh = shapes_from(manifest_path)
    return [dict(t, shape=sh.get(t["source"], t.get("shape", "raw"))) for t in tasks]


def snapshot(tasks, label):
    d = os.path.join(HERE, "results", "snapshots", label)
    os.makedirs(d, exist_ok=True)
    index = {"label": label, "taken_at": datetime.datetime.now(datetime.timezone.utc).isoformat(timespec="seconds"), "sources": {}}
    for t in tasks:
        body = get(t["source"])
        h = hashlib.sha256(body).hexdigest()
        shaped = render(body, t.get("shape", "raw"))
        hs = hashlib.sha256(shaped.encode()).hexdigest()
        open(os.path.join(d, t["id"] + ".body"), "wb").write(body)
        index["sources"][t["id"]] = {"source": t["source"], "bytes": len(body), "sha256": h,
                                     "shape": t.get("shape", "raw"), "shaped_sha256": hs}
        print(f"{t['id']}: {len(body)} bytes {h[:12]} shaped {hs[:12]}", file=sys.stderr)
    json.dump(index, open(os.path.join(d, "index.json"), "w"), indent=1)
    return index


def truth(tasks, since):
    d = os.path.join(HERE, "results", "snapshots", since)
    old = json.load(open(os.path.join(d, "index.json")))
    now = datetime.datetime.now(datetime.timezone.utc).isoformat(timespec="seconds")
    out = {"since": since, "since_at": old["taken_at"], "now_at": now, "sources": {}}
    for t in tasks:
        body = get(t["source"])
        h = hashlib.sha256(body).hexdigest()
        was = old["sources"].get(t["id"])
        # compare shaped text when the snapshot has it: that is what a module holds and what changed_since means
        shaped = was and was.get("shaped_sha256")
        hs = hashlib.sha256(render(body, (was or {}).get("shape", "raw")).encode()).hexdigest() if shaped else h
        then = shaped or (was and was["sha256"])
        state = "unknown" if not was else ("same" if hs == then else "changed")
        out["sources"][t["id"]] = {"state": state, "on": "shaped" if shaped else "raw", "bytes_then": was and was["bytes"],
                                   "bytes_now": len(body), "sha256_then": then and then[:12], "sha256_now": hs[:12],
                                   "raw_same": bool(was) and h == was["sha256"]}
    return out


def grade(tasks, tr, answer):
    a = answer.lower()
    rows = []
    for t in tasks:
        want = tr["sources"][t["id"]]["state"]
        # find the sentence or clause that names this source id or its short label
        hit = None
        for m in re.finditer(r"[^.;\n]*", a):
            seg = m.group(0)
            if t["id"] in seg or t.get("label", "\0").lower() in seg:
                hit = seg
                break
        if hit is None:
            rows.append({"id": t["id"], "want": want, "got": "missing", "right": False})
            continue
        said = "changed" if re.search(r"\bchanged|\bupdated|\bnew\b|\bdiffer", hit) else ("same" if re.search(r"\bsame\b|\bunchanged|\bno change|\bnot changed|\bstill\b", hit) else "unclear")
        rows.append({"id": t["id"], "want": want, "got": said, "right": said == want})
    return rows


def main():
    ap = argparse.ArgumentParser()
    ap.add_argument("cmd", choices=["snapshot", "truth", "check"])
    ap.add_argument("--label", default="")
    ap.add_argument("--since", default="")
    ap.add_argument("--answer", default="")
    ap.add_argument("--tasks", default=os.path.join(HERE, "usecases", "tasks.json"))
    ap.add_argument("--manifest", default="", help="a tided.toml; each source takes its module's shape")
    a = ap.parse_args()
    tasks = with_shapes(json.load(open(a.tasks)), a.manifest)
    if a.cmd == "snapshot":
        if not a.label:
            sys.exit("snapshot needs --label")
        print(json.dumps(snapshot(tasks, a.label)))
    elif a.cmd == "truth":
        if not a.since:
            sys.exit("truth needs --since <label>")
        print(json.dumps(truth(tasks, a.since)))
    else:
        if not a.since or not a.answer:
            sys.exit("check needs --since <label> and --answer")
        tr = truth(tasks, a.since)
        rows = grade(tasks, tr, a.answer)
        print(json.dumps({"truth": {k: v["state"] for k, v in tr["sources"].items()}, "rows": rows,
                          "right": sum(r["right"] for r in rows), "of": len(rows)}))


if __name__ == "__main__":
    main()
