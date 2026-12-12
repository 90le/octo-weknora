"""Optional XLS conversion for analysis, sharing the offline Office sandbox."""

import io
import zipfile

import grpc

from docreader.config import CONFIG
from docreader.parser.excel_convert import convert_excel_to_xlsx_bytes
from docreader.proto import legacy_excel_pb2, legacy_excel_pb2_grpc
from docreader.utils.request_memory import track_request_size


class LegacyExcelServicer(legacy_excel_pb2_grpc.LegacyExcelServicer):
    def Convert(self, request, context):
        content = request.content
        limit = CONFIG.grpc_max_file_size_mb
        track_request_size(len(content))
        if len(content) > limit:
            context.abort(grpc.StatusCode.RESOURCE_EXHAUSTED, "Workbook too large")
        if not content.startswith(b"\xd0\xcf\x11\xe0\xa1\xb1\x1a\xe1"):
            context.abort(grpc.StatusCode.INVALID_ARGUMENT, "Expected an OLE workbook")
        if not context.is_active():
            context.abort(grpc.StatusCode.CANCELLED, "Conversion cancelled")
        try:
            # read_converted validates the archive before returning any bytes.
            converted = convert_excel_to_xlsx_bytes(content, ".xls", max_attempts=1)
        except (RuntimeError, OSError, ValueError, zipfile.BadZipFile):
            converted = None
        if not converted:
            context.abort(grpc.StatusCode.FAILED_PRECONDITION, "Isolated workbook conversion failed")
        if len(converted) > limit:
            context.abort(grpc.StatusCode.RESOURCE_EXHAUSTED, "Converted workbook too large")
        try:
            with zipfile.ZipFile(io.BytesIO(converted)) as archive:
                archive.getinfo("xl/workbook.xml")
        except (KeyError, zipfile.BadZipFile):
            context.abort(grpc.StatusCode.FAILED_PRECONDITION, "Expected an XLSX workbook")
        return legacy_excel_pb2.ConvertedXLSX(content=converted)
