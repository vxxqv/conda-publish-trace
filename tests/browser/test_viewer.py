"""Browser regression tests for offline receipt reading and comparison."""

from functools import partial
from http.server import SimpleHTTPRequestHandler, ThreadingHTTPServer
import json
from pathlib import Path
from threading import Thread
import unittest
from urllib.parse import urlsplit

from playwright.sync_api import expect, sync_playwright


SITE = Path(__file__).resolve().parents[2] / "site"


def receipt(*, in_channel=False, label=None):
    result = {
        "schemaVersion": 1,
        "target": {"channel": "test-lab", "package": "example-build", "version": "1.0",
                   "subdir": "noarch", "filename": "example-build-1.0-py_0.conda"},
        "registry": {"status": "observed", "sha256": "a" * 64},
        "channel": {"status": "observed" if in_channel else "not_seen",
                    "httpStatus": 200 if in_channel else 404,
                    "observedAt": "2026-11-29T14:25:00Z" if in_channel else "2026-11-29T14:05:00Z",
                    "url": "https://example.invalid/file",
                    "detail": "<b>Recorded response</b>", "cacheStatus": "HIT", "cacheAgeSeconds": 0},
        "index": {"status": "observed", "snapshot": "fixture.snapshot.json", "snapshotSHA256": "b" * 64},
    }
    if label:
        result["target"]["label"] = label
        result["labelChannel"] = {"status": "unavailable"}
    return result


class QuietHandler(SimpleHTTPRequestHandler):
    def log_message(self, format, *args):
        pass


class ViewerTest(unittest.TestCase):
    @classmethod
    def setUpClass(cls):
        server = ThreadingHTTPServer(("127.0.0.1", 0), partial(QuietHandler, directory=SITE))
        cls.addClassCleanup(server.server_close)
        cls.origin = f"http://127.0.0.1:{server.server_port}"
        worker = Thread(target=server.serve_forever, daemon=True)
        worker.start()
        cls.addClassCleanup(worker.join, 5)
        cls.addClassCleanup(server.shutdown)

        playwright = sync_playwright().start()
        cls.addClassCleanup(playwright.stop)
        cls.browser = playwright.chromium.launch()
        cls.addClassCleanup(cls.browser.close)

    def open_viewer(self, width, *, clipboard_script=None, fragment="", **options):
        context = self.browser.new_context(viewport={"width": width, "height": 850}, **options)
        self.addCleanup(context.close)
        if clipboard_script:
            context.add_init_script(clipboard_script)
        external, errors = [], []

        def allow_local_only(route):
            url = urlsplit(route.request.url)
            if f"{url.scheme}://{url.netloc}" == self.origin:
                route.continue_()
            else:
                external.append(route.request.url)
                route.abort()

        context.route("**/*", allow_local_only)
        page = context.new_page()
        page.on("pageerror", lambda error: errors.append(str(error)))
        self.addCleanup(self.assertEqual, errors, [])
        self.addCleanup(self.assertEqual, external, [])
        self.assertTrue(page.goto(self.origin + "/" + fragment).ok)
        if not fragment:
            expect(page.get_by_role("heading", name="No receipt open")).to_be_visible()
        return page

    def paste(self, page, payload):
        page.get_by_role("button", name="Paste JSON", exact=True).press("Enter")
        textbox = page.get_by_role("textbox", name="Conda Publish Trace JSON")
        expect(textbox).to_be_focused()
        textbox.fill(payload)
        page.get_by_role("button", name="View receipt").press("Enter")
        return textbox

    def open_file(self, page, content):
        with page.expect_file_chooser() as chooser:
            page.get_by_role("button", name="Open JSON file").press("Enter")
        chooser.value.set_files({"name": "receipt.json", "mimeType": "application/json", "buffer": content})

    def test_mobile_forced_colors_empty_sample_and_invalid_import(self):
        page = self.open_viewer(320, forced_colors="active")
        page.keyboard.press("Tab")
        expect(page.get_by_role("link", name="Skip to receipt controls")).to_be_focused()
        page.keyboard.press("Enter")
        expect(page.get_by_role("region", name="Open a receipt")).to_be_focused()
        page.keyboard.press("Tab")
        historical = page.get_by_role("button", name="Table Contract Check 0.4.0")
        expect(historical).to_be_focused()
        expect(historical).to_have_accessible_description("29 Nov 2026, 22:45 UTC")
        page.keyboard.press("Tab")
        example = page.get_by_role("button", name="Registry record only")
        expect(example).to_be_focused()
        expect(example).to_have_css("outline-style", "solid")

        textbox = self.paste(page, "{")
        expect(textbox).to_be_focused()
        expect(textbox).to_have_attribute("aria-invalid", "true")
        expect(page.get_by_role("alert")).to_contain_text("No receipt was opened")
        expect(page.get_by_role("heading", name="No receipt open")).to_be_visible()
        example.press("Space")
        expect(example).to_have_attribute("aria-pressed", "true")
        expect(example).to_have_css("border-top-style", "double")
        expect(page.get_by_role("heading", name="matrix-audit")).to_be_visible()
        expect(page.get_by_role("alert")).to_be_hidden()
        self.paste(page, '{"schemaVersion": 2}')
        expect(page.get_by_role("alert")).to_contain_text("previously opened evidence is still shown")
        expect(page.get_by_role("heading", name="matrix-audit")).to_be_visible()
        self.assertTrue(page.evaluate("document.documentElement.scrollWidth <= innerWidth"))

    def test_desktop_file_evidence_and_json_copy(self):
        page = self.open_viewer(1280, clipboard_script="""
            Object.defineProperty(navigator, 'clipboard', {value: {
                writeText: async text => { window.copied = text; }
            }});
        """)
        data = receipt(label="preview")
        self.open_file(page, json.dumps(data).encode())
        expect(page.get_by_role("heading", name="example-build", exact=True)).to_be_focused()
        stage = page.locator('[data-stage="channel"]')
        expect(stage.get_by_text("<b>Recorded response</b>", exact=True)).to_be_visible()
        expect(stage.get_by_text("https://example.invalid/file", exact=True)).to_be_visible()
        expect(stage.locator("b, a")).to_have_count(0)
        expect(stage.get_by_text("CF-Cache-Status HIT · Age 0 s")).to_be_visible()
        expect(page.locator('[data-stage="labelChannel"]').get_by_text("Unavailable", exact=True)).to_be_visible()
        expect(page.get_by_text("Package SHA-256", exact=True)).to_be_visible()
        expect(page.get_by_text("Snapshot SHA-256", exact=True)).to_be_visible()

        page.get_by_role("button", name="Copy receipt JSON").press("Enter")
        expect(page.get_by_text("Receipt JSON copied.", exact=True)).to_be_visible()
        self.assertEqual(json.loads(page.evaluate("window.copied")), data)

    def test_historical_capture_shows_saved_endpoint_results(self):
        page = self.open_viewer(1280, fragment="#table-contract-check")
        button = page.get_by_role("button", name="Table Contract Check 0.4.0")
        expect(page.get_by_role("heading", name="table-contract-check", exact=True)).to_be_focused()
        expect(button).to_have_attribute("aria-pressed", "true")
        expect(page.get_by_text("Historical capture · 29 Nov 2026, 22:45 UTC", exact=True)).to_be_visible()
        for stage, http_status in (("registry", "200"), ("channel", "404"), ("labelChannel", "200")):
            expect(page.locator(f'[data-stage="{stage}"]').get_by_text(http_status, exact=True)).to_be_visible()
        expect(page.get_by_text("CF-Cache-Status HIT · Age 179 s", exact=True)).to_be_visible()
        evidence = page.get_by_role("link", name="Read the historical evidence notes")
        expect(evidence).to_have_attribute("href", "https://github.com/vxxqv/conda-publish-trace/blob/main/docs/table-contract-check-case.md")

    def test_undisplayed_fields_are_rejected_before_copy(self):
        page = self.open_viewer(1280)
        textbox = self.paste(page, "{}")
        for field in (None, "target", "registry", "index"):
            with self.subTest(field=field):
                data = receipt()
                container = data[field] if field else data
                container["unrecognized"] = "private example text"
                textbox.fill(json.dumps(data))
                page.get_by_role("button", name="View receipt").press("Enter")
                alert = page.get_by_role("alert")
                expect(alert).to_contain_text("unrecognized fields")
                expect(alert).not_to_contain_text("private example text")
                expect(page.get_by_role("button", name="Copy receipt JSON")).to_be_hidden()

    def test_compare_checks_exact_build_and_keeps_each_observation(self):
        page = self.open_viewer(320, forced_colors="active", clipboard_script="""
            Object.defineProperty(navigator, 'clipboard', {value: {
                writeText: async () => { throw new Error('Clipboard unavailable'); }
            }});
        """)
        earlier = receipt()
        self.paste(page, json.dumps(earlier))
        page.get_by_role("button", name="Copy receipt JSON").press("Enter")
        fallback = page.get_by_role("textbox", name="Clipboard unavailable", exact=False)
        expect(fallback).to_be_focused()
        self.assertEqual(fallback.evaluate("e => e.selectionEnd - e.selectionStart"), len(fallback.input_value()))
        compare_button = page.get_by_role("button", name="Compare another receipt")
        compare_button.press("Enter")
        expect(page.get_by_role("button", name="Paste JSON")).to_be_focused()
        self.paste(page, json.dumps(receipt(in_channel=True, label="preview")))
        expect(page.get_by_role("alert")).to_contain_text("different build or requested label")
        expect(page.get_by_role("table")).to_be_hidden()

        later = receipt(in_channel=True)
        later["index"] = {"status": "unchecked"}
        self.open_file(page, json.dumps(later).encode())
        expect(page.get_by_role("heading", name="Compare the saved observations")).to_be_focused()
        table = page.get_by_role("table", name="Compare the saved observations")
        row = table.get_by_role("row", name="Canonical channel", exact=False)
        first, second = row.get_by_role("cell").all()
        expect(first.get_by_text("HTTP 404")).to_be_visible()
        expect(first.get_by_text(earlier["channel"]["observedAt"])).to_be_visible()
        expect(second.get_by_text("HTTP 200")).to_be_visible()
        expect(second.get_by_text(later["channel"]["observedAt"])).to_be_visible()
        expect(table.get_by_text("Unchecked", exact=True)).to_be_visible()
        self.assertTrue(page.evaluate("document.documentElement.scrollWidth <= innerWidth"))
        page.get_by_role("button", name="Close comparison").press("Enter")
        expect(compare_button).to_be_focused()
        expect(table).to_be_hidden()


if __name__ == "__main__":
    unittest.main()
