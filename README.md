# ScreenGate

ScreenGate styrer skjermtid på Windows-PC-er fra en liten Go-server hjemme. Foreldreoversikten samler brukere, dagsgrenser, ukeplan, ekstratid og tilkoblede enheter. Serveren lagrer data lokalt i SQLite.

## Dette er på plass

- Felles dagskvote per bruker på tvers av PC-er.
- Egen kvote og tillatt tidsrom for hver ukedag, inkludert tidsrom over midnatt og skjermfrie dager.
- Pause og gjenåpning, samt bonusminutter som utløper ved lokal midnatt.
- Mobiltilpasset norsk kontrollpanel med gjenværende tid, enhetsstatus, syvdagershistorikk, CSV og endringslogg.
- Søylediagram per bruker med minutter brukt hver time i dag, inkludert timer uten aktivitet. Beregningen tar en eksplisitt dato, slik at visningen kan utvides til historiske dager. Timeskifter, lokal midnatt og sommer-/vintertid følger samme tidsgrunnlag som dagsforbruket.
- Innlogging for administrasjonen, beskyttede skjemaer og separate, tilbakekallbare enhetsnøkler.
- Engangskoder for tilkobling av Windows-brukere. Nye brukere starter med én time per dag.
- Varsler på Windows før tiden er brukt opp, og lokal låsing når tillatelsen utløper.
- Varig klienttilstand og idempotente rapporter: omstart og tapte svar skal ikke gi ny kvote eller dobbelttelle aktivitet.
- Lokal restkvote og ukeplan ved nettbrudd, ny dagskvote ved midnatt og bekreftet avstemming i klient 2026.10.28.3; se [status for regelendringene](docs/STEP_4.md).
- Windows-avlesingsfeil med kall, tidspunkt og tilgjengelig feilkode i lokal logg og offentlig overvåking fra klient 2026.10.28.4. Dagens reserveverdier for telling og låsing er beholdt.
- Konsistent SQLite-sikkerhetskopi som kan lastes ned fra foreldreoversikten.

Forsiden viser ingen navn eller aktivitetsdata. Registrering av programmer er avslått som standard. Serveren lagrer ikke programnavn, vindustitler, innhold eller nettleserhistorikk.

## Start med Docker

1. Kopier `.env.example` til `.env`.
2. Sett et eget `ADMIN_PASSWORD` på minst 12 tegn.
3. Kjør:

```sh
docker compose up --build -d
```

Åpne **http://localhost:8081/admin** og logg inn som `admin` med passordet ditt.

Standardoppsettet lytter bare på denne maskinen. For PC-er på hjemmenettet må `SCREENGATE_BIND` i `.env` settes til serverens LAN-adresse, eller `0.0.0.0`. Klientene trenger nettverkstilgang til serverporten. Bruk HTTPS via en reverse proxy før du sender passord eller enhetsnøkler over et nettverk du ikke stoler på.

Databasen lagres i Docker-volumet `screengate-data`. Containeren kjører som en vanlig bruker, har skrivebeskyttet rotfilsystem og har en helsesjekk. Før oppstart retter engangscontaineren `data-permissions` automatisk eierskapet til datamappen og eksisterende SQLite-filer.

**Oppgradering fra den gamle utgaven:** Ta sikkerhetskopi først. Den nye serveren krever administratorpassord og klientene må oppdateres og kobles til med engangskode. Eldre root-eide datavolumer håndteres automatisk ved vanlig Compose-oppstart. Se [drift og oppgradering](docs/OPERATIONS.md).

## Koble til en Windows-PC

I foreldreoversikten kan du velge **Blokker** eller **Kun advarsel** per bruker under **Grenser og ukeplan → Når skjermtiden er ute**. Blokker er standard. Kun advarsel viser den vedvarende røde beskjeden «Tiden er ute. Slå av PC-en nå.» uten å låse Windows, også ved pause og utenfor ukeplanen. Tidsmåling og rapportering fortsetter etter at kvoten er brukt opp. Beskjeden fjernes når reglene tillater bruk igjen.

Valget gjelder ved neste klientrapport og lagres for nettbrudd og omstart. Både serveren og Windows-klienten må oppdateres for å bruke denne funksjonen; eldre klienter fortsetter å låse. Installasjonens testmodus hindrer fortsatt låsing selv om foreldreoversikten er satt til Blokker. Før klienten har mottatt eller gjenopprettet regler med Kun advarsel, gjelder vanlig oppstartshåndtering.

1. Skriv inn ScreenGate-brukernavnet under **Enheter og tilkobling** i foreldreoversikten.
2. Klikk **Last ned installasjon**. Serveren lager en engangskode og laster ned `install.ps1` med serveradresse og kode ferdig utfylt.
3. På Windows-PC-en: åpne PowerShell som administrator og kjør:

```powershell
powershell -ExecutionPolicy Bypass -File .\install.ps1
```

Veiviseren spør etter Windows-brukeren som skal styres og ønsket låsemodus. Koblingskoden trenger ikke tastes inn eller sendes som argument. Et generisk skript uten inkludert kode spør etter kode hvis det ikke finnes en eksisterende paring. Installasjonen aktiverer også automatisk klientoppdatering hver time.

Har PC-en allerede ScreenGate, kan automatisk oppdatering aktiveres uten ny installasjon eller paring. Oppdater serveren, last ned den nye `install.ps1` fra serveren og kjør én gang som administrator:

```powershell
.\install.ps1 -UpdatesOnly
```

Dette beholder eksisterende brukere og låsemodus. Første oppdateringssjekk starter etter omtrent to minutter. Deretter henter PC-en nye klientfiler fra serveren automatisk når du oppdaterer serveren. Se [driftsdokumentasjonen](docs/OPERATIONS.md#automatiske-klientoppdateringer).

Du kan også oppgi alt eksplisitt:

```powershell
.\install.ps1 -ServerUrl "https://screengate.example/heartbeat" -User "PC\barn" -EnrollmentCode "KODEN-FRA-FORELDREOVERSIKTEN"
```

Koden i filen varer i 15 minutter og kan brukes én gang. Last ned en ny installasjonsfil hvis koden er brukt eller utløpt. En ny nedlasting erstatter tidligere ubrukt kode for samme bruker. Navnet du valgte i foreldreoversikten bestemmer hvilken kvote enheten deler; Windows-kontonavnet trenger ikke være identisk. Last ned en egen fil for hver enhet. Bruk samme ScreenGate-navn på flere PC-er når de skal dele dagskvote.

Installasjonen kontrollerer nedlastingens SHA-256, lagrer konfigurasjonen med begrensede Windows-rettigheter og oppretter én oppstartsoppgave per Windows-bruker. Oppgradering uten ny kode beholder eksisterende tilkobling. `-SkipStart` utsetter oppstart til neste innlogging.

Klienten installeres som standard i **testmodus uten låsing**, også etter omstart. Paring og tidsregistrering fungerer normalt og bruker av kvoten på serveren. Loggen viser `test_mode=true`, `heartbeat_ok=true` ved mottatte svar og `would_lock=true` når klienten ville ha låst. Du kan teste oppbrukt kvote og nettbrudd uten at denne klienten låser Windows.

Installasjonsfilen fra nettsiden har serveradressen ferdig utfylt fra nedlastingsadressen. En fil hentet direkte fra kildekoden spør fortsatt om adresse; `-ServerUrl` kan overstyre den utfylte adressen. Bak en HTTPS-proxy brukes en samsvarende `SCREENGATE_TRUSTED_ORIGINS` til å velge offentlig HTTPS-adresse; proxyen må bevare Host.

Installasjonsveiviseren spør om modus: velg **1 – Testmodus** (eller trykk Enter) for tidsregistrering uten låsing, eller **2 – Aktiver låsing** for faktisk låsing. Når testen fungerer, kan du laste ned en ny installasjon og velge 2. Menyen vises også ved oppgradering, med testmodus som standard. Ved manuell klientstart er låsing av som standard; `-test-mode` overstyrer også en konfigurasjon med låsing aktivert. Gamle konfigurasjoner uten `enable_locking` starter i testmodus.

Serveren må bygges og startes på nytt før det oppdaterte installasjonsskriptet lastes ned (med Docker Compose: `docker compose up --build -d`). Bruk det nye skriptet; gamle skript har ikke beskyttelsen. Det nye skriptet gir klienten et eksplisitt modusflagg, slik at eldre klienter uten støtte avslutter i stedet for å ignorere testmodus.

Fra klientversjon **2026.12.23.1** lagres driftslogger, Go-krasj og diagnostikk for heng i **%LOCALAPPDATA%\ScreenGate\diagnostics**. De siste sju dagene sendes automatisk når klienten har kontakt med serveren. Loggene kan lastes ned per enhet i den innloggede foreldreoversikten. Tidlige oppstartsfeil logges fortsatt i **%LOCALAPPDATA%\ScreenGate\client.log**. Konfigurasjonen ligger i **C:\ProgramData\ScreenGate\<Windows-SID>\client.json**.

### Avinstallering

Last ned `/downloads/uninstall.ps1` fra serveren, og kjør som administrator:

```powershell
.\uninstall.ps1 -User "PC\barn"
```

Dette fjerner oppgaven og enhetsnøkkelen for akkurat denne Windows-brukeren. Andre brukeres installasjoner, den delte programfilen og lokale logger blir beholdt. Trekk også tilbake enheten med **Koble fra** i foreldreoversikten. Tilbakekalling alene avinstallerer ikke klienten og vil føre til at den nekter videre skjermtilgang.

## Åpen heartbeat-overvåking

Åpne **`/monitor`**, eller følg lenken fra forsiden eller foreldreoversikten. Siden krever ikke innlogging og oppdateres hvert tiende sekund. Den viser anonym enhetsstatus og de 100 siste heartbeat-forespørslene fra autentiserte enheter, inkludert duplikater og avviste rapporter. Enhetsfilteret viser rapporter blant disse 100. Loggen lagres i SQLite og beholdes ved serveromstart; den starter når denne serverversjonen tas i bruk.

Detaljene inkluderer mottakstid, opphold siden forrige rapport, øktstatus, klientversjon, eventuelle rapporterte aktivitetssekunder, faktisk belastning, kvote, gjenværende tid, serverens beslutning, tillatelsens varighet og HTTP-status. Manglende verdier vises som `—`, ikke null. Nyere klienter sender ikke egne aktivitetssekunder; serveren beregner belastningen fra rapportintervallene.

Enheter får faste aliaser som «Enhet 1». Under **Enheter og tilkobling** i den innloggede foreldreoversikten vises hvilken enhet aliaset tilhører, med lenke til overvåkingen. Den åpne siden viser ikke navn, maskinnavn, nøkler, IP-adresser eller programnavn. Sletting av en bruker fjerner også tilhørende overvåkingsdata.

Gult markerer mulige avvik, avviste rapporter og rapportopphold over 63 sekunder. En PC som er avslått eller sover kan også slutte å rapportere. Serveren kan ikke alene fastslå om manglende rapporter skyldes nettbrudd, krasj eller at klienten er avsluttet. Overvåkingen endrer ikke klientens telling eller låsing.

## Hvordan tiden beregnes

Klienten måler lokal bruk av en ulåst Windows-økt. En bekreftet låst økt og søvn bruker ikke lokal kvote. Video og annen passiv skjermbruk teller også. `-idle-timeout 5m` gjelder valgfri programsporing; ulåst tid teller fortsatt mot kvoten.

Klienten rapporterer omtrent hvert 30. sekund og ved endring av øktstatus. Fra klientversjon `2026.10.28.2` sender den målte bruksintervaller og restkvote, som serveren bekrefter før klienten godtar den nye kvoten. Intervallene belastes bare én gang, også ved tapte svar eller endret låsestatus. Serveren legger ikke også til tid fra mottaksintervallene for disse klientene.

Tiden summeres per bruker. **Samtidig bruk av to PC-er bruker dobbelt så mange kvotesekunder.** Eldre klienter uten bekreftet lokal rapportering beholder beregningen fra serverens mottakstidspunkter: høyst 63 sekunder mellom rapportene, med ulåst status ved forrige rapport.

Dagsgrensen på serveren følger `SCREENGATE_TIMEZONE`, som er `Europe/Oslo` som standard. Midnatt og overgangen mellom sommer- og vintertid håndteres etter den valgte tidssonen. Forsinkede bruksintervaller fra nye klienter registreres på datoen og timen de gjelder. Bruk som ennå ikke er bekreftet av serveren, fortsetter å redusere lokal restkvote mens klienten avstemmer.

### Regler og prioritet

1. **Pause** stenger tilgangen til du åpner igjen.
2. **Skjermfri dag / tillatt tidsrom** bestemmer om skjermen kan brukes nå.
3. **Dagsgrense + dagens ekstratid** bestemmer hvor mye tid som gjenstår.

En dagsgrense på `0` betyr ubegrenset kvote; pause og tidsplan gjelder likevel. Ekstratid omgår aldri pause eller tidsplan. Dager uten egen regel arver den vanlige dagsgrensen og tillater bruk hele døgnet.

Et tidsrom som `20:00–02:00` starter på den valgte ukedagen og fortsetter neste natt. En eksplisitt skjermfri dag stenger også for en slik videreføring. Kvoten og bonusen nullstilles ved kalenderdagens midnatt.

Endringer når en tilkoblet klient ved neste rapport, vanligvis innen 30 sekunder. Fra klientversjon **2026.10.28.1** videreføres siste gyldige restkvote ved nettbrudd: ulåst bruk trekkes lokalt, og oppbrukt kvote eller en allerede kjent stengetid fører til låseforsøk i låsemodus. Den tidligere 90-sekundersfristen stenger ikke alene. Omstart fyller ikke opp kvoten, og uten tidligere gyldig beslutning holdes tilgangen stengt. Fra **2026.10.28.2** avstemmes også forbruket ved gjenoppkobling. Fra **2026.10.28.3** lagres ukeplanen: tidsvinduer kan åpne igjen uten nett, og ved midnatt starter riktig dagskvote uten gårsdagens bonus. Pause videreføres. Dette krever et gyldig svar med ukeplan fra den oppdaterte serveren; se [status og begrensninger](docs/STEP_4.md).

## Hva håndhevingen beskytter mot

Dette er en klient som starter i brukerens Windows-økt, ikke en Windows-tjeneste med egen privilegert håndheving. Bruk en standardkonto for den styrte brukeren og behold administratorkontoen hos en foresatt.

En teknisk kyndig bruker som stopper prosessen eller lager en egen klient, kan omgå denne modellen. Lokal tilstand er signert for å oppdage ødelagte eller endrede filer, men enhetsnøkkelen må kunne leses av den kjørende klienten. Signeringen er derfor ikke en sikkerhetsgrense mot kontoeieren. Serveren beskytter administrasjon og andre brukeres identitet; den kan ikke bevise at en kompromittert PC rapporterer sann aktivitet.

Sterkere manipulasjonsvern krever en separat Windows-tjeneste og kontopolicyer. Den installeres ikke automatisk av denne utgaven.

## Lokal utvikling

For å følge klientkoden, start med [Slik leser du Windows-klienten](docs/CLIENT_FLOW.md). Den beskriver hovedløpet og hvilke filer som har ansvar for rapportering, telling, lagring og låsing.

For overvåkingskoden på serveren, se [Fra heartbeat til overvåkingssiden](docs/MONITOR_FLOW.md). Den skiller mottak, databaselagring og visning.

Go 1.25 eller nyere:

```powershell
$env:ADMIN_PASSWORD = (Get-Credential -UserName admin -Message 'ScreenGate-passord, minst 12 tegn').GetNetworkCredential().Password
$env:DATABASE_PATH = 'screengate.db'
go run .
```

Serveren lytter på `:8080` ved lokal kjøring. For å bygge Windows-klienten uten konsollvindu:

```powershell
go build -ldflags "-H=windowsgui" -o screengate-client.exe ./cmd/client
```

Klienten kan startes med `-config` og filen fra installasjonen. `-server`, `-user`, `-device-id` og `-token-file` finnes for kontrollert feilsøking. Ikke kjør den på en foreldre- eller utviklerkonto ved et uhell: den kan låse økten når kvoten eller tillatelsen utløper.

### Verifisering

```sh
go test ./...
go test -race ./...
go vet ./...
docker build -t screengate:local .
```

Testene dekker blant annet innlogging, CSRF, tilkobling og tilbakekalling, kvoter, ukedager, midnatt, sommertid, bonus, samtidige rapporter, offline-omstart og sikkerhetskopi.

Oppgradering fra et root-eid Docker-volum kan testes isolert på Windows:

```powershell
docker build -t screengate:verification .
powershell -NoProfile -ExecutionPolicy Bypass -File scripts/container-upgrade-smoke.ps1
```

Testen bruker egne midlertidige containere og et eget volum. Den kontrollerer bevarte kvoter, eierskap, gjentatt oppstart og avvisning av symbolske lenker, og rydder opp testressursene etterpå.

Det finnes også en valgfri nettlesertest med Node 22+ og Playwright:

```sh
node scripts/browser-smoke.cjs
```

Bygg først serveren til `.artifacts/screengate.exe` på Windows, eller `.artifacts/screengate` på Linux. Testen lager sin egen database, kjører hele flyten for tilkobling, pause og ekstratid og tar skjermbilder av skrivebords- og mobilvisning. Den starter **aldri Windows-klienten**.

## Konfigurasjon og API

Se [driftsveiledningen](docs/OPERATIONS.md) og [API-kontrakten](docs/API.md). Databasen migreres automatisk ved oppstart. Ingen ekstern skytjeneste er nødvendig.
