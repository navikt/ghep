# Ghep event pusher

Ghep er en Github App som pusher Github events for teams til Slack.
Det som skiller Ghep fra en haug av andre lignende tjenester er at den automagisk henter repoer basert på Github _teamet_ ditt, og pusher forskjellige events til forskjellige kanaler!

## Hvordan ser det ut?

### Commits

Commits er kanskje den mest aktive hendelsen for et team.
For hver `push` blir det sendt en hendelse som blir postet til Slack.
Ghep vil prøve å lenke til `Co-Authors` så godt som mulig.

Hvis en `push` trigger en workflow så vil Ghep reacte på commits basert på reisen til workflowen.

👀 - når en jobb har blitt satt i kø  
⏳ - når den kjører  
✅ - fullført vellykket  
❌ - fullført feilet  
🅿️ - fullført kansellert  

![Commits posted to Slack](images/commits.png)

### Issues og pull requests

Issues og pull requests blir behandlet nesten likt, og ser like ut når de havner i Slack.
`merged` og `deleted` hendelser vil bli posted i Slack-tråden til et issue eller pull requests.
Dette gjør det enkelt for dere å følge med på hva som skjer.

Når noen lager en review av en pull request vil Ghep reacte på pull request meldingen din basert på tilbakemeldingen.
Siste review vil overskrive tidligere reviews.

🚀 - når noen godkjenner pull requesten  
🔁 - når noen ber om endringer  

Hvis en pull request trigger en workflow så vil Ghep reacte på Slack-meldingen for pull requesten basert på reisen til workflowen.

👀 - når en jobb har blitt satt i kø  
⏳ - når den kjører  
✅ - fullført vellykket  
❌ - fullført feilet  
🅿️ - fullført kansellert  

![A issue posted to Slack](images/issue.png)

![A pull request posted to Slack](images/pull-request.png)

We also support a minimalist version of pull request without body.

![A pull request posted to Slack without body](images/pull-request-minimalist.png)

### Workflows

Workflows som er vellykket er ikke så interessant, derfor er det kun workflows som feiler som blir postet til Slack.

![A failed workflow will be posted to Slack](images/failed-workflow.png)

### Releases

Sender releases til en egen kanal, `draft`, `prerelease`, og `releases` blir sendt ut.

![A release posted to Slack](images/release.png)

### Security

Sender code scanning, secret scanning, Dependabot, og security advisory til egen kanal.
Noen av disse hendelsene kan man filtrere på alvorlighetsgrad.

![A secret scanning alert posted to Slack](images/secret-scanning.png)

## Ta den i bruk

Alt du trenger å gjøre er å redigere [`.nais/teams.yaml`](https://github.com/navikt/ghep/blob/main/.nais/teams.yaml) og legge til ditt team og deres kanaler.

``` yaml
teams:
  nada:
   commits: "#nada-commits"
   issues: "#nada-issues"
   pulls: "#nada-pull-requests"
   workflows: "#nada-ci"
   releases: "#nada-releases"
   security: "#nada-security"
```

PS: Hvis kanalene dine er private må du selv invitere @ghep inn i hver kanal.

Alle kanalfelter (`commits`, `sources[].channel`, `pr-digest.channel`, osv.) godtar tre former: `#kanalnavn`, `kanalnavn`, og kanal-ID (`C06HK9752KA`).
Kanal-ID anbefales for private kanaler, siden navneoppslag bare fungerer for kanaler @ghep allerede har blitt med i.
Hvis du bruker kanal-ID så slipper du også å huske å oppdatere Ghep hvis dere endrer navn på en kanal.
Du finner kanal-IDen ved å trykke på navnet til kanalen, og så nederst i kanalens "Om/About" i Slack.

### Sources

Du kan også bruke `sources` for å sende samme hendelsestype til flere kanaler med forskjellig konfigurasjon.
For eksempel kan du sende pull requests fra bots til én kanal og resten til en annen.

``` yaml
teams:
  nada:
    sources:
      - source: pulls
        channel: "#nada-pull-requests"
        config:
          pulls:
            ignoreBots: true
      - source: pulls
        channel: "#nada-bot-prs"
        config:
          pulls:
            onlyBots: true
      - source: commits
        channel: "#nada-commits"
      - source: commits
        channel: "#nada-commits-develop"
        config:
          branches:
            - develop
      - source: workflows
        channel: "#nada-ci"
        config:
          branches:
            - main
      - source: releases
        channel: "#nada-releases"
      - source: issues
        channel: "#nada-issues"
      - source: security
        channel: "#nada-security"
        config:
          security:
            severityFilter: "high"
```

Gyldige source-typer er: `commits`, `pulls`, `issues`, `workflows`, `releases`, `security`.

Du kan kombinere det gamle formatet med `sources`. Flate kanaler (f.eks. `commits: "#kanal"`) blir alltid inkludert, og eksplisitte `sources` legges til i tillegg.

``` yaml
teams:
  nada:
    commits: "#nada-commits"
    pulls: "#nada-pull-requests"
    sources:
      - source: pulls
        channel: "#nada-bot-prs"
        config:
          pulls:
            onlyBots: true
```

I eksempelet over vil pull requests sendes til _både_ `#nada-pull-requests` (fra flat config) og `#nada-bot-prs` (fra sources).

### Konfigurering

Vi har også støtte for litt konfigurering.
Dette legges under `teamnavn.config` for globale innstillinger, eller per source under `sources[].config`.
Foreløpig er det tillat med blanding av gammel type konfigurasjon, og per source.
Overtid kommer konfigurasjon som kan brukes av flere sources bli flyttet.

#### Team configuration

Globale innstillinger som gjelder for alle sources:

``` yaml
teams:
  team:
    config:
      ignoreRepositories:
        - repoA
        - repoB
      ignoreForks: true
      silenceDependabot: "always"
      externalContributorsChannel: "#channel"
      pingSlackUsers: true
```

- `ignoreRepositories` - En liste med repositories man ikke ønsker hendelser fra
- `ignoreForks` - Hvis `true` blir forks utelatt fra teamets repo-liste, og du får verken hendelser eller digest-oppføringer fra dem.
- `silenceDependabot` - Hvis denne blir satt til `always` så ignorer man alle hendelser fra Dependabot
- `externalContributorsChannel` - Issues og pull requests fra brukere som ikke er i teamet ditt vil havne i en egen kanal
- `pingSlackUsers`- Pinger Slack-brukere som er tildelt issues eller pull requests

Vil du ha én felles kanal for eksterne bidragsytere uavhengig av team, kan du sette `external-contributors` på toppnivå i config-filen (ved siden av `security-advisories`):

``` yaml
external-contributors:
  channel: "#github-eksterne-bidragsytere"
```

Kanalen får også en melding hver gang en ekstern bidragsyter blir lagt til på et repository, slik at dere kan følge med på hvem som får tilgang.

#### Source configuration

Dette er konfigurasjon som settes per source:

``` yaml
teams:
  team:
    sources:
      - source: commits
        channel: "#channel"
        config:
          branches:
            - develop
            - staging
      - source: pulls
        channel: "#channel-prs-main"
        config:
          branches:
            - main
```

- `branches` - Få *kun* hendelser for de oppgitte branchene. For commits erstatter dette default branch for repoet. For pull requests filtreres det på target branch (base ref).

#### Pull Requests

Kan konfigureres globalt (under `config.pulls`) eller per source (under `sources[].config.pulls`):

``` yaml
teams:
  team:
    pulls: "#channel"
    config:
      pulls:
        events: [string]
        ignoreBots: bool
        onlyBots: bool
        ignoreDrafts: bool
        minimalist: bool
```

- `ignoreBots` - Ikke få Slack-melding om Pull Request opprettet av bots
- `onlyBots` - Få *kun* Slack-melding om Pull Request opprettet av bots (nyttig for å sende Dependabot PRs til egen kanal)
- `ignoreDrafts` - Ignorer draft pull requests
- `minimalist` - Don't post the body as attachment, only add title to the message
- `events` - Filtrer hvilke pull request-hendelser du vil ha notifikasjoner for. Se [docs.github.com](https://docs.github.com/en/webhooks/webhook-events-and-payloads#pull_request) for komplett liste over events. For de fleste holder det med `opened`, `ready_for_review`, `merged`, `closed`. Merk at `merge` er kun en Ghep event, og er en kombinasjon av event `closed` og `pullRequest.merged: true`

#### Workflows

Kan konfigureres globalt (under `config.workflows`) eller per source (under `sources[].config.workflows`):

``` yaml
teams:
  team:
    workflows: "#channel"
    config:
      workflows:
        ignoreBots: bool
        workflows: [string]
        repositories: [string]
```

- `ignoreBots` - Ikke få Slack-melding om workflows som feiler for bots (for eksempel Dependabot)
- `workflows` - Få *kun* Slack-melding om workflows som feiler for spesifikke workflows
- `repositories` - Få *kun* Slack-melding om workflows som feiler for spesifikke repositories

#### Security

Kan konfigureres globalt (under `config.security`) eller per source (under `sources[].config.security`):

``` yaml
teams:
  team:
    security: "#channel"
    config:
      security:
        severityFilter: "high"
```

- `severityFilter` - Filtrer ut sikkerhetshendelser som har _lavere_ alvorlighetsgrad enn spesifisert

### Sikkerhetsadvarsler for hele organisasjonen (security-advisories)

Repository-advarsler (`github.com/navikt/repo/security/advisories`) rutes til teamet som eier repoet, med teamets egen `severityFilter`.
Alle advarsler speiles i tillegg til en felles kanal for hele organisasjonen:

``` yaml
security-advisories:
  channel: "#nav-security"
  severity_filter: high  # valgfri
```

- `channel` - Slack-kanalen alle repository-advarsler speiles til, også de som allerede er sendt til et team
- `severity_filter` - Filtrer ut advarsler under angitt alvorlighetsgrad (`low`, `medium`, `high`, `critical`), uavhengig av teamets filter

For repository-advarsler sendes `published` og `reported` (private sårbarhetsrapporteringer).
Advarsler som mangler alvorlighetsgrad behandles som `high`, og blir derfor aldri filtrert bort.

### Ukentlig PR-oversikt (pr-digest)

Ghep kan sende en ukentlig melding til en Slack-kanal med en oversikt over åpne pull requests for teamets repoer.

``` yaml
teams:
  nada:
    pr-digest:
      channel: "#nada-weekly"
      day: monday
      time: "09:00"
      timezone: Europe/Oslo  # valgfri, standard er Europe/Oslo
      send_empty: false      # valgfri, send melding selv om det ikke er åpne PRs (standard: false)
      specifyTeamName: false # valgfri, inkluder teamnavn i overskriften (standard: false)
      ignoreRepositories:    # valgfri, repositories som skal utelates fra digest-oversikten
        - pull-request-collection-repo
        - oldies-but-goodies-pr-repo
```

- `channel` - Slack-kanalen meldingen skal sendes til
- `day` - Ukedag meldingen skal sendes. Gyldige verdier: `monday`, `tuesday`, `wednesday`, `thursday`, `friday`, `saturday`, `sunday`
- `time` - Tidspunkt på dagen i `HH:MM`-format
- `timezone` - IANA-tidssone for når meldingen skal sendes (standard: `Europe/Oslo`)
- `send_empty` - Hvis `true` sendes en melding selv om alle pull requests er merget. Standard er `false`, dvs. ingen melding sendes hvis det ikke er noe å rapportere
- `specifyTeamName` - Hvis `true` inkluderes teamets navn i overskriften på digest-meldingen. Nyttig når flere team deler samme Slack-kanal. Standard er `false`
- `ignoreRepositories` - En liste med repositories som skal utelates fra pr-digest-oversikten. Kombineres med den globale `ignoreRepositories`-listen under `config`

### Ukentlig sikkerhetsdigest (security-digest)

Ghep kan sende en ukentlig melding til en Slack-kanal med en oversikt over åpne, uløste sikkerhetsvarsler (secret scanning, code scanning og Dependabot) for teamets repoer.

``` yaml
teams:
  nada:
    security-digest:
      channel: "#nada-security"
      day: friday
      time: "09:00"
      timezone: Europe/Oslo       # valgfri, standard er Europe/Oslo
      send_empty: false           # valgfri, send melding selv om det ikke er åpne varsler (standard: false)
      specifyTeamName: false      # valgfri, inkluder teamnavn i overskriften (standard: false)
      severity_filter: medium     # valgfri, filtrer ut varsler under angitt alvorlighetsgrad (gjelder code scanning og Dependabot)
      ignoreRepositories:         # valgfri, repositories som skal utelates fra sikkerhetsdigest-oversikten
        - test-repo
```

- `channel` - Slack-kanalen meldingen skal sendes til
- `day` - Ukedag meldingen skal sendes. Gyldige verdier: `monday`, `tuesday`, `wednesday`, `thursday`, `friday`, `saturday`, `sunday`
- `time` - Tidspunkt på dagen i `HH:MM`-format
- `timezone` - IANA-tidssone for når meldingen skal sendes (standard: `Europe/Oslo`)
- `send_empty` - Hvis `true` sendes en melding selv om det ikke er noen åpne varsler. Standard er `false`
- `specifyTeamName` - Hvis `true` inkluderes teamets navn i overskriften på digest-meldingen. Nyttig når flere team deler samme Slack-kanal. Standard er `false`
- `severity_filter` - Filtrer ut code scanning- og Dependabot-varsler under angitt alvorlighetsgrad (`low`, `medium`, `high`, `critical`). Secret scanning-varsler inkluderes alltid uavhengig av filter
- `ignoreRepositories` - En liste med repositories som skal utelates fra sikkerhetsdigest-oversikten. Kombineres med den globale `ignoreRepositories`-listen under `config`

### Personlig ukentlig commit-oversikt

Ghep kan sende deg en personlig Slack-melding med en oversikt over hvilke repoer du har pushet commits til siden forrige oversikt, sortert etter antall commits.

Dette konfigureres i den samme filen, [`.nais/teams.yaml`](https://github.com/navikt/ghep/blob/main/.nais/teams.yaml).

``` yaml
personal-digest:
  - login: Kyrremann
    day: friday
    time: "14:00"
    timezone: Europe/Oslo
  - login: navAnders
  - login: majabaja
    day: monday
```

- `login` - GitHub-brukernavnet til mottakeren (påkrevd)
- `day` - Ukedag DM-en skal sendes. Gyldige verdier: `monday`, `tuesday`, `wednesday`, `thursday`, `friday`, `saturday`, `sunday`. Standard: `friday`
- `time` - Tidspunkt på dagen i `HH:MM`-format. Standard: `14:00`
- `timezone` - IANA-tidssone for når meldingen skal sendes. Standard: `Europe/Oslo`

Kun brukere som er eksplisitt oppført i listen vil motta en melding.
Brukere uten commits siden forrige utsendelse hoppes over.

DM-en sendes via Slack og ser omtrent slik ut:

```
Din ukentlige commit-oversikt — 6. juni 2025
3 repos med 11 commits totalt

• my-cool-app — 7 commits
• platform-tools — 3 commits
• docs-site — 1 commit
```

## Lokal utvikling

Kjør opp Postgres for testing med Docker.

``` shell
docker run --name postgres -e POSTGRES_PASSWORD=postgres -p 5432:5432 -d postgres
docker run --name adminer --link postgres:db -p 8081:8080 -d adminer
psql -h localhost -U postgres -c 'CREATE DATABASE ghep;'
```

## Self-hosting

Dersom du ønsker å sette opp en egen instans av Ghep, så kan du ta en titt på [self-hosting guide](./docs/self-hosting.md) for detaljer.

## Kontakt oss

Ta kontakt i `#ghep-værsågod` på Slack hvis du har noen spørsmål.
