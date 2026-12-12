import io
import unittest
import zipfile
from unittest.mock import Mock, patch

import grpc

from docreader.legacy_excel import LegacyExcelServicer
from docreader.proto.legacy_excel_pb2 import LegacyXLS


class LegacyExcelTest(unittest.TestCase):
    def setUp(self):
        self.ctx = Mock()
        self.ctx.is_active.return_value = True
        self.ctx.abort.side_effect = RuntimeError("aborted")
        self.request = LegacyXLS(content=b"\xd0\xcf\x11\xe0\xa1\xb1\x1a\xe1test")
        self.reader = LegacyExcelServicer()

    @patch("docreader.legacy_excel.convert_excel_to_xlsx_bytes")
    def test_non_ole_bytes_never_reach_the_converter(self, convert):
        with self.assertRaises(RuntimeError):
            self.reader.Convert(LegacyXLS(content=b"PK\x03\x04"), self.ctx)
        self.assertEqual(self.ctx.abort.call_args.args[0], grpc.StatusCode.INVALID_ARGUMENT)
        convert.assert_not_called()

    @patch("docreader.legacy_excel.convert_excel_to_xlsx_bytes")
    def test_unavailable_conversion_does_not_return_input(self, convert):
        for converted in (None, b"not a zip"):
            with self.subTest(result=converted):
                convert.return_value = converted
                with self.assertRaises(RuntimeError):
                    self.reader.Convert(self.request, self.ctx)
                self.assertEqual(self.ctx.abort.call_args.args[0], grpc.StatusCode.FAILED_PRECONDITION)

    @patch("docreader.legacy_excel.convert_excel_to_xlsx_bytes")
    def test_only_converted_workbook_is_returned(self, convert):
        data = io.BytesIO()
        with zipfile.ZipFile(data, "w") as workbook:
            workbook.writestr("xl/workbook.xml", "<workbook/>")
        convert.return_value = data.getvalue()
        result = self.reader.Convert(self.request, self.ctx)
        convert.assert_called_once_with(self.request.content, ".xls", max_attempts=1)
        self.assertEqual(result.content, data.getvalue())
