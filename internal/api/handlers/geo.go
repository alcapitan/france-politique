package handlers

import (
	"context"
	"net/http"

	"github.com/danielgtaylor/huma/v2"
	"github.com/france-politique/api/internal/api/geo"
)

func RegisterGeo(api huma.API) {
	type FranceMapOutput struct {
		Body geo.FranceMap
	}
	huma.Register(api, huma.Operation{
		OperationID: "get-geo-france",
		Method:      http.MethodGet,
		Path:        "/v0/geo/france",
		Summary:     "Contours SVG simplifiés des départements français",
		Description: "Retourne les tracés vectoriels SVG simplifiés des 96 départements de France métropolitaine et des 5 départements d'outre-mer (DROM).",
		Tags:        []string{"Géographie"},
	}, func(_ context.Context, _ *struct{}) (*FranceMapOutput, error) {
		fm, err := geo.GetFranceMap()
		if err != nil {
			return nil, huma.Error500InternalServerError("failed to load France map", err)
		}
		return &FranceMapOutput{Body: fm}, nil
	})

	type CircoDetailInput struct {
		Departement string `path:"departement" example:"84" doc:"Code du département (ex : 84, 75, 2A, 974)."`
		Numero      string `path:"numero" example:"1" doc:"Numéro de la circonscription législative (ex : 1, 2, 12)."`
	}
	type CircoDetailOutput struct {
		Body geo.CircoDetail
	}
	huma.Register(api, huma.Operation{
		OperationID: "get-geo-circonscription",
		Method:      http.MethodGet,
		Path:        "/v0/geo/circonscriptions/{departement}/{numero}",
		Summary:     "Carte du département, circonscription et liste des communes",
		Description: "Retourne les contours SVG des circonscriptions législatives du département ainsi que la liste triée des communes appartenant à la circonscription demandée.",
		Tags:        []string{"Géographie"},
	}, func(_ context.Context, in *CircoDetailInput) (*CircoDetailOutput, error) {
		detail, ok, err := geo.GetCircoDetail(in.Departement, in.Numero)
		if err != nil {
			return nil, huma.Error500InternalServerError("failed to load circonscription data", err)
		}
		if !ok {
			return nil, huma.Error404NotFound("circonscription not found")
		}
		return &CircoDetailOutput{Body: detail}, nil
	})
}
