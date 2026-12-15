#!/usr/bin/env python3
"""Fills a running Rubrel with the datasets of the load test: ENTRIES published entries (each with 6 headings and
24 paragraphs, like docs/MEASUREMENTS.md) and ASSETS media rows. Standard library only.

Usage: RUBREL_SITE_URL=... RUBREL_SITE_TOKEN=... RUBREL_SITE_CONTAINER=... seed.py ENTRIES ASSETS
Entries go through the API, so every write path (validation, revisions, published copy) is the real one; media
rows are inserted in SQL through the database container (a file per row would only measure the disk).
"""
import http.client
import json
import os
import subprocess
import sys
import threading
from concurrent.futures import ThreadPoolExecutor
from urllib.parse import urlparse

base = urlparse(os.environ["RUBREL_SITE_URL"])
token = os.environ["RUBREL_SITE_TOKEN"]
local = threading.local()


def call(method: str, path: str, body=None) -> dict:
    if not hasattr(local, "conn"):
        local.conn = http.client.HTTPConnection(base.hostname, base.port, timeout=60)
    headers = {"Authorization": f"Bearer {token}", "Content-Type": "application/json"}
    local.conn.request(method, path, json.dumps(body) if body is not None else None, headers)
    response = local.conn.getresponse()
    raw = response.read()
    if response.status >= 300:
        raise SystemExit(f"{method} {path} = {response.status}")
    return json.loads(raw) if raw else {}


def paragraph(n: int) -> dict:
    return {"type": "paragraph", "content": [{"type": "text", "text": f"Paragraph {n}: " + "lorem ipsum dolor sit amet " * 12}]}


def heading(n: int) -> dict:
    return {"type": "heading", "attrs": {"level": 2}, "content": [{"type": "text", "text": f"Heading {n}"}]}


BODY = {"type": "doc", "content": [x for h in range(6) for x in [heading(h)] + [paragraph(h * 4 + p) for p in range(4)]]}


def one(i: int) -> None:
    entry = call("POST", "/api/v1/collections/articles/entries", {"slug": f"entry-{i}", "data": {"title": f"Entry {i}", "body": BODY}})
    call("POST", f"/api/v1/collections/articles/entries/{entry['id']}/publish", {"revision": entry["revision"]})


def main(entries: int, assets: int) -> None:
    call("POST", "/api/v1/collections", {
        "handle": "articles", "name": "Articles", "url_pattern": "/articles/{slug}",
        "schema": {"type": "object", "required": ["title"], "properties": {
            "title": {"type": "string"}, "body": {"type": "object", "properties": {"type": {"const": "doc"}}}}}})
    with ThreadPoolExecutor(max_workers=int(os.environ.get("SEED_WORKERS", "16"))) as pool:
        list(pool.map(one, range(entries)))
    if assets:
        sql = ("INSERT INTO assets (filename, mime_type, size, sha256, storage_key, width, height) "
               f"SELECT 'photo-' || n || '.jpg', 'image/jpeg', 1000 + n, md5(n::text) || md5((n + 1)::text), "
               f"'seed/' || n, 1600, 900 FROM generate_series(1, {assets}) AS n")
        subprocess.run(["docker", "exec", "-i", os.environ["RUBREL_SITE_CONTAINER"], "psql", "-q", "-U", "postgres", "-d", "rubrel", "-c", sql], check=True)
    print(f"seeded {entries} entries and {assets} assets")


if __name__ == "__main__":
    main(int(sys.argv[1]), int(sys.argv[2]))
