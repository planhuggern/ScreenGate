# ScreenGate

## Windows-klienten

- Når en endring påvirker den installerte Windows-klienten, oppdater `clientVersion` i `cmd/client/protocol.go`. Bruk formatet `ÅÅÅÅ.MM.DD.N`, og øk `N` hvis datoen allerede har en klientversjon.
- Før hver klientendring i `cmd/client/CHANGELOG.md` under den nye versjonen, med nyeste versjon øverst. Beskriv kort hva brukeren eller driften vil merke. Samle versjonsnummeret og endringsloggen med klientendringen i samme leveranse.

## Deploy pipeline

Push til `ai` kjører testene i [GitHub Actions](.github/workflows/deploy.yml). På `box` sjekker en cron-jobb hvert andre minutt om testen for siste commit på `ai` har bestått. [Deploy-skriptet](scripts/deploy-box.sh) bygger før det stopper containeren, oppretter containeren på nytt og sjekker `/healthz`. Ved mislykket oppstart prøver det å starte forrige Docker-image.

Utrullingen logger til `journalctl -t screengate-deploy` på `box`. Etter en mislykket oppstart hopper cron-jobben over samme commit. Fjern `.git/screengate-deployed.failed` i `~/ScreenGate` etter at årsaken er rettet hvis samme commit skal prøves igjen.

Manuell utrulling ved behov

1. Kjør `go test ./...`, commit endringene og push grenen `ai` til `origin`.
2. Koble til produksjonsserveren med `ssh box` og gå til `~/ScreenGate`. Kontroller at arbeidsmappen er ren og at grenen er `ai`.
3. Kjør følgende kommandoer i rekkefølge. Stopp ved feil før du går videre.

   ```sh
   git pull --ff-only origin ai
   docker compose build screengate
   docker compose stop screengate
   docker compose up -d --no-deps --force-recreate --wait --wait-timeout 60 screengate
   docker compose ps screengate
   ```

4. Bekreft at containeren har status `healthy` og at `/healthz` svarer med `{"status":"ok"}`.
