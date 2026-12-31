#!/usr/bin/env python3
"""Syntax-check index.js and every src/**/*.js file with `node --check`.

Run with `npm run check`.  The scan is rooted at the current working
directory, matching the original scripts/check.mjs.
"""

import os
import shutil
import subprocess
import sys


def _js_sources(root="src"):
    sources = []

    def walk(directory):
        with os.scandir(directory) as entries:
            for entry in sorted(entries, key=lambda item: item.name):
                if entry.is_dir(follow_symlinks=False):
                    walk(entry.path)
                elif (entry.is_file(follow_symlinks=False) and entry.name.endswith(".js")
                      and not entry.name.startswith("._")):
                    # Skip macOS AppleDouble resource forks (._*.js): they are
                    # binary metadata, not JavaScript, and would fail node --check.
                    sources.append(entry.path)

    walk(root)
    return sources


def main():
    node = shutil.which("node") or "node"
    for file in ["index.js", *_js_sources("src")]:
        result = subprocess.run([node, "--check", file], check=False)
        if result.returncode != 0:
            return result.returncode if result.returncode > 0 else 1
    return 0


if __name__ == "__main__":
    sys.exit(main())
