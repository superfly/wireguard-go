#!/bin/bash
# deployctl runs this from the release it has just made current.
#
# The first install starts wg1-go.service, which replaces the kernel's wg1 with
# wireguard-go. After that a deploy only puts the new binary in place: a
# running wg1 is left alone, because restarting it drops every session on it
# (clients come back on their next handshake). The new binary takes over on
# `systemctl restart wg1-go` or a reboot.
set -euo pipefail

install -m 0755 wg1-go /usr/local/bin/wg1-go
install -m 0755 wg1-setup /usr/local/bin/wg1-setup
install -m 0644 wg1-go.service /etc/systemd/system/wg1-go.service

systemctl daemon-reload
systemctl enable wg1-go
systemctl start wg1-go
