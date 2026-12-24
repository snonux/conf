#!/usr/bin/env python3
"""Sign a NetBSD package on the controller, without a NetBSD host.

Writes the format of "pkg_admin x509-sign-package" (an ar archive holding a
list of block hashes, its detached PKCS#7 signature and the untouched
package), which pkg_add checks when VERIFIED_INSTALLATION is set. Doing it
here keeps the private key off pi0, where the package is assembled.

pi0 must not be able to slip something into what gets signed. The package may
therefore hold only the files named with --expect, each identical to the local
file it was built from, the links named with --link, and no install scripts or
packing-list commands.
"""
import argparse
import gzip
import hashlib
import os
import re
import subprocess
import sys
import tarfile
import tempfile
import time

BLOCK = 65536
METADATA = {"+CONTENTS", "+COMMENT", "+DESC", "+BUILD_INFO"}
# Everything else (@exec, @mode, @pkgdep, ...) is unused by our packages.
DIRECTIVES = {"@name", "@cwd /", "@owner root", "@group wheel", "@ignore"}


class Refused(Exception):
    """The package must not be signed."""


def split_pairs(values, option):
    pairs = {}
    for value in values:
        path, separator, target = value.partition("=")
        if not separator or not path or not target:
            raise Refused(f"{option} needs PATH=VALUE, got {value!r}")
        pairs[path] = target
    return pairs


def package_name(contents):
    names = [line[6:] for line in contents if line.startswith("@name ")]
    if len(names) != 1 or not re.fullmatch(r"[A-Za-z0-9_.+-]+-[0-9][A-Za-z0-9_.]*", names[0]):
        raise Refused(f"unusable package name {names}")
    return names[0]


def check_packing_list(contents, payload):
    """Allow only the known directives, and exactly the payload paths."""
    listed = set()
    for line in contents:
        if line.startswith(("@name ", "@comment ")) or line in DIRECTIVES or line in METADATA:
            continue
        if line.startswith("@") or line in listed:
            raise Refused(f"packing list has unexpected {line!r}")
        listed.add(line)
    if listed != payload:
        raise Refused(f"packing list differs from the files: {sorted(listed ^ payload)}")


def check_member(archive, member, files, links):
    """Check one payload member against what the controller built."""
    if member.isfile() and member.name in files:
        if member.mode & 0o7022:
            raise Refused(f"{member.name} has mode {member.mode:o}")
        with open(files[member.name], "rb") as handle:
            if archive.extractfile(member).read() != handle.read():
                raise Refused(f"{member.name} differs from {files[member.name]}")
    elif not (member.issym() and links.get(member.name) == member.linkname):
        raise Refused(f"unexpected {member.name}")


def check_package(path, files, links):
    """Return the package name after comparing every member."""
    seen, contents = set(), None
    with tarfile.open(path, "r:gz") as archive:
        for member in archive:
            if member.name in seen:
                raise Refused(f"{member.name} appears twice")
            seen.add(member.name)
            if member.name in METADATA and member.isfile():
                if member.name == "+CONTENTS":
                    contents = archive.extractfile(member).read().decode().splitlines()
            else:
                check_member(archive, member, files, links)
    payload = set(files) | set(links)
    if contents is None or seen - METADATA != payload:
        raise Refused(f"missing files: {sorted(payload - seen)}")
    check_packing_list(contents, payload)
    name = package_name(contents)
    if os.path.basename(path) != name + ".tgz":
        raise Refused(f"{path} contains {name}")
    return name


def hash_list(name, data):
    blocks = [hashlib.sha512(data[i:i + BLOCK]).hexdigest() for i in range(0, len(data), BLOCK)]
    return (f"pkgsrc signature\n\nversion: 1\npkgname: {name}\nalgorithm: SHA512\n"
            f"block size: {BLOCK}\nfile size: {len(data)}\n\n"
            + "".join(block + "\n" for block in blocks) + "end pkgsrc signature\n").encode()


def openssl(*args, data):
    result = subprocess.run(["openssl", *args], input=data, capture_output=True, check=False)
    if result.returncode:
        raise Refused("openssl: " + result.stderr.decode(errors="replace").strip())
    return result.stdout


def sign(key, cert, content):
    """Sign, then verify against the certificate the Pis have."""
    signature = openssl("smime", "-sign", "-binary", "-noattr", "-md", "sha256", "-outform", "PEM",
                        "-signer", cert, "-inkey", key, data=content)
    with tempfile.NamedTemporaryFile() as handle:
        handle.write(signature)
        handle.flush()
        openssl("smime", "-verify", "-binary", "-inform", "PEM", "-in", handle.name,
                "-content", "/dev/stdin", "-CAfile", cert, "-purpose", "any", data=content)
    return signature


def ar_member(name, data, when):
    """BSD ar: names over 16 bytes are stored in front of the data."""
    encoded = name.encode()
    field = encoded
    if len(encoded) > 16:
        field, data = b"#1/%d" % len(encoded), encoded + data
    header = b"%-16s%-12d%-6d%-6d%-8s%-10d`\n" % (field, when, 0, 0, b"100644", len(data))
    return header + data + b"\n" * (len(data) % 2)


def main():
    parser = argparse.ArgumentParser(description=__doc__.splitlines()[0])
    parser.add_argument("--key", required=True)
    parser.add_argument("--cert", required=True)
    parser.add_argument("--expect", action="append", default=[], metavar="PATH=LOCALFILE")
    parser.add_argument("--link", action="append", default=[], metavar="PATH=TARGET")
    parser.add_argument("package")
    parser.add_argument("signed")
    args = parser.parse_args()
    if os.stat(args.key).st_mode & 0o077:
        raise Refused(f"{args.key} is readable by others")
    name = check_package(args.package, split_pairs(args.expect, "--expect"),
                         split_pairs(args.link, "--link"))
    with open(args.package, "rb") as handle:
        data = handle.read()
    content = hash_list(name, data)
    now = int(time.time())
    archive = b"!<arch>\n" + b"".join(ar_member(*member, now) for member in (
        ("+PKG_HASH", content), ("+PKG_SIGNATURE", sign(args.key, args.cert, content)),
        (name + ".tgz", data)))
    # "x": never overwrite, the unsigned input included.
    with open(args.signed, "xb") as handle:
        handle.write(archive)
    print(f"signed {name}")


if __name__ == "__main__":
    try:
        main()
    except (Refused, OSError, tarfile.TarError, gzip.BadGzipFile, UnicodeDecodeError, EOFError) as error:
        sys.exit(f"sign-netbsd-package: refused: {error}")
