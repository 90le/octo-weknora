"""A mixed PDF reports each image's own origin, not one document-wide value.

A page render from a scanned page and a native figure on a text page are both
images, but they come from different pipelines. The document-wide
``image_source_type`` stays as the fallback older parsers provide; the
per-image map is what the Go side prefers when it exists.
"""

import json
import unittest

from docreader.parser.pdf_parser import PDFParser
from docreader.tests.test_pdf_repeat_threshold import _sample_pdf


class MixedPdfImageSourceTest(unittest.TestCase):
    def test_text_page_figures_are_labelled_pdf_text_layer(self):
        document = PDFParser(file_name="text.pdf").parse(_sample_pdf())

        self.assertEqual(document.metadata["image_source_type"], "pdf_text_layer")
        types = json.loads(document.metadata["image_source_types"])
        self.assertTrue(types, "a parsed text page with figures must record their origin")
        for ref_path, source in types.items():
            self.assertTrue(ref_path.startswith("images/"), ref_path)
            self.assertEqual(source, "pdf_text_layer", ref_path)

    def test_scanned_pages_are_labelled_scanned_pdf(self):
        document = PDFParser(file_name="scanned.pdf").parse(_sample_pdf(scanned=True))

        types = json.loads(document.metadata["image_source_types"])
        page_renders = [k for k in types if "_page_" in k]
        self.assertTrue(page_renders, "a scanned page must record its render")
        for ref_path in page_renders:
            self.assertEqual(types[ref_path], "scanned_pdf", ref_path)

    def test_per_image_map_is_valid_json(self):
        # The Go side unmarshals this string; a non-JSON value must be a
        # parse failure there, not a silent loss of every image's origin.
        document = PDFParser(file_name="text.pdf").parse(_sample_pdf())
        raw = document.metadata["image_source_types"]
        self.assertIsInstance(raw, str)
        self.assertIsInstance(json.loads(raw), dict)
