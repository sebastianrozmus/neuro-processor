"""Labels the intent benchmark with a basal model behind basal-serve.

Every line of internal/game/testdata/intents/intents.jsonl becomes one
`choice` question on /v1/systemone; the answer is one verb label from the
game's Verb set (or "talk" for plain conversation). Output: one JSON line
per utterance with the label and the wall time of the request, read by
TestIntents through INTENTS_PRED.

    basal-serve --model ./basal-2.0-mini-GGUF --mode gguf --gguf .../basal-2.0-mini-Q8_0.gguf --port 8000
    python basal_intents.py --url http://127.0.0.1:8000/v1/systemone --out pred-basal-2.0-mini.jsonl

basal-1.x models take at most 10 options per question: --two-stage asks for
a group first and the verb inside that group second.
"""

import argparse
import json
import time
import urllib.request

STATE = (
    "Gracz w tekstowej grze RPG po polsku wpisał albo powiedział do mikrofonu (możliwe literówki, "
    "brak polskich znaków, błędy rozpoznawania mowy, słowa angielskie i z gier): «{text}»"
)
QUESTION = "Jakie polecenie gry chce wydać gracz? Jeśli to zwykła rozmowa, pytanie albo komentarz, wybierz talk."

VERBS = {
    "attack": "atak na wroga (atakuj, bij, uderz, tnij, przyłóż mu)",
    "cast": "rzucenie zaklęcia (rzuć kulę ognia, czaruj)",
    "heal": "leczenie (ulecz, opatrz rany, heal)",
    "flee": "ucieczka z walki (uciekaj, w nogi, wycofaj się)",
    "stance": "postawa w walce: obrona, natarcie albo unik (garda, zasłoń się, uchylaj się)",
    "spare": "oszczędzenie pokonanego wroga, który prosi o litość (oszczędź, daruj życie, puść wolno, mercy)",
    "execute": "dobicie pokonanego wroga, który prosi o litość (dobij, wykończ, fatality, finish him)",
    "auto": "automatyczna walka (autowalka, niech walczy sam)",
    "go": "ruch w kierunku (idź na północ, południe, wschód, zachód)",
    "look": "rozejrzenie się, opis otoczenia (rozejrzyj się, gdzie jestem)",
    "take": "podniesienie przedmiotu (podnieś, weź, loot)",
    "drop": "upuszczenie przedmiotu (upuść, wyrzuć)",
    "use": "użycie przedmiotu (użyj, wypij, załóż, zjedz)",
    "open": "otwarcie czegoś (otwórz skrzynię, drzwi)",
    "rest": "odpoczynek, sen (odpocznij, prześpij się)",
    "wait": "czekanie (czekaj, poczekaj)",
    "follow": "śledzenie kogoś (śledź, idź za nim)",
    "visit": "wejście do budynku albo rozmowa i handel z kimś (idź do karczmy, porozmawiaj, kup)",
    "hire": "najęcie najemnika (najmij, zwerbuj)",
    "dismiss": "odprawienie towarzysza (odpraw, zwolnij)",
    "give": "danie przedmiotu towarzyszowi (daj X Y)",
    "takeback": "odebranie przedmiotu towarzyszowi (odbierz X od Y)",
    "show": "karta towarzysza (pokaż Y)",
    "say": "polecenie, by bohater coś powiedział na głos (powiedz X, krzyknij X)",
    "accuse": "oskarżenie podejrzanego (oskarż, aresztuj)",
    "code": "wpisanie kodu albo hasła",
    "accept": "przyjęcie zlecenia (przyjmij, biorę)",
    "quest": "lista zleceń",
    "journal": "dziennik, notatki",
    "bag": "plecak, ekwipunek",
    "bestiary": "bestiariusz",
    "save": "zapis gry",
    "help": "pomoc, lista poleceń",
    "quit": "wyjście z gry",
    "talk": "zwykła rozmowa, pytanie, komentarz, nie polecenie",
}

GROUPS = {
    "fight": ("walka: atak, zaklęcie, leczenie, ucieczka, postawa, autowalka",
              ["attack", "cast", "heal", "flee", "stance", "auto"]),
    "mercy": ("los pokonanego wroga, który prosi o litość: oszczędzić albo dobić", ["spare", "execute"]),
    "move": ("ruch i otoczenie: idź, rozejrzyj się, otwórz, odpocznij, czekaj, śledź",
             ["go", "look", "open", "rest", "wait", "follow"]),
    "items": ("przedmioty: podnieś, upuść, użyj, daj, odbierz, plecak",
              ["take", "drop", "use", "give", "takeback", "bag"]),
    "people": ("ludzie: budynek, rozmowa, handel, najem, odprawa, karta towarzysza, powiedz, oskarż",
               ["visit", "hire", "dismiss", "show", "say", "accuse"]),
    "meta": ("gra: kod, zlecenia, przyjęcie zlecenia, dziennik, bestiariusz, zapis, pomoc, wyjście",
             ["code", "quest", "accept", "journal", "bestiary", "save", "help", "quit"]),
    "talk": ("zwykła rozmowa, pytanie, komentarz, nie polecenie", []),
}


def ask(url, text, criteria):
    body = {
        "state": STATE.format(text=text),
        "questions": {"intent": {"type": "choice", "instructions": QUESTION, "criteria": criteria}},
    }
    req = urllib.request.Request(url, json.dumps(body).encode(), {"content-type": "application/json"})
    with urllib.request.urlopen(req, timeout=600) as resp:
        answer = json.load(resp)
    return answer["intent"]["choice"] if "intent" in answer else answer["answers"]["intent"]["choice"]


def label(url, text, two_stage, verbs_text):
    if not two_stage:
        return ask(url, text, verbs_text)
    group = ask(url, text, {k: v[0] for k, v in GROUPS.items()})
    verbs = GROUPS[group][1]
    if not verbs:
        return "talk"
    return ask(url, text, {v: verbs_text[v] for v in verbs})


def main():
    p = argparse.ArgumentParser()
    p.add_argument("--url", default="http://127.0.0.1:8000/v1/systemone")
    p.add_argument("--data", default="internal/game/testdata/intents/intents.jsonl")
    p.add_argument("--out", required=True)
    p.add_argument("--two-stage", action="store_true")
    p.add_argument("--warmup", type=int, default=1)
    p.add_argument("--criteria", choices=["full", "short"], default="short",
                   help="short drops the examples in brackets: the prompt is about half as long on a CPU")
    a = p.parse_args()

    verbs_text = VERBS if a.criteria == "full" else {k: v.split(" (")[0] for k, v in VERBS.items()}
    cases = [json.loads(l) for l in open(a.data, encoding="utf-8") if l.strip()]
    for c in cases[: a.warmup]:
        label(a.url, c["text"], a.two_stage, verbs_text)

    with open(a.out, "w", encoding="utf-8") as out:
        for c in cases:
            start = time.perf_counter()
            got = label(a.url, c["text"], a.two_stage, verbs_text)
            ms = 1000 * (time.perf_counter() - start)
            out.write(json.dumps({"text": c["text"], "label": got, "ms": round(ms, 1)}, ensure_ascii=False) + "\n")
            out.flush()
            print(f"{ms:7.0f} ms  {got:9s} {c['gold']:9s} {c['text']}", flush=True)


if __name__ == "__main__":
    main()
