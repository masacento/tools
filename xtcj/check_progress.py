import struct
import sys
from pathlib import Path

def xtc_to_pages(path):
    data = Path(path).read_bytes()
    if data[:4] != b'XTC\x00':
        raise ValueError("not XTC")
    version = struct.unpack('<H', data[4:6])[0]
    page_count = struct.unpack('<H', data[6:8])[0]
    read_dir = data[8]
    index_offset = struct.unpack('<Q', data[0x18:0x20])[0]
    data_offset = struct.unpack('<Q', data[0x20:0x28])[0]
    print(f"pages={page_count}, read_dir={read_dir}, index_offset={index_offset}, data_offset={data_offset}")

    pages = []
    for i in range(page_count):
        off = index_offset + i * 16
        p_offset = struct.unpack('<Q', data[off:off+8])[0]
        p_size = struct.unpack('<I', data[off+8:off+12])[0]
        p_width = struct.unpack('<H', data[off+12:off+14])[0]
        p_height = struct.unpack('<H', data[off+14:off+16])[0]
        pages.append((p_offset, p_size, p_width, p_height))
    return data, pages

def xtg_to_png(data, pages, out_dir):
    from PIL import Image
    out_dir = Path(out_dir)
    out_dir.mkdir(parents=True, exist_ok=True)
    for idx, (offset, size, width, height) in enumerate(pages):
        xtg = data[offset:offset+size]
        if xtg[:4] != b'XTG\x00':
            raise ValueError(f"page {idx} not XTG")
        row_bytes = (width + 7) // 8
        expected = row_bytes * height
        actual = struct.unpack('<I', xtg[0x0a:0x0e])[0]
        bitmap = xtg[22:22+actual]
        img = Image.new('L', (width, height), 255)
        for y in range(height):
            row_start = y * row_bytes
            for x in range(width):
                byte_idx = row_start + x // 8
                bit_idx = 7 - (x % 8)
                if bitmap[byte_idx] & (1 << bit_idx):
                    img.putpixel((x, y), 255)
                else:
                    img.putpixel((x, y), 0)
        img.save(out_dir / f"page_{idx+1:04d}.png")

if __name__ == '__main__':
    xtc_path = sys.argv[1]
    out_dir = sys.argv[2] if len(sys.argv) > 2 else '/tmp/xtcj_decode'
    data, pages = xtc_to_pages(xtc_path)
    xtg_to_png(data, pages, out_dir)
    print(f"decoded {len(pages)} pages to {out_dir}")
