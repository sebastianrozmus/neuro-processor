"""Record the microphone until told to stop, then write what was said.

Usage: python3 listen.py --out FILE [--stop FILE] [--hint FILE]

Recording lasts until the process gets SIGINT or SIGTERM, or the stop file
appears (Windows has no SIGINT for other processes). The recognised text
(Polish, via a local Whisper model) is written to FILE and printed.

Whisper is made for sentences; a lone word is where it fails: "kot" comes
back as "CUT" and "tak" as nothing or as a caption from its training films.
So the language is fixed, the clip is padded with silence, the model is told
what is said in this game (the hint file: names of the people, things and
places on the screen), the known made-up captions are dropped, and a short
answer that is no Polish word is snapped to the closest word the game or
everyday talk knows.
"""
import argparse
import os
import signal
import sys
import tempfile
import threading
import unicodedata

RATE = 16000
MODEL = "large-v3-turbo"
MLX_MODEL = "mlx-community/whisper-large-v3-turbo"

# Words a player says alone, which Whisper gets wrong without a sentence.
SHORT = (
    "tak nie ok okej dobra dobrze zgoda kupuję biorę sprzedam ile cześć hej dzięki dziękuję "
    "proszę jasne pewnie no aha hmm kot pies miecz łuk tarcza zbroja topór nóż ziele "
    "mikstura złoto żegnaj wychodzę idę stop czekaj pomocy co kto gdzie kiedy dlaczego"
).split()

# Short English words Whisper writes for short Polish ones.
ENGLISH = set("cut cat cot coat talk tuck tack tag neat nay yes yeah okay no dough cheers hey sorry what".split())

# Captions Whisper learned from subtitled films and says over silence.
MADE_UP = (
    "dziękuję za obejrzenie", "dzięki za obejrzenie", "napisy stworzone", "napisy wykonane",
    "subskrybuj", "zasubskrybuj", "thanks for watching", "thank you for watching", "amara.org",
    "do zobaczenia w następnym", "tłumaczenie", "korekta",
)

# The stop signal may come at any moment, even while the libraries are
# still loading, so it is caught before anything else happens.
stop = {"now": False}


def halt(*_):
    stop["now"] = True


signal.signal(signal.SIGINT, halt)
signal.signal(signal.SIGTERM, halt)


def fold(text):
    text = unicodedata.normalize("NFD", text.lower().replace("ł", "l"))
    return "".join(c for c in text if c.isalnum() or c == " ").strip()


def distance(a, b):
    row = list(range(len(b) + 1))
    for i, ca in enumerate(a, 1):
        prev, row[0] = row[0], i
        for j, cb in enumerate(b, 1):
            prev, row[j] = row[j], min(row[j] + 1, row[j - 1] + 1, prev + (ca != cb))
    return row[-1]


def snap(text, vocabulary):
    """A one- or two-word answer that is no word of the game or of everyday
    talk is replaced by the closest one, when it is close enough."""
    words = text.strip(" .,!?").split()
    if not words or len(words) > 2:
        return text
    folded = fold(" ".join(words))
    known = {fold(w): w for w in vocabulary if w}
    if folded in known:
        return text
    # Only what Whisper heard as English is snapped: "CUT", "talk", "neat".
    # A real Polish word near a known one ("dom" by "kot") stays as it is.
    raw = " ".join(words)
    english = raw.isupper() and len(raw) > 1 or any(c in folded for c in "qvx") or folded in ENGLISH
    if not english:
        return text
    best, score = None, 99
    for key, word in known.items():
        d = distance(folded, key)
        if d < score:
            best, score = word, d
    # "cut" is "kot" (2), "tag" is "tak" (1); a long word may be off by more.
    if best and score <= max(1, len(folded) // 3 + 1):
        return best
    return text


def made_up(text):
    low = text.lower()
    return any(phrase in low for phrase in MADE_UP)


# --- dll ---
# On Windows the CUDA libraries come as pip packages (nvidia-cublas-cu12,
# nvidia-cudnn-cu12) whose DLLs are not on the path; ctranslate2 is shown them.
if os.name == "nt":
    import glob as _glob
    import site as _site

    for _root in _site.getsitepackages():
        for _bin in _glob.glob(os.path.join(_root, "nvidia", "*", "bin")):
            os.add_dll_directory(_bin)
            os.environ["PATH"] = _bin + os.pathsep + os.environ.get("PATH", "")
# --- dll ---


class Recognizer:
    """Loads the model in the background while the player is still talking."""

    def __init__(self):
        self.model, self.kind, self.error = None, "", None
        self.thread = threading.Thread(target=self.load, daemon=True)
        self.thread.start()

    def load(self):
        try:
            from faster_whisper import WhisperModel

            try:
                self.model = WhisperModel(MODEL, device="cuda", compute_type="float16")
            except Exception:  # noqa: BLE001 - no CUDA libraries: the processor will do
                self.model = WhisperModel(MODEL, device="cpu", compute_type="int8")
            self.kind = "faster"
        except ImportError:
            try:
                import mlx_whisper  # noqa: F401 - Apple's own, on a Mac

                self.kind = "mlx"
            except ImportError as error:
                self.error = error

    def transcribe(self, audio, hint):
        self.thread.join()
        if self.error:
            raise RuntimeError("brak faster-whisper; uruchom tools/speech/setup-hearing") from self.error
        prompt = "Rozmowa w polskiej grze fabularnej. " + hint
        if self.kind == "mlx":
            import mlx_whisper
            import soundfile as sf

            path = os.path.join(tempfile.gettempdir(), "neuro-listen.wav")
            sf.write(path, audio, RATE)
            result = mlx_whisper.transcribe(path, path_or_hf_repo=MLX_MODEL, language="pl", initial_prompt=prompt,
                                            condition_on_previous_text=False, temperature=0.0)
            return " ".join(result.get("text", "").split())
        segments, _ = self.model.transcribe(
            audio, language="pl", task="transcribe", beam_size=5, temperature=0.0, initial_prompt=prompt,
            condition_on_previous_text=False, without_timestamps=True, vad_filter=False)
        kept = [s.text for s in segments if not (s.no_speech_prob > 0.6 and s.avg_logprob < -1.0)]
        return " ".join(" ".join(kept).split())


def main():
    parser = argparse.ArgumentParser()
    parser.add_argument("--out", required=True)
    parser.add_argument("--stop", default="")
    parser.add_argument("--hint", default="")
    parser.add_argument("--max-seconds", type=int, default=60)
    args = parser.parse_args()

    import numpy as np
    import sounddevice as sd

    hint = ""
    if args.hint and os.path.exists(args.hint):
        with open(args.hint, encoding="utf-8") as handle:
            hint = " ".join(handle.read().split())[:600]

    chunks = []

    def collect(indata, frames, time, status):
        chunks.append(indata.copy())
        if len(chunks) * frames >= RATE * args.max_seconds:
            stop["now"] = True

    recognizer = None
    with sd.InputStream(samplerate=RATE, channels=1, dtype="float32", callback=collect):
        # The game waits for this line before it lets the player stop.
        print("recording", flush=True)
        recognizer = Recognizer()

        while not stop["now"]:
            if args.stop and os.path.exists(args.stop):
                break
            sd.sleep(50)

    if not chunks:
        open(args.out, "w").close()
        return

    audio = np.concatenate(chunks)[:, 0]

    # Too short, or silence (a muted or denied microphone): Whisper would
    # only make something up.
    peak = float(np.abs(audio).max()) if len(audio) else 0.0
    if len(audio) < RATE // 4 or peak < 0.01:
        open(args.out, "w").close()
        return

    # A quiet word is raised, and silence around it gives Whisper the frame
    # of a sentence: a word cut at the very start is the one it misreads.
    audio = (audio / peak * 0.8).astype("float32")
    pad = np.zeros(int(RATE * 0.5), dtype="float32")
    audio = np.concatenate([pad, audio, pad])

    text = recognizer.transcribe(audio, hint)
    if made_up(text):
        text = ""
    text = snap(text, SHORT + hint.replace(",", " ").replace(".", " ").split())

    with open(args.out, "w", encoding="utf-8") as handle:
        handle.write(text)
    print(text)


if __name__ == "__main__":
    try:
        main()
    except Exception as error:  # noqa: BLE001 - the game shows this message to the player
        print(f"listen: {error}", file=sys.stderr)
        sys.exit(1)
