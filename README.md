# Paperclip Flasher

A local installer and replacement dashboard for the original Goldshell KDBox,
with BLAKE2b mining, cooling controls, and recoverable tuning trials.

**Experimental preview.** The adapter supports the original KDBox, board
**MCB_V5_4**, ARMv7. The **0.1.3 prerelease supports 11 tested firmware versions**; see the
[firmware compatibility table](docs/firmware-compatibility.md) for additional
supported versions and test results. Firmware 2.2.4 and unsupported hardware are rejected.
This installs reversible files over SSH; it does not flash a complete firmware
image, downgrade a device, or modify its bootloader. The project contains no
vendor firmware or vendor signing keys. Your SSH and dashboard passwords are entered locally.

## Risk and responsibility

**Use this software at your own risk.** Firmware-related changes can brick a
device, including changes to startup files and mining software that do not flash
a full firmware image. Installation, interrupted updates, incompatible settings,
and tuning can cause loss of access, lost mining income, or permanent hardware
damage. Recovery may require specialist tools or may not be possible.

Back up your miner before making changes. Automatic rollback and thermal checks
reduce risk but cannot guarantee recovery or prevent every failure. This software
is provided without warranty; see [LICENSE](LICENSE).

## Linux terminal installer

Download the **Linux CLI x64** archive from the [0.1.3 preview](https://github.com/connorslab/paperclip-flasher/releases/tag/v0.1.3).
Run the executable as your normal user from an interactive terminal. The binary
includes Python, the ARM controller and the dashboard. No desktop is required.

```sh
tar -xzf PaperclipFlasher-0.1.3-Linux-CLI-x64.tar.gz
./paperclip-flasher --version
./paperclip-flasher inspect 192.168.1.50
./paperclip-flasher install 192.168.1.50
```

Replace the example IP with your miner's address. Compare the displayed SSH
fingerprint with your device before accepting. Only install can enable SSH
if the stock service is disabled. After the compatibility check, type
`install` to back up the device and apply changes. Keep the backup private.
The normal installer refuses to overwrite a miner with an active safety stop.

For a separate backup, use `./paperclip-flasher backup 192.168.1.50 --backup-dir ~/kd-backup`
with a new directory. To restore the saved configuration on that same miner
and firmware, use `./paperclip-flasher restore 192.168.1.50 ~/kd-backup`.
Confirming restore restarts the miner. This is a configuration backup, not a
firmware image. For source use, replace `./paperclip-flasher` with
`python -m flasher.cli` after building the controller.

## What's new in 0.1.3

The dashboard shows trial progress, the reason confirmation is unavailable,
and a retained safety stop even when stock services cannot start. Curve mode
can now use a 40% minimum and responds to the hotter sensor. Confirmation
requires stable mining and verifies the saved power plan.

After inspecting a safety stop, choose **Restart miner** on the dashboard.
Enter the dashboard password saved by Paperclip and type `RESTART`. This
reboots the unit, checks both fans, archives the fault and saves 500 MHz
with full fans at the existing voltage. The controller refuses recovery
when the fault changes, the plan cannot be written, or cooling fails its
startup check. A later stop needs separate confirmation.

## Connection and backup safeguards

This version adds bounded retries for SSH greetings and read-only device
checks, explicit connection progress, verified backup/file transfers, and a
startup check before reporting installation success. The controller retries temporary
read failures once and preserves the original safety-stop details across restarts.
Resuming a stopped miner also restores its existing algorithm configuration.
Wrong passwords and changed
SSH identities stop immediately. Installation writes, login requests and reboot
commands are never automatically replayed after a lost connection.

## Use it

1. Put your computer and miner on the same trusted LAN.
2. Download the Windows or Linux build from the [0.1.3 prerelease](https://github.com/connorslab/paperclip-flasher/releases/tag/v0.1.3),
   extract the archive, and open `PaperclipFlasher`. Archive checksums are included
   in `SHA256SUMS.txt`. Linux may require marking the file executable.
3. Enter the miner's IP, SSH password, and dashboard password.
4. Confirm the device's SSH fingerprint. Choose **Back up & install Paperclip**.
5. Open the miner's normal address, `http://MINER-IP/`.
6. Unlock **Mining**, add your pool URL and payout address/worker, then select
   the matching algorithm. For XBT mining, select **blake2b(XBT)**.

Installation preserves existing pools and the selected algorithm. Pool details
are configured in the dashboard, not in the installer.

### Stock SSH credentials

Use username **`root`** and the password for your installed stock firmware:

| Firmware | SSH password |
| --- | --- |
| 2.0.5–2.0.8 | `19283746` |
| 2.0.9–2.2.1 | `!@#$%123` |
| 2.2.3–2.2.4 | `yuiop^&*` |

These passwords match the available official firmware images. See the
[compatibility table](docs/firmware-compatibility.md) for versions that have also
passed installation and mining tests. A known password alone does not mean the
installer supports that firmware.

Enter it in **SSH root password**. The dashboard password is separate. If the
SSH password has been changed, use the current one.

The installer makes a private recovery backup under `~/PaperclipFlasher/backups` before changing anything. It does
not try to upgrade unsupported firmware or recover unknown passwords. If SSH is
off, the installer verifies the supported model and enables the existing SSH
server using the dashboard password. This stock API uses unencrypted HTTP; run
the installer only on a trusted LAN. Installation file transfers use SSH.

## Dashboard

- **Overview:** live and average hashrate, history, pool shares, temperatures,
  and hardware-error percentage with the actual nonce denominator.
- **Mining:** saved pools and active status remain visible while locked; unlock to edit pools and priority, `blake2b(XBT)` / `blake2s(KDA)`,
  fixed or temperature-based fan control, clock and voltage trials.
- **Network:** DHCP or static IPv4, gateway, automatic or manual DNS, and Wi-Fi
  controls when an adapter is present. Unconfirmed network changes roll back.
- **System:** device details, identification LED, dashboard password, restart,
  and optional native cloud/lighting controls when supported.
- **Diagnostics:** per-chip temperatures and errors, mining/kernel/system logs,
  process and memory information, with downloads.

The original page remains available as `legacy.html` for advanced maintenance.
Unverified stock firmware uploads are deliberately excluded from the new UI:
some versions remove SSH access. Factory reset/legacy maintenance bypasses the
Paperclip control flow and can remove settings; use the recovery guide first.

## Tuning safeguards

| Setting | Initial supported limits |
| --- | --- |
| Clock | 500–800 MHz; 5 MHz steps; increases limited to 25 MHz per trial |
| Core voltage | 400–430 mV; 5 mV changes per trial; no above-stock voltage |
| Fan output | 80–100% fixed or 40–100% curve minimum, full speed at 80°C using the hotter sensor |
| Trial | 10 minutes including warmup. Confirm after five minutes of stable work with a new accepted share and no new hardware errors. |

The controller records the previous settings before applying a trial, reloads
the mining engine, and checks its **live** clock and voltage. Expiry, unstable
trial telemetry, or a controller restart restores the previous settings. Startup
restores the hardware parameters on disk before launching the mining supervisor,
then completes recovery through the native API. A separate process
watchdog covers a stuck controller. A whole-system freeze may still require a
power cycle; the pending trial is recovered at the next boot.

Thermal shutdown remains enabled. Missing temperatures, low fan RPM, average
temperature at 84°C, or a reported chip temperature at 90°C stops mining and
retains management access. Trials also roll back at lower temperature limits or
a new invalid nonce after warmup. Confirmation verifies the saved stock power plan. If a retained safety stop prevents stock startup, the dashboard shows the original fault in read-only mode. These are conservative software limits, not a
guarantee against hardware failure. Firmware 2.0.6 uses tighter shutdown limits
(80°C average / 85°C chip). Device-specific cooling still matters.

## Build from source

Install Python 3.12+ and Go 1.27.3. Only the desktop installer requires Tk. On Linux, Tk may be supplied by
your distribution's `python3-tk` package.

```text
python -m pip install -r requirements.txt
go test ./...
go vet ./...
python -m unittest discover -s tests -v
```

Build the on-device controller with `GOOS=linux`, `GOARCH=arm`, `GOARM=7`,
`CGO_ENABLED=0`, then:

```text
go build -trimpath -ldflags="-s -w" -o build/paperclip-controller ./controller
python -m flasher
```

On PowerShell set those variables with `$env:GOOS='linux'` (and likewise for the
other variables). On Linux prefix the build command with the four assignments.
The workflow builds Windows and Linux installer previews without publishing a
release. See [architecture and recovery](docs/architecture.md).

## Connection troubleshooting

- **SSH greeting timed out:** verify the IP opens the miner dashboard and let it
  finish booting. The installer makes up to four connection attempts with a
  30-second greeting timeout. If those fail, power-cycle the miner once and retry.
- **Password rejected:** enter the SSH root password for the installed firmware,
  not the dashboard password. Authentication failures are not retried.
- **SSH unavailable:** provide the dashboard password to enable SSH on a supported
  model. A slow greeting alone does not trigger changes to SSH settings.
- **Installation interrupted:** keep the miner powered on. The installer shows
  the recovery backup location; inspect the dashboard before choosing recovery.
  An interrupted operation may have applied some changes even if no reply arrived.

Do not upgrade stock firmware to solve a connection error. Never send passwords,
backup archives, or private pool credentials with a support request.
