#!/bin/sh
# Rozpoznawanie mowy (F5 w grze) na Linuksie i macOS: faster-whisper
# large-v3-turbo (na Macu z procesorem Apple: mlx-whisper) w środowisku gry
# ~/.config/neuro-processor/venv (macOS: ~/Library/Application Support/neuro-processor/venv).
# Uruchom raz: sh tools/speech/setup-hearing.sh
set -e
case "$(uname)" in
Darwin) data="$HOME/Library/Application Support/neuro-processor" ;;
*) data="${XDG_CONFIG_HOME:-$HOME/.config}/neuro-processor" ;;
esac
venv="$data/venv"
mkdir -p "$data"
[ -x "$venv/bin/python" ] || python3 -m venv "$venv"
"$venv/bin/pip" install --quiet --upgrade pip
if [ "$(uname)" = Darwin ] && [ "$(uname -m)" = arm64 ]; then
	"$venv/bin/pip" install --quiet mlx-whisper sounddevice soundfile numpy
else
	"$venv/bin/pip" install --quiet faster-whisper sounddevice soundfile numpy
fi
echo "Gotowe. W grze F5 włącza i wyłącza mikrofon (model pobierze się przy pierwszym użyciu)."
