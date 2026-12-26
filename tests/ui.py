"""Offline application smoke test. Uses an ephemeral data directory and loopback target."""
from csv import DictReader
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
    page = browser.new_page(viewport={"width": 1440, "height": 940}, locale="de-DE")
    page.set_default_timeout(10000)
    errors = []
    page.on("pageerror", lambda e: errors.append(str(e)))
    page.on("console", lambda m: errors.append(m.text) if m.type == "error" else None)
    button = lambda name: page.get_by_role("button", name=name, exact=True)
    label = lambda name: page.get_by_label(name, exact=True)
    page.goto(url)
    expect(page.locator("h1")).to_have_text("Netzwerkübersicht")
    page.wait_for_selector(".graph path")
    assert "token=" not in page.url
    for w in [390, 768, 960, 1024, 1152, 1280, 1440]:
        page.set_viewport_size({"width": w, "height": 940})
        page.evaluate("document.fonts.ready")
        assert page.evaluate("""() => ['body','main','header','.search','.titlebar','.traffic','.summary']
         .map(sel=>document.querySelector(sel)).every(e=>e.scrollWidth-e.clientWidth<3)"""), w
    button("Ansicht pausieren").click()
    expect(page.get_by_text("Pausiert")).to_be_visible()
    button("Aktualisierung fortsetzen").click()
    button("Helles Design").click()
    expect(page.locator("html")).to_have_attribute("data-theme","light")
    button("Traffic-Analyse öffnen").click()
    button("15 Min.").click()
    label("Vorzeitraum").check()
    expect(page.get_by_text("Gestrichelt", exact=False)).to_be_visible()
    box = page.locator(".graph").bounding_box()
    page.mouse.move(box["x"]+100,box["y"]+70)
    page.mouse.down()
    page.mouse.move(box["x"]+500,box["y"]+70,steps=6)
    page.mouse.up()
    button("Zurück").click()
    label("Grenzwert").check()
    page.get_by_title("Grenzwert ändern").click()
    label("Auslastung in Prozent").fill("10")
    button("Speichern").click()
    expect(page.get_by_text("Grenzwert gespeichert")).to_be_visible()
    with page.expect_download() as downloaded:
        button("CSV").click()
    csv = directory / "export.csv"
    downloaded.value.save_as(csv)
    lines = csv.read_text().splitlines()
    assert len(lines)>100 and lines[1].startswith('demo,"demo-0:1",')
    button("Flows").click()
    expect(page.get_by_text("Top Talkers",exact=True)).to_be_visible()
    button("60 Min.").click()
    expect(page.locator(".histogram > div")).to_have_count(60)
    label("Flow-Exporter").select_option("192.0.2.2")
    expect(page.get_by_text("NetFlow v9",exact=True)).to_be_visible()
    button("Zielports").click()
    expect(page.get_by_text("TCP / 443",exact=True)).to_be_visible()
    with page.expect_download() as downloaded:
        button("Flows als CSV").click()
    flow_file = directory / "flows.csv"
    downloaded.value.save_as(flow_file)
    flow_lines=flow_file.read_text().splitlines()
    assert len(flow_lines)>70 and all(r.startswith('demo,192.0.2.2,') for r in flow_lines[1:])
    assert sum(',minute,' in r for r in flow_lines)==60
    button("Ereignisse").click()
    expect(page.locator(".journal tbody tr")).to_have_count(8)
    button("SNMP-Traps").click()
    label("Schweregrad").select_option(label="Ab Fehler")
    expect(page.locator(".journal tbody tr")).to_have_count(1)
    expect(page.locator(".journal .message")).to_contain_text("Verbindung getrennt")
    button("Filter zurücksetzen").click()
    expect(page.locator(".journal tbody tr")).to_have_count(8)
    label("Ereignisse durchsuchen").fill("Gi1/0/3")
    expect(page.locator(".journal tbody tr")).to_have_count(1)
    expect(page.locator(".journal .message")).to_contain_text("Auslastung")
    with page.expect_download() as downloaded:
        button("Ereignisse als CSV").click()
    event_file = directory / "events.csv"
    downloaded.value.save_as(event_file)
    assert len(event_file.read_text().splitlines()) == 2
    page.locator(".journal .name").click()
    expect(page.locator(".summary h2")).to_have_text("DIST-SW-02")
    button("Alarme").click()
    button("Bestätigen").first.click()
    expect(page.locator(".done").first).to_have_text("Bestätigt")
    button("Protokoll").click()
    expect(page.get_by_text("Grenzwert geändert")).to_be_visible()
    page.keyboard.press("Control+k")
    label("Gerät oder Port suchen").fill("EDGE-FW-01")
    page.keyboard.press("Enter")
    expect(page.locator(".summary h2")).to_have_text("EDGE-FW-01")
    button("Geräte").click()
    label("Geräte filtern").fill("Cisco")
    with page.expect_download() as downloaded:
        button("Inventar als CSV").click()
    inventory = directory / "inventory.csv"
    downloaded.value.save_as(inventory)
    with inventory.open(encoding="utf-8", newline="") as stream:
        exported = list(DictReader(stream))
    assert len(exported) == 3 and all(d["vendor"] == "Cisco" for d in exported)
    assert {d["name"]: d["serial"] for d in exported} == {
        "CORE-SW-01": "DEMO-0001", "DIST-SW-02": "DEMO-0003", "ACCESS-SW-01": "DEMO-0008"
    }
    button("Erkennung").click()
    button("Neu").click()
    expect(page.locator(".neighbors tbody tr")).to_have_count(2)
    expect(button("Übernehmen")).to_have_count(0)
    label("Nachbarn filtern").fill("2001:db8")
    expect(page.locator(".neighbors tbody tr")).to_have_count(1)
    with page.expect_download() as downloaded:
        button("Nachbarn als CSV").click()
    neighbors = directory / "discovery.csv"
    downloaded.value.save_as(neighbors)
    assert "2001:db8:20::17" in neighbors.read_text()
    button("Topologie").click()
    button("Vergrößern").click()
    button("Layout zurücksetzen").click()
    button("CORE-SW-01 öffnen").click()
    expect(page.get_by_text("DEMO-0001")).to_be_visible()
    button("Messwerte").click()
    label("Messwerte filtern").fill("Optik")
    button("Te1/0/1 · RX").click()
    expect(page.locator(".reading strong")).to_contain_text("dBm")
    button("7 Tage").click()
    expect(page.locator(".resolution")).to_contain_text("30 Min.")
    expect(page.locator(".trend polyline").first).to_be_visible()
    with page.expect_download() as downloaded:
        button("Messwerte als CSV").click()
    sensor_file = directory / "sensor.csv"
    downloaded.value.save_as(sensor_file)
    bins = sensor_file.read_text().splitlines()
    assert len(bins)==337 and bins[1].startswith("demo,demo-0,entity/6,dBm,")
    label("Messwerte filtern").fill("Netzteil")
    expect(page.get_by_text("Dieses Bauteil meldet",exact=False)).to_be_visible()
    button("Ports (12)").click()
    with page.expect_download() as downloaded:
        button("Ports als CSV").click()
    ports = directory / "ports.csv"
    downloaded.value.save_as(ports)
    assert len(ports.read_text().splitlines())==13
    button("Wartung planen").click()
    button("Speichern").click()
    expect(button("Wartung bearbeiten")).to_be_visible()
    button("Wartung bearbeiten").click()
    button("Beenden").click()
    expect(button("Wartung planen")).to_be_visible()
    button("Verfügbarkeit").click()
    button("30 Tage").click()
    expect(page.locator(".heatmap").first.locator("span")).to_have_count(30)
    with page.expect_download() as downloaded:
        button("Bericht als CSV").click()
    report = directory / "report.csv"
    downloaded.value.save_as(report)
    assert len(report.read_text().splitlines()) == 10
    button("Einstellungen").click()
    page.get_by_role("checkbox",name="Topologie").uncheck()
    button("Übersicht").click()
    expect(page.locator(".mapcanvas")).to_have_count(0)
    page.reload()
    expect(page.locator(".graph")).to_be_visible()
    expect(page.locator(".mapcanvas")).to_have_count(0)
    label("Datenquelle").select_option("live")
    expect(page.get_by_text("Lokale und konfigurierte Ziele", exact=False)).to_be_visible()
    button("Flows").click()
    expect(page.get_by_text("Flow-Empfänger ist ausgeschaltet",exact=True)).to_be_visible()
    expect(page.locator(".ranking")).to_have_count(0)
    button("Ereignisse").click()
    expect(page.get_by_text("Keine Empfänger aktiv",exact=True)).to_be_visible()
    expect(page.locator(".journal tbody tr")).to_have_count(0)
    button("Geräte").click()
    button("Erkennung").click()
    expect(page.get_by_text("Noch keine Nachbarn gemeldet",exact=True)).to_be_visible()
    button("Geräte").click()
    button("Ziel hinzufügen").click()
    label("Name").fill("Testdienst")
    label("IP-Adresse oder DNS-Name").fill("127.0.0.1")
    page.get_by_role("combobox",name="Prüfung").select_option("http")
    label("Port").fill(str(port))
    button("Überwachung starten").click()
    page.locator(".devicebtn").filter(has_text="Testdienst").click()
    expect(page.get_by_text("204",exact=True)).to_be_visible(timeout=12000)
    button("Entfernen").click()
    button("Ziel entfernen").click()
    expect(page.locator(".devicebtn").filter(has_text="Testdienst")).to_have_count(0)
    assert not errors,errors
    page.close()


def main():
    with tempfile.TemporaryDirectory() as temp, sync_playwright() as pw:
        directory = Path(temp)
        server = ThreadingHTTPServer(("127.0.0.1",0), Health)
        threading.Thread(target=server.serve_forever,daemon=True).start()
        proc = subprocess.Popen([str(BIN),"-port","0","-data",temp],stdout=subprocess.PIPE,text=True)
        try:
            url = proc.stdout.readline().strip().split()[-1]
            browser = pw.chromium.launch(executable_path=shutil.which("chromium"))
            try:
                run(browser,url,directory,server.server_port)
            finally:
                browser.close()
        finally:
            proc.terminate()
            proc.wait(timeout=10)
            server.shutdown()
            server.server_close()
        print("UI workflows passed")


if __name__=="__main__":
    main()
