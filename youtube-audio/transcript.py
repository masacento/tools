#!/usr/bin/env python3
from __future__ import annotations

import argparse
import os
import subprocess
import sys
import tempfile
from pathlib import Path


def _find_ffmpeg() -> str | None:
    return os.environ.get("FFMPEG") or _which("ffmpeg")


def _which(cmd: str) -> str | None:
    for path in os.environ.get("PATH", "").split(os.pathsep):
        candidate = Path(path) / cmd
        if candidate.exists() and os.access(candidate, os.X_OK):
            return str(candidate)
    return None


def _convert_to_wav(input_path: Path) -> Path:
    ffmpeg = _find_ffmpeg()
    if not ffmpeg:
        raise RuntimeError("ffmpeg not found; set FFMPEG or add ffmpeg to PATH")

    tmp = tempfile.NamedTemporaryFile(suffix=".wav", delete=False)
    tmp_path = Path(tmp.name)
    tmp.close()

    cmd = [
        ffmpeg,
        "-y",
        "-i",
        str(input_path),
        "-ac",
        "1",
        "-ar",
        "16000",
        str(tmp_path),
    ]
    subprocess.run(
        cmd, check=True, stdout=subprocess.DEVNULL, stderr=subprocess.DEVNULL
    )
    return tmp_path


def _load_model(model_name: str):
    try:
        from nemo.collections.asr.models import ASRModel
    except Exception as exc:  # pragma: no cover - import error guidance
        raise RuntimeError(
            "NeMo ASR not available. Install with: pip install 'nemo_toolkit[asr]'"
        ) from exc

    model = ASRModel.from_pretrained(model_name)
    try:
        import torch

        device = "cuda" if torch.cuda.is_available() else "cpu"
        model = model.to(device)
    except Exception:
        pass
    return model


def _transcribe(model, wav_path: Path) -> str:
    results = model.transcribe([str(wav_path)])
    if not results:
        return ""
    return results[0].strip()


def main() -> int:
    parser = argparse.ArgumentParser(
        description="Transcribe an MP3 using NVIDIA Parakeet v3 (NeMo)."
    )
    parser.add_argument("audio", type=Path, help="Input audio file (mp3 or wav).")
    parser.add_argument(
        "--model",
        default="nvidia/parakeet-tdt-0.6b-v3",
        help="NeMo model name (default: nvidia/parakeet-tdt-0.6b-v3).",
    )
    parser.add_argument(
        "--hf-token",
        help="Hugging Face token for gated/private models (sets HF_TOKEN/HUGGINGFACE_HUB_TOKEN).",
    )
    parser.add_argument(
        "--out",
        type=Path,
        default=Path("transcript.txt"),
        help="Output transcript path.",
    )
    args = parser.parse_args()

    if not args.audio.exists():
        raise FileNotFoundError(f"Audio file not found: {args.audio}")

    wav_path = None
    try:
        if args.audio.suffix.lower() != ".wav":
            wav_path = _convert_to_wav(args.audio)
        else:
            wav_path = args.audio

        if args.hf_token:
            os.environ.setdefault("HF_TOKEN", args.hf_token)
            os.environ.setdefault("HUGGINGFACE_HUB_TOKEN", args.hf_token)
        model = _load_model(args.model)
        text = _transcribe(model, wav_path)
        args.out.write_text(text + "\n", encoding="utf-8")
        print(text)
    finally:
        if wav_path and wav_path != args.audio and wav_path.exists():
            wav_path.unlink(missing_ok=True)

    return 0


if __name__ == "__main__":
    raise SystemExit(main())
