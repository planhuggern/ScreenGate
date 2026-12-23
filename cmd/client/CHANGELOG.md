# Endringslogg for Windows-klienten

## 2026.12.23.1

- Klienten lagrer driftslogger, Go-krasj og diagnostikk når klientløkken henger. Den sender loggene automatisk til foreldreoversikten når den får kontakt med serveren. Historikken beholdes i sju dager.

## 2026.12.22.1

- Klienten håndhever trekk fra dagens skjermtid også ved nettbrudd etter at den har mottatt justeringen. Dagens trekk utløper ved midnatt.

## 2026.12.21.1

- Morgensperren varer til kl. 08.30 hver dag, også i modusen Kun advarsel og ved nettbrudd etter at klienten har mottatt regelen.

## 2026.12.04.1

- Skjermtilgang sperres fram til kl. 08.30 lørdag og søndag, også i modusen Kun advarsel og ved nettbrudd etter at klienten har mottatt regelen.

## 2026.12.02.1

- Skjermtilgang sperres fram til kl. 15.00 mandag til fredag, også i modusen Kun advarsel og ved nettbrudd etter at klienten har mottatt regelen.

## 2026.11.25.1

- Nedtellingsvarsler og varselet når tiden går ut spiller en Windows-varsellyd. Klientloggen registrerer feil ved visning av varselvinduene.
- Varselvinduene vises øverst til høyre på hovedskjermen.
- Gjenværende skjermtid vises fast øverst til høyre og oppdateres hvert sekund. Nedtellingen har hvit, fet tekst i størrelse 24 med svart kantlinje og gjennomsiktig bakgrunn. Museklikk går gjennom nedtellingen.
