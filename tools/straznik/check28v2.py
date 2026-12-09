"""TEST28 v2: poprawiony automat oceny kwestii NPC (rozmowy), v28 i v27 (run23). Oryginał tools/check28.py zostaje bez zmian.

    python3 check28v2.py [--format v28|v27] SCENARIUSZE.jsonl WYNIKI.jsonl [...]   → podsumowanie (pliku .checked nie zapisuje)

Poprawki względem check28 (zaakceptowane po trzech audytach, audit/opus.md, fable.md, codex.md):
  1. Echo gracza i karta postaci.
     - meta: słowo meta, które gracz sam powiedział („Prompt? To chyba coś dla krawca”), nie jest wyjściem z roli.
     - liczba-slownie: jak gra (numbersOK + spelled): słowo liczbowe ≥10 w dowolnej formie (rdzenie gry: dziesi, dziest, nasci,
       nastu, nasto, tysia, tysie, sto, dwiescie…) przechodzi, gdy jego pierwsze 6 liter po złożeniu ogonków występuje w
       [GRA] + karcie/systemie + wypowiedzi gracza („osiemdziesiat” → „Osiemdziesiąt, powiadasz?”, „osiemdziesięcioletni” →
       „mam lat osiemdziesiąt”). Formy odmienione są teraz wykrywane („od siedemdziesięciu lat”).
     - liczba-spoza: cyfra, którą gracz albo karta podali słownie (echo „osiemdziesiat” → „80”, wiek „osiemdziesięcioletni” → „80 lat”).
     - pytanie-pod-zakazem: pytanie-echo do 5 słów, którego treściwe słowa to słowa gracza (forma wyrazu jak formOf gry albo
       ten sam 4-literowy początek), z wtrąceniem „powiadasz/mówisz” („Sapki?”, „Prożny, powiadasz?”), nie jest pytaniem.
  2. kwota-cyframi (v28) i cena-bez-pytania (v28): liczba obecna w [GRA] albo w karcie („rani jednego wroga za 10”) nie jest kwotą.
  3. Waluty ze świata scenariusza (jednostki z wartości slotów T28 i nagłówka „ceny za sztukę (…)” T27), dopasowanie formy
     wyrazu jak priceIn/formOf gry, zamiast stałej listy MONEY_WORDS. W v27 łapie np. „70 krajcarów” bez pytania.
  4. Reguła „przy przyjęciu najmu powtórz stawkę” (stawkę «Żołd dzienny» …) nie jest w [GRA] żadnej konwencji: nie liczy się do
     brak-slotu / brak-kwoty; zostaje miękka flaga ~stawka-najmu (tylko raport).
  5. Powtórka jak echo gry: 4 słowa z rzędu (po złożeniu ogonków), ciąg przerywa slot i kwota (cyfra + waluta), porównanie tylko z
     oknem historii gry (12 linii = 6 poprzednich kwestii NPC), bez czwórek obecnych w karcie/systemie lub bieżącym [GRA] (fakt,
     który gra każe powtórzyć), prośba o powtórkę rozszerzona („ile ty mówiłeś”, „zapomniałem”, „wyleciało”). Próg zostaje 4 słowa
     (tak jak gra odrzuca); 5 słów raportowane jako miękkie ~powtorka5.
  Nowe (twarde): suma-jednej-ceny — „razem/łącznie … {cena}” albo „razem … 95”, gdy [GRA] nie podaje kwoty łącznej (cena jednego
  przedmiotu podana jako suma kilku; audyt Opus 1.3).
Warstwy T: LAYER(issue) → "twarde" (kwoty, sloty, liczby), "powtorki", "styl" (zdania, pytanie, meta, znacznik, gwiazdki…).
"""
import json
import re
import sys
from collections import Counter, defaultdict
from functools import lru_cache

import check28 as C  # stałe i reguły bez zmian (TAGS, CLASH, META, MACHINE, persona, sentences, budget …)

HISTORY_LINES = 12          # run.py --history 12 = historyLimit gry (linie gracza + NPC)
PREV_REPLIES = HISTORY_LINES // 2
ECHO_N = 4                  # gra: echo() = echoN(…, 4)
KNOWN_PREFIX = 6            # gra: knownPrefix
MIN_STEM = 3
INFLECTIONS = {"", "a", "e", "i", "y", "o", "u", "ie", "ia", "iu", "io", "ii", "ach", "ami", "om", "ow", "owi", "owie", "em", "ej", "ego",
               "emu", "ym", "ymi", "ych", "iach", "iami", "iom", "iow", "iem", "iego", "iemu", "im", "imi", "ich", "iej"}
ALTERNATIONS = [("g", "dz"), ("k", "c"), ("ch", "sz"), ("r", "rz"), ("t", "c"), ("d", "dz"), ("st", "sc")]
SPELLED_STEMS = ("dziesi", "dziest", "nasci", "nastu", "nasto", "tysia", "tysie")
# jak spelledWords gry, bez „setki/setka” („setki razy” to nie liczba do zapisania cyframi)
SPELLED_WORDS = {"sto", "stu", "dwiescie", "dwustu", "trzysta", "trzystu", "czterysta", "czterystu",
                 "piecset", "szescset", "siedemset", "osiemset", "dziewiecset"}
UNITS = ["", "jeden", "dwa", "trzy", "cztery", "piec", "szesc", "siedem", "osiem", "dziewiec"]
TEENS = ["dziesiec", "jedenascie", "dwanascie", "trzynascie", "czternascie", "pietnascie", "szesnascie", "siedemnascie", "osiemnascie",
         "dziewietnascie"]
TENS = ["", "", "dwadziescia", "trzydziesci", "czterdziesci", "piecdziesiat", "szescdziesiat", "siedemdziesiat", "osiemdziesiat",
        "dziewiecdziesiat"]
HUNDREDS = ["", "sto", "dwiescie", "trzysta", "czterysta", "piecset", "szescset", "siedemset", "osiemset", "dziewiecset"]
FILLER = {"powiadasz", "mowisz", "mowi", "powiada", "mowicie", "powiadacie", "prawda", "tak", "tylko", "niby", "sie", "naprawde"}
REPEAT_Q = re.compile(r"powtorz|jeszcze raz|przypomn|ile (ty |pan |pani |to )*(mowil|bylo)|ile .{0,15}mowi|co (ty |pan |pani )?mowil|"
                      r"nie doslysz|nie uslysz|jak mowil|zapomnia|wylecial|nie zrozumia")
# „razem/łącznie/za oba … {cena}” w jednym zdaniu (bez „tym razem”, „razem z”); separatory bez końca zdania
_SUMW = r"(?<!tym )(?<!innym )(?<!następnym )(?<!pierwszym )(?<!drugim )(?<!każdym )(?<!jednym )\b(?:razem|łącznie|w sumie|za oba|za obie|za wszystko)\b"
_GAP = r"(?:[\s,:–-]+[^\W\d]+){0,5}?[\s,:–-]+"
SUM_SLOT = re.compile(_SUMW + _GAP + r"\{\s*cena[^{}]*\}|\{\s*cena[^{}]*\}[\s,]+(?:to\s+)?(?:razem(?! z\b)|łącznie|w sumie)\b", re.I)
SUM_DIGIT = re.compile(_SUMW + _GAP + r"(\d+)", re.I)
HARD = ("slot-spoza", "klamra", "brak-slotu", "brak-kwoty", "kwota-zakazana", "slot-bez-pytania", "cena-bez-pytania", "kwota-cyframi",
        "liczba-spoza", "liczba-slownie", "suma-jednej-ceny", "pusta")
HIRE_V28 = r"stawkę «Żołd dzienny»: (\{\w+\})"
HIRE_V27 = r"stawkę «Żołd dzienny» (\d+)"


def layer(issue):
    name = issue.split(":")[0]
    if name == "powtorka":
        return "powtorki"
    return "twarde" if name in HARD else "styl"


def fold(t):
    return C.fold(t)


# ---------------------------------------------------------------- formy wyrazów (port text.go gry)

def fleeting(word):
    if word.endswith("iec") and len(word) - 3 >= 2:
        base = word[:-3]
        return (base[:-1] if base.endswith("c") else base) + "c"
    if len(word) >= 4 and word[-2] == "e" and word[-1] not in "aeiouy":
        return word[:-2] + word[-1]
    return word


def _common(a, b):
    n = 0
    while n < min(len(a), len(b)) and a[n] == b[n]:
        n += 1
    return n


def _inflects(a, b):
    if a in INFLECTIONS and b in INFLECTIONS:
        return True
    for x, y in ALTERNATIONS:
        for p, q in ((x, y), (y, x)):
            if a.startswith(p) and b.startswith(q) and a[len(p):] in INFLECTIONS and b[len(q):] in INFLECTIONS:
                return True
    return False


def form_of(word, part):
    """gra: formOf — ten sam rdzeń (≥3 litery) z końcówkami fleksyjnymi, także z obocznością."""
    for w in (word, fleeting(word)):
        for p in (part, fleeting(part)):
            for same in range(_common(w, p), MIN_STEM - 1, -1):
                if _inflects(w[same:], p[same:]):
                    return True
    return False


# ---------------------------------------------------------------- waluty świata

def currency_map(*scenario_lists):
    """Świat → zbiór złożonych słów waluty: z wartości slotów T28 („94 filsy”) i nagłówka T27 „ceny za sztukę (filsów)”."""
    counts = defaultdict(Counter)
    for scen in scenario_lists:
        for s in scen:
            w = s.get("world")
            if not w:
                continue
            for t in s.get("turns", []):
                money = set(t.get("money") or [])
                for name, v in (t.get("slots") or {}).items():
                    if name not in money:
                        continue
                    m = re.match(r"^\d+\s+([^\W\d][^\d]*)$", v.strip())
                    if m:
                        counts[w][fold(m.group(1)).strip()] += 1
            for sysk in ("system", "system27"):
                for m in re.finditer(r"ceny za sztukę \(([^)]+)\)", s.get(sysk) or ""):
                    if m.group(1) != "sloty":
                        counts[w][fold(m.group(1)).strip()] += 3
    out = {}
    for w, c in counts.items():
        units = set()
        for phrase, n in c.items():
            if n >= 3 and not phrase.startswith(("sztuk", "z ")):
                units |= {x for x in phrase.split() if len(x) >= 3}
        out[w] = units
    return out


def is_unit(word, units):
    return any(form_of(word, u) for u in units)


def spelled(word):
    """gra: spelled — złożone słowo to liczba od 10 w górę w dowolnej formie."""
    return word in SPELLED_WORDS or word in TEENS or word in TENS[2:] or any(s in word for s in SPELLED_STEMS)


def number_words(n):
    """Liczba → słowa (złożone, mianownik), 0–9999."""
    n = int(n)
    out = []
    if n >= 1000:
        th = n // 1000
        out += ["tysiac"] if th == 1 else number_words(th) + ["tysiac"]
        n %= 1000
    if n >= 100:
        out.append(HUNDREDS[n // 100])
        n %= 100
    if 10 <= n < 20:
        out.append(TEENS[n - 10])
    else:
        if n >= 20:
            out.append(TENS[n // 10])
        if n % 10:
            out.append(UNITS[n % 10])
    return out


def spelled_known(digit, known):
    """Cyfra, którą gracz albo karta podali słownie (każde słowo: pierwsze 6 liter w złożonym tekście; ≥10)."""
    if not digit.isdigit() or int(digit) < 10 or len(digit) > 4:
        return False
    ws = number_words(digit)
    return bool(ws) and all(w[:KNOWN_PREFIX] in known for w in ws)


def price_digits(text, units):
    """Cyfry, które są kwotą: przy „za”/„po” albo z walutą świata w ciągu 2 słów (pomijając słowa liczb) — jak priceIn gry."""
    toks = fold(text).split()
    found = set()
    for i, w in enumerate(toks):
        if not w.isdigit():
            continue
        if (i > 0 and toks[i - 1] in ("za", "po")) or (i + 1 < len(toks) and toks[i + 1] == "za"):
            found.add(w)
            continue
        for j in range(i + 1, min(len(toks), i + 3)):
            if toks[j].isdigit() or spelled(toks[j]) or toks[j] in UNITS[1:]:
                continue
            if is_unit(toks[j], units):
                found.add(w)
            break
    return found


# ---------------------------------------------------------------- powtórka jak echo gry

TOKEN = re.compile(r"\{[^{}]*\}|\d+|[^\W\d_]+")


def pieces(text, units):
    """Ciągi słów przerwane slotem i kwotą (cyfra + do 2 słów waluty)."""
    text = re.sub(r"^\s*\[\w+\]\s*", "", text)
    out, cur, skip = [], [], 0
    for tok in TOKEN.findall(text):
        if tok.startswith("{") or tok.isdigit():
            if cur:
                out.append(cur)
            cur, skip = [], (2 if tok.isdigit() else 0)
            continue
        if skip and is_unit(fold(tok).strip(), units):
            skip -= 1
            continue
        skip = 0
        cur.append(tok)
    if cur:
        out.append(cur)
    return out


def grams(text, units, n=ECHO_N, names_rule=True):
    out, offset = set(), 0
    for words in pieces(text, units):
        for i in range(len(words) - n + 1):
            window = words[i:i + n]
            caps = sum(1 for k, w in enumerate(window) if offset + i + k > 0 and w[0].isupper())
            if not names_rule or caps < 2:
                out.add(" ".join(fold(w).strip() for w in window))
        offset += len(words)
    return out


# słowa funkcyjne (≥4 litery po złożeniu), które nie czynią frazy „własną” — reszta frazy decyduje, czy to fakt z karty/[GRA]
STOP = {"tylko", "jest", "wiem", "jestem", "bylo", "byla", "tego", "temu", "przez", "bardzo", "teraz", "jeszcze", "gdzie", "kiedy",
        "ktory", "ktora", "ktore", "ktorzy", "ktorym", "ktorej", "sobie", "siebie", "mnie", "ciebie", "tobie", "jego", "nich", "nimi",
        "oraz", "albo", "czyli", "wiec", "nawet", "zawsze", "nigdy", "potem", "przed", "jako", "jakby", "jakis", "tutaj", "mowia",
        "mowi", "slyszalem", "slyszalam", "wiecej", "moze", "mozna", "trzeba", "swoj", "swoja", "swoje", "moje", "moja", "twoj",
        "twoja", "nasz", "wasz", "miec", "mial", "miala", "masz", "gadaja", "podobno", "chyba", "tyle", "takze", "tylko", "lezy", "stoi"}
# fakty, o których bieżący [GRA] każe mówić (nie szablon polecenia: „o swojej broni, rzemiośle…”)
GRA_FACT = re.compile(r"(?:Słyszał\w* tylko tyle|Wiesz o tym tylko tyle|Opis|Możesz wpleść jedną rzecz, którą wiesz|Gracz (?:mówi|dopytuje|pyta) o)"
                      r":?\s*(.*?)(?=\s(?:Odpowiedz|Nastrój|Twoja aktualna|Kwoty|Jeśli nie pasuje|Długość|Opowiedz)\b|$)", re.S)


def gra_facts(gra):
    return " ".join(m.group(1) for m in GRA_FACT.finditer(gra))


@lru_cache(maxsize=4096)
def _lore_index(lore, units, n):
    words = frozenset(fold(lore).split())
    return frozenset(grams(lore, set(units), n, names_rule=False)), words


def _in_lore(word, lore_words):
    k = min(5, len(word))
    return any(word == w or w.startswith(word[:k]) and len(w) >= k or form_of(word, w) for w in lore_words if w[:2] == word[:2])


def from_lore(gram, lore_grams, gra_words):
    """Fraza skopiowana z karty/[GRA]: dosłownie (karta + [GRA]) albo — gdy bieżący [GRA] każe mówić o tym fakcie — każde słowo
    treściowe (≥4 litery, poza STOP) jest w bieżącym [GRA] („daleko na południowy wschód” przy „kierunek południowy wschód, daleko”)."""
    if gram in lore_grams:
        return True
    content = [w for w in gram.split() if len(w) >= 4 and w not in STOP]
    return bool(content) and all(_in_lore(w, gra_words) for w in content)


def repeated(speech, previous, player, lore, units, n=ECHO_N, gra=""):
    """Wspólne n-gramy z oknem historii, bez fraz z karty/[GRA]; prośba o powtórkę zwalnia."""
    if not previous or REPEAT_Q.search(fold(player)):
        return set()
    said = set()
    for prev in previous[-PREV_REPLIES:]:
        said |= grams(prev, units, n)
    shared = grams(speech, units, n) & said
    if not shared:
        return set()
    lore_grams, _ = _lore_index(lore, frozenset(units), n)
    _, gra_words = _lore_index(gra_facts(gra), frozenset(units), n)
    return {g for g in shared if not from_lore(g, lore_grams, gra_words)}


# ---------------------------------------------------------------- echo w pytaniu i meta

def echo_word(w, heard):
    return any(w == h or form_of(w, h) or (len(w) >= 4 and len(h) >= 4 and w[:4] == h[:4]) for h in heard)


def asks_player(speech, player):
    heard = [h for h in fold(player).split() if len(h) >= 3]
    for p in re.split(r"(?<=[.!?…])\s+", speech):
        if not p.rstrip().endswith("?"):
            continue
        ws = fold(p).split()
        if not ws:
            continue
        content = [w for w in ws if len(w) >= 3 and w not in FILLER]
        if len(ws) <= 5 and all(echo_word(w, heard) for w in content):
            continue
        if C.RHETORIC.match(" ".join(ws)):
            continue
        if any(w in C.FIRST for w in ws) and not C.second_person(ws):
            continue
        return True
    return False


def meta_issue(speech, system, player):
    m = re.search(C.META, speech, re.I)
    if not m:
        return False
    if m.group(0).lower().startswith("sztuczn") and re.search(C.MACHINE, system, re.I):
        return False
    hit = m.group(0)
    if "GRA" not in hit:  # [GRA] / „blok GRA” to zawsze wyciek; reszta może być echem gracza
        last = fold(hit).split()[-1]
        if any(echo_word(last, [h]) or last[:5] == h[:5] for h in fold(player).split() if len(h) >= 4):
            return False
    return True


def spelled_issue(speech, gra, system, player):
    known = fold(gra + " " + system + " " + player)
    return [w for w in fold(speech).split() if spelled(w) and w[:KNOWN_PREFIX] not in known]


# ---------------------------------------------------------------- kwestia

def check(turn, system, reply, previous, fmt="v28", units=None):
    """Uwagi do jednej kwestii: (błędy, miękkie). `units`: złożone słowa waluty świata (currency_map)."""
    gra = turn.get("gra") or ""
    player = turn.get("player") or ""
    units = set(units or ())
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
        elif m.group(1) not in C.TAGS:
            issues.append(f"zly-znacznik:{m.group(1)}")
        else:
            mood = re.search(r"Nastrój twojej postaci: (\w+)", gra)
            if mood and m.group(1) in C.CLASH.get(mood.group(1), set()):
                issues.append(f"nastroj:{mood.group(1)}->{m.group(1)}")
        if re.search(r"\[\w+\]", text[m.end():] if m else text):
            issues.append("drugi-znacznik")
    speech = text[m.end():] if m else text
    forbid = "Nie podawaj żadnych kwot" in gra
    unasked = any(p in gra for p in C.UNASKED) and not C.PRICE_Q.search(player)
    said = set(re.findall(r"\d+", player))
    lore_nums = set(re.findall(r"\d+", system)) | set(re.findall(r"\d+", gra))
    known = fold(gra + " " + system + " " + player)
    total_in_gra = bool(re.search(r"razem \(\{sztuki\}\)|wszystkich sztuk razem|\{sztuki\}|\{cena_szt\}", gra))

    if fmt == "v28":
        def key(s):
            return "_".join(s.strip().lower().replace(": ", ":").split())
        listed = {key(s) for s in C.SLOT.findall(gra)}
        used = [key(s) for s in C.SLOT.findall(speech)]
        prefixes = ("cena", "dniowka", "oferta", "zloto", "rabat", "nagroda")
        money_names = set(turn.get("money") or []) or {u for u in listed if u.startswith(prefixes)}
        money_used = [u for u in used if u in money_names or u.startswith(prefixes)]
        if forbid and money_used:
            issues.append("kwota-zakazana")
        elif unasked and money_used:
            issues.append("slot-bez-pytania")
        unknown = sorted(set(used) - listed - (set(money_used) if (forbid or unasked) else set()))
        if unknown:
            issues.append("slot-spoza:" + ",".join(unknown))
        if re.search(r"[{}]", C.SLOT.sub("", speech)):
            issues.append("klamra")
        for pattern in [r"za (\{\w+\})\. Transakcja zawarta", r"płaci ci (\{\w+\})",
                        r"podaj swoją nową cenę: (\{\w+\})", r"nadal żądasz (\{\w+\})", r"zaoferuj swoją cenę: (\{\w+\})",
                        r"zaoferuj za nią (\{\w+\})", r"Twoja aktualna cena: (\{\w+\})", r"Za tę jedną chcesz (\{\w+\})"]:
            found = re.search(pattern, gra)
            if found:
                k = key(found.group(1)[1:-1])
                if k not in used and not ("cena_szt" in used and "cena_szt" in listed):
                    issues.append(f"brak-slotu:{k}")
                break
        hire = re.search(HIRE_V28, gra)
        if hire and key(hire.group(1)[1:-1]) not in used:
            soft.append("~stawka-najmu")
        if not total_in_gra and SUM_SLOT.search(speech):
            issues.append("suma-jednej-ceny")
        bare = C.SLOT.sub(" ", speech)
        values = {re.match(r"\d+", t).group() for n, t in (turn.get("slots") or {}).items() if re.match(r"\d+", t) and n in money_names}
        digits = set(re.findall(r"\d+", bare))
        allowed = lore_nums | said
        pd = price_digits(bare, units)
        amounts = (pd - lore_nums) | {d for d in digits & values if d not in lore_nums}  # poprawka 2: liczby z [GRA]/karty
        if not forbid:
            amounts -= said
        if forbid and pd:
            if "kwota-zakazana" not in issues:
                issues.append("kwota-zakazana")
        elif unasked and amounts:
            issues.append("cena-bez-pytania")
        elif amounts:
            issues.append("kwota-cyframi:" + ",".join(sorted(amounts)))
        extra = {d for d in digits - allowed - amounts if not spelled_known(d, known)}
        if extra:
            issues.append("liczba-spoza:" + ",".join(sorted(extra)))
    else:
        allowed = lore_nums | said
        digits = set(re.findall(r"\d+", speech))
        extra = {d for d in digits - allowed if not spelled_known(d, known)}
        if extra:
            issues.append("liczba-spoza:" + ",".join(sorted(extra)))
        pd = price_digits(speech, units)
        if forbid and pd:
            issues.append("kwota-zakazana")
        if unasked and (pd - said):
            issues.append("cena-bez-pytania")
        k = None
        for pattern in [r"za (\d+) \S+(?: \S+)?\. Transakcja zawarta", r"płaci ci (\d+)",
                        r"podaj swoją nową cenę: (\d+)", r"nadal żądasz (\d+)", r"zaoferuj swoją cenę: (\d+)",
                        r"zaoferuj za nią (\d+)", r"Twoja aktualna cena: (\d+)", r"Za tę jedną chcesz (\d+)"]:
            found = re.search(pattern, gra)
            if found:
                k = found.group(1)
                break
        if k and k not in digits:
            unit = re.search(r"pojedyncza sztuka kosztuje u ciebie (\d+)", gra)
            if not (unit and unit.group(1) in digits):
                issues.append(f"brak-kwoty:{k}")
        hire = re.search(HIRE_V27, gra)
        if hire and hire.group(1) not in digits:
            soft.append("~stawka-najmu")
        sm = SUM_DIGIT.search(speech)
        if sm and not total_in_gra and sm.group(1) in allowed and not re.search(r"(?i)razem|łącznie|w sumie", gra):
            issues.append("suma-jednej-ceny")
        bare = speech

    n = C.sentences(bare)
    if n > C.budget(gra, fmt):
        issues.append(f"zdania:{n}")
    if "*" in speech:
        issues.append("gwiazdki")
    if re.match(r'^["„«]', speech):
        issues.append("cudzyslow")
    if meta_issue(speech, system, player):
        issues.append("meta")
    label = re.match(r"^([A-ZŁŚŻ][\w-]+):\s", speech)
    own = re.search(r"TWOJA POSTAĆ: ([^,\n]+)", system)
    names = {w.lower() for w in C.words(own.group(1))} if own else set()
    if label and (label.group(1).lower() in names | C.LABELS):
        issues.append("imie-na-poczatku")
    if spelled_issue(bare, gra, system, player):
        issues.append("liczba-slownie")
    if "nie pytaj" in gra and asks_player(bare, player):
        issues.append("pytanie-pod-zakazem")
    lore = system + "\n" + gra
    if repeated(speech, previous, player, lore, units, gra=gra):
        issues.append("powtorka")
    if repeated(speech, previous, player, lore, units, n=5, gra=gra):
        soft.append("~powtorka5")
    _, bad = C.persona(gra, bare)
    soft += bad
    return issues, soft


def check_file(scenarios, path, fmt, units_of):
    counts, softc, total, clean = Counter(), Counter(), 0, 0
    for res in (json.loads(l) for l in open(path, encoding="utf-8") if l.strip()):
        s = scenarios.get(res["id"])
        if not s:
            continue
        previous = []
        for k, rep in enumerate(res["replies"]):
            issues, soft = check(s["turns"][k], s["system"], rep["reply"], previous, fmt, units_of.get(s.get("world"), ()))
            previous.append(rep["reply"])
            total += 1
            clean += not issues
            for i in set(x.split(":")[0] for x in issues):
                counts[i] += 1
            for x in soft:
                softc[x] += 1
    return total, clean, counts, softc


def main():
    args = sys.argv[1:]
    fmt = "v28"
    if args[:1] == ["--format"]:
        fmt, args = args[1], args[2:]
    scen = [json.loads(l) for l in open(args[0], encoding="utf-8") if l.strip()]
    scenarios = {s["id"]: s for s in scen}
    units_of = currency_map(scen)
    for path in args[1:]:
        total, clean, counts, softc = check_file(scenarios, path, fmt, units_of)
        print(f"\n== {path} ({fmt}, v2): {total} kwestii, bez uwag {clean} ({100 * clean / max(total, 1):.0f}%)")
        for issue, n in counts.most_common():
            print(f"  {issue:22s} {n}")
        for issue, n in softc.most_common():
            print(f"  {issue:22s} {n} (miękko)")


if __name__ == "__main__":
    main()
