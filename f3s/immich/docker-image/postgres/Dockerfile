# Upstream Immich extension bundle, unmodified. Since 2026-12-01 it ships
# PostgreSQL 18.7, VectorChord 1.1.1 and pgvector 0.8.7 (upstream fixed the
# pgvector Renovate rule, immich-app/base-images#405), so the PGDG package
# pins this file carried for 18.6 and pgvector 0.8.7 are no longer needed.
#
# Kept as a self-built image in the cluster registry so the tag the Deployment
# uses stays under our control (never overwrite a tag: nodes cache it with
# IfNotPresent) and a future patch can be layered here again.
#
# Stay on PostgreSQL 18: VectorChord publishes no build for 19. Immich v3.4.2
# accepts VectorChord >=0.3 <2, pgvector >=0.5 <1 and PostgreSQL >=14.
# vchord.so is byte-identical to the 18.6 image; the data directory is reused
# as is (same major, same Debian bookworm glibc 2.36, so no collation change).
FROM ghcr.io/immich-app/postgres:18-vectorchord1.1.1-pgvector0.8.7@sha256:4925961ecf803aac98291f48ce127bbfd9710fbaaedf8520be8edbc14cdefc1d
# History: the PG16 database was dumped and restored into 18/f3s on
# 2026-10-17; its original files remain at the PVC root. The pgvector 0.8.7
# image (2026-11-09) raised the SQL extension with ALTER EXTENSION vector
# UPDATE. Never return to a pgvector 0.8.5 image after that: there is no
# downgrade path, so rollback is a restore of a pre-change dump (see
# ../../README.md).
