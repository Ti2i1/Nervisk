# SteadyNet 0.1 · Kurzanleitung

## Start

Das Archiv in ein eigenes Verzeichnis entpacken. Unter Windows `SteadyNet.exe` per Doppelklick starten. Die unsignierte Vorabversion setzt Microsoft Edge WebView2 voraus. Unter Debian 13 werden die Bibliotheken `libgtk-3-0t64` und `libwebkit2gtk-4.1-0` verwendet. Der Start erfolgt mit `./SteadyNet`.

Für Systeme ohne grafische Oberfläche läuft `./steadynetd` mit einem lokalen Webinterface. Windows verwendet `steadynetd.exe`. Die Adresse einschließlich Sitzungsschlüssel erscheint beim Start im Terminal. Auf einem entfernten Linux-System den Port über einen authentifizierten SSH-Tunnel zum eigenen Rechner weiterleiten. Den Schlüssel nicht in Screenshots, Tickets oder öffentliche Logs übernehmen. Mit `-port 0` wird ein freier Port gewählt.

Die Anwendung ist für den Betrieb durch einen lokalen Benutzer ausgelegt. Gerätekonfigurationen werden nicht verändert. Nur eigene oder ausdrücklich freigegebene Ziele eintragen. Alle Additionen im Demo-Netz betreffen ausschließlich die Simulation.

## Die ersten Messwerte

Das Demo-Netz enthält neun Geräte und 40 Ports an zwei Standorten. Es illustriert die Bedienung mit generierten Daten. Die Live-Ansicht liest die lokalen Schnittstellen automatisch und fragt ausschließlich zusätzlich konfigurierte Ziele ab. Ein leerer Graph bedeutet, dass im Zeitraum keine verwertbaren Differenzen vorliegen. Hardwaremodelle, Temperaturen und Übertragungsraten werden in der Live-Ansicht nur angezeigt, wenn sie die jeweilige Quelle liefert.

Unter **Geräte** ein Gerät auswählen und auf einen Port klicken. Im Graphen ein Intervall markieren oder eine feste Dauer wählen. Ein Klick auf Empfang oder Versand blendet die jeweilige Kurve aus. Die Schaltfläche **Ansicht pausieren** friert die Anzeige ein. Die Erfassung läuft weiter. Bei langen Zeiträumen werden die Kurven in Zeitabschnitte zusammengefasst. Die CSV enthält UTC-Zeit und Bit/s je Richtung und bis zu etwa 10.000 Zeitabschnitte.

Die Auslastung entspricht der höheren Richtung relativ zur Portgeschwindigkeit. Ein Grenzwert von 85 % löst ab 85 % aus. Die Entwarnung erfolgt unter 82 %. Ein bestätigter Alarm bleibt aktiv, bis die Bedingung behoben ist. Ein Wartungsfenster unterdrückt neue Alarme am betreffenden Gerät. Bereits offene Alarme bleiben sichtbar. Pro Gerät ist ein aktives oder geplantes Fenster vorgesehen.

Unter **Verfügbarkeit** sind stündliche, sechsstündliche oder tägliche Gruppen abrufbar. Die Zeitscheiben beginnen in UTC und werden lokal beschriftet. Die Quote zählt beantwortete Prüfungen. Sie ist keine vertraglich zugesicherte Zeitverfügbarkeit. Wartung, unbekannter Zustand und fehlende Messungen werden nicht als erfolgreich gewertet. Der lokale Host kann seinen eigenen Stromausfall nicht aufzeichnen.

## Ziele und Zugangsdaten

- **HTTP(S)** verwendet GET ohne Weiterleitung. 200 bis 399 gelten als erreichbarer Dienst. Abfrageparameter und Zugangsdaten in der Adresse sind nicht vorgesehen. Bei HTTPS werden die Zertifikate mit den vertrauenswürdigen Systemzertifikaten geprüft.
- **TCP** prüft nur den Verbindungsaufbau am gewählten Port.
- **ICMP** verwendet drei Echo-Anfragen je Messung. Die Betriebssystemberechtigungen für ICMP können die Messung einschränken.
- **SNMP** wird im Desktop über den Windows-Anmeldeinformationsmanager oder den Linux Secret Service eingerichtet. Für v3 gelten authPriv, SHA-256 und AES-128. Für v1 und v2c wird die Community im Netz unverschlüsselt übertragen. Nur lesende Berechtigungen vergeben. Bei gesperrtem Schlüsselbund werden keine Kennwörter als Ersatz im Klartext gespeichert.
- **Verbindungen** können bei der Einrichtung über *Verbunden mit* angegeben werden. Bei SNMP-Nachbarn versucht SteadyNet zusätzlich, LLDP-Systemnamen und CDP-Gerätekennungen mit eingetragenen Geräten abzugleichen. Unbekannte Nachbarn werden nicht eigenständig kontaktiert. Sie erscheinen, sofern gemeldet, in den Details.

Ein Import nimmt genau ein Ziel aus einer JSON-Datei entgegen. Vor dem Import die normale Instanz schließen. Mit `./steadynetd -import switch.json` wird das Ziel eingetragen und der Importprozess beendet. Ein Beispiel für eine Dokumentationsadresse steht unten. Die IP-Adresse muss an das eigene Netz angepasst werden.

```json
{
  "name": "Core-01",
  "site": "Standort A",
  "protocol": "snmp",
  "host": "192.0.2.10",
  "port": 161,
  "interval": 60,
  "version": "3",
  "user": "monitor",
  "profile": "CORE"
}
```

Das Beispiel erwartet im Prozess die Umgebungsvariablen `STEADYNET_CORE_AUTH` und `STEADYNET_CORE_PRIVACY`. Sie müssen sowohl beim Import als auch beim späteren Betrieb vorhanden sein. Für v2c wäre `STEADYNET_CORE_COMMUNITY` erforderlich. Ein Umgebungsprofil wird nur über den lokalen Dateiimport eingerichtet. Den Variableninhalt außerhalb des Projekts über die eigene Geheimnisverwaltung bereitstellen. Die JSON-Datei akzeptiert keine Passwortfelder.

## Flow-Analyse

**Flows** zeigt die zehn größten Quellen, Ziele und Transport-Zielports sowie die Protokollverteilung für 5, 15 oder 60 Empfangsminuten. Im Demo-Netz sind die Werte simuliert. Bei Live-Daten ist der passive UDP-Empfänger zunächst ausgeschaltet. Desktop und Dienst kennen dieselben Startparameter. Ein lokaler Test ist mit folgendem Aufruf möglich.

```sh
./SteadyNet -flows 127.0.0.1:2055 -exporters 127.0.0.1
```

Für den Einsatz im eigenen Management-Netz die lokale Adresse und den UDP-Port hinter `-flows` anpassen. Für IPv6 gilt die Schreibweise `[2001:db8::1]:2055`. Hinter `-exporters` stehen bis zu 64 einzelne Absender-IP-Adressen, getrennt durch Kommas. Die erlaubten Router oder Switches müssen bereits an diesen Port exportieren. UDP bietet weder Authentifizierung noch Verschlüsselung. Die IP-Filterung allein ist kein Schutz vor gefälschten Absendern. Nur in einem vertrauenswürdigen, per Firewall geschützten Management-Netz verwenden.

- NetFlow v5, NetFlow v9 und IPFIX über UDP werden anhand der gemeldeten Delta-Oktette gewertet. Für v9 und IPFIX sind Datenvorlagen mit Quelladresse, Zieladresse und Delta-Oktetten erforderlich. Vorlagen verfallen nach 30 Minuten ohne Aktualisierung. Nicht unterstützte Felder, absolute Zähler und herstellerspezifische Erweiterungen werden nicht ausgewertet.
- Bei sFlow v5 rechnet SteadyNet gesampelte IPv4-, IPv6- und unterstützte Ethernet-Kopfzeilen mit der angegebenen Samplingrate hoch. Das sind Schätzungen. Bei NetFlow/IPFIX übernimmt SteadyNet die gemeldeten Werte ohne zusätzliche Hochrechnung. Die Protokollansicht benennt IP-Protokolle, keine Anwendungen.
- Die letzte Minute läuft noch. Empfangszeiten sind keine exakten Übertragungszeiten. Bei mehreren Exportern können sich Beobachtungen überschneiden. Der Exporter-Filter trennt die Daten. CSV enthält die sichtbaren Ranglisten und Minutenwerte.
- SteadyNet speichert diese Summen nur im RAM. Nach einem Neustart ist der Verlauf leer. Pro Minute werden maximal 2.048 Kombinationen aus Absender, Format, Quell- und Zieladresse, Protokoll und Zielport gezählt. Der Empfänger nimmt bis zu 2.000 Datagramme pro Sekunde mit je maximal 9.216 Byte entgegen. Er meldet erkannte Verwerfungen. Verluste im Netz oder im Betriebssystem kann diese Anzeige nicht erkennen.

## Daten und Grenzen

Die SQLite-Datei `metrics.db` liegt unter Linux in `$XDG_CONFIG_HOME/SteadyNet` oder `~/.config/SteadyNet`, unter Windows in `%AppData%\SteadyNet`. Mit `-data <Verzeichnis>` kann eine eigene Datenablage gewählt werden. Für eine konsistente Dateisicherung beide Programme beenden und das Datenverzeichnis vollständig kopieren. Der Schlüsselbund ist separat zu sichern. Die Datenbank enthält interne Geräteinformationen und ist nicht selbst verschlüsselt. Lokale Dateiberechtigungen und Datenträgerverschlüsselung beachten.

Portmessungen werden bis zu sieben Tage aufbewahrt, abgeschlossene Alarme und stündliche Erreichbarkeit rund 90 Tage. Das Änderungsprotokoll bleibt lokal gespeichert. Die Historie zeigt die letzten 200 abgeschlossenen Alarme und alle aktiven Alarme. Es gibt eine Obergrenze von 256 konfigurierten Zielen, acht gleichzeitigen Prüfungen und 512 Schnittstellen pro SNMP-Ziel. Das sind Schutzgrenzen und keine Zusicherung über den Durchsatz. Ein Intervall von 30 bis 60 Sekunden ist für den ersten Test mit einem Switch sinnvoll.

Die Alpha ist für lokale Tests vorgesehen. Es gibt noch keine Mehrbenutzerverwaltung, keine Fernkonfiguration und keine Garantie für alle herstellerspezifischen MIBs. Ein physisches Gerät im eigenen Netz ist für die abschließende Prüfung notwendig.
