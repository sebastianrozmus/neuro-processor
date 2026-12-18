"""Testy osłon gry w pomiarze (oslony.py, run.py --po-oslonach).   python3 -B tools/eval/test_oslony.py  (albo pytest)"""
import os
import re
import sys
import types

HERE = os.path.dirname(os.path.abspath(__file__))
sys.path.insert(0, HERE)
import oslony as O  # noqa: E402
import run  # noqa: E402

GAME = os.path.join(HERE, "..", "..", "internal", "game")


def go_const(name, path="narration.go"):
    """Napis stałej Go (sklejony z "..." + "..."), żeby korekty w pomiarze były dosłownie te z gry."""
    src = open(os.path.join(GAME, path), encoding="utf-8").read()
    m = re.search(r"(?:const )?" + name + r" = ((?:\"[^\"]*\"\s*\+?\s*)+)", src)
    assert m, name
    return "".join(re.findall(r"\"([^\"]*)\"", m.group(1)))


def test_corrections_are_the_games():
    assert O.NUMBERS_27 == go_const("correction")
    assert O.PRICE_27 == go_const("priceCorrection")
    assert O.ASKS == go_const("asksCorrection")
    assert O.UNASKED_27 == go_const("unaskedCorrection")
    assert O.UNASKED_28 == go_const("v28UnaskedCorrection", "format.go")
    assert O.ECHO == go_const("echoCorrection")


def test_echo_like_the_game():
    said = ["[spokój] Borin Kamienna Pięść kuje najlepsze topory w dolinie."]
    # imiona (dwa wielkie słowa w czwórce) to nie papugowanie
    assert O.engine_echo("[kpina] Idź do Borin Kamienna Pięść, mówię.", said) == ""
    assert O.engine_echo("[spokój] On kuje najlepsze topory w dolinie, wiesz.", said) == "kuje najlepsze topory w"
    # slot przerywa ciąg słów
    assert O.engine_echo("Za ten miecz {cena} ani grosza mniej.", ["Za ten miecz {cena:miecz} ani grosza mniej."]) == ""
    assert O.engine_echo("Ani grosza mniej, mówię ci.", ["Za to {cena}, ani grosza mniej, mówię ci."]) == "ani grosza mniej mowie"


def test_tidy_like_the_game():
    chat = "Gracz nie składa oferty, tylko rozmawia albo o coś pyta."
    trade = "Gracz proponuje 20 za «Bosak». To za mało."
    line = "[spokój] Raz. Dwa. Trzy. Cztery. Pięć."
    assert O.tidy(line, "Jagna", chat, "v27", 0) == "[spokój] Raz. Dwa. Trzy. Cztery."
    assert O.tidy(line, "Jagna", trade, "v27", 0) == "[spokój] Raz. Dwa. Trzy."
    assert O.tidy("*Jagna:* Raz.", "Jagna", chat, "v28", 2) == "Raz."
    assert O.tidy("„Raz.”", "Jagna", chat, "v28", 2) == "Raz."
    # jak clean w grze: „Imię:” zdejmowane tylko na samym początku
    assert O.tidy("„Jagna: Raz.”", "Jagna", chat, "v28", 2) == "Jagna: Raz."
    assert O.tidy("Jagna: Raz. Dwa. Trzy. Cztery. Pięć. Sześć. Siedem.", "Jagna", chat, "v28", 2) == "Raz. Dwa. Trzy. Cztery. Pięć. Sześć."


class _C28:
    PRICE_Q = re.compile(r"ile|cen|koszt|bierzesz|płac|plac|zapłat|zaplat|stawk|za ile|żołd|zold", re.I)


def test_one_price_rule():
    turn = {"gra": "Gracz nie składa oferty, tylko rozmawia albo o coś pyta. O cenie służby mów tylko, gdy o nią pyta.",
            "slots": {"cena:umowa_najmu": "85 koron"}, "money": ["cena:umowa_najmu"]}
    flags = ["slot-spoza:cena:umowa_najmu", "zdania:5"]
    assert O.one_price_rule(flags, turn, "Ileż to bierzecie za dzień służby?", "v28", _C28) == ["zdania:5"]
    assert O.one_price_rule(flags, turn, "co chcesz za wyprawe", "v28", _C28) == ["zdania:5"]
    assert O.one_price_rule(flags, turn, "skąd masz topór?", "v28", _C28) == flags
    # slot, którego tabela tury nie ma, zostaje błędem; v27 bez zmian (sprawdzian już stosuje PRICE_Q)
    assert O.one_price_rule(["slot-spoza:cena"], turn, "jaka stawka?", "v28", _C28) == ["slot-spoza:cena"]
    assert O.one_price_rule(["liczba-spoza:7"], turn, "jaka stawka?", "v27", _C28) == ["liczba-spoza:7"]


def test_classify():
    fee = {"gra": "O cenie służby mów tylko, gdy o nią pyta."}
    assert O.classify(["slot-spoza:cena"], {}, "v28", "") == ("slot-spoza:cena", None, [])
    assert O.classify(["cena-bez-pytania"], fee, "v27", "") == ("cena-bez-pytania", None, [])
    assert O.classify(["cena-bez-pytania"], {"gra": "niczym nie handlujesz"}, "v27", "") == (None, "cena-bez-pytania", [])
    assert O.classify(["powtorka"], {}, "v28", "") == (None, None, ["powtorka"])
    assert O.classify([], {}, "v28", "ani grosza mniej") == (None, "echo", [])
    assert O.classify(["zdania:5", "suma-jednej-ceny"], {}, "v28", "") == (None, None, ["zdania:5", "suma-jednej-ceny"])


class _Guard:
    """Sprawdzian na niby: twardy błąd = cyfra, miękki = pytajnik."""
    fmt = "v28"

    def tidy(self, scenario, turn, reply):
        return reply.strip()

    def judge(self, scenario, turn, line, shown):
        hard = "liczba-spoza:1" if re.search(r"\d", line) else None
        soft = "pytanie-pod-zakazem" if "?" in line else None
        return [x for x in (hard, soft) if x], hard, soft, ""


def _play(replies):
    calls = []

    def chat(model, messages, options):
        calls.append(messages[-1]["content"])
        return replies[len(calls) - 1], {"total_duration": 1e9, "prompt_eval_count": 10}

    saved = run.chat
    run.chat = chat
    try:
        scen = {"id": "x", "system": "S", "turns": [{"player": "hej", "gra": "Gracz nie składa oferty."}]}
        out = run.play("m", scen, {}, 12, False, _Guard())
    finally:
        run.chat = saved
    return out[0], calls


def test_guarded_retry():
    row, calls = _play(["Mam 12 toporów.", "Mam topory."])
    assert row["outcome"] == "retried" and row["reply"] == "Mam 12 toporów." and row["final"] == "Mam topory."
    assert calls[1].startswith("hej\n\n[GRA] Gracz nie składa oferty. Twoja poprzednia odpowiedź była zła")

    row, _ = _play(["Czego chcesz?", "A ty kto?"])
    assert row["outcome"] == "kept" and row["final"] == "A ty kto?"

    row, _ = _play(["Czego chcesz?", "Daj 5."])
    assert row["outcome"] == "canned"

    row, calls = _play(["Witaj."])
    assert row["outcome"] == "clean" and row["retry"] is None and len(calls) == 1


if __name__ == "__main__":
    # bez pytesta: python3 -B tools/eval/test_oslony.py
    failed = 0
    for name, fn in sorted(globals().items()):
        if name.startswith("test_") and callable(fn):
            try:
                fn()
                print("ok  ", name)
            except AssertionError as e:
                failed += 1
                print("FAIL", name, e)
    sys.exit(1 if failed else 0)
