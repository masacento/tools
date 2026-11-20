#!/usr/bin/env python3
"""
Twitter Broadcast Video Downloader
Downloads videos from Twitter Broadcast M3U8 files
"""

import argparse
import json
import os
import subprocess
from urllib.parse import urlparse

import requests


def extract_base_url_and_metadata(broadcast_id):
    """
    Extract base URL and metadata from the API details file
    Returns (base_url, api_data, broadcast_id)
    """
    api_details_file = os.path.join(broadcast_id, "api_details.txt")

    if not os.path.exists(api_details_file):
        print(f"Error: Could not find {api_details_file}")
        return None, None, None

    with open(api_details_file, "r") as f:
        api_data_content = f.read()

    try:
        # Parse the JSON data from the file
        api_data = eval(api_data_content)

        # Get the image URL to extract the base domain
        image_url = api_data.get("image_url", "")
        if image_url:
            parsed = urlparse(image_url)
            base_url = f"{parsed.scheme}://{parsed.netloc}"
            return base_url, api_data, broadcast_id
    except Exception as e:
        print(f"Error parsing API data: {e}")
        return None, None, None

    return None, None, None


def parse_m3u8_playlist(m3u8_path):
    """
    Parse M3U8 file and return list of available qualities
    Returns list of dict: {'resolution': str, 'bandwidth': int, 'url': str}
    """
    with open(m3u8_path, "r") as f:
        content = f.read()

    lines = content.split("\n")
    qualities = []

    current_quality = {}

    for line in lines:
        line = line.strip()

        if line.startswith("#EXT-X-STREAM-INF"):
            # Parse quality info
            parts = line.split(",")
            for part in parts:
                part = part.strip()
                if part.startswith("BANDWIDTH="):
                    current_quality["bandwidth"] = int(part.split("=")[1])
                elif part.startswith("RESOLUTION="):
                    current_quality["resolution"] = part.split("=")[1]
                elif part.startswith("CODECS="):
                    current_quality["codecs"] = part.split('"')[1]

        elif line.startswith("/") and not line.startswith("#"):
            # This is a URL to a sub-playlist
            current_quality["url"] = line
            if "bandwidth" in current_quality:
                qualities.append(current_quality.copy())
            current_quality = {}

    # Sort qualities by bandwidth (highest first)
    qualities.sort(key=lambda x: x.get("bandwidth", 0), reverse=True)

    return qualities


def download_with_ffmpeg(url, output_filename, progress_callback=None):
    """
    Download video using FFmpeg with proper settings
    """
    cmd = [
        "ffmpeg",
        "-protocol_whitelist",
        "https,http,file,crypto,data,tcp,tls",
        "-i",
        url,
        "-c",
        "copy",
        "-bsf:a",
        "aac_adtstoasc",
        "-y",  # Overwrite file if exists
        output_filename,
    ]

    print(f"\nDownloading with FFmpeg...")
    print(f"Command: {' '.join(cmd)}")
    print(f"Output: {output_filename}")
    print("-" * 50)

    try:
        process = subprocess.Popen(
            cmd,
            stdout=subprocess.PIPE,
            stderr=subprocess.STDOUT,
            text=True,
        )

        # Stream output line by line
        for line in process.stdout:
            print(line, end="")
            if progress_callback:
                progress_callback(line)

        return_code = process.wait()

        if return_code == 0:
            print(f"\n✓ Download completed successfully: {output_filename}")
            return True
        else:
            print(f"\n✗ FFmpeg failed with return code {return_code}")
            return False

    except subprocess.CalledProcessError as e:
        print(f"\n✗ Error downloading video: {e}")
        return False
    except KeyboardInterrupt:
        print("\n\nDownload cancelled by user")
        process.terminate()
        return False


def main():
    parser = argparse.ArgumentParser(
        description="Download Twitter Broadcast videos"
    )
    parser.add_argument(
        "-b", "--broadcast",
        help="Broadcast ID or folder name (required if multiple folders exist)"
    )
    parser.add_argument(
        "-q", "--quality",
        type=int,
        default=1,
        help="Quality selection (1=highest, 2=medium, etc., default: 1)"
    )
    parser.add_argument(
        "--auto",
        action="store_true",
        help="Auto-select first broadcast and best quality (no prompts)"
    )

    args = parser.parse_args()

    print("=" * 60)
    print("  Twitter Broadcast Video Downloader")
    print("=" * 60)

    # Step 1: Find broadcast folder
    print("\n[Step 1] Looking for broadcast folder...")
    broadcast_folders = [
        f
        for f in os.listdir(".")
        if os.path.isdir(f) and os.path.exists(os.path.join(f, "api_details.txt"))
    ]

    if not broadcast_folders:
        print("Error: No broadcast folder found with api_details.txt")
        print("Please run 'uv run main.py' first to download the M3U8 file.")
        return

    if len(broadcast_folders) == 1:
        broadcast_id = broadcast_folders[0]
        print(f"Found broadcast: {broadcast_id}")
    else:
        if args.broadcast:
            # User specified broadcast ID
            if args.broadcast in broadcast_folders:
                broadcast_id = args.broadcast
                print(f"Using specified broadcast: {broadcast_id}")
            else:
                print(f"Error: Broadcast '{args.broadcast}' not found")
                print(f"Available broadcasts: {broadcast_folders}")
                return
        elif args.auto:
            # Auto-select first broadcast
            broadcast_id = broadcast_folders[0]
            print(f"Auto-selecting first broadcast: {broadcast_id}")
        else:
            # Interactive prompt
            print(f"Found multiple broadcasts:")
            for i, folder in enumerate(broadcast_folders, 1):
                print(f"  {i}. {folder}")
            try:
                choice = int(input("\nSelect broadcast number: ")) - 1
                broadcast_id = broadcast_folders[choice]
            except (ValueError, IndexError, EOFError):
                print("Invalid selection, using first broadcast")
                broadcast_id = broadcast_folders[0]

    # Step 2: Extract base URL from API details
    print(f"\n[Step 2] Extracting base URL from API details...")
    base_url, api_data, _ = extract_base_url_and_metadata(broadcast_id)

    if not base_url:
        print("Error: Could not extract base URL from API details")
        return

    print(f"Base URL: {base_url}")

    # Step 3: Find and parse M3U8 file
    print(f"\n[Step 3] Finding M3U8 file...")
    m3u8_file = None
    for file in os.listdir(broadcast_id):
        if file.endswith(".m3u8") and not file.startswith("fixed_"):
            m3u8_file = os.path.join(broadcast_id, file)
            break

    if not m3u8_file:
        print("Error: Could not find M3U8 file")
        return

    print(f"M3U8 file: {m3u8_file}")

    # Step 4: Parse available qualities
    print(f"\n[Step 4] Parsing available qualities...")
    qualities = parse_m3u8_playlist(m3u8_file)

    if not qualities:
        print("Error: No quality options found in M3U8 file")
        return

    print("\nAvailable qualities:")
    for i, quality in enumerate(qualities, 1):
        resolution = quality.get("resolution", "Unknown")
        bandwidth = quality.get("bandwidth", 0)
        bandwidth_mbps = bandwidth / 1_000_000
        print(f"  {i}. {resolution} (~{bandwidth_mbps:.2f} Mbps)")

    # Step 5: Let user choose quality
    print(f"\n[Step 5] Select quality (default: 1 - best quality)")

    if args.auto:
        choice = 0
        print("Auto-selecting best quality")
    else:
        choice_input = input("Enter quality number or press Enter for best: ").strip()

        if choice_input:
            try:
                choice = int(choice_input) - 1
                if not (0 <= choice < len(qualities)):
                    print("Invalid choice, using best quality")
                    choice = 0
            except ValueError:
                print("Invalid input, using best quality")
                choice = 0
        else:
            choice = 0

    # Override with command-line quality if specified
    if args.quality > 1:
        choice = args.quality - 1
        print(f"Using quality from command line: {args.quality}")

    selected_quality = qualities[choice]
    sub_playlist_url = base_url + selected_quality["url"]

    print(f"\nSelected quality: {selected_quality.get('resolution', 'Unknown')}")

    # Step 6: Download the video
    output_filename = f"{broadcast_id}_{selected_quality.get('resolution', 'video').replace('x', 'p')}.mp4"
    print(f"\n[Step 6] Downloading video...")
    print(f"Output file: {output_filename}")

    success = download_with_ffmpeg(sub_playlist_url, output_filename)

    if success:
        print("\n" + "=" * 60)
        print("  ✓ SUCCESS!")
        print("=" * 60)
        print(f"\nVideo saved as: {output_filename}")

        # Show file info
        if os.path.exists(output_filename):
            file_size = os.path.getsize(output_filename)
            file_size_mb = file_size / (1024 * 1024)
            print(f"File size: {file_size_mb:.2f} MB")

            # Try to get video info
            try:
                cmd = ["ffmpeg", "-i", output_filename, "-f", "null", "-"]
                result = subprocess.run(cmd, capture_output=True, text=True)
                stderr = result.stderr
                for line in stderr.split("\n"):
                    if "Duration:" in line or "Video:" in line or "Audio:" in line:
                        print(f"  {line.strip()}")
            except:
                pass
    else:
        print("\n" + "=" * 60)
        print("  ✗ FAILED")
        print("=" * 60)
        print("\nThe download could not be completed.")
        print("Please check:")
        print("  1. Your internet connection")
        print("  2. FFmpeg is installed and working")
        print("  3. The broadcast URL is still valid")


if __name__ == "__main__":
    main()
