"""Przebieg offline strażnika na zapisanych odpowiedziach (bez ponownego losowania): ile uwag usuwa sama naprawa
regułowa i co zmienia. Dane testowe czyta z podanych ścieżek, niczego z nich nie zapisuje do repo.

    python3 offline.py --out DIR TAG:FORMAT:SCENARIUSZE.jsonl:WYNIKI.jsonl [...] [--extra-scen T28.jsonl]

FORMAT: v28 albo v27. Waluty jak w kontroli testowej (currency_map ze wszystkich podanych scenariuszy); formy waluty
dla odmiany v27 z wartości slotów scenariuszy v28 tego samego świata (po 1 / 2–4 / 5+).
"""
import argparse
import json
import os
import random
import re
import sys
from collections import Counter, defaultdict

sys.path.insert(0, os.path.dirname(os.path.abspath(__file__)))
import check28v2 as V  # noqa: E402
import straznik as S  # noqa: E402


def jl(p):
    return [json.loads(l) for l in open(p, encoding="utf-8") if l.strip()]


def forms_map(scenario_lists):
    seen = defaultdict(lambda: defaultdict(Counter))
    for scen in scenario_lists:
        for s in scen:
            for t in s.get("turns", []):
                for name, v in (t.get("slots") or {}).items():
                    m = re.match(r"^(\d+)\s+([^\W\d_]+)$", v.strip())
                    if not m or not name.startswith(("cena", "dniowka", "oferta", "zloto")):
                        continue
                    n = int(m.group(1))
                    cls = "one" if n == 1 else ("few" if 2 <= n % 10 <= 4 and not 12 <= n % 100 <= 14 else "many")
                    seen[s.get("world")][cls][m.group(2)] += 1
    out = {}
    for w, c in seen.items():
        if c["few"] and c["many"]:
            few, many = c["few"].most_common(1)[0][0], c["many"].most_common(1)[0][0]
            one = c["one"].most_common(1)[0][0] if c["one"] else ""
            out[w] = [one, one, few, many]
    return out


def main():
    ap = argparse.ArgumentParser()
    ap.add_argument("runs", nargs="+")
    ap.add_argument("--out", required=True)
    ap.add_argument("--extra-scen", action="append", default=[])
    ap.add_argument("--sample", type=int, default=10)
    ap.add_argument("--seed", type=int, default=7)
    ap.add_argument("--trim", action="store_true", help="także cięcie nadmiarowych zdań (domyślnie wyłączone)")
    args = ap.parse_args()
    runs = [r.split(":", 3) for r in args.runs]
    scen_lists = {p: jl(p) for _t, _f, p, _r in runs}
    extra = [jl(p) for p in args.extra_scen]
    units_of = V.currency_map(*scen_lists.values(), *extra)
    forms_of = forms_map(list(scen_lists.values()) + extra)
    os.makedirs(args.out, exist_ok=True)
    report, repaired_all, agree_all = [], [], []
    for tag, fmt, scen_path, res_path in runs:
        scen = {s["id"]: s for s in scen_lists[scen_path]}
        before, after, n, fixed_lines, kinds = Counter(), Counter(), 0, 0, Counter()
        for r in jl(res_path):
            s = scen.get(r["id"])
            if not s:
                continue
            prev = []
            for k, rep in enumerate(r["replies"]):
                turn = s["turns"][k]
                units = units_of.get(s.get("world"), ())
                forms = forms_of.get(s.get("world")) if fmt == "v27" else None
                res = S.guard(turn, s["system"], rep["reply"], prev, fmt, units, forms=forms, mode="repair", trim=args.trim)
                prev.append(rep["reply"])     # historia jak w teście: to, co model napisał
                n += 1
                for i in set(x.split(":")[0] for x in res["before"]):
                    before[i] += 1
                for i in set(x.split(":")[0] for x in res["after"]):
                    after[i] += 1
                item = {"model": tag, "id": r["id"], "tura": k, "gracz": turn.get("player"), "przed": rep["reply"],
                        "po": res["text"], "zmiany": res["changes"], "uwagi_przed": res["before"], "uwagi_po": res["after"]}
                if res["repaired"]:
                    fixed_lines += 1
                    repaired_all.append(item)
                    for c in res["changes"]:
                        kinds[c.split(":")[0]] += 1
                if any(c.startswith("odmiana") for c in res["changes"]):
                    agree_all.append(item)
                    kinds["odmiana"] += sum(c.startswith("odmiana") for c in res["changes"])
        report.append((tag, fmt, n, before, after, fixed_lines, kinds))
    rnd = random.Random(args.seed)
    sample = rnd.sample(repaired_all, min(args.sample, len(repaired_all)))
    with open(os.path.join(args.out, "naprawione.jsonl"), "w", encoding="utf-8") as f:
        for x in repaired_all + [a for a in agree_all if a not in repaired_all]:
            f.write(json.dumps(x, ensure_ascii=False) + "\n")
    lines = []
    for tag, fmt, n, before, after, fixed_lines, kinds in report:
        lines.append(f"== {tag} ({fmt}): {n} kwestii, naprawionych {fixed_lines}; zmiany: {dict(kinds)}")
        for name in sorted(set(before) | set(after), key=lambda x: -before[x]):
            lines.append(f"  {name:22s} {before[name]:3d} -> {after[name]:3d}")
        lines.append(f"  {'RAZEM (uwag)':22s} {sum(before.values()):3d} -> {sum(after.values()):3d}")
    lines.append(f"\n== {len(sample)} losowych naprawionych (z {len(repaired_all)}):")
    for x in sample:
        lines.append(f"[{x['model']}] {x['uwagi_przed']} -> {x['uwagi_po']}\n  gracz: {x['gracz']}\n  przed: {x['przed']}\n"
                     f"  po:    {x['po']}\n  zmiany: {x['zmiany']}")
    lines.append(f"\n== odmiana po liczbie (v27): {len(agree_all)} kwestii")
    for x in agree_all:
        lines.append(f"[{x['model']}] {[c for c in x['zmiany'] if c.startswith('odmiana')]}\n  przed: {x['przed']}\n  po:    {x['po']}")
    out = "\n".join(lines)
    open(os.path.join(args.out, "raport.txt"), "w", encoding="utf-8").write(out + "\n")
    print(out)


if __name__ == "__main__":
    main()
