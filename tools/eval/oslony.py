"""Osłony silnika gry (internal/game/narration.go) dla pomiaru „po osłonach” — wspólne dla run.py (druga próba z korektą)
i po_oslonach.py (przeliczenie istniejących wyjść bez generowania).

Co gra robi z kwestią (NarrateReply):
  1. tidy / tidy28: zdejmuje gwiazdki, znaczniki HTML, „Imię:” na początku, cudzysłowy; v27 tnie do 3 zdań (handel) albo 4 (rozmowa),
     v28 dopiero powyżej 3 × budżetu.
  2. sprawdza kwestię; przy błędzie ponawia raz (narrateAttempts = 2) z korektą dopisaną do bloku [GRA] (llm/prompt.go).
  3. gdy obie próby odrzucone: same „miękkie” powody → gracz widzi ostatnią próbę (kept); choć jeden „twardy” → kwestia zastępcza.

Odwzorowanie flag sprawdzianu (check28v3) na powody silnika (opus.md §3.1, poprawione o kolejność narration.go):
  twarde (ponowienie, potem gotowiec): slot-spoza, klamra, brak-slotu, brak-kwoty, kwota-zakazana, slot-bez-pytania, kwota-cyframi,
      liczba-spoza, liczba-slownie, pusta; cena-bez-pytania w rozmowie z najemnikiem (stawka jest w Forbidden → reasonNumbers);
  miękkie (ponowienie, potem ostatnia próba): cena-bez-pytania poza tym, pytanie-pod-zakazem (reasonAsks);
      powtórka — wg własnego 4-gramu silnika (echo(), port niżej), nie wg flagi sprawdzianu;
  niełapane (gracz widzi): suma-jednej-ceny, styl (zdania, meta, nastrój, znacznik…) — po naprawie tidy.

Jedna reguła kwot v27/v28 (audyt 2, fable.md P0 pkt 3): odpowiedź na pytanie gracza o cenę nie jest błędem. Sprawdzian v27 już
wyłącza zakaz przy PRICE_Q, ale v28 dawał wtedy slot-spoza za slot stawki z karty, którego [GRA] nie wymienia. Tu: gdy brief ma
zakaz „bez pytania”, a gracz pyta o cenę (PRICE_Q albo frazy feeWords silnika), slot pieniędzy z tabeli tury (turn["slots"]) nie
jest „spoza” — tak jak cyfra z karty w v27.
"""
import re
import unicodedata

FOLD = str.maketrans("ąćęłńóśźż", "acelnoszz")
SLOT = re.compile(r"\{\s*([^{}]*?)\s*\}")

HARD = {"slot-spoza", "klamra", "brak-slotu", "brak-kwoty", "kwota-zakazana", "slot-bez-pytania", "kwota-cyframi", "liczba-spoza",
        "liczba-slownie", "pusta"}
SOFT = {"cena-bez-pytania", "pytanie-pod-zakazem"}
FEE_BRIEF = "O cenie służby mów tylko"
UNASKED = ["O cenie służby mów tylko", "nie proponujesz najmu ani zapłaty", "niczym nie handlujesz"]
# frazy pytania o stawkę z silnika (recruit.go feeWords, fix/cena-pytanie), po złożeniu
FEE_WORDS = ["co chcesz za", "czego chcesz za", "co bierzesz za", "co bierzecie za", "jaka cena", "jaka jest cena", "jaka twoja cena",
             "ile chcesz", "ile kosztuje", "ile kosztujesz", "ile bierzesz", "ile bierzecie", "ile liczysz", "ile liczycie"]

# korekty silnika (narration.go, format.go) — dosłownie
NUMBERS_27 = ("Twoja poprzednia odpowiedź była zła: podała liczbę słownie albo taką, której nie ma w bloku [GRA]. "
              "Napisz ją jeszcze raz. Liczby wolno ci podać tylko te z bloku [GRA] i tylko cyframi.")
PRICE_27 = "Twoja poprzednia odpowiedź była zła: nie podała ceny, którą kazano ci podać. Napisz ją jeszcze raz i podaj cyframi: "
ASKS = "Twoja poprzednia odpowiedź była zła: zadała pytanie, a miałeś o nic nie pytać. Napisz ją jeszcze raz bez żadnego pytania."
UNASKED_27 = ("Twoja poprzednia odpowiedź była zła: podała cenę albo kwotę, choć gracz o nią nie pytał i w bloku [GRA] jej nie ma. "
              "Napisz ją jeszcze raz bez żadnej kwoty.")
UNASKED_28 = ("Twoja poprzednia odpowiedź była zła: podała cenę albo kwotę, choć gracz o nią nie pytał i w bloku [GRA] jej nie ma. "
              "Napisz ją jeszcze raz bez żadnej kwoty i bez slotów.")
ECHO = "Twoja poprzednia odpowiedź była zła: powtórzyła słowa z twojej wcześniejszej odpowiedzi. Powiedz to inaczej, bez frazy: "


def fold(text):
    """game.Fold: małe litery, bez polskich znaków, wszystko poza literą i cyfrą to spacja."""
    t = text.lower().translate(FOLD)
    return "".join(ch if ch.isalnum() else " " for ch in t)


def price_q(player, check28):
    """Pytanie gracza o cenę: PRICE_Q sprawdzianu albo frazy silnika (feeWords)."""
    if check28.PRICE_Q.search(player or ""):
        return True
    padded = " " + " ".join(fold(player or "").replace("ilez", "ile").split()) + " "
    return any(" " + p + " " in padded for p in FEE_WORDS)


def one_price_rule(issues, turn, player, fmt, check28):
    """Reguła (b): w v28 slot pieniędzy z tabeli tury w odpowiedzi na pytanie o cenę nie jest „slot-spoza”. Zwraca nowe flagi."""
    gra = turn.get("gra") or ""
    if fmt != "v28" or not any(p in gra for p in UNASKED) or not price_q(player, check28):
        return list(issues)
    slots = turn.get("slots") or {}
    if isinstance(slots, str):
        slots = eval_dict(slots)
    money = set(turn.get("money") or []) if not isinstance(turn.get("money"), str) else set(eval_list(turn["money"]))
    money |= {k for k in slots if k.startswith(("cena", "dniowka"))}
    out = []
    for x in issues:
        name, _, arg = x.partition(":")
        if name == "slot-spoza":
            rest = [u for u in arg.split(",") if u and u not in money]
            if rest:
                out.append("slot-spoza:" + ",".join(rest))
            continue
        if name == "slot-bez-pytania":
            continue
        out.append(x)
    return out


def eval_dict(s):
    import ast
    try:
        return dict(ast.literal_eval(s))
    except (ValueError, SyntaxError):
        return {}


def eval_list(s):
    import ast
    try:
        return list(ast.literal_eval(s))
    except (ValueError, SyntaxError):
        return []


# --- tidy (narration.go clean/cut, format.go tidy28) ---

MARKUP = re.compile(r"<[^>]*>")
TAG = re.compile(r"^\[(\w+)\]\s*")


def clean(text, speaker):
    text = MARKUP.sub(" ", text)
    text = " ".join(text.replace("*", "").split())
    if speaker and text.startswith(speaker + ":"):
        text = text[len(speaker) + 1:]
    for dash in ("-", "–", "—"):
        t = text.strip()
        if speaker and t.endswith(speaker):
            t = t[: -len(speaker)]
        t = t.strip()
        if t.endswith(dash):
            t = t[: -len(dash)]
        text = t.strip()
    return text.strip(" \"„”«»")


def cut(text, sentences):
    if sentences <= 0:
        return text
    kept = 0
    for i, ch in enumerate(text):
        if ch not in ".!?…":
            continue
        rest = text[i + 1:]
        if rest and not rest.startswith(" "):
            continue
        kept += 1
        if kept == sentences:
            return text[: i + 1]
    return text


def is_chat(gra):
    return gra.startswith("Gracz nie składa oferty") or "Gracz nie składa oferty" in gra[:200]


def tidy(reply, speaker, gra, fmt, budget_most):
    """Kwestia tak, jak gra ją pokaże po naprawach bez ponowienia (znacznik nastroju v27 zostaje na początku)."""
    text = reply.strip()
    m = TAG.match(text)
    tag, body = (m.group(0), text[m.end():]) if m else ("", text)
    if fmt == "v28":
        body = clean(body, speaker)
        return cut(body, 3 * budget_most) if budget_most else body
    # v27: gra czyści całą linię (ze znacznikiem) i tnie do 3 zdań w handlu, 4 w rozmowie
    line = clean(tag + body, speaker)
    return cut(line, 4 if is_chat(gra) else 3)


# --- echo (narration.go echoN/phrases) ---

def _phrases(text, n=4):
    m = TAG.match(text.strip())
    if m:
        text = text.strip()[m.end():]
    out, offset = [], 0
    for piece in _split_slots(text):
        words = re.findall(r"[^\W\d_]+", piece)
        for start in range(0, len(words) - n + 1):
            caps = sum(1 for k, w in enumerate(words[start:start + n]) if offset + start + k > 0 and w[0].isupper())
            if caps < 2:
                out.append(fold(" ".join(words[start:start + n])).strip())
        offset += len(words)
    return out


def _split_slots(text):
    return SLOT.sub("\x00", text).split("\x00")


def engine_echo(reply, history_replies, n=4):
    """Pierwsza fraza n słów, którą kwestia powtarza z własnych wcześniejszych kwestii (okno historii gry), albo ''."""
    said = set()
    for line in history_replies:
        said.update(_phrases(line, n))
    for p in _phrases(reply, n):
        if p in said:
            return p
    return ""


# --- klasyfikacja ---

def classify(issues, turn, fmt, echo_phrase):
    """(powód_twardy|None, powód_miękki|None, niełapane[]) dla jednej próby."""
    gra = turn.get("gra") or ""
    hard, soft, missed = None, None, []
    for x in issues:
        name = x.split(":")[0]
        if name in HARD:
            hard = hard or x
        elif name == "cena-bez-pytania":
            if FEE_BRIEF in gra and fmt == "v27":
                hard = hard or x          # stawka w Forbidden → reasonNumbers
            else:
                soft = soft or x
        elif name == "pytanie-pod-zakazem":
            soft = soft or x
        elif name == "powtorka":
            if not echo_phrase:
                missed.append(x)          # sprawdzian widzi powtórkę, silnik nie (inne okno / wyjątki)
        else:
            missed.append(x)
    if echo_phrase and not soft:
        soft = "echo"
    return hard, soft, missed


def correction(reason, turn, fmt, echo_phrase):
    """Korekta, którą silnik dopisuje do [GRA] przy drugiej próbie (przybliżenie: bez Decision wybór wg flagi)."""
    name = (reason or "").split(":")[0]
    offered = turn.get("offered") or []
    if isinstance(offered, str):
        offered = eval_list(offered)
    if name == "echo":
        return ECHO + "„" + echo_phrase + "”."
    if name == "pytanie-pod-zakazem":
        return ASKS
    if name in ("cena-bez-pytania", "slot-bez-pytania"):
        return UNASKED_28 if fmt == "v28" else UNASKED_27
    if fmt == "v28":
        allowed = " bez żadnych kwot i bez slotów." if not offered else \
            ". Kwoty wstawiaj tylko jako sloty z bloku [GRA]: " + _join(["{" + s + "}" for s in offered]) + "."
        if name in ("brak-slotu", "brak-kwoty"):
            slot = reason.split(":", 1)[1] if ":" in reason else "cena"
            return ("Twoja poprzednia odpowiedź była zła: nie podała ceny, którą kazano ci podać. Napisz ją jeszcze raz i wstaw w zdanie slot {"
                    + slot + "}.")
        if name in ("slot-spoza", "klamra"):
            unknown = [u for u in (reason.split(":", 1)[1].split(",") if ":" in reason else []) if u]
            what = "slot, którego nie ma w bloku [GRA]: " + _join(["{" + u + "}" for u in unknown]) if unknown else \
                "nawias klamrowy, który nie jest slotem"
            return "Twoja poprzednia odpowiedź była zła: użyła " + what + ". Napisz ją jeszcze raz" + allowed
        return ("Twoja poprzednia odpowiedź była zła: podała kwotę cyframi albo słownie zamiast slotu albo liczbę, której nie ma w bloku [GRA]. "
                "Napisz ją jeszcze raz" + allowed)
    if name == "brak-kwoty":
        return PRICE_27 + (reason.split(":", 1)[1] if ":" in reason else "") + "."
    return NUMBERS_27


def _join(xs):
    return ", ".join(xs)


def nfc(s):
    return unicodedata.normalize("NFC", s)
