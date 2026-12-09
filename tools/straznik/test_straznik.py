"""Testy strażnika cen. Zdania wymyślone na potrzeby testów (żadne z danych testowych).

    python3 -m unittest -v test_straznik            (z katalogu tools/straznik; Raróg z rozbiorem: venv strażnika)
"""
import hashlib
import os
import sys
import unittest

HERE = os.path.dirname(os.path.abspath(__file__))
sys.path.insert(0, HERE)

import check28v2 as V  # noqa: E402
import straznik as S  # noqa: E402

ORIGINALS = os.environ.get("STRAZNIK_ORYGINALY", "/mnt/d/neuro-train/run28/test28/tools")

WARES = {"cena:kurtka_z_fredzlami": ("Kurtka z Frędzlami", "40 groszy"), "cena:topor_drwala": ("Topór Drwala", "120 groszy"),
         "cena:sakwa_wedrowca": ("Sakwa Wędrowca", "22 grosze")}


def slot_line(extra=""):
    parts = [extra] if extra else []
    parts += [f"{{{k}}} to cena «{n}» za sztukę" for k, (n, _v) in WARES.items()]
    return "Kwoty wstawiasz tylko jako sloty, dosłownie, w nawiasach klamrowych: " + "; ".join(parts) + "."


def shop_turn(player, extra_slots=None, info=True):
    slots = {k: v for k, (_n, v) in WARES.items()}
    if info:
        gra = ("Gracz pyta o «Kurtka z Frędzlami». Opis: Kurtka z frędzlami, ciepła. Twoja aktualna cena: {cena}. "
               "Opowiedz krótko o przedmiocie i podaj cenę. Nastrój twojej postaci: spokojna. "
               + slot_line("{cena} to twoja aktualna cena") + " Długość odpowiedzi: od jednego do trzech zdań.")
        slots["cena"] = "40 groszy"
    else:
        gra = ("Gracz nie składa oferty, tylko rozmawia albo o coś pyta. Jeśli pyta o towar, możesz polecić coś ze swojego "
               "towaru i podać jego cenę slotem z listy. Nastrój twojej postaci: spokojna. " + slot_line()
               + " Długość odpowiedzi: od jednego do trzech zdań.")
    slots.update(extra_slots or {})
    return {"player": player, "gra": gra, "slots": slots, "money": list(slots)}


def hire_talk_turn(player):
    gra = ("Gracz tylko rozmawia; nie proponujesz najmu ani zapłaty. Nastrój twojej postaci: spokojna. "
           "Kwoty wstawiasz tylko jako sloty, dosłownie, w nawiasach klamrowych: {dniowka} to twoja dniówka. "
           "Długość odpowiedzi: od jednego do trzech zdań.")
    return {"player": player, "gra": gra, "slots": {"dniowka": "15 groszy"}, "money": ["dniowka"]}


SYSTEM = "TWOJA POSTAĆ: Bogumiła, kramarka z Mostków.\nCO WIESZ: towar i ceny w slotach."
UNITS = {"grosz", "groszy", "grosze"}


def fix(turn, reply, fmt="v28", trim=False):
    return S.repair(turn, SYSTEM, reply, [], fmt, UNITS, trim=trim)


class Compat(unittest.TestCase):
    """Strażnik i test mówią to samo: te same pliki reguł, ta sama funkcja."""

    def test_same_files_as_test(self):
        for name in ("check28.py", "check28v2.py"):
            orig = os.path.join(ORIGINALS, name)
            if not os.path.exists(orig):
                self.skipTest(f"brak oryginału {orig}")
            mine = os.path.join(HERE, name)
            with open(orig, "rb") as a, open(mine, "rb") as b:
                self.assertEqual(hashlib.sha256(a.read()).hexdigest(),
                                 hashlib.sha256(b.read()).hexdigest(), f"{name} różni się od kontroli testowej")

    def test_check_is_check28v2(self):
        turn = shop_turn("a kurtka i topór razem?")
        reply = "Kurtka z Frędzlami za {cena}. Razem wychodzi {cena}."
        self.assertEqual(S.check(turn, SYSTEM, reply, [], "v28", UNITS), V.check(turn, SYSTEM, reply, [], "v28", UNITS)[0])
        self.assertIn("suma-jednej-ceny", S.check(turn, SYSTEM, reply, [], "v28", UNITS))


class Sum(unittest.TestCase):
    def test_second_slot_is_the_sum(self):
        turn = shop_turn("a kurtka i topór razem ile?")
        reply = "Kurtka z Frędzlami, ciepła jak piec, za {cena}. Razem wychodzi {cena}, a frędzle pięknie się kołyszą."
        res = fix(turn, reply)
        self.assertTrue(res["repaired"], res)
        self.assertEqual(res["text"], "Kurtka z Frędzlami, ciepła jak piec, za {cena}. Frędzle pięknie się kołyszą.")
        self.assertEqual(res["after"], [])

    def test_sum_sentence_removed_whole(self):
        turn = shop_turn("ile za kurtkę i sakwę?")
        reply = "Kurtka z Frędzlami grzeje jak piec, kosztuje {cena}. Za wszystko razem policzę {cena}."
        res = fix(turn, reply)
        self.assertTrue(res["repaired"], res)
        self.assertEqual(res["text"], "Kurtka z Frędzlami grzeje jak piec, kosztuje {cena}.")

    def test_item_slot_swapped_to_its_ware(self):
        turn = shop_turn("a topór i kurtka?", info=False)
        reply = "Topór Drwala, ostry jak brzytwa, za {cena:kurtka_z_fredzlami}. Razem wychodzi {cena:kurtka_z_fredzlami}."
        res = fix(turn, reply)
        self.assertTrue(res["repaired"], res)
        self.assertEqual(res["text"], "Topór Drwala, ostry jak brzytwa, za {cena:topor_drwala}.")

    def test_ambiguous_not_repaired(self):
        # rzeczowniki towarów i „łącznie” w jednej klauzuli: suma czy cena? — bez naprawy
        turn = shop_turn("a topór i kurtka razem?")
        reply = "Kurtka z Frędzlami za {cena}. Topór i kurtka łącznie za {cena}."
        res = fix(turn, reply)
        self.assertFalse(res["repaired"], res)
        self.assertEqual(res["text"], reply)

    def test_sum_with_price_in_one_sentence_not_repaired(self):
        turn = shop_turn("ile za kurtkę i topór?")
        reply = "Kurtka z Frędzlami za {cena}, razem z toporem wychodzi {cena}."
        res = fix(turn, reply)
        self.assertFalse(res["repaired"], res)


class Unasked(unittest.TestCase):
    def test_trailing_price_sentence_removed(self):
        turn = hire_talk_turn("nie boisz się chodzić po bagnach?")
        reply = "Boję się, ale ktoś musi tam iść pierwszy. Gdybyś chciał mnie wynająć, moja służba kosztuje {dniowka}."
        res = fix(turn, reply)
        self.assertTrue(res["repaired"], res)
        self.assertEqual(res["text"], "Boję się, ale ktoś musi tam iść pierwszy.")

    def test_price_in_subordinate_clause_kept(self):
        turn = hire_talk_turn("idziesz ze mną czy nie?")
        reply = "Pójdę z tobą, jeśli dostanę {dniowka}. Bagna znam jak własną kieszeń."
        res = fix(turn, reply)
        self.assertFalse(res["repaired"], res)

    def test_next_sentence_depends_on_removed(self):
        turn = hire_talk_turn("dobrze ci się tu żyje?")
        reply = "Żyje się skromnie. Za dzień marszu biorę {dniowka}. Ale nie narzekam."
        res = fix(turn, reply)
        self.assertFalse(res["repaired"], res)


class Sentences(unittest.TestCase):
    def test_trailing_sentence_cut_to_limit(self):
        turn = shop_turn("piękna pogoda dziś", info=False)
        reply = "Piękna, prawda. Słońce grzeje. Kury się niosą. Wieczorem pewnie spadnie deszcz."
        self.assertFalse(fix(turn, reply)["repaired"])          # domyślnie bez cięcia: gra losuje ponownie
        res = fix(turn, reply, trim=True)
        self.assertTrue(res["repaired"], res)
        self.assertEqual(res["text"], "Piękna, prawda. Słońce grzeje. Kury się niosą.")

    def test_not_cut_through_a_price(self):
        turn = shop_turn("co polecasz?", info=False)
        reply = "Polecam sakwę. Mocna jest. Szyta podwójnie. Sakwa Wędrowca kosztuje {cena:sakwa_wedrowca}."
        res = fix(turn, reply, trim=True)
        self.assertFalse(res["repaired"], res)


class Agreement(unittest.TestCase):
    FORMS = ["krajcar", "krajcar", "krajcary", "krajcarów"]

    def test_fixed_after_za(self):
        self.assertEqual(S.agree_numbers("Za 22 krajcarów jest twój.", self.FORMS)[0], "Za 22 krajcary jest twój.")
        self.assertEqual(S.agree_numbers("Dostaniesz 3 krajcarów.", self.FORMS)[0], "Dostaniesz 3 krajcary.")
        self.assertEqual(S.agree_numbers("Kosztuje 5 krajcary.", self.FORMS)[0], "Kosztuje 5 krajcarów.")
        self.assertEqual(S.agree_numbers("Biorę za to 1 krajcarów.", self.FORMS)[0], "Biorę za to 1 krajcar.")

    def test_genitive_contexts_untouched(self):
        for text in ("Zejdę najwyżej do 22 krajcarów.", "Nie dam 3 krajcarów.", "Bez 24 krajcarów nie ruszę.",
                     "Za 12 krajcarów jest twój.", "Za 22 krajcary jest twój."):
            self.assertEqual(S.agree_numbers(text, self.FORMS)[0], text)

    def test_only_v27_in_guard(self):
        turn = shop_turn("ile?")
        res = S.guard(turn, SYSTEM, "Za {cena} jest twoja.", [], "v28", UNITS, forms=self.FORMS)
        self.assertEqual(res["changes"], [])


if __name__ == "__main__":
    unittest.main()
