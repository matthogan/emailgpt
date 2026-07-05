#!/usr/bin/env sh
set -eu

unit_dir="${XDG_CONFIG_HOME:-$HOME/.config}/systemd/user"
mkdir -p "$unit_dir"
cat > "$unit_dir/emailgpt.service" <<'UNIT'
[Unit]
Description=emailgpt local email automation service
After=network-online.target

[Service]
Type=simple
ExecStart=%h/bin/emailgpt run
Restart=on-failure
RestartSec=10
EnvironmentFile=%h/.config/emailgpt/emailgpt.env
Environment=EMAILGPT_CONFIG=%h/.config/emailgpt/config.yaml

[Install]
WantedBy=default.target
UNIT

systemctl --user daemon-reload
echo "Installed $unit_dir/emailgpt.service"
