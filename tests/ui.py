"""Offline application smoke test. Uses an ephemeral data directory and loopback target."""
from csv import DictReader
from service import launch_link, ready, start, stop
from pathlib import Path
import os
import shutil

import subprocess
import tempfile
import threading
from http.server import BaseHTTPRequestHandler, ThreadingHTTPServer

from playwright.sync_api import sync_playwright, expect

ROOT = Path(__file__).resolve().parents[1]
BIN = ROOT / "bin" / ("steadynetd.exe" if os.name == "nt" else "steadynetd")


class Health(BaseHTTPRequestHandler):
    def do_GET(self):
        self.send_response(204)
        self.end_headers()

    def log_message(self, *_):
        pass


def run(browser, url, directory, port):
    page = browser.new_page(viewport={"width": 1440, "height": 940}, locale="en-GB")
    page.set_default_timeout(10000)
    errors = []
    page.on("pageerror", lambda e: errors.append(str(e)))
    page.on("console", lambda m: errors.append(m.text) if m.type == "error" else None)
    button = lambda name: page.get_by_role("button", name=name, exact=True)
    label = lambda name: page.get_by_label(name, exact=True)
    page.goto(url)
    expect(page).to_have_title("Nervisk · Network Monitor")
    expect(button("Nervisk overview")).to_have_text("Nervisk")
    expect(page.locator("h1")).to_have_text("Network overview")
    page.wait_for_selector(".graph path")
    assert "#" not in page.url
    for w in [390, 768, 960, 1024, 1152, 1280, 1440]:
        page.set_viewport_size({"width": w, "height": 940})
        page.evaluate("document.fonts.ready")
        assert page.evaluate("""() => ['body','main','header','.search','.titlebar','.traffic','.summary']
         .map(sel=>document.querySelector(sel)).every(e=>e.scrollWidth-e.clientWidth<3)"""), w
    button("Pause updates").click()
    expect(page.get_by_text("Paused")).to_be_visible()
    button("Resume updates").click()
    expect(page.locator("html")).to_have_attribute("lang", "en")
    button("Use dark theme").click()
    expect(page.locator("html")).to_have_attribute("data-theme","dark")
    button("Use light theme").click()
    expect(page.locator("html")).to_have_attribute("data-theme","light")
    button("Settings").click()
    page.get_by_role("combobox", name="Display refresh").select_option(label="30 seconds")
    expect(page.locator("footer .cycle")).to_have_text("Refresh 30 s")
    page.get_by_role("combobox", name="Display refresh").select_option(label="5 seconds")
    button("Integrations").click()
    expect(page.locator(".integrations .badge")).to_have_text(["Off", "Off"])
    expect(page.locator(".integrations pre").last).to_contain_text('"mode": "demo"')
    expect(button("Send for analysis")).to_have_count(0)
    button("Refresh preview").click()
    expect(page.locator(".integrations")).to_be_visible()
    button("Overview").click()
    button("Open traffic analysis").click()
    button("15 min").click()
    label("Previous period").check()
    expect(page.get_by_text("Dashed", exact=False)).to_be_visible()
    box = page.locator(".graph").bounding_box()
    page.mouse.move(box["x"]+100,box["y"]+70)
    page.mouse.down()
    page.mouse.move(box["x"]+500,box["y"]+70,steps=6)
    page.mouse.up()
    button("Reset zoom").click()
    label("Threshold").check()
    page.get_by_title("Edit threshold").click()
    label("Utilization (%)").fill("10")
    button("Save").click()
    expect(page.get_by_text("Threshold saved")).to_be_visible()
    with page.expect_download() as downloaded:
        button("CSV").click()
    csv = directory / "export.csv"
    downloaded.value.save_as(csv)
    lines = csv.read_text().splitlines()
    assert len(lines)>100 and lines[1].startswith('demo,"demo-0:1",')
    button("Flows").click()
    expect(page.get_by_text("Top Talkers",exact=True)).to_be_visible()
    button("60 min").click()
    expect(page.locator(".histogram > div")).to_have_count(60)
    label("Flow exporter").select_option("192.0.2.2")
    expect(page.get_by_text("NetFlow v9",exact=True)).to_be_visible()
    button("Destination ports").click()
    expect(page.get_by_text("TCP / 443",exact=True)).to_be_visible()
    with page.expect_download() as downloaded:
        button("Export flows").click()
    flow_file = directory / "flows.csv"
    downloaded.value.save_as(flow_file)
    flow_lines=flow_file.read_text().splitlines()
    assert len(flow_lines)>70 and all(r.startswith('demo,192.0.2.2,') for r in flow_lines[1:])
    assert sum(',minute,' in r for r in flow_lines)==60
    button("Events").click()
    expect(page.locator(".journal tbody tr")).to_have_count(8)
    button("SNMP traps").click()
    label("Severity").select_option(label="Error and above")
    expect(page.locator(".journal tbody tr")).to_have_count(1)
    expect(page.locator(".journal .message")).to_contain_text("Link down")
    button("Reset filters").click()
    expect(page.locator(".journal tbody tr")).to_have_count(8)
    label("Search events").fill("Gi1/0/3")
    expect(page.locator(".journal tbody tr")).to_have_count(1)
    expect(page.locator(".journal .message")).to_contain_text("Utilization")
    with page.expect_download() as downloaded:
        button("Export events").click()
    event_file = directory / "events.csv"
    downloaded.value.save_as(event_file)
    assert len(event_file.read_text().splitlines()) == 2
    page.locator(".journal .name").click()
    expect(page.locator(".summary h2")).to_have_text("DIST-SW-02")
    button("Alarms").click()
    button("Acknowledge").first.click()
    expect(page.locator(".done").first).to_have_text("Acknowledged")
    button("Audit log").click()
    expect(page.get_by_text("Threshold changed")).to_be_visible()
    page.keyboard.press("Control+k")
    label("Find device or port").fill("EDGE-FW-01")
    page.keyboard.press("Enter")
    expect(page.locator(".summary h2")).to_have_text("EDGE-FW-01")
    button("Devices").click()
    label("Filter devices").fill("Cisco")
    with page.expect_download() as downloaded:
        button("Export inventory").click()
    inventory = directory / "inventory.csv"
    downloaded.value.save_as(inventory)
    with inventory.open(encoding="utf-8", newline="") as stream:
        exported = list(DictReader(stream))
    assert len(exported) == 3 and all(d["vendor"] == "Cisco" for d in exported)
    assert {d["name"]: d["serial"] for d in exported} == {
        "CORE-SW-01": "DEMO-0001", "DIST-SW-02": "DEMO-0003", "ACCESS-SW-01": "DEMO-0008"
    }
    button("Discovery").click()
    button("New").click()
    expect(page.locator(".neighbors tbody tr")).to_have_count(2)
    expect(button("Add target")).to_have_count(0)
    label("Filter neighbors").fill("2001:db8")
    expect(page.locator(".neighbors tbody tr")).to_have_count(1)
    with page.expect_download() as downloaded:
        button("Export neighbors").click()
    neighbors = directory / "discovery.csv"
    downloaded.value.save_as(neighbors)
    assert "2001:db8:20::17" in neighbors.read_text()
    button("Topology").click()
    button("Zoom in").click()
    button("Reset layout").click()
    button("Open CORE-SW-01").click()
    expect(page.get_by_text("DEMO-0001")).to_be_visible()
    button("Sensors").click()
    label("Filter sensors").fill("Optics")
    button("Te1/0/1 · RX").click()
    expect(page.locator(".reading strong")).to_contain_text("dBm")
    button("7 days").click()
    expect(page.locator(".resolution")).to_contain_text("30 min")
    expect(page.locator(".trend polyline").first).to_be_visible()
    with page.expect_download() as downloaded:
        button("Export readings").click()
    sensor_file = directory / "sensor.csv"
    downloaded.value.save_as(sensor_file)
    bins = sensor_file.read_text().splitlines()
    assert len(bins)==337 and bins[1].startswith("demo,demo-0,entity/6,dBm,")
    label("Filter sensors").fill("Power supply")
    expect(page.get_by_text("This component reports",exact=False)).to_be_visible()
    button("Ports (12)").click()
    with page.expect_download() as downloaded:
        button("Export ports").click()
    ports = directory / "ports.csv"
    downloaded.value.save_as(ports)
    assert len(ports.read_text().splitlines())==13
    button("Schedule maintenance").click()
    button("Save").click()
    expect(button("Edit maintenance")).to_be_visible()
    button("Edit maintenance").click()
    button("End maintenance").click()
    expect(button("Schedule maintenance")).to_be_visible()
    button("Availability").click()
    button("30 days").click()
    expect(page.locator(".heatmap").first.locator("span")).to_have_count(30)
    with page.expect_download() as downloaded:
        button("Export report").click()
    report = directory / "report.csv"
    downloaded.value.save_as(report)
    assert len(report.read_text().splitlines()) == 10
    button("Settings").click()
    page.get_by_role("checkbox",name="Topology").uncheck()
    button("Overview").click()
    expect(page.locator(".mapcanvas")).to_have_count(0)
    button("Network watch").click()
    expect(page.locator(".peers tbody tr")).to_have_count(8)
    label("Filter LAN devices").fill("192.0.2.87")
    expect(page.locator(".peers tbody tr")).to_have_count(1)
    expect(button("Start checks")).to_have_count(0)
    button("Overview").click()
    page.reload()
    expect(page.locator(".graph")).to_be_visible()
    expect(page.locator(".mapcanvas")).to_have_count(0)
    label("Data source").select_option("live")
    expect(page.get_by_text("Local and configured targets", exact=False)).to_be_visible()
    button("Network watch").click()
    expect(button("Start checks")).to_be_visible()
    expect(page.locator(".samples")).to_have_count(0)
    button("Flows").click()
    expect(page.get_by_text("Flow receiver is off",exact=True)).to_be_visible()
    expect(page.locator(".ranking")).to_have_count(0)
    button("Events").click()
    expect(page.get_by_text("No active receivers",exact=True)).to_be_visible()
    expect(page.locator(".journal tbody tr")).to_have_count(0)
    button("Devices").click()
    button("Discovery").click()
    expect(page.get_by_text("No neighbors reported yet",exact=True)).to_be_visible()
    button("Devices").click()
    button("Add target").click()
    label("Name").fill("Test service")
    label("IP address or DNS name").fill("127.0.0.1")
    page.get_by_role("combobox",name="Check type").select_option("http")
    label("Port").fill(str(port))
    button("Start monitoring").click()
    page.locator(".devicebtn").filter(has_text="Test service").click()
    expect(page.get_by_text("204",exact=True)).to_be_visible(timeout=12000)
    button("Network watch").click()
    target = page.locator(".targets tbody tr").filter(has_text="Test service")
    expect(target).to_contain_text("Online")
    expect(target).to_contain_text("127.0.0.1")
    expect(target).to_contain_text("HTTP · Port " + str(port))
    expect(target).to_contain_text("ms")
    target.get_by_role("button", name="Test service").click()
    button("Remove").click()
    button("Remove target").click()
    expect(page.locator(".devicebtn").filter(has_text="Test service")).to_have_count(0)
    assert not errors,errors
    page.close()


def reconnect(browser, directory):
    proc, session = start(directory)
    page = browser.new_page(viewport={"width": 1440, "height": 940})
    page.set_default_timeout(12000)
    try:
        page.goto(launch_link(session, reader=True))
        expect(page.locator("footer .role")).to_have_text("Read only")
        assert "#" not in page.url
        page.get_by_role("button", name="Settings", exact=True).click()
        expect(page.get_by_text("8 busy", exact=False)).to_be_visible()
        page.get_by_role("button", name="Live network", exact=True).last.click()
        page.get_by_role("button", name="Devices", exact=True).click()
        expect(page.get_by_role("button", name="Add target", exact=True)).to_be_disabled()
        stop(proc, directory)
        expect(page.locator("footer .down")).to_contain_text("Disconnected", timeout=12000)
        proc, _ = start(directory, "-profile", "small", port=session["web"].split(":")[-1])
        expect(page.locator("footer .up")).to_contain_text("Connected", timeout=15000)
        expect(page.locator("h1")).to_have_text("Devices")
        expect(page.locator("footer .role")).to_have_text("Read only")
        page.get_by_role("button", name="Settings", exact=True).click()
        expect(page.get_by_text("4 busy", exact=False)).to_be_visible()
        page.reload()
        expect(page.locator("footer .role")).to_have_text("Read only")
        expect(page.locator("footer .status-source")).to_have_text("Live measurements")
    finally:
        page.close()
        if proc.poll() is None:
            stop(proc, directory)


def main():
    with tempfile.TemporaryDirectory() as temp, sync_playwright() as pw:
        directory = Path(temp)
        server = ThreadingHTTPServer(("127.0.0.1",0), Health)
        threading.Thread(target=server.serve_forever,daemon=True).start()
        env = {k: v for k, v in os.environ.items() if not k.startswith("STEADYNET_")}
        proc = subprocess.Popen([str(BIN),"-port","0","-data",temp],stdout=subprocess.PIPE,text=True,env=env)
        try:
            url = launch_link(ready(proc, directory))
            chromium = os.getenv("CHROMIUM_PATH") or shutil.which("chromium")
            browser = pw.chromium.launch(executable_path=chromium)
            try:
                run(browser,url,directory,server.server_port)
                reconnect(browser, directory / "reconnect")
            finally:
                browser.close()
        finally:
            stop(proc, directory)
            server.shutdown()
            server.server_close()
        print("UI workflows passed")


if __name__=="__main__":
    main()
