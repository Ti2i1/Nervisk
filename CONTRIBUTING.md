# An SteadyNet mitarbeiten

Jede Änderung erhält einen eigenen Branch und einen klar begrenzten Testfall. Änderungen an Schnittstellen werden gemeinsam mit dem Go-Typ, dem Desktop-Adapter, dem HTTP-Adapter und den TypeScript-Typen eingereicht. Die Arbeitsliste in STATUS.md dient als Übergabe. Offene Punkte und konkrete Prüfergebnisse gehören in die Beschreibung des Pull Requests.

- Go-Code mit `gofmt` formatieren. `go test -race ./...` und `go vet ./...` nach dem UI-Build ausführen.
- Im Frontend `npm run check` und `npm run build` ausführen. `tests/ui.py` prüft die wichtigsten Bedienabläufe ohne externe Ziele.
- Netzwerkprotokolle ausschließlich gegen lokale oder ausdrücklich freigegebene Geräte testen. Testdaten verwenden Dokumentationsnetze oder Loopback. Keine privaten Mitschnitte, Zugangsdaten oder Betriebsdaten einchecken.
- Für jede Datenbankänderung eine Migration sowie Neustart- und Kompatibilitätstests ergänzen.
- Simulierte und gemessene Daten getrennt halten. Lücken, Zählerrücksetzungen und unbekannte Zustände dürfen keine fiktiven Werte erzeugen.

Für parallele Beiträge eignen sich getrennte Pakete unter `internal/collector`, `internal/storage` und `frontend/src`. Keine unbeaufsichtigten Änderungen an Gerätefirmware, Berechtigungen oder geschützten Branches. Veröffentlichungen erfordern einen erfolgreichen Build und einen nachvollziehbaren Review.
