# ScreenGate

## Windows-klienten

- Når en endring påvirker den installerte Windows-klienten, oppdater `clientVersion` i `cmd/client/protocol.go`. Bruk formatet `ÅÅÅÅ.MM.DD.N`, og øk `N` hvis datoen allerede har en klientversjon.
- Før hver klientendring i `cmd/client/CHANGELOG.md` under den nye versjonen, med nyeste versjon øverst. Beskriv kort hva brukeren eller driften vil merke. Samle versjonsnummeret og endringsloggen med klientendringen i samme leveranse.

## Deploy pipeline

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
