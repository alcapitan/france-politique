# Changelog

Toutes les modifications notables de ce projet sont documentées dans ce fichier.

Le format s'appuie sur [Keep a Changelog](https://keepachangelog.com/fr/1.1.0/) et le projet suit le [Gestionnaire de version sémantique](https://semver.org/lang/fr/).

## [Non publié]

### Ajouté
- **Photos officielles des députés** :
  - Ajout du helper `an.PhotoURL(uid, legislature)` (`internal/an/photo.go`) et de ses tests unitaires (`internal/an/photo_test.go`), utilisant les portraits statiques de `assemblee-nationale.fr` compatibles avec les législatures 14 à 17.
  - Exposition du champ `photo_url` dans les réponses API : `GET /v0/deputes`, `GET /v0/acteurs/{uid}`, `GET /v0/organes/{uid}` (membres) et `GET /v0/stats/classements`.
  - Affichage des avatars (avec chargement paresseux et fallback automatique sur les initiales) dans les cartes de députés, la fiche détaillée (drawer), les classements et la table des membres d'un groupe.
- **Cartographie territoriale et communes sur la fiche député** :
  - Package embarqué `internal/api/geo` (`go:embed`, `~682 Ko`) regroupant les contours SVG simplifiés des 101 départements (métropole + encarts DROM), les contours des circonscriptions législatives par département et la table des communes des 577 circonscriptions (`data.gouv.fr` / `france-geojson`).
  - Nouveaux endpoints REST OpenAPI : `GET /v0/geo/france` et `GET /v0/geo/circonscriptions/{departement}/{numero}` (`internal/api/handlers/geo.go`, montés dans `internal/api/server.go`).
  - Section **Territoire** sur la fiche député (drawer) : carte de France avec le département surligné dans la couleur du groupe politique, carte du département avec la circonscription concernée et liste des communes filtrable.
  - Tests unitaires (`internal/api/geo/geo_test.go`) et couverture d'intégration des routes `/v0/geo/*` dans `internal/api/server_test.go`.

## [0.2.0] - 2026-12-23

### Ajouté
- **Interface web grand public & testeur API embarquée** (`internal/api/web/`) : interface statique sans dépendance externe (HTML/CSS/JS vanilla), embarquée dans le binaire Go via `go:embed` et servie à la racine `/` ainsi que sous `/assets/*`.
  - **Accueil** : barre de recherche rapide (député, vote, loi), indicateurs clés, derniers scrutins publics, top présence aux votes et accès rapide aux groupes politiques.
  - **Députés** : filtres (nom/prénom, département, groupe, statut actif), vue **Classements** (participation / loyauté) et fiche détaillée en panneau latéral (jauges de présence/loyauté, répartition des votes, historique, collaborateurs, contacts et lien HATVP).
  - **Votes (scrutins)** : liste avec barres visuelles Pour / Contre / Abstention, détail par groupe politique et liste nominative.
  - **Lois** : recherche de dossiers législatifs avec frise chronologique de la navette parlementaire (`AN1`, `SN1`, `CMP`, `CC`, `PROM`… traduits en français clair), documents officiels et scrutins liés.
  - **Groupes** : visualisation horizontale des proximités de vote entre groupes (`taux_accord`) et liste des membres actifs.
  - **Questions & Débats** : exploration des questions au Gouvernement (orales et écrites, dépliables), des amendements et des interventions en séance publique (Syceron).
  - **Testeur API interactif** : catalogue des endpoints `GET`, formulaires dynamiques, copie `curl`, affichage du statut HTTP / temps de réponse / `X-Cache`, et bascule **Vue lisible** ↔ **JSON brut**.
  - **Sélecteurs globaux** : choix de la législature (`14e`–`17e` ou toutes) et du serveur API cible (auto / production / local / personnalisé) avec indicateur de santé `/healthz`.
- Tests d'intégration vérifiant le rendu des assets embarqués `/`, `/assets/styles.css` et `/assets/app.js` dans `internal/api/server_test.go`.

### Modifié
- `internal/api/server.go` : montage des routes `/` et `/assets/*` pour servir l'interface web sans impacter `/v0/*`, `/docs`, `/openapi.json` ni `/healthz`.
- `README.md` : ajout du lien vers l'interface grand public et le testeur API.

## [0.1.0] - 2026-12-23

### Ajouté
- Version initiale de l'API **France Politique** en Go (`Chi` + `Huma v2` / OpenAPI 3.1) et PostgreSQL 19 (`pgx` + `sqlc` + `goose`) redistribuant les données de `data.assemblee-nationale.fr`.
- Endpoints REST `/v0` : acteurs & députés, organes & groupes, scrutins & votes, dossiers & documents, statistiques analytiques (participation, loyauté, proximité entre groupes, classements), amendements, questions, réunions et débats.
- Pipeline ETL (`cmd/ingest`) avec téléchargement conditionnel, support multi-législatures (`14`–`17`), rafraîchissement des vues matérialisées et veille temps réel (`watch`).
- Cache mémoire in-process avec `ETag` / `Cache-Control`, rate-limiting par IP et CORS ouvert.
- Déploiement `deploy/` : `Dockerfile` multi-stage distroless, `docker-compose.yml` (PostgreSQL 19 + API + Caddy) et `Caddyfile`.
- Workflow CI GitHub Actions de publication d'images sur GHCR pour les tags `v*` (avec les dernières versions majeures des actions, dont `actions/checkout@v6` pour le support SHA-256).
