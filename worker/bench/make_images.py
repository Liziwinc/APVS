#!/usr/bin/env python3
"""Generate a synthetic image set for the worker benchmarks.

PIL is optional. When it is available, images are synthetic gradients plus
noise at the requested resolution. When it is not, the caller is expected to
fall back to copying testdata/cat.jpg.
"""

import argparse
import os
import random

try:
    from PIL import Image, ImageDraw
except ImportError:  # pragma: no cover - handled by run.sh
    Image = None
    ImageDraw = None


def build_gradient(width, height):
    red = Image.linear_gradient("L").resize((width, height))
    green = Image.linear_gradient("L").rotate(90).resize((width, height))
    return red, green


def main():
    parser = argparse.ArgumentParser()
    parser.add_argument("--output-dir", required=True)
    parser.add_argument("--count", type=int, default=100)
    parser.add_argument("--width", type=int, default=1920)
    parser.add_argument("--height", type=int, default=1080)
    parser.add_argument("--seed", type=int, default=20261212)
    args = parser.parse_args()

    if Image is None:
        raise SystemExit("PIL is not installed")

    os.makedirs(args.output_dir, exist_ok=True)
    random.seed(args.seed)
    red, green = build_gradient(args.width, args.height)

    for index in range(args.count):
        blue = Image.effect_noise((args.width, args.height), 48).convert("L")
        image = Image.merge("RGB", (red, green, blue))
        draw = ImageDraw.Draw(image)
        for _ in range(12):
            x0 = random.randrange(0, args.width)
            y0 = random.randrange(0, args.height)
            x1 = random.randrange(x0, args.width)
            y1 = random.randrange(y0, args.height)
            colour = (
                random.randrange(256),
                random.randrange(256),
                random.randrange(256),
            )
            draw.rectangle([x0, y0, x1, y1], outline=colour, width=3)
        path = os.path.join(args.output_dir, f"image_{index:03d}.jpg")
        image.save(path, "JPEG", quality=92)


if __name__ == "__main__":
    main()
