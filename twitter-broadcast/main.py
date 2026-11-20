import os
import re
import subprocess
import sys
import requests
from urllib.parse import urlparse

def extract_broadcast_id(input_str):

    parsed_url = urlparse(input_str)
    path_segments = parsed_url.path.split('/')
    if path_segments[-2] == 'broadcasts':
        return path_segments[-1]
    else:
        return input_str

def extract_tweet_id(url):
    """
    Extract tweet ID from a Twitter/X status URL
    """
    pattern = r'(?:twitter\.com|x\.com)/[^/]+/status/(\d+)'
    match = re.search(pattern, url)
    return match.group(1) if match else None

def get_broadcast_from_web(tweet_url):
    """
    Try to extract broadcast URL by scraping the web page
    """
    headers = {
        'User-Agent': 'Mozilla/5.0 (Macintosh; Intel Mac OS X 10_15_7) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/91.0.4472.124 Safari/537.36'
    }

    try:
        print("Fetching tweet page...")
        response = requests.get(tweet_url, headers=headers, allow_redirects=True)
        response.raise_for_status()

        html = response.text

        # Try to find broadcast URLs in the HTML
        broadcast_pattern = r'https?://(?:twitter\.com|x\.com)/i/broadcasts/[\w-]+'
        broadcasts = re.findall(broadcast_pattern, html)

        if broadcasts:
            return broadcasts[0]

        # Look for video URLs in various formats
        video_patterns = [
            r'"video_url":"([^"]+)"',
            r'"playbackUrl":"([^"]+)"',
            r'"source":"([^"]+)"',
            r'https?://video\.twimg\.com/[^"]+\.m3u8',
        ]

        for pattern in video_patterns:
            matches = re.findall(pattern, html)
            if matches:
                video_url = matches[0].replace('\\/', '/')
                return video_url

        return None

    except requests.RequestException as e:
        print(f"Error fetching web page: {e}")
        return None

def download_broadcast(broadcast_id):

    broadcast_url = f'https://api.twitter.com/1.1/broadcasts/show.json?ids={broadcast_id}'
    response_broadcast = requests.get(broadcast_url)


    if response_broadcast.status_code == 200:

        broadcast_data = response_broadcast.json()['broadcasts'][broadcast_id]


        folder_name = broadcast_data['id']
        os.makedirs(folder_name, exist_ok=True)


        api_details_file = os.path.join(folder_name, 'api_details.txt')
        with open(api_details_file, 'w') as f:
            f.write(str(broadcast_data))


        media_key = broadcast_data['media_key']


        live_stream_url = f'https://api.twitter.com/1.1/live_video_stream/status/{media_key}.json'
        response_live_stream = requests.get(live_stream_url)


        if response_live_stream.status_code == 200:
            live_stream_data = response_live_stream.json()


            source = live_stream_data.get('source', {})
            no_redirect_playback_url = source.get('noRedirectPlaybackUrl', '')


            file_name = os.path.basename(urlparse(no_redirect_playback_url).path)


            m3u8_response = requests.get(no_redirect_playback_url)


            m3u8_file = os.path.join(folder_name, file_name)
            with open(m3u8_file, 'wb') as f:
                f.write(m3u8_response.content)

            print(f"API details and M3U8 file downloaded successfully in folder: {folder_name}")

        else:
            print(f"Error retrieving live stream status: {response_live_stream.status_code}")

    else:
        print(f"Error retrieving broadcast data: {response_broadcast.status_code}")
        return None

    return folder_name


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


def download_video_ffmpeg(broadcast_id, quality_choice=1):
    """
    Download video using FFmpeg with specified quality
    """
    print("\n" + "=" * 60)
    print("  Starting Video Download")
    print("=" * 60)

    # Extract base URL from API details
    print(f"\n[Step 1] Extracting base URL from API details...")
    base_url, api_data, _ = extract_base_url_and_metadata(broadcast_id)

    if not base_url:
        print("Error: Could not extract base URL from API details")
        return False

    print(f"Base URL: {base_url}")

    # Find and parse M3U8 file
    print(f"\n[Step 2] Finding M3U8 file...")
    m3u8_file = None
    for file in os.listdir(broadcast_id):
        if file.endswith(".m3u8") and not file.startswith("fixed_"):
            m3u8_file = os.path.join(broadcast_id, file)
            break

    if not m3u8_file:
        print("Error: Could not find M3U8 file")
        return False

    print(f"M3U8 file: {m3u8_file}")

    # Parse available qualities
    print(f"\n[Step 3] Parsing available qualities...")
    qualities = parse_m3u8_playlist(m3u8_file)

    if not qualities:
        print("Error: No quality options found in M3U8 file")
        return False

    print("\nAvailable qualities:")
    for i, quality in enumerate(qualities, 1):
        resolution = quality.get("resolution", "Unknown")
        bandwidth = quality.get("bandwidth", 0)
        bandwidth_mbps = bandwidth / 1_000_000
        print(f"  {i}. {resolution} (~{bandwidth_mbps:.2f} Mbps)")

    # Select quality
    if quality_choice < 1 or quality_choice > len(qualities):
        quality_choice = 1
        print(f"\nInvalid quality choice, using best quality: 1")

    choice = quality_choice - 1
    selected_quality = qualities[choice]
    sub_playlist_url = base_url + selected_quality["url"]

    print(f"\nSelected quality: {selected_quality.get('resolution', 'Unknown')}")

    # Download the video
    output_filename = f"{broadcast_id}_{selected_quality.get('resolution', 'video').replace('x', 'p')}.mp4"
    print(f"\n[Step 4] Downloading video...")
    print(f"Output file: {output_filename}")

    cmd = [
        "ffmpeg",
        "-protocol_whitelist",
        "https,http,file,crypto,data,tcp,tls",
        "-i",
        sub_playlist_url,
        "-c",
        "copy",
        "-bsf:a",
        "aac_adtstoasc",
        "-y",
        output_filename,
    ]

    print(f"\nDownloading with FFmpeg...")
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

        return_code = process.wait()

        if return_code == 0:
            print(f"\n\n✓ Download completed successfully: {output_filename}")

            # Show file info
            if os.path.exists(output_filename):
                file_size = os.path.getsize(output_filename)
                file_size_mb = file_size / (1024 * 1024)
                print(f"File size: {file_size_mb:.2f} MB")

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


def main(url=None):
    print("=" * 60)
    print("  Twitter Broadcast Downloader")
    print("=" * 60)
    print("\nThis script allows you to download Twitter broadcast details and the associated video.")
    print("You can input either the Twitter Broadcast URL, Broadcast ID, or Status URL.")

    print("\nHow to use:")
    print("  python main.py <URL>              - Download from URL")
    print("  python main.py skip                - Download video from existing folder")
    print("  python main.py                    - Interactive mode")

    print("\nSupported URL formats:")
    print("1. Direct Broadcast URL: 'https://twitter.com/i/broadcasts/123456789'")
    print("2. Broadcast ID: '123456789'")
    print("3. Status URL (auto-detects broadcast): 'https://x.com/username/status/123456789'")

    print("\nOptions:")
    print("  Enter URL/ID to download")
    print("  Type 'skip' to only download video from existing folder")

    # Use command line argument if provided, otherwise prompt user
    if url is None:
        input_str = input("\nEnter the Twitter Broadcast URL, ID, Status URL, or 'skip': ").strip()
    else:
        input_str = url.strip()
        print(f"\nUsing URL from command line: {input_str}")

    broadcast_id_input = None

    if input_str.lower() == 'skip':
        # Skip download step, use existing folder
        print("\n[Skip Mode] Looking for existing broadcast folder...")
        broadcast_folders = [
            f
            for f in os.listdir(".")
            if os.path.isdir(f) and os.path.exists(os.path.join(f, "api_details.txt"))
        ]

        if not broadcast_folders:
            print("Error: No broadcast folder found with api_details.txt")
            print("Please enter a URL to download first, or create the folder manually.")
            return

        if len(broadcast_folders) == 1:
            broadcast_id_input = broadcast_folders[0]
            print(f"Found broadcast: {broadcast_id_input}")
        else:
            print(f"Found multiple broadcasts:")
            for i, folder in enumerate(broadcast_folders, 1):
                print(f"  {i}. {folder}")
            try:
                choice = int(input("\nSelect broadcast number: ")) - 1
                if 0 <= choice < len(broadcast_folders):
                    broadcast_id_input = broadcast_folders[choice]
                else:
                    print("Invalid selection")
                    return
            except (ValueError, IndexError):
                print("Invalid selection")
                return

    else:
        # Normal mode: download broadcast first
        # Check if input is a status URL
        tweet_id = extract_tweet_id(input_str)
        if tweet_id:
            print(f"\nDetected status URL with Tweet ID: {tweet_id}")
            print("Extracting broadcast URL from tweet page...")
            broadcast_url = get_broadcast_from_web(input_str)

            if broadcast_url:
                print(f"✓ Found broadcast URL: {broadcast_url}")
                broadcast_id_input = extract_broadcast_id(broadcast_url)
            else:
                print("✗ No broadcast found in this tweet. Please check the URL.")
                return
        else:
            broadcast_id_input = extract_broadcast_id(input_str)

        if broadcast_id_input:
            folder_name = download_broadcast(broadcast_id_input)
            if folder_name:
                broadcast_id_input = folder_name
            else:
                print("Failed to download broadcast data")
                return
        else:
            print("Invalid Twitter Broadcast URL or ID. Please make sure the input is in the correct format.")
            return

    # Now download video
    if broadcast_id_input:
        print("\n" + "=" * 60)
        print("  Download Complete")
        print("=" * 60)

        print("\nAuto-starting video download...")
        print("Select quality (1-4) or press Enter for best quality: ")
        quality_choice = 1

        success = download_video_ffmpeg(broadcast_id_input, quality_choice)

        if success:
            print("\n" + "=" * 60)
            print("  ✓ ALL DONE!")
            print("=" * 60)
        else:
            print("\n" + "=" * 60)
            print("  ✗ Video Download Failed")
            print("=" * 60)
            print("FFmpeg is required to download videos.")
            print("Install with:")
            print("  macOS: brew install ffmpeg")
            print("  Ubuntu: sudo apt install ffmpeg")


if __name__ == "__main__":
    # Get URL from command line argument if provided
    url = sys.argv[1] if len(sys.argv) > 1 else None
    main(url)
