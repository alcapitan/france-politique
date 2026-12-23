package handlers

import (
	"context"
	"errors"
	"net/http"

	"github.com/danielgtaylor/huma/v2"
	"github.com/france-politique/api/internal/an"
	"github.com/france-politique/api/internal/db/sqlc"
	"github.com/jackc/pgx/v5"
)

func RegisterStats(api huma.API, q *sqlc.Queries) {
	type DeputeStatsInput struct {
		UID         string `path:"uid" example:"PA842105" doc:"Code d'identification du député (commence par 'PA', ex : PA842105 pour Raphaël Arnault). Trouvez-le sur /v0/deputes?q=Nom."`
		Legislature int    `query:"legislature" default:"17" example:"17" doc:"Période de l'Assemblée sur laquelle calculer les statistiques (17 = Assemblée actuelle depuis 2024)."`
	}
	type DeputeStatsBody struct {
		sqlc.GetDeputeStatsRow
		GroupeAbrev                    string   `json:"groupe_abrev,omitempty" doc:"Sigle du groupe politique du député sur la législature."`
		MoyenneGroupeParticipation     *float64 `json:"moyenne_groupe_participation,omitempty" doc:"Taux moyen de participation aux votes des députés du même groupe politique (%)."`
		MoyenneAssembleeParticipation  *float64 `json:"moyenne_assemblee_participation,omitempty" doc:"Taux moyen de participation aux votes de l'ensemble de l'Assemblée nationale (%)."`
		MoyenneGroupeAmendements       *float64 `json:"moyenne_groupe_amendements,omitempty" doc:"Nombre moyen d'amendements déposés par député du même groupe politique."`
		MoyenneAssembleeAmendements    *float64 `json:"moyenne_assemblee_amendements,omitempty" doc:"Nombre moyen d'amendements déposés par député à l'Assemblée nationale."`
		MoyenneGroupeQuestions         *float64 `json:"moyenne_groupe_questions,omitempty" doc:"Nombre moyen de questions posées par député du même groupe politique."`
		MoyenneAssembleeQuestions      *float64 `json:"moyenne_assemblee_questions,omitempty" doc:"Nombre moyen de questions posées par député à l'Assemblée nationale."`
		MoyenneGroupeInterventions     *float64 `json:"moyenne_groupe_interventions,omitempty" doc:"Nombre moyen de prises de parole par député du même groupe politique."`
		MoyenneAssembleeInterventions  *float64 `json:"moyenne_assemblee_interventions,omitempty" doc:"Nombre moyen de prises de parole par député à l'Assemblée nationale."`
	}
	type DeputeStatsOutput struct {
		Body DeputeStatsBody
	}
	huma.Register(api, huma.Operation{
		OperationID: "get-depute-stats",
		Method:      http.MethodGet,
		Path:        "/v0/deputes/{uid}/stats",
		Summary:     "Statistiques d'un député (présence aux votes, loyauté, activité)",
		Description: `Retourne les indicateurs clés résumant l'activité d'un député sur une législature :

- **` + "`taux_participation`" + `** : pourcentage des votes publics auxquels le député a participé.
- **` + "`moyenne_groupe_participation`" + ` / ` + "`moyenne_assemblee_participation`" + `** : repères moyens du groupe politique et de l'Assemblée entière.
- **` + "`taux_loyaute`" + `** : pourcentage des votes où le député a voté comme la majorité de son groupe politique.
- **Décompte des votes** : nombre de ` + "`pour`" + `, ` + "`contre`" + `, ` + "`abstention`" + `, ` + "`non_votant`" + ` et votes par procuration (` + "`nb_delegation`" + `).
- **Activité** : nombre d'amendements déposés et adoptés, de questions posées au gouvernement (` + "`QG`" + `, ` + "`QE`" + `, ` + "`QOSD`" + `) et de prises de parole en séance.`,
		Tags: []string{"Statistiques"},
	}, func(ctx context.Context, in *DeputeStatsInput) (*DeputeStatsOutput, error) {
		leg := int16(in.Legislature)
		row, err := q.GetDeputeStats(ctx, sqlc.GetDeputeStatsParams{
			Uid:     in.UID,
			Column2: leg,
		})
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, huma.Error404NotFound("depute not found")
		}
		if err != nil {
			return nil, huma.Error500InternalServerError("database error", err)
		}
		body := DeputeStatsBody{GetDeputeStatsRow: row}
		if moy, err := q.GetParticipationMoyennes(ctx, sqlc.GetParticipationMoyennesParams{
			ActeurUid:   in.UID,
			Legislature: &leg,
		}); err == nil {
			body.GroupeAbrev = moy.GroupeAbrev
			if moy.MoyenneAssembleeParticipation >= 0 {
				v := moy.MoyenneAssembleeParticipation
				body.MoyenneAssembleeParticipation = &v
			}
			if moy.MoyenneGroupeParticipation >= 0 {
				v := moy.MoyenneGroupeParticipation
				body.MoyenneGroupeParticipation = &v
			}
			if moy.MoyenneAssembleeAmendements >= 0 {
				v := moy.MoyenneAssembleeAmendements
				body.MoyenneAssembleeAmendements = &v
			}
			if moy.MoyenneGroupeAmendements >= 0 {
				v := moy.MoyenneGroupeAmendements
				body.MoyenneGroupeAmendements = &v
			}
			if moy.MoyenneAssembleeQuestions >= 0 {
				v := moy.MoyenneAssembleeQuestions
				body.MoyenneAssembleeQuestions = &v
			}
			if moy.MoyenneGroupeQuestions >= 0 {
				v := moy.MoyenneGroupeQuestions
				body.MoyenneGroupeQuestions = &v
			}
			if moy.MoyenneAssembleeInterventions >= 0 {
				v := moy.MoyenneAssembleeInterventions
				body.MoyenneAssembleeInterventions = &v
			}
			if moy.MoyenneGroupeInterventions >= 0 {
				v := moy.MoyenneGroupeInterventions
				body.MoyenneGroupeInterventions = &v
			}
		}
		return &DeputeStatsOutput{Body: body}, nil
	})

	type GroupeProxInput struct {
		UID         string `path:"uid" example:"PO845413" doc:"Code d'identification du groupe politique (commence par 'PO', ex : PO845413 pour LFI-NFP). Trouvez tous les codes sur /v0/groupes."`
		Legislature int    `query:"legislature" default:"17" example:"17" doc:"Période de l'Assemblée nationale (17 = actuelle depuis 2024)."`
	}
	type GroupeProxOutput struct {
		Body struct {
			Data []sqlc.ListGroupeProximiteRow `json:"data" doc:"Liste des autres groupes politiques classés du plus proche au plus éloigné en termes de votes (champ 'taux_accord' en pourcentage)."`
		}
	}
	huma.Register(api, huma.Operation{
		OperationID: "list-groupe-proximite",
		Method:      http.MethodGet,
		Path:        "/v0/groupes/{uid}/proximite",
		Summary:     "Avec quels autres groupes un groupe politique vote-t-il pareil ?",
		Description: "Compare la position majoritaire d'un groupe politique avec chacun des autres groupes sur tous leurs votes communs, et indique le pourcentage d'accord (`taux_accord`).",
		Tags:        []string{"Statistiques"},
	}, func(ctx context.Context, in *GroupeProxInput) (*GroupeProxOutput, error) {
		rows, err := q.ListGroupeProximite(ctx, sqlc.ListGroupeProximiteParams{
			GroupeAUid:  &in.UID,
			Legislature: int16(in.Legislature),
		})
		if err != nil {
			return nil, huma.Error500InternalServerError("database error", err)
		}
		out := &GroupeProxOutput{}
		out.Body.Data = rows
		return out, nil
	})

	type ClassementInput struct {
		Legislature int    `query:"legislature" default:"17" example:"17" doc:"Période de l'Assemblée nationale (17 = actuelle depuis 2024)."`
		Metrique    string `query:"metrique" default:"participation" enum:"participation,loyaute" doc:"Critère du classement : 'participation' (les députés qui votent le plus souvent) ou 'loyaute' (ceux qui votent le plus souvent comme leur groupe, calculé à partir de 10 votes minimum)."`
		GroupeUID   string `query:"groupe_uid" example:"PO845413" doc:"Optionnel : code d'un groupe politique (PO...) pour ne classer que les députés de ce groupe. Laissez vide pour toute l'Assemblée."`
		Limit       int    `query:"limit" default:"50" minimum:"1" maximum:"200" doc:"Combien de députés afficher dans le classement (entre 1 et 200, par défaut 50)."`
	}
	type ClassementItem struct {
		sqlc.ListClassementParticipationRow
		PhotoURL string `json:"photo_url,omitempty" doc:"URL de la photo officielle du député sur assemblee-nationale.fr."`
	}
	type ClassementOutput struct {
		Body struct {
			Metrique string           `json:"metrique" doc:"Critère utilisé pour le tri ('participation' ou 'loyaute')."`
			Data     []ClassementItem `json:"data" doc:"Députés classés du taux le plus élevé au plus faible."`
		}
	}
	huma.Register(api, huma.Operation{
		OperationID: "list-classements",
		Method:      http.MethodGet,
		Path:        "/v0/stats/classements",
		Summary:     "Classement des députés (participation ou loyauté)",
		Description: "Classe les députés du plus élevé au plus faible selon leur taux de participation aux votes publics ou leur taux de loyauté envers leur groupe politique.",
		Tags:        []string{"Statistiques"},
	}, func(ctx context.Context, in *ClassementInput) (*ClassementOutput, error) {
		limit := clampLimit(in.Limit)
		out := &ClassementOutput{}
		out.Body.Metrique = in.Metrique
		if in.Metrique == "loyaute" {
			rows, err := q.ListClassementLoyaute(ctx, sqlc.ListClassementLoyauteParams{
				Legislature: int16(in.Legislature),
				Limit:       limit,
				GroupeUid:   ptrIfNonEmpty(in.GroupeUID),
			})
			if err != nil {
				return nil, huma.Error500InternalServerError("database error", err)
			}
			res := make([]ClassementItem, len(rows))
			for i, r := range rows {
				res[i] = ClassementItem{
					ListClassementParticipationRow: sqlc.ListClassementParticipationRow(r),
					PhotoURL:                       an.PhotoURL(r.ActeurUid, int16(in.Legislature)),
				}
			}
			out.Body.Data = res
			return out, nil
		}
		rows, err := q.ListClassementParticipation(ctx, sqlc.ListClassementParticipationParams{
			Legislature: int16(in.Legislature),
			Limit:       limit,
			GroupeUid:   ptrIfNonEmpty(in.GroupeUID),
		})
		if err != nil {
			return nil, huma.Error500InternalServerError("database error", err)
		}
		res := make([]ClassementItem, len(rows))
		for i, r := range rows {
			res[i] = ClassementItem{
				ListClassementParticipationRow: r,
				PhotoURL:                       an.PhotoURL(r.ActeurUid, int16(in.Legislature)),
			}
		}
		out.Body.Data = res
		return out, nil
	})
}
