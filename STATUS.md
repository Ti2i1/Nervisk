# SteadyNet · Projektstand

Diese Datei und die Git-Historie sind die Übergabe zwischen Arbeitssitzungen. Vor dem Fortsetzen zuerst den aktuellen Arbeitsbaum prüfen. Änderungen anderer Mitwirkender erhalten.

## Entscheidungen

- Eigenständige Desktop-Anwendung mit Go, Svelte 5, TypeScript und Wails 2. Linux und Windows, später weitere Plattformen nach Bedarf.
- SQLite im WAL-Modus für lokale Installationen. Echte Messdaten und die Simulation sichtbar und technisch trennen.
- Nur explizit konfigurierte Ziele und lokale Schnittstellen überwachen. Keine automatischen Schreibzugriffe auf Geräte. Keine Zugangsdaten im Repository.
- Quellcode unter MIT. SteadyNet ist der Arbeitsname. Keine Zugehörigkeit zu ähnlich benannten Projekten.

## Arbeitsliste

- [x] Lokales Git-Projekt, Go- und Frontend-Abhängigkeiten
- [x] Zeitreihen, Zählerdifferenzen, Alarme und lokaler Kollektor
- [x] Simuliertes Netz mit Portdaten, Topologie und Geräteprofilen
- [x] Desktop, optionaler lokaler Dienst und Bedienoberfläche
- [x] SNMP und Dienstprüfungen für konfigurierte Ziele
- [ ] Tests, Ressourcenmessungen, Pakete, Dokumentation
- [ ] GitHub-Remote prüfen, Quellcode veröffentlichen, wenn verfügbar

Geprüft sind der native Linux-Start, die Bedienung über den lokalen Dienst, Persistenz, ein lokaler Testagent für SNMPv2c, HTTP-Fehler, TLS-Ablehnung und die Go-Race-Tests. Die GitHub-Integration darf bestehende Repositories beschreiben, aber kein Repository erstellen. Der neue Remote ist noch nicht verfügbar. Nächste Schritte sind zusätzliche Prüfungen, Datenaufbewahrung und Installationspakete.
