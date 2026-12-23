-- +goose Up
-- +goose StatementBegin

CREATE EXTENSION IF NOT EXISTS pg_trgm;
CREATE EXTENSION IF NOT EXISTS unaccent;

-- =============================================================================
-- 0. SUIVI D'INGESTION (ETag / Last-Modified / Fraîcheur cache)
-- =============================================================================
CREATE TABLE ingest_runs (
    id              BIGSERIAL PRIMARY KEY,
    source_key      TEXT NOT NULL,
    url             TEXT NOT NULL,
    legislature     SMALLINT,
    etag            TEXT,
    last_modified   TEXT,
    status          TEXT NOT NULL DEFAULT 'running', -- running | success | skipped | error
    items_processed INTEGER NOT NULL DEFAULT 0,
    error_message   TEXT,
    started_at      TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    finished_at     TIMESTAMPTZ
);

CREATE INDEX idx_ingest_runs_source_latest ON ingest_runs (source_key, finished_at DESC) WHERE status = 'success';

-- =============================================================================
-- 1. SOCLE AMO : ORGANES, ACTEURS, MANDATS, ADRESSES, COLLABORATEURS
-- =============================================================================
CREATE TABLE organes (
    uid                TEXT PRIMARY KEY,
    code_type          TEXT NOT NULL,
    libelle            TEXT NOT NULL,
    libelle_edition    TEXT,
    libelle_abrege     TEXT,
    libelle_abrev      TEXT,
    date_debut         DATE,
    date_agrement      DATE,
    date_fin           DATE,
    organe_parent_uid  TEXT,
    chambre            TEXT,
    regime             TEXT,
    legislature        SMALLINT,
    couleur_associee   TEXT,
    raw_json           JSONB,
    updated_at         TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE INDEX idx_organes_type_leg ON organes (code_type, legislature);
CREATE INDEX idx_organes_parent ON organes (organe_parent_uid) WHERE organe_parent_uid IS NOT NULL;

CREATE TABLE acteurs (
    uid                    TEXT PRIMARY KEY,
    civilite               TEXT,
    prenom                 TEXT NOT NULL,
    nom                    TEXT NOT NULL,
    alpha                  TEXT,
    trigramme              TEXT,
    date_naissance         DATE,
    ville_naissance        TEXT,
    departement_naissance  TEXT,
    pays_naissance         TEXT,
    date_deces             DATE,
    profession             TEXT,
    cat_soc_pro            TEXT,
    fam_soc_pro            TEXT,
    uri_hatvp              TEXT,
    raw_json               JSONB,
    updated_at             TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE INDEX idx_acteurs_nom_trgm ON acteurs USING GIN ((prenom || ' ' || nom) gin_trgm_ops);
CREATE INDEX idx_acteurs_alpha ON acteurs (alpha);

CREATE TABLE acteurs_adresses (
    uid          TEXT PRIMARY KEY,
    acteur_uid   TEXT NOT NULL REFERENCES acteurs(uid) ON DELETE CASCADE,
    type_code    TEXT,
    type_libelle TEXT,
    val_elec     TEXT,
    adresse_text TEXT
);

CREATE INDEX idx_acteurs_adresses_acteur ON acteurs_adresses (acteur_uid);

CREATE TABLE mandats (
    uid                    TEXT PRIMARY KEY,
    acteur_uid             TEXT NOT NULL REFERENCES acteurs(uid) ON DELETE CASCADE,
    organe_uid             TEXT,
    legislature            SMALLINT,
    type_organe            TEXT NOT NULL,
    date_debut             DATE,
    date_fin               DATE,
    date_publication       DATE,
    preseance              SMALLINT,
    nomin_principale       BOOLEAN,
    code_qualite           TEXT,
    lib_qualite            TEXT,
    region                 TEXT,
    departement            TEXT,
    num_departement        TEXT,
    num_circo              TEXT,
    cause_mandat           TEXT,
    cause_fin              TEXT,
    place_hemicycle        TEXT,
    mandat_remplace_uid    TEXT,
    updated_at             TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE INDEX idx_mandats_acteur ON mandats (acteur_uid, type_organe, legislature);
CREATE INDEX idx_mandats_organe ON mandats (organe_uid, legislature);
CREATE INDEX idx_mandats_type_leg_actif ON mandats (type_organe, legislature, date_fin);
CREATE INDEX idx_mandats_dept ON mandats (num_departement) WHERE num_departement IS NOT NULL;

CREATE TABLE collaborateurs (
    acteur_uid  TEXT NOT NULL,
    nom         TEXT NOT NULL,
    prenom      TEXT NOT NULL,
    legislature SMALLINT NOT NULL,
    updated_at  TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    PRIMARY KEY (acteur_uid, legislature, nom, prenom)
);

-- =============================================================================
-- 2. DOSSIERS LEGISLATIFS, ACTES & DOCUMENTS
-- =============================================================================
CREATE TABLE dossiers_legislatifs (
    uid                 TEXT PRIMARY KEY,
    legislature         SMALLINT,
    type_dossier        TEXT,
    titre               TEXT NOT NULL,
    titre_chemin        TEXT,
    senat_chemin        TEXT,
    procedure_code      TEXT,
    procedure_libelle   TEXT,
    dossier_absorbant   TEXT,
    raw_json            JSONB,
    search_vec          TSVECTOR GENERATED ALWAYS AS (to_tsvector('french', coalesce(titre, ''))) STORED,
    updated_at          TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE INDEX idx_dossiers_leg ON dossiers_legislatifs (legislature);
CREATE INDEX idx_dossiers_search ON dossiers_legislatifs USING GIN (search_vec);

CREATE TABLE dossiers_initiateurs (
    dossier_uid TEXT NOT NULL REFERENCES dossiers_legislatifs(uid) ON DELETE CASCADE,
    acteur_uid  TEXT NOT NULL DEFAULT '',
    mandat_uid  TEXT NOT NULL DEFAULT '',
    organe_uid  TEXT NOT NULL DEFAULT '',
    PRIMARY KEY (dossier_uid, acteur_uid, organe_uid)
);

CREATE INDEX idx_dossiers_init_acteur ON dossiers_initiateurs (acteur_uid) WHERE acteur_uid <> '';

CREATE TABLE actes_legislatifs (
    uid               TEXT PRIMARY KEY,
    dossier_uid       TEXT NOT NULL REFERENCES dossiers_legislatifs(uid) ON DELETE CASCADE,
    parent_uid        TEXT,
    type_acte         TEXT,
    code_acte         TEXT,
    libelle_canonique TEXT,
    libelle_court     TEXT,
    organe_uid        TEXT,
    date_acte         TIMESTAMPTZ,
    texte_associe_uid TEXT,
    texte_adopte_uid  TEXT,
    reunion_uid       TEXT,
    ordre             INTEGER NOT NULL DEFAULT 0
);

CREATE INDEX idx_actes_dossier ON actes_legislatifs (dossier_uid, date_acte);
CREATE INDEX idx_actes_texte ON actes_legislatifs (texte_associe_uid) WHERE texte_associe_uid IS NOT NULL;
CREATE INDEX idx_actes_reunion ON actes_legislatifs (reunion_uid) WHERE reunion_uid IS NOT NULL;

CREATE TABLE actes_scrutins (
    acte_uid    TEXT NOT NULL REFERENCES actes_legislatifs(uid) ON DELETE CASCADE,
    dossier_uid TEXT NOT NULL REFERENCES dossiers_legislatifs(uid) ON DELETE CASCADE,
    scrutin_uid TEXT NOT NULL,
    PRIMARY KEY (acte_uid, scrutin_uid)
);

CREATE INDEX idx_actes_scrutins_scrutin ON actes_scrutins (scrutin_uid);
CREATE INDEX idx_actes_scrutins_dossier ON actes_scrutins (dossier_uid);

CREATE TABLE documents (
    uid                       TEXT PRIMARY KEY,
    legislature               SMALLINT,
    dossier_uid               TEXT,
    type_document             TEXT,
    denomination_structurelle TEXT,
    provenance                TEXT,
    titre_principal           TEXT,
    titre_court               TEXT,
    classification_code       TEXT,
    classification_libelle    TEXT,
    statut_adoption           TEXT,
    date_creation             TIMESTAMPTZ,
    date_depot                TIMESTAMPTZ,
    date_publication          TIMESTAMPTZ,
    date_publication_web      TIMESTAMPTZ,
    organe_referent_uid       TEXT,
    num_notice                TEXT,
    search_vec                TSVECTOR GENERATED ALWAYS AS (
        to_tsvector('french', coalesce(titre_principal, '') || ' ' || coalesce(titre_court, ''))
    ) STORED,
    updated_at                TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE INDEX idx_documents_dossier ON documents (dossier_uid) WHERE dossier_uid IS NOT NULL;
CREATE INDEX idx_documents_leg_date ON documents (legislature, date_depot DESC);
CREATE INDEX idx_documents_search ON documents USING GIN (search_vec);

CREATE TABLE documents_auteurs (
    document_uid TEXT NOT NULL REFERENCES documents(uid) ON DELETE CASCADE,
    acteur_uid   TEXT NOT NULL DEFAULT '',
    organe_uid   TEXT NOT NULL DEFAULT '',
    qualite      TEXT NOT NULL DEFAULT '',
    PRIMARY KEY (document_uid, acteur_uid, organe_uid, qualite)
);

CREATE INDEX idx_documents_auteurs_acteur ON documents_auteurs (acteur_uid) WHERE acteur_uid <> '';

-- =============================================================================
-- 3. SCRUTINS & VOTES NOMINATIFS
-- =============================================================================
CREATE TABLE scrutins (
    uid                   TEXT PRIMARY KEY,
    legislature           SMALLINT NOT NULL,
    numero                INTEGER NOT NULL,
    organe_uid            TEXT,
    session_ref           TEXT,
    seance_uid            TEXT,
    date_scrutin          DATE NOT NULL,
    type_vote_code        TEXT,
    type_vote_libelle     TEXT,
    sort_code             TEXT,
    sort_libelle          TEXT,
    titre                 TEXT NOT NULL,
    demandeur             TEXT,
    objet                 TEXT,
    nombre_votants        INTEGER NOT NULL DEFAULT 0,
    suffrages_exprimes    INTEGER NOT NULL DEFAULT 0,
    nbr_suffrages_requis  INTEGER NOT NULL DEFAULT 0,
    pour                  INTEGER NOT NULL DEFAULT 0,
    contre                INTEGER NOT NULL DEFAULT 0,
    abstentions           INTEGER NOT NULL DEFAULT 0,
    non_votants           INTEGER NOT NULL DEFAULT 0,
    search_vec            TSVECTOR GENERATED ALWAYS AS (
        to_tsvector('french', coalesce(titre, '') || ' ' || coalesce(objet, ''))
    ) STORED,
    updated_at            TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE INDEX idx_scrutins_leg_date ON scrutins (legislature, date_scrutin DESC, numero DESC);
CREATE INDEX idx_scrutins_seance ON scrutins (seance_uid) WHERE seance_uid IS NOT NULL;
CREATE INDEX idx_scrutins_search ON scrutins USING GIN (search_vec);

CREATE TABLE votes (
    scrutin_uid           TEXT NOT NULL REFERENCES scrutins(uid) ON DELETE CASCADE,
    acteur_uid            TEXT NOT NULL,
    mandat_uid            TEXT,
    groupe_uid            TEXT,
    position              TEXT NOT NULL, -- pour | contre | abstention | nonVotant
    cause_position_vote   TEXT,
    par_delegation        BOOLEAN NOT NULL DEFAULT FALSE,
    groupe_position_maj   TEXT,          -- position majoritaire du groupe sur ce scrutin (pour calcul loyauté)
    PRIMARY KEY (scrutin_uid, acteur_uid)
);

CREATE INDEX idx_votes_acteur ON votes (acteur_uid, scrutin_uid);
CREATE INDEX idx_votes_groupe ON votes (groupe_uid, scrutin_uid);

-- =============================================================================
-- 4. REUNIONS / AGENDA & DEBATS (SYCERON XML)
-- =============================================================================
CREATE TABLE reunions (
    uid                TEXT PRIMARY KEY,
    legislature        SMALLINT,
    type_reunion       TEXT,
    timestamp_debut    TIMESTAMPTZ,
    timestamp_fin      TIMESTAMPTZ,
    lieu_code          TEXT,
    lieu_libelle       TEXT,
    organe_reuni_uid   TEXT,
    session_ref        TEXT,
    compte_rendu_uid   TEXT,
    etat               TEXT,
    objet              TEXT,
    updated_at         TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE INDEX idx_reunions_leg_date ON reunions (legislature, timestamp_debut DESC);
CREATE INDEX idx_reunions_organe ON reunions (organe_reuni_uid) WHERE organe_reuni_uid IS NOT NULL;
CREATE INDEX idx_reunions_cr ON reunions (compte_rendu_uid) WHERE compte_rendu_uid IS NOT NULL;

CREATE TABLE reunions_dossiers (
    reunion_uid TEXT NOT NULL REFERENCES reunions(uid) ON DELETE CASCADE,
    dossier_uid TEXT NOT NULL,
    PRIMARY KEY (reunion_uid, dossier_uid)
);

CREATE INDEX idx_reunions_dossiers_dossier ON reunions_dossiers (dossier_uid);

CREATE TABLE comptes_rendus (
    uid               TEXT PRIMARY KEY,
    legislature       SMALLINT,
    seance_uid        TEXT,
    session_ref       TEXT,
    date_seance       TIMESTAMPTZ,
    date_seance_jour  TEXT,
    num_seance        INTEGER,
    session_libelle   TEXT,
    etat              TEXT,
    updated_at        TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE INDEX idx_cr_leg_date ON comptes_rendus (legislature, date_seance DESC);
CREATE INDEX idx_cr_seance ON comptes_rendus (seance_uid) WHERE seance_uid IS NOT NULL;

CREATE TABLE interventions (
    id                BIGSERIAL PRIMARY KEY,
    compte_rendu_uid  TEXT NOT NULL REFERENCES comptes_rendus(uid) ON DELETE CASCADE,
    id_syceron        TEXT NOT NULL,
    ordre_seance      INTEGER NOT NULL,
    acteur_uid        TEXT,
    mandat_uid        TEXT,
    role_debat        TEXT,
    code_grammaire    TEXT,
    point_odj         TEXT,
    texte             TEXT NOT NULL,
    search_vec        TSVECTOR GENERATED ALWAYS AS (to_tsvector('french', texte)) STORED,
    UNIQUE (compte_rendu_uid, id_syceron)
);

CREATE INDEX idx_interventions_cr_ordre ON interventions (compte_rendu_uid, ordre_seance);
CREATE INDEX idx_interventions_acteur ON interventions (acteur_uid) WHERE acteur_uid IS NOT NULL;
CREATE INDEX idx_interventions_search ON interventions USING GIN (search_vec);

-- =============================================================================
-- 5. QUESTIONS (QG, QE, QOSD)
-- =============================================================================
CREATE TABLE questions (
    uid                   TEXT PRIMARY KEY,
    legislature           SMALLINT NOT NULL,
    type_question         TEXT NOT NULL, -- QG | QE | QOSD
    numero                TEXT,
    auteur_acteur_uid     TEXT,
    auteur_mandat_uid     TEXT,
    auteur_groupe_uid     TEXT,
    ministere_uid         TEXT,
    ministere_libelle     TEXT,
    rubrique              TEXT,
    titre                 TEXT,
    date_depot            DATE,
    date_reponse          DATE,
    date_cloture          DATE,
    motif_cloture         TEXT,
    texte_question        TEXT,
    texte_reponse         TEXT,
    search_vec            TSVECTOR GENERATED ALWAYS AS (
        to_tsvector('french', coalesce(titre, '') || ' ' || coalesce(rubrique, '') || ' ' || coalesce(texte_question, ''))
    ) STORED,
    updated_at            TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE INDEX idx_questions_leg_type_date ON questions (legislature, type_question, date_depot DESC);
CREATE INDEX idx_questions_acteur ON questions (auteur_acteur_uid) WHERE auteur_acteur_uid IS NOT NULL;
CREATE INDEX idx_questions_groupe ON questions (auteur_groupe_uid) WHERE auteur_groupe_uid IS NOT NULL;
CREATE INDEX idx_questions_search ON questions USING GIN (search_vec);

-- =============================================================================
-- 6. AMENDEMENTS
-- =============================================================================
CREATE TABLE amendements (
    uid                      TEXT PRIMARY KEY,
    legislature              SMALLINT NOT NULL,
    numero                   TEXT,
    examen_ref               TEXT,
    texte_legislatif_uid     TEXT,
    amendement_parent_uid    TEXT,
    seance_discussion_uid    TEXT,
    auteur_type              TEXT, -- Député | Gouvernement | Rapporteur
    auteur_acteur_uid        TEXT,
    auteur_groupe_uid        TEXT,
    auteur_gouvernement_uid  TEXT,
    prefixe_organe_examen    TEXT,
    article_designation      TEXT,
    etat_code                TEXT,
    etat_libelle             TEXT,
    sort_code                TEXT,
    sort_libelle             TEXT,
    date_depot               DATE,
    date_sort                TIMESTAMPTZ,
    discussion_commune_id    TEXT,
    discussion_identique_id  TEXT,
    dispositif               TEXT,
    expose_sommaire          TEXT,
    search_vec               TSVECTOR GENERATED ALWAYS AS (
        to_tsvector('french', coalesce(article_designation, '') || ' ' || coalesce(expose_sommaire, ''))
    ) STORED,
    updated_at               TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE INDEX idx_amendements_leg_date ON amendements (legislature, date_depot DESC);
CREATE INDEX idx_amendements_texte ON amendements (texte_legislatif_uid) WHERE texte_legislatif_uid IS NOT NULL;
CREATE INDEX idx_amendements_auteur ON amendements (auteur_acteur_uid) WHERE auteur_acteur_uid IS NOT NULL;
CREATE INDEX idx_amendements_groupe ON amendements (auteur_groupe_uid) WHERE auteur_groupe_uid IS NOT NULL;
CREATE INDEX idx_amendements_sort ON amendements (legislature, sort_code);
CREATE INDEX idx_amendements_search ON amendements USING GIN (search_vec);

CREATE TABLE amendements_cosignataires (
    amendement_uid TEXT NOT NULL REFERENCES amendements(uid) ON DELETE CASCADE,
    acteur_uid     TEXT NOT NULL,
    PRIMARY KEY (amendement_uid, acteur_uid)
);

CREATE INDEX idx_amendements_cosig_acteur ON amendements_cosignataires (acteur_uid);

-- +goose StatementEnd

-- +goose Down
-- +goose StatementBegin
DROP TABLE IF EXISTS amendements_cosignataires;
DROP TABLE IF EXISTS amendements;
DROP TABLE IF EXISTS questions;
DROP TABLE IF EXISTS interventions;
DROP TABLE IF EXISTS comptes_rendus;
DROP TABLE IF EXISTS reunions_dossiers;
DROP TABLE IF EXISTS reunions;
DROP TABLE IF EXISTS votes;
DROP TABLE IF EXISTS scrutins;
DROP TABLE IF EXISTS documents_auteurs;
DROP TABLE IF EXISTS documents;
DROP TABLE IF EXISTS actes_scrutins;
DROP TABLE IF EXISTS actes_legislatifs;
DROP TABLE IF EXISTS dossiers_initiateurs;
DROP TABLE IF EXISTS dossiers_legislatifs;
DROP TABLE IF EXISTS collaborateurs;
DROP TABLE IF EXISTS mandats;
DROP TABLE IF EXISTS acteurs_adresses;
DROP TABLE IF EXISTS acteurs;
DROP TABLE IF EXISTS organes;
DROP TABLE IF EXISTS ingest_runs;
-- +goose StatementEnd
