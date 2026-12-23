package ingest

import (
	"archive/zip"
	"context"
	"encoding/json"
	"encoding/xml"
	"errors"
	"fmt"
	"io"
	"os"
	"strings"

	"github.com/france-politique/api/internal/an"
	"github.com/jackc/pgx/v5"
)

func (r *Runner) RefreshStats(ctx context.Context) error {
	views := []string{
		"mv_depute_stats_votes",
		"mv_groupes_proximite",
		"mv_depute_activite",
	}
	for _, v := range views {
		r.Logger.Info("refreshing materialized view", "view", v)
		// Try CONCURRENTLY first, fallback to standard refresh if unpopulated
		if _, err := r.Pool.Exec(ctx, "REFRESH MATERIALIZED VIEW CONCURRENTLY "+v); err != nil {
			if _, err2 := r.Pool.Exec(ctx, "REFRESH MATERIALIZED VIEW "+v); err2 != nil {
				return fmt.Errorf("refresh %s: %w", v, err2)
			}
		}
	}
	r.Logger.Info("all materialized views refreshed")
	return nil
}

func (r *Runner) SyncReunions(ctx context.Context, legislature int16) error {
	url := fmt.Sprintf("https://data.assemblee-nationale.fr/static/openData/repository/%d/vp/reunions/Agenda.json.zip", legislature)
	sourceKey := fmt.Sprintf("reunions_l%d", legislature)

	dl, err := r.StartRun(ctx, sourceKey, url, &legislature)
	if errors.Is(err, ErrNotModified) {
		return nil
	}
	if err != nil {
		return err
	}
	defer os.Remove(dl.TempFilePath)

	zr, err := zip.OpenReader(dl.TempFilePath)
	if err != nil {
		r.FailRun(ctx, dl.RunID, err)
		return err
	}
	defer zr.Close()

	batch := &pgx.Batch{}
	flush := func() error {
		if batch.Len() == 0 {
			return nil
		}
		br := r.Pool.SendBatch(ctx, batch)
		defer br.Close()
		for i := 0; i < batch.Len(); i++ {
			if _, err := br.Exec(); err != nil {
				return err
			}
		}
		batch = &pgx.Batch{}
		return nil
	}

	total := 0
	for _, f := range zr.File {
		if f.FileInfo().IsDir() || !strings.HasSuffix(f.Name, ".json") {
			continue
		}
		raw, err := readZipFile(f)
		if err != nil {
			r.FailRun(ctx, dl.RunID, err)
			return err
		}
		var env an.ReunionEnvelope
		if err := json.Unmarshal(raw, &env); err != nil {
			continue
		}
		re := env.Reunion
		if re.UID.Str() == "" {
			continue
		}
		var lieuCode, lieuLib, etat, objet *string
		if re.Lieu != nil {
			lieuCode = re.Lieu.LieuRef.Ptr()
			lieuLib = re.Lieu.LibelleLong.Ptr()
		}
		if re.CycleDeVie != nil {
			etat = re.CycleDeVie.Etat.Ptr()
		}
		if re.ODJ != nil && re.ODJ.ConvocationODJ != nil && len(re.ODJ.ConvocationODJ.Item) > 0 {
			var parts []string
			for _, it := range re.ODJ.ConvocationODJ.Item {
				if it.Str() != "" {
					parts = append(parts, it.Str())
				}
			}
			objet = nilIfEmpty(strings.Join(parts, " | "))
		}

		batch.Queue(`
			INSERT INTO reunions (
				uid, legislature, type_reunion, timestamp_debut, timestamp_fin,
				lieu_code, lieu_libelle, organe_reuni_uid, session_ref, compte_rendu_uid,
				etat, objet, updated_at
			) VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,NOW())
			ON CONFLICT (uid) DO UPDATE SET
				type_reunion = EXCLUDED.type_reunion,
				timestamp_debut = EXCLUDED.timestamp_debut,
				timestamp_fin = EXCLUDED.timestamp_fin,
				lieu_code = EXCLUDED.lieu_code,
				lieu_libelle = EXCLUDED.lieu_libelle,
				organe_reuni_uid = EXCLUDED.organe_reuni_uid,
				session_ref = EXCLUDED.session_ref,
				compte_rendu_uid = EXCLUDED.compte_rendu_uid,
				etat = EXCLUDED.etat,
				objet = EXCLUDED.objet,
				updated_at = NOW()
		`,
			re.UID.Str(), legislature, re.XsiType.Ptr(),
			re.TimestampDebut.TimePtr(), re.TimestampFin.TimePtr(),
			lieuCode, lieuLib, re.OrganeReuniRef.Ptr(), re.SessionRef.Ptr(),
			re.CompteRenduRef.Ptr(), etat, objet,
		)

		if re.ODJ != nil && re.ODJ.PointsODJ != nil {
			for _, pt := range re.ODJ.PointsODJ.PointODJ {
				if pt.DossiersLegislatifsRefs != nil {
					for _, dr := range pt.DossiersLegislatifsRefs.DossierRef {
						if dr.Str() == "" {
							continue
						}
						batch.Queue(`
							INSERT INTO reunions_dossiers (reunion_uid, dossier_uid)
							VALUES ($1,$2) ON CONFLICT DO NOTHING
						`, re.UID.Str(), dr.Str())
					}
				}
			}
		}

		total++
		if batch.Len() >= 500 {
			if err := flush(); err != nil {
				r.FailRun(ctx, dl.RunID, err)
				return err
			}
		}
	}
	if err := flush(); err != nil {
		r.FailRun(ctx, dl.RunID, err)
		return err
	}
	r.FinishRun(ctx, dl.RunID, total)
	r.Logger.Info("reunions sync complete", "items", total)
	return nil
}

func (r *Runner) SyncQuestions(ctx context.Context, legislature int16) error {
	sources := []struct {
		key  string
		path string
		typ  string
	}{
		{"qg", "questions/questions_gouvernement/Questions_gouvernement.json.zip", "QG"},
		{"qosd", "questions/questions_orales_sans_debat/Questions_orales_sans_debat.json.zip", "QOSD"},
		{"qe", "questions/questions_ecrites/Questions_ecrites.json.zip", "QE"},
	}

	for _, src := range sources {
		url := fmt.Sprintf("https://data.assemblee-nationale.fr/static/openData/repository/%d/%s", legislature, src.path)
		sourceKey := fmt.Sprintf("questions_%s_l%d", src.key, legislature)

		dl, err := r.StartRun(ctx, sourceKey, url, &legislature)
		if errors.Is(err, ErrNotModified) {
			continue
		}
		if err != nil {
			return err
		}

		if err := r.ingestQuestionsZip(ctx, dl, legislature, src.typ); err != nil {
			os.Remove(dl.TempFilePath)
			r.FailRun(ctx, dl.RunID, err)
			return err
		}
		os.Remove(dl.TempFilePath)
	}
	return nil
}

func (r *Runner) ingestQuestionsZip(ctx context.Context, dl *DownloadResult, legislature int16, defaultType string) error {
	zr, err := zip.OpenReader(dl.TempFilePath)
	if err != nil {
		return err
	}
	defer zr.Close()

	batch := &pgx.Batch{}
	flush := func() error {
		if batch.Len() == 0 {
			return nil
		}
		br := r.Pool.SendBatch(ctx, batch)
		defer br.Close()
		for i := 0; i < batch.Len(); i++ {
			if _, err := br.Exec(); err != nil {
				return err
			}
		}
		batch = &pgx.Batch{}
		return nil
	}

	total := 0
	for _, f := range zr.File {
		if f.FileInfo().IsDir() || !strings.HasSuffix(f.Name, ".json") {
			continue
		}
		raw, err := readZipFile(f)
		if err != nil {
			return err
		}
		var env an.QuestionEnvelope
		if err := json.Unmarshal(raw, &env); err != nil {
			continue
		}
		q := env.Question
		if q.UID.Str() == "" {
			continue
		}
		typ := q.Type.Str()
		if typ == "" {
			typ = defaultType
		}
		leg := legislature
		if lp := q.Identifiant.Legislature.Int16Ptr(); lp != nil {
			leg = *lp
		}

		var minUID, minLib, rubrique, titre, texteQ, texteR, motifCloture *string
		var dateDepot, dateReponse, dateCloture any
		if q.MinInt != nil {
			minUID = q.MinInt.OrganeRef.Ptr()
			minLib = q.MinInt.Developpe.Ptr()
			if minLib == nil {
				minLib = q.MinInt.Abrege.Ptr()
			}
		}
		if q.IndexationAN != nil {
			rubrique = q.IndexationAN.Rubrique.Ptr()
			if q.IndexationAN.Analyse != nil && len(q.IndexationAN.Analyse.Analyse) > 0 {
				titre = q.IndexationAN.Analyse.Analyse[0].Ptr()
			}
		}
		if q.TextesQuestion != nil && len(q.TextesQuestion.TexteQuestion) > 0 {
			tq := q.TextesQuestion.TexteQuestion[0]
			texteQ = tq.Texte.Ptr()
			if tq.InfoJO != nil {
				dateDepot = tq.InfoJO.DateJO.DatePtr()
			}
		}
		if q.TextesReponse != nil && len(q.TextesReponse.TexteReponse) > 0 {
			tr := q.TextesReponse.TexteReponse[0]
			texteR = tr.Texte.Ptr()
			if tr.InfoJO != nil {
				dateReponse = tr.InfoJO.DateJO.DatePtr()
			}
		}
		if q.Cloture != nil {
			dateCloture = q.Cloture.DateCloture.DatePtr()
			motifCloture = q.Cloture.LibelleCloture.Ptr()
		}

		batch.Queue(`
			INSERT INTO questions (
				uid, legislature, type_question, numero,
				auteur_acteur_uid, auteur_mandat_uid, auteur_groupe_uid,
				ministere_uid, ministere_libelle, rubrique, titre,
				date_depot, date_reponse, date_cloture, motif_cloture,
				texte_question, texte_reponse, updated_at
			) VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13,$14,$15,$16,$17,NOW())
			ON CONFLICT (uid) DO UPDATE SET
				ministere_uid = EXCLUDED.ministere_uid,
				ministere_libelle = EXCLUDED.ministere_libelle,
				rubrique = EXCLUDED.rubrique,
				titre = EXCLUDED.titre,
				date_depot = EXCLUDED.date_depot,
				date_reponse = EXCLUDED.date_reponse,
				date_cloture = EXCLUDED.date_cloture,
				motif_cloture = EXCLUDED.motif_cloture,
				texte_question = EXCLUDED.texte_question,
				texte_reponse = EXCLUDED.texte_reponse,
				updated_at = NOW()
		`,
			q.UID.Str(), leg, typ, q.Identifiant.Numero.Ptr(),
			q.Auteur.Identite.ActeurRef.Ptr(), q.Auteur.Identite.MandatRef.Ptr(), q.Auteur.Groupe.OrganeRef.Ptr(),
			minUID, minLib, rubrique, titre,
			dateDepot, dateReponse, dateCloture, motifCloture,
			texteQ, texteR,
		)
		total++
		if batch.Len() >= 500 {
			if err := flush(); err != nil {
				return err
			}
		}
	}
	if err := flush(); err != nil {
		return err
	}
	r.FinishRun(ctx, dl.RunID, total)
	r.Logger.Info("questions sync complete", "type", defaultType, "items", total)
	return nil
}

// SyncDebats parses syseron.xml.zip in streaming XML mode.
func (r *Runner) SyncDebats(ctx context.Context, legislature int16) error {
	url := fmt.Sprintf("https://data.assemblee-nationale.fr/static/openData/repository/%d/vp/syceronbrut/syseron.xml.zip", legislature)
	sourceKey := fmt.Sprintf("debats_l%d", legislature)

	dl, err := r.StartRun(ctx, sourceKey, url, &legislature)
	if errors.Is(err, ErrNotModified) {
		return nil
	}
	if err != nil {
		return err
	}
	defer os.Remove(dl.TempFilePath)

	zr, err := zip.OpenReader(dl.TempFilePath)
	if err != nil {
		r.FailRun(ctx, dl.RunID, err)
		return err
	}
	defer zr.Close()

	total := 0
	for _, f := range zr.File {
		if f.FileInfo().IsDir() || !strings.HasSuffix(f.Name, ".xml") {
			continue
		}
		rc, err := f.Open()
		if err != nil {
			r.FailRun(ctx, dl.RunID, err)
			return err
		}
		err = r.parseSyceronXML(ctx, rc, legislature)
		rc.Close()
		if err != nil {
			r.Logger.Warn("skipping syceron xml", "file", f.Name, "err", err)
			continue
		}
		total++
	}
	r.FinishRun(ctx, dl.RunID, total)
	r.Logger.Info("debats sync complete", "comptes_rendus", total)
	return nil
}

func (r *Runner) parseSyceronXML(ctx context.Context, rd io.Reader, defaultLeg int16) error {
	dec := xml.NewDecoder(rd)

	var (
		crUID, seanceRef, sessionRef, dateSeance, dateJour, sessionLib, etat string
		numSeance                                                            int32
		leg                                                                  = defaultLeg
		currentPoint                                                         string
		crInserted                                                           bool
	)

	batch := &pgx.Batch{}
	flush := func() error {
		if batch.Len() == 0 {
			return nil
		}
		br := r.Pool.SendBatch(ctx, batch)
		defer br.Close()
		for i := 0; i < batch.Len(); i++ {
			if _, err := br.Exec(); err != nil {
				return err
			}
		}
		batch = &pgx.Batch{}
		return nil
	}

	ensureCR := func() error {
		if crInserted || crUID == "" {
			return nil
		}
		crInserted = true
		_, err := r.Pool.Exec(ctx, `
			INSERT INTO comptes_rendus (
				uid, legislature, seance_uid, session_ref, date_seance,
				date_seance_jour, num_seance, session_libelle, etat, updated_at
			) VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,NOW())
			ON CONFLICT (uid) DO UPDATE SET
				seance_uid = EXCLUDED.seance_uid,
				date_seance = EXCLUDED.date_seance,
				etat = EXCLUDED.etat,
				updated_at = NOW()
		`, crUID, leg, nilIfEmpty(seanceRef), nilIfEmpty(sessionRef),
			an.String(dateSeance).TimePtr(), nilIfEmpty(dateJour), numSeance,
			nilIfEmpty(sessionLib), nilIfEmpty(etat))
		return err
	}

	for {
		tok, err := dec.Token()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			return err
		}
		se, ok := tok.(xml.StartElement)
		if !ok {
			continue
		}
		switch se.Name.Local {
		case "uid":
			if crUID == "" {
				var s string
				_ = dec.DecodeElement(&s, &se)
				crUID = strings.TrimSpace(s)
			}
		case "seanceRef":
			var s string
			_ = dec.DecodeElement(&s, &se)
			seanceRef = strings.TrimSpace(s)
		case "sessionRef":
			var s string
			_ = dec.DecodeElement(&s, &se)
			sessionRef = strings.TrimSpace(s)
		case "dateSeance":
			var s string
			_ = dec.DecodeElement(&s, &se)
			dateSeance = strings.TrimSpace(s)
		case "dateSeanceJour":
			var s string
			_ = dec.DecodeElement(&s, &se)
			dateJour = strings.TrimSpace(s)
		case "numSeance":
			var s string
			_ = dec.DecodeElement(&s, &se)
			numSeance = an.String(s).Int32()
		case "legislature":
			var s string
			_ = dec.DecodeElement(&s, &se)
			if lp := an.String(s).Int16Ptr(); lp != nil {
				leg = *lp
			}
		case "session":
			if sessionLib == "" {
				var s string
				_ = dec.DecodeElement(&s, &se)
				sessionLib = strings.TrimSpace(s)
			}
		case "etat":
			var s string
			_ = dec.DecodeElement(&s, &se)
			etat = strings.TrimSpace(s)
		case "point":
			for _, a := range se.Attr {
				if a.Name.Local == "code_grammaire" && strings.Contains(a.Value, "TITRE") {
					currentPoint = ""
				}
			}
		case "paragraphe":
			if err := ensureCR(); err != nil {
				return err
			}
			var idSyc, actUID, mandUID, roleDebat, codeGram string
			var ordre int32
			for _, a := range se.Attr {
				switch a.Name.Local {
				case "id_syceron":
					idSyc = a.Value
				case "id_acteur":
					if strings.HasPrefix(a.Value, "PA") {
						actUID = a.Value
					}
				case "id_mandat":
					if strings.HasPrefix(a.Value, "PM") {
						mandUID = a.Value
					}
				case "roledebat":
					roleDebat = a.Value
				case "code_grammaire":
					codeGram = a.Value
				case "ordre_absolu_seance":
					ordre = an.String(a.Value).Int32()
				}
			}
			var para struct {
				Texte string `xml:"texte"`
			}
			if err := dec.DecodeElement(&para, &se); err != nil {
				continue
			}
			txt := strings.TrimSpace(para.Texte)
			if txt == "" || idSyc == "" {
				continue
			}
			batch.Queue(`
				INSERT INTO interventions (
					compte_rendu_uid, id_syceron, ordre_seance, acteur_uid, mandat_uid,
					role_debat, code_grammaire, point_odj, texte
				) VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9)
				ON CONFLICT (compte_rendu_uid, id_syceron) DO UPDATE SET
					texte = EXCLUDED.texte,
					acteur_uid = EXCLUDED.acteur_uid
			`, crUID, idSyc, ordre, nilIfEmpty(actUID), nilIfEmpty(mandUID),
				nilIfEmpty(roleDebat), nilIfEmpty(codeGram), nilIfEmpty(currentPoint), txt)
			if batch.Len() >= 500 {
				if err := flush(); err != nil {
					return err
				}
			}
		}
	}
	if err := ensureCR(); err != nil {
		return err
	}
	return flush()
}

// SyncAmendements streams Amendements.json.zip (~373MB) entry by entry to keep memory low.
func (r *Runner) SyncAmendements(ctx context.Context, legislature int16) error {
	url := fmt.Sprintf("https://data.assemblee-nationale.fr/static/openData/repository/%d/loi/amendements_div_legis/Amendements.json.zip", legislature)
	sourceKey := fmt.Sprintf("amendements_l%d", legislature)

	dl, err := r.StartRun(ctx, sourceKey, url, &legislature)
	if errors.Is(err, ErrNotModified) {
		return nil
	}
	if err != nil {
		return err
	}
	defer os.Remove(dl.TempFilePath)

	zr, err := zip.OpenReader(dl.TempFilePath)
	if err != nil {
		r.FailRun(ctx, dl.RunID, err)
		return err
	}
	defer zr.Close()

	batch := &pgx.Batch{}
	flush := func() error {
		if batch.Len() == 0 {
			return nil
		}
		br := r.Pool.SendBatch(ctx, batch)
		defer br.Close()
		for i := 0; i < batch.Len(); i++ {
			if _, err := br.Exec(); err != nil {
				return err
			}
		}
		batch = &pgx.Batch{}
		return nil
	}

	total := 0
	for _, f := range zr.File {
		if f.FileInfo().IsDir() || !strings.HasSuffix(f.Name, ".json") {
			continue
		}
		raw, err := readZipFile(f)
		if err != nil {
			r.FailRun(ctx, dl.RunID, err)
			return err
		}
		am, err := parseAmendementJSON(raw)
		if err != nil || am.UID.Str() == "" {
			continue
		}
		queueAmendement(batch, am, legislature)
		total++
		if batch.Len() >= 500 {
			if err := flush(); err != nil {
				r.FailRun(ctx, dl.RunID, err)
				return err
			}
		}
	}
	if err := flush(); err != nil {
		r.FailRun(ctx, dl.RunID, err)
		return err
	}
	r.FinishRun(ctx, dl.RunID, total)
	r.Logger.Info("amendements sync complete", "items", total)
	return nil
}

func parseAmendementJSON(raw []byte) (*an.Amendement, error) {
	var env an.AmendementEnvelope
	if err := json.Unmarshal(raw, &env); err == nil && env.Amendement != nil && env.Amendement.UID.Str() != "" {
		return env.Amendement, nil
	}
	// Fallback for /dyn/opendata/<UID>.json (no envelope)
	var direct an.Amendement
	if err := json.Unmarshal(raw, &direct); err != nil {
		return nil, err
	}
	return &direct, nil
}

func queueAmendement(batch *pgx.Batch, am *an.Amendement, defaultLeg int16) {
	leg := defaultLeg
	if lp := am.Legislature.Int16Ptr(); lp != nil {
		leg = *lp
	}
	var article, disp, expose, etatCode, etatLib, discComm, discIdent *string
	if am.PointeurFragmentTexte != nil && am.PointeurFragmentTexte.Division != nil {
		article = am.PointeurFragmentTexte.Division.ArticleDesignationCourte.Ptr()
		if article == nil {
			article = am.PointeurFragmentTexte.Division.Titre.Ptr()
		}
	}
	if am.Corps != nil && am.Corps.ContenuAuteur != nil {
		disp = am.Corps.ContenuAuteur.Dispositif.Ptr()
		expose = am.Corps.ContenuAuteur.ExposeSommaire.Ptr()
	}
	if am.CycleDeVie.EtatDesTraitements != nil && am.CycleDeVie.EtatDesTraitements.Etat != nil {
		etatCode = am.CycleDeVie.EtatDesTraitements.Etat.Code.Ptr()
		etatLib = am.CycleDeVie.EtatDesTraitements.Etat.Libelle.Ptr()
	}
	if am.DiscussionCommune != nil {
		discComm = am.DiscussionCommune.IDDiscussion.Ptr()
	}
	if am.DiscussionIdentique != nil {
		discIdent = am.DiscussionIdentique.IDDiscussion.Ptr()
	}

	batch.Queue(`
		INSERT INTO amendements (
			uid, legislature, numero, examen_ref, texte_legislatif_uid,
			amendement_parent_uid, seance_discussion_uid,
			auteur_type, auteur_acteur_uid, auteur_groupe_uid, auteur_gouvernement_uid,
			prefixe_organe_examen, article_designation,
			etat_code, etat_libelle, sort_code, sort_libelle,
			date_depot, date_sort, discussion_commune_id, discussion_identique_id,
			dispositif, expose_sommaire, updated_at
		) VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13,$14,$15,$16,$17,$18,$19,$20,$21,$22,$23,NOW())
		ON CONFLICT (uid) DO UPDATE SET
			etat_code = EXCLUDED.etat_code,
			etat_libelle = EXCLUDED.etat_libelle,
			sort_code = EXCLUDED.sort_code,
			sort_libelle = EXCLUDED.sort_libelle,
			date_sort = EXCLUDED.date_sort,
			dispositif = EXCLUDED.dispositif,
			expose_sommaire = EXCLUDED.expose_sommaire,
			updated_at = NOW()
	`,
		am.UID.Str(), leg, am.Identification.NumeroLong.Ptr(), am.ExamenRef.Ptr(),
		am.TexteLegislatifRef.Ptr(), am.AmendementParentRef.Ptr(), am.SeanceDiscussionRef.Ptr(),
		am.Signataires.Auteur.TypeAuteur.Ptr(), am.Signataires.Auteur.ActeurRef.Ptr(),
		am.Signataires.Auteur.GroupePolitiqueRef.Ptr(), am.Signataires.Auteur.GouvernementRef.Ptr(),
		am.Identification.PrefixeOrganeExamen.Ptr(), article,
		etatCode, etatLib, am.CycleDeVie.Sort.Ptr(), am.CycleDeVie.Sort.Ptr(),
		am.CycleDeVie.DateDepot.DatePtr(), am.CycleDeVie.DateSort.TimePtr(),
		discComm, discIdent, disp, expose,
	)

	if am.Signataires.Cosignataires != nil {
		for _, c := range am.Signataires.Cosignataires.ActeurRef {
			if c.Str() == "" {
				continue
			}
			batch.Queue(`
				INSERT INTO amendements_cosignataires (amendement_uid, acteur_uid)
				VALUES ($1,$2) ON CONFLICT DO NOTHING
			`, am.UID.Str(), c.Str())
		}
	}
}
