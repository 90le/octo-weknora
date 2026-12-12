"""Build information must describe the connected parser image."""

import os
import unittest
from concurrent.futures import ThreadPoolExecutor
from unittest.mock import Mock, patch

import grpc

from docreader.main import DocReaderServicer
from docreader.proto import docreader_pb2, docreader_pb2_grpc


class DocReaderBuildInfoTest(unittest.TestCase):
    def test_get_info_over_grpc(self):
        runner = Mock()
        runner.limits.max_workers = 1
        service = DocReaderServicer(preprocess_runner=runner)
        self.addCleanup(service.close)
        with ThreadPoolExecutor(max_workers=1) as executor:
            server = grpc.server(executor)
            docreader_pb2_grpc.add_DocReaderServicer_to_server(service, server)
            port = server.add_insecure_port("127.0.0.1:0")
            server.start()
            try:
                with grpc.insecure_channel(f"127.0.0.1:{port}") as channel:
                    client = docreader_pb2_grpc.DocReaderStub(channel)
                    with patch.dict(os.environ, DOCREADER_VERSION="test-build", DOCREADER_COMMIT_ID="abcdef0"):
                        result = client.GetInfo(docreader_pb2.GetInfoRequest(), timeout=5)
                        self.assertEqual(result.version, "test-build")
                        self.assertEqual(result.commit_id, "abcdef0")
                    with patch.dict(os.environ):
                        os.environ.pop("DOCREADER_VERSION", None)
                        os.environ.pop("DOCREADER_COMMIT_ID", None)
                        result = client.GetInfo(docreader_pb2.GetInfoRequest(), timeout=5)
                        self.assertEqual(result.version, "unknown")
                        self.assertEqual(result.commit_id, "unknown")
            finally:
                server.stop(0).wait()
