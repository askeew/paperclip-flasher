import contextlib
import io
from pathlib import Path
import unittest
from unittest.mock import patch

from flasher.cli import main


class CliTests(unittest.TestCase):
    def setUp(self):
        self.output = io.StringIO()
        self.enterContext(contextlib.redirect_stdout(self.output))
        self.enterContext(contextlib.redirect_stderr(self.output))
        self.tty = self.enterContext(patch("sys.stdin.isatty", return_value=True))
        self.password = self.enterContext(patch("flasher.cli.getpass.getpass", side_effect=["ssh-secret", "web-secret"]))
        self.factory = self.enterContext(patch("flasher.cli.Device"))
        self.device = self.factory.return_value
        self.device.inspect.return_value = dict(model="Goldshell-KDBox", mcbversion="MCB_V5_4", firmware="2.2.3")
        self.host = "192.168.1.50"

    def test_no_piped_passwords(self):
        self.tty.return_value = False
        self.assertEqual(main(["install", self.host]), 2)
        self.password.assert_not_called()
        self.factory.assert_not_called()

    def test_inspect_never_enables_ssh(self):
        self.device.command.return_value = "yes\n"
        self.assertEqual(main(["inspect", self.host]), 0)
        self.assertIsNone(self.factory.call_args.kwargs["web_password"])
        self.assertIn("safety stop: yes", self.output.getvalue())
        self.device.install.assert_not_called()
        self.device.close.assert_called_once()

    def test_backup_only(self):
        self.assertEqual(main(["backup", self.host, "--backup-dir", "private"]), 0)
        self.device.backup.assert_called_once_with(Path("private").absolute())
        self.device.install.assert_not_called()

    def test_cancel_install(self):
        with patch("builtins.input", return_value="yes"):
            self.assertEqual(main(["install", self.host]), 1)
        self.device.install.assert_not_called()
        self.device.close.assert_called_once()

    def test_install_redacts_both_passwords(self):
        self.device.install.side_effect = RuntimeError("ssh-secret web-secret")
        with patch("builtins.input", return_value="install"):
            self.assertEqual(main(["install", self.host]), 1)
        self.assertNotIn("secret", self.output.getvalue())
        self.device.install.assert_called_once()
        self.device.close.assert_called_once()

    def test_restore_requires_its_own_confirmation(self):
        with patch("builtins.input", side_effect=["install", "restore"]):
            self.assertEqual(main(["restore", self.host, "saved"]), 1)
            self.device.restore.assert_not_called()
            self.assertEqual(main(["restore", self.host, "saved"]), 0)
        self.device.restore.assert_called_once_with(Path("saved").absolute())
