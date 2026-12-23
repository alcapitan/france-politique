package handlers

import (
	"context"
	"net/http"
	"time"

	"github.com/danielgtaylor/huma/v2"
	"github.com/jackc/pgx/v5/pgxpool"
)

func RegisterExtended(api huma.API, pool *pgxpool.Pool) {
	// --- AMENDEMENTS ---
	type AmendementItem struct {
		UID                string     `json:"uid" doc:"Code unique de l'amendement (commence par 'AMAN')."`
		Legislature        int16      `json:"legislature" doc:"Numéro de législature (ex : 17)."`
		Numero             *string    `json:"numero,omitempty" doc:"Numéro affiché sur le site de l'Assemblée (ex : CL12 ou 458)."`
		TexteLegislatifUID *string    `json:"texte_legislatif_uid,omitempty" doc:"Code du texte de loi que cet amendement propose de modifier."`
		AuteurActeurUID    *string    `json:"auteur_acteur_uid,omitempty" doc:"Code (PA...) du député ayant déposé l'amendement."`
		AuteurGroupeUID    *string    `json:"auteur_groupe_uid,omitempty" doc:"Code (PO...) du groupe politique de l'auteur."`
		ArticleDesignation *string    `json:"article_designation,omitempty" doc:"Article de la loi visé par la modification (ex : Article 1er)."`
		SortCode           *string    `json:"sort_code,omitempty" doc:"Issue de l'amendement (Adopté, Rejeté, Tombé, Retiré...)."`
		SortLibelle        *string    `json:"sort_libelle,omitempty" doc:"Libellé complet de l'issue de l'amendement."`
		DateDepot          *time.Time `json:"date_depot,omitempty" doc:"Date à laquelle l'amendement a été déposé."`
		ExposeSommaire     *string    `json:"expose_sommaire,omitempty" doc:"Explication rédigée par le député pour justifier sa proposition de modification."`
	}
	type ListAmendementsInput struct {
		Legislature int    `query:"legislature" default:"17" example:"17" doc:"Période de l'Assemblée nationale (17 = actuelle depuis 2024). Mettez 0 pour toutes les périodes."`
		TexteUID    string `query:"texte_uid" example:"PRJLANR5L17B2155" doc:"Code d'un texte de loi précis (trouvable dans la liste 'documents' de /v0/dossiers/{uid}) pour voir tous ses amendements."`
		ActeurUID   string `query:"acteur_uid" example:"PA842105" doc:"Code (PA...) d'un député pour voir uniquement les amendements qu'il a déposés. Trouvez-le sur /v0/deputes?q=Nom."`
		GroupeUID   string `query:"groupe_uid" example:"PO845413" doc:"Code (PO...) d'un groupe politique pour voir tous les amendements de ce groupe. Trouvez-le sur /v0/groupes."`
		SortCode    string `query:"sort_code" example:"Adopté" doc:"Filtrer selon le résultat de l'amendement : 'Adopté', 'Rejeté', 'Tombé', 'Retiré' ou 'Non soutenu'."`
		Q           string `query:"q" example:"logement" doc:"Mots-clés à rechercher dans les arguments de l'amendement (ex : logement, \"pouvoir d'achat\")."`
		Cursor      string `query:"cursor" doc:"Page suivante : laissez vide pour la 1re page, puis copiez ici la valeur 'next_cursor' de la réponse précédente."`
		Limit       int    `query:"limit" default:"50" minimum:"1" maximum:"200" doc:"Combien d'amendements afficher par page (entre 1 et 200, par défaut 50)."`
	}
	type ListAmendementsOutput struct {
		Body struct {
			Data       []AmendementItem `json:"data" doc:"Liste des amendements trouvés."`
			NextCursor *string          `json:"next_cursor,omitempty" doc:"Code à recopier dans 'cursor' pour obtenir la page suivante."`
		}
	}
	huma.Register(api, huma.Operation{
		OperationID: "list-amendements",
		Method:      http.MethodGet,
		Path:        "/v0/amendements",
		Summary:     "Chercher et lister les amendements (modifications de lois)",
		Description: "Un amendement est une proposition concrète déposée par un député ou le Gouvernement pour modifier, ajouter ou supprimer un passage d'un texte de loi en cours de discussion.",
		Tags:        []string{"Amendements"},
	}, func(ctx context.Context, in *ListAmendementsInput) (*ListAmendementsOutput, error) {
		limit := clampLimit(in.Limit)
		rows, err := pool.Query(ctx, `
			SELECT uid, legislature, numero, texte_legislatif_uid, auteur_acteur_uid, auteur_groupe_uid,
			       article_designation, sort_code, sort_libelle, date_depot, expose_sommaire
			FROM amendements
			WHERE ($1::smallint IS NULL OR legislature = $1)
			  AND ($2::text IS NULL OR texte_legislatif_uid = $2)
			  AND ($3::text IS NULL OR auteur_acteur_uid = $3)
			  AND ($4::text IS NULL OR auteur_groupe_uid = $4)
			  AND ($5::text IS NULL OR sort_code = $5)
			  AND ($6::text IS NULL OR search_vec @@ websearch_to_tsquery('french', $6))
			  AND ($7::text IS NULL OR uid > $7)
			ORDER BY uid ASC
			LIMIT $8
		`, int16PtrIfPos(in.Legislature), ptrIfNonEmpty(in.TexteUID), ptrIfNonEmpty(in.ActeurUID),
			ptrIfNonEmpty(in.GroupeUID), ptrIfNonEmpty(in.SortCode), ptrIfNonEmpty(in.Q), ptrIfNonEmpty(in.Cursor), limit)
		if err != nil {
			return nil, huma.Error500InternalServerError("database error", err)
		}
		defer rows.Close()

		items := make([]AmendementItem, 0)
		for rows.Next() {
			var it AmendementItem
			if err := rows.Scan(&it.UID, &it.Legislature, &it.Numero, &it.TexteLegislatifUID,
				&it.AuteurActeurUID, &it.AuteurGroupeUID, &it.ArticleDesignation,
				&it.SortCode, &it.SortLibelle, &it.DateDepot, &it.ExposeSommaire); err != nil {
				return nil, huma.Error500InternalServerError("scan error", err)
			}
			items = append(items, it)
		}
		out := &ListAmendementsOutput{}
		out.Body.Data = items
		if int32(len(items)) == limit {
			last := items[len(items)-1].UID
			out.Body.NextCursor = &last
		}
		return out, nil
	})

	// --- QUESTIONS ---
	type QuestionItem struct {
		UID              string     `json:"uid" doc:"Code unique de la question (commence par 'QAN')."`
		Legislature      int16      `json:"legislature" doc:"Numéro de législature (ex : 17)."`
		TypeQuestion     string     `json:"type_question" doc:"Type : QG (orale en direct au Gouvernement), QE (écrite), QOSD (orale sans débat)."`
		Numero           *string    `json:"numero,omitempty" doc:"Numéro officiel de la question."`
		AuteurActeurUID  *string    `json:"auteur_acteur_uid,omitempty" doc:"Code (PA...) du député ayant posé la question."`
		AuteurGroupeUID  *string    `json:"auteur_groupe_uid,omitempty" doc:"Code (PO...) du groupe politique du député."`
		MinistereLibelle *string    `json:"ministere_libelle,omitempty" doc:"Nom du ministère interrogé."`
		Rubrique         *string    `json:"rubrique,omitempty" doc:"Grand thème officiel (ex : santé, éducation, transports)."`
		Titre            *string    `json:"titre,omitempty" doc:"Résumé court du sujet de la question."`
		DateDepot        *time.Time `json:"date_depot,omitempty" doc:"Date à laquelle la question a été posée."`
		DateReponse      *time.Time `json:"date_reponse,omitempty" doc:"Date de la réponse officielle du ministère (vide si pas encore de réponse)."`
		TexteQuestion    *string    `json:"texte_question,omitempty" doc:"Texte complet de la question posée par le député."`
		TexteReponse     *string    `json:"texte_reponse,omitempty" doc:"Texte complet de la réponse apportée par le Gouvernement."`
	}
	type ListQuestionsInput struct {
		Legislature  int    `query:"legislature" default:"17" example:"17" doc:"Période de l'Assemblée nationale (17 = actuelle depuis 2024). Mettez 0 pour toutes les périodes."`
		TypeQuestion string `query:"type" enum:",QG,QE,QOSD" doc:"Format de la question : 'QG' (Questions au Gouvernement, posées à l'oral le mardi/mercredi), 'QE' (Questions écrites publiées au Journal officiel), 'QOSD' (Questions orales sans débat), ou vide pour tout voir."`
		ActeurUID    string `query:"acteur_uid" example:"PA842105" doc:"Code (PA...) du député qui a posé la question. Trouvez-le sur /v0/deputes?q=Nom."`
		GroupeUID    string `query:"groupe_uid" example:"PO845413" doc:"Code (PO...) du groupe politique du député. Trouvez-le sur /v0/groupes."`
		Q            string `query:"q" example:"hôpital" doc:"Mots-clés à rechercher dans le sujet ou le texte de la question (ex : hôpital, transports, \"déserts médicaux\")."`
		Cursor       string `query:"cursor" doc:"Page suivante : laissez vide pour la 1re page, puis copiez ici la valeur 'next_cursor' de la réponse précédente."`
		Limit        int    `query:"limit" default:"50" minimum:"1" maximum:"200" doc:"Combien de questions afficher par page (entre 1 et 200, par défaut 50)."`
	}
	type ListQuestionsOutput struct {
		Body struct {
			Data       []QuestionItem `json:"data" doc:"Liste des questions et de leurs réponses."`
			NextCursor *string        `json:"next_cursor,omitempty" doc:"Code à recopier dans 'cursor' pour obtenir la page suivante."`
		}
	}
	huma.Register(api, huma.Operation{
		OperationID: "list-questions",
		Method:      http.MethodGet,
		Path:        "/v0/questions",
		Summary:     "Questions des députés au Gouvernement (orales et écrites)",
		Description: "Permet de lire les questions que les députés posent aux ministres pour contrôler l'action du Gouvernement, ainsi que les réponses officielles des ministères.",
		Tags:        []string{"Questions"},
	}, func(ctx context.Context, in *ListQuestionsInput) (*ListQuestionsOutput, error) {
		limit := clampLimit(in.Limit)
		rows, err := pool.Query(ctx, `
			SELECT uid, legislature, type_question, numero, auteur_acteur_uid, auteur_groupe_uid,
			       ministere_libelle, rubrique, titre, date_depot, date_reponse, texte_question, texte_reponse
			FROM questions
			WHERE ($1::smallint IS NULL OR legislature = $1)
			  AND ($2::text IS NULL OR type_question = $2)
			  AND ($3::text IS NULL OR auteur_acteur_uid = $3)
			  AND ($4::text IS NULL OR auteur_groupe_uid = $4)
			  AND ($5::text IS NULL OR search_vec @@ websearch_to_tsquery('french', $5))
			  AND ($6::text IS NULL OR uid > $6)
			ORDER BY uid ASC
			LIMIT $7
		`, int16PtrIfPos(in.Legislature), ptrIfNonEmpty(in.TypeQuestion), ptrIfNonEmpty(in.ActeurUID),
			ptrIfNonEmpty(in.GroupeUID), ptrIfNonEmpty(in.Q), ptrIfNonEmpty(in.Cursor), limit)
		if err != nil {
			return nil, huma.Error500InternalServerError("database error", err)
		}
		defer rows.Close()

		items := make([]QuestionItem, 0)
		for rows.Next() {
			var it QuestionItem
			if err := rows.Scan(&it.UID, &it.Legislature, &it.TypeQuestion, &it.Numero,
				&it.AuteurActeurUID, &it.AuteurGroupeUID, &it.MinistereLibelle,
				&it.Rubrique, &it.Titre, &it.DateDepot, &it.DateReponse,
				&it.TexteQuestion, &it.TexteReponse); err != nil {
				return nil, huma.Error500InternalServerError("scan error", err)
			}
			items = append(items, it)
		}
		out := &ListQuestionsOutput{}
		out.Body.Data = items
		if int32(len(items)) == limit {
			last := items[len(items)-1].UID
			out.Body.NextCursor = &last
		}
		return out, nil
	})

	// --- REUNIONS ---
	type ReunionItem struct {
		UID            string     `json:"uid" doc:"Code unique de la réunion ou séance (commence par 'RU')."`
		Legislature    *int16     `json:"legislature,omitempty" doc:"Numéro de législature (ex : 17)."`
		TypeReunion    *string    `json:"type_reunion,omitempty" doc:"Type de réunion (séance publique dans l'hémicycle, réunion de commission...)."`
		TimestampDebut *time.Time `json:"timestamp_debut,omitempty" doc:"Date et heure de début."`
		TimestampFin   *time.Time `json:"timestamp_fin,omitempty" doc:"Date et heure de fin."`
		LieuLibelle    *string    `json:"lieu_libelle,omitempty" doc:"Salle ou lieu de la réunion (ex : Hémicycle, Salle Lamartine)."`
		OrganeReuniUID *string    `json:"organe_reuni_uid,omitempty" doc:"Code (PO...) de l'instance qui se réunit (Assemblée entière, commission...)."`
		CompteRenduUID *string    `json:"compte_rendu_uid,omitempty" doc:"Code (CRS...) du compte rendu écrit des débats, utilisable sur /v0/debats/interventions."`
		Objet          *string    `json:"objet,omitempty" doc:"Ordre du jour / sujet de la réunion."`
	}
	type ListReunionsInput struct {
		Legislature int    `query:"legislature" default:"17" example:"17" doc:"Période de l'Assemblée nationale (17 = actuelle depuis 2024). Mettez 0 pour toutes les périodes."`
		OrganeUID   string `query:"organe_uid" example:"PO838901" doc:"Code (PO...) d'une commission ou de l'Assemblée entière (PO838901 = séances publiques en hémicycle). Trouvez les codes sur /v0/organes."`
		Cursor      string `query:"cursor" doc:"Page suivante : laissez vide pour les réunions les plus récentes, puis copiez ici 'next_cursor' de la réponse précédente."`
		Limit       int    `query:"limit" default:"50" minimum:"1" maximum:"200" doc:"Combien de réunions afficher par page (entre 1 et 200, par défaut 50)."`
	}
	type ListReunionsOutput struct {
		Body struct {
			Data       []ReunionItem `json:"data" doc:"Agenda des séances et réunions, de la plus récente à la plus ancienne."`
			NextCursor *string       `json:"next_cursor,omitempty" doc:"Code à recopier dans 'cursor' pour obtenir la page suivante."`
		}
	}
	huma.Register(api, huma.Operation{
		OperationID: "list-reunions",
		Method:      http.MethodGet,
		Path:        "/v0/reunions",
		Summary:     "Agenda des séances publiques et réunions de commissions",
		Description: "Consulte le calendrier passé et à venir des séances dans l'hémicycle et des réunions de commissions, avec le lien (`compte_rendu_uid`) vers la retranscription des débats.",
		Tags:        []string{"Réunions & Débats"},
	}, func(ctx context.Context, in *ListReunionsInput) (*ListReunionsOutput, error) {
		limit := clampLimit(in.Limit)
		rows, err := pool.Query(ctx, `
			SELECT uid, legislature, type_reunion, timestamp_debut, timestamp_fin,
			       lieu_libelle, organe_reuni_uid, compte_rendu_uid, objet
			FROM reunions
			WHERE ($1::smallint IS NULL OR legislature = $1)
			  AND ($2::text IS NULL OR organe_reuni_uid = $2)
			  AND ($3::text IS NULL OR uid < $3)
			ORDER BY timestamp_debut DESC NULLS LAST, uid DESC
			LIMIT $4
		`, int16PtrIfPos(in.Legislature), ptrIfNonEmpty(in.OrganeUID), ptrIfNonEmpty(in.Cursor), limit)
		if err != nil {
			return nil, huma.Error500InternalServerError("database error", err)
		}
		defer rows.Close()

		items := make([]ReunionItem, 0)
		for rows.Next() {
			var it ReunionItem
			if err := rows.Scan(&it.UID, &it.Legislature, &it.TypeReunion, &it.TimestampDebut,
				&it.TimestampFin, &it.LieuLibelle, &it.OrganeReuniUID, &it.CompteRenduUID, &it.Objet); err != nil {
				return nil, huma.Error500InternalServerError("scan error", err)
			}
			items = append(items, it)
		}
		out := &ListReunionsOutput{}
		out.Body.Data = items
		if int32(len(items)) == limit {
			last := items[len(items)-1].UID
			out.Body.NextCursor = &last
		}
		return out, nil
	})

	// --- DEBATS (SYCERON) ---
	type InterventionItem struct {
		IDSyceron      string  `json:"id_syceron" doc:"Numéro unique du paragraphe dans le compte rendu officiel."`
		CompteRenduUID string  `json:"compte_rendu_uid" doc:"Code (CRS...) de la séance publique concernée."`
		OrdreSeance    int32   `json:"ordre_seance" doc:"Position chronologique de cette prise de parole dans la séance (1, 2, 3...)."`
		ActeurUID      *string `json:"acteur_uid,omitempty" doc:"Code (PA...) de la personne qui parle (député, ministre ou président de séance)."`
		RoleDebat      *string `json:"role_debat,omitempty" doc:"Rôle lors de la prise de parole (ex : president, ministre, orateur)."`
		PointODJ       *string `json:"point_odj,omitempty" doc:"Sujet de l'ordre du jour en cours de discussion."`
		Texte          string  `json:"texte" doc:"Retranscription intégrale de ce qui a été dit au micro."`
	}
	type ListInterventionsInput struct {
		CompteRenduUID string `query:"compte_rendu_uid" example:"CRSANR5L17S2025O1N037" doc:"Code d'une séance précise (commence par 'CRS', trouvable dans /v0/reunions) pour lire tous les échanges dans l'ordre."`
		ActeurUID      string `query:"acteur_uid" example:"PA842105" doc:"Code (PA...) d'un député ou ministre pour lire tout ce qu'il a dit dans l'hémicycle. Trouvez-le sur /v0/deputes?q=Nom."`
		Q              string `query:"q" example:"retraites" doc:"Mots-clés prononcés dans l'hémicycle à rechercher (ex : retraites, \"pouvoir d'achat\")."`
		Limit          int    `query:"limit" default:"50" minimum:"1" maximum:"200" doc:"Combien de prises de parole afficher (entre 1 et 200, par défaut 50)."`
	}
	type ListInterventionsOutput struct {
		Body struct {
			Data []InterventionItem `json:"data" doc:"Liste des prises de parole retranscrites mot pour mot."`
		}
	}
	huma.Register(api, huma.Operation{
		OperationID: "list-interventions",
		Method:      http.MethodGet,
		Path:        "/v0/debats/interventions",
		Summary:     "Lire et rechercher ce qui a été dit dans l'hémicycle",
		Description: "Retourne la retranscription officielle mot pour mot des débats en séance publique : permet de retrouver tout ce qu'un député a dit au micro ou toutes les prises de parole sur un thème donné.",
		Tags:        []string{"Réunions & Débats"},
	}, func(ctx context.Context, in *ListInterventionsInput) (*ListInterventionsOutput, error) {
		limit := clampLimit(in.Limit)
		rows, err := pool.Query(ctx, `
			SELECT id_syceron, compte_rendu_uid, ordre_seance, acteur_uid, role_debat, point_odj, texte
			FROM interventions
			WHERE ($1::text IS NULL OR compte_rendu_uid = $1)
			  AND ($2::text IS NULL OR acteur_uid = $2)
			  AND ($3::text IS NULL OR search_vec @@ websearch_to_tsquery('french', $3))
			ORDER BY compte_rendu_uid DESC, ordre_seance ASC
			LIMIT $4
		`, ptrIfNonEmpty(in.CompteRenduUID), ptrIfNonEmpty(in.ActeurUID), ptrIfNonEmpty(in.Q), limit)
		if err != nil {
			return nil, huma.Error500InternalServerError("database error", err)
		}
		defer rows.Close()

		items := make([]InterventionItem, 0)
		for rows.Next() {
			var it InterventionItem
			if err := rows.Scan(&it.IDSyceron, &it.CompteRenduUID, &it.OrdreSeance,
				&it.ActeurUID, &it.RoleDebat, &it.PointODJ, &it.Texte); err != nil {
				return nil, huma.Error500InternalServerError("scan error", err)
			}
			items = append(items, it)
		}
		out := &ListInterventionsOutput{}
		out.Body.Data = items
		return out, nil
	})
}
