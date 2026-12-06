import io
import struct
import unittest
import zipfile
from unittest.mock import patch

from docreader.config import CONFIG
from docreader.parser import archive_limits as limits
from docreader.parser.parser import Parser


def sample():
    data = io.BytesIO()
    with zipfile.ZipFile(data, "w", zipfile.ZIP_DEFLATED) as out:
        out.writestr("a", b"a" * 16)
        out.writestr("b", b"b" * 16)
        out.writestr("empty", b"")
    return data.getvalue()


class ArchiveLimitsTest(unittest.TestCase):
    def test_limits_and_normal_documents(self):
        data = sample()
        limits.validate_archive(b"plain text")
        limits.validate_archive(data)
        for key, cap in (
            ("MAX_ENTRY", 15),
            ("MAX_TOTAL", 31),
            ("MAX_ENTRIES", 2),
            ("MAX_DIRECTORY", 10),
        ):
            with self.subTest(key=key), patch.object(limits, key, cap):
                with self.assertRaises(ValueError):
                    limits.validate_archive(data)
                with self.assertRaises(ValueError):
                    limits.read_converted(io.BytesIO(data))

    def test_underreported_size(self):
        data = bytearray(sample())
        struct.pack_into("<I", data, data.index(b"PK\x01\x02") + 24, 15)
        with self.assertRaises((ValueError, zipfile.BadZipFile)):
            limits.validate_archive(bytes(data))

    def test_byte_limits_follow_the_accepted_file_size(self):
        # A document at the size limit is never refused for its size alone,
        # and the limits never drop below the upstream defaults.
        accepted = CONFIG.grpc_max_file_size_mb
        self.assertEqual(limits.MAX_ENTRY, max(64 << 20, 2 * accepted))
        self.assertEqual(limits.MAX_TOTAL, max(256 << 20, 2 * accepted))
        self.assertEqual(limits.MAX_CONVERTED, max(128 << 20, 2 * accepted))

    def test_before_dispatch_even_with_wrong_extension(self):
        with patch.object(limits, "MAX_TOTAL", 31):
            with self.assertRaisesRegex(ValueError, "expanded size"):
                Parser.parse_file(None, "image.png", "png", b"prefix" + sample())
