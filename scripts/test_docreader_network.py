"""Check the effective Compose topology of the parser and its neighbors.

The bundled stack isolates the parser network and generates a shared credential.
The development file is different on purpose: the app runs on the host and dials
the published loopback port, so the parser stays on the shared network there.
"""
import json
import os
from pathlib import Path
import shutil
import subprocess
import tempfile
import unittest


ROOT = Path(__file__).resolve().parents[1]


@unittest.skipUnless(shutil.which("docker"), "Docker Compose required")
class DocReaderNetworkTest(unittest.TestCase):
    def test_parser_network_membership(self):
        for dev in (False, True):
            with self.subTest(dev=dev), tempfile.TemporaryDirectory() as tmp:
                filename = "docker-compose.dev.yml" if dev else "docker-compose.yml"
                shutil.copy(ROOT / filename, tmp)
                shutil.copy(ROOT / ".env.example", Path(tmp) / ".env")
                result = subprocess.run(
                    ["docker", "compose", "-f", filename, "--profile", "*",
                     "config", "--format", "json"],
                    cwd=tmp, env={"PATH": os.environ["PATH"], "HOME": os.environ["HOME"]},
                    check=True, capture_output=True, text=True,
                )
                services = json.loads(result.stdout)["services"]
                reader = services["docreader"]
                if dev:
                    self.assertEqual(set(reader["networks"]), {"WeKnora-network-dev"})
                    self.assertEqual(reader["ports"][0]["host_ip"], "127.0.0.1")
                    self.assertEqual(services["odl-hybrid"]["networks"], ["WeKnora-network-dev"])
                    continue
                network = "docreader-network"
                self.assertEqual(set(reader["networks"]), {network})
                members = {k for k, v in services.items() if network in v.get("networks", {})}
                expected = {"docreader", "odl-hybrid", "app"}
                self.assertFalse(reader.get("ports"))
                self.assertTrue(reader["read_only"])
                self.assertEqual(services["docreader-auth-init"]["network_mode"], "none")
                for name in ("app", "docreader"):
                    self.assertTrue(any(
                        v["source"] == "docreader-auth" and v.get("read_only")
                        for v in services[name]["volumes"] if v.get("type") == "volume"
                    ))
                self.assertEqual(members, expected)


if __name__ == "__main__":
    unittest.main()
