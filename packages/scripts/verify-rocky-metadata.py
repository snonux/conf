#!/usr/bin/env python3
"""Check local metadata against repomd.xml after its signature was verified."""
import hashlib
from pathlib import Path, PurePosixPath
import stat
import sys
from urllib.parse import unquote, urlsplit
import xml.etree.ElementTree as ET


NS = "{http://linux.duke.edu/metadata/repo}"


def verify(repo):
    root = repo.resolve(strict=True)
    index = ET.parse(root / "repodata/repomd.xml").getroot()
    entries = index.findall(NS + "data")
    if index.tag != NS + "repomd" or not entries:
        raise ValueError("repomd.xml has no repository metadata references")
    for entry in entries:
        location = entry.find(NS + "location")
        checksum = entry.find(NS + "checksum")
        if location is None or checksum is None or not checksum.text:
            raise ValueError("Metadata reference lacks location or checksum")
        if location.get("{http://www.w3.org/XML/1998/namespace}base"):
            raise ValueError("Metadata reference has an alternate base URL")
        href = location.get("href", "")
        url = urlsplit(href)
        parts = PurePosixPath(href).parts
        if (not href or url.scheme or url.netloc or url.query or url.fragment
                or unquote(href) != href or "\\" in href
                or PurePosixPath(href).is_absolute() or ".." in parts):
            raise ValueError(f"Metadata reference is not a contained local path: {href}")
        path = root.joinpath(*parts)
        path.resolve(strict=True).relative_to(root)
        if not stat.S_ISREG(path.lstat().st_mode):
            raise ValueError(f"Metadata reference is not a regular file: {href}")
        algorithm = checksum.get("type", "")
        if algorithm not in ("sha256", "sha512"):
            raise ValueError(f"Unsupported metadata checksum: {algorithm}")
        digest = hashlib.new(algorithm)
        with path.open("rb") as stream:
            for chunk in iter(lambda: stream.read(1024 * 1024), b""):
                digest.update(chunk)
        if digest.hexdigest() != checksum.text.strip().lower():
            raise ValueError(f"Metadata checksum mismatch: {href}")


if __name__ == "__main__":
    if len(sys.argv) != 2:
        sys.exit("usage: verify-rocky-metadata.py <architecture-repo>")
    try:
        verify(Path(sys.argv[1]))
    except (OSError, ValueError, ET.ParseError) as error:
        sys.exit(f"Metadata verification failed: {error}")
