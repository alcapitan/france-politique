-- +goose Up
-- +goose StatementBegin

-- =============================================================================
-- VUES MATERIALISEES ANALYTIQUES
-- =============================================================================

-- 1. Statistiques de vote par député × législature (participation & loyauté au groupe)
CREATE MATERIALIZED VIEW mv_depute_stats_votes AS
WITH total_scrutins_leg AS (
    SELECT legislature, COUNT(*)::int AS total_scrutins
    FROM scrutins
    GROUP BY legislature
)
SELECT
    v.acteur_uid,
    s.legislature,
    COUNT(*)::int AS nb_votes,
    COUNT(*) FILTER (WHERE v.position = 'pour')::int AS nb_pour,
    COUNT(*) FILTER (WHERE v.position = 'contre')::int AS nb_contre,
    COUNT(*) FILTER (WHERE v.position = 'abstention')::int AS nb_abstention,
    COUNT(*) FILTER (WHERE v.position = 'nonVotant')::int AS nb_non_votant,
    COUNT(*) FILTER (WHERE v.par_delegation)::int AS nb_delegation,
    t.total_scrutins,
    ROUND(100.0 * COUNT(*)::numeric / NULLIF(t.total_scrutins, 0), 2)::double precision AS taux_participation,
    COUNT(*) FILTER (
        WHERE v.position IN ('pour', 'contre', 'abstention')
          AND v.groupe_position_maj IS NOT NULL
          AND v.groupe_position_maj <> ''
    )::int AS nb_votes_loyaute_base,
    COUNT(*) FILTER (
        WHERE v.position IN ('pour', 'contre', 'abstention')
          AND v.position = v.groupe_position_maj
    )::int AS nb_votes_loyaux,
    ROUND(
        100.0 * COUNT(*) FILTER (
            WHERE v.position IN ('pour', 'contre', 'abstention')
              AND v.position = v.groupe_position_maj
        )::numeric / NULLIF(
            COUNT(*) FILTER (
                WHERE v.position IN ('pour', 'contre', 'abstention')
                  AND v.groupe_position_maj IS NOT NULL
                  AND v.groupe_position_maj <> ''
            ), 0
        ), 2
    )::double precision AS taux_loyaute
FROM votes v
JOIN scrutins s ON s.uid = v.scrutin_uid
JOIN total_scrutins_leg t ON t.legislature = s.legislature
GROUP BY v.acteur_uid, s.legislature, t.total_scrutins;

CREATE UNIQUE INDEX idx_mv_depute_stats_votes_pk ON mv_depute_stats_votes (acteur_uid, legislature);
CREATE INDEX idx_mv_depute_stats_votes_leg_part ON mv_depute_stats_votes (legislature, taux_participation DESC NULLS LAST);
CREATE INDEX idx_mv_depute_stats_votes_leg_loy ON mv_depute_stats_votes (legislature, taux_loyaute DESC NULLS LAST);

-- 2. Matrice de proximité entre groupes politiques par législature
CREATE MATERIALIZED VIEW mv_groupes_proximite AS
WITH groupe_positions AS (
    SELECT DISTINCT
        s.legislature,
        v.scrutin_uid,
        v.groupe_uid,
        v.groupe_position_maj
    FROM votes v
    JOIN scrutins s ON s.uid = v.scrutin_uid
    WHERE v.groupe_uid IS NOT NULL
      AND v.groupe_position_maj IN ('pour', 'contre', 'abstention')
)
SELECT
    a.legislature,
    a.groupe_uid AS groupe_a_uid,
    b.groupe_uid AS groupe_b_uid,
    COUNT(*)::int AS scrutins_communs,
    COUNT(*) FILTER (WHERE a.groupe_position_maj = b.groupe_position_maj)::int AS scrutins_accord,
    ROUND(
        100.0 * COUNT(*) FILTER (WHERE a.groupe_position_maj = b.groupe_position_maj)::numeric / NULLIF(COUNT(*), 0),
        2
    )::double precision AS taux_accord
FROM groupe_positions a
JOIN groupe_positions b
  ON a.legislature = b.legislature
 AND a.scrutin_uid = b.scrutin_uid
 AND a.groupe_uid <> b.groupe_uid
GROUP BY a.legislature, a.groupe_uid, b.groupe_uid;

CREATE UNIQUE INDEX idx_mv_groupes_proximite_pk ON mv_groupes_proximite (legislature, groupe_a_uid, groupe_b_uid);

-- 3. Activité parlementaire agrégée par député × législature
CREATE MATERIALIZED VIEW mv_depute_activite AS
WITH base AS (
    SELECT DISTINCT acteur_uid, legislature
    FROM mandats
    WHERE type_organe = 'ASSEMBLEE' AND legislature IS NOT NULL
),
am_stats AS (
    SELECT
        auteur_acteur_uid AS acteur_uid,
        legislature,
        COUNT(*)::int AS nb_amendements,
        COUNT(*) FILTER (WHERE LOWER(COALESCE(sort_code, '')) LIKE '%adopt%')::int AS nb_amendements_adoptes
    FROM amendements
    WHERE auteur_acteur_uid IS NOT NULL
    GROUP BY auteur_acteur_uid, legislature
),
q_stats AS (
    SELECT
        auteur_acteur_uid AS acteur_uid,
        legislature,
        COUNT(*) FILTER (WHERE type_question = 'QG')::int AS nb_qg,
        COUNT(*) FILTER (WHERE type_question = 'QE')::int AS nb_qe,
        COUNT(*) FILTER (WHERE type_question = 'QOSD')::int AS nb_qosd
    FROM questions
    WHERE auteur_acteur_uid IS NOT NULL
    GROUP BY auteur_acteur_uid, legislature
),
i_stats AS (
    SELECT
        i.acteur_uid,
        cr.legislature,
        COUNT(*)::int AS nb_interventions,
        COALESCE(SUM(LENGTH(i.texte)), 0)::bigint AS chars_interventions
    FROM interventions i
    JOIN comptes_rendus cr ON cr.uid = i.compte_rendu_uid
    WHERE i.acteur_uid IS NOT NULL AND cr.legislature IS NOT NULL
    GROUP BY i.acteur_uid, cr.legislature
)
SELECT
    b.acteur_uid,
    b.legislature,
    COALESCE(am.nb_amendements, 0)::int AS nb_amendements,
    COALESCE(am.nb_amendements_adoptes, 0)::int AS nb_amendements_adoptes,
    COALESCE(q.nb_qg, 0)::int AS nb_qg,
    COALESCE(q.nb_qe, 0)::int AS nb_qe,
    COALESCE(q.nb_qosd, 0)::int AS nb_qosd,
    COALESCE(iv.nb_interventions, 0)::int AS nb_interventions,
    COALESCE(iv.chars_interventions, 0)::bigint AS chars_interventions
FROM base b
LEFT JOIN am_stats am ON am.acteur_uid = b.acteur_uid AND am.legislature = b.legislature
LEFT JOIN q_stats q ON q.acteur_uid = b.acteur_uid AND q.legislature = b.legislature
LEFT JOIN i_stats iv ON iv.acteur_uid = b.acteur_uid AND iv.legislature = b.legislature;

CREATE UNIQUE INDEX idx_mv_depute_activite_pk ON mv_depute_activite (acteur_uid, legislature);

-- +goose StatementEnd

-- +goose Down
-- +goose StatementBegin
DROP MATERIALIZED VIEW IF EXISTS mv_depute_activite;
DROP MATERIALIZED VIEW IF EXISTS mv_groupes_proximite;
DROP MATERIALIZED VIEW IF EXISTS mv_depute_stats_votes;
-- +goose StatementEnd
