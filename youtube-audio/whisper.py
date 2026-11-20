import os
from openai import OpenAI


def transcribe_audio(audio_file_path: str, output_file: str = "transcript.txt") -> str:
    """
    Transcribe audio file using OpenAI Whisper API.
    
    Args:
        audio_file_path: Path to the audio file to transcribe
        output_file: Path to save the transcript (default: transcript.txt)
    
    Returns:
        The transcribed text
    """
    # Initialize OpenAI client
    client = OpenAI(api_key=os.getenv("OPENAI_API_KEY"))
    
    if not client.api_key:
        raise ValueError(
            "OPENAI_API_KEY environment variable is not set. "
            "Please set it using: export OPENAI_API_KEY='your-api-key'"
        )
    
    # Check if audio file exists
    if not os.path.exists(audio_file_path):
        raise FileNotFoundError(f"Audio file not found: {audio_file_path}")
    
    print(f"Transcribing {audio_file_path}...")
    
    # Open the audio file and transcribe
    with open(audio_file_path, "rb") as audio_file:
        transcript = client.audio.transcriptions.create(
            model="whisper-1",
            file=audio_file,
            response_format="text"
        )
    
    # Save transcript to file
    with open(output_file, "w", encoding="utf-8") as f:
        f.write(transcript)
    
    print(f"Transcript saved to {output_file}")
    print(f"\nTranscript:\n{transcript}")
    
    return transcript


def main():
    audio_file = "audio.mp3"
    output_file = "transcript.txt"
    
    try:
        transcribe_audio(audio_file, output_file)
    except Exception as e:
        print(f"Error: {e}")
        return 1
    
    return 0


if __name__ == "__main__":
    exit(main())

