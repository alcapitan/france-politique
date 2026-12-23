package api

import (
	"log/slog"
	"net/http"
	"time"

	"github.com/danielgtaylor/huma/v2"
	"github.com/danielgtaylor/huma/v2/adapters/humachi"
	"github.com/france-politique/api/internal/api/handlers"
	"github.com/france-politique/api/internal/api/middleware"
	"github.com/france-politique/api/internal/api/web"
	"github.com/france-politique/api/internal/db/sqlc"
	"github.com/go-chi/chi/v5"
	chimw "github.com/go-chi/chi/v5/middleware"
	"github.com/jackc/pgx/v5/pgxpool"
)

type Config struct {
	CacheTTL     time.Duration
	RateLimitRPS float64
}

func NewRouter(pool *pgxpool.Pool, logger *slog.Logger, cfg Config) http.Handler {
	r := chi.NewRouter()
	r.Use(chimw.RealIP)
	r.Use(chimw.Recoverer)
	r.Use(chimw.Compress(5))
	r.Use(corsMiddleware)

	rl := middleware.NewIPRateLimiter(cfg.RateLimitRPS, int(cfg.RateLimitRPS*2))
	r.Use(rl.Middleware)

	cache := middleware.NewResponseCache(2000, cfg.CacheTTL)
	r.Use(cache.Middleware)

	r.Get("/", web.IndexHandler())
	r.Handle("/assets/*", web.AssetsHandler())

	r.Get("/healthz", func(w http.ResponseWriter, r *http.Request) {
		if err := pool.Ping(r.Context()); err != nil {
			http.Error(w, `{"status":"degraded"}`, http.StatusServiceUnavailable)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"status":"ok"}`))
	})

	humaCfg := huma.DefaultConfig("France Politique API", "0.3.0")
	humaCfg.Info.Description = `API publique et gratuite permettant de consulter simplement les données officielles de l'Assemblée nationale ([data.assemblee-nationale.fr](https://data.assemblee-nationale.fr)) : députés, groupes politiques, votes, lois, amendements, questions au gouvernement et débats.

### Mode d'emploi rapide (même sans être expert en politique ni en informatique)
1. **Comment trouver le code d'un député ?** Appelez ` + "`GET /v0/deputes?q=Nom`" + ` (ex : ` + "`q=Arnault`" + `). Dans la réponse, repérez le champ ` + "`uid`" + ` (qui commence par ` + "`PA`" + `, par exemple ` + "`PA842105`" + `). Vous pourrez ensuite utiliser ce code dans toutes les autres routes (ses votes, ses statistiques, ses collaborateurs, ses amendements...).
2. **Comment trouver le code d'un groupe politique ?** Appelez ` + "`GET /v0/groupes`" + ` pour obtenir la liste des groupes (RN, LFI-NFP, EPR, PS, LR...) et leur code ` + "`uid`" + ` (qui commence par ` + "`PO`" + `).
3. **Qu'est-ce qu'une « législature » ?** C'est la période de mandat d'une Assemblée nationale entre deux élections législatives : ` + "`17`" + ` = Assemblée actuelle (élue en 2024), ` + "`16`" + ` = 2022–2024, ` + "`15`" + ` = 2017–2022, ` + "`14`" + ` = 2012–2017.
4. **Comment voir la page suivante d'une liste ?** Quand il y a plus de résultats que la limite demandée, la réponse contient un champ ` + "`next_cursor`" + ` (ou ` + "`next_cursor_numero`" + `). Copiez cette valeur dans le paramètre ` + "`cursor`" + ` (ou ` + "`cursor_numero`" + `) de votre appel suivant.
5. **Comment suivre le parcours d'une loi (navette parlementaire) ?** Cherchez d'abord la loi avec ` + "`GET /v0/dossiers?q=fin de vie`" + `, récupérez son code ` + "`DLR...`" + `, puis appelez ` + "`GET /v0/dossiers/{uid}`" + ` pour voir chaque aller-retour entre l'Assemblée nationale et le Sénat jusqu'à la promulgation.`
	humaCfg.Servers = []*huma.Server{
		{URL: "https://france-politique.alcapitan.me", Description: "Production"},
		{URL: "http://localhost:8080", Description: "Développement local"},
	}
	humaCfg.DocsPath = "/docs"

	api := humachi.New(r, humaCfg)
	q := sqlc.New(pool)

	handlers.RegisterCore(api, q)
	handlers.RegisterStats(api, q)
	handlers.RegisterExtended(api, pool)
	handlers.RegisterGeo(api)

	return r
}

func corsMiddleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Access-Control-Allow-Origin", "*")
		w.Header().Set("Access-Control-Allow-Methods", "GET, OPTIONS")
		w.Header().Set("Access-Control-Allow-Headers", "Accept, Content-Type, If-None-Match")
		if r.Method == http.MethodOptions {
			w.WriteHeader(http.StatusNoContent)
			return
		}
		next.ServeHTTP(w, r)
	})
}
