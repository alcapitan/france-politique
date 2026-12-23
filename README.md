# France Politique API

API REST haute performance en **Go (Chi + Huma v2 / OpenAPI 3.1)** et **PostgreSQL 19 (`pgx` + `sqlc` + `goose`)** redistribuant les données brutes exhaustives de [data.assemblee-nationale.fr](https://data.assemblee-nationale.fr) ainsi que des indicateurs analytiques parlementaires pré-calculés (participation, loyauté, proximité entre groupes, activité).

- **Production** : [https://france-politique.alcapitan.me](https://france-politique.alcapitan.me)
- **Interface grand public & testeur API** : [https://france-politique.alcapitan.me/](https://france-politique.alcapitan.me/)
- **Documentation interactive (OpenAPI 3.1)** : [https://france-politique.alcapitan.me/docs](https://france-politique.alcapitan.me/docs)
- **Spec OpenAPI** : [https://france-politique.alcapitan.me/openapi.json](https://france-politique.alcapitan.me/openapi.json)

## Architecture

- **`cmd/api`** : serveur REST `/v0`, documentation OpenAPI 3.1 interactive (`/docs`), cache mémoire in-process avec `ETag`/`Cache-Control` (prêt pour Cloudflare CDN), rate-limiting par IP.
- **`cmd/ingest`** : pipeline ETL idempotent avec téléchargement conditionnel (`If-Modified-Since` / `ETag`), support multi-législatures (`14`..`17`), rafraîchissement des vues matérialisées (`refresh-stats`) et veille temps réel (`watch`) sur le flux « au fil de l'eau » (`publication_j.csv`).
- **`deploy/`** : `Dockerfile` multi-stage distroless, `docker-compose.yml` (PostgreSQL 19 + API + Caddy) et `Caddyfile`.

## Démarrage rapide (local)

```bash
# 1. Démarrer PostgreSQL 19
make up

# 2. Appliquer les migrations (schéma + vues analytiques)
nix-shell --run "make migrate-up"

# 3. Ingérer la 17e législature (cœur rapide : ~3 min)
nix-shell --run "go run ./cmd/ingest sync --legislature=17 --only=amo,collaborateurs,dossiers,scrutins"

# Ingestion complète (inclut réunions, questions, débats Syceron XML et amendements)
nix-shell --run "go run ./cmd/ingest sync --legislature=17"

# Backfill historique (16e, 15e, 14e)
nix-shell --run "go run ./cmd/ingest sync --legislature=16 --only=dossiers,scrutins"

# Veille temps réel (flux au fil de l'eau, latence 1-2 min)
nix-shell --run "go run ./cmd/ingest watch --legislature=17 --interval=2m"

# 4. Lancer l'API (OpenAPI UI sur http://localhost:8080/docs)
nix-shell --run "make api"
```

## Endpoints principaux (`/v0`)

| Domaine | Endpoints |
|---|---|
| **Acteurs & Députés** | `GET /v0/deputes`, `GET /v0/acteurs/{uid}`, `GET /v0/deputes/{uid}/votes`, `GET /v0/deputes/{uid}/collaborateurs` |
| **Organes & Groupes** | `GET /v0/organes`, `GET /v0/organes/{uid}`, `GET /v0/groupes` |
| **Scrutins & Votes** | `GET /v0/scrutins`, `GET /v0/scrutins/{uid}`, `GET /v0/scrutins/{uid}/votes` |
| **Dossiers & Documents** | `GET /v0/dossiers`, `GET /v0/dossiers/{uid}`, `GET /v0/documents/{uid}` |
| **Statistiques** | `GET /v0/deputes/{uid}/stats`, `GET /v0/groupes/{uid}/proximite`, `GET /v0/stats/classements` |
| **Exhaustivité** | `GET /v0/amendements`, `GET /v0/questions`, `GET /v0/reunions`, `GET /v0/debats/interventions` |
| **Docs & Santé** | `GET /docs` (OpenAPI 3.1), `GET /openapi.json`, `GET /healthz` |

### Paramètres communs

| Paramètre | Type | Description |
|---|---|---|
| `legislature` | entier | Numéro de législature (`17` par défaut, `16`, `15`, `14`, ou `0` pour tout inclure). |
| `actif` | `true` \| `false` | Filtre sur les députés ou organes actuellement en exercice (`date_fin IS NULL`). |
| `q` | texte | Recherche plein texte française (`websearch_to_tsquery` : guillemets, `OR`, `-exclusion`) ou nom/prénom sur `/v0/deputes`. |
| `cursor` / `cursor_numero` | texte / entier | Pagination par curseur : réinjecter `next_cursor` (ou `next_cursor_numero`) de la réponse précédente. |
| `limit` | entier (`1`–`200`) | Taille de page (défaut : `50`). |
| `uid` / `*_uid` | texte | Identifiants officiels AN : `PA...` (acteur), `PO...` (organe/groupe), `DLR...` (dossier), `VT...` (scrutin), `RU...` (réunion), `CRS...` (compte rendu). |

### Suivi de la navette parlementaire

`GET /v0/dossiers/{uid}` renvoie l'ensemble du parcours d'une loi :
- `actes` : étapes ordonnées (`ordre`, `parent_uid`) portant les codes officiels `AN1` / `SN1` (1re lecture), `ANLUNI` (lecture unique), `CMP` (commission mixte paritaire), `AN2` / `SN2` (2e lecture), `ANNLEC` / `SNNLEC` (nouvelle lecture), `ANLDEF` (lecture définitive), `CC` (Conseil constitutionnel), `PROM` (promulgation).
- `documents` : toutes les versions successives des textes, rapports et avis.
- `scrutins` : scrutins publics rattachés au dossier.

## Déploiement production (Caddy HTTPS automatique)

1. Pointer l'enregistrement DNS `A` (et `AAAA` si IPv6) de `france-politique.alcapitan.me` vers l'IP du VPS, et ouvrir les ports `80/tcp`, `443/tcp` et `443/udp` (HTTP/3).
2. Démarrer la stack complète (PostgreSQL 19 + API + Caddy avec certificat TLS Let's Encrypt/ZeroSSL automatique) :

```bash
docker compose -f deploy/docker-compose.yml up -d --build
```
