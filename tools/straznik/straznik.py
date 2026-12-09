"""Strażnik cen: warstwa po generacji kwestii NPC, niezależna od modelu (v28 ze slotami i v27 z cyframi, run23).

Sprawdza kwestię tymi samymi regułami co kontrola testowa (check28v2.check, pliki skopiowane bez zmian, zgodność
pilnuje test_straznik.py) i naprawia regułowo tylko to, co jest jednoznaczne:

  suma-jednej-ceny   rozbiór zależnościowy (Raróg, Stanza; bez niej spaCy) ustala rolę każdego slotu/kwoty:
                     „razem / łącznie / w sumie / za wszystko / za oba / za całość / wychodzi” w tej samej klauzuli → suma;
                     rzeczownik towaru w tej samej klauzuli albo na ścieżce do niej → cena tego towaru. Oba sygnały albo
                     żaden → rola niejasna i bez naprawy. Klauzula sumy znika (całe zdanie albo klauzula przed „a/i …”),
                     slot ceny towaru, jeśli jest cudzy, zmienia się na właściwy {cena:<id>}.
  slot-bez-pytania,  zdanie z kwotą znika tylko wtedy, gdy kwota jest w klauzuli głównej, a reszta zdania to klauzule
  cena-bez-pytania,  od niej zależne (albo jedna klauzula po „a/i”, która zostaje); kolejne zdanie nie może zaczynać się
  kwota-zakazana     od spójnika ani od „to/więc…”, a żadna zależność nie może przechodzić przez granicę zdania.
  zdania:N           (opcja trim, domyślnie wyłączona) odcięcie ostatnich zdań bez kwot do limitu: na danych dev
                     gubiło treść (odesłanie do innej postaci, odpowiedź), więc domyślnie zostaje ponowne losowanie.

Każda naprawa jest sprawdzana ponownie: przyjęta tylko wtedy, gdy nie dodaje żadnej uwagi i usuwa co najmniej jedną.
Pozostałe uwagi (powtórka, pytanie pod zakazem, brak slotu, liczba spoza…) — bez naprawy, gra losuje ponownie.

Odmiana po liczbie: w v28 robi to gra (slot ma już formę: plural.Forms.Count). W v27 model pisze cyfry sam; strażnik
zamienia formę waluty po cyfrze („za 22 krajcarów” → „za 22 krajcary”) tylko w bezpiecznym kontekście (po „za/po/na”
albo po czasowniku rządzącym biernikiem/mianownikiem, bez „nie”), bo „do 22 krajcarów” jest poprawne.
"""
import os
import re
import sys

HERE = os.path.dirname(os.path.abspath(__file__))
if HERE not in sys.path:
    sys.path.insert(0, HERE)

import check28 as C  # noqa: E402
import check28v2 as V  # noqa: E402

SLOT = re.compile(r"\{\s*([^{}]*?)\s*\}")
END = re.compile(r"(?<!\bszt)[.!?…]+(?=\s|$)")
CLAUSE_DEPS = {"root", "advcl", "ccomp", "acl", "parataxis", "conj", "xcomp", "csubj"}
MAIN_LINKS = {"conj", "parataxis"}
DEPENDENT_START = {"a", "ale", "i", "to", "wiec", "zatem", "tez", "takze", "bo", "lecz", "oraz", "albo", "czyli",
                   "natomiast", "jednak", "tyle", "tak", "wtedy", "stad", "dlatego", "ani", "lub"}
SUM_ADV = {"razem", "lacznie", "wychodzic", "wychodzi"}
SUM_AFTER_ZA = {"wszystko", "oba", "obie", "obydwa", "obydwie", "calosc", "komplet"}
NOT_SUM_BEFORE = {"tym", "innym", "nastepnym", "pierwszym", "drugim", "kazdym", "jednym", "ostatnim"}
MONEY_PREFIXES = ("cena", "dniowka", "oferta", "zloto", "rabat", "nagroda")   # jak check28v2
REMOVE_REPAIRS = ("slot-bez-pytania", "cena-bez-pytania", "kwota-zakazana")
# po tych słowach kwota stoi w bierniku albo mianowniku: „za 22 krajcary”, „kosztuje 22 krajcary”
# gracz mówi o pieniądzach, choć check28v2 tego nie uznaje za pytanie o cenę („obniżysz trochę?”): kwoty nie usuwamy
MONEY_TALK = re.compile(r"obniz|opusc|opuszcz|za duzo|tani|tansz|drog|rabat|upust|znizk|opust|zejdz|zejsc|spusc|mniej|wiecej|pieniad|pieniedz|kas[ay]\b|"
                        r"zlot|grosz|zaplac|placi|place|kupi|kupuj|sprzeda|targ|oferu|ile\b|koszt|cen[aeyi]|stawk|zold|najm|wynaj")
ACC_BEFORE = {"za", "po", "na", "kosztuje", "kosztuja", "kosztowal", "kosztowala", "kosztowalo", "kosztowac", "chce", "chcesz",
              "biore", "bierze", "wezme", "dam", "daje", "dasz", "dajesz", "da", "place", "placisz", "zaplace", "zaplacisz",
              "zaplac", "plac", "wynosi", "wychodzi", "bedzie", "jest", "to", "sprzedam", "sprzedaje", "oddam", "oddaje",
              "licze", "policze", "proponuje", "oferuje", "dostaniesz", "dostajesz", "zarobisz", "zarobie"}


def fold(t):
    return C.fold(t).strip()


# ---------------------------------------------------------------- parser (Raróg)

_PARSE = None


def default_parser():
    """Tekst → tokeny {text, lemma, upos, dep, head} z indeksami w całym tekście. Stanza przez Raróg, bez niej spaCy."""
    global _PARSE
    if _PARSE is None:
        try:
            from rarog import parsers
            sent_parse = parsers.get("stanza")
            sent_parse("Test.")
        except Exception:  # noqa: BLE001 — brak Stanzy: spaCy Raroga
            from rarog import analysis
            nlp = analysis._nlp()

            def sent_parse(text):
                return analysis.doc_to_sentences(nlp(text))
        _PARSE = flat_parser(sent_parse)
    return _PARSE


def flat_parser(sent_parse):
    def parse(text):
        toks = []
        for sent in sent_parse(text):
            base = len(toks)
            for i, t in enumerate(sent):
                head = t.get("head", i)
                toks.append({"text": t["text"], "lemma": t.get("lemma") or t["text"], "upos": t.get("upos", "X"),
                             "dep": (t.get("dep") or "dep").lower(), "head": base + (head if head is not None else i)})
        return toks
    return parse


# ---------------------------------------------------------------- tekst: zdania, sloty, kwoty

def split_sentences(text):
    """Zdania jak game.cut: koniec to . ! ? … przed spacją albo na końcu („szt.” nie kończy)."""
    out, start = [], 0
    for m in END.finditer(text):
        out.append(text[start:m.end()].strip())
        start = m.end()
    rest = text[start:].strip()
    if rest:
        out.append(rest)
    return [s for s in out if s]


def _slot_key(name):
    return "_".join(name.strip().lower().replace(": ", ":").split())


class Amount:
    """Slot (v28) albo kwota cyframi (v27) w kwestii: pozycja w zdaniu i znacznik do rozbioru."""

    def __init__(self, sent, start, end, slot=None, digits=None):
        self.sent, self.start, self.end, self.slot, self.digits = sent, start, end, slot, digits
        self.marker = None
        self.role = None      # "suma", ("towar", id) albo "niejasna"


def ware_names(gra):
    """{id slotu: nazwa towaru} z listy slotów [GRA] v28 („{cena:kubrak} to cena «Kubrak» za sztukę”) albo v27."""
    out = {}
    for m in re.finditer(r"\{(cena:[^{}]+)\} to cena «([^»]+)»", gra):
        out[_slot_key(m.group(1))] = m.group(2)
    return out


def decision_ware(gra):
    m = re.search(r"«([^»]+)»", gra)
    return m.group(1) if m else None


def amounts_in(sentences, fmt, slots, units):
    """Kwoty w zdaniach: sloty pieniędzy (v28) albo cyfry-kwoty (v27, price_digits)."""
    out = []
    for k, s in enumerate(sentences):
        if fmt == "v28":
            for m in SLOT.finditer(s):
                out.append(Amount(k, m.start(), m.end(), slot=_slot_key(m.group(1))))
        else:
            pd = V.price_digits(s, units) | C.price_digits(s)
            for m in re.finditer(r"(?<![\w.])\d+(?![\w])", s):
                if m.group() in pd:
                    out.append(Amount(k, m.start(), m.end(), digits=m.group()))
    return out


def placeholder_text(sentences, amounts, slots):
    """Zdania z kwotami zastąpionymi niepowtarzalną liczbą z jednostką (dla parsera); zwraca tekst i zakresy zdań."""
    used = set(re.findall(r"\d+", " ".join(sentences)))
    by_sent = {}
    for a in amounts:
        by_sent.setdefault(a.sent, []).append(a)
    pieces, spans, pos, serial = [], [], 0, 0
    for k, s in enumerate(sentences):
        new, last = [], 0
        for a in sorted(by_sent.get(k, []), key=lambda x: x.start):
            serial += 1
            if a.slot is not None:
                value = (slots or {}).get(a.slot, "")
                m = re.match(r"^\s*(\d+)\s*(.*)$", value)
                n, unit = (int(m.group(1)), m.group(2).strip()) if m else (5, "monet")
                unit = unit or "monet"
            else:
                n, unit = int(a.digits), ""
            mark = n + 1000 * serial
            while str(mark) in used:
                mark += 1000
            used.add(str(mark))
            a.marker = str(mark)
            new.append(s[last:a.start])
            a.ph = f"{mark} {unit}".strip() if a.slot is not None else str(mark)
            a.orig = s[a.start:a.end]
            new.append(a.ph)
            last = a.end
        new.append(s[last:])
        text = "".join(new)
        spans.append((pos, pos + len(text)))
        pieces.append(text)
        pos += len(text) + 1
    return " ".join(pieces), spans


def locate(tokens, text):
    """Przesunięcia znaków tokenów w tekście (kolejne wyszukiwanie); None, gdy się nie da."""
    pos, out = 0, []
    for t in tokens:
        i = text.find(t["text"], pos)
        if i < 0:
            return None
        out.append((i, i + len(t["text"])))
        pos = i + len(t["text"])
    return out


# ---------------------------------------------------------------- klauzule

class Tree:
    def __init__(self, tokens, offsets, spans):
        self.t = tokens
        self.sent_of = []
        for (a, _b) in offsets:
            k = next((i for i, (s, e) in enumerate(spans) if s <= a < e + 1), None)
            self.sent_of.append(k)
        self.kids = [[] for _ in tokens]
        for i, tok in enumerate(tokens):
            if tok["head"] != i:
                self.kids[tok["head"]].append(i)

    def base(self, i):
        return self.t[i]["dep"].split(":")[0]

    def is_clause_head(self, i):
        tok = self.t[i]
        if tok["head"] == i or tok["dep"] == "root":
            return True
        b = self.base(i)
        if b == "conj":
            return tok["upos"] in ("VERB", "AUX") or any(self.base(k) in ("nsubj", "cop") for k in self.kids[i])
        return b in CLAUSE_DEPS

    def clause_head(self, i):
        seen = set()
        while not self.is_clause_head(i) and i not in seen:
            seen.add(i)
            i = self.t[i]["head"]
        return i

    def path_up(self, i, stop):
        out, seen = [], set()
        while i not in seen:
            seen.add(i)
            out.append(i)
            if i == stop or self.t[i]["head"] == i:
                break
            i = self.t[i]["head"]
        return out

    def clause_members(self, h):
        return [i for i in range(len(self.t)) if self.clause_head(i) == h]

    def subtree(self, i):
        out, todo = set(), [i]
        while todo:
            x = todo.pop()
            if x in out:
                continue
            out.add(x)
            todo += self.kids[x]
        return out


def _folded(tok):
    return fold(tok["text"]), fold(tok["lemma"])


def sum_marker(tree, members):
    for i in members:
        w, lem = _folded(tree.t[i])
        prev = fold(tree.t[i - 1]["text"]) if i > 0 else ""
        nxt = fold(tree.t[i + 1]["text"]) if i + 1 < len(tree.t) else ""
        if w == "razem" and (prev in NOT_SUM_BEFORE or nxt == "z"):
            continue
        if w in SUM_ADV or lem in SUM_ADV:
            return True
        if w == "sumie" and prev == "w":
            return True
        if w in SUM_AFTER_ZA and prev == "za":
            return True
    return False


def ware_heads(wares):
    """{id: pierwsze słowo nazwy (złożone)}; słowa wspólne kilku towarom odpadają (niejednoznaczne)."""
    heads = {}
    for wid, name in wares.items():
        words = re.findall(r"[^\W\d_]+", name)
        if words:
            heads[wid] = fold(words[0])
    count = {}
    for h in heads.values():
        count[h] = count.get(h, 0) + 1
    return {wid: h for wid, h in heads.items() if count[h] == 1 and len(h) >= 3}


def matches_ware(tok, head):
    w, lem = _folded(tok)
    return tok["upos"] in ("NOUN", "PROPN", "X") and (lem == head or w == head or V.form_of(w, head))


def roles(tree, amounts, wares):
    """Rola każdej kwoty: suma / towar / niejasna (opis w module)."""
    heads = ware_heads(wares)
    for a in amounts:
        idx = next((i for i, t in enumerate(tree.t) if t["text"] == a.marker), None)
        if idx is None:
            a.role = "niejasna"
            continue
        node = tree.t[idx]["head"] if tree.t[idx]["dep"].startswith("nummod") and tree.t[idx]["head"] != idx else idx
        h = tree.clause_head(node)
        members = set(tree.clause_members(h)) | set(tree.path_up(node, h))
        found = {wid for wid, head in heads.items() for i in members if i not in (idx, node) and matches_ware(tree.t[i], head)}
        is_sum = sum_marker(tree, members)
        a.node, a.clause = node, h
        if is_sum and not found:
            a.role = "suma"
        elif len(found) == 1 and not is_sum:
            a.role = ("towar", found.pop())
        elif not found and not is_sum:
            a.role = "brak"           # zwykła kwota bez sygnału: nie dotykamy
        else:
            a.role = "niejasna"       # oba sygnały albo kilka towarów
    return amounts


# ---------------------------------------------------------------- usuwanie klauzuli / zdania

def removal(tree, sentences, spans, k, h):
    """Co usunąć, żeby zniknęła klauzula główna h zdania k: ("zdanie", k) albo ("przed", k, znak) — usuń początek
    zdania do spójnika „a/i” klauzuli współrzędnej włącznie. None, gdy składnia by na tym ucierpiała."""
    in_sent = [i for i in range(len(tree.t)) if tree.sent_of[i] == k]
    if not in_sent or tree.clause_head(h) != h:
        return None
    roots = [i for i in in_sent if tree.t[i]["head"] == i or tree.t[i]["head"] not in in_sent]
    # zależności przez granicę zdania: tylko korzeń wolno doczepić gdzie indziej (Stanza łączy zdania)
    for i in range(len(tree.t)):
        hd = tree.t[i]["head"]
        if hd == i:
            continue
        if (tree.sent_of[i] == k) != (tree.sent_of[hd] == k) and i not in roots and not tree.t[i]["dep"].startswith("punct"):
            return None
    if len(roots) != 1 or roots[0] != h:
        return None
    if k + 1 < len(sentences):
        first = re.findall(r"[^\W\d_]+", sentences[k + 1])
        if not first or fold(first[0]) in DEPENDENT_START or first[0][0].islower():
            return None
    others = [i for i in in_sent if i != h and tree.is_clause_head(i) and tree.base(i) in MAIN_LINKS and tree.t[i]["head"] == h]
    if not others:
        return ("zdanie", k) if len(sentences) > 1 else None
    if len(others) != 1:
        return None
    c = others[0]
    cc = [i for i in tree.kids[c] if tree.base(i) == "cc"]
    sub = tree.subtree(c)
    if len(cc) != 1 or fold(tree.t[cc[0]]["text"]) not in ("a", "i"):
        return None
    # klauzula główna ze swoimi zależnymi przed spójnikiem, współrzędna od spójnika do końca zdania
    before = [i for i in in_sent if i < cc[0]]
    after = [i for i in in_sent if i > cc[0]]
    punct = lambda i: tree.t[i]["dep"].startswith("punct")  # noqa: E731
    if any(i in sub and not punct(i) for i in before) or any(i not in sub and not punct(i) for i in after):
        return None
    return ("przed", k, cc[0])


def apply_removal(sentences, spans, offsets, rem, text, amounts):
    """sentences: zdania kwestii (ze slotami); text/spans/offsets: tekst dla parsera (kwoty jako liczby)."""
    out = list(sentences)
    if rem[0] == "zdanie":
        del out[rem[1]]
        return out
    _, k, cc = rem
    rest = text[offsets[cc][1]:spans[k][1]]
    for a in amounts:
        if a.sent == k and a.ph in rest:
            rest = rest.replace(a.ph, a.orig, 1)
    rest = rest.lstrip(" ,")
    if not rest:
        return None
    out[k] = rest[0].upper() + rest[1:]
    return out


# ---------------------------------------------------------------- odmiana po liczbie (v27)

def agree_numbers(text, forms):
    """v27: forma waluty po cyfrze. forms = [mianownik, biernik lp. (po 1), po 2–4, po 5+]. Zwraca (tekst, zmiany)."""
    if not forms or len(forms) != 4:
        return text, []
    _nom, one, few, many = [f.strip() for f in forms]
    if not few or not many or few.lower() == many.lower():
        return text, []
    changes = []

    def pick(n):
        last, tens = n % 10, n % 100
        if n == 1:
            return one
        if 2 <= last <= 4 and not 12 <= tens <= 14:
            return few
        return many

    def fix(m):
        before, num, word = m.group(1), m.group(2), m.group(3)
        prev = re.findall(r"[^\W\d_]+", before)
        if not prev:
            return m.group(0)
        p = fold(prev[-1])
        if p not in ACC_BEFORE or (len(prev) > 1 and fold(prev[-2]) == "nie"):
            return m.group(0)
        if word.lower() not in (few.lower(), many.lower()) or len(word.split()) != len(few.split()):
            return m.group(0)
        want = pick(int(num))
        if want.lower() == word.lower() or not want or len(want.split()) != 1:
            return m.group(0)
        changes.append(f"odmiana:{num} {word}->{num} {want}")
        return m.group(1) + m.group(2) + " " + want

    pattern = re.compile(r"((?:^|[^\w])(?:[^\W\d_]+\s+){1,2})(\d+)\s+([^\W\d_]+)")
    out, pos = [], 0
    for m in pattern.finditer(text):
        out.append(text[pos:m.start()])
        out.append(fix(m))
        pos = m.end()
    out.append(text[pos:])
    return "".join(out), changes


# ---------------------------------------------------------------- strażnik

def units_from_forms(forms):
    return {w for f in forms or () for w in fold(f).split() if len(w) >= 3}


def check(turn, system, reply, previous, fmt="v28", units=None):
    """Uwagi do kwestii: dokładnie check28v2.check (te same reguły co w teście)."""
    issues, _soft = V.check(turn, system, reply, previous, fmt, units)
    return issues


def _names(issues):
    return {x.split(":")[0] for x in issues}


def repair(turn, system, reply, previous, fmt="v28", units=None, parse=None, trim=False):
    """Naprawa regułowa, tylko jednoznaczna. Zwraca dict: text, changes, before, after (uwagi), repaired (bool)."""
    before = check(turn, system, reply, previous, fmt, units)
    res = {"text": reply, "changes": [], "before": before, "after": before, "repaired": False}
    names = _names(before)
    if not names & ({"suma-jednej-ceny", "zdania"} | set(REMOVE_REPAIRS)):
        return res
    gra = turn.get("gra") or ""
    slots = turn.get("slots") or {}
    money = set(turn.get("money") or []) or {k for k in slots if k.startswith(MONEY_PREFIXES)}
    tag = re.match(r"^\s*\[\w+\]\s*", reply)
    prefix, body = (tag.group(0), reply[tag.end():]) if tag else ("", reply)
    sentences = split_sentences(body)
    if not sentences:
        return res
    changes = []

    def parsed(sents):
        amounts = [a for a in amounts_in(sents, fmt, slots, units or set()) if a.slot is None or a.slot in money or
                   a.slot.startswith(MONEY_PREFIXES)]
        text, spans = placeholder_text(sents, amounts, slots)
        toks = (parse or default_parser())(text)
        offsets = locate(toks, text)
        if offsets is None:
            return None
        return Tree(toks, offsets, spans), amounts, spans, offsets, text

    if names & ({"suma-jednej-ceny"} | set(REMOVE_REPAIRS)):
        got = parsed(sentences)
        if got is None:
            return res
        tree, amounts, spans, offsets, ptext = got
        if "suma-jednej-ceny" in names:
            wares = ware_names(gra)
            roles(tree, amounts, wares)
            if any(a.role == "niejasna" for a in amounts):
                return res
            sums = [a for a in amounts if a.role == "suma"]
            if not sums:
                return res
            # zdanie sumy nie może nieść innej kwoty
            for a in sums:
                if any(b is not a and b.sent == a.sent and b.role != "suma" for b in amounts):
                    return res
            new = list(sentences)
            # podmiana cudzego slotu ceny towaru na właściwy (tylko v28, tylko gdy ceny się różnią)
            for a in amounts:
                if fmt == "v28" and isinstance(a.role, tuple) and a.slot is not None:
                    wid = a.role[1]
                    if a.slot != wid and wid in slots and slots.get(a.slot) != slots.get(wid):
                        s = new[a.sent]
                        new[a.sent] = s[:a.start] + "{" + wid + "}" + s[a.end:]
                        changes.append(f"slot:{{{a.slot}}}->{{{wid}}}")
            rems = []
            for k in sorted({a.sent for a in sums}):
                clause_heads = {a.clause for a in sums if a.sent == k}
                if len(clause_heads) != 1:
                    return res
                rem = removal(tree, sentences, spans, k, clause_heads.pop())
                if rem is None:
                    return res
                rems.append(rem)
            for rem in sorted(rems, key=lambda r: -r[1]):
                cut = apply_removal(new, spans, offsets, rem, ptext, amounts)
                if cut is None:
                    return res
                changes.append(("usun-zdanie:" if rem[0] == "zdanie" else "usun-klauzule:") + sentences[rem[1]])
                new = cut
            sentences = new
        elif names & set(REMOVE_REPAIRS):
            if MONEY_TALK.search(fold(turn.get("player") or "")):
                return res
            targets = list(amounts)   # kwoty cyframi albo sloty pieniędzy (filtr w parsed)
            if not targets:
                return res
            rems = []
            for k in sorted({a.sent for a in targets}):
                node_heads = set()
                for a in targets:
                    if a.sent != k:
                        continue
                    idx = next((i for i, t in enumerate(tree.t) if t["text"] == a.marker), None)
                    if idx is None:
                        return res
                    node = tree.t[idx]["head"] if tree.t[idx]["dep"].startswith("nummod") and tree.t[idx]["head"] != idx else idx
                    node_heads.add(tree.clause_head(node))
                if len(node_heads) != 1:
                    return res
                rem = removal(tree, sentences, spans, k, node_heads.pop())
                if rem is None:
                    return res
                rems.append(rem)
            new = list(sentences)
            for rem in sorted(rems, key=lambda r: -r[1]):
                cut = apply_removal(new, spans, offsets, rem, ptext, amounts)
                if cut is None:
                    return res
                changes.append(("usun-zdanie:" if rem[0] == "zdanie" else "usun-klauzule:") + sentences[rem[1]])
                new = cut
            sentences = new

    if trim and any(x.startswith("zdania") for x in check(turn, system, prefix + " ".join(sentences), previous, fmt, units)):
        limit = C.budget(gra, fmt)
        new = list(sentences)
        while C.sentences(" ".join(new)) > limit and len(new) > 1:
            last = new[-1]
            if SLOT.search(last) or re.search(r"\d", last):
                break
            new.pop()
            changes.append("utnij:" + last)
        if C.sentences(" ".join(new)) <= limit:
            sentences = new

    if not changes:
        return res
    text = prefix + " ".join(sentences)
    after = check(turn, system, text, previous, fmt, units)
    if not set(after) <= set(before) or len(_names(after)) >= len(names):
        return res
    res.update(text=text, changes=changes, after=after, repaired=True)
    return res


def guard(turn, system, reply, previous, fmt="v28", units=None, forms=None, parse=None, mode="check", trim=False):
    """Wejście dla gry: mode="check" → uwagi; mode="repair" → naprawa (jeśli jednoznaczna). W v27 zawsze odmiana po
    liczbie na końcu (gra tego nie robi; w v28 robi to wypełnianie slotów)."""
    units = set(units or ()) | units_from_forms(forms)
    if mode == "repair":
        res = repair(turn, system, reply, previous, fmt, units, parse=parse, trim=trim)
    else:
        issues = check(turn, system, reply, previous, fmt, units)
        res = {"text": reply, "changes": [], "before": issues, "after": issues, "repaired": False}
    if fmt != "v28" and forms:
        text, ch = agree_numbers(res["text"], forms)
        if ch:
            res["text"], res["changes"] = text, res["changes"] + ch
    res["issues"] = res["after"]
    return res
