# 9front (Plan 9) virtual machine — QEMU on Arch
#
# Everything lives under this directory: iso/ holds the install media,
# vm/ holds the virtual disk. Nothing outside is touched.

ROOT     := $(CURDIR)
ISO_DIR  := $(ROOT)/iso
VM_DIR   := $(ROOT)/vm

# amd64 9front release (bump the version here to move up a release)
VERSION  := 11952
ISO_GZ   := $(ISO_DIR)/9front-$(VERSION).amd64.iso.gz
ISO      := $(ISO_DIR)/9front-$(VERSION).amd64.iso
ISO_URL  := https://9front.org/iso/9front-$(VERSION).amd64.iso.gz

# Serial-console variant of the installer ISO: same media with
# console=0 in /cfg/plan9.ini, so the installer talks over the
# QEMU serial port instead of the framebuffer (scriptable).
SERIAL_ISO := $(ISO_DIR)/9front-serial.iso

# Virtual disk the install lands on.
DISK     := $(VM_DIR)/9front.qcow2
DISK_SZ  := 20G

# QEMU knobs
QEMU     := qemu-system-x86_64
MEM      := 4G
SMP      := 4
QEMU_DISPLAY ?= gtk,gl=off

# Shared QEMU options (KVM, virtio disk/net, USB tablet for mouse).
QEMU_COMMON := -machine q35,accel=kvm -cpu host -smp $(SMP) -m $(MEM) \
               -drive file=$(DISK),if=virtio,format=qcow2,cache=writeback \
               -netdev user,id=net0 -device virtio-net-pci,netdev=net0 \
               -device virtio-vga -usb -device usb-tablet -rtc base=utc

.DEFAULT_GOAL := help

.PHONY: help download decompress iso serial-iso install run run-serial disk clean clean-all

## help: show this list of targets (default)
help:
	@echo "9front VM — make targets:"
	@echo
	@grep -E '^## ' $(MAKEFILE_LIST) | sed -e 's/^## /  /' -e 's/: /\t/'
	@echo

## download: fetch the 9front install ISO (gzip) into iso/
download: $(ISO_GZ)

$(ISO_GZ):
	@mkdir -p $(ISO_DIR)
	curl -fL --retry 3 -o $@.part $(ISO_URL)
	mv $@.part $@

## decompress: gunzip the downloaded ISO and print its sha256
decompress: $(ISO)

$(ISO): $(ISO_GZ)
	gunzip -k $<
	sha256sum $@ | tee $@.sha256

## iso: ensure the plain install ISO exists
iso: $(ISO)

## serial-iso: build a serial-console variant of the install ISO
serial-iso: $(SERIAL_ISO)

$(SERIAL_ISO): $(ISO)
	xorriso -indev $(ISO) -outdev $@ \
	  -map $(ROOT)/scripts/plan9.ini.serial /cfg/plan9.ini \
	  -boot_image any replay

## disk: create the virtual disk if missing
disk: $(DISK)

$(DISK):
	@mkdir -p $(VM_DIR)
	qemu-img create -f qcow2 $@ $(DISK_SZ)

## install: boot the installer ISO (graphical) with the virtual disk attached
install: $(ISO) $(DISK)
	$(QEMU) -name 9front-install $(QEMU_COMMON) \
	  -cdrom $(ISO) -boot order=d,menu=on -display $(QEMU_DISPLAY)

## run: boot the installed 9front system (disk only)
run: $(DISK)
	$(QEMU) -name 9front $(QEMU_COMMON) \
	  -boot order=c,menu=on -display $(QEMU_DISPLAY)

## run-serial: boot the installed system with the console on stdio
run-serial: $(DISK)
	$(QEMU) -name 9front $(QEMU_COMMON) \
	  -boot order=c,menu=on -display none -serial stdio -monitor none

## clean: remove derived media (keeps the downloaded ISO)
clean:
	rm -f $(SERIAL_ISO)

## clean-all: remove everything generated, including the ISO and disk
clean-all:
	rm -f $(ISO) $(ISO_GZ) $(ISO_GZ).part $(ISO).sha256 $(SERIAL_ISO) $(DISK)
