#!/usr/bin/env python3
"""Real, disposable Rocky 9 RPM/GPG/DNF integration checks; run as container root.

Only synthetic keys and packages are created. No production key, repository,
DNF cache, host RPM database, or running service is accessed.
"""
import os
from pathlib import Path
import shutil
import subprocess
import tempfile
import xml.etree.ElementTree as ET


CODE = Path(__file__).resolve().parent


def run(*args, ok=True, env=None):
    result = subprocess.run(args, env=env, stdout=subprocess.PIPE,
                            stderr=subprocess.STDOUT, text=True)
    if (result.returncode == 0) != ok:
        raise AssertionError(f"unexpected exit {result.returncode}: {args}\n"
                             f"{result.stdout}")
    return result.stdout


def key(root, name):
    home = root / name
    home.mkdir(mode=0o700)
    run("gpg", "--batch", "--homedir", str(home), "--pinentry-mode",
        "loopback", "--passphrase", "", "--quick-generate-key",
        f"{name} synthetic fixture <{name}@example.invalid>", "rsa2048", "sign", "0")
    output = run("gpg", "--batch", "--homedir", str(home),
                 "--with-colons", "--list-keys")
    fingerprint = next(line.split(":")[9] for line in output.splitlines()
                       if line.startswith("fpr:"))
    public = root / f"{name}.pub"
    with public.open("wb") as stream:
        subprocess.run(["gpg", "--batch", "--homedir", str(home),
                        "--armor", "--export", fingerprint],
                       stdout=stream, check=True)
    return home, public, fingerprint


def metadata(repo, home, fingerprint):
    for arch in ("x86_64", "aarch64"):
        path = repo / arch
        run("createrepo_c", str(path))
        xml = path / "repodata/repomd.xml"
        run("gpg", "--batch", "--yes", "--homedir", str(home),
            "--local-user", fingerprint + "!", "--armor", "--detach-sign",
            "--output", str(xml) + ".asc", str(xml))


def verify(repo, public, fingerprint, ok=True):
    return run(str(CODE / "verify-rocky-repo.sh"), str(repo), str(public),
               fingerprint, ok=ok)


def dnf(root, repo, public, label, ok=True, command="install"):
    installroot = root / ("client-" + label)
    installroot.mkdir()
    repos = root / ("repos-" + label)
    repos.mkdir()
    # Use exactly the committed client policy; replace only transport/trust paths.
    policy = (CODE / "f3s-dtail.repo").read_text()
    policy = policy.replace(
        "https://pkgrepo.f3s.buetow.org/rockylinux/9/$basearch/",
        "file://" + str(repo / "x86_64") + "/")
    policy = policy.replace("file:///etc/pki/rpm-gpg/RPM-GPG-KEY-f3s-rocky",
                            "file://" + str(public))
    (repos / "f3s-dtail.repo").write_text(policy)
    run("rpm", "--root", str(installroot), "--initdb")
    run("rpmkeys", "--root", str(installroot), "--import", str(public))
    action = ["install", "f3s-signing-fixture"] if command == "install" else [command]
    output = run("dnf", "-y", "--installroot=" + str(installroot),
                 "--releasever=9", "--disableplugin=*",
                 "--setopt=reposdir=" + str(repos),
                 "--setopt=install_weak_deps=False", *action, ok=ok)
    if ok and command == "install":
        run("rpm", "--root", str(installroot), "-q", "f3s-signing-fixture")
    else:
        assert not (installroot / "usr/share/f3s-signing-fixture/token").exists()
    return output


def publication(root, stage):
    destination = root / "published"
    destination.mkdir()
    (destination / "old-generation").touch()
    previous = root / "published.previous"
    script = str(CODE / "publish-rocky-repo.sh")
    run("sh", script, str(stage), str(destination))
    assert (previous / "old-generation").exists()
    assert (destination / "x86_64/repodata/repomd.xml.asc").exists()
    # A second promotion must preserve the retained rollback generation.
    run("sh", script, str(stage), str(destination), ok=False)
    assert (previous / "old-generation").exists()
    shutil.rmtree(destination)
    previous.rename(destination)
    failbin = root / "failbin"
    failbin.mkdir()
    mv = failbin / "mv"
    mv.write_text("""#!/bin/sh
case "$1" in
  */.rocky-incoming.*) exit 91 ;;
esac
exec /usr/bin/mv "$@"
""")
    mv.chmod(0o755)
    run("sh", script, str(stage), str(destination), ok=False,
        env={**os.environ, "PATH": str(failbin) + ":" + os.environ["PATH"]})
    assert (destination / "old-generation").exists()
    assert not previous.exists()
    assert not (root / "published.publish-lock").exists()
    print("PASS publication preserves old generation and restores it on promotion failure")
    # Deliver a real signal immediately after the successful live->previous
    # rename, before the publisher can execute its next shell statement.
    mv.write_text("""#!/bin/sh
/usr/bin/mv "$@" || exit "$?"
if [ "$1" = "$PUBLISH_TEST_DESTINATION" ]; then
    kill -TERM "$PPID"
fi
""")
    run("sh", script, str(stage), str(destination), ok=False,
        env={**os.environ, "PATH": str(failbin) + ":" + os.environ["PATH"],
             "PUBLISH_TEST_DESTINATION": str(destination)})
    assert (destination / "old-generation").exists()
    assert not previous.exists()
    assert not (root / "published.publish-lock").exists()
    assert not list(root.glob(".rocky-incoming.*"))
    print("PASS TERM immediately after first rename restores the live generation")


def main():
    for tool in ("gpg", "gpgv", "rpm", "rpmbuild", "rpmsign", "createrepo_c", "dnf"):
        assert shutil.which(tool), f"missing {tool}"
    with tempfile.TemporaryDirectory(prefix="rocky-signing-fixtures-") as temp:
        root = Path(temp)
        home, public, fingerprint = key(root, "trusted")
        other_home, other_public, other_fingerprint = key(root, "untrusted")
        top = root / "rpmbuild"
        for subdir in ("BUILD", "BUILDROOT", "RPMS", "SOURCES", "SPECS", "SRPMS"):
            (top / subdir).mkdir(parents=True)
        # Incompressible content makes the RPM exceed 64 KiB: payload corruption
        # is exercised, not just modification of a small metadata header.
        (top / "SOURCES/token").write_bytes(os.urandom(131072))
        spec = top / "SPECS/fixture.spec"
        spec.write_text("""Name: f3s-signing-fixture
Version: 1
Release: 1
Summary: Synthetic signature acceptance fixture
License: MIT
BuildArch: noarch
AutoReqProv: no
%description
Synthetic offline integration fixture.
%install
mkdir -p %{buildroot}/usr/share/f3s-signing-fixture
cp %{_sourcedir}/token %{buildroot}/usr/share/f3s-signing-fixture/token
%files
/usr/share/f3s-signing-fixture/token
""")
        run("rpmbuild", "--define", "_topdir " + str(top), "-bb", str(spec))
        unsigned = next((top / "RPMS/noarch").glob("*.rpm"))
        base = root / "signed"
        for arch in ("x86_64", "aarch64"):
            (base / arch).mkdir(parents=True)
            shutil.copy2(unsigned, base / arch)
        run(str(CODE / "sign-rocky-repo.sh"), str(base), str(public),
            fingerprint, str(home))
        verify(base, public, fingerprint)
        dnf(root, base, public, "valid-cache", command="makecache")
        dnf(root, base, public, "valid")
        publication(root, base)
        # Optional export contains public artifacts only, for another RPM
        # version's verifier. Synthetic secret keys remain inside this tempdir.
        public_output = os.environ.get("ROCKY_PUBLIC_FIXTURE_OUT")
        if public_output:
            shutil.copytree(base, public_output)
            (Path(public_output) / "fingerprint").write_text(fingerprint + "\n")
        print("PASS signed RPMs + signed metadata accepted by gate and DNF")

        def fixture(label):
            path = root / label
            shutil.copytree(base, path)
            return path

        for label in ("missing-reference", "corrupt-reference"):
            bad = fixture(label)
            for arch in ("x86_64", "aarch64"):
                repodata = bad / arch / "repodata"
                if label == "missing-reference":
                    # Preserve the valid signed index, but remove every file
                    # it names, reproducing the publication-gate defect.
                    for path in repodata.iterdir():
                        if path.name not in ("repomd.xml", "repomd.xml.asc"):
                            path.unlink()
                else:
                    xml = ET.parse(repodata / "repomd.xml").getroot()
                    ns = "{http://linux.duke.edu/metadata/repo}"
                    primary = next(entry for entry in xml.findall(ns + "data")
                                   if entry.get("type") == "primary")
                    path = bad / arch / primary.find(ns + "location").get("href")
                    data = bytearray(path.read_bytes())
                    data[-1] ^= 1
                    path.write_bytes(data)
            output = verify(bad, public, fingerprint, ok=False)
            assert "Metadata verification failed:" in output, output
            if label == "corrupt-reference":
                assert "Metadata checksum mismatch:" in output, output
            dnf(root, bad, public, label, ok=False, command="makecache")
            print(f"PASS {label} rejected by gate and actual DNF makecache")

        for label, href in (("outside-reference", "../outside-metadata"),
                            ("nonregular-reference", "repodata")):
            bad = fixture(label)
            for arch in ("x86_64", "aarch64"):
                xml = bad / arch / "repodata/repomd.xml"
                tree = ET.parse(xml)
                ns = "{http://linux.duke.edu/metadata/repo}"
                tree.getroot().find(ns + "data").find(ns + "location").set("href", href)
                tree.write(xml)
                run("gpg", "--batch", "--yes", "--homedir", str(home),
                    "--local-user", fingerprint + "!", "--armor", "--detach-sign",
                    "--output", str(xml) + ".asc", str(xml))
            output = verify(bad, public, fingerprint, ok=False)
            assert "Metadata verification failed:" in output, output
            print(f"PASS authenticated {label} rejected")

        bad = fixture("unsigned-rpm")
        for arch in ("x86_64", "aarch64"):
            shutil.copy2(unsigned, bad / arch / unsigned.name)
        metadata(bad, home, fingerprint)
        verify(bad, public, fingerprint, ok=False)
        output = dnf(root, bad, public, "unsigned-rpm", ok=False)
        assert "not signed" in output, output
        print("PASS unsigned RPM rejected even with trusted signed metadata")

        bad = fixture("tampered-rpm")
        for arch in ("x86_64", "aarch64"):
            package = bad / arch / unsigned.name
            data = bytearray(package.read_bytes())
            assert len(data) > 65536
            data[-32] ^= 1
            package.write_bytes(data)
        metadata(bad, home, fingerprint)
        verify(bad, public, fingerprint, ok=False)
        dnf(root, bad, public, "tampered-rpm", ok=False)
        print("PASS payload tampering rejected despite fresh metadata checksums")

        bad = fixture("untrusted-rpm")
        for arch in ("x86_64", "aarch64"):
            package = bad / arch / unsigned.name
            shutil.copy2(unsigned, package)
            run("rpmsign", "--addsign", "--define", "_gpg_path " + str(other_home),
                "--define", "_gpg_name " + other_fingerprint + "!", str(package),
                env={**os.environ, "GNUPGHOME": str(other_home)})
        metadata(bad, home, fingerprint)
        verify(bad, public, fingerprint, ok=False)
        dnf(root, bad, public, "untrusted-rpm", ok=False)
        print("PASS untrusted RPM signer rejected with trusted signed metadata")

        for label in ("unsigned-metadata", "tampered-metadata", "untrusted-metadata"):
            bad = fixture(label)
            if label == "untrusted-metadata":
                metadata(bad, other_home, other_fingerprint)
            else:
                for arch in ("x86_64", "aarch64"):
                    xml = bad / arch / "repodata/repomd.xml"
                    if label == "unsigned-metadata":
                        Path(str(xml) + ".asc").unlink()
                    else:
                        with xml.open("a") as stream:
                            stream.write("\n<!-- synthetic tampering -->\n")
            verify(bad, public, fingerprint, ok=False)
            dnf(root, bad, public, label, ok=False)
            print(f"PASS {label} rejected by gate and DNF")

        verify(base, other_public, fingerprint, ok=False)
        run(str(CODE / "sign-rocky-repo.sh"), "--check", str(public),
            fingerprint, str(other_home), ok=False)
        print("PASS wrong public fingerprint and missing signing identity fail closed")
    print("All synthetic Rocky 9 signing checks passed")


if __name__ == "__main__":
    main()
