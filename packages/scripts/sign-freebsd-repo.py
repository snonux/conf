#!/usr/bin/env python3
"""Run a freebsd-repo.sh publication and sign its catalog on the controller.

The private key never leaves this machine. COMMAND (normally ssh to the
storage host) runs freebsd-repo.sh, which sends the catalog it is about to
publish over stdout and waits for signatures on stdin.

The storage host re-indexes every package in the repository, so blindly
signing would also approve a package somebody swapped there. Therefore each
package must either have the checksum listed in the last catalog signed with
this key, or be allowed explicitly: --allow-name for the package being
published (it is built on the storage host, its checksum is not known here),
--allow-file for a reviewed local copy (first signing, a package assembled and
checked here, rollback from .attic).
"""
import argparse
import base64
import hashlib
import json
import subprocess
import sys
import tempfile

FILES = ("data", "packagesite.yaml")
# pkg(8)'s own base32 alphabet; it encodes the lowest bits first.
BASE32 = "ybndrfg8ejkmcpqxot1uwisza345h769"


class Refused(Exception):
    """The catalog must not be signed."""


def openssl(*args, data):
    return subprocess.run(["openssl", *args], input=data, capture_output=True, check=False)


def sign(key, content):
    """pkg(8) signs the hex SHA256 of the file, itself hashed with SHA256."""
    digest = hashlib.sha256(content).hexdigest()
    result = openssl("dgst", "-sha256", "-sign", key, "-binary", data=digest.encode())
    if result.returncode or not result.stdout:
        raise Refused("openssl could not sign: " + result.stderr.decode(errors="replace"))
    return digest, result.stdout


def check_key_pair(key, public):
    result = openssl("pkey", "-in", key, "-pubout", data=b"")
    with open(public, "rb") as handle:
        if result.returncode or result.stdout != handle.read():
            raise Refused("the private key does not match " + public)


def verified(public, content, signature_path):
    digest = hashlib.sha256(content).hexdigest()
    return openssl("dgst", "-sha256", "-verify", public, "-signature", signature_path,
                   data=digest.encode()).returncode == 0


def catalog_sum(path):
    """The checksum pkg(8) lists for a package file: "2$" + BLAKE2b in base32."""
    with open(path, "rb") as handle:
        number = int.from_bytes(hashlib.blake2b(handle.read()).digest(), "little")
    return "2$" + "".join(BASE32[number >> shift & 31] for shift in range(0, 512, 5))


def package_key(entry):
    return entry["name"], entry["version"], entry["repopath"], entry["sum"]


def packages(name, content):
    """Return {(name, version, path, sum)} of either catalog file."""
    if name == "data":
        entries = json.loads(content)["packages"]
    else:
        entries = [json.loads(line) for line in content.splitlines() if line.strip()]
    found = {package_key(entry) for entry in entries}
    if not found or len(found) != len(entries):
        raise Refused(name + " is empty or lists a package twice")
    return found


def live_sums(sections, public, scratch):
    """Checksums in the live catalog, if this key signed it."""
    if "live-data" not in sections:
        return set()
    path = scratch + "/live.sig"
    with open(path, "wb") as handle:
        handle.write(sections["live-data.sig"])
    if not verified(public, sections["live-data"], path):
        raise Refused("the live catalog carries a signature this key did not make")
    return {entry[3] for entry in packages("data", sections["live-data"])}


def approve(sections, trusted, names, sums):
    """Refuse unless both files agree and every package is accounted for."""
    if any(name not in sections for name in FILES):
        raise Refused("the storage host sent an incomplete catalog")
    listed = packages("data", sections["data"])
    if listed != packages("packagesite.yaml", sections["packagesite.yaml"]):
        raise Refused("data and packagesite.yaml list different packages")
    for name, version, _, digest in sorted(listed):
        if digest in trusted:
            reason = "unchanged since the last signed catalog"
        elif digest in sums:
            reason = "same as the reviewed file"
        elif name in names:
            reason = "being published"
        else:
            raise Refused(f"{name}-{version} changed or is new: {digest}")
        print(f"  signing {name}-{version} {digest[:16]}... ({reason})", flush=True)


def read_catalog(stream):
    """Pass ordinary output through; return the sections, or None at the end."""
    sections, name, body = {}, None, []
    for raw in stream:
        line = raw.decode(errors="replace").rstrip("\n")
        word, _, rest = line.partition(" ")
        if word == "CATALOG-BEGIN":
            name, body = rest, []
        elif word == "CATALOG-END":
            sections[rest] = base64.b64decode("".join(body), validate=True)
            name = None
        elif word == "CATALOG-SIGN":
            return sections
        elif name is not None:
            body.append(line)
        else:
            print(line, flush=True)
    return None


def answer(process, options, scratch):
    sections = read_catalog(process.stdout)
    if sections is None:
        return False
    trusted = live_sums(sections, options.public, scratch)
    reviewed = {catalog_sum(path) for path in options.allow_file}
    approve(sections, trusted, options.allow_name, reviewed)
    for name in FILES:
        digest, signature = sign(options.key, sections[name])
        encoded = base64.b64encode(signature).decode()
        process.stdin.write(f"SIGNATURE {digest} {encoded}\n".encode())
    process.stdin.close()
    if read_catalog(process.stdout) is not None:
        raise Refused("the storage host asked for a second signature")
    return True


def parse_options():
    parser = argparse.ArgumentParser(description=__doc__.splitlines()[0])
    parser.add_argument("--key", required=True)
    parser.add_argument("--public", required=True)
    parser.add_argument("--allow-name", action="append", default=[])
    parser.add_argument("--allow-file", action="append", default=[])
    parser.add_argument("command", nargs="+")
    return parser.parse_args()


def main():
    options = parse_options()
    with tempfile.TemporaryDirectory() as scratch:
        check_key_pair(options.key, options.public)
        process = subprocess.Popen(options.command, stdin=subprocess.PIPE, stdout=subprocess.PIPE)
        try:
            signed = answer(process, options, scratch)
        except BaseException:
            # Closing stdin makes freebsd-repo.sh fail and keep the live catalog.
            process.stdin.close()
            process.stdout.read()
            process.wait()
            raise
        status = process.wait()
    if status == 0 and not signed:
        raise Refused("the command finished without asking for a signature")
    return status


if __name__ == "__main__":
    try:
        sys.exit(main())
    except Refused as error:
        sys.exit(f"sign-freebsd-repo: refused: {error}")
