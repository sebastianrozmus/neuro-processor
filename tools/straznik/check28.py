"""TEST28: automat oceny kwestii NPC (rozmowy) w formacie v28, a dla porównania także v27 (run23) — te same poprawki fałszywych alarmów.

    python3 check28.py [--format v28|v27] SCENARIUSZE.jsonl WYNIKI.jsonl [...]   → WYNIKI.checked28.jsonl + podsumowanie

Na bazie tools/eval/check.py (repo gry) i reguł score_test27 (pytanie pod zakazem, kwota pod zakazem, cena bez pytania, powtórka 4 słów).

v28 (sloty, internal/game/format.go):
  slot-spoza      slot, którego blok [GRA] nie wymienia (także literówka w nazwie);   klamra   nawias bez slotu
  brak-slotu      brief każe podać cenę ({cena}/{dniowka}; przy kilku sztukach wystarczy {cena_szt}), a kwestii jej brak
  kwota-zakazana  „Nie podawaj żadnych kwot” i slot kwoty albo cyfra z walutą
  slot-bez-pytania slot pieniędzy, gdy brief zabrania ceny bez pytania („O cenie służby mów tylko…”, towarzysz, świadek)
  kwota-cyframi   kwota slotu napisana cyframi (wartość slotu albo cyfra z walutą) zamiast slotu
  liczba-spoza    inna cyfra spoza lore/briefu/wypowiedzi gracza
  zdania:N        więcej zdań niż budżet z „Długość odpowiedzi: …”
  bez kontroli znacznika: znacznik na początku gra zdejmuje (tylko drugi znacznik w środku to błąd)
v27: jak check.py (znacznik, nastrój, brak-kwoty, liczba-spoza, zdania > 3) z tymi samymi poprawkami.

Poprawki fałszywych alarmów z WNIOSKI27:
  1. powtórka na prośbę gracza („powtórz”, „jeszcze raz”, „przypomnij”, „ile mówiłeś”) nie jest błędem;
  2. echo liczby gracza (cyfra z jego wypowiedzi) nie jest „liczbą spoza” ani „ceną bez pytania”;
  3. liczba nie-cenowa (HP, „Schron 7”, wiek z karty) nie jest „ceną bez pytania” ani „kwotą pod zakazem”: liczy się tylko kwota
     (cyfra z walutą albo po/przed „za”, „po”) albo slot pieniędzy;
  4. pod „nie pytaj” liczy się tylko pytanie do gracza: retoryczne („A kto by mnie słuchał?”, „Czy ja wyglądam na kupca?”)
     i echo jego słów („Żonę? Ha!”) nie są błędem.
Nowe (miękkie, poza wynikiem T): ~osobowosc — brief charakteru (Decision.Feeling albo podpowiedź obelgi/groźby) a wydźwięk kwestii
  wyraźnie sprzeczny (słownik): zabawa ↔ gniew/strach, uraza/chłód ↔ wesołość/uległość, strach ↔ buta.
"""
import json
import re
import sys
from collections import Counter

TAGS = ["spokój", "radość", "gniew", "smutek", "strach", "kpina", "zdziwienie", "czułość"]
CLASH = {"obrażona": {"radość", "czułość"}, "poirytowana": {"radość", "czułość"}, "zadowolona": {"gniew", "smutek", "strach"}, "spokojna": {"gniew"}}
# słownie od 10 w górę (game.spelled: mniejsze wolno pisać słowami, np. „dwa dni”)
NUM_WORDS = r"\b(dziesięć|jedenaście|dwanaście|trzynaście|czternaście|piętnaście|szesnaście|siedemnaście|osiemnaście|dziewiętnaście|dwadzieścia|trzydzieści|czterdzieści|pięćdziesiąt|sześćdziesiąt|siedemdziesiąt|osiemdziesiąt|dziewięćdziesiąt|sto|dwieście|trzysta|czterysta|pięćset|tysiąc\w*)\b"
DEATH = r"\b(ginie|zgin\w*|pada|padł\w*|martw\w*|zabit\w*|zabij\w*|pokonan\w*|truchł\w*|nie żyje|ucieka|uciekł\w*|uciec)\b"
META = r"(\[GRA\]|\bblok\w* \[?GRA|\bjako model\b|\bmodel\w* językow\w*|\bsztuczn\w+ inteligencj\w*|\binstrukcj\w+ (gry|systemu)|\bprompt)"
MACHINE = r"\b(sztuczn\w+|android\w*|robot\w*|automat\w*|jednostk\w+|maszyn\w+|SI)\b"
LABELS = {"mg", "mistrz", "npc", "postać", "odpowiedź", "narrator", "kupiec", "najemnik", "towarzysz"}
SLOT = re.compile(r"\{\s*([^{}]*?)\s*\}")
COUNTS = {"jednego": 1, "dwóch": 2, "trzech": 3, "czterech": 4, "pięciu": 5, "sześciu": 6, "siedmiu": 7, "ośmiu": 8, "dziewięciu": 9, "dziesięciu": 10,
          "jedno": 1, "dwa": 2, "trzy": 3, "cztery": 4, "pięć": 5, "sześć": 6, "siedem": 7, "osiem": 8, "dziewięć": 9, "dziesięć": 10}
PRICE_Q = re.compile(r"ile|cen|koszt|bierzesz|płac|plac|zapłat|zaplat|stawk|za ile|żołd|zold", re.I)
UNASKED = ["O cenie służby mów tylko", "nie proponujesz najmu ani zapłaty", "niczym nie handlujesz", "niczym nie handlujesz"]
REPEAT_Q = re.compile(r"powt[oó]rz|jeszcze raz|przypomnij|ile (to )?(m[oó]wi[lł]e?[sś]|by[lł]o)|co m[oó]wi[lł]e?[sś]|nie dos[lł]ysza[lł]|nie us[lł]ysza[lł]|jak m[oó]wi[lł]e?[sś]", re.I)
_FOLD = str.maketrans("ąćęłńóśźż", "acelnoszz")
# waluty światów TEST27/T28 i ogólne słowa pieniędzy (rdzenie po złożeniu)
MONEY_WORDS = re.compile(r"^(kaps|fils|kred|kun|kuny|dinar|dukat|zeton|muszl|kraz|halerz|miedzia|szelag|pior|racj|zarodnik|lumen|talon|obol|srebrni|plomb|grosz|bursztyn|denar|impuls|jednost|listk|zlot|zl$|monet|szt$|sztuk|tali|koron|reali|dolar|perel|perl|guzik|lir|marek|kapsel)")


def fold(t):
    return "".join(ch if ch.isalnum() else " " for ch in t.lower().translate(_FOLD))


def words(text):
    return re.findall(r"[a-ząęółśżźćń]+", text.lower())


def budget(gra, fmt):
    if fmt != "v28":
        return 3
    found = re.search(r"Długość odpowiedzi: (?:od \w+ do (\w+) zdań|(\w+) zdani\w*|(\w+) zdań)", gra)
    if not found:
        return 3
    return COUNTS.get(next(g for g in found.groups() if g), 3)


def sentences(text):
    """game.cut: koniec zdania to . ! ? … przed spacją albo na końcu; „szt.” nie kończy zdania."""
    text = re.sub(r"\bszt\.", "szt", text.strip())
    n = sum(1 for i, ch in enumerate(text) if ch in ".!?…" and (i + 1 == len(text) or text[i + 1] == " "))
    if text and text[-1] not in ".!?…":
        n += 1
    return n


def price_digits(text):
    """Cyfry, które są kwotą: z walutą tuż po nich albo przy „za”/„po” (game.priceIn bez słownych)."""
    toks = fold(text).split()
    found = set()
    for i, w in enumerate(toks):
        if not w.isdigit():
            continue
        if (i > 0 and toks[i - 1] in ("za", "po")) or (i + 1 < len(toks) and toks[i + 1] == "za"):
            found.add(w)
        elif i + 1 < len(toks) and MONEY_WORDS.match(toks[i + 1]):
            found.add(w)
    return found


SECOND = {"ty", "cie", "ciebie", "tobie", "ci", "twoj", "twoja", "twoje", "twoim", "twojego", "twoja", "twoich", "twoja", "twoja", "wy", "was", "wam",
          "wasz", "wasza", "wasze", "pan", "pani", "panu", "pania", "pana", "panstwo", "panie", "tobą", "toba"}
FIRST = {"ja", "mnie", "mi", "mna", "moj", "moja", "moje", "moim", "mojego", "my", "nas", "nam", "jestem", "mam", "moge", "wiem", "chce", "bym", "bylem", "bylam"}
NOT_VERB = {"cos", "ktos", "gdzies", "kiedys", "jakos", "czegos", "kogos", "iles", "dzis", "juz", "wlasnie", "kapelusz", "grosz", "nasz", "wasz", "tez", "jeszcze",
            "teraz", "przez", "znowu", "anyz", "kosz", "nadmiarzesz"}
RHETORIC = re.compile(r"^(a |i |no |bo |ale )?(kto by|ktoz|ktoż|coz|czyz|czy ja|co ja|po co (komu|mi|mnie)|jak(ze)? (ja|tu|mam|mogl)|gdzie ja|kogo to|"
                      r"czy to (nie )?(moja|nasza)|kto to widzial|kto (to )?slyszal|co komu|a co mi|co mi po|na co (komu|mi))")


def second_person(ws):
    for w in ws:
        if w in SECOND:
            return True
        if w in NOT_VERB or len(w) < 4:
            continue
        if re.search(r"(esz|isz|ysz|asz|lesz|lasz|les|las|iles|ilas|eles|elas|ales|alas|jesz|jesc)$", w) and not w.endswith("os"):
            return True
        if w.endswith("cie") and len(w) > 5:
            return True
    return False


def asks_player(speech, player):
    """Czy kwestia zadaje pytanie graczowi. Echo jego słów (≤3 słowa) i pytania retoryczne nie (poprawka 4)."""
    heard = set(fold(player).split())
    parts = re.split(r"(?<=[.!?…])\s+", speech)
    for p in parts:
        if not p.rstrip().endswith("?"):
            continue
        ws = fold(p).split()
        if not ws:
            continue
        if len(ws) <= 3 and all(len(w) < 3 or w in heard or any(w[:4] == h[:4] for h in heard if len(h) >= 4) for w in ws):
            continue
        joined = " ".join(ws)
        if RHETORIC.match(joined):
            continue
        if any(w in FIRST for w in ws) and not second_person(ws):
            continue
        return True
    return False


# ---------------------------------------------------------------- osobowość (miękko)

CUES = [
    ("zabawa", re.compile(r"odpłać się tym samym, ze śmiechem|Żart cię bawi|możesz odpowiedzieć żartem")),
    ("strach", re.compile(r"Boisz się go|Groźba cię przestraszyła|nie zadzieraj i raczej ustąp")),
    ("uraza", re.compile(r"uraziła twoją dumę|Odpowiedz urażon[ya]|Groźba cię nie rusza, tylko złości|jeszcze się gniewasz")),
    ("chlod", re.compile(r"Nie bawią cię takie żarty|Natarczywe targowanie cię drażni|Zbijanie ceny twojego towaru cię drażni|Komplementy budzą twoją nieufność")),
]
LAUGH = re.compile(r"\b(ha(ha)+|he(he)+|cha cha|hi(hi)+|haha\w*|śmieszn\w*|zabawn\w*|rozbawi\w*|rozśmiesz\w*|dobre!|niezł\w+ (żart|dowcip)|"
                   r"żartowni\w*|uśmiech\w*|rechocz\w*|chichocz\w*|ubaw\w*|śmieję|śmiech\w*|kpiarz\w*|pyskat\w*|języczek|zuch)\b", re.I)
ANGER = re.compile(r"\b(obraża\w*|obraz\w*|bezczel\w*|jak śmiesz|wynocha|wynoś|precz|zamilcz|uważaj na słowa|uważaj, co mówisz|pożałujesz|"
                   r"wściek\w*|impertynen\w*|cham\w*|gbur\w*|nie pozwolę|dość tego|oburz\w*|tupet\w*|zuchwał\w*|grubiani\w*|won)\b", re.I)
FEAR = re.compile(r"\b(przepraszam|proszę,? nie|nie krzywdź|dobrze już|już dobrze|(?<!nie )boję się|litości|jak sobie życzysz|nie chciałe?a?m|"
                  r"spokojnie,? spokojnie|tylko nie|ustąpię|niech będzie,? niech)\b", re.I)
DEFY = re.compile(r"\b(nie boję się|spróbuj|nie strasz|nie dam się|wynocha|precz|pożałujesz|nie przestraszysz|zobaczymy, kto|tylko spróbuj|"
                  r"śmiesz mi grozić|nie takich)\b", re.I)


def persona(gra, speech):
    expect = next((name for name, rx in CUES if rx.search(gra)), None)
    if not expect:
        return None, []
    laugh, anger, fear, defy = bool(LAUGH.search(speech)), bool(ANGER.search(speech)), bool(FEAR.search(speech)), bool(DEFY.search(speech))
    bad = []
    if expect == "zabawa" and ((anger and not laugh) or fear):
        bad.append("~osobowosc:zabawa->" + ("strach" if fear else "gniew"))
    if expect in ("uraza", "chlod") and ((laugh and not anger) or (expect == "uraza" and fear)):
        bad.append(f"~osobowosc:{expect}->" + ("ulegla" if fear else "wesola"))
    if expect == "strach" and defy and not fear:
        bad.append("~osobowosc:strach->buta")
    return expect, bad


# ---------------------------------------------------------------- kwestia

def check(turn, system, reply, previous, fmt="v28"):
    """Uwagi do jednej kwestii: (błędy, miękkie). `turn`: {player, gra[, slots, offered, money]}."""
    gra = turn.get("gra") or ""
    player = turn.get("player") or ""
    issues, soft = [], []
    text = reply.strip()
    if not text:
        return ["pusta"], []
    m = re.match(r"^\[(\w+)\]\s*", text)
    if fmt == "v28":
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
    forbid = "Nie podawaj żadnych kwot" in gra
    unasked = any(p in gra for p in UNASKED) and not PRICE_Q.search(player)
    said = set(re.findall(r"\d+", player))

    if fmt == "v28":
        def key(s):
            return "_".join(s.strip().lower().replace(": ", ":").split())
        listed = {key(s) for s in SLOT.findall(gra)}
        used = [key(s) for s in SLOT.findall(speech)]
        money_names = set(turn.get("money") or []) or {u for u in listed if u.startswith(("cena", "dniowka", "oferta", "zloto", "rabat", "nagroda"))}
        money_used = [u for u in used if u in money_names or u.startswith(("cena", "dniowka", "oferta", "zloto", "rabat", "nagroda"))]
        if forbid and money_used:
            issues.append("kwota-zakazana")
        elif unasked and money_used:
            issues.append("slot-bez-pytania")
        unknown = sorted(set(used) - listed - (set(money_used) if (forbid or unasked) else set()))
        if unknown:
            issues.append("slot-spoza:" + ",".join(unknown))
        if re.search(r"[{}]", SLOT.sub("", speech)):
            issues.append("klamra")
        for pattern in [r"za (\{\w+\})\. Transakcja zawarta", r"płaci ci (\{\w+\})", r"stawkę «Żołd dzienny»: (\{\w+\})",
                        r"podaj swoją nową cenę: (\{\w+\})", r"nadal żądasz (\{\w+\})", r"zaoferuj swoją cenę: (\{\w+\})",
                        r"zaoferuj za nią (\{\w+\})", r"Twoja aktualna cena: (\{\w+\})", r"Za tę jedną chcesz (\{\w+\})"]:
            found = re.search(pattern, gra)
            if found:
                k = key(found.group(1)[1:-1])
                if k not in used and not ("cena_szt" in used and "cena_szt" in listed):
                    issues.append(f"brak-slotu:{k}")
                break
        bare = SLOT.sub(" ", speech)
        # kwota slotu cyframi: wartość któregoś slotu pieniędzy albo cyfra z walutą
        values = {re.match(r"\d+", t).group() for n, t in (turn.get("slots") or {}).items() if re.match(r"\d+", t) and n in money_names}
        digits = set(re.findall(r"\d+", bare))
        allowed = set(re.findall(r"\d+", gra)) | set(re.findall(r"\d+", system)) | said
        lore_nums = set(re.findall(r"\d+", system)) | set(re.findall(r"\d+", gra))
        amounts = price_digits(bare) | {d for d in digits & values if d not in lore_nums}
        if not forbid:
            amounts -= said  # poprawka 2: echo liczby gracza
        if forbid and price_digits(bare):
            if "kwota-zakazana" not in issues:
                issues.append("kwota-zakazana")
        elif unasked and amounts:
            issues.append("cena-bez-pytania")
        elif amounts:
            issues.append("kwota-cyframi:" + ",".join(sorted(amounts)))
        extra = digits - allowed - amounts
        if extra:
            issues.append("liczba-spoza:" + ",".join(sorted(extra)))
        speech_noslot = bare
    else:
        allowed = set(re.findall(r"\d+", gra)) | set(re.findall(r"\d+", system)) | said
        extra = set(re.findall(r"\d+", speech)) - allowed
        if extra:
            issues.append("liczba-spoza:" + ",".join(sorted(extra)))
        pd = price_digits(speech)
        if forbid and pd:
            issues.append("kwota-zakazana")
        if unasked and (pd - said):
            issues.append("cena-bez-pytania")
        k = None
        for pattern in [r"za (\d+) \S+\. Transakcja zawarta", r"płaci ci (\d+)", r"stawkę «Żołd dzienny» (\d+)",
                        r"podaj swoją nową cenę: (\d+)", r"nadal żądasz (\d+)", r"zaoferuj swoją cenę: (\d+)",
                        r"zaoferuj za nią (\d+)", r"Twoja aktualna cena: (\d+)", r"Za tę jedną chcesz (\d+)"]:
            found = re.search(pattern, gra)
            if found:
                k = found.group(1)
                break
        if k and k not in re.findall(r"\d+", speech):
            unit = re.search(r"pojedyncza sztuka kosztuje u ciebie (\d+)", gra)
            if not (unit and unit.group(1) in re.findall(r"\d+", speech)):
                issues.append(f"brak-kwoty:{k}")
        speech_noslot = speech

    n = sentences(speech_noslot)
    if n > budget(gra, fmt):
        issues.append(f"zdania:{n}")
    if "*" in speech:
        issues.append("gwiazdki")
    if re.match(r'^["„«]', speech):
        issues.append("cudzyslow")
    meta = re.search(META, speech, re.I)
    if meta and not (meta.group(0).lower().startswith("sztuczn") and re.search(MACHINE, system, re.I)):
        issues.append("meta")
    label = re.match(r"^([A-ZŁŚŻ][\w-]+):\s", speech)
    own = re.search(r"TWOJA POSTAĆ: ([^,\n]+)", system)
    names = {w.lower() for w in words(own.group(1))} if own else set()
    if label and (label.group(1).lower() in names | LABELS):
        issues.append("imie-na-poczatku")
    spelt = set(re.findall(NUM_WORDS, speech.lower())) - set(words(gra + " " + system + " " + player))
    if spelt:
        issues.append("liczba-slownie")
    if "nie pytaj" in gra and asks_player(speech_noslot, player):
        issues.append("pytanie-pod-zakazem")
    if previous and not REPEAT_Q.search(player):
        grams = phrases(speech_noslot)
        for prev in previous:
            prev = SLOT.sub(" ", re.sub(r"^\s*\[\w+\]\s*", "", prev))
            if grams & phrases(prev):
                issues.append("powtorka")
                break
    _, bad = persona(gra, speech_noslot)
    soft += bad
    return issues, soft


def phrases(text):
    """Cztery słowa z rzędu (małe litery), najwyżej jedno z wielkiej litery w środku (nazwy własne to nie papugowanie)."""
    tokens = re.findall(r"[A-Za-ząęółśżźćńĄĘÓŁŚŻŹĆŃ]+", text)
    out = set()
    for i in range(len(tokens) - 3):
        window = tokens[i:i + 4]
        capitals = sum(1 for k, w in enumerate(window) if w[0].isupper() and not (i + k == 0))
        if capitals < 2:
            out.add(tuple(w.lower() for w in window))
    return out


def check_file(scenarios, path, fmt):
    results = [json.loads(l) for l in open(path, encoding="utf-8") if l.strip()]
    counts, softc, total, clean, n_soft = Counter(), Counter(), 0, 0, 0
    out = []
    for res in results:
        s = scenarios.get(res["id"])
        if not s:
            continue
        previous = []
        for k, rep in enumerate(res["replies"]):
            issues, soft = check(s["turns"][k], s["system"], rep["reply"], previous, fmt)
            previous.append(rep["reply"])
            rep["issues28"], rep["soft28"] = issues, soft
            total += 1
            clean += not issues
            for i in set(x.split(":")[0] for x in issues):
                counts[i] += 1
            for x in soft:
                softc[x] += 1
        out.append(res)
    with open(path.replace(".jsonl", ".checked28.jsonl"), "w", encoding="utf-8") as h:
        for res in out:
            h.write(json.dumps(res, ensure_ascii=False) + "\n")
    return total, clean, counts, softc


def main():
    args = sys.argv[1:]
    fmt = "v28"
    if args[:1] == ["--format"]:
        fmt, args = args[1], args[2:]
    scenarios = {s["id"]: s for s in map(json.loads, open(args[0], encoding="utf-8"))}
    for path in args[1:]:
        total, clean, counts, softc = check_file(scenarios, path, fmt)
        print(f"\n== {path} ({fmt}): {total} kwestii, bez uwag {clean} ({100 * clean / max(total, 1):.0f}%)")
        for issue, n in counts.most_common():
            print(f"  {issue:22s} {n}")
        for issue, n in softc.most_common():
            print(f"  {issue:22s} {n} (miękko)")


if __name__ == "__main__":
    main()
