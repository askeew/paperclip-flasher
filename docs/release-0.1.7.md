# Paperclip Flasher 0.1.7

This update removes query parameters from failed stock API request errors. In earlier versions, a failed `/user/login` request could copy the dashboard password into a safety-stop reason, controller log and unauthenticated status response. The error still identifies the failed operation and retains its timeout or connection-failure type. Login requests and safety stops otherwise behave as before.

If a miner has previously stopped with a login URL in its fault reason, rotate its dashboard password. Preserve the safety stop while inspecting and redacting old copies of `halted.json` and controller logs; updating alone does not erase them. Keep the miner dashboard on a trusted LAN.

The supported original KD BOX firmware and board list is unchanged. Back up before updating. A stopped miner remains stopped until its owner inspects the fault and requests recovery separately.
