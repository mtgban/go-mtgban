# Self-hosted runners

Two Droplets, each a GitHub Actions runner with a label of its own.
`provision.sh` sets up either one:

| Label | Registered as | Size, region | Runs |
|---|---|---|---|
| `cardmarket-market` | `cardmarket-market-droplet` | `s5-2vcpu-4gb-30gb`, `atl1` | Magic, Pokemon, and YuGiOh's `cardmarket_market` |
| `wisdomguild` | `wisdomguild-githubaction-droplet` | `s-1vcpu-2gb`, `nyc3` | Magic's `wisdomguild` |

`wisdomguild` reads its store one page at a time, 5s apart, for most of a
day, past what a hosted job is allowed. The rest of this page was written for
`cardmarket-market`; the GitHub App, the setup steps, and "Restarts and
updates" serve both.

## The cardmarket-market runner

A GitHub Actions self-hosted runner, labeled `cardmarket-market`, for the
`cardmarket_market` workflows too large for `ubuntu-latest`'s ~5-6h
practical job ceiling even filtered: Magic, Pokemon and YuGiOh (see each
workflow's own comment). Deployed as a DigitalOcean Droplet
(`s5-2vcpu-4gb-30gb`, 2 vCPU, 4GB RAM, 30GB disk, $38.63/mo), provisioned
once from `provision.sh` as cloud-init user-data - no Dockerfile, no
managed platform, a plain persistent VM running the runner as a systemd
service. Started at 6GB, downsized once Magic's first full run (the
largest of its games) measured a peak of 2.9GB across its entire
~11h runtime, essentially flat the whole way and never touching swap -
see "Sizing", below.

## Why a Droplet, not App Platform

Started on App Platform (`.github/runner`'s earlier history), sized
`basic-xs` then `basic-s` - both measured wrong. Magic's first real run
OOM'd during `go install` alone on `basic-xs` (1GB); doubling to `basic-s`
(2GB) got past the build but died mid-catalog-load instead, still
climbing when it did (sampled `/v2/monitoring/metrics/apps/memory_percentage`
through both crashes - see the PRs that made each change for the full
numbers). Moved to a Droplet for two reasons neither App Platform tier
fixed:

- **`deploy_on_push` killed two real runs outright.** App Platform
  redeploys on every push to `master`, anywhere in the monorepo,
  regardless of `source_dir` - a known, still-open DO limitation, not
  something the app spec could work around short of disabling it
  entirely. A Droplet has no equivalent mechanism at all: it only
  changes when something explicitly touches it. Not a workaround - the
  whole failure class doesn't exist here.
- **Debugging the OOMs meant reflecting into DO's Monitoring API** with
  ~2-minute sampling and a real blind spot right around each crash. On a
  Droplet, `ssh` and `free -m`/`htop` watch it live, and
  `doctl compute droplet-action resize` grows or shrinks it in place as
  real usage data warrants - no app-spec redeploy cycle needed to find
  out either way.

The registration model is simpler here too: App Platform's containers
are stateless and get rebuilt on every deploy, so the old `entrypoint.sh`
re-registered fresh on every start and deregistered on every stop. A
Droplet is a persistent VM - `provision.sh` registers once at boot and
installs the runner as a systemd service (`svc.sh`, the runner's own
installer), which starts on boot, restarts whenever the runner exits (see
"Restarts and updates", below), and keeps using the same on-disk
registration rather than needing a fresh one each time.

## Why a GitHub App instead of a PAT

Authenticates as a GitHub App (`mtgban-cardmarket-runner`, App id
`4953260`, installed on `mtgban/go-mtgban` alone with
`Administration: Read and write` and nothing else) rather than a
personal access token. `mtgban` enforces a maximum PAT lifetime
org-wide, so a PAT here would need a standing reminder to rotate before
it silently expired - not on the next restart necessarily (the running
service never re-touches its credential once registered), but on some
later one, possibly during a schedule nobody's watching closely. A
GitHub App's private key carries no forced expiration; it's revoked or
rotated only when someone actually means to. The key itself never calls
the GitHub API directly - `provision.sh` signs a ten-minute JWT with it
once, trades that for an hour-long installation token, and uses that to
fetch a registration token for `config.sh` - the whole dance happens
once at boot, not on every job.

## One-time setup

Already done for `mtgban-cardmarket-runner` (App id `4953260`,
installation id `161916144`, both already in `provision.sh` - ids alone
grant nothing without the private key, safe to commit). What's left:

1. **Create the Droplet**: from a local, uncommitted copy of
   `provision.sh` with `RUNNER_LABEL` set to the runner's label and
   `GH_APP_PRIVATE_KEY_B64`'s placeholder replaced by
   the same base64'd private key the App Platform deploy used
   (`base64 < private-key.pem | tr -d '\n'` of the App's downloaded
   `.pem` - the same App, so the same key works; no need to generate a
   new one) -

   ```
   doctl compute droplet create cardmarket-market \
     --region atl1 \
     --size s5-2vcpu-4gb-30gb \
     --image ubuntu-24-04-x64 \
     --ssh-keys <your SSH key fingerprint(s), comma-separated> \
     --user-data-file <path to your local, filled-in copy of provision.sh>
   ```

   Never commit that local copy. For `wisdomguild`, change the name, region,
   and size to the table's.
2. Confirm the runner shows up at
   <https://github.com/mtgban/go-mtgban/settings/actions/runners> - idle,
   under its label. Cloud-init takes a minute or two to run before it
   appears. `provision.sh` registers it as `<label>-droplet`, replacing a
   runner of that name; one registered under another name, as `wisdomguild`
   is today, has to be removed there by hand.

To rotate the private key later (only ever a deliberate choice, nothing
forces it): generate a new one from the App's settings page, `ssh` in,
stop the service (`sudo ./svc.sh stop` in `/home/runner`), re-run the
registration portion of `provision.sh` by hand with the new key, then
`sudo ./svc.sh start` again.

## Sizing

Started at `s5-2vcpu-6gb-30gb`, sized from the App Platform OOMs above
with no better data available yet. Downsized to `s5-2vcpu-4gb-30gb`
(2026-09-17) once Magic's first full `cardmarket_market` run - the
largest of the games this runner carries, both in catalog size and
in how much of it survives the offline pre-filter - gave a real number
to size against instead: peak 2.9GB of 6GB (49%), essentially flat
across the entire ~11h run, swap never touched. Pokemon and YuGiOh are
both smaller than Magic's own filtered candidate set, so they are
expected to peak lower still - watch their first live runs to confirm
rather than assuming.

To resize again as real usage data changes: `doctl compute
droplet-action resize <droplet-id> --size <new-size> --resize-disk` (add
`--resize-disk` only if the new size's disk is also larger; the runner's
own registration survives a resize untouched, it's the same disk). The
droplet must be powered off first (`doctl compute droplet-action
power-off <droplet-id> --wait`, then `power-on` after) - the runner
service picks back up on its own, no re-registration needed.

## Restarts and updates

`maintenance.sh` sets these up, the same on this Droplet and on the one
behind the `wisdomguild` runner. `provision.sh` runs it from `master` at the
end. After changing it, copy it to each existing Droplet and run it there as
root; that is safe while a job runs.

- **The runner restarts whenever it exits.** It gives up for good on some
  GitHub server errors ("Get next message failed with non-retryable
  error"), and its `runsvc.sh` wrapper exits 0 all the same, so the
  `restart.conf` drop-in sets `Restart=always`, not `on-failure`, with
  `RestartSec=30`. A runner that stays down blocks every workflow in its
  concurrency group. `systemctl stop` still keeps it stopped.
- **Package updates never restart it.** Ubuntu's daily
  `unattended-upgrades` ends in `needrestart`, which by default restarts
  the services using upgraded libraries, killing the job in progress with
  `The runner has received a shutdown signal`. It is set to list them only
  (`$nrconf{restart} = 'l'`).
- **An hourly check applies the updates while no job runs.**
  `runner-safe-restart.timer` reboots the Droplet when an update asks for it
  (`/run/reboot-required`), and otherwise restarts the runner when
  `needrestart -b` lists it. It does nothing while a job runs, which it
  tells by the runner's `Runner.Worker` process, or while an upgrade is
  still installing.

`journalctl -u runner-safe-restart.service` on a Droplet says what the check
did and for which packages.

## Which workflows run here

Magic, Pokemon and YuGiOh's `cardmarket_market` workflows are routed to
this runner (`runs-on: '["self-hosted", "cardmarket-market"]'`) and run
daily. Each workflow's own comment gives its measured run time and why its
slot was picked, and the `bantool-cardmarket` concurrency group they share
with the other Cardmarket runs keeps them from overlapping.

Magic's `wisdomguild` is routed to the `wisdomguild` runner
(`runs-on: '["self-hosted", "wisdomguild"]'`), in a concurrency group of its
own.
