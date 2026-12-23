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

func clampLimit(limit int) int32 {
	if limit <= 0 {
		return 50
	}
	if limit > 200 {
		return 200
	}
	return int32(limit)
}

func ptrIfNonEmpty(s string) *string {
	if s == "" {
		return nil
	}
	return &s
}

func int16PtrIfPos(n int) *int16 {
	if n <= 0 {
		return nil
	}
	v := int16(n)
	return &v
}

func int32PtrIfPos(n int) *int32 {
	if n <= 0 {
		return nil
	}
	v := int32(n)
	return &v
}

func RegisterCore(api huma.API, q *sqlc.Queries) {
	// --- DEPUTES ---
	type ListDeputesInput struct {
		Legislature int    `query:"legislature" default:"17" example:"17" doc:"Période de l'Assemblée nationale à consulter : 17 = Assemblée actuelle (élue en 2024), 16 = 2022–2024, 15 = 2017–2022, 14 = 2012–2017. Mettez 0 pour ne pas filtrer par période."`
		Actif       string `query:"actif" enum:",true,false" doc:"Filtrer selon si le député siège actuellement : choisissez 'true' pour uniquement les députés en poste aujourd'hui, 'false' pour ceux dont le mandat est terminé, ou laissez vide pour tous."`
		GroupeUID   string `query:"groupe_uid" example:"PO845413" doc:"Code d'un groupe politique pour ne voir que ses députés (commence par 'PO', ex : PO845413 pour La France insoumise). Vous trouvez tous les codes de groupes sur /v0/groupes."`
		Departement string `query:"departement" example:"84" doc:"Numéro du département où le député est élu (ex : 75 pour Paris, 84 pour le Vaucluse, 2A pour la Corse-du-Sud, 974 pour La Réunion)."`
		Q           string `query:"q" example:"Arnault" doc:"Nom ou prénom du député à rechercher (majuscules/minuscules ignorées, ex : Arnault ou Raphaël)."`
		Cursor      string `query:"cursor" example:"PA842105" doc:"Page suivante : laissez vide pour la 1re page, puis copiez-collez ici la valeur 'next_cursor' affichée à la fin de la réponse précédente."`
		Limit       int    `query:"limit" default:"50" minimum:"1" maximum:"200" doc:"Combien de députés afficher dans la réponse (entre 1 et 200, par défaut 50)."`
	}
	type DeputeItem struct {
		sqlc.ListDeputesRow
		PhotoURL string `json:"photo_url,omitempty" doc:"URL de la photo officielle du député sur assemblee-nationale.fr."`
	}
	type ListDeputesOutput struct {
		Body struct {
			Data       []DeputeItem `json:"data" doc:"Liste des députés correspondant à votre recherche (avec leur code uid, nom, département, circonscription, groupe politique et photo officielle)."`
			NextCursor *string      `json:"next_cursor,omitempty" doc:"Code à recopier dans le paramètre 'cursor' pour obtenir la page suivante. Absent s'il n'y a plus d'autres résultats."`
		}
	}
	huma.Register(api, huma.Operation{
		OperationID: "list-deputes",
		Method:      http.MethodGet,
		Path:        "/v0/deputes",
		Summary:     "Chercher et lister les députés",
		Description: "Point d'entrée idéal pour trouver un député par son nom, son département ou son groupe politique, et récupérer son code d'identification (`uid`, commençant par `PA`) à réutiliser dans les autres endpoints.",
		Tags:        []string{"Acteurs & Députés"},
	}, func(ctx context.Context, in *ListDeputesInput) (*ListDeputesOutput, error) {
		var actif *bool
		if in.Actif == "true" {
			b := true
			actif = &b
		} else if in.Actif == "false" {
			b := false
			actif = &b
		}
		limit := clampLimit(in.Limit)
		rows, err := q.ListDeputes(ctx, sqlc.ListDeputesParams{
			Limit:       limit,
			Legislature: int16PtrIfPos(in.Legislature),
			Actif:       actif,
			GroupeUid:   ptrIfNonEmpty(in.GroupeUID),
			Departement: ptrIfNonEmpty(in.Departement),
			Q:           ptrIfNonEmpty(in.Q),
			Cursor:      ptrIfNonEmpty(in.Cursor),
		})
		if err != nil {
			return nil, huma.Error500InternalServerError("database error", err)
		}
		out := &ListDeputesOutput{}
		items := make([]DeputeItem, len(rows))
		for i, r := range rows {
			var leg int16
			if r.Legislature != nil {
				leg = *r.Legislature
			} else if in.Legislature > 0 {
				leg = int16(in.Legislature)
			}
			items[i] = DeputeItem{
				ListDeputesRow: r,
				PhotoURL:       an.PhotoURL(r.Uid, leg),
			}
		}
		out.Body.Data = items
		if int32(len(rows)) == limit {
			last := rows[len(rows)-1].Uid
			out.Body.NextCursor = &last
		}
		return out, nil
	})

	// --- ACTEUR DETAIL ---
	type ActeurUIDInput struct {
		UID string `path:"uid" example:"PA842105" doc:"Code d'identification de la personne (commence par 'PA', ex : PA842105 pour Raphaël Arnault). Trouvez ce code en cherchant le nom sur /v0/deputes?q=Nom."`
	}
	type ActeurItem struct {
		sqlc.GetActeurByUIDRow
		PhotoURL string `json:"photo_url,omitempty" doc:"URL de la photo officielle du député sur assemblee-nationale.fr."`
	}
	type ActeurDetailOutput struct {
		Body struct {
			Acteur   ActeurItem                   `json:"acteur" doc:"Informations personnelles : civilité, prénom, nom, date/lieu de naissance, profession, photo officielle et lien vers sa déclaration de patrimoine (HATVP)."`
			Adresses []sqlc.ListActeurAdressesRow `json:"adresses" doc:"Coordonnées publiques : e-mail officiel, site web, comptes réseaux sociaux et permanences."`
			Mandats  []sqlc.ListActeurMandatsRow  `json:"mandats" doc:"Historique de toutes ses fonctions : mandats de député, appartenance à un groupe politique, commissions, missions et délégations."`
		}
	}
	huma.Register(api, huma.Operation{
		OperationID: "get-acteur",
		Method:      http.MethodGet,
		Path:        "/v0/acteurs/{uid}",
		Summary:     "Fiche complète d'une personnalité politique",
		Description: "Affiche le profil détaillé d'un député, sénateur ou ministre : identité, profession, liens officiels (e-mail, réseaux sociaux, déclaration d'intérêts HATVP) et tout son parcours (groupes, commissions, fonctions).",
		Tags:        []string{"Acteurs & Députés"},
	}, func(ctx context.Context, in *ActeurUIDInput) (*ActeurDetailOutput, error) {
		act, err := q.GetActeurByUID(ctx, in.UID)
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, huma.Error404NotFound("acteur not found")
		}
		if err != nil {
			return nil, huma.Error500InternalServerError("database error", err)
		}
		adrs, err := q.ListActeurAdresses(ctx, in.UID)
		if err != nil {
			return nil, huma.Error500InternalServerError("database error", err)
		}
		mandats, err := q.ListActeurMandats(ctx, sqlc.ListActeurMandatsParams{ActeurUid: in.UID})
		if err != nil {
			return nil, huma.Error500InternalServerError("database error", err)
		}
		var photoLeg int16
		for _, m := range mandats {
			if m.TypeOrgane == "ASSEMBLEE" && m.Legislature != nil && *m.Legislature > photoLeg {
				photoLeg = *m.Legislature
			}
		}
		out := &ActeurDetailOutput{}
		out.Body.Acteur = ActeurItem{
			GetActeurByUIDRow: act,
			PhotoURL:          an.PhotoURL(act.Uid, photoLeg),
		}
		out.Body.Adresses = adrs
		out.Body.Mandats = mandats
		return out, nil
	})

	// --- DEPUTE COLLABORATEURS ---
	type DeputeCollabInput struct {
		UID         string `path:"uid" example:"PA842105" doc:"Code d'identification du député (commence par 'PA', ex : PA842105). Trouvez-le sur /v0/deputes?q=Nom."`
		Legislature int    `query:"legislature" default:"0" example:"17" doc:"Période souhaitée (17 = actuelle). Laissez 0 pour voir les collaborateurs de toutes les périodes enregistrées."`
	}
	type DeputeCollabOutput struct {
		Body struct {
			Data []sqlc.ListActeurCollaborateursRow `json:"data" doc:"Liste des noms et prénoms des collaborateurs parlementaires travaillant pour ce député."`
		}
	}
	huma.Register(api, huma.Operation{
		OperationID: "list-depute-collaborateurs",
		Method:      http.MethodGet,
		Path:        "/v0/deputes/{uid}/collaborateurs",
		Summary:     "Collaborateurs parlementaires d'un député",
		Description: "Retourne l'équipe déclarée (assistants/collaborateurs parlementaires) qui travaille aux côtés d'un député.",
		Tags:        []string{"Acteurs & Députés"},
	}, func(ctx context.Context, in *DeputeCollabInput) (*DeputeCollabOutput, error) {
		rows, err := q.ListActeurCollaborateurs(ctx, sqlc.ListActeurCollaborateursParams{
			ActeurUid:   in.UID,
			Legislature: int16PtrIfPos(in.Legislature),
		})
		if err != nil {
			return nil, huma.Error500InternalServerError("database error", err)
		}
		out := &DeputeCollabOutput{}
		out.Body.Data = rows
		return out, nil
	})

	// --- DEPUTE VOTES ---
	type DeputeVotesInput struct {
		UID          string `path:"uid" example:"PA842105" doc:"Code d'identification du député (commence par 'PA', ex : PA842105). Trouvez-le sur /v0/deputes?q=Nom."`
		Legislature  int    `query:"legislature" default:"17" example:"17" doc:"Période de l'Assemblée nationale (17 = actuelle depuis 2024). Mettez 0 pour tout l'historique."`
		Position     string `query:"position" enum:",pour,contre,abstention,nonVotant" doc:"Filtrer selon comment le député a voté : 'pour', 'contre', 'abstention', 'nonVotant' (présent mais ne vote pas, ex : président de séance), ou vide pour tout voir."`
		CursorNumero int    `query:"cursor_numero" default:"0" doc:"Page suivante : laissez 0 pour les votes les plus récents, puis recopiez ici 'next_cursor_numero' de la réponse précédente pour remonter dans le temps."`
		Limit        int    `query:"limit" default:"50" minimum:"1" maximum:"200" doc:"Combien de votes afficher par page (entre 1 et 200, par défaut 50)."`
	}
	type DeputeVotesOutput struct {
		Body struct {
			Data       []sqlc.ListDeputeVotesRow `json:"data" doc:"Historique des votes du député (du plus récent au plus ancien), avec l'intitulé du vote, sa position et la position majoritaire de son groupe."`
			NextCursor *int32                    `json:"next_cursor_numero,omitempty" doc:"Numéro à recopier dans 'cursor_numero' pour charger les votes plus anciens."`
		}
	}
	huma.Register(api, huma.Operation{
		OperationID: "list-depute-votes",
		Method:      http.MethodGet,
		Path:        "/v0/deputes/{uid}/votes",
		Summary:     "Comment un député a voté (historique complet)",
		Description: "Affiche chaque vote public auquel le député a participé, du plus récent au plus ancien, en comparant son choix individuel (`position`) avec la consigne majoritaire de son groupe politique (`groupe_position_maj`).",
		Tags:        []string{"Acteurs & Députés"},
	}, func(ctx context.Context, in *DeputeVotesInput) (*DeputeVotesOutput, error) {
		limit := clampLimit(in.Limit)
		rows, err := q.ListDeputeVotes(ctx, sqlc.ListDeputeVotesParams{
			ActeurUid:    in.UID,
			Limit:        limit,
			Legislature:  int16PtrIfPos(in.Legislature),
			Position:     ptrIfNonEmpty(in.Position),
			CursorNumero: int32PtrIfPos(in.CursorNumero),
		})
		if err != nil {
			return nil, huma.Error500InternalServerError("database error", err)
		}
		out := &DeputeVotesOutput{}
		out.Body.Data = rows
		if int32(len(rows)) == limit {
			last := rows[len(rows)-1].Numero
			out.Body.NextCursor = &last
		}
		return out, nil
	})

	// --- ORGANES & GROUPES ---
	type ListOrganesInput struct {
		CodeType    string `query:"code_type" example:"COMPER" doc:"Catégorie d'instance à afficher : 'GP' (groupe politique), 'COMPER' (grande commission permanente : Finances, Lois, Affaires sociales...), 'CNPS' (commission spéciale sur une loi), 'CNPE' (commission d'enquête), 'MISINFO' (mission d'information), 'GOUVERNEMENT', 'MINISTERE', 'GA' (groupe d'amitié avec un pays), 'GE' (groupe d'études). Laissez vide pour tout voir."`
		Legislature int    `query:"legislature" default:"0" example:"17" doc:"Période de l'Assemblée (17 = actuelle). Laissez 0 pour inclure aussi les instances permanentes (ministères, Sénat...)."`
		Actif       string `query:"actif" enum:",true,false" doc:"Filtrer sur les instances qui existent encore aujourd'hui ('true'), celles qui sont terminées/dissoutes ('false'), ou toutes (vide)."`
		Cursor      string `query:"cursor" example:"PO845413" doc:"Page suivante : copiez ici la valeur 'next_cursor' de la réponse précédente."`
		Limit       int    `query:"limit" default:"50" minimum:"1" maximum:"200" doc:"Combien d'instances afficher par page (entre 1 et 200, par défaut 50)."`
	}
	type ListOrganesOutput struct {
		Body struct {
			Data       []sqlc.ListOrganesRow `json:"data" doc:"Liste des instances (groupes, commissions, ministères...) avec leur code uid (PO...), leur nom complet, leur sigle et leurs dates d'existence."`
			NextCursor *string               `json:"next_cursor,omitempty" doc:"Code à recopier dans 'cursor' pour obtenir la page suivante."`
		}
	}
	huma.Register(api, huma.Operation{
		OperationID: "list-organes",
		Method:      http.MethodGet,
		Path:        "/v0/organes",
		Summary:     "Lister les commissions, groupes, missions et ministères",
		Description: "Permet d'explorer toutes les structures collectives de la vie parlementaire (groupes politiques, commissions permanentes, commissions d'enquête, gouvernements, ministères...) et de récupérer leur code `PO...`.",
		Tags:        []string{"Organes & Groupes"},
	}, func(ctx context.Context, in *ListOrganesInput) (*ListOrganesOutput, error) {
		var actif *bool
		if in.Actif == "true" {
			b := true
			actif = &b
		} else if in.Actif == "false" {
			b := false
			actif = &b
		}
		limit := clampLimit(in.Limit)
		rows, err := q.ListOrganes(ctx, sqlc.ListOrganesParams{
			Limit:       limit,
			CodeType:    ptrIfNonEmpty(in.CodeType),
			Legislature: int16PtrIfPos(in.Legislature),
			Actif:       actif,
			Cursor:      ptrIfNonEmpty(in.Cursor),
		})
		if err != nil {
			return nil, huma.Error500InternalServerError("database error", err)
		}
		out := &ListOrganesOutput{}
		out.Body.Data = rows
		if int32(len(rows)) == limit {
			last := rows[len(rows)-1].Uid
			out.Body.NextCursor = &last
		}
		return out, nil
	})

	type ListGroupesInput struct {
		Legislature int    `query:"legislature" default:"17" example:"17" doc:"Période de l'Assemblée nationale (17 = actuelle depuis 2024, 16 = 2022–2024...)."`
		Actif       string `query:"actif" enum:",true,false" doc:"'true' pour uniquement les groupes politiques actuels, 'false' pour les anciens groupes dissous, ou vide pour tous."`
	}
	huma.Register(api, huma.Operation{
		OperationID: "list-groupes",
		Method:      http.MethodGet,
		Path:        "/v0/groupes",
		Summary:     "Lister les groupes politiques de l'Assemblée",
		Description: "Retourne tous les groupes politiques (ex : RN, EPR, LFI-NFP, SOC, DR, Écologiste...) avec leur code `uid` (`PO...`), leur sigle et leur couleur officielle.",
		Tags:        []string{"Organes & Groupes"},
	}, func(ctx context.Context, in *ListGroupesInput) (*ListOrganesOutput, error) {
		gp := "GP"
		var actif *bool
		if in.Actif == "true" {
			b := true
			actif = &b
		} else if in.Actif == "false" {
			b := false
			actif = &b
		}
		rows, err := q.ListOrganes(ctx, sqlc.ListOrganesParams{
			Limit:       100,
			CodeType:    &gp,
			Legislature: int16PtrIfPos(in.Legislature),
			Actif:       actif,
		})
		if err != nil {
			return nil, huma.Error500InternalServerError("database error", err)
		}
		out := &ListOrganesOutput{}
		out.Body.Data = rows
		return out, nil
	})

	type OrganeUIDInput struct {
		UID string `path:"uid" example:"PO845413" doc:"Code d'identification du groupe ou de la commission (commence par 'PO', ex : PO845413 pour LFI-NFP). Trouvez ce code sur /v0/groupes ou /v0/organes."`
	}
	type OrganeMembreItem struct {
		sqlc.ListOrganeMembresRow
		PhotoURL string `json:"photo_url,omitempty" doc:"URL de la photo officielle du membre sur assemblee-nationale.fr."`
	}
	type OrganeDetailOutput struct {
		Body struct {
			Organe  sqlc.GetOrganeByUIDRow `json:"organe" doc:"Informations générales sur le groupe ou la commission (nom, sigle, couleur, dates de début et de fin)."`
			Membres []OrganeMembreItem     `json:"membres" doc:"Liste des membres (président, vice-présidents, membres) actuels et passés."`
		}
	}
	huma.Register(api, huma.Operation{
		OperationID: "get-organe",
		Method:      http.MethodGet,
		Path:        "/v0/organes/{uid}",
		Summary:     "Fiche d'un groupe politique ou d'une commission et ses membres",
		Description: "Affiche les informations d'un groupe politique, d'une commission ou d'une mission ainsi que la liste complète des personnes qui en font (ou en ont fait) partie.",
		Tags:        []string{"Organes & Groupes"},
	}, func(ctx context.Context, in *OrganeUIDInput) (*OrganeDetailOutput, error) {
		org, err := q.GetOrganeByUID(ctx, in.UID)
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, huma.Error404NotFound("organe not found")
		}
		if err != nil {
			return nil, huma.Error500InternalServerError("database error", err)
		}
		membres, err := q.ListOrganeMembres(ctx, sqlc.ListOrganeMembresParams{OrganeUid: &in.UID})
		if err != nil {
			return nil, huma.Error500InternalServerError("database error", err)
		}
		var orgLeg int16
		if org.Legislature != nil {
			orgLeg = *org.Legislature
		}
		items := make([]OrganeMembreItem, len(membres))
		for i, m := range membres {
			items[i] = OrganeMembreItem{
				ListOrganeMembresRow: m,
				PhotoURL:             an.PhotoURL(m.Uid, orgLeg),
			}
		}
		out := &OrganeDetailOutput{}
		out.Body.Organe = org
		out.Body.Membres = items
		return out, nil
	})

	// --- SCRUTINS ---
	type ListScrutinsInput struct {
		Legislature  int    `query:"legislature" default:"17" example:"17" doc:"Période de l'Assemblée nationale (17 = actuelle depuis 2024). Mettez 0 pour toutes les périodes."`
		SortCode     string `query:"sort_code" example:"adopté" doc:"Résultat du vote : tapez 'adopté' pour voir uniquement les textes/amendements votés, 'rejeté' pour ceux qui ont été refusés, ou laissez vide pour tous."`
		Q            string `query:"q" example:"Mayotte" doc:"Mots-clés à rechercher dans le sujet du vote (ex : Mayotte, \"fin de vie\" pour une expression exacte, retraite OR pension, -budget pour exclure un mot)."`
		CursorNumero int    `query:"cursor_numero" default:"0" doc:"Page suivante : laissez 0 pour les votes les plus récents, puis copiez ici 'next_cursor_numero' de la réponse précédente."`
		Limit        int    `query:"limit" default:"50" minimum:"1" maximum:"200" doc:"Combien de votes afficher par page (entre 1 et 200, par défaut 50)."`
	}
	type ListScrutinsOutput struct {
		Body struct {
			Data       []sqlc.ListScrutinsRow `json:"data" doc:"Liste des votes publics (scrutins), du plus récent au plus ancien, avec le titre, la date, le résultat (adopté/rejeté) et le nombre de voix pour/contre/abstention."`
			NextCursor *int32                 `json:"next_cursor_numero,omitempty" doc:"Numéro à recopier dans 'cursor_numero' pour voir les scrutins plus anciens."`
		}
	}
	huma.Register(api, huma.Operation{
		OperationID: "list-scrutins",
		Method:      http.MethodGet,
		Path:        "/v0/scrutins",
		Summary:     "Chercher et lister les votes publics (scrutins)",
		Description: "Un « scrutin public » est un vote officiel enregistré à l'Assemblée nationale où l'on sait précisément comment chaque député présent a voté. Cet endpoint permet de retrouver un vote par mots-clés ou résultat.",
		Tags:        []string{"Scrutins & Votes"},
	}, func(ctx context.Context, in *ListScrutinsInput) (*ListScrutinsOutput, error) {
		limit := clampLimit(in.Limit)
		rows, err := q.ListScrutins(ctx, sqlc.ListScrutinsParams{
			Limit:        limit,
			Legislature:  int16PtrIfPos(in.Legislature),
			SortCode:     ptrIfNonEmpty(in.SortCode),
			Q:            ptrIfNonEmpty(in.Q),
			CursorNumero: int32PtrIfPos(in.CursorNumero),
		})
		if err != nil {
			return nil, huma.Error500InternalServerError("database error", err)
		}
		out := &ListScrutinsOutput{}
		out.Body.Data = rows
		if int32(len(rows)) == limit {
			last := rows[len(rows)-1].Numero
			out.Body.NextCursor = &last
		}
		return out, nil
	})

	type ScrutinUIDInput struct {
		UID string `path:"uid" example:"VTANR5L17V2657" doc:"Code d'identification du vote public (commence par 'VT', ex : VTANR5L17V2657). Trouvez ce code via /v0/scrutins."`
	}
	type ScrutinDetailOutput struct {
		Body struct {
			Scrutin  sqlc.GetScrutinByUIDRow      `json:"scrutin" doc:"Détails du vote : titre, date, qui a demandé le scrutin, résultat final et décompte exact (pour, contre, abstentions, non-votants)."`
			Dossiers []sqlc.ListScrutinDossiersRow `json:"dossiers" doc:"Loi(s) ou dossier(s) législatif(s) directement rattaché(s) à ce vote."`
		}
	}
	huma.Register(api, huma.Operation{
		OperationID: "get-scrutin",
		Method:      http.MethodGet,
		Path:        "/v0/scrutins/{uid}",
		Summary:     "Détail d'un vote public et loi associée",
		Description: "Affiche toutes les informations d'un scrutin public précis (résultat, nombre de votants, majorité requise, qui l'a demandé) ainsi que le dossier législatif concerné.",
		Tags:        []string{"Scrutins & Votes"},
	}, func(ctx context.Context, in *ScrutinUIDInput) (*ScrutinDetailOutput, error) {
		s, err := q.GetScrutinByUID(ctx, in.UID)
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, huma.Error404NotFound("scrutin not found")
		}
		if err != nil {
			return nil, huma.Error500InternalServerError("database error", err)
		}
		dossiers, err := q.ListScrutinDossiers(ctx, in.UID)
		if err != nil {
			return nil, huma.Error500InternalServerError("database error", err)
		}
		out := &ScrutinDetailOutput{}
		out.Body.Scrutin = s
		out.Body.Dossiers = dossiers
		return out, nil
	})

	type ScrutinVotesInput struct {
		UID       string `path:"uid" example:"VTANR5L17V2657" doc:"Code d'identification du vote public (commence par 'VT', ex : VTANR5L17V2657). Trouvez-le sur /v0/scrutins."`
		GroupeUID string `query:"groupe_uid" example:"PO845413" doc:"Code d'un groupe politique (PO...) pour ne voir que les votes des députés de ce groupe. Laissez vide pour voir tous les groupes."`
		Position  string `query:"position" enum:",pour,contre,abstention,nonVotant" doc:"Filtrer sur un choix précis : 'pour', 'contre', 'abstention' ou 'nonVotant'. Laissez vide pour tout afficher."`
	}
	type ScrutinVotesOutput struct {
		Body struct {
			Data []sqlc.ListScrutinVotesRow `json:"data" doc:"Liste nominative de chaque député ayant pris part au vote, avec son groupe, son choix ('position') et le choix majoritaire de son groupe."`
		}
	}
	huma.Register(api, huma.Operation{
		OperationID: "list-scrutin-votes",
		Method:      http.MethodGet,
		Path:        "/v0/scrutins/{uid}/votes",
		Summary:     "Qui a voté quoi sur un scrutin précis",
		Description: "Retourne le vote individuel de chaque député sur un scrutin donné (permet de voir par exemple quels députés d'un groupe ont voté contre la ligne majoritaire de leur propre groupe).",
		Tags:        []string{"Scrutins & Votes"},
	}, func(ctx context.Context, in *ScrutinVotesInput) (*ScrutinVotesOutput, error) {
		rows, err := q.ListScrutinVotes(ctx, sqlc.ListScrutinVotesParams{
			ScrutinUid: in.UID,
			GroupeUid:  ptrIfNonEmpty(in.GroupeUID),
			Position:   ptrIfNonEmpty(in.Position),
		})
		if err != nil {
			return nil, huma.Error500InternalServerError("database error", err)
		}
		out := &ScrutinVotesOutput{}
		out.Body.Data = rows
		return out, nil
	})

	// --- DOSSIERS & DOCUMENTS ---
	type ListDossiersInput struct {
		Legislature int    `query:"legislature" default:"17" example:"17" doc:"Période de l'Assemblée nationale (17 = actuelle depuis 2024). Mettez 0 pour toutes les périodes."`
		Q           string `query:"q" example:"fin de vie" doc:"Mots-clés à rechercher dans le titre de la loi (ex : logement, \"fin de vie\", budget)."`
		Cursor      string `query:"cursor" example:"DLR5L17N51670" doc:"Page suivante : laissez vide pour la 1re page, puis copiez ici la valeur 'next_cursor' de la réponse précédente."`
		Limit       int    `query:"limit" default:"50" minimum:"1" maximum:"200" doc:"Combien de lois/dossiers afficher par page (entre 1 et 200, par défaut 50)."`
	}
	type ListDossiersOutput struct {
		Body struct {
			Data       []sqlc.ListDossiersRow `json:"data" doc:"Liste des lois et dossiers parlementaires avec leur code uid (DLR...), leur titre et le type de procédure."`
			NextCursor *string                `json:"next_cursor,omitempty" doc:"Code à recopier dans 'cursor' pour obtenir la page suivante."`
		}
	}
	huma.Register(api, huma.Operation{
		OperationID: "list-dossiers",
		Method:      http.MethodGet,
		Path:        "/v0/dossiers",
		Summary:     "Chercher une loi ou un dossier parlementaire",
		Description: "Permet de trouver un projet de loi (proposé par le Gouvernement), une proposition de loi (proposée par des députés/sénateurs) ou un rapport, afin d'obtenir son code `DLR...` et suivre son parcours.",
		Tags:        []string{"Dossiers & Documents"},
	}, func(ctx context.Context, in *ListDossiersInput) (*ListDossiersOutput, error) {
		limit := clampLimit(in.Limit)
		rows, err := q.ListDossiers(ctx, sqlc.ListDossiersParams{
			Limit:       limit,
			Legislature: int16PtrIfPos(in.Legislature),
			Q:           ptrIfNonEmpty(in.Q),
			Cursor:      ptrIfNonEmpty(in.Cursor),
		})
		if err != nil {
			return nil, huma.Error500InternalServerError("database error", err)
		}
		out := &ListDossiersOutput{}
		out.Body.Data = rows
		if int32(len(rows)) == limit {
			last := rows[len(rows)-1].Uid
			out.Body.NextCursor = &last
		}
		return out, nil
	})

	type DossierUIDInput struct {
		UID string `path:"uid" example:"DLR5L17N51670" doc:"Code d'identification de la loi / du dossier (commence par 'DLR', ex : DLR5L17N51670 pour la loi Fin de vie). Trouvez ce code en cherchant le titre sur /v0/dossiers?q=titre."`
	}
	type DossierDetailOutput struct {
		Body struct {
			Dossier   sqlc.GetDossierByUIDRow        `json:"dossier" doc:"Fiche d'identité de la loi : titre, type de procédure et lien vers le dossier au Sénat."`
			Actes     []sqlc.ListDossierActesRow     `json:"actes" doc:"Toutes les étapes chronologiques de la navette parlementaire (1re lecture AN/Sénat, commission, CMP, 2e lecture, Conseil constitutionnel, promulgation)."`
			Documents []sqlc.ListDossierDocumentsRow `json:"documents" doc:"Toutes les versions successives du texte de loi, des rapports et des avis déposés au fil du parcours."`
			Scrutins  []sqlc.ListDossierScrutinsRow  `json:"scrutins" doc:"Votes publics (scrutins) officiellement rattachés aux grandes étapes de cette loi."`
		}
	}
	huma.Register(api, huma.Operation{
		OperationID: "get-dossier",
		Method:      http.MethodGet,
		Path:        "/v0/dossiers/{uid}",
		Summary:     "Suivre la navette parlementaire complète d'une loi",
		Description: `Retourne tout le parcours d'une loi, de son dépôt initial jusqu'à sa promulgation, pour suivre chaque aller-retour entre l'Assemblée nationale et le Sénat (**navette parlementaire**) :

- **` + "`actes`" + `** : liste chronologique (` + "`ordre`" + `) de chaque étape. Le début du champ ` + "`code_acte`" + ` indique où se trouve la loi :
  - ` + "`AN1`" + ` / ` + "`SN1`" + ` : 1er examen à l'Assemblée nationale / au Sénat
  - ` + "`ANLUNI`" + ` : examen en une seule lecture
  - ` + "`CMP`" + ` : Commission mixte paritaire (7 députés + 7 sénateurs tentent un compromis)
  - ` + "`AN2`" + ` / ` + "`SN2`" + ` : 2e examen à l'Assemblée / au Sénat
  - ` + "`ANNLEC`" + ` / ` + "`SNNLEC`" + ` : nouvelle lecture en cas de désaccord après la CMP
  - ` + "`ANLDEF`" + ` : dernier mot donné à l'Assemblée nationale
  - ` + "`CC`" + ` : contrôle par le Conseil constitutionnel
  - ` + "`PROM`" + ` : signature et publication officielle de la loi (promulgation)
- **` + "`documents`" + `** : versions successives du texte, rapports et avis.
- **` + "`scrutins`" + `** : votes publics liés à la loi.`,
		Tags: []string{"Dossiers & Documents"},
	}, func(ctx context.Context, in *DossierUIDInput) (*DossierDetailOutput, error) {
		d, err := q.GetDossierByUID(ctx, in.UID)
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, huma.Error404NotFound("dossier not found")
		}
		if err != nil {
			return nil, huma.Error500InternalServerError("database error", err)
		}
		actes, err := q.ListDossierActes(ctx, in.UID)
		if err != nil {
			return nil, huma.Error500InternalServerError("database error", err)
		}
		docs, err := q.ListDossierDocuments(ctx, &in.UID)
		if err != nil {
			return nil, huma.Error500InternalServerError("database error", err)
		}
		scrutins, err := q.ListDossierScrutins(ctx, in.UID)
		if err != nil {
			return nil, huma.Error500InternalServerError("database error", err)
		}
		out := &DossierDetailOutput{}
		out.Body.Dossier = d
		out.Body.Actes = actes
		out.Body.Documents = docs
		out.Body.Scrutins = scrutins
		return out, nil
	})

	type DocumentUIDInput struct {
		UID string `path:"uid" example:"PIONANR5L16B0097" doc:"Code d'identification du document (ex : PIONANR5L16B0097). Trouvez ce code dans la liste 'documents' retournée par /v0/dossiers/{uid}."`
	}
	type DocumentOutput struct {
		Body sqlc.GetDocumentByUIDRow
	}
	huma.Register(api, huma.Operation{
		OperationID: "get-document",
		Method:      http.MethodGet,
		Path:        "/v0/documents/{uid}",
		Summary:     "Fiche d'un texte de loi, rapport ou avis",
		Description: "Retourne la fiche descriptive d'un document précis (titre, date de dépôt, statut d'adoption, dossier législatif rattaché). Le texte complet au format HTML/PDF est directement consultable sur `https://www.assemblee-nationale.fr/dyn/opendata/{uid}.html`.",
		Tags:        []string{"Dossiers & Documents"},
	}, func(ctx context.Context, in *DocumentUIDInput) (*DocumentOutput, error) {
		doc, err := q.GetDocumentByUID(ctx, in.UID)
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, huma.Error404NotFound("document not found")
		}
		if err != nil {
			return nil, huma.Error500InternalServerError("database error", err)
		}
		return &DocumentOutput{Body: doc}, nil
	})
}
