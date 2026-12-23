-- name: GetDeputeStats :one
SELECT
    a.uid AS acteur_uid,
    a.prenom,
    a.nom,
    $2::smallint AS legislature,
    COALESCE(sv.nb_votes, 0)::int AS nb_votes,
    COALESCE(sv.nb_pour, 0)::int AS nb_pour,
    COALESCE(sv.nb_contre, 0)::int AS nb_contre,
    COALESCE(sv.nb_abstention, 0)::int AS nb_abstention,
    COALESCE(sv.nb_non_votant, 0)::int AS nb_non_votant,
    COALESCE(sv.nb_delegation, 0)::int AS nb_delegation,
    COALESCE(sv.total_scrutins, 0)::int AS total_scrutins,
    sv.taux_participation,
    sv.taux_loyaute,
    COALESCE(ac.nb_amendements, 0)::int AS nb_amendements,
    COALESCE(ac.nb_amendements_adoptes, 0)::int AS nb_amendements_adoptes,
    COALESCE(ac.nb_qg, 0)::int AS nb_qg,
    COALESCE(ac.nb_qe, 0)::int AS nb_qe,
    COALESCE(ac.nb_qosd, 0)::int AS nb_qosd,
    COALESCE(ac.nb_interventions, 0)::int AS nb_interventions
FROM acteurs a
LEFT JOIN mv_depute_stats_votes sv ON sv.acteur_uid = a.uid AND sv.legislature = $2
LEFT JOIN mv_depute_activite ac ON ac.acteur_uid = a.uid AND ac.legislature = $2
WHERE a.uid = $1;

-- name: ListGroupeProximite :many
SELECT
    p.legislature,
    p.groupe_b_uid AS groupe_uid,
    o.libelle,
    o.libelle_abrev,
    o.couleur_associee,
    p.scrutins_communs,
    p.scrutins_accord,
    p.taux_accord
FROM mv_groupes_proximite p
JOIN organes o ON o.uid = p.groupe_b_uid
WHERE p.groupe_a_uid = $1
  AND p.legislature = $2
ORDER BY p.taux_accord DESC NULLS LAST;

-- name: ListClassementParticipation :many
SELECT
    sv.acteur_uid,
    a.prenom,
    a.nom,
    og.uid AS groupe_uid,
    og.libelle_abrev AS groupe_abrev,
    sv.nb_votes,
    sv.total_scrutins,
    sv.taux_participation,
    sv.taux_loyaute
FROM mv_depute_stats_votes sv
JOIN acteurs a ON a.uid = sv.acteur_uid
LEFT JOIN LATERAL (
    SELECT m.organe_uid
    FROM mandats m
    WHERE m.acteur_uid = sv.acteur_uid AND m.type_organe = 'GP' AND m.legislature = sv.legislature
    ORDER BY (m.date_fin IS NULL) DESC, m.date_debut DESC NULLS LAST
    LIMIT 1
) gp ON TRUE
LEFT JOIN organes og ON og.uid = gp.organe_uid
WHERE sv.legislature = $1
  AND (sqlc.narg('groupe_uid')::text IS NULL OR gp.organe_uid = sqlc.narg('groupe_uid'))
ORDER BY sv.taux_participation DESC NULLS LAST, sv.nb_votes DESC
LIMIT $2;

-- name: ListClassementLoyaute :many
SELECT
    sv.acteur_uid,
    a.prenom,
    a.nom,
    og.uid AS groupe_uid,
    og.libelle_abrev AS groupe_abrev,
    sv.nb_votes,
    sv.total_scrutins,
    sv.taux_participation,
    sv.taux_loyaute
FROM mv_depute_stats_votes sv
JOIN acteurs a ON a.uid = sv.acteur_uid
LEFT JOIN LATERAL (
    SELECT m.organe_uid
    FROM mandats m
    WHERE m.acteur_uid = sv.acteur_uid AND m.type_organe = 'GP' AND m.legislature = sv.legislature
    ORDER BY (m.date_fin IS NULL) DESC, m.date_debut DESC NULLS LAST
    LIMIT 1
) gp ON TRUE
LEFT JOIN organes og ON og.uid = gp.organe_uid
WHERE sv.legislature = $1
  AND sv.nb_votes_loyaute_base >= 10
  AND (sqlc.narg('groupe_uid')::text IS NULL OR gp.organe_uid = sqlc.narg('groupe_uid'))
ORDER BY sv.taux_loyaute DESC NULLS LAST, sv.nb_votes DESC
LIMIT $2;
