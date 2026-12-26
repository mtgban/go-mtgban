#!/bin/bash
# Sets how a self-hosted runner Droplet restarts and takes its updates, the
# same way on every one of them. Run as root once the runner's service is
# installed (svc.sh install). Safe to run again, a job in progress included:
# it changes settings only and leaves the runner alone.
set -euo pipefail

units=(/etc/systemd/system/actions.runner.*.service)
if [ "${#units[@]}" -ne 1 ] || [ ! -e "${units[0]}" ]; then
    echo "expected one installed runner service, found: ${units[*]}" >&2
    exit 1
fi
UNIT="$(basename "${units[0]}")"

# needrestart restarts services using upgraded libraries as part of the
# daily upgrade, the runner's in the middle of a job included. 'l' only
# lists them. A conf.d file, since the shipped default line varies.
mkdir -p /etc/needrestart/conf.d
cat > /etc/needrestart/conf.d/runner-list-only.conf << 'EOF'
# Installed by go-mtgban's .github/runner/maintenance.sh - see there for why.
$nrconf{restart} = 'l';
EOF
effective=$(perl -e 'our %nrconf; do q(/etc/needrestart/needrestart.conf); print $nrconf{restart} // ""')
if [ "$effective" != "l" ]; then
    echo "needrestart's effective restart mode is '${effective:-<unset>}', not 'l'" >&2
    exit 1
fi

# The runner exits for good on some GitHub server errors, and runsvc.sh
# still exits 0, so Restart=on-failure would not bring it back.
mkdir -p "/etc/systemd/system/${UNIT}.d"
cat > "/etc/systemd/system/${UNIT}.d/restart.conf" << 'EOF'
[Service]
Restart=always
RestartSec=30
EOF

cat > /usr/local/sbin/runner-safe-restart.sh << EOF
#!/bin/bash
# Installed by go-mtgban's .github/runner/maintenance.sh. Reboots when an
# update asks for it, or restarts the runner when it uses upgraded
# libraries, only while no job runs.
set -euo pipefail
UNIT="$UNIT"
EOF
cat >> /usr/local/sbin/runner-safe-restart.sh << 'EOF'

# The runner keeps one Runner.Worker process for the length of each job.
if pgrep -x Runner.Worker > /dev/null; then
    exit 0
fi
for upgrade in apt-daily.service apt-daily-upgrade.service; do
    if [ "$(systemctl show "$upgrade" -p ActiveState --value)" = activating ]; then
        exit 0
    fi
done

if [ -e /run/reboot-required ]; then
    echo "rebooting for: $(sort -u /run/reboot-required.pkgs 2> /dev/null | paste -sd ' ')"
    # Stopped first, so no job is handed to a machine about to go down.
    systemctl stop "$UNIT"
    systemctl reboot || systemctl start "$UNIT"
    exit 0
fi

stale=$(needrestart -b 2> /dev/null || true)
if grep -qF "NEEDRESTART-SVC: ${UNIT%.service}" <<< "$stale"; then
    echo "restarting $UNIT for upgraded libraries"
    systemctl restart "$UNIT"
fi
EOF
chmod +x /usr/local/sbin/runner-safe-restart.sh

cat > /etc/systemd/system/runner-safe-restart.service << 'EOF'
[Unit]
Description=Reboot or restart the GitHub Actions runner for updates, only when idle

[Service]
Type=oneshot
ExecStart=/usr/local/sbin/runner-safe-restart.sh
EOF
cat > /etc/systemd/system/runner-safe-restart.timer << 'EOF'
[Unit]
Description=Hourly check for runner-safe-restart.service

[Timer]
OnCalendar=hourly
Persistent=true

[Install]
WantedBy=timers.target
EOF
systemctl daemon-reload
systemctl enable --now runner-safe-restart.timer
