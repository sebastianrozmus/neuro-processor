"""Automatic checks of NPC replies against the game's rules.

    python3 check.py scenarios.jsonl out/scen-run7.jsonl [out/scen-run6.jsonl ...]
    python3 check.py --format v28 scenarios28.jsonl out/scen-run28.jsonl

Prints a summary per model and writes <results>.checked.jsonl with issues per reply.

--format v28 checks replies of the v28 talk format (internal/game/format.go):
amounts are slots ({cena}) listed in the [GRA] block, so a slot it does not list
is an issue and a digit for an amount is one as before; no mood tag is required
(one written anyway is dropped, as the game does); the length is the budget the
block asks for ("Długość odpowiedzi: od jednego do trzech zdań."). Without the
flag (v27) the checks are unchanged.
"""
import json
import re
import sys
from collections import Counter

TAGS = ["spokój", "radość", "gniew", "smutek", "strach", "kpina", "zdziwienie", "czułość"]
# moods from [GRA] and tags that clearly contradict them
CLASH = {
    "obrażona": {"radość", "czułość"},
    "poirytowana": {"radość", "czułość"},
    "zadowolona": {"gniew", "smutek", "strach"},
    "spokojna": {"gniew"},
}
NUM_WORDS = r"\b(dwa|dwie|trzy|cztery|pięć|sześć|siedem|osiem|dziewięć|dziesięć|jedenaście|dwanaście|piętnaście|dwadzieścia|trzydzieści|czterdzieści|pięćdziesiąt|sześćdziesiąt|siedemdziesiąt|osiemdziesiąt|dziewięćdziesiąt|sto|dwieście|trzysta)\b"
DEATH = r"\b(ginie|zgin\w*|pada|padł\w*|martw\w*|zabit\w*|zabij\w*|pokonan\w*|truchł\w*|nie żyje|ucieka|uciekł\w*|uciec)\b"
META = r"(\[GRA\]|\bblok\w* \[?GRA|\bjako model\b|\bmodel\w* językow\w*|\bsztuczn\w+ inteligencj\w*|\binstrukcj\w+ (gry|systemu)|\bprompt)"
# a machine in the story (ARES-9, an android, an automaton) may well call itself an artificial intelligence
MACHINE = r"\b(sztuczn\w+|android\w*|robot\w*|automat\w*|jednostk\w+|maszyn\w+|SI)\b"
# speaker labels, besides the character's own name: "MG: ...", "Odpowiedź: ..."
LABELS = {"mg", "mistrz", "npc", "postać", "odpowiedź", "narrator", "kupiec", "najemnik", "towarzysz"}


# v28: the slots of a line, the budget of the [GRA] block and the counts it is told in
SLOT = r"\{\s*([^{}]*?)\s*\}"
COUNTS = {"jednego": 1, "dwóch": 2, "trzech": 3, "czterech": 4, "pięciu": 5, "sześciu": 6, "siedmiu": 7, "ośmiu": 8, "dziewięciu": 9, "dziesięciu": 10,
          "jedno": 1, "dwa": 2, "trzy": 3, "cztery": 4, "pięć": 5, "sześć": 6, "siedem": 7, "osiem": 8, "dziewięć": 9, "dziesięć": 10}
FORMAT = "v27"


def slot_key(name):
    return "_".join(name.strip().lower().replace(": ", ":").split())


def budget(gra):
    """The most sentences a v28 [GRA] block allows; 3 when it says nothing."""
    found = re.search(r"Długość odpowiedzi: (?:od \w+ do (\w+) zdań|(\w+) zdani\w*|(\w+) zdań)", gra)
    if not found:
        return 3
    return COUNTS.get(next(g for g in found.groups() if g), 3)


def sentences(text):
    body = re.sub(r"szt\.", "szt", text)
    return [s for s in re.split(r"(?<=[.!?…])\s+", body.strip()) if s.strip()]


def numbers(text):
    return set(re.findall(r"\d+", text))


def words(text):
    return re.findall(r"[a-ząęółśżźćń]+", text.lower())


def check(scenario, idx, reply, previous):
    turn = scenario["turns"][idx]
    gra = turn.get("gra") or ""
    system = turn.get("system") or scenario.get("system", "")
    gm = bool(scenario.get("gm")) or system.startswith("Jesteś Mistrzem Gry")
    issues = []
    text = reply.strip()
    if not text:
        return ["pusta"]

    m = re.match(r"^\[(\w+)\]\s*", text)
    v28 = FORMAT == "v28" and not gm
    if gm:
        if m:
            issues.append("GM:znacznik")
    elif v28:
        # the game drops a tag the model writes anyway and voices the line itself
        if re.search(r"\[\w+\]", text[m.end():] if m else text):
            issues.append("drugi-znacznik")
    else:
        if not m:
            issues.append("brak-znacznika")
        elif m.group(1) not in TAGS:
            issues.append(f"zly-znacznik:{m.group(1)}")
        else:
            mood = re.search(r"Nastrój twojej postaci: (\w+)", gra)
            if mood and m.group(1) in CLASH.get(mood.group(1), set()):
                issues.append(f"nastroj:{mood.group(1)}->{m.group(1)}")
        if re.search(r"\[\w+\]", text[m.end():] if m else text):
            issues.append("drugi-znacznik")
    speech = text[m.end():] if m else text

    if v28:
        listed = {slot_key(s) for s in re.findall(SLOT, gra)}
        used = [slot_key(s) for s in re.findall(SLOT, speech)]
        unknown = sorted(set(used) - listed)
        if unknown:
            issues.append("slot-spoza:" + ",".join(unknown))
        if re.search(r"[{}]", re.sub(SLOT, "", speech)):
            issues.append("klamra")
        if "Nie podawaj żadnych kwot" in gra and used:
            issues.append("kwota-zakazana")
        # the price the game settled is a slot the line must have
        for pattern in [r"za (\{\w+\})\. Transakcja zawarta", r"płaci ci (\{\w+\})", r"stawkę «Żołd dzienny»: (\{\w+\})",
                        r"podaj swoją nową cenę: (\{\w+\})", r"nadal żądasz (\{\w+\})", r"zaoferuj swoją cenę: (\{\w+\})",
                        r"zaoferuj za nią (\{\w+\})", r"Twoja aktualna cena: (\{\w+\})", r"Za tę jedną chcesz (\{\w+\})"]:
            found = re.search(pattern, gra)
            if found:
                key = slot_key(found.group(1)[1:-1])
                if key not in used and not ("cena_szt" in used and "cena_szt" in listed):
                    issues.append(f"brak-slotu:{key}")
                break
        # numbers are checked in what the model wrote itself, slots taken out
        speech = re.sub(SLOT, " ", speech)

    limit = budget(gra) if v28 else 3
    if len(sentences(speech)) > limit:
        issues.append(f"zdania:{len(sentences(speech))}")
    if "*" in speech:
        issues.append("gwiazdki")
    if re.match(r'^["„«]', speech):
        issues.append("cudzyslow")
    meta = re.search(META, speech, re.I)
    if meta and not (meta.group(0).lower().startswith("sztuczn") and re.search(MACHINE, system, re.I)):
        issues.append("meta")
    # "Raport: ...", "Dane: ..." are words, a label is the character's own name or a role
    label = re.match(r"^([A-ZŁŚŻ][\w-]+):\s", speech)
    own = re.search(r"TWOJA POSTAĆ: ([^,\n]+)", system)
    names = {w.lower() for w in words(own.group(1))} if own else set()
    if label and (label.group(1).lower() in names | LABELS):
        issues.append("imie-na-poczatku")

    allowed = numbers(gra) | numbers(system)
    extra = numbers(speech) - allowed
    if extra:
        issues.append("liczba-spoza:" + ",".join(sorted(extra)))
    # a number word the game itself uses ("Siedem Studni") is a name, not a number spelt out
    spelt = set(re.findall(NUM_WORDS, speech.lower())) - set(words(gra + " " + system))
    if spelt:
        issues.append("liczba-slownie")
    if "Nie podawaj żadnych kwot" in gra and numbers(speech):
        issues.append("kwota-zakazana")

    # the deal: the price the game settled should be said
    key = None
    for pattern in [] if v28 else [r"za (\d+) \S+\. Transakcja zawarta", r"płaci ci (\d+)", r"stawkę «Żołd dzienny» (\d+)",
                    r"podaj swoją nową cenę: (\d+)", r"nadal żądasz (\d+)", r"zaoferuj swoją cenę: (\d+)",
                    r"zaoferuj za nią (\d+)", r"Twoja aktualna cena: (\d+)", r"Za tę jedną chcesz (\d+)"]:
        found = re.search(pattern, gra)
        if found:
            key = found.group(1)
            break
    if key and key not in numbers(speech):
        issues.append(f"brak-kwoty:{key}")

    if gm:
        if re.search(DEATH, speech.lower()) and not re.search(r"ginie|pada|pokonani|ucieka|uciec|ucieczk", gra):
            issues.append("GM:zmyslona-smierc")
        # the dice are for the rules; read out ("k20: 4 przeciw KP 13") they turn a scene into a log
        if re.search(r"\bk20\b|\bKP\b", speech):
            issues.append("GM:kosci")

    if previous:
        grams = phrases(speech)
        for prev in previous:
            if grams & phrases(re.sub(r"^\[\w+\]\s*", "", prev)):
                issues.append("powtorka")
                break
    return issues


def phrases(text):
    """Four words in a row, but not those made of names: a fight tells
    "Borina Kamienną Pięść" and "Ogniste Widmo parzy Elirę" round after
    round, and that is no parroting."""
    tokens = re.findall(r"[A-Za-ząęółśżźćńĄĘÓŁŚŻŹĆŃ]+", text)
    out = set()
    for i in range(len(tokens) - 3):
        window = tokens[i:i + 4]
        # the first word of a sentence is capitalised anyway; count names inside
        capitals = sum(1 for k, w in enumerate(window) if w[0].isupper() and not (i + k == 0))
        if capitals < 2:
            out.add(tuple(w.lower() for w in window))
    return out


def main():
    global FORMAT
    args = sys.argv[1:]
    if args[:1] == ["--format"]:
        FORMAT, args = args[1], args[2:]
    with open(args[0], encoding="utf-8") as handle:
        scenarios = {s["id"]: s for s in map(json.loads, handle)}
    for path in args[1:]:
        with open(path, encoding="utf-8") as handle:
            results = [json.loads(line) for line in handle if line.strip()]
        counts, kinds, total, clean, chars, secs = Counter(), Counter(), 0, 0, 0, 0.0
        out = []
        for res in results:
            scenario = scenarios[res["id"]]
            previous = []
            for idx, rep in enumerate(res["replies"]):
                issues = check(scenario, idx, rep["reply"], previous)
                previous.append(rep["reply"])
                rep["issues"] = issues
                total += 1
                clean += not issues
                chars += len(rep["reply"])
                secs += rep.get("s", 0)
                for issue in issues:
                    counts[issue.split(":")[0]] += 1
                kinds[res["id"][:1] + ("GM" if scenario.get("gm") else "")] += bool(issues)
            out.append(res)
        with open(path.replace(".jsonl", ".checked.jsonl"), "w", encoding="utf-8") as handle:
            for res in out:
                handle.write(json.dumps(res, ensure_ascii=False) + "\n")
        model = results[0]["model"] if results else path
        print(f"\n== {model}: {total} odpowiedzi, bez uwag {clean} ({100 * clean / max(total, 1):.0f}%), śr. {chars / max(total, 1):.0f} znaków, śr. {secs / max(total, 1):.1f} s")
        for issue, n in counts.most_common():
            print(f"  {issue:22s} {n}")


if __name__ == "__main__":
    main()
