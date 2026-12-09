import argparse
import re
from pathlib import Path
from PIL import Image, ImageFilter, ImageEnhance

TARGET_WIDTH = 1366
TARGET_HEIGHT = 768

GAMES = {
    "ef": "EFMI",
    "gi": "GIMI",
    "hi": "HIMI",
    "hsr": "SRMI",
    "ww": "WWMI",
    "zzz": "ZZMI",
    "bg":"bg"
}

IMAGE_PATTERN = re.compile(r"^(ef|gi|hi|hsr|ww|zzz|bg)(\d+)\.[^.]+$", re.IGNORECASE)

def process_image(input_file, output_file, blur=False, darken=False):
    try:
        img = Image.open(input_file).convert("RGB")
    except Exception as e:
        print(f"Error opening {input_file}: {e}")
        return

    img_ratio = img.width / img.height
    target_ratio = TARGET_WIDTH / TARGET_HEIGHT

    if img_ratio > target_ratio:
        new_height = TARGET_HEIGHT
        new_width = int(new_height * img_ratio)
    else:
        new_width = TARGET_WIDTH
        new_height = int(new_width / img_ratio)

    img = img.resize((new_width, new_height), Image.Resampling.LANCZOS)

    left = (new_width - TARGET_WIDTH) / 2
    top = (new_height - TARGET_HEIGHT) / 2
    right = (new_width + TARGET_WIDTH) / 2
    bottom = (new_height + TARGET_HEIGHT) / 2
    img = img.crop((left, top, right, bottom))

    if blur:
        img = img.filter(ImageFilter.GaussianBlur(radius=3))

    if darken:
        enhancer = ImageEnhance.Brightness(img)
        img = enhancer.enhance(0.4)

    output_file.parent.mkdir(parents=True, exist_ok=True)
    img.save(output_file, "WEBP", quality=70, method=6)
    print(f"Processed {input_file} -> {output_file}")

def process_images(input_folder, output_folder, blur=False, darken=False):
    if not input_folder.is_dir():
        print(f"Error: Input folder '{input_folder}' not found.")
        return

    for input_file in sorted(input_folder.iterdir()):
        match = IMAGE_PATTERN.match(input_file.name)

        if not match or not input_file.is_file():
            continue

        game = GAMES[match.group(1).lower()]
        number = match.group(2)

        output_file = output_folder / game / f"bg{number}.webp"

        process_image(input_file, output_file, blur, darken)

if __name__ == "__main__":
    parser = argparse.ArgumentParser()
    parser.add_argument("input_folder", nargs="?", default="images")
    parser.add_argument("output_folder", nargs="?", default="frontend/assets/images")
    parser.add_argument("--blur", action="store_true")
    parser.add_argument("--darken", action="store_true")

    args = parser.parse_args()

    process_images(
        Path(args.input_folder),
        Path(args.output_folder),
        args.blur,
        args.darken
    )