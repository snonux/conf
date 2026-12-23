#!/bin/sh
# dracut pre-mount hook (SOURCED by dracut init — must not call exit/return at
# top level in a way that aborts init; we keep all action inside an `if`).
#
# Trigger: a file `netbsd-flash-mode` (contents "dryrun" or "real") on the FAT
# /boot partition. If absent, this hook does nothing and normal boot continues.
#
# SAFETY: the very first thing we do once triggered is DISARM — delete
# config.txt and the trigger from the FAT partition — so that if anything later
# fails, a power-cycle boots normally back into Rocky (config.txt gone => the Pi
# firmware loads no initramfs).

FATDEV=/dev/mmcblk0p1
ROOTDEV=/dev/mmcblk0p3
DISK=/dev/mmcblk0

nf_log() { echo "netbsdflash: $*"; echo "netbsdflash: $*" > /dev/kmsg 2>/dev/null; }
nf_reboot() { sync; sleep 2; reboot -f 2>/dev/null; sleep 2; echo b > /proc/sysrq-trigger 2>/dev/null; sleep 15; }

mkdir -p /nf_fat /nf_root /nf_ram 2>/dev/null
NF_MODE=""
if mount -t vfat "$FATDEV" /nf_fat 2>/dev/null; then
    [ -f /nf_fat/netbsd-flash-mode ] && NF_MODE=$(tr -d ' \r\n' < /nf_fat/netbsd-flash-mode 2>/dev/null)
fi

if [ -n "$NF_MODE" ]; then
    nf_log "TRIGGERED mode=$NF_MODE"
    # --- DISARM FIRST (self-heal on any later failure) ---
    rm -f /nf_fat/config.txt /nf_fat/netbsd-flash-mode 2>/dev/null
    sync
    echo "FLASHER-RAN mode=$NF_MODE up=$(cat /proc/uptime 2>/dev/null)" > /nf_fat/flash-evidence.txt 2>/dev/null
    sync
    nf_log "disarmed; evidence written"

    # --- stage golden image from ext4 root into RAM ---
    NF_OK=1
    if ! mount -t ext4 -o ro "$ROOTDEV" /nf_root 2>/dev/null; then
        nf_log "FATAL mount root"; echo "FATAL mount-root" >> /nf_fat/flash-evidence.txt; NF_OK=0
    fi
    # Exactly one image: with several, the first by name could be an old one.
    GZ=""; NF_COUNT=0
    for cand in /nf_root/home/paul/netbsd-*-golden.img.gz /nf_root/root/netbsd-*-golden.img.gz; do
        [ -f "$cand" ] && { GZ="$cand"; NF_COUNT=$((NF_COUNT + 1)); }
    done
    if [ "$NF_OK" = 1 ] && [ "$NF_COUNT" != 1 ]; then
        nf_log "FATAL $NF_COUNT images, need exactly one"; echo "FATAL image-count=$NF_COUNT" >> /nf_fat/flash-evidence.txt; NF_OK=0
    fi
    if [ "$NF_OK" = 1 ]; then
        mount -t tmpfs -o size=550m tmpfs /nf_ram 2>/dev/null
        if cp "$GZ" /nf_ram/g.gz 2>/dev/null; then
            nf_log "staged $(wc -c < /nf_ram/g.gz 2>/dev/null) bytes in RAM"
        else
            nf_log "FATAL copy-to-RAM"; echo "FATAL copy-RAM" >> /nf_fat/flash-evidence.txt; NF_OK=0
        fi
        # Check the copy that gets written, before the first byte goes to DISK.
        # A pipe reports only its last command, so a corrupt image used to be
        # written as far as it went and logged as complete (task pf5).
        if [ "$NF_OK" = 1 ] && ! gzip -t /nf_ram/g.gz 2>/dev/null; then
            nf_log "FATAL image-corrupt"; echo "FATAL image-corrupt" >> /nf_fat/flash-evidence.txt; NF_OK=0
        fi
    fi
    umount /nf_root 2>/dev/null
    sync

    if [ "$NF_OK" = 1 ] && [ "$NF_MODE" = dryrun ]; then
        bytes=$(gzip -dc /nf_ram/g.gz 2>/dev/null | wc -c)
        nf_log "DRYRUN bytes=$bytes gzip=ok"
        echo "DRYRUN-RESULT bytes=$bytes gzip=ok" >> /nf_fat/flash-evidence.txt
        sync; umount /nf_fat 2>/dev/null
        nf_log "DRYRUN done; rebooting to Rocky"
        nf_reboot
    elif [ "$NF_OK" = 1 ]; then
        echo "REAL-START up=$(cat /proc/uptime 2>/dev/null)" >> /nf_fat/flash-evidence.txt
        sync; umount /nf_fat 2>/dev/null
        nf_log "REAL: writing image onto $DISK"
        # dd's status goes through a file, as the pipe hides it.
        { gzip -dc /nf_ram/g.gz | dd of="$DISK" bs=4M conv=fsync; echo $? > /nf_ram/dd.rc; } 2>&1 | tail -2 | while read -r l; do nf_log "dd: $l"; done
        sync
        if [ "$(cat /nf_ram/dd.rc 2>/dev/null)" = 0 ]; then
            nf_log "REAL flash complete; rebooting into NetBSD"
        else
            nf_log "REAL flash FAILED while writing $DISK; the card needs reflashing"
        fi
        nf_reboot
    else
        # a FATAL occurred; config.txt already removed, so reboot -> Rocky
        sync; umount /nf_fat 2>/dev/null
        nf_log "aborted; rebooting to Rocky"
        nf_reboot
    fi
else
    # not triggered: clean up and let the normal boot proceed
    umount /nf_fat 2>/dev/null
fi
