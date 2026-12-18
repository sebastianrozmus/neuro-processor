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
- dpo
---

# neuro-npc: Bielik 11B as the whole mind of a game (GGUF)

> *A niechaj narodowie wżdy postronni znają, iż Polacy nie gęsi, iż swój ~~język~~ duży model językowy mają.*
> — Mikołaj Rej, slightly updated

The single local model behind [Neuro Processor](https://github.com/sebastianrozmus/neuro-processor), a Polish text RPG for the terminal. One model does everything the game asks of a language model:

- **voice**: short, in-character Polish lines for shopkeepers, mercenaries, companions and witnesses, starting with a mood tag (`[kpina] Tyle za rurę?`);
- **game master**: narrates each combat round from the game's protocol;
- **mind**: small JSON tasks, such as reading what the player means (offer, sale, persuasion), noting new facts from a conversation, spotting an item a shopkeeper just invented, remembering what a character said about themselves, and noticing a plea for rescue.

It was built for that game, but about a fifth of its training data comes from other NPC conventions, so it also works as a Polish NPC model for other games and mods (see Results).

The game decides every outcome: prices, hits, who knows what. The model only puts the decision into words or fills in a JSON schema, and the game checks its output (amounts, names, quotes) before the player sees it.

*Po polsku:* jeden model do całej gry Neuro Processor. Mówi za postaci, opisuje walki jako Mistrz Gry i wykonuje zadania „umysłu” (rozumienie gracza, notowanie faktów, pamięć postaci). Działa też z promptami z innych gier i modów (Skyrim/Mantella, karty SillyTavern, NPC odpowiadający JSON-em, narrator przygody).

## Use

```sh
ollama pull hf.co/rozmus/neuro-npc-bielik-11b-v3-GGUF:Q5_K_M
```

In the game (`.env.local` in the game folder or its data folder), the same model in every role:

```
NEURO_LLM_BASE_URL=http://localhost:11434/v1
NEURO_LLM_MODEL=hf.co/rozmus/neuro-npc-bielik-11b-v3-GGUF:Q5_K_M
NEURO_TALK_BASE_URL=http://localhost:11434/v1
NEURO_TALK_MODEL=hf.co/rozmus/neuro-npc-bielik-11b-v3-GGUF:Q5_K_M
NEURO_WORLD_MODEL=hf.co/rozmus/neuro-npc-bielik-11b-v3-GGUF:Q5_K_M
```

About 8.7 GB of GPU memory with an 8192-token context. On an RTX 4060 Ti a reply takes about 1.9 s on average.

## Prompt format

ChatML (`<|im_start|>role … <|im_end|>`); the `template` and `params` files set it up for Ollama (context 8192, temperature 0.7, top_p 0.9, no repeat penalty). For character lines, the system message describes the character, what it knows and the rules, and every player message ends with a `[GRA]` block saying what the game decided. Shortened:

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

Mind tasks get their own system prompt with a JSON schema; keep the schema's keys in the order the game sends them. The game builds all prompts (`internal/llm/prompt.go`, `internal/game/narration.go`, `internal/game/lore.go`, `internal/game/bio.go`); outside the game the model works best with the same shapes.

## Results

**Blind comparison with the previous version** (run21, the earlier one-model setup of the game). Two Claude judges (Opus and Sonnet) rated every reply without knowing which model wrote it, and a third judge settled disagreements. Heavy errors include a wrong amount, a rule broken, an invented event, a contradiction, gibberish or a repeated phrase. Sign test on pairs.

| part | items | heavy errors, previous / **this model** | pairs won / lost / tied | p |
|---|---|---|---|---|
| conversations | 420 | 148.2 / **92.0** | 210 / 133 / 77 | < 0.0001 |
| combat rounds | 669 | 40.0 / **26.0** | 35 / 22 / 612 | 0.11 |
| conversation pairs (player checks days later what a character said) | 32 | 14.2 / **5.5**; contradictions 5.5 / **2.0** | 17 / 9 / 6 | 0.17 |
| prompts from other games and mods | 320 | 141.3 / **61.2** | 169 / 90 / 61 | < 0.0001 |
| independent test set written by another model (GPT) | 240 | 86.5 / **57.5** | 110 / 74 / 56 | 0.0097 |

It is better in every part, significantly so in conversations, in other games' prompts and on the independent test set. Nothing is significantly worse. The adventure narrator improved the most: 74.8 heavy errors out of 88 prompts dropped to 11.3, and it now keeps the person (*ty* or third person) the prompt asks for.

**Mind tasks** (held-out game situations, with the game's own filters):

| task | previous | this model |
|---|---|---|
| remembering self-facts: hits / false alarms | 29/56 / 13/90 | 55/56 / 4/90 |
| self-facts from short, elliptical answers: hits / false alarms | 14/23 / 1/29 | 20/23 / 1/29 |
| noting a fact: false alarms | 0/14 | 0/14 |
| invented item: hits / false alarms | 6/6 / 0/14 | 6/6 / 0/14 |
| reading the player: action correct | 95% | 100% |

The self-fact false alarms of this model (4/90 and 1/29) are measured with the game's newer filter; without it they were 8/90 and 3/29.

**Other games and mods.** The prompts cover six common Polish NPC conventions: a Skyrim mod in the style of Mantella, SillyTavern character cards in other worlds, a Unity/Godot NPC answering with a JSON action, an adventure narrator with a d20 roll, a merchant using another currency, and jailbreak attempts or questions beyond the character's knowledge. None of these prompts were in the training data. The model never leaks this game's conventions into them: no `[GRA]`, no mood tags, no game currency.

**General role-play and abilities.**

| benchmark | base Bielik 11B v3.0 | previous | **this model** |
|---|---|---|---|
| PingPong-PL (64 role-play conversations, two Claude judges, 1–5) | 3.34 | 3.91 | **4.05** |
| EQ-Bench PL | 75.9 | | 76.4 |
| MT-Bench PL | 5.96 | | 5.98 |

On PingPong-PL it wins 55 of 63 decided conversations against the base model (p < 0.001). The tuning did not cost the base model's general abilities.

## Training

Two stages on one RTX 4060 Ti 16 GB, with Unsloth:

1. **SFT.** Base `speakleash/Bielik-11B-v3.0-Instruct`, 4-bit QLoRA, LoRA rank 16 and alpha 16 on all attention and MLP projections; 2 epochs, learning rate 1e-4 with a cosine schedule, max 4096 tokens, loss on the reply only. 2,244 steps, about 18 hours. Data: 8,975 training examples (572 validation) in the exact prompt formats:
   - 50% character lines from the game, 12% combat narration, 20% mind tasks;
   - 18% prompts in other games' conventions (character cards, Mantella, JSON actions, narrator, merchants with prices computed by script, jailbreaks, length limits).
2. **DPO** on the merged SFT model: about 670 preference pairs, learning rate 5e-5, beta 0.1, 1 epoch. 390 pairs come from the model's own answers, judged by Claude and reviewed by hand. About 280 pairs set a correct reference answer against one of the model's answers with a heavy error.

Most conversations were written to order by large commercial chat models (GPT and Claude) from a specification of the game's prompts, then replayed through the game engine, validated against its rules and read through. Mind examples are built from situations produced by the game engine and validated by script. Test worlds and test sets were kept out of the training data by an automatic overlap check.

Exported as one merged GGUF, Q5_K_M (llama.cpp).

The full history, including what was tried, rejected and why, is in `tools/model/HISTORIA.md` and `tools/model/MODELE.md` in the game repository (Polish).

## Limitations

- Polish only. It is an NPC model, not a general assistant: for questions, translation or code, use the base model.
- Merchants in other games' prompts: when it has to compute a discount or change itself, it sometimes gets the arithmetic wrong. Give it the final numbers in the prompt where you can.
- In long role-play it can fall into loops (copying its own earlier turn), and it may take over the role when the user writes the character's lines. Dialect or archaic Polish stylization is weak.
- Self-memory is much better than in the previous version, but a character can still occasionally contradict what it said in an earlier conversation, or note a fact that was only implied.
- One model serves every role, so a background mind task can delay the next line by a second or two.

## License

Apache 2.0, as the base model. Most of the training data was generated with commercial models (OpenAI GPT, Anthropic Claude); check their providers' terms before reusing the data or this model to train a competing model.
