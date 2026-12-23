-- name: GetLatestIngestTimestamp :one
SELECT COALESCE(MAX(finished_at), NOW())::timestamptz AS latest
FROM ingest_runs
WHERE status = 'success';

-- name: GetActeurByUID :one
SELECT uid, civilite, prenom, nom, alpha, trigramme,
       date_naissance, ville_naissance, departement_naissance, pays_naissance, date_deces,
       profession, cat_soc_pro, fam_soc_pro, uri_hatvp
FROM acteurs
WHERE uid = $1;

-- name: ListActeurAdresses :many
SELECT uid, type_code, type_libelle, val_elec, adresse_text
FROM acteurs_adresses
WHERE acteur_uid = $1
ORDER BY uid;

-- name: ListActeurMandats :many
SELECT m.uid, m.acteur_uid, m.organe_uid, o.libelle AS organe_libelle, o.libelle_abrev AS organe_abrev,
       m.legislature, m.type_organe, m.date_debut, m.date_fin,
       m.code_qualite, m.lib_qualite, m.region, m.departement, m.num_departement, m.num_circo,
       m.place_hemicycle
FROM mandats m
LEFT JOIN organes o ON o.uid = m.organe_uid
WHERE m.acteur_uid = $1
  AND (sqlc.narg('legislature')::smallint IS NULL OR m.legislature = sqlc.narg('legislature'))
  AND (sqlc.narg('type_organe')::text IS NULL OR m.type_organe = sqlc.narg('type_organe'))
ORDER BY m.date_debut DESC NULLS LAST, m.uid;

-- name: ListActeurCollaborateurs :many
SELECT nom, prenom, legislature
FROM collaborateurs
WHERE acteur_uid = $1
  AND (sqlc.narg('legislature')::smallint IS NULL OR legislature = sqlc.narg('legislature'))
ORDER BY legislature DESC, nom, prenom;

-- name: ListDeputes :many
SELECT
    a.uid, a.civilite, a.prenom, a.nom, a.alpha, a.date_naissance, a.profession,
    m.legislature, m.date_debut, m.date_fin, m.region, m.departement, m.num_departement, m.num_circo, m.place_hemicycle,
    gp.organe_uid AS groupe_uid,
    og.libelle AS groupe_libelle,
    og.libelle_abrev AS groupe_abrev,
    og.couleur_associee AS groupe_couleur
FROM acteurs a
JOIN LATERAL (
    SELECT m1.*
    FROM mandats m1
    WHERE m1.acteur_uid = a.uid
      AND m1.type_organe = 'ASSEMBLEE'
      AND (sqlc.narg('legislature')::smallint IS NULL OR m1.legislature = sqlc.narg('legislature'))
      AND (sqlc.narg('actif')::boolean IS NULL OR (sqlc.narg('actif') = TRUE AND m1.date_fin IS NULL) OR (sqlc.narg('actif') = FALSE AND m1.date_fin IS NOT NULL))
    ORDER BY m1.date_debut DESC NULLS LAST
    LIMIT 1
) m ON TRUE
LEFT JOIN LATERAL (
    SELECT m2.organe_uid
    FROM mandats m2
    WHERE m2.acteur_uid = a.uid
      AND m2.type_organe = 'GP'
      AND m2.legislature = m.legislature
    ORDER BY (m2.date_fin IS NULL) DESC, m2.date_debut DESC NULLS LAST
    LIMIT 1
) gp ON TRUE
LEFT JOIN organes og ON og.uid = gp.organe_uid
WHERE (sqlc.narg('groupe_uid')::text IS NULL OR gp.organe_uid = sqlc.narg('groupe_uid'))
  AND (sqlc.narg('departement')::text IS NULL OR m.num_departement = sqlc.narg('departement'))
  AND (sqlc.narg('q')::text IS NULL OR (a.prenom || ' ' || a.nom) ILIKE '%' || sqlc.narg('q') || '%')
  AND (sqlc.narg('cursor')::text IS NULL OR a.uid > sqlc.narg('cursor'))
ORDER BY a.uid ASC
LIMIT $1;

-- name: GetOrganeByUID :one
SELECT uid, code_type, libelle, libelle_edition, libelle_abrege, libelle_abrev,
       date_debut, date_agrement, date_fin, organe_parent_uid, chambre, regime,
       legislature, couleur_associee
FROM organes
WHERE uid = $1;

-- name: ListOrganes :many
SELECT uid, code_type, libelle, libelle_abrege, libelle_abrev,
       date_debut, date_fin, legislature, couleur_associee
FROM organes
WHERE (sqlc.narg('code_type')::text IS NULL OR code_type = sqlc.narg('code_type'))
  AND (sqlc.narg('legislature')::smallint IS NULL OR legislature = sqlc.narg('legislature'))
  AND (sqlc.narg('actif')::boolean IS NULL OR (sqlc.narg('actif') = TRUE AND date_fin IS NULL) OR (sqlc.narg('actif') = FALSE AND date_fin IS NOT NULL))
  AND (sqlc.narg('cursor')::text IS NULL OR uid > sqlc.narg('cursor'))
ORDER BY uid ASC
LIMIT $1;

-- name: ListOrganeMembres :many
SELECT a.uid, a.civilite, a.prenom, a.nom, m.uid AS mandat_uid, m.code_qualite, m.lib_qualite, m.date_debut, m.date_fin
FROM mandats m
JOIN acteurs a ON a.uid = m.acteur_uid
WHERE m.organe_uid = $1
  AND (sqlc.narg('actif')::boolean IS NULL OR (sqlc.narg('actif') = TRUE AND m.date_fin IS NULL) OR (sqlc.narg('actif') = FALSE AND m.date_fin IS NOT NULL))
ORDER BY (m.date_fin IS NULL) DESC, m.preseance ASC NULLS LAST, a.nom ASC;

-- name: ListScrutins :many
SELECT uid, legislature, numero, organe_uid, seance_uid, date_scrutin,
       type_vote_code, type_vote_libelle, sort_code, sort_libelle,
       titre, demandeur, nombre_votants, suffrages_exprimes, pour, contre, abstentions, non_votants
FROM scrutins
WHERE (sqlc.narg('legislature')::smallint IS NULL OR legislature = sqlc.narg('legislature'))
  AND (sqlc.narg('sort_code')::text IS NULL OR sort_code = sqlc.narg('sort_code'))
  AND (sqlc.narg('q')::text IS NULL OR search_vec @@ websearch_to_tsquery('french', sqlc.narg('q')))
  AND (sqlc.narg('cursor_numero')::integer IS NULL OR numero < sqlc.narg('cursor_numero'))
ORDER BY legislature DESC, numero DESC
LIMIT $1;

-- name: GetScrutinByUID :one
SELECT uid, legislature, numero, organe_uid, session_ref, seance_uid, date_scrutin,
       type_vote_code, type_vote_libelle, sort_code, sort_libelle,
       titre, demandeur, objet,
       nombre_votants, suffrages_exprimes, nbr_suffrages_requis,
       pour, contre, abstentions, non_votants
FROM scrutins
WHERE uid = $1;

-- name: ListScrutinVotes :many
SELECT v.acteur_uid, a.prenom, a.nom, v.mandat_uid, v.groupe_uid,
       o.libelle_abrev AS groupe_abrev, v.position, v.cause_position_vote,
       v.par_delegation, v.groupe_position_maj
FROM votes v
LEFT JOIN acteurs a ON a.uid = v.acteur_uid
LEFT JOIN organes o ON o.uid = v.groupe_uid
WHERE v.scrutin_uid = $1
  AND (sqlc.narg('groupe_uid')::text IS NULL OR v.groupe_uid = sqlc.narg('groupe_uid'))
  AND (sqlc.narg('position')::text IS NULL OR v.position = sqlc.narg('position'))
ORDER BY v.groupe_uid, a.nom, a.prenom;

-- name: ListScrutinDossiers :many
SELECT DISTINCT d.uid, d.titre, d.legislature, d.procedure_libelle
FROM actes_scrutins ascr
JOIN dossiers_legislatifs d ON d.uid = ascr.dossier_uid
WHERE ascr.scrutin_uid = $1;

-- name: ListDeputeVotes :many
SELECT v.scrutin_uid, s.legislature, s.numero, s.date_scrutin, s.titre, s.sort_code,
       v.groupe_uid, o.libelle_abrev AS groupe_abrev,
       v.position, v.groupe_position_maj, v.par_delegation
FROM votes v
JOIN scrutins s ON s.uid = v.scrutin_uid
LEFT JOIN organes o ON o.uid = v.groupe_uid
WHERE v.acteur_uid = $1
  AND (sqlc.narg('legislature')::smallint IS NULL OR s.legislature = sqlc.narg('legislature'))
  AND (sqlc.narg('position')::text IS NULL OR v.position = sqlc.narg('position'))
  AND (sqlc.narg('cursor_numero')::integer IS NULL OR s.numero < sqlc.narg('cursor_numero'))
ORDER BY s.legislature DESC, s.numero DESC
LIMIT $2;

-- name: ListDossiers :many
SELECT uid, legislature, type_dossier, titre, titre_chemin, procedure_code, procedure_libelle
FROM dossiers_legislatifs
WHERE (sqlc.narg('legislature')::smallint IS NULL OR legislature = sqlc.narg('legislature'))
  AND (sqlc.narg('q')::text IS NULL OR search_vec @@ websearch_to_tsquery('french', sqlc.narg('q')))
  AND (sqlc.narg('cursor')::text IS NULL OR uid < sqlc.narg('cursor'))
ORDER BY uid DESC
LIMIT $1;

-- name: GetDossierByUID :one
SELECT uid, legislature, type_dossier, titre, titre_chemin, senat_chemin,
       procedure_code, procedure_libelle, dossier_absorbant
FROM dossiers_legislatifs
WHERE uid = $1;

-- name: ListDossierActes :many
SELECT uid, parent_uid, type_acte, code_acte, libelle_canonique, libelle_court,
       organe_uid, date_acte, texte_associe_uid, texte_adopte_uid, reunion_uid, ordre
FROM actes_legislatifs
WHERE dossier_uid = $1
ORDER BY ordre ASC;

-- name: ListDossierDocuments :many
SELECT uid, legislature, type_document, denomination_structurelle, titre_principal, titre_court,
       classification_code, classification_libelle, statut_adoption, date_depot, organe_referent_uid
FROM documents
WHERE dossier_uid = $1
ORDER BY date_depot ASC NULLS LAST, uid;

-- name: ListDossierScrutins :many
SELECT DISTINCT s.uid, s.legislature, s.numero, s.date_scrutin, s.titre, s.sort_code, s.pour, s.contre, s.abstentions
FROM actes_scrutins ascr
JOIN scrutins s ON s.uid = ascr.scrutin_uid
WHERE ascr.dossier_uid = $1
ORDER BY s.date_scrutin DESC, s.numero DESC;

-- name: GetDocumentByUID :one
SELECT uid, legislature, dossier_uid, type_document, denomination_structurelle, provenance,
       titre_principal, titre_court, classification_code, classification_libelle, statut_adoption,
       date_creation, date_depot, date_publication, date_publication_web, organe_referent_uid, num_notice
FROM documents
WHERE uid = $1;
