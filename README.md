# SteadyNet

SteadyNet ist eine freie Desktop-Anwendung zur Netzwerküberwachung für Linux und Windows. Sie verbindet Port-Traffic, Geräteinventar, Topologie, Alarme und Verfügbarkeitsberichte in einer lokal laufenden Anwendung. Die Version 0.1 ist eine Alpha.

![SteadyNet unter Linux mit ausdrücklich simulierten Portdaten](docs/overview.png)

## In zwei Minuten ausprobieren

1. Das Paket der eigenen Plattform entpacken und **SteadyNet** starten. Windows benötigt die WebView2 Runtime. Unter Debian 13 werden GTK 3 und WebKitGTK 4.1 benötigt.
2. Im **Demo-Netz** einen Port wählen. Mit der Maus einen Bereich in der Kurve markieren, dann in der Traffic-Analyse den Vorzeitraum einblenden oder die Werte als CSV speichern.
3. Über die Auswahl oben rechts ins **Live-Netz** wechseln. SteadyNet liest die lokalen Schnittstellen. Die erste Rate kommt nach zwei Zählerständen, üblicherweise nach fünf Sekunden.
4. Über **Geräte → Ziel hinzufügen** einen einzelnen verwalteten Host oder Dienst eintragen. SNMPv3 mit einem schreibgeschützten Benutzer ist die bevorzugte Methode für Netzwerkgeräte.
5. Mit **Strg+K** nach einem Gerät oder Port suchen. In den Gerätedetails können Grenzwerte und Wartungsfenster geändert werden.

Die Desktop-Anwendung öffnet keinen HTTP-Server. `steadynetd` ist die separate Alternative für die lokale Browser-Oberfläche und bindet ausschließlich an IPv4-Loopback. Das Terminal zeigt den vollständigen Link mit einem zufälligen Sitzungsschlüssel. Den Link wie ein Passwort behandeln. Beide Varianten verwenden dieselbe lokale Datenbank und sollten für getrennte Instanzen verschiedene `-data`-Verzeichnisse erhalten.

## Enthalten

- Schnittstellen des lokalen Hosts, IPv4 und IPv6, TCP-Verbindungsprüfungen, ICMP-Echo und HTTP(S) mit Zertifikatsprüfung.
- SNMP v1, v2c und v3 mit SHA-256 und AES-128. IF-MIB, erweiterte Portzähler, ausgewählte ENTITY-MIB-Felder sowie Nachbarerkennung über LLDP und Cisco CDP. Neue und mehrdeutige Einträge erscheinen unter **Erkennung**. Geräte, Ports und Nachbarn lassen sich gefiltert als CSV exportieren.
- CPU und Speicher, Duplex und FCS-Fehler, PoE-Leistung, Temperaturen und Netzteilstatus bei entsprechenden MIBs. Sieben Tage Sensorverlauf mit Minima, Maxima und Mittelwerten.
- Diagramme pro Port mit getrennter Empfangs- und Senderate, Zeitfenstern, Zoom, Vergleich und CSV. Unbekannte Raten werden nicht als 0 gespeichert.
- Passiver UDP-Empfänger für NetFlow v5/v9, IPFIX und sFlow v5 mit Top Talkers, Zielports, Protokollverteilung, Exporter-Filter und CSV. [Ansicht mit Demo-Daten](docs/flows.png)
- Ereignisprotokoll mit optionalem Syslog- und SNMP-Trap-Empfang, Korrelation über eindeutige Quelladressen, Suche, Schweregradfiltern und CSV.
- Quittierbare Alarme mit automatischer Entwarnung, Wartungsfenster, lokales Änderungsprotokoll und Verfügbarkeitsberichte.
- Anpassbare Übersicht, verschiebbare Netzwerkkarte, helles und dunkles Design. Die Demonstration erzeugt keine Netzwerkabfragen an die simulierten Standorte.

Details zu Betrieb und Einschränkungen stehen in der [Kurzanleitung](docs/QUICKSTART.md). Die [Arbeitsliste](STATUS.md) kennzeichnet noch ausstehende Enterprise-Funktionen. SteadyNet ist ein unabhängiges Projekt. Der Name ist ein Arbeitsname.

## Aus dem Quellcode bauen

Benötigt werden Go 1.26 oder neuer, Node.js 24 und npm. Das Frontend muss zuerst gebaut werden, damit Go die statischen Dateien einbetten kann. Wails wird als Go-Modul eingebunden. Für den Desktop-Build unter Linux werden GCC, pkg-config, GTK 3 und WebKitGTK 4.1 mit Entwicklungsdateien benötigt.

```sh
# Debian 13, nur für den Bau der nativen Linux-Oberfläche
sudo apt install build-essential pkg-config libgtk-3-dev libwebkit2gtk-4.1-dev
make setup ui
make check test
make service
make linux
./bin/SteadyNet
```

Ein Windows-Build mit Go und PowerShell funktioniert aus dem Projektstamm.

```powershell
npm --prefix frontend ci
npm --prefix frontend run build
go run github.com/tc-hib/go-winres@v0.3.3 make --in packaging/winres.json --arch amd64,arm64
go build -trimpath -tags desktop,production -ldflags "-s -w -H windowsgui" -o bin/SteadyNet.exe .
go build -trimpath -ldflags "-s -w" -o bin/steadynetd.exe ./cmd/steadynetd
```

Unter Linux baut `make windows ARCH=amd64` oder `make windows ARCH=arm64` beide Windows-Programme. Auf einem Linux-ARM64-Rechner kann `make linux` nativ verwendet werden. Für den Dienst reicht nach dem UI-Build `CGO_ENABLED=0 GOOS=linux GOARCH=arm64 go build -o bin/steadynetd-arm64 ./cmd/steadynetd`.

## Tests

```sh
go test ./internal/...                 # unabhängig vom Frontend
go test -race ./...                    # nach dem UI-Build
npm --prefix frontend run check
python3 -m pip install playwright       # in einer virtuellen Umgebung
python3 -m playwright install chromium # falls kein Chromium installiert ist
make e2e
```

Die Protokolltests verwenden Loopback-Testdienste. Für einen Beitrag bitte die [Entwicklungshinweise](CONTRIBUTING.md) lesen. Das Projekt steht unter der [MIT-Lizenz](LICENSE).
