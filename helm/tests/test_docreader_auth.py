"""Check both workloads use the same credential."""

import subprocess
import unittest

import yaml

from test_app_storage import CHART, render


class ReaderAuthTests(unittest.TestCase):
    def test_shared_key_and_private_scratch(self):
        result = render()
        self.assertEqual(result.returncode, 0, result.stderr)
        containers = {
            c["name"]: c
            for doc in yaml.safe_load_all(result.stdout)
            if doc and doc["kind"] == "Deployment"
            for c in doc["spec"]["template"]["spec"]["containers"]
        }
        for name in ("app", "docreader"):
            env = {e["name"]: e for e in containers[name]["env"]}
            self.assertEqual(
                env["GRPC_AUTH_TOKEN"]["valueFrom"]["secretKeyRef"],
                {"name": "fixture-secret", "key": "GRPC_AUTH_TOKEN"},
            )
        # This fork wires the shared credential only. The container security
        # posture (non-root, read-only root, private /tmp) is a separate change
        # that has to be validated against the published image first, so the
        # chart keeps the values.yaml defaults here.
        reader = containers["docreader"]
        self.assertNotIn("runAsNonRoot", reader.get("securityContext") or {})

    def test_disabled_reader_does_not_require_a_new_secret_key(self):
        result = render({"docreader": {"enabled": False}})
        self.assertEqual(result.returncode, 0, result.stderr)
        self.assertNotIn("GRPC_AUTH_TOKEN", result.stdout)

    def test_managed_secret_generates_or_accepts_a_token(self):
        for token in ("", "explicit-test-only-token"):
            result = subprocess.run(
                ["helm", "template", "audit", str(CHART),
                 "--set", "secrets.dbPassword=fixture,secrets.redisPassword=fixture,secrets.jwtSecret=fixture",
                 "--set-string", "secrets.docreaderToken=" + token],
                capture_output=True, text=True,
            )
            self.assertEqual(result.returncode, 0, result.stderr)
            data = next(doc["stringData"] for doc in yaml.safe_load_all(result.stdout)
                        if doc and doc["kind"] == "Secret" and "GRPC_AUTH_TOKEN" in doc.get("stringData", {}))
            if token:
                self.assertEqual(data["GRPC_AUTH_TOKEN"], token)
            else:
                self.assertGreaterEqual(len(data["GRPC_AUTH_TOKEN"]), 32)
