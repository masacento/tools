import sys
from pathlib import Path
from mlx_whisper import transcribe

def main():
    # 入力ファイルのパス
    audio_file = Path("audio.mp3")

    if not audio_file.exists():
        print(f"Error: {audio_file} not found!")
        sys.exit(1)

    print(f"Transcribing {audio_file} with medium model...")
    # 音声文字起こし（path_or_hf_repoでモデルを指定）
    result = transcribe(
        str(audio_file),
        path_or_hf_repo="mlx-community/whisper-medium",
        temperature=0.0,
    )

    # 出力ファイルのパス
    output_file = audio_file.with_suffix(".txt")

    # テキストを保存
    with open(output_file, "w", encoding="utf-8") as f:
        f.write(result["text"])

    print(f"Transcription saved to {output_file}")
    print(f"Length: {len(result['text'])} characters")

if __name__ == "__main__":
    main()
