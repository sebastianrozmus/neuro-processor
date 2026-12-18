"""T „po osłonach”: co z kwestii modelu zobaczy gracz po osłonach gry, obok T surowego (pierwsza próba, check28v3).
Audyt 2 (18.12.2026): fable.md P0 pkt 3–4, opus.md §3.1 / P2. Tylko CPU, tylko odczyt wyjść.

    python3 -B po_oslonach.py devt [--tools DIR] [--t27 PLIK] [--t28 PLIK] [--out PLIK.md] [ETYKIETA=ŚCIEŻKA[+ZASTĘPCZA]:FORMAT ...]

Bez ETYKIET liczy zestaw dev-T z audytu: run23 (v27), m40s20, m41s100, m41s100q5 (v28), ziarno 7.

Kolumny:
  T v3          T surowe: odsetek pierwszych prób z flagą check28v3 (jak rescore_v3 / score40).
  T (b)         to samo z jedną regułą kwot v27/v28: odpowiedź na pytanie gracza o cenę nie jest błędem (oslony.one_price_rule).
  T (b)+tidy    po naprawach gry bez ponowienia (tidy/tidy28: gwiazdki, „Imię:”, cudzysłowy, cięcie zdań v27).
  ponowienia    odsetek kwestii, które gra odrzuci i napisze drugi raz (twardy albo miękki powód silnika, w tym echo 4 słów
                silnika, którego sprawdzian może nie liczyć) — to są restarty głosu/strumienia, które widzi gracz.
    z tego twarde  ponowienia z powodem twardym (gdy druga próba też zawiedzie → kwestia zastępcza).
  widoczne błędy  odsetek kwestii, które gracz zobaczy z flagą: [dolna; górna] granica bez drugiej próby. Dolna: niełapane przez
                silnik (żadnego ponowienia, a flaga zostaje). Górna: + każde miękkie ponowienie nieudane (gra pokazuje ostatnią próbę).
  gotowce       kwestie zastępcze: [0; twarde ponowienia]. Gdy plik ma drugą próbę (run.py --po-oslonach), liczby są dokładne.

ŚCIEŻKA+ZASTĘPCZA: gdy plik nie ma drugiej próby, za drugą próbę bierze się kwestię tej samej tury z innego pliku (inne ziarno
tego samego modelu) — „ślepe ponowienie” bez korekty silnika, czyli szacunek ostrożny (korekta powinna pomagać).

Uwaga: odwzorowanie flag na powody silnika jest przybliżone (oslony.py); kwestia zastępcza w historii nieznana.
"""
import json
import os
import sys

sys.dont_write_bytecode = True
HERE = os.path.dirname(os.path.abspath(__file__))
sys.path.insert(0, HERE)
import oslony as O  # noqa: E402

TOOLS28 = "/mnt/d/neuro-train/run28/test28/tools"
T28 = "/mnt/d/neuro-train/run28/test28/data/T28-talk.jsonl"
T27 = "/mnt/d/neuro-train/run27/test27/data/T27-talk.jsonl"
DEFAULT = [
    ("run23", "/mnt/d/neuro-train/run28/dpo32/R36/devT/talk-run23-s7.jsonl", "v27"),
    ("m40s20", "/mnt/d/neuro-train/run40/devT/talk-m40s20-s7.jsonl", "v28"),
    ("m41s100", "/mnt/d/neuro-train/run41-gemma/eval/devT/talk-m41s100-s7.jsonl", "v28"),
    ("m41s100q5", "/mnt/d/neuro-train/run41-gemma/eval/devT/talk-m41s100q5-s7.jsonl", "v28"),
]
WINDOW = 12   # session.historyLimit: linie gracza i postaci


def jl(p):
    return [json.loads(l) for l in open(p, encoding="utf-8") if l.strip()] if os.path.exists(p) else []


def load_tools(path):
    sys.path.insert(0, path)
    import check28  # noqa: E402
    import check28v2  # noqa: E402
    import check28v3  # noqa: E402
    return check28, check28v2, check28v3


def window_replies(shown):
    """Kwestie postaci w oknie historii gry przed bieżącą turą (12 linii: gracz + postać)."""
    return shown[-(WINDOW // 2):]


def score(tag, path, fmt, scen, units_of, tools, proxy=None):
    check28, _, check28v3 = tools
    rows = {r["id"]: r for r in jl(path)}
    spare = {r["id"]: r for r in jl(proxy)} if proxy else {}
    c = {k: 0 for k in ("n", "T", "Tb", "Tbt", "retry", "retry_hard", "vis_lo", "vis_hi", "fall_hi", "has2", "vis2", "fall2", "clean2",
                        "echo_only", "price_q_lifted")}
    missing = 0
    for sid, s in scen.items():
        res = rows.get(sid)
        if not res or len(res.get("replies") or []) != len(s["turns"]):
            missing += 1
            continue
        units = units_of.get(s.get("world"), ())
        prev_raw, shown, tidied = [], [], []
        for k, rep in enumerate(res["replies"]):
            turn = s["turns"][k]
            player = turn.get("player") or ""
            reply = rep["reply"]
            issues, _ = check28v3.check(turn, s["system"], reply, prev_raw, fmt, units)
            ib = O.one_price_rule(issues, turn, player, fmt, check28)
            most = check28.budget(turn.get("gra") or "", "v28") if fmt == "v28" else 0
            shown_line = O.tidy(reply, s.get("speaker") or "", turn.get("gra") or "", fmt, most)
            # run.py --po-oslonach grał z historią kwestii pokazanych („final”); stare wyjścia — z pierwszych prób
            hist = shown if "final" in rep else tidied
            it, _ = check28v3.check(turn, s["system"], shown_line, hist, fmt, units)
            it = O.one_price_rule(it, turn, player, fmt, check28)
            echo = O.engine_echo(shown_line, window_replies(hist))
            hard, soft, missed = O.classify(it, turn, fmt, echo)
            c["n"] += 1
            c["T"] += bool(issues)
            c["Tb"] += bool(ib)
            c["Tbt"] += bool(it)
            c["price_q_lifted"] += bool(issues) and not ib
            retry = bool(hard or soft)
            c["retry"] += retry
            c["retry_hard"] += bool(hard)
            c["echo_only"] += soft == "echo" and not hard and not it
            if not retry:
                c["vis_lo"] += bool(it)
                c["vis_hi"] += bool(it)
            elif not hard:
                c["vis_hi"] += 1
            else:
                c["fall_hi"] += 1
            final = shown_line
            second = rep.get("retry")
            if second is None and sid in spare and len(spare[sid].get("replies") or []) == len(s["turns"]):
                second = spare[sid]["replies"][k]["reply"]
            if retry and second is not None:
                c["has2"] += 1
                line2 = O.tidy(second, s.get("speaker") or "", turn.get("gra") or "", fmt, most)
                i2, _ = check28v3.check(turn, s["system"], line2, hist, fmt, units)
                i2 = O.one_price_rule(i2, turn, player, fmt, check28)
                h2, s2, _ = O.classify(i2, turn, fmt, O.engine_echo(line2, window_replies(hist)))
                if not (h2 or s2):
                    c["clean2"] += not i2
                    c["vis2"] += bool(i2)
                    final = line2
                elif not hard and not h2:
                    c["vis2"] += 1
                    final = line2
                else:
                    c["fall2"] += 1
            prev_raw.append(reply)
            tidied.append(shown_line)
            shown.append(rep.get("final") or final)
    return c, missing


def pct(a, n):
    return 100.0 * a / n if n else float("nan")


def table(results):
    L = ["| model | n | T v3 % | T (b) % | T (b)+tidy % | ponowienia % (twarde) | widoczne błędy % [dolna; górna] | gotowce % [0; górna] "
         "| echo silnika bez flagi T | zdjęte regułą (b) |",
         "|---|---|---|---|---|---|---|---|---|---|"]
    for tag, (c, missing) in results:
        n = c["n"]
        if not n:
            L.append(f"| {tag} | brak ({missing} scen. niekompletnych) |" + " |" * 8)
            continue
        exact = ""
        if c["has2"]:
            exact = f" (druga próba w pliku: {c['has2']}; widoczne {pct(c['vis_lo'] + c['vis2'], n):.2f}, gotowce {pct(c['fall2'], n):.2f})"
        L.append(f"| {tag} | {n} | {pct(c['T'], n):.2f} | {pct(c['Tb'], n):.2f} | {pct(c['Tbt'], n):.2f} "
                 f"| {pct(c['retry'], n):.2f} ({pct(c['retry_hard'], n):.2f}) | [{pct(c['vis_lo'], n):.2f}; {pct(c['vis_hi'], n):.2f}] "
                 f"| [0; {pct(c['fall_hi'], n):.2f}]{exact} | {c['echo_only']} | {c['price_q_lifted']} |")
    return L


def cmd_devt(argv):
    tools_dir, out, t27, t28 = TOOLS28, None, T27, T28
    while argv[:1] and argv[0].startswith("--"):
        if argv[0] == "--tools":
            tools_dir, argv = argv[1], argv[2:]
        elif argv[0] == "--t27":
            t27, argv = argv[1], argv[2:]
        elif argv[0] == "--t28":
            t28, argv = argv[1], argv[2:]
        elif argv[0] == "--out":
            out, argv = argv[1], argv[2:]
        else:
            sys.exit(f"nieznana opcja {argv[0]}")
    tools = load_tools(tools_dir)
    sets = [(t, p, f, None) for t, p, f in DEFAULT]
    if argv:
        sets = []
        for a in argv:
            tag, _, rest = a.partition("=")
            path, _, fmt = rest.rpartition(":")
            path, _, proxy = path.partition("+")
            sets.append((tag, path, fmt or "v28", proxy or None))
    l28, l27 = jl(t28), jl(t27)
    units_of = tools[1].currency_map(l28, l27)
    results = []
    for tag, path, fmt, proxy in sets:
        if not os.path.exists(path):
            continue
        scen = {s["id"]: s for s in (l27 if fmt == "v27" else l28)}
        results.append((tag, score(tag, path, fmt, scen, units_of, tools, proxy)))
    L = table(results)
    print("\n".join(L))
    if out:
        with open(out, "w", encoding="utf-8", newline="\n") as h:
            h.write("\n".join(L) + "\n")


if __name__ == "__main__":
    cmd = sys.argv[1] if len(sys.argv) > 1 else "devt"
    if cmd == "devt":
        cmd_devt(sys.argv[2:])
    else:
        sys.exit(__doc__)
