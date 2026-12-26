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
- [x] LLDP- und CDP-Nachbarliste, getrennte Konfliktansicht und CSV-Exporte für Inventar und Ports
- [x] Tests, erste Pakete und Betriebsanleitung
- [x] NetFlow v5/v9, IPFIX und sFlow v5 mit Top Talkers, Filterung und CSV
- [ ] Ressourcen- und Langzeittests an größeren Installationen
- [x] Syslog, SNMPv1/v2c-Traps und wiederholte Meldungen im Ereignisprotokoll
- [ ] Benachrichtigungen, SNMPv3-Traps und Eskalation
- [x] Sensorprofile für Standards und Cisco, optische Messwerte, PoE und Hardwarezustände mit Verlauf
- [ ] Abgleich mit physischen Geräten und zusätzliche Herstellerprofile
- [ ] Versionsvergleich für Konfigurationen und gesicherte Geräteverwaltung
- [ ] GitHub-Remote prüfen, Quellcode veröffentlichen, wenn verfügbar

## Überprüfung

Die native Linux-Oberfläche unter x64, der Dienst unter Linux x64 und unter ARM64-Emulation sowie die Oberfläche im lokalen Browser wurden ausgeführt. Die Windows-Programme und die Desktop-Variante für Linux ARM64 wurden querkompiliert. Tests mit physischer Netzwerkhardware, Windows und echten ARM-Platinen bleiben offen.

Die erste Testreihe umfasst Persistenz, lokale SNMPv2c- und HTTP-Testdienste, TLS-Ablehnung, die vier Flow-Formate mit synthetischen Telegrammen, echte UDP-Übermittlung auf Loopback und Go-Race-Tests. Auf dem Linux-Testsystem zeigten die Desktop-App und die beiden WebKit-Prozesse in einer Momentaufnahme rund 259 MiB PSS. Das war die Übersicht mit neun Demo-Geräten und 40 Ports. Daraus lässt sich keine garantierte Obergrenze ableiten.

Das GitHub-Ziel ist `Ti2i1/SteadyNet`. Zum Zeitpunkt der ersten Pakete hatte der GitHub-Zugang keine Berechtigung zur Repository-Erstellung. Vor einer Veröffentlichung den tatsächlichen Remote-Stand prüfen.
