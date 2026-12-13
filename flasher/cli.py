"""Interactive terminal installer. Never accept passwords on the command line."""
import argparse
import getpass
import os
from pathlib import Path
import sys
import time
import warnings

from . import __version__
from .device import Device
from .messages import error_message


def arguments(argv):
    parser = argparse.ArgumentParser(prog="paperclip-flasher",
                                     description="Paperclip installer for the original Goldshell KD Box")
    parser.add_argument("--version", action="version", version=f"%(prog)s {__version__}")
    commands = parser.add_subparsers(dest="command", required=True)
    for command, help_text in (
        ("inspect", "Check compatibility and safety stop status without making changes"),
        ("backup", "Save a verified recovery backup without changing the miner"),
        ("install", "Back up the miner and install Paperclip"),
        ("restore", "Restore a matching backup and restart the miner"),
    ):
        sub = commands.add_parser(command, help=help_text)
        sub.add_argument("host", help="Miner LAN IPv4 address")
        if command in ("backup", "install"):
            sub.add_argument("--backup-dir", type=Path, help="New directory for this backup")
        if command == "restore":
            sub.add_argument("directory", type=Path, help="Existing recovery backup")
    return parser.parse_args(argv)


def confirm_host(host, fingerprint):
    print(f"SSH host {host}  {fingerprint}")
    return input("Does this fingerprint match your miner? [y/N] ").strip().lower() in ("y", "yes")


def run(args, device, dashboard):
    info = device.inspect()
    print(f"{info['model']}  {info['mcbversion']}  firmware {info['firmware']}")
    if args.command == "inspect":
        stopped = device.command("if test -f /usr/config/paperclip/halted.json; then echo yes; else echo no; fi")
        print("Saved Paperclip safety stop:", stopped.strip())
        return 0

    if args.command in ("install", "backup"):
        folder = args.backup_dir or (Path.home() / "PaperclipFlasher" / "backups" /
                                     time.strftime(f"{args.host}-%Y%m%d-%H%M%S"))
        folder = folder.expanduser().absolute()
        print("Backup directory:", folder)
        if args.command == "backup":
            device.backup(folder)
            print("Backup verified.")
            return 0
    else:
        folder = args.directory.expanduser().absolute()
        print("Restore configuration from", folder, "and restart this miner.")

    if input(f"Type {args.command} to continue on {args.host}: ").strip() != args.command:
        print("Cancelled before applying changes.")
        return 1
    if args.command == "install":
        device.install(Path(__file__).resolve().parents[1], dashboard, folder, print)
    else:
        device.restore(folder)
        print("Backup restored. Miner is restarting.")
    return 0


def main(argv=None):
    args = arguments(argv)
    if not sys.stdin.isatty():
        print("Use an interactive terminal for password and identity prompts.", file=sys.stderr)
        return 2
    previous = os.umask(0o077)
    device = None
    ssh = dashboard = None
    try:
        with warnings.catch_warnings():
            warnings.simplefilter("error", getpass.GetPassWarning)
            ssh = getpass.getpass("SSH root password: ")
            if args.command == "install":
                print("Installation can interrupt mining or damage the device. "
                      "If SSH is disabled, setup will try to enable it using the dashboard.")
                dashboard = getpass.getpass("Dashboard password (blank to cancel): ")
                if not dashboard:
                    return 1
        device = Device(args.host, ssh, confirm_host, web_password=dashboard, progress=print)
        return run(args, device, dashboard)
    except (KeyboardInterrupt, EOFError):
        print("Interrupted. Check the miner before retrying any changes.", file=sys.stderr)
        return 130
    except Exception as exc:
        print("Stopped:", error_message(exc, ssh, dashboard), file=sys.stderr)
        if args.command == "restore":
            print("Check recovery status before rebooting.", file=sys.stderr)
        return 1
    finally:
        os.umask(previous)
        if device is not None:
            device.close()


if __name__ == "__main__":
    raise SystemExit(main())
