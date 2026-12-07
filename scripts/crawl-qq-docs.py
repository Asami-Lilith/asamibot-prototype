#!/usr/bin/env python3
"""Crawl the QQ Bot OpenAPI v2 wiki into a local, searchable skill corpus.

Source: https://bot.q.qq.com/wiki/sitemap.xml (VuePress, server-rendered).
Output: <out>/SKILL.md, <out>/INDEX.md, <out>/pages/*.md

Usage: python3 scripts/crawl-qq-docs.py [--out skills/qq-api-v2] [--delay 0.25]
"""

import argparse
import html
import os
import re
import sys
import time
import urllib.request
from html.parser import HTMLParser

ROOT = "https://bot.q.qq.com/wiki"
SITEMAP = f"{ROOT}/sitemap.xml"
AGENT = "Mozilla/5.0 (compatible; dsh-qq-docs/1.0)"
HEADERS = {"User-Agent": AGENT, "Accept": "text/html,application/xml"}


def fetch(url, tries=3):
    last = None
    for attempt in range(tries):
        try:
            req = urllib.request.Request(url, headers=HEADERS)
            with urllib.request.urlopen(req, timeout=30) as response:
                return response.read().decode("utf-8", "replace")
        except Exception as error:  # noqa: BLE001 - retry every transport error
            last = error
            time.sleep(1.5 * (attempt + 1))
    raise last


def sitemap_urls():
    xml = fetch(SITEMAP)
    return re.findall(r"<loc>([^<]+)</loc>", xml)


class Markdown(HTMLParser):
    """Minimal HTML -> Markdown for the VuePress article body."""

    def __init__(self):
        super().__init__(convert_charrefs=True)
        self.out = []
        self.skip = 0
        self.pre = 0
        self.code = 0
        self.href = []
        self.rows = []
        self.row = None
        self.cell = None
        self.in_table = 0
        self.skipped = []

    def text(self, value):
        value = value.replace("\u00a0", " ")
        if self.pre:
            self.out.append(value)
        elif value.strip():
            self.out.append(re.sub(r"\s+", " ", value))

    @staticmethod
    def is_noise(tag, attrs):
        if tag in ("script", "style"):
            return True
        classes = (attrs.get("class") or "").split()
        return "header-anchor" in classes or "line-numbers-wrapper" in classes

    def handle_starttag(self, tag, attrs):
        attrs = dict(attrs)
        if self.skipped:
            return
        if self.is_noise(tag, attrs):
            self.skipped.append(tag)
            return
        if tag == "h1":
            self.out.append("\n\n# ")
        elif tag == "h2":
            self.out.append("\n\n## ")
        elif tag == "h3":
            self.out.append("\n\n### ")
        elif tag == "h4":
            self.out.append("\n\n#### ")
        elif tag in ("h5", "h6"):
            self.out.append("\n\n##### ")
        elif tag == "p":
            self.out.append("\n\n")
        elif tag == "br":
            self.out.append("\n")
        elif tag == "li":
            self.out.append("\n- ")
        elif tag in ("ul", "ol"):
            self.out.append("\n")
        elif tag == "blockquote":
            self.out.append("\n\n> ")
        elif tag == "pre":
            self.pre += 1
            self.out.append("\n\n```\n")
        elif tag == "code":
            if not self.pre:
                self.code += 1
                self.out.append("`")
        elif tag == "table":
            self.in_table += 1
            self.rows = []
        elif tag == "tr":
            self.row = []
        elif tag in ("th", "td"):
            self.cell = []
        elif tag == "a":
            self.href.append(attrs.get("href") or "")
            self.out.append("[")
        elif tag in ("strong", "b"):
            self.out.append("**")
        elif tag in ("em", "i"):
            self.out.append("*")
        elif tag == "del":
            self.out.append("~~")
        elif tag == "div":
            self.out.append("\n")
        elif tag == "hr":
            self.out.append("\n\n---\n")

    def handle_endtag(self, tag):
        if self.skipped:
            if tag == self.skipped[-1]:
                self.skipped.pop()
            return
        if tag == "pre":
            self.pre = max(0, self.pre - 1)
            self.out.append("\n```\n")
        elif tag == "code":
            if not self.pre and self.code:
                self.code -= 1
                self.out.append("`")
        elif tag in ("th", "td"):
            if self.cell is not None:
                value = re.sub(r"\s+", " ", "".join(self.cell)).strip().replace("|", "\\|")
                self.row.append(value)
                self.cell = None
        elif tag == "tr":
            if self.row is not None:
                self.rows.append(self.row)
                self.row = None
        elif tag == "table":
            self.in_table = max(0, self.in_table - 1)
            if self.rows:
                head, *body = self.rows
                self.out.append("\n\n| " + " | ".join(head) + " |\n")
                self.out.append("| " + " | ".join("---" for _ in head) + " |\n")
                for row in body:
                    self.out.append("| " + " | ".join(row) + " |\n")
                self.out.append("\n")
            self.rows = []
        elif tag == "a":
            href = self.href.pop() if self.href else ""
            self.out.append("]")
            if href and not href.startswith("#"):
                if href.startswith("/wiki/"):
                    href = ROOT + href[len("/wiki"):]
                elif href.startswith("/"):
                    href = ROOT + href
                self.out.append(f"({href})")
        elif tag in ("strong", "b"):
            self.out.append("**")
        elif tag in ("em", "i"):
            self.out.append("*")
        elif tag == "del":
            self.out.append("~~")
        elif tag in ("p", "div", "blockquote", "ul", "ol", "li"):
            self.out.append("\n")

    def handle_data(self, data):
        if self.skipped:
            return
        if self.cell is not None:
            self.cell.append(data)
            return
        self.text(data)

    def markdown(self):
        text = "".join(self.out)
        text = re.sub(r"[ \t]+\n", "\n", text)
        text = re.sub(r"\n{3,}", "\n\n", text)
        text = re.sub(r"^(#{1,6})\s+", r"\1 ", text, flags=re.M)
        text = re.sub(r"```\s*```", "", text)
        text = re.sub(r"^`{1,3}\s*$", "", text, flags=re.M)
        text = re.sub(r"\n{3,}", "\n\n", text)
        return text.strip()


def article(html_text):
    match = re.search(
        r'<div class="theme-default-content content__default">(.*?)</div>\s*</div>\s*<footer',
        html_text,
        re.S,
    )
    if not match:
        match = re.search(r"<main[^>]*>(.*?)</main>", html_text, re.S)
    return match.group(1) if match else ""


def page_title(html_text):
    match = re.search(r"<title>([^<]*)</title>", html_text)
    return html.unescape(match.group(1)).split("|")[0].strip() if match else ""


def slug_for(url):
    path = url[len(ROOT):].strip("/")
    slug = path.replace("/", "__")
    return re.sub(r"[^A-Za-z0-9_.-]+", "-", slug)[:140]


def section_of(url):
    path = url[len(ROOT):].strip("/")
    parts = [part for part in path.split("/") if part]
    if parts and parts[0] == "develop":
        parts = parts[1:]
    return "/".join(parts[:-1]) or "wiki"


def main():
    parser = argparse.ArgumentParser()
    parser.add_argument("--out", default="skills/qq-api-v2")
    parser.add_argument("--delay", type=float, default=0.25)
    args = parser.parse_args()

    urls = [url for url in sitemap_urls() if "/develop/api-v2/" in url]
    urls.sort()
    os.makedirs(os.path.join(args.out, "pages"), exist_ok=True)
    print(f"{len(urls)} api-v2 pages", file=sys.stderr)

    index = []
    for number, url in enumerate(urls, 1):
        try:
            html_text = fetch(url)
        except Exception as error:  # noqa: BLE001
            print(f"FAIL {url}: {error}", file=sys.stderr)
            continue
        body = article(html_text)
        if not body:
            print(f"EMPTY {url}", file=sys.stderr)
            continue
        converter = Markdown()
        converter.feed(body)
        markdown = converter.markdown()
        title = page_title(html_text) or url.rsplit("/", 1)[-1]
        slug = slug_for(url)
        section = section_of(url)
        with open(os.path.join(args.out, "pages", f"{slug}.md"), "w", encoding="utf-8") as handle:
            handle.write(f"---\ntitle: {title}\nurl: {url}\nsection: {section}\n---\n\n")
            handle.write(markdown)
            handle.write("\n")
        summary = re.sub(r"^#.*$", "", markdown, flags=re.M)
        summary = re.sub(r"\s+", " ", summary).strip()[:110]
        index.append((section, title, slug, summary))
        if number % 20 == 0:
            print(f"{number}/{len(urls)}", file=sys.stderr)
        time.sleep(args.delay)

    index.sort()
    with open(os.path.join(args.out, "INDEX.md"), "w", encoding="utf-8") as handle:
        handle.write("# QQ 机器人 OpenAPI v2 文档索引\n\n")
        handle.write(f"官方文档快照：{time.strftime('%Y-%m-%d')}，共 {len(index)} 页。\n")
        handle.write("路径相对本目录；按章节分组，`pages/` 下是逐页正文。\n")
        current = None
        for section, title, slug, summary in index:
            if section != current:
                handle.write(f"\n## {section}\n\n")
                current = section
            handle.write(f"- [{title}](pages/{slug}.md) — {summary}\n")
    print(f"wrote {len(index)} pages", file=sys.stderr)


if __name__ == "__main__":
    main()
