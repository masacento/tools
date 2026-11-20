#!/usr/bin/env python3
"""
Extract Broadcast URL from Twitter Status URL
Extracts broadcast/video URLs from tweet status pages
"""

import re
import sys
from urllib.parse import urlparse

import requests


def extract_tweet_id(url):
    """
    Extract tweet ID from a Twitter/X status URL
    """
    # Handle various URL formats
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
        response = requests.get(tweet_url, headers=headers, allow_redirects=True)
        response.raise_for_status()

        html = response.text

        # Try to find broadcast URLs in the HTML
        # Look for /i/broadcasts/ URLs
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
                # Return the first match, unescaping if needed
                video_url = matches[0].replace('\\/', '/')
                return video_url

        # Look for tweet broadcast embedded data
        # Twitter often embeds media data in JSON in the HTML
        media_key_pattern = r'"media_key":"([^"]+)"'
        media_keys = re.findall(media_key_pattern, html)

        if media_keys:
            print(f"Found media key: {media_keys[0]}")
            print(f"You may be able to construct broadcast URL from this media key")

        return None

    except requests.RequestException as e:
        print(f"Error fetching web page: {e}")
        return None


def get_broadcast_via_api(tweet_id, bearer_token=None):
    """
    Try to get broadcast URL via Twitter API (requires authentication)
    """
    api_url = f'https://api.twitter.com/2/tweets/{tweet_id}?expansions=attachments.media_keys&media.fields=type,url,variants'

    headers = {}
    if bearer_token:
        headers['Authorization'] = f'Bearer {bearer_token}'

    try:
        response = requests.get(api_url, headers=headers)

        if response.status_code != 200:
            print(f"API request failed with status: {response.status_code}")
            if bearer_token:
                print("Please check your Bearer Token")
            return None

        data = response.json()

        # Check for media in the tweet
        if 'includes' in data and 'media' in data['includes']:
            for media in data['includes']['media']:
                if media['type'] == 'video' or media['type'] == 'broadcast':
                    if 'variants' in media:
                        for variant in media['variants']:
                            if variant['content_type'] == 'application/x-mpegURL':
                                return variant['url']

        return None

    except requests.RequestException as e:
        print(f"Error making API request: {e}")
        return None


def main():
    print("=" * 60)
    print("  Twitter Broadcast URL Extractor")
    print("=" * 60)

    # Get input
    if len(sys.argv) > 1:
        input_url = sys.argv[1]
    else:
        input_url = input("\nEnter Twitter Status URL: ").strip()

    print(f"\nProcessing: {input_url}")

    # Extract tweet ID
    tweet_id = extract_tweet_id(input_url)

    if not tweet_id:
        print("✗ Invalid Twitter Status URL format")
        print("Expected format: https://twitter.com/username/status/123456789")
        print("                 https://x.com/username/status/123456789")
        return 1

    print(f"Tweet ID: {tweet_id}")
    print("-" * 60)

    # Attempt 1: Try Twitter API (if bearer token provided)
    bearer_token = None  # You can set this: bearer_token = "YOUR_TOKEN_HERE"
    if bearer_token:
        print("\n[Method 1] Trying Twitter API...")
        broadcast_url = get_broadcast_via_api(tweet_id, bearer_token)
        if broadcast_url:
            print(f"✓ Found broadcast URL via API: {broadcast_url}")
            return 0
        else:
            print("✗ No broadcast URL found via API")

    # Attempt 2: Try web scraping
    print("\n[Method 2] Trying web page scraping...")
    broadcast_url = get_broadcast_from_web(input_url)

    if broadcast_url:
        print(f"✓ Found broadcast/video URL: {broadcast_url}")
        print("\n" + "=" * 60)
        print("  SUCCESS!")
        print("=" * 60)

        # Provide next steps
        print("\nNext steps:")
        if '/i/broadcasts/' in broadcast_url:
            print("  - This is a broadcast URL. You can use it with main.py")
            broadcast_id = broadcast_url.split('/i/broadcasts/')[-1]
            print(f"  - Broadcast ID: {broadcast_id}")
            print(f"  - Run: uv run main.py")
            print(f"  - Then enter: {broadcast_url}")
        elif '.m3u8' in broadcast_url:
            print("  - This is an M3U8 video URL")
            print("  - You can download it using download_video.py")
            print("  - Or use FFmpeg directly:")
            print(f"    ffmpeg -i \"{broadcast_url}\" -c copy output.mp4")
        else:
            print("  - This appears to be a media URL")
            print("  - Try loading it in a browser or video player")

        return 0
    else:
        print("\n" + "=" * 60)
        print("  NOT FOUND")
        print("=" * 60)
        print("\nCould not find a broadcast or video URL.")
        print("\nPossible reasons:")
        print("  1. The tweet doesn't contain a broadcast or video")
        print("  2. The content is private or deleted")
        print("  3. Twitter's anti-bot protections blocked the request")
        print("\nSuggestions:")
        print("  - Try opening the URL in a browser to verify the content exists")
        print("  - If you have Twitter API credentials, set the bearer_token variable")
        return 1


if __name__ == "__main__":
    sys.exit(main())
