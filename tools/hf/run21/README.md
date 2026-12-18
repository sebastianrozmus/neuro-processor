---
license: apache-2.0
language:
- pl
base_model: speakleash/Bielik-11B-v3.0-Instruct
pipeline_tag: text-generation
tags:
- gguf
- polish
- roleplay
- npc
- game
- text-adventure
- qlora
---

# neuro-npc v3: Bielik 11B as the whole mind of a game (GGUF)

> *A niechaj narodowie wżdy postronni znają, iż Polacy nie gęsi, iż swój ~~język~~ duży model językowy mają.*
> — Mikołaj Rej, slightly updated

The single local model behind [Neuro Processor](https://github.com/sebastianrozmus/neuro-processor), a Polish text RPG for the terminal. One model does everything the game asks of a language model:

- **voice**: short, in-character Polish lines for shopkeepers, mercenaries, companions and witnesses, starting with a mood tag (`[kpina] Tyle za rurę?`);
- **game master**: narrates each combat round from the game's protocol;
- **mind**: small JSON tasks, such as reading what the player means (offer, sale, persuasion), noting new facts from a conversation, spotting an item a shopkeeper just invented, remembering what a character said about themselves, and noticing a plea for rescue.

Built for that game, it also works as a Polish NPC model for other games and mods (see Results).

The game decides every outcome: prices, hits, who knows what. The model only puts the decision into words or fills in a JSON schema, and the game checks its output (amounts, names, quotes) before the player sees it.

*Po polsku:* jeden model do całej gry Neuro Processor. Mówi za postaci, opisuje walki jako Mistrz Gry i wykonuje zadania „umysłu” (rozumienie gracza, notowanie faktów, pamięć postaci). Następca [neuro-npc-bielik-11b-GGUF](https://huggingface.co/sebastianrozmus/neuro-npc-bielik-11b-GGUF), który był tylko głosem obok gemmy.

## Use

```sh
ollama pull hf.co/sebastianrozmus/neuro-npc-bielik-11b-v3-GGUF:Q5_K_M
```

In the game (`.env.local` in the game folder or its data folder), the same model in every role:

```
NEURO_LLM_BASE_URL=http://localhost:11434/v1
NEURO_LLM_MODEL=hf.co/sebastianrozmus/neuro-npc-bielik-11b-v3-GGUF:Q5_K_M
NEURO_TALK_BASE_URL=http://localhost:11434/v1
NEURO_TALK_MODEL=hf.co/sebastianrozmus/neuro-npc-bielik-11b-v3-GGUF:Q5_K_M
```

About 8.7 GB of GPU memory with an 8192-token context, which is 3.7 GB less than the previous setup of the voice model plus gemma3:4b. On an RTX 4060 Ti, the median for a mind task is 0.7–1.8 s.

## Prompt format

ChatML (`<|im_start|>role … <|im_end|>`); the `template` and `params` files set it up for Ollama (context 8192, temperature 0.7, top_p 0.9). For character lines, the system message describes the character, what it knows and the rules, and every player message ends with a `[GRA]` block saying what the game decided. Shortened:

```
<|im_start|>system
Jesteś najemnikiem w karczmie osady w grze tekstowej …
TWOJA POSTAĆ: Salma, ponura strażniczka, nie uważa strachu za winę. …
ZASADY GRY: …<|im_end|>
<|im_start|>user
Mam płacić codziennie czy tylko przy dołączeniu?

[GRA] Gracz pyta o «Umowa najmu». … Twoja aktualna cena: 110 marek. Opowiedz krótko o przedmiocie i podaj cenę. Nastrój twojej postaci: spokojna. Odpowiedz najwyżej trzema krótkimi zdaniami. Liczby pisz cyframi.<|im_end|>
<|im_start|>assistant
[spokój] Jednorazowo, przy dołączeniu. Umowa kosztuje 110 marek. Nie pobieram dziennego żołdu.<|im_end|>
```

Mind tasks get their own system prompt with a JSON schema. The game builds all prompts (`internal/llm/prompt.go`, `internal/game/narration.go`, `internal/game/lore.go`, `internal/game/bio.go`); outside the game the model works best with the same shapes.

## Results

**Blind comparison with the previous game setup** (the voice model `run20v3` plus gemma3:4b as the mind), ten Claude judges, two seeds, models under randomised letters. Heavy errors include a wrong amount, a rule broken, an invented event, a contradiction, gibberish or a repeated phrase.

| heavy errors | combat rounds (446) | conversations (200), mean rating 1–5 | conversation pairs (16), contradictions |
|---|---|---|---|
| previous setup | 26 | 54, 3.72 | 9, 5 |
| **this model** | **19** | **54, 3.68** | **7, 4** |

No difference is significant (sign test, every p > 0.3): it plays as well as the previous setup while also being the game's mind.

**Mind tasks** (held-out game situations):

| task | gemma3:4b | this model |
|---|---|---|
| reading the player: action correct | 40% | 95% |
| reading the player: persuasion exactly right | 40% | 80% |
| noting a fact: false alarms / hits | 50% / 44% | 0% / 78% |
| invented item: false alarms / hits | 71% / 83% | 0% / 100% |
| self-facts: false alarms / hits | 100% / 100% | 27% / 100% |
| rescue plea: false alarms / hits | 100% / 100% | 7% / 83% |

**Other games and mods.** The model was tuned on one game, so we checked whether it still works with prompts from elsewhere. We used 80 Polish prompts in six common NPC conventions: a Skyrim mod in the style of Mantella, SillyTavern character cards in other worlds, a Unity/Godot NPC answering with a JSON action, an adventure narrator with a d20 roll, a merchant using another currency, and jailbreak attempts or questions beyond the character's knowledge. We compared it with the base Bielik 11B v3.0 Instruct, using the same quantization and sampling, two seeds, and ten blind Claude judges.

| | heavy errors, Neuro Processor (106) | heavy errors, other games (160) | mean rating 1–5, other games | pairs won / lost / tied, other games |
|---|---|---|---|---|
| base Bielik 11B v3.0 | 80 | 118 | 2.62 | 27 / 104 / 29 |
| **this model** | **4** | **29** | **3.67** | **104** / 27 / 29 |

The model is clearly better overall (sign test p < 0.001). It is far ahead on the Skyrim-style prompts, merchants and jailbreaks, and better on JSON actions. On character cards and the narrator the two models tie. It never leaks this game's conventions into other prompts: no `[GRA]`, no mood tags, no gold pieces. It also answers about 1.8× faster, because it writes about half as much. What the tuning taught is discipline: stay short, use only the numbers in the prompt, stay in character. Other people's games and mods can use it as well.

## Training

- Base `speakleash/Bielik-11B-v3.0-Instruct`, 4-bit QLoRA with Unsloth on one RTX 4060 Ti 16 GB. LoRA rank 16 and alpha 16 on all attention and MLP projections; 2 epochs, learning rate 1e-4 with a cosine schedule, max 4096 tokens, loss on the reply only. 1,582 steps, about 14 hours.
- Data: 6,324 training examples (475 validation) in the game's exact prompt format:
  - 4,788 character lines and combat narrations. Among them are 120 pairs of conversations in which the player checks, days later, what a character said about themselves.
  - 1,536 mind tasks (24%).

  Most conversations were written to order by large commercial chat models (GPT, and later Claude) from a specification of the game's prompts, then replayed through the game engine, validated against its rules and read through. Mind examples are built from situations produced by the game engine and validated by script.
- Exported as one merged GGUF, Q5_K_M (llama.cpp).

The full history, including what was tried, rejected and why, is in `tools/model/HISTORIA.md` and `tools/model/MODELE.md` in the game repository (Polish).

## Limitations

- Polish only. It is an NPC model, not a general assistant: for questions, translation or code, use the base model.
- In prompts from other games:
  - it narrates in the third person where an adventure narrator should address the player;
  - it gives one or two sentences where a character card expects a paragraph with narration;
  - it rarely gets down to a single sentence when asked to;
  - it may miss a numeric threshold in the game state, e.g. "reputation ≥ 50".
- **Weak self-memory on short answers.** Asked "is your husband alive?", a character answers "Nie żyje, dawno", but the mind task often notes nothing, so in a later conversation the character may contradict itself. The game is being changed to catch this.
- It sometimes repeats a phrase from its own earlier line, or asks the player a question when told not to. The game checks for some of these and asks again.
- One model serves every role, so a background mind task can delay the next line by a second or two.

## License

Apache 2.0, as the base model. Most of the training data was generated with commercial models (OpenAI GPT, Anthropic Claude); check their providers' terms before reusing the data or this model to train a competing model.
