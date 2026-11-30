import tempfile
import unittest
from pathlib import Path

from scripts.verify_citation_version import verify_citation_version


class VerifyCitationVersionTests(unittest.TestCase):
    def setUp(self):
        folder = tempfile.TemporaryDirectory()
        self.addCleanup(folder.cleanup)
        self.path = Path(folder.name) / "CITATION.cff"

    def write(self, content):
        self.path.write_text(content, encoding="utf-8")

    def test_accepts_release_field_with_plain_or_quoted_version(self):
        for version_field in ('version: "0.2.0"', "version: '0.2.0' # current", "version: 0.2.0"):
            with self.subTest(field=version_field):
                self.write(f"cff-version: 1.2.0\n{version_field}\npreferred-citation:\n  version: 0.1.0\n")
                verify_citation_version(self.path, "v0.2.0")

    def test_rejects_older_citation_version(self):
        self.write('cff-version: 1.2.0\nversion: "0.1.0"\n')
        with self.assertRaisesRegex(ValueError, "must record version 0.2.0"):
            verify_citation_version(self.path, "v0.2.0")

    def test_rejects_missing_and_duplicate_top_level_versions(self):
        for content in ("preferred-citation:\n  version: 0.2.0\n", "version: 0.2.0\nversion: 0.1.0\n"):
            with self.subTest(content=content):
                self.write(content)
                with self.assertRaisesRegex(ValueError, "one top-level version"):
                    verify_citation_version(self.path, "v0.2.0")

    def test_rejects_invalid_tag(self):
        self.write("version: 0.2.0\n")
        with self.assertRaisesRegex(ValueError, "Expected a release version"):
            verify_citation_version(self.path, "0.2.0")
