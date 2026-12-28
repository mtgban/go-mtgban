#!/bin/bash
# cloud-init user-data for a self-hosted runner Droplet, the one RUNNER_LABEL
# names: "cardmarket-market" or "wisdomguild".
# Registers once at boot and installs the runner as a systemd service
# (svc.sh, the runner's own installer) rather than the register-on-every-
# start dance the old App Platform container needed - a Droplet is a
# persistent VM, not a container an unrelated push could silently rebuild
# out from under a multi-hour job, so there is no reason to re-register on
# every start here. The service starts on boot and restarts whenever the
# runner exits (maintenance.sh, run at the end), picking the same
# registration back up from disk.
#
# GH_APP_PRIVATE_KEY_B64 below is a placeholder - DO NOT commit a real key
# here. Fill it in (base64 < private-key.pem | tr -d '\n'), and set
# RUNNER_LABEL, in a local, uncommitted copy of this file before passing it
# as --user-data-file to doctl compute droplet create.
set -euo pipefail

GH_REPO="mtgban/go-mtgban"
RUNNER_LABEL="cardmarket-market"
GH_APP_ID="4953260"
GH_APP_INSTALLATION_ID="161916144"
GH_APP_PRIVATE_KEY_B64="REPLACE_ME"
RUNNER_VERSION="2.337.0"

apt-get update
apt-get install -y --no-install-recommends curl ca-certificates git jq tar openssl needrestart

id -u runner &>/dev/null || useradd -m -s /bin/bash runner

RUNNER_HOME=/home/runner
cd "$RUNNER_HOME"
curl -fsSL -o actions-runner.tar.gz \
    "https://github.com/actions/runner/releases/download/v${RUNNER_VERSION}/actions-runner-linux-x64-${RUNNER_VERSION}.tar.gz"
tar xzf actions-runner.tar.gz
rm actions-runner.tar.gz
./bin/installdependencies.sh
chown -R runner:runner "$RUNNER_HOME"

KEY_PATH="$(mktemp)"
printf '%s' "${GH_APP_PRIVATE_KEY_B64}" | base64 -d > "${KEY_PATH}"
chmod 600 "${KEY_PATH}"

b64url() { openssl base64 -e -A | tr '+/' '-_' | tr -d '='; }

# app_jwt mints a fresh App-level JWT, valid ten minutes - GitHub's own cap.
app_jwt() {
    local now iat exp header payload signing_input
    now=$(date +%s)
    iat=$((now - 60))
    exp=$((now + 600))
    header=$(printf '{"alg":"RS256","typ":"JWT"}' | b64url)
    payload=$(printf '{"iat":%d,"exp":%d,"iss":"%s"}' "${iat}" "${exp}" "${GH_APP_ID}" | b64url)
    signing_input="${header}.${payload}"
    printf '%s.%s' "${signing_input}" \
        "$(printf '%s' "${signing_input}" | openssl dgst -sha256 -sign "${KEY_PATH}" -binary | b64url)"
}

install_token() {
    curl -sf -X POST \
        -H "Authorization: Bearer $(app_jwt)" \
        -H "Accept: application/vnd.github+json" \
        "https://api.github.com/app/installations/${GH_APP_INSTALLATION_ID}/access_tokens" \
        | jq -er .token
}

REG_TOKEN=$(curl -sf -X POST \
    -H "Authorization: Bearer $(install_token)" \
    -H "Accept: application/vnd.github+json" \
    "https://api.github.com/repos/${GH_REPO}/actions/runners/registration-token" \
    | jq -er .token)
rm -f "${KEY_PATH}"

export GH_REPO RUNNER_LABEL REG_TOKEN
sudo -u runner --preserve-env=GH_REPO,RUNNER_LABEL,REG_TOKEN -H bash -c '
cd "$HOME" && ./config.sh \
    --url "https://github.com/$GH_REPO" \
    --token "$REG_TOKEN" \
    --name "$RUNNER_LABEL-droplet" \
    --labels "$RUNNER_LABEL" \
    --unattended \
    --replace'

cd "$RUNNER_HOME"

./svc.sh install runner

# Restarts and updates are set by one script on every runner Droplet.
curl -fsSL -o /tmp/runner-maintenance.sh \
    "https://raw.githubusercontent.com/${GH_REPO}/master/.github/runner/maintenance.sh"
bash /tmp/runner-maintenance.sh
rm /tmp/runner-maintenance.sh

./svc.sh start
