# Build and upload custom packages to the f3s package repository.
#
# Single-binary Go packages (pure Go, cross-compiled):
#   make pkg NAME=gogios SRC=/home/paul/git/gogios          # both OSes
#   make pkg-freebsd NAME=gogios SRC=/home/paul/git/gogios  # FreeBSD only
#   make pkg-openbsd NAME=gogios SRC=/home/paul/git/gogios  # OpenBSD only
#   make pkg-netbsd  NAME=f3sctl SRC=/home/paul/git/f3sctl  # NetBSD aarch64 only
#
# Repository metadata:
#   make netbsd-summary                                      # regenerate pkg_summary.gz
#                                                            # across the whole NetBSD repo
#   make freebsd-reindex                                     # regenerate the FreeBSD catalog
#                                                            # across the whole FreeBSD repo
#                                                            # (native test, run on f0:
#                                                            # tests/test_freebsd_repo.sh)
#
# Multi-binary / CGo packages (built natively on OpenBSD build VM):
#   make dtail-openbsd                                       # DTail for OpenBSD
#   make dtail-freebsd                                       # DTail for FreeBSD (cross-compiled, nozstd)
#   make dtail-netbsd                                        # DTail for NetBSD 11.0/aarch64 (cross-compiled, nozstd; packaged on pi0)
#   make dtail-netbsd11                                      # Compatibility alias for dtail-netbsd
#   make dtail-rocky                                         # DTail RPM repo for Rocky Linux 9 (x86_64 + aarch64)
#
# Build VM management:
#   make buildvm-start   # boot the OpenBSD build VM
#   make buildvm-stop    # shut it down
#
# Signing: every published package or catalog is signed. The FreeBSD, NetBSD
# and Rocky keys live on this machine only (keys/README.md), the OpenBSD key on
# $(OPENBSD_HOST); without its key a build stops instead of publishing.
#
# Required variables (single-binary):
#   NAME  — package name (e.g. gogios)
#   SRC   — path to the Go project root (must have cmd/$(NAME)/main.go
#           and internal/version.go with a Version constant)
#
# Optional variables (single-binary):
#   COMMENT     — one-line package description
#   DESC        — longer description (for OpenBSD desc file)
#   MAINTAINER  — maintainer email
#   WWW         — project URL
#   ENTRY       — Go main package path relative to SRC (default: cmd/$(NAME)/main.go)

SHELL := /bin/bash
# -e: with .ONESHELL a whole recipe runs as one shell script, so without -e a
# failing intermediate line (remote pkg_create, scp, doas cp upload, ...)
# would NOT stop the recipe and make would exit 0 — silently "succeeding".
# -o pipefail: without it a pipeline only reports the last command's status,
# so e.g. a failing "git archive | ssh ... tar" would still exit 0 as long
# as tar succeeds on the (truncated) stream.
.SHELLFLAGS := -e -o pipefail -c
.ONESHELL:
# Recipes call make through this name. "make -n" still executes every recipe
# that mentions the MAKE variable itself, and with .ONESHELL that is the whole
# recipe: a dry run would build, and publish, for real.
SUBMAKE := $(MAKE)

# SSH targets for production hosts
FREEBSD_HOST := f0.lan.buetow.org
FREEBSD_SSH  := ssh -p 22
FREEBSD_SCP  := scp -P 22
OPENBSD_HOST := rex@fishfinger.buetow.org
OPENBSD_SSH  := ssh
OPENBSD_SCP  := scp
# pi0/pi1 were re-imaged to NetBSD; aarch64 RPMs are built on pi2 (Rocky Linux)
ROCKY_ARM_BUILD_HOST := paul@pi2.lan.buetow.org
ROCKY_ARM_SSH := ssh -p 22
ROCKY_ARM_SCP := scp -P 22
# NetBSD packages are assembled natively (pkg_create needs a matching NetBSD host)
NETBSD_BUILD_HOST := paul@pi0.lan.buetow.org
NETBSD_SSH := ssh -p 22
NETBSD_SCP := scp -P 22

# Local OpenBSD build VM (QEMU/KVM) for native compilation
BUILDVM_SSH  := ssh -o StrictHostKeyChecking=no -p 2222
BUILDVM_SCP  := scp -o StrictHostKeyChecking=no -P 2222
BUILDVM_HOST := pbuild@localhost
BUILDVM_DIR  := $(dir $(abspath $(lastword $(MAKEFILE_LIST))))buildvm

# NFS-backed PV on f0
PV_BASE         := /data/nfs/k3svolumes/pkgrepo
FREEBSD_REPO    := freebsd/FreeBSD:15:amd64/latest
# Must match the frontends' release and customOpenBSDPackages in
# gonf/frontends/monitoring.go (the build VM runs the same release).
OPENBSD_VERSION := 8.0
OPENBSD_REPO    := openbsd/$(OPENBSD_VERSION)/packages/amd64
NETBSD_VERSION  := 11.0
NETBSD_REPO     = netbsd/$(NETBSD_VERSION)/packages/aarch64
ROCKY_VERSION   := 9
ROCKY_REPO      := rockylinux/$(ROCKY_VERSION)
# Signing: the public halves are committed, the private keys stay on earth
# (keys/README.md).
KEYS               := $(dir $(abspath $(lastword $(MAKEFILE_LIST))))keys
SIGNING_HOME       ?= $(if $(XDG_DATA_HOME),$(XDG_DATA_HOME),$(HOME)/.local/share)/f3s-package-signing
ROCKY_PUBLIC_KEY   := $(KEYS)/rocky-rpm.pub
ROCKY_FINGERPRINT  := C54FFB27F88E18DB70E1EEA10B6F372191D127B6
ROCKY_SIGNING_HOME ?= $(SIGNING_HOME)/gnupg
FREEBSD_PUBLIC_KEY := $(KEYS)/freebsd-repo.pub

# Defaults for package metadata
COMMENT    ?= $(NAME)
DESC       ?= $(NAME)
MAINTAINER ?= paul@buetow.org
WWW        ?= https://buetow.org
ENTRY      ?= cmd/$(NAME)/main.go

SCRIPTS := $(dir $(abspath $(lastword $(MAKEFILE_LIST))))scripts
# Goes before the ssh command that ends in freebsd-repo.sh and signs its
# catalog. FREEBSD_SIGN_ARGS allows a reviewed local copy of a package the
# signed catalog does not know, e.g. '--allow-file=/tmp/f3sctl-0.11.6.pkg'
# for an older version taken back from .attic.
# NetBSD packages come back from pi0 unsigned and are signed here. The signer
# compares every file with the local build, so list all of them (--expect).
NETBSD_CERT := $(KEYS)/netbsd-pkg.pem
NETBSD_SIGN = $(SCRIPTS)/sign-netbsd-package.py --key '$(SIGNING_HOME)/netbsd-pkg.key' --cert '$(NETBSD_CERT)'
FREEBSD_SIGN = $(SCRIPTS)/sign-freebsd-repo.py --key '$(SIGNING_HOME)/freebsd-repo.key' --public '$(FREEBSD_PUBLIC_KEY)' $(FREEBSD_SIGN_ARGS)

# Extract version from internal/version.go, stripping the "v" prefix.
#
# Anchored on the declaration rather than matching bare "Version" anywhere in
# the file: a doc comment mentioning the word (f3sctl's explains this very
# grep) otherwise matches too, and the multi-line result gets spliced into the
# remote command line and mangles it.
VERSION = $(shell grep -m1 '^const Version' $(SRC)/internal/version.go | sed 's/.*"\(.*\)"/\1/' | tr -d v)

# DTail settings
DTAIL_SRC      := /home/paul/git/dtail
# DTAIL_REF selects the dtail commit the OpenBSD build archives (default HEAD).
# The version is read from that same commit, not the working tree, so a
# rebuild of an older release (e.g. make dtail-openbsd DTAIL_REF=e76e0e6, the
# source of the published 4.3.2-ng) gets its matching version string.
# OpenBSD and FreeBSD honor it; the other cross-compiled targets build the checkout.
DTAIL_REF      ?= HEAD
DTAIL_VERSION   = $(shell git -C $(DTAIL_SRC) show $(DTAIL_REF):internal/version/version.go 2>/dev/null | grep 'Version string' | sed 's/.*"\(.*\)"/\1/')
# FreeBSD revisions distinguish repackaged builds when upstream keeps its label.
# Increment after source/toolchain/assets change; publication never overwrites a version.
DTAIL_FREEBSD_REVISION ?= 1
DTAIL_FREEBSD_BUNDLE ?= /tmp/dtail-freebsd-binaries
DTAIL_BINARIES := dserver dcat dgrep dmap dtail dtailhealth
# NetBSD package versions must not contain dashes (dash separates name from
# version in pkg naming), so 4.3.2-ng becomes 4.3.2ng
DTAIL_NETBSD_VERSION = $(shell echo $(DTAIL_VERSION) | tr -d '-')
CONF_FRONTENDS := $(abspath $(dir $(abspath $(lastword $(MAKEFILE_LIST))))../frontends)
DTAIL_RPM_FILES := $(abspath $(dir $(abspath $(lastword $(MAKEFILE_LIST))))files/dtail-rocky)

.PHONY: pkg pkg-freebsd pkg-openbsd pkg-netbsd netbsd-summary freebsd-reindex dtail-openbsd dtail-freebsd dtail-netbsd dtail-netbsd11 dtail-rocky dtail-rocky-prepare dtail-rocky-publish check-vars check-dtail-version clean
.PHONY: buildvm-start buildvm-stop buildvm-ensure

# --- Build VM management ---

buildvm-start:
	@$(BUILDVM_DIR)/start.sh

buildvm-stop:
	@$(BUILDVM_DIR)/stop.sh

# Ensure the build VM is running before native builds
buildvm-ensure:
	@if ! $(BUILDVM_SSH) $(BUILDVM_HOST) true 2>/dev/null; then \
		echo "Build VM not running, starting..."; \
		$(BUILDVM_DIR)/start.sh; \
	fi

# --- Single-binary Go packages (cross-compiled on Linux) ---

check-vars:
ifndef NAME
	$(error NAME is required — e.g. make pkg NAME=gogios SRC=~/git/gogios)
endif
ifndef SRC
	$(error SRC is required — e.g. make pkg NAME=gogios SRC=~/git/gogios)
endif
	@test -f "$(SRC)/$(ENTRY)" || { echo "Error: $(SRC)/$(ENTRY) not found"; exit 1; }
	@test -n "$(VERSION)" || { echo "Error: could not extract version from $(SRC)/internal/version.go"; exit 1; }
	@echo "Package: $(NAME) $(VERSION)"

# Cross-compile for FreeBSD amd64
/tmp/$(NAME)-freebsd: check-vars
	@echo "Cross-compiling $(NAME) for FreeBSD/amd64..."
	cd $(SRC) && GOOS=freebsd GOARCH=amd64 go build -o $@ $(ENTRY)

# Cross-compile for OpenBSD amd64
/tmp/$(NAME)-openbsd: check-vars
	@echo "Cross-compiling $(NAME) for OpenBSD/amd64..."
	cd $(SRC) && GOOS=openbsd GOARCH=amd64 go build -o $@ $(ENTRY)

# Build, package, and publish the FreeBSD package.
#
# Everything travels in a private mktemp job directory on f0: the binary,
# pkg-freebsd.sh and freebsd-repo.sh, which places the package in All/ and
# regenerates the catalog over the WHOLE repository (see freebsd-reindex).
pkg-freebsd: /tmp/$(NAME)-freebsd
	@echo "Packaging $(NAME) $(VERSION) for FreeBSD..."
	job=$$($(FREEBSD_SSH) $(FREEBSD_HOST) "umask 077; mktemp -d /tmp/pkg-freebsd.XXXXXXXXXX")
	$(FREEBSD_SCP) /tmp/$(NAME)-freebsd "$(FREEBSD_HOST):$$job/$(NAME)"
	$(FREEBSD_SCP) $(SCRIPTS)/pkg-freebsd.sh $(SCRIPTS)/freebsd-repo.sh '$(FREEBSD_PUBLIC_KEY)' "$(FREEBSD_HOST):$$job/"
	$(FREEBSD_SIGN) --allow-name '$(NAME)' -- $(FREEBSD_SSH) $(FREEBSD_HOST) "/bin/sh $$job/pkg-freebsd.sh \
		'$(NAME)' '$(VERSION)' '$(COMMENT)' '$(DESC)' '$(MAINTAINER)' '$(WWW)' \
		'$(PV_BASE)/$(FREEBSD_REPO)'"
	$(FREEBSD_SSH) $(FREEBSD_HOST) "rm -rf $$job"
	rm -f /tmp/$(NAME)-freebsd

# Regenerate the FreeBSD repo catalog (data.pkg, packagesite.pkg, meta.conf,
# meta) from the packages in All/, the step pkg-freebsd and
# dtail-freebsd-publish end with. Only the newest version of each name stays
# in All/; older ones move to .attic. Use it after removing a package by
# hand, after a rollback (see the header of freebsd-repo.sh: the newer file
# must leave All/ too) or to repair a catalog. The catalog is staged next to
# the repository, checked to list each All/*.pkg and only then renamed into
# place, so a failure keeps the previous catalog.
freebsd-reindex:
	@echo "Regenerating the FreeBSD repo catalog..."
	job=$$($(FREEBSD_SSH) $(FREEBSD_HOST) "umask 077; mktemp -d /tmp/freebsd-repo.XXXXXXXXXX")
	$(FREEBSD_SCP) $(SCRIPTS)/freebsd-repo.sh '$(FREEBSD_PUBLIC_KEY)' "$(FREEBSD_HOST):$$job/"
	$(FREEBSD_SIGN) -- $(FREEBSD_SSH) $(FREEBSD_HOST) "doas /bin/sh $$job/freebsd-repo.sh index '$(PV_BASE)/$(FREEBSD_REPO)'"
	$(FREEBSD_SSH) $(FREEBSD_HOST) "rm -rf $$job"

# Build, package, sign, and upload the OpenBSD package
pkg-openbsd: /tmp/$(NAME)-openbsd
	@echo "Packaging $(NAME) $(VERSION) for OpenBSD..."
	$(OPENBSD_SCP) /tmp/$(NAME)-openbsd $(OPENBSD_HOST):/tmp/$(NAME)
	$(OPENBSD_SCP) $(SCRIPTS)/pkg-openbsd.sh $(OPENBSD_HOST):/tmp/pkg-openbsd.sh
	$(OPENBSD_SSH) $(OPENBSD_HOST) "/bin/sh /tmp/pkg-openbsd.sh \
		'$(NAME)' '$(VERSION)' '$(COMMENT)' '$(DESC)'"
	@echo "Copying signed package to PV via f0..."
	$(OPENBSD_SCP) $(OPENBSD_HOST):/tmp/$(NAME)-pkg/out/$(NAME)-$(VERSION).tgz /tmp/$(NAME)-$(VERSION).tgz
	$(FREEBSD_SCP) /tmp/$(NAME)-$(VERSION).tgz $(FREEBSD_HOST):/tmp/$(NAME)-$(VERSION).tgz
	$(FREEBSD_SSH) $(FREEBSD_HOST) "doas cp /tmp/$(NAME)-$(VERSION).tgz $(PV_BASE)/$(OPENBSD_REPO)/ && rm /tmp/$(NAME)-$(VERSION).tgz"
	@# Clean up remote and local temp files
	$(OPENBSD_SSH) $(OPENBSD_HOST) "doas rm -rf /tmp/$(NAME)-pkg /tmp/$(NAME) /tmp/pkg-openbsd.sh"
	rm -f /tmp/$(NAME)-openbsd /tmp/$(NAME)-$(VERSION).tgz
	@echo "OpenBSD package $(NAME)-$(VERSION) uploaded to repo"

# Cross-compile for NetBSD aarch64 (pi0/pi1), package natively on pi0, upload
# via f0, then regenerate the repository index.
#
# CGO_ENABLED=0 keeps the binary static so no NetBSD toolchain is needed here.
/tmp/$(NAME)-netbsd: check-vars
	@echo "Cross-compiling $(NAME) for NetBSD/arm64..."
	cd $(SRC) && CGO_ENABLED=0 GOOS=netbsd GOARCH=arm64 go build -o $@ $(ENTRY)

pkg-netbsd: /tmp/$(NAME)-netbsd
	@echo "Packaging $(NAME) $(VERSION) for NetBSD on $(NETBSD_BUILD_HOST)..."
	@# Clear stale artifacts so a failed run can never upload an old package.
	$(NETBSD_SSH) $(NETBSD_BUILD_HOST) "rm -rf /tmp/$(NAME)-netbsd-pkg /tmp/pkg-netbsd.sh"
	$(NETBSD_SCP) /tmp/$(NAME)-netbsd $(NETBSD_BUILD_HOST):/tmp/$(NAME)-netbsd
	$(NETBSD_SCP) $(SCRIPTS)/pkg-netbsd.sh $(NETBSD_BUILD_HOST):/tmp/pkg-netbsd.sh
	$(NETBSD_SSH) $(NETBSD_BUILD_HOST) "/bin/sh /tmp/pkg-netbsd.sh \
		'$(NAME)' '$(VERSION)' '$(COMMENT)' '$(DESC)'"
	@echo "Copying package to PV via f0..."
	job=$$(mktemp -d /tmp/pkg-netbsd.XXXXXXXXXX)
	$(NETBSD_SCP) $(NETBSD_BUILD_HOST):/tmp/$(NAME)-netbsd-pkg/out/$(NAME)-$(VERSION).tgz "$$job/"
	rm -f /tmp/$(NAME)-netbsd-$(VERSION).tgz
	@# The link is the CGI name of f3sctl, see pkg-netbsd.sh.
	$(NETBSD_SIGN) --expect 'usr/local/bin/$(NAME)=/tmp/$(NAME)-netbsd' \
		$(if $(filter f3sctl,$(NAME)),--link usr/local/libexec/cgi-bin/f3sctl=../../bin/f3sctl) \
		"$$job/$(NAME)-$(VERSION).tgz" /tmp/$(NAME)-netbsd-$(VERSION).tgz
	rm -r "$$job"
	$(FREEBSD_SCP) /tmp/$(NAME)-netbsd-$(VERSION).tgz $(FREEBSD_HOST):/tmp/$(NAME)-netbsd-$(VERSION).tgz
	$(FREEBSD_SSH) $(FREEBSD_HOST) "doas mkdir -p $(PV_BASE)/$(NETBSD_REPO) && \
		doas cp /tmp/$(NAME)-netbsd-$(VERSION).tgz $(PV_BASE)/$(NETBSD_REPO)/$(NAME)-$(VERSION).tgz && \
		rm /tmp/$(NAME)-netbsd-$(VERSION).tgz"
	$(NETBSD_SSH) $(NETBSD_BUILD_HOST) "rm -rf /tmp/$(NAME)-netbsd-pkg /tmp/$(NAME)-netbsd /tmp/pkg-netbsd.sh"
	rm -f /tmp/$(NAME)-netbsd /tmp/$(NAME)-netbsd-$(VERSION).tgz
	@$(SUBMAKE) -C $(CURDIR) --no-print-directory netbsd-summary
	@echo "NetBSD package $(NAME)-$(VERSION) uploaded to repo"

# Regenerate pkg_summary.gz from EVERY package in the NetBSD repo.
#
# The summary describes a repository, not a package, so it must be rebuilt from
# the full set after any upload. Generating it from just-built packages (as the
# dtail script used to) drops everything else from the index the moment there
# is more than one package.
netbsd-summary:
	@echo "Regenerating the NetBSD repo index..."
	@# Stage every published .tgz on the build host: pkg_info -X is a NetBSD
	@# tool, and the repo lives on f0's ZFS/NFS, so the files have to travel.
	$(NETBSD_SSH) $(NETBSD_BUILD_HOST) "rm -rf /tmp/netbsd-repo-pkgs && mkdir -p /tmp/netbsd-repo-pkgs"
	$(FREEBSD_SSH) $(FREEBSD_HOST) "cd $(PV_BASE)/$(NETBSD_REPO) && tar cf - ./*.tgz" | \
		$(NETBSD_SSH) $(NETBSD_BUILD_HOST) "tar xf - -C /tmp/netbsd-repo-pkgs"
	$(NETBSD_SCP) $(SCRIPTS)/netbsd-summary.sh $(NETBSD_BUILD_HOST):/tmp/netbsd-summary.sh
	$(NETBSD_SSH) $(NETBSD_BUILD_HOST) "/bin/sh /tmp/netbsd-summary.sh /tmp/netbsd-repo-pkgs"
	$(NETBSD_SCP) $(NETBSD_BUILD_HOST):/tmp/netbsd-repo-pkgs/pkg_summary.gz /tmp/netbsd-pkg_summary.gz
	$(FREEBSD_SCP) /tmp/netbsd-pkg_summary.gz $(FREEBSD_HOST):/tmp/netbsd-pkg_summary.gz
	$(FREEBSD_SSH) $(FREEBSD_HOST) "doas cp /tmp/netbsd-pkg_summary.gz $(PV_BASE)/$(NETBSD_REPO)/pkg_summary.gz && rm /tmp/netbsd-pkg_summary.gz"
	$(NETBSD_SSH) $(NETBSD_BUILD_HOST) "rm -rf /tmp/netbsd-repo-pkgs /tmp/netbsd-summary.sh"
	rm -f /tmp/netbsd-pkg_summary.gz
	@echo "NetBSD repo index updated"

# Build and upload for both OSes
pkg: pkg-freebsd pkg-openbsd

# --- DTail (multi-binary, native build on OpenBSD VM) ---

# Fail fast when the DTail version cannot be extracted (e.g. wrong DTAIL_SRC)
# — before any VM start, remote work, or /tmp cleanup runs with an empty
# version in the file names.
check-dtail-version:
	@test -n "$(DTAIL_VERSION)" || { echo "Error: could not extract DTail version from $(DTAIL_SRC)"; exit 1; }

# Sync dtail source to build VM and compile natively.
# Native build handles CGo dependencies (e.g. DataDog/zstd).
/tmp/dtail-binaries/.built: check-dtail-version buildvm-ensure
	@echo "Building DTail $(DTAIL_VERSION) natively on OpenBSD build VM..."
	@mkdir -p /tmp/dtail-binaries
	@# Sync source to VM via git archive (excludes build artifacts, saves space)
	$(BUILDVM_SSH) $(BUILDVM_HOST) "rm -rf /tmp/dtail-src"
	cd $(DTAIL_SRC) && git archive $(DTAIL_REF) | $(BUILDVM_SSH) $(BUILDVM_HOST) "mkdir -p /tmp/dtail-src && tar -C /tmp/dtail-src -xf -"
	@# Build all binaries natively on OpenBSD
	$(BUILDVM_SSH) $(BUILDVM_HOST) "cd /tmp/dtail-src && for bin in $(DTAIL_BINARIES); do \
		echo \"  Building \$$bin...\"; \
		go build -o /tmp/\$$bin ./cmd/\$$bin/main.go || exit 1; \
	done"
	@# Retrieve built binaries
	@for bin in $(DTAIL_BINARIES); do \
		$(BUILDVM_SCP) $(BUILDVM_HOST):/tmp/$$bin /tmp/dtail-binaries/$$bin; \
	done
	$(BUILDVM_SSH) $(BUILDVM_HOST) "rm -rf /tmp/dtail-src /tmp/dserver /tmp/dcat /tmp/dgrep /tmp/dmap /tmp/dtail /tmp/dtailhealth"
	@# Bundle config files alongside binaries
	cp $(CONF_FRONTENDS)/etc/dserver/dtail.json.tpl /tmp/dtail-binaries/dtail.json
	cp $(CONF_FRONTENDS)/scripts/dserver-update-key-cache.sh.tpl /tmp/dtail-binaries/dserver-update-key-cache.sh
	cp $(CONF_FRONTENDS)/etc/rc.d/dserver.tpl /tmp/dtail-binaries/dserver.rc
	@touch $@

# Package, sign, and upload the OpenBSD dtail package.
# Binaries are built on the local build VM; packaging and signing happen on fishfinger.
dtail-openbsd: check-dtail-version /tmp/dtail-binaries/.built
	@echo "Packaging dtail $(DTAIL_VERSION) for OpenBSD..."
	@# Remove stale staging artifacts from previous runs so a failed run can
	@# never silently upload an old package.
	rm -f /tmp/dtail-openbsd-$(DTAIL_VERSION).tgz
	$(OPENBSD_SCP) -r /tmp/dtail-binaries $(OPENBSD_HOST):/tmp/dtail-binaries
	$(OPENBSD_SCP) $(SCRIPTS)/pkg-dtail-openbsd.sh $(OPENBSD_HOST):/tmp/pkg-dtail-openbsd.sh
	$(OPENBSD_SSH) $(OPENBSD_HOST) "/bin/sh /tmp/pkg-dtail-openbsd.sh '$(DTAIL_VERSION)'"
	@echo "Copying signed package to PV via f0..."
	@# OS-suffixed staging name: a dash-less version would make the OpenBSD
	@# and NetBSD staging files collide in /tmp (locally and on f0). Only the
	@# final repo copy uses the canonical dtail-<version>.tgz name.
	$(OPENBSD_SCP) $(OPENBSD_HOST):/tmp/dtail-pkg/out/dtail-$(DTAIL_VERSION).tgz /tmp/dtail-openbsd-$(DTAIL_VERSION).tgz
	$(FREEBSD_SCP) /tmp/dtail-openbsd-$(DTAIL_VERSION).tgz $(FREEBSD_HOST):/tmp/dtail-openbsd-$(DTAIL_VERSION).tgz
	$(FREEBSD_SSH) $(FREEBSD_HOST) "doas cp /tmp/dtail-openbsd-$(DTAIL_VERSION).tgz $(PV_BASE)/$(OPENBSD_REPO)/dtail-$(DTAIL_VERSION).tgz && rm /tmp/dtail-openbsd-$(DTAIL_VERSION).tgz"
	@# Clean up remote and local temp files
	$(OPENBSD_SSH) $(OPENBSD_HOST) "doas rm -rf /tmp/dtail-pkg /tmp/dtail-binaries /tmp/pkg-dtail-openbsd.sh"
	rm -rf /tmp/dtail-binaries /tmp/dtail-openbsd-$(DTAIL_VERSION).tgz
	@echo "OpenBSD package dtail-$(DTAIL_VERSION) uploaded to repo"

# FreeBSD stages are explicit so an artifact can be inspected before publication.
.PHONY: dtail-freebsd-build dtail-freebsd-package dtail-freebsd-publish

dtail-freebsd-build:
	@python3 $(SCRIPTS)/build-dtail-freebsd.py --source "$(DTAIL_SRC)" \
		--ref "$(DTAIL_REF)" --revision "$(DTAIL_FREEBSD_REVISION)" \
		--output "$(DTAIL_FREEBSD_BUNDLE)"

# Native assembly uses only a new unprivileged scratch directory on f0.
# It never installs a package, changes a service, or publishes to the repository.
dtail-freebsd-package:
	@test -f "$(DTAIL_FREEBSD_BUNDLE)/SHA256"
	job=$$($(FREEBSD_SSH) -oBatchMode=yes -oStrictHostKeyChecking=yes $(FREEBSD_HOST) "umask 077; mktemp -d /tmp/dtail-freebsd.XXXXXXXXXX")
	$(FREEBSD_SCP) -oBatchMode=yes -oStrictHostKeyChecking=yes -r "$(DTAIL_FREEBSD_BUNDLE)" "$(FREEBSD_HOST):$$job/bundle"
	$(FREEBSD_SCP) -oBatchMode=yes -oStrictHostKeyChecking=yes $(SCRIPTS)/pkg-dtail-freebsd.sh "$(FREEBSD_HOST):$$job/pkg-dtail-freebsd.sh"
	$(FREEBSD_SSH) -oBatchMode=yes -oStrictHostKeyChecking=yes $(FREEBSD_HOST) "sh '$$job/pkg-dtail-freebsd.sh' assemble '$$job/bundle' '$$job/out'"
	mkdir "$(DTAIL_FREEBSD_BUNDLE)/package"
	$(FREEBSD_SCP) -oBatchMode=yes -oStrictHostKeyChecking=yes "$(FREEBSD_HOST):$$job/out/*.pkg" "$(DTAIL_FREEBSD_BUNDLE)/package/"
	printf '%s\n' "$$job" > "$(DTAIL_FREEBSD_BUNDLE)/native-job"
	artifacts=("$(DTAIL_FREEBSD_BUNDLE)/package/"*.pkg)
	test "$${#artifacts[@]}" -eq 1
	python3 $(SCRIPTS)/verify-dtail-freebsd.py "$(DTAIL_FREEBSD_BUNDLE)" "$${artifacts[0]}" > "$(DTAIL_FREEBSD_BUNDLE)/package/verification.json"
	@echo "Package assembled, retrieved and verified; publication/install have not run."

# Explicit production publication, including a full repository catalog rebuild.
dtail-freebsd-publish:
	artifacts=("$(DTAIL_FREEBSD_BUNDLE)/package/"*.pkg)
	test "$${#artifacts[@]}" -eq 1 && test -f "$${artifacts[0]}"
	python3 $(SCRIPTS)/verify-dtail-freebsd.py "$(DTAIL_FREEBSD_BUNDLE)" "$${artifacts[0]}"
	job=$$($(FREEBSD_SSH) -oBatchMode=yes -oStrictHostKeyChecking=yes $(FREEBSD_HOST) "umask 077; mktemp -d /tmp/dtail-freebsd-publish.XXXXXXXXXX")
	$(FREEBSD_SCP) -oBatchMode=yes -oStrictHostKeyChecking=yes "$${artifacts[0]}" "$(FREEBSD_HOST):$$job/artifact.pkg"
	$(FREEBSD_SCP) -oBatchMode=yes -oStrictHostKeyChecking=yes $(SCRIPTS)/pkg-dtail-freebsd.sh $(SCRIPTS)/freebsd-repo.sh '$(FREEBSD_PUBLIC_KEY)' "$(FREEBSD_HOST):$$job/"
	$(FREEBSD_SIGN) --allow-file "$${artifacts[0]}" -- $(FREEBSD_SSH) -oBatchMode=yes -oStrictHostKeyChecking=yes $(FREEBSD_HOST) "doas sh '$$job/pkg-dtail-freebsd.sh' publish '$$job/artifact.pkg' '$(PV_BASE)/$(FREEBSD_REPO)'"

# Build and assemble for review; publication is always a separate command.
# Recursive calls keep these stages serial even with make -j.
dtail-freebsd:
	@$(SUBMAKE) --no-print-directory dtail-freebsd-build
	@$(SUBMAKE) --no-print-directory dtail-freebsd-package

# Cross-compile dtail for NetBSD/aarch64 (CGO_ENABLED=0, nozstd), package with
# pkg_create on the matching native host, upload the package via f0, then
# regenerate the repository index across every package.
# .zst log files are not supported in this binary; gzip still works.
dtail-netbsd11: dtail-netbsd

dtail-netbsd:
	@test -n "$(DTAIL_NETBSD_VERSION)" || { echo "Error: could not extract DTail version from $(DTAIL_SRC)"; exit 1; }
	@echo "Building DTail $(DTAIL_VERSION) for NetBSD/arm64..."
	@# Remove stale artifacts from previous runs so a failed build can never
	@# silently upload an old package.
	rm -rf /tmp/dtail-netbsd-binaries /tmp/dtail-netbsd-$(DTAIL_NETBSD_VERSION).tgz
	mkdir -p /tmp/dtail-netbsd-binaries
	cd $(DTAIL_SRC) && for bin in $(DTAIL_BINARIES); do \
		echo "  Cross-compiling $$bin for NetBSD..."; \
		CGO_ENABLED=0 GOOS=netbsd GOARCH=arm64 go build -tags nozstd \
			-o /tmp/dtail-netbsd-binaries/$$bin ./cmd/$$bin/main.go || exit 1; \
	done
	cp $(CONF_FRONTENDS)/etc/dserver/dtail-netbsd.json.tpl /tmp/dtail-netbsd-binaries/dtail.json
	cp $(CONF_FRONTENDS)/scripts/dserver-update-key-cache-netbsd.sh.tpl /tmp/dtail-netbsd-binaries/dserver-update-key-cache.sh
	cp $(CONF_FRONTENDS)/etc/rc.d/dserver-netbsd.tpl /tmp/dtail-netbsd-binaries/dserver.rc
	@echo "Packaging dtail $(DTAIL_NETBSD_VERSION) for NetBSD on $(NETBSD_BUILD_HOST)..."
	$(NETBSD_SSH) $(NETBSD_BUILD_HOST) "rm -rf /tmp/dtail-netbsd-binaries /tmp/dtail-netbsd-pkg /tmp/pkg-dtail-netbsd.sh"
	$(NETBSD_SCP) -r /tmp/dtail-netbsd-binaries $(NETBSD_BUILD_HOST):/tmp/dtail-netbsd-binaries
	$(NETBSD_SCP) $(SCRIPTS)/pkg-dtail-netbsd.sh $(NETBSD_BUILD_HOST):/tmp/pkg-dtail-netbsd.sh
	$(NETBSD_SSH) $(NETBSD_BUILD_HOST) "/bin/sh /tmp/pkg-dtail-netbsd.sh '$(DTAIL_NETBSD_VERSION)'"
	@echo "Copying package to PV via f0..."
	@# OS-suffixed staging name: a dash-less version would make the OpenBSD
	@# and NetBSD staging files collide in /tmp (locally and on f0). Only the
	@# final repo copy uses the canonical dtail-<version>.tgz name.
	job=$$(mktemp -d /tmp/pkg-netbsd.XXXXXXXXXX)
	$(NETBSD_SCP) $(NETBSD_BUILD_HOST):/tmp/dtail-netbsd-pkg/out/dtail-$(DTAIL_NETBSD_VERSION).tgz "$$job/"
	built=/tmp/dtail-netbsd-binaries
	$(NETBSD_SIGN) $(foreach bin,$(DTAIL_BINARIES),--expect usr/local/bin/$(bin)=$$built/$(bin)) \
		--expect "usr/local/bin/dserver-update-key-cache.sh=$$built/dserver-update-key-cache.sh" \
		--expect "etc/dserver/dtail.json=$$built/dtail.json" --expect "etc/rc.d/dserver=$$built/dserver.rc" \
		"$$job/dtail-$(DTAIL_NETBSD_VERSION).tgz" /tmp/dtail-netbsd-$(DTAIL_NETBSD_VERSION).tgz
	rm -r "$$job"
	$(FREEBSD_SCP) /tmp/dtail-netbsd-$(DTAIL_NETBSD_VERSION).tgz $(FREEBSD_HOST):/tmp/dtail-netbsd-$(DTAIL_NETBSD_VERSION).tgz
	$(FREEBSD_SSH) $(FREEBSD_HOST) "doas mkdir -p $(PV_BASE)/$(NETBSD_REPO) && doas cp /tmp/dtail-netbsd-$(DTAIL_NETBSD_VERSION).tgz $(PV_BASE)/$(NETBSD_REPO)/dtail-$(DTAIL_NETBSD_VERSION).tgz && rm /tmp/dtail-netbsd-$(DTAIL_NETBSD_VERSION).tgz"
	@# Clean up remote and local temp files
	$(NETBSD_SSH) $(NETBSD_BUILD_HOST) "rm -rf /tmp/dtail-netbsd-pkg /tmp/dtail-netbsd-binaries /tmp/pkg-dtail-netbsd.sh"
	rm -rf /tmp/dtail-netbsd-binaries /tmp/dtail-netbsd-$(DTAIL_NETBSD_VERSION).tgz
	@# -C $(CURDIR): with .ONESHELL the "cd $(DTAIL_SRC)" above still applies
	@# here, and a plain $(SUBMAKE) would look for netbsd-summary in the dtail tree.
	@$(SUBMAKE) -C $(CURDIR) --no-print-directory netbsd-summary
	@echo "NetBSD package dtail-$(DTAIL_NETBSD_VERSION) uploaded to repo"

# Build RPMs for Rocky Linux 9 (x86_64 + aarch64), sign them and the repodata
# on this machine, and upload to the PV. Prepare leaves the signed tree for
# inspection; publish checks it again, uploads it and keeps the previous tree
# as rockylinux/9.previous (it stops if an older one is still there).
dtail-rocky: dtail-rocky-prepare
	@$(SUBMAKE) --no-print-directory dtail-rocky-publish

dtail-rocky-prepare:
	@$(SCRIPTS)/sign-rocky-repo.sh --check '$(ROCKY_PUBLIC_KEY)' '$(ROCKY_FINGERPRINT)' '$(ROCKY_SIGNING_HOME)'
	@echo "Packaging dtail $(DTAIL_VERSION) for Rocky Linux $(ROCKY_VERSION)..."
	rm -rf /tmp/dtail-rocky-repo /tmp/dtail-rocky-upload /tmp/dtail-rocky-aarch64-root
	mkdir -p /tmp/dtail-rocky-repo/x86_64 /tmp/dtail-rocky-repo/aarch64
	$(SCRIPTS)/pkg-dtail-rpm.sh x86_64 '$(DTAIL_VERSION)' '$(DTAIL_SRC)' '$(DTAIL_RPM_FILES)' /tmp/dtail-rocky-repo/x86_64
	mkdir -p /tmp/dtail-rocky-aarch64-root/usr/local/bin /tmp/dtail-rocky-aarch64-root/etc/dserver /tmp/dtail-rocky-aarch64-root/usr/lib/systemd/system /tmp/dtail-rocky-aarch64-root/usr/share/licenses/dtail
	cd $(DTAIL_SRC) && for bin in $(DTAIL_BINARIES); do \
		CGO_ENABLED=0 GOOS=linux GOARCH=arm64 go build -tags nozstd -o /tmp/dtail-rocky-aarch64-root/usr/local/bin/$$bin ./cmd/$$bin/main.go || exit 1; \
	done
	install -m 0644 $(DTAIL_RPM_FILES)/dtail.json /tmp/dtail-rocky-aarch64-root/etc/dserver/dtail.json
	install -m 0755 $(DTAIL_RPM_FILES)/dserver-update-key-cache.sh /tmp/dtail-rocky-aarch64-root/usr/local/bin/dserver-update-key-cache.sh
	install -m 0644 $(DTAIL_RPM_FILES)/dserver.service /tmp/dtail-rocky-aarch64-root/usr/lib/systemd/system/dserver.service
	install -m 0644 $(DTAIL_RPM_FILES)/dserver-update-keycache.service /tmp/dtail-rocky-aarch64-root/usr/lib/systemd/system/dserver-update-keycache.service
	install -m 0644 $(DTAIL_RPM_FILES)/dserver-update-keycache.timer /tmp/dtail-rocky-aarch64-root/usr/lib/systemd/system/dserver-update-keycache.timer
	install -m 0644 $(DTAIL_SRC)/LICENSE /tmp/dtail-rocky-aarch64-root/usr/share/licenses/dtail/LICENSE
	$(ROCKY_ARM_SSH) $(ROCKY_ARM_BUILD_HOST) "rm -rf /tmp/dtail-rocky-aarch64-root /tmp/dtail-rocky-aarch64-out /tmp/pkg-dtail-rpm.sh"
	$(ROCKY_ARM_SCP) -r /tmp/dtail-rocky-aarch64-root $(ROCKY_ARM_BUILD_HOST):/tmp/dtail-rocky-aarch64-root
	$(ROCKY_ARM_SCP) $(SCRIPTS)/pkg-dtail-rpm.sh $(ROCKY_ARM_BUILD_HOST):/tmp/pkg-dtail-rpm.sh
	$(ROCKY_ARM_SSH) $(ROCKY_ARM_BUILD_HOST) "chmod +x /tmp/pkg-dtail-rpm.sh && mkdir -p /tmp/dtail-rocky-aarch64-out && DTAIL_PREBUILT_ROOT=/tmp/dtail-rocky-aarch64-root /tmp/pkg-dtail-rpm.sh aarch64 '$(DTAIL_VERSION)' '$(DTAIL_SRC)' '$(DTAIL_RPM_FILES)' /tmp/dtail-rocky-aarch64-out"
	$(ROCKY_ARM_SCP) $(ROCKY_ARM_BUILD_HOST):/tmp/dtail-rocky-aarch64-out/*.rpm /tmp/dtail-rocky-repo/aarch64/
	$(ROCKY_ARM_SSH) $(ROCKY_ARM_BUILD_HOST) "rm -rf /tmp/dtail-rocky-aarch64-root /tmp/dtail-rocky-aarch64-out /tmp/pkg-dtail-rpm.sh"
	rm -rf /tmp/dtail-rocky-aarch64-root
	$(SCRIPTS)/sign-rocky-repo.sh /tmp/dtail-rocky-repo '$(ROCKY_PUBLIC_KEY)' '$(ROCKY_FINGERPRINT)' '$(ROCKY_SIGNING_HOME)'
	mkdir -p /tmp/dtail-rocky-upload/$(ROCKY_VERSION)
	cp -R /tmp/dtail-rocky-repo/x86_64 /tmp/dtail-rocky-upload/$(ROCKY_VERSION)/
	cp -R /tmp/dtail-rocky-repo/aarch64 /tmp/dtail-rocky-upload/$(ROCKY_VERSION)/
	cp /tmp/dtail-rocky-repo/RPM-GPG-KEY-f3s-rocky /tmp/dtail-rocky-upload/$(ROCKY_VERSION)/
	@echo "Signed tree ready at /tmp/dtail-rocky-upload/$(ROCKY_VERSION); nothing published yet"

dtail-rocky-publish:
	@$(SCRIPTS)/verify-rocky-repo.sh /tmp/dtail-rocky-upload/$(ROCKY_VERSION) '$(ROCKY_PUBLIC_KEY)' '$(ROCKY_FINGERPRINT)'
	stage=$$($(FREEBSD_SSH) $(FREEBSD_HOST) 'mktemp -d /tmp/dtail-rocky-upload.XXXXXXXX')
	[[ "$$stage" =~ ^/tmp/dtail-rocky-upload\.[A-Za-z0-9]+$$ ]]
	$(FREEBSD_SCP) -r /tmp/dtail-rocky-upload/$(ROCKY_VERSION) $(SCRIPTS)/publish-rocky-repo.sh $(FREEBSD_HOST):"$$stage/"
	$(FREEBSD_SSH) $(FREEBSD_HOST) "doas sh $$stage/publish-rocky-repo.sh $$stage/$(ROCKY_VERSION) $(PV_BASE)/$(ROCKY_REPO)"
	$(FREEBSD_SSH) $(FREEBSD_HOST) "rm -rf $$stage"
	rm -rf /tmp/dtail-rocky-repo /tmp/dtail-rocky-upload
	@echo "Rocky Linux repo updated at $(PV_BASE)/$(ROCKY_REPO)"

clean:
	rm -f /tmp/$(NAME)-freebsd /tmp/$(NAME)-openbsd /tmp/$(NAME)-*.tgz
	rm -rf /tmp/dtail-binaries /tmp/dtail-*.tgz
	rm -rf /tmp/dtail-freebsd-binaries
	rm -rf /tmp/dtail-netbsd-binaries
	rm -rf /tmp/dtail-rocky-repo /tmp/dtail-rocky-upload /tmp/dtail-rocky-aarch64-root
