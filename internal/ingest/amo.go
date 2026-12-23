package ingest

import (
	"archive/zip"
	"context"
	"encoding/csv"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"strings"

	"github.com/france-politique/api/internal/an"
	"github.com/jackc/pgx/v5"
)

func (r *Runner) SyncAMO(ctx context.Context, legislature int16) error {
	url := fmt.Sprintf("https://data.assemblee-nationale.fr/static/openData/repository/%d/amo/tous_acteurs_mandats_organes_xi_legislature/AMO30_tous_acteurs_tous_mandats_tous_organes_historique.json.zip", legislature)
	sourceKey := fmt.Sprintf("amo30_l%d", legislature)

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
		return fmt.Errorf("open amo30 zip: %w", err)
	}
	defer zr.Close()

	var organeFiles, acteurFiles []*zip.File
	for _, f := range zr.File {
		if f.FileInfo().IsDir() || !strings.HasSuffix(f.Name, ".json") {
			continue
		}
		if strings.Contains(f.Name, "/organe/") || strings.HasPrefix(f.Name, "organe/") {
			organeFiles = append(organeFiles, f)
		} else if strings.Contains(f.Name, "/acteur/") || strings.HasPrefix(f.Name, "acteur/") {
			acteurFiles = append(acteurFiles, f)
		}
	}

	r.Logger.Info("parsing AMO30", "organes", len(organeFiles), "acteurs", len(acteurFiles))

	total := 0
	const batchSize = 500

	// 1. Organes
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

	for _, f := range organeFiles {
		raw, err := readZipFile(f)
		if err != nil {
			r.FailRun(ctx, dl.RunID, err)
			return err
		}
		var env an.OrganeEnvelope
		if err := json.Unmarshal(raw, &env); err != nil {
			r.Logger.Warn("skipping invalid organe json", "file", f.Name, "err", err)
			continue
		}
		o := env.Organe
		if o.UID.Str() == "" {
			continue
		}
		batch.Queue(`
			INSERT INTO organes (
				uid, code_type, libelle, libelle_edition, libelle_abrege, libelle_abrev,
				date_debut, date_agrement, date_fin, organe_parent_uid, chambre, regime,
				legislature, couleur_associee, updated_at
			) VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13,$14,NOW())
			ON CONFLICT (uid) DO UPDATE SET
				code_type = EXCLUDED.code_type,
				libelle = EXCLUDED.libelle,
				libelle_edition = EXCLUDED.libelle_edition,
				libelle_abrege = EXCLUDED.libelle_abrege,
				libelle_abrev = EXCLUDED.libelle_abrev,
				date_debut = EXCLUDED.date_debut,
				date_agrement = EXCLUDED.date_agrement,
				date_fin = EXCLUDED.date_fin,
				organe_parent_uid = EXCLUDED.organe_parent_uid,
				chambre = EXCLUDED.chambre,
				regime = EXCLUDED.regime,
				legislature = EXCLUDED.legislature,
				couleur_associee = EXCLUDED.couleur_associee,
				updated_at = NOW()
		`,
			o.UID.Str(), o.CodeType.Str(), o.Libelle.Str(),
			o.LibelleEdition.Ptr(), o.LibelleAbrege.Ptr(), o.LibelleAbrev.Ptr(),
			o.ViMoDe.DateDebut.DatePtr(), o.ViMoDe.DateAgrement.DatePtr(), o.ViMoDe.DateFin.DatePtr(),
			o.OrganeParent.Ptr(), o.Chambre.Ptr(), o.Regime.Ptr(),
			o.Legislature.Int16Ptr(), o.CouleurAssociee.Ptr(),
		)
		total++
		if batch.Len() >= batchSize {
			if err := flush(); err != nil {
				r.FailRun(ctx, dl.RunID, err)
				return fmt.Errorf("upsert organes: %w", err)
			}
		}
	}
	if err := flush(); err != nil {
		r.FailRun(ctx, dl.RunID, err)
		return fmt.Errorf("flush organes: %w", err)
	}

	// 2. Acteurs + Adresses + Mandats
	for _, f := range acteurFiles {
		raw, err := readZipFile(f)
		if err != nil {
			r.FailRun(ctx, dl.RunID, err)
			return err
		}
		var env an.ActeurEnvelope
		if err := json.Unmarshal(raw, &env); err != nil {
			r.Logger.Warn("skipping invalid acteur json", "file", f.Name, "err", err)
			continue
		}
		a := env.Acteur
		uid := a.UID.Str()
		if uid == "" {
			continue
		}

		batch.Queue(`
			INSERT INTO acteurs (
				uid, civilite, prenom, nom, alpha, trigramme,
				date_naissance, ville_naissance, departement_naissance, pays_naissance, date_deces,
				profession, cat_soc_pro, fam_soc_pro, uri_hatvp, updated_at
			) VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13,$14,$15,NOW())
			ON CONFLICT (uid) DO UPDATE SET
				civilite = EXCLUDED.civilite,
				prenom = EXCLUDED.prenom,
				nom = EXCLUDED.nom,
				alpha = EXCLUDED.alpha,
				trigramme = EXCLUDED.trigramme,
				date_naissance = EXCLUDED.date_naissance,
				ville_naissance = EXCLUDED.ville_naissance,
				departement_naissance = EXCLUDED.departement_naissance,
				pays_naissance = EXCLUDED.pays_naissance,
				date_deces = EXCLUDED.date_deces,
				profession = EXCLUDED.profession,
				cat_soc_pro = EXCLUDED.cat_soc_pro,
				fam_soc_pro = EXCLUDED.fam_soc_pro,
				uri_hatvp = EXCLUDED.uri_hatvp,
				updated_at = NOW()
		`,
			uid, a.EtatCivil.Ident.Civ.Ptr(), a.EtatCivil.Ident.Prenom.Str(), a.EtatCivil.Ident.Nom.Str(),
			a.EtatCivil.Ident.Alpha.Ptr(), a.EtatCivil.Ident.Trigramme.Ptr(),
			a.EtatCivil.InfoNaissance.DateNais.DatePtr(), a.EtatCivil.InfoNaissance.VilleNais.Ptr(),
			a.EtatCivil.InfoNaissance.DepNais.Ptr(), a.EtatCivil.InfoNaissance.PaysNais.Ptr(),
			a.EtatCivil.DateDeces.DatePtr(),
			a.Profession.LibelleCourant.Ptr(), a.Profession.SocProcINSEE.CatSocPro.Ptr(),
			a.Profession.SocProcINSEE.FamSocPro.Ptr(), a.URIHatvp.Ptr(),
		)

		if a.Adresses != nil {
			for _, adr := range a.Adresses.Adresse {
				if adr.UID.Str() == "" {
					continue
				}
				var parts []string
				for _, p := range []string{adr.Intitule.Str(), adr.NumeroRue.Str(), adr.NomRue.Str(), adr.CodePostal.Str(), adr.Ville.Str()} {
					if p != "" {
						parts = append(parts, p)
					}
				}
				adrText := strings.Join(parts, " ")
				batch.Queue(`
					INSERT INTO acteurs_adresses (uid, acteur_uid, type_code, type_libelle, val_elec, adresse_text)
					VALUES ($1,$2,$3,$4,$5,$6)
					ON CONFLICT (uid) DO UPDATE SET
						type_code = EXCLUDED.type_code,
						type_libelle = EXCLUDED.type_libelle,
						val_elec = EXCLUDED.val_elec,
						adresse_text = EXCLUDED.adresse_text
				`, adr.UID.Str(), uid, adr.Type.Ptr(), adr.TypeLibelle.Ptr(), adr.ValElec.Ptr(), nilIfEmpty(adrText))
			}
		}

		if a.Mandats != nil {
			for _, m := range a.Mandats.Mandat {
				if m.UID.Str() == "" {
					continue
				}
				var organeUID *string
				if m.Organes != nil && len(m.Organes.OrganeRef) > 0 {
					organeUID = m.Organes.OrganeRef[0].Ptr()
				}
				var region, dept, numDept, numCirco, causeMandat *string
				if m.Election != nil {
					region = m.Election.Lieu.Region.Ptr()
					dept = m.Election.Lieu.Departement.Ptr()
					numDept = m.Election.Lieu.NumDepartement.Ptr()
					numCirco = m.Election.Lieu.NumCirco.Ptr()
					causeMandat = m.Election.CauseMandat.Ptr()
				}
				var causeFin, placeHem, remplace *string
				if m.Mandature != nil {
					causeFin = m.Mandature.CauseFin.Ptr()
					placeHem = m.Mandature.PlaceHemicycle.Ptr()
					remplace = m.Mandature.MandatRemplaceRef.Ptr()
				}
				batch.Queue(`
					INSERT INTO mandats (
						uid, acteur_uid, organe_uid, legislature, type_organe,
						date_debut, date_fin, date_publication, preseance, nomin_principale,
						code_qualite, lib_qualite, region, departement, num_departement, num_circo,
						cause_mandat, cause_fin, place_hemicycle, mandat_remplace_uid, updated_at
					) VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13,$14,$15,$16,$17,$18,$19,$20,NOW())
					ON CONFLICT (uid) DO UPDATE SET
						organe_uid = EXCLUDED.organe_uid,
						legislature = EXCLUDED.legislature,
						type_organe = EXCLUDED.type_organe,
						date_debut = EXCLUDED.date_debut,
						date_fin = EXCLUDED.date_fin,
						date_publication = EXCLUDED.date_publication,
						preseance = EXCLUDED.preseance,
						nomin_principale = EXCLUDED.nomin_principale,
						code_qualite = EXCLUDED.code_qualite,
						lib_qualite = EXCLUDED.lib_qualite,
						region = EXCLUDED.region,
						departement = EXCLUDED.departement,
						num_departement = EXCLUDED.num_departement,
						num_circo = EXCLUDED.num_circo,
						cause_mandat = EXCLUDED.cause_mandat,
						cause_fin = EXCLUDED.cause_fin,
						place_hemicycle = EXCLUDED.place_hemicycle,
						mandat_remplace_uid = EXCLUDED.mandat_remplace_uid,
						updated_at = NOW()
				`,
					m.UID.Str(), uid, organeUID, m.Legislature.Int16Ptr(), m.TypeOrgane.Str(),
					m.DateDebut.DatePtr(), m.DateFin.DatePtr(), m.DatePublication.DatePtr(),
					m.Preseance.Int16Ptr(), m.NominPrincipale.BoolPtr(),
					m.InfosQualite.CodeQualite.Ptr(), m.InfosQualite.LibQualite.Ptr(),
					region, dept, numDept, numCirco, causeMandat, causeFin, placeHem, remplace,
				)
			}
		}

		total++
		if batch.Len() >= batchSize {
			if err := flush(); err != nil {
				r.FailRun(ctx, dl.RunID, err)
				return fmt.Errorf("upsert acteurs/mandats: %w", err)
			}
		}
	}
	if err := flush(); err != nil {
		r.FailRun(ctx, dl.RunID, err)
		return fmt.Errorf("flush acteurs/mandats: %w", err)
	}

	r.FinishRun(ctx, dl.RunID, total)
	r.Logger.Info("AMO30 sync complete", "items", total)
	return nil
}

func (r *Runner) SyncCollaborateurs(ctx context.Context, legislature int16) error {
	url := fmt.Sprintf("https://data.assemblee-nationale.fr/static/openData/repository/%d/amo/collaborateurs_csv_opendata/liste_collaborateurs_libre_office.csv", legislature)
	sourceKey := fmt.Sprintf("collaborateurs_l%d", legislature)

	dl, err := r.StartRun(ctx, sourceKey, url, &legislature)
	if errors.Is(err, ErrNotModified) {
		return nil
	}
	if err != nil {
		return err
	}
	defer os.Remove(dl.TempFilePath)

	f, err := os.Open(dl.TempFilePath)
	if err != nil {
		r.FailRun(ctx, dl.RunID, err)
		return err
	}
	defer f.Close()

	cr := csv.NewReader(f)
	cr.FieldsPerRecord = -1
	// Skip header
	if _, err := cr.Read(); err != nil {
		r.FailRun(ctx, dl.RunID, err)
		return err
	}

	batch := &pgx.Batch{}
	total := 0
	for {
		rec, err := cr.Read()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil || len(rec) < 5 {
			continue
		}
		acteurUID := strings.TrimSpace(rec[0])
		nom := strings.TrimSpace(rec[3])
		prenom := strings.TrimSpace(rec[4])
		if acteurUID == "" || nom == "" {
			continue
		}
		batch.Queue(`
			INSERT INTO collaborateurs (acteur_uid, nom, prenom, legislature, updated_at)
			VALUES ($1, $2, $3, $4, NOW())
			ON CONFLICT (acteur_uid, legislature, nom, prenom) DO UPDATE SET updated_at = NOW()
		`, acteurUID, nom, prenom, legislature)
		total++
		if batch.Len() >= 500 {
			br := r.Pool.SendBatch(ctx, batch)
			for i := 0; i < batch.Len(); i++ {
				if _, err := br.Exec(); err != nil {
					br.Close()
					r.FailRun(ctx, dl.RunID, err)
					return err
				}
			}
			br.Close()
			batch = &pgx.Batch{}
		}
	}
	if batch.Len() > 0 {
		br := r.Pool.SendBatch(ctx, batch)
		for i := 0; i < batch.Len(); i++ {
			if _, err := br.Exec(); err != nil {
				br.Close()
				r.FailRun(ctx, dl.RunID, err)
				return err
			}
		}
		br.Close()
	}

	r.FinishRun(ctx, dl.RunID, total)
	r.Logger.Info("collaborateurs sync complete", "items", total)
	return nil
}
