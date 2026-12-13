import tempfile
import unittest
from pathlib import Path
from unittest.mock import Mock, patch

from flasher.device import Device


class StoppedUpdate(unittest.TestCase):
    def controller(self):
        d = Device.__new__(Device)
        d.command = Mock(return_value="stopped")
        d._api_once = Mock(return_value=dict(version="0.1.6", halted=True, read_only=True,
                                             restart_queued=False, pending=None))
        d.write = Mock()
        return d

    def test_refuses_changed_stop(self):
        for change in [dict(version="unknown"),dict(halted=False),dict(pending={}),dict(restart_queued=True)]:
            d = self.controller()
            d._api_once.return_value.update(change)
            with self.assertRaises(RuntimeError):
                d._check_stopped()
            d.write.assert_not_called()

    @patch("flasher.device.time.sleep")
    def test_dashboard_only(self, sleep):
        d = self.controller()
        with tempfile.TemporaryDirectory() as folder:
            root = Path(folder)
            web = root / "controller/web"
            web.mkdir(parents=True)
            (web / "index.html").write_bytes(b"dashboard")
            d._update_stopped(root,b"new controller","2.2.3",root,Mock())
        self.assertEqual([c.args[0] for c in d.write.call_args_list],
                         ["/root/yottamc/index.html","/usr/config/paperclip/controller"])
        commands = " ".join(c.args[0] for c in d.command.call_args_list)
        for denied in ("reboot","kill -CONT","xminerd","rm ","-KILL"):
            self.assertNotIn(denied,commands)
        self.assertIn("controller (deleted)",commands)
