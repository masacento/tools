#!/usr/bin/env python3
"""
Video Transcription Script using Faster Whisper
Transcribes video files to text using OpenAI Whisper (faster-whisper implementation)
"""

import argparse
import os
import subprocess
import sys
from pathlib import Path


def extract_audio(video_path, audio_path):
    """
    Extract audio from video file using FFmpeg
    """
    print(f"Extracting audio from {video_path}...")

    cmd = [
        "ffmpeg",
        "-i",
        video_path,
        "-vn",  # No video
        "-acodec",
        "pcm_s16le",  # PCM 16-bit little-endian
        "-ar",
        "16000",  # Sample rate 16kHz
        "-ac",
        "1",  # Mono audio
        "-y",  # Overwrite existing file
        audio_path,
    ]

    try:
        result = subprocess.run(cmd, check=True, capture_output=True, text=True)
        print(f"✓ Audio extracted successfully: {audio_path}")
        return True
    except subprocess.CalledProcessError as e:
        print(f"✗ Error extracting audio: {e}")
        if e.stderr:
            print(f"stderr: {e.stderr}")
        return False


def transcribe_with_whisper(audio_path, model_size="base", language=None):
    """
    Transcribe audio using faster-whisper
    """
    print(f"\nLoading faster-whisper model...")
    print(f"Model size: {model_size}")

    try:
        from faster_whisper import WhisperModel
    except ImportError:
        print("\n✗ faster-whisper not installed.")
        print("Install with: pip install faster-whisper")
        return None

    try:
        # Load model
        print(f"Loading Whisper model (this may take a moment)...")
        model = WhisperModel(model_size, device="cpu", compute_type="int8")

        # Transcribe
        print("Transcribing audio... (this may take a while)")
        print("-" * 60)

        segments, info = model.transcribe(
            audio_path,
            beam_size=5,
            language=language,
            vad_filter=True,  # Voice Activity Detection for better accuracy
        )

        print(
            f"✓ Detected language: {info.language} (probability: {info.language_probability:.2f})"
        )
        print("-" * 60)

        # Build transcription
        transcription = ""
        for i, segment in enumerate(segments, 1):
            text = segment.text.strip()
            if text:
                transcription += text + " "
                # Show progress every 10 segments
                if i % 10 == 0:
                    print(f"Processed {i} segments...")

        print(f"\n✓ Transcription completed")
        return transcription.strip()

    except Exception as e:
        print(f"✗ Error with faster-whisper: {type(e).__name__}: {e}")
        return None


def save_transcription(transcription, output_path):
    """
    Save transcription to text file
    """
    try:
        with open(output_path, "w", encoding="utf-8") as f:
            f.write(transcription)

        print(f"\n✓ Transcription saved to: {output_path}")

        # Show stats
        word_count = len(transcription.split())
        char_count = len(transcription)

        print(f"\nTranscription Statistics:")
        print(f"  Characters: {char_count:,}")
        print(f"  Words: {word_count:,}")
        if word_count > 0:
            print(f"  Estimated reading time: {word_count / 200:.1f} minutes")

        return True
    except Exception as e:
        print(f"✗ Error saving transcription: {e}")
        return False


def main():
    parser = argparse.ArgumentParser(
        description="Transcribe video files using faster-whisper (OpenAI Whisper)"
    )
    parser.add_argument("video_file", help="Path to the video file to transcribe")
    parser.add_argument(
        "-o",
        "--output",
        help="Output transcript file path (default: transcript.txt)",
        default="transcript.txt",
    )
    parser.add_argument(
        "-m",
        "--model",
        choices=["tiny", "base", "small", "medium", "large-v1", "large-v2", "large-v3"],
        default="base",
        help="Whisper model size (default: base). Use 'tiny' for speed, 'large-v3' for best accuracy.",
    )
    parser.add_argument(
        "-l",
        "--language",
        help="Language code (e.g., 'en', 'ja', 'auto'). Default: auto-detect",
        default=None,
    )

    args = parser.parse_args()

    # Check if video file exists
    if not os.path.exists(args.video_file):
        print(f"✗ Video file not found: {args.video_file}")
        return 1

    print("=" * 60)
    print("  Video Transcription with Faster Whisper")
    print("=" * 60)
    print(f"\nInput video: {args.video_file}")
    print(f"Output file: {args.output}")
    print(f"Model size: {args.model}")
    print(f"Language: {args.language if args.language else 'auto-detect'}")

    # Check for FFmpeg
    try:
        subprocess.run(["ffmpeg", "-version"], capture_output=True, check=True)
    except (subprocess.CalledProcessError, FileNotFoundError):
        print("\n✗ FFmpeg not found!")
        print("FFmpeg is required to extract audio from video.")
        print("Install with:")
        print("  macOS: brew install ffmpeg")
        print("  Ubuntu: sudo apt install ffmpeg")
        print("  Or visit: https://ffmpeg.org/download.html")
        return 1

    # Extract audio
    temp_audio = "temp_audio.wav"
    if not extract_audio(args.video_file, temp_audio):
        return 1

    # Transcribe
    transcription = transcribe_with_whisper(temp_audio, args.model, args.language)

    if transcription is None or len(transcription.strip()) == 0:
        print("\n✗ Transcription failed or produced no output")
        return 1

    # Save transcription
    if not save_transcription(transcription, args.output):
        return 1

    # Clean up temporary audio file
    try:
        os.remove(temp_audio)
        print(f"\n✓ Cleaned up temporary audio file")
    except Exception as e:
        print(f"Warning: Could not remove temporary file: {e}")

    # Show preview
    print("\n" + "=" * 60)
    print("  ✓ TRANSCRIPTION COMPLETE")
    print("=" * 60)

    preview_length = min(500, len(transcription))
    print(f"\nPreview (first {preview_length} characters):")
    print("-" * 60)
    print(transcription[:preview_length])
    if len(transcription) > preview_length:
        print("...")
    print("-" * 60)

    return 0


if __name__ == "__main__":
    sys.exit(main())
