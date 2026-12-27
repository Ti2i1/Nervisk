"""Refresh the published console screenshots using only the built-in demo."""
import argparse
import os
from pathlib import Path
import shutil
import tempfile

from playwright.sync_api import expect, sync_playwright

from service import ROOT, launch_link, start, stop


def capture(browser, session, output):
    page = browser.new_page(viewport={"width": 1440, "height": 890},
                            locale="en-GB", timezone_id="UTC",
                            reduced_motion="reduce", device_scale_factor=1)
    page.set_default_timeout(12000)
    page.goto(launch_link(session))
    expect(page).to_have_title("Nervisk · Network Monitor")
    expect(page.locator("header .brand")).to_have_text("Nervisk")
    expect(page.locator(".graph path").first).to_be_visible()
    expect(page.locator(".mapcanvas")).to_be_visible()
    page.evaluate("document.fonts.ready")

    def snapshot(file):
        # Fail closed. A live inventory, a settings page with host metadata,
        # a private launch URL or an error banner must never be published.
        expect(page.get_by_label("Data source", exact=True)).to_have_value("demo")
        expect(page.locator("footer .status-source")).to_have_text("Simulated data")
        expect(page.locator("footer .up")).to_be_visible()
        expect(page.locator("footer .version")).to_have_text("0.2.0 dev")
        expect(page.get_by_role("alert")).to_have_count(0)
        assert "#" not in page.url
        assert not any(session[k] in page.locator("body").inner_text() for k in ("native", "reader", "operator"))
        page.mouse.move(1, 1)
        page.evaluate("document.fonts.ready")
        page.evaluate("() => new Promise(resolve => requestAnimationFrame(() => requestAnimationFrame(resolve)))")
        main = page.locator("main")
        overflow = main.evaluate("el => el.scrollHeight - el.clientHeight")
        if overflow > 0:
            page.set_viewport_size({"width": 1440, "height": page.viewport_size["height"] + overflow + 2})
        assert main.evaluate("el => el.scrollWidth <= el.clientWidth && el.scrollHeight <= el.clientHeight")
        page.screenshot(path=output / file, animations="disabled")
        print(file, page.locator("main").evaluate("el => [el.clientHeight, el.scrollHeight]"))

    def click(name):
        page.get_by_role("button", name=name, exact=True).click()

    snapshot("overview.png")
    click("Use dark theme")
    expect(page.locator("html")).to_have_attribute("data-theme", "dark")
    snapshot("overview-dark.png")
    click("Flows")
    click("60 min")
    expect(page.locator(".histogram > div")).to_have_count(60)
    page.set_viewport_size({"width": 1440, "height": 950})
    snapshot("flows.png")
    page.set_viewport_size({"width": 1440, "height": 950})
    click("Use light theme")
    click("Network watch")
    expect(page.locator(".peers tbody tr")).to_have_count(8)
    snapshot("network-watch.png")
    click("Integrations")
    expect(page.locator(".integrations")).to_be_visible()
    expect(page.locator(".integrations .badge.disabled")).to_have_count(2)
    page.set_viewport_size({"width": 1440, "height": 808})
    snapshot("integrations.png")
    page.close()


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--out", type=Path, default=ROOT / "docs")
    options = parser.parse_args()
    options.out.mkdir(parents=True, exist_ok=True)
    with tempfile.TemporaryDirectory() as directory, sync_playwright() as pw:
        proc, session = start(directory)
        try:
            browser = pw.chromium.launch(executable_path=os.getenv("CHROMIUM_PATH") or shutil.which("chromium"))
            try:
                capture(browser, session, options.out)
            finally:
                browser.close()
        finally:
            stop(proc, directory)


if __name__ == "__main__":
    main()
