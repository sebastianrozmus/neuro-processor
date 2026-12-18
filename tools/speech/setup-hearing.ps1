# Rozpoznawanie mowy (F5 w grze) na Windows: faster-whisper large-v3-turbo w
# środowisku gry %APPDATA%\neuro-processor\venv, z bibliotekami CUDA dla karty
# NVIDIA (bez nich model działa na procesorze, wolniej). Uruchom raz:
#
#   powershell -ExecutionPolicy Bypass -File tools\speech\setup-hearing.ps1
#
# Potrzebny uv (https://docs.astral.sh/uv/) albo Python 3.11 z python.org.
$ErrorActionPreference = "Stop"

$data = Join-Path $env:APPDATA "neuro-processor"
$venv = Join-Path $data "venv"
$python = Join-Path $venv "Scripts\python.exe"
New-Item -ItemType Directory -Force $data | Out-Null

$uv = [bool](Get-Command uv -ErrorAction SilentlyContinue)
if (-not (Test-Path $python)) {
    if ($uv) { uv venv --python 3.11 --quiet $venv }
    else { py -3.11 -m venv $venv; & $python -m pip install --quiet --upgrade pip }
}

function Install([string[]]$packages) {
    if ($uv) { uv pip install --quiet --python $python @packages }
    else { & $python -m pip install --quiet @packages }
    if ($LASTEXITCODE) { throw "instalacja nie powiodła się: $packages" }
}

Install @("faster-whisper", "sounddevice", "soundfile", "numpy")
# ctranslate2 (pod faster-whisper) szuka cuBLAS 12 i cuDNN 9; listen.py
# dokłada ich katalogi do ścieżki DLL sam.
Install @("nvidia-cublas-cu12", "nvidia-cudnn-cu12==9.*")

Write-Host "Pobieram model rozpoznawania mowy (pierwszy raz, ok. 1,6 GB)..."
@'
import glob, os, site
for root in site.getsitepackages():
    for path in glob.glob(os.path.join(root, "nvidia", "*", "bin")):
        os.add_dll_directory(path)
        os.environ["PATH"] = path + os.pathsep + os.environ.get("PATH", "")
from faster_whisper import WhisperModel
try:
    WhisperModel("large-v3-turbo", device="cuda", compute_type="float16")
    print("Model gotowy, na karcie graficznej.")
except Exception as error:
    WhisperModel("large-v3-turbo", device="cpu", compute_type="int8")
    print("Model gotowy, na procesorze (CUDA:", error, ")")
'@ | & $python -

Write-Host "Gotowe. W grze F5 włącza i wyłącza mikrofon."
