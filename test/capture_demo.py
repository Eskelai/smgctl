#!/usr/bin/env python3
"""Capture actual smgctl demo screens as a PNG or GIF."""

import argparse
import errno
import fcntl
import os
from pathlib import Path
import pty
import select
import signal
import struct
import subprocess
import sys
import termios
import time

import pyte
from PIL import Image, ImageDraw, ImageFont


DEMO = Path(__file__).with_name("demo.py")
FONT_DIR = Path("/usr/share/fonts/truetype/dejavu")
FRAME_MS = 1400
ANSI_COLORS = {
    "black": "#000000", "red": "#cd0000", "green": "#00cd00", "brown": "#cdcd00",
    "blue": "#0000ee", "magenta": "#cd00cd", "cyan": "#00cdcd", "white": "#e5e5e5",
    "brightblack": "#7f7f7f", "brightred": "#ff0000", "brightgreen": "#00ff00",
    "brightbrown": "#ffff00", "brightblue": "#5c5cff", "brightmagenta": "#ff00ff",
    "brightcyan": "#00ffff", "brightwhite": "#ffffff",
}


def color(value, fallback):
    return ANSI_COLORS.get(value, f"#{value}" if len(value) == 6 else fallback)


def render(screen, regular, bold):
    padding = 18
    pitch = regular.getlength("M")
    ascent, descent = regular.getmetrics()
    line_height = ascent + descent
    image = Image.new("RGB", (
        round(screen.columns * pitch) + padding * 2,
        screen.lines * line_height + padding * 2,
    ), "#282828")
    draw = ImageDraw.Draw(image)
    glyphs = []
    for row in range(screen.lines):
        top = padding + row * line_height
        for column in range(screen.columns):
            cell = screen.buffer[row][column]
            left = padding + round(column * pitch)
            right = padding + round((column + 1) * pitch)
            fg, bg = color(cell.fg, "#ebdbb2"), color(cell.bg, "#282828")
            if cell.reverse:
                fg, bg = bg, fg
            if bg != "#282828":
                draw.rectangle((left, top, right - 1, top + line_height - 1), fill=bg)
            if cell.data.strip():
                glyphs.append((left, top + ascent, cell.data, bold if cell.bold else regular, fg))
    # Paint backgrounds first and use a shared text baseline for each row.
    for left, baseline, char, font, ink in glyphs:
        draw.text((left, baseline), char, font=font, fill=ink, anchor="ls")
    return image


def wait_for(master, stream, screen, expected):
    deadline = time.monotonic() + 15
    while time.monotonic() < deadline:
        if not select.select([master], [], [], max(0, deadline - time.monotonic()))[0]:
            break
        try:
            output = os.read(master, 65536)
        except OSError as error:
            if error.errno != errno.EIO:
                raise
            break
        if not output:
            break
        stream.feed(output)
        if expected in "\n".join(screen.display):
            return
    last_screen = "\n".join(line.rstrip() for line in screen.display).strip()
    raise RuntimeError(f"Screen text {expected!r} did not appear.\nLast screen:\n{last_screen}")


def capture(args, regular, bold):
    columns, rows = args.size
    screen = pyte.Screen(columns, rows)
    stream = pyte.ByteStream(screen)
    master, slave = pty.openpty()
    process = None
    try:
        fcntl.ioctl(slave, termios.TIOCSWINSZ, struct.pack("HHHH", rows, columns, 0, 0))
        process = subprocess.Popen(
            [sys.executable, str(DEMO), "--binary", str(args.binary.resolve())],
            stdin=slave, stdout=slave, stderr=slave, start_new_session=True,
            env=dict(os.environ, TERM="xterm-256color", COLORTERM="truecolor"),
        )
        os.close(slave)
        slave = None
        wait_for(master, stream, screen, "worker-05")
        frames = [render(screen, regular, bold)]
        for keys, expected in args.step:
            os.write(master, keys.encode())
            wait_for(master, stream, screen, expected)
            frames.append(render(screen, regular, bold))
        return frames
    finally:
        if slave is not None:
            os.close(slave)
        if process is not None and process.poll() is None:
            try:
                os.write(master, b"\x03")
                process.wait(timeout=3)
            except (OSError, subprocess.TimeoutExpired):
                try:
                    os.killpg(process.pid, signal.SIGKILL)
                except ProcessLookupError:
                    pass
                process.wait()
        os.close(master)


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("output", type=Path, help="PNG for the final screen or GIF for all frames")
    parser.add_argument("--binary", type=Path, default=Path("bin/smgctl"))
    parser.add_argument("--size", nargs=2, type=int, default=(80, 24), metavar=("COLS", "ROWS"))
    parser.add_argument("--step", nargs=2, action="append", default=[], metavar=("KEYS", "SCREEN_TEXT"),
                        help="send literal keys and wait for text before capturing another frame")
    parser.add_argument("--font", type=Path, default=FONT_DIR / "DejaVuSansMono.ttf")
    parser.add_argument("--bold-font", type=Path, default=FONT_DIR / "DejaVuSansMono-Bold.ttf")
    args = parser.parse_args()
    suffix = args.output.suffix.lower()
    if suffix not in (".png", ".gif"):
        parser.error("output must end in .png or .gif")
    if not (20 <= args.size[0] <= 400 and 12 <= args.size[1] <= 120):
        parser.error("size must be between 20x12 and 400x120")
    if not args.binary.is_file() or not os.access(args.binary, os.X_OK):
        parser.error("smgctl binary is missing or not executable. Run 'make build' first")
    if any(not keys or not expected for keys, expected in args.step):
        parser.error("each step requires nonempty keys and screen text")
    try:
        regular, bold = (ImageFont.truetype(str(path), 18) for path in (args.font, args.bold_font))
        frames = capture(args, regular, bold)
        if suffix == ".gif":
            frames[0].save(args.output, save_all=True, append_images=frames[1:],
                           duration=FRAME_MS, loop=0, optimize=True)
        else:
            frames[-1].save(args.output, optimize=True)
    except (OSError, RuntimeError) as error:
        parser.exit(1, f"{error}\n")
    print(f"Saved {args.output}")


if __name__ == "__main__":
    main()
