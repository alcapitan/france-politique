package ingest

import (
	"archive/zip"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"strings"

	"github.com/france-politique/api/internal/an"
	"github.com/jackc/pgx/v5"
)

func (r *Runner) SyncDossiers(ctx context.Context, legislature int16) error {
	url := fmt.Sprintf("https://data.assemblee-nationale.fr/static/openData/repository/%d/loi/dossiers_legislatifs/Dossiers_Legislatifs.json.zip", legislature)
	sourceKey := fmt.Sprintf("dossiers_l%d", legislature)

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
		return fmt.Errorf("open dossiers zip: %w", err)
	}
	defer zr.Close()

	var dossierFiles, docFiles []*zip.File
	for _, f := range zr.File {
		if f.FileInfo().IsDir() || !strings.HasSuffix(f.Name, ".json") {
			continue
		}
		if strings.Contains(f.Name, "dossierParlementaire/") {
			dossierFiles = append(dossierFiles, f)
		} else if strings.Contains(f.Name, "document/") {
			docFiles = append(docFiles, f)
		}
	}

	r.Logger.Info("parsing Dossiers_Legislatifs", "dossiers", len(dossierFiles), "documents", len(docFiles))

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
	const batchSize = 400

	// 1. Dossiers + Initiateurs + Actes récursifs + Actes_Scrutins
	for _, f := range dossierFiles {
		raw, err := readZipFile(f)
		if err != nil {
			r.FailRun(ctx, dl.RunID, err)
			return err
		}
		var env an.DossierEnvelope
		if err := json.Unmarshal(raw, &env); err != nil {
			r.Logger.Warn("skipping invalid dossier json", "file", f.Name, "err", err)
			continue
		}
		d := env.Dossier
		if d.UID.Str() == "" {
			continue
		}

		var absorbant *string
		if d.FusionDossier != nil {
			absorbant = d.FusionDossier.DossierAbsorbantRef.Ptr()
		}

		batch.Queue(`
			INSERT INTO dossiers_legislatifs (
				uid, legislature, type_dossier, titre, titre_chemin, senat_chemin,
				procedure_code, procedure_libelle, dossier_absorbant, updated_at
			) VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,NOW())
			ON CONFLICT (uid) DO UPDATE SET
				legislature = EXCLUDED.legislature,
				type_dossier = EXCLUDED.type_dossier,
				titre = EXCLUDED.titre,
				titre_chemin = EXCLUDED.titre_chemin,
				senat_chemin = EXCLUDED.senat_chemin,
				procedure_code = EXCLUDED.procedure_code,
				procedure_libelle = EXCLUDED.procedure_libelle,
				dossier_absorbant = EXCLUDED.dossier_absorbant,
				updated_at = NOW()
		`,
			d.UID.Str(), d.Legislature.Int16Ptr(), d.XsiType.Ptr(), d.TitreDossier.Titre.Str(),
			d.TitreDossier.TitreChemin.Ptr(), d.TitreDossier.SenatChemin.Ptr(),
			d.ProcedureParlementaire.Code.Ptr(), d.ProcedureParlementaire.Libelle.Ptr(), absorbant,
		)

		if d.Initiateur != nil {
			if d.Initiateur.Acteurs != nil {
				for _, ia := range d.Initiateur.Acteurs.Acteur {
					if ia.ActeurRef.Str() == "" {
						continue
					}
					batch.Queue(`
						INSERT INTO dossiers_initiateurs (dossier_uid, acteur_uid, mandat_uid, organe_uid)
						VALUES ($1,$2,$3,'')
						ON CONFLICT DO NOTHING
					`, d.UID.Str(), ia.ActeurRef.Str(), ia.MandatRef.Str())
				}
			}
			if d.Initiateur.Organes != nil {
				for _, io := range d.Initiateur.Organes.Organe {
					if io.OrganeRef.UID.Str() == "" {
						continue
					}
					batch.Queue(`
						INSERT INTO dossiers_initiateurs (dossier_uid, acteur_uid, mandat_uid, organe_uid)
						VALUES ($1,'','',$2)
						ON CONFLICT DO NOTHING
					`, d.UID.Str(), io.OrganeRef.UID.Str())
				}
			}
		}

		ordre := 0
		var walkActes func(actes []an.ActeLegislatif, parentUID *string)
		walkActes = func(actes []an.ActeLegislatif, parentUID *string) {
			for _, a := range actes {
				if a.UID.Str() == "" {
					continue
				}
				ordre++
				batch.Queue(`
					INSERT INTO actes_legislatifs (
						uid, dossier_uid, parent_uid, type_acte, code_acte,
						libelle_canonique, libelle_court, organe_uid, date_acte,
						texte_associe_uid, texte_adopte_uid, reunion_uid, ordre
					) VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13)
					ON CONFLICT (uid) DO UPDATE SET
						parent_uid = EXCLUDED.parent_uid,
						type_acte = EXCLUDED.type_acte,
						code_acte = EXCLUDED.code_acte,
						libelle_canonique = EXCLUDED.libelle_canonique,
						libelle_court = EXCLUDED.libelle_court,
						organe_uid = EXCLUDED.organe_uid,
						date_acte = EXCLUDED.date_acte,
						texte_associe_uid = EXCLUDED.texte_associe_uid,
						texte_adopte_uid = EXCLUDED.texte_adopte_uid,
						reunion_uid = EXCLUDED.reunion_uid,
						ordre = EXCLUDED.ordre
				`,
					a.UID.Str(), d.UID.Str(), parentUID, a.XsiType.Ptr(), a.CodeActe.Ptr(),
					a.LibelleActe.NomCanonique.Ptr(), a.LibelleActe.LibelleCourt.Ptr(),
					a.OrganeRef.Ptr(), a.DateActe.TimePtr(),
					a.TexteAssocie.Ptr(), a.TexteAdopte.Ptr(), a.ReunionRef.Ptr(), ordre,
				)

				if a.VoteRefs != nil {
					for _, vr := range a.VoteRefs.VoteRef {
						if vr.Str() == "" {
							continue
						}
						batch.Queue(`
							INSERT INTO actes_scrutins (acte_uid, dossier_uid, scrutin_uid)
							VALUES ($1,$2,$3)
							ON CONFLICT DO NOTHING
						`, a.UID.Str(), d.UID.Str(), vr.Str())
					}
				}

				if a.ActesLegislatifs != nil {
					uidStr := a.UID.Str()
					walkActes(a.ActesLegislatifs.ActeLegislatif, &uidStr)
				}
			}
		}

		if d.ActesLegislatifs != nil {
			walkActes(d.ActesLegislatifs.ActeLegislatif, nil)
		}

		total++
		if batch.Len() >= batchSize {
			if err := flush(); err != nil {
				r.FailRun(ctx, dl.RunID, err)
				return fmt.Errorf("upsert dossiers: %w", err)
			}
		}
	}
	if err := flush(); err != nil {
		r.FailRun(ctx, dl.RunID, err)
		return fmt.Errorf("flush dossiers: %w", err)
	}

	// 2. Documents + Auteurs
	for _, f := range docFiles {
		raw, err := readZipFile(f)
		if err != nil {
			r.FailRun(ctx, dl.RunID, err)
			return err
		}
		var env an.DocumentEnvelope
		if err := json.Unmarshal(raw, &env); err != nil {
			r.Logger.Warn("skipping invalid document json", "file", f.Name, "err", err)
			continue
		}
		doc := env.Document
		if doc.UID.Str() == "" {
			continue
		}

		var orgRef *string
		if doc.OrganesReferents != nil && len(doc.OrganesReferents.OrganeRef) > 0 {
			orgRef = doc.OrganesReferents.OrganeRef[0].Ptr()
		}
		var numNotice *string
		if doc.Notice != nil {
			numNotice = doc.Notice.NumNotice.Ptr()
		}

		batch.Queue(`
			INSERT INTO documents (
				uid, legislature, dossier_uid, type_document, denomination_structurelle, provenance,
				titre_principal, titre_court, classification_code, classification_libelle, statut_adoption,
				date_creation, date_depot, date_publication, date_publication_web,
				organe_referent_uid, num_notice, updated_at
			) VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13,$14,$15,$16,$17,NOW())
			ON CONFLICT (uid) DO UPDATE SET
				legislature = EXCLUDED.legislature,
				dossier_uid = EXCLUDED.dossier_uid,
				type_document = EXCLUDED.type_document,
				denomination_structurelle = EXCLUDED.denomination_structurelle,
				provenance = EXCLUDED.provenance,
				titre_principal = EXCLUDED.titre_principal,
				titre_court = EXCLUDED.titre_court,
				classification_code = EXCLUDED.classification_code,
				classification_libelle = EXCLUDED.classification_libelle,
				statut_adoption = EXCLUDED.statut_adoption,
				date_creation = EXCLUDED.date_creation,
				date_depot = EXCLUDED.date_depot,
				date_publication = EXCLUDED.date_publication,
				date_publication_web = EXCLUDED.date_publication_web,
				organe_referent_uid = EXCLUDED.organe_referent_uid,
				num_notice = EXCLUDED.num_notice,
				updated_at = NOW()
		`,
			doc.UID.Str(), doc.Legislature.Int16Ptr(), doc.DossierRef.Ptr(), doc.XsiType.Ptr(),
			doc.DenominationStructurelle.Ptr(), doc.Provenance.Ptr(),
			doc.Titres.TitrePrincipal.Ptr(), doc.Titres.TitrePrincipalCourt.Ptr(),
			doc.Classification.Type.Code.Ptr(), doc.Classification.Type.Libelle.Ptr(),
			doc.Classification.StatutAdoption.Ptr(),
			doc.CycleDeVie.Chrono.DateCreation.TimePtr(), doc.CycleDeVie.Chrono.DateDepot.TimePtr(),
			doc.CycleDeVie.Chrono.DatePublication.TimePtr(), doc.CycleDeVie.Chrono.DatePublicationWeb.TimePtr(),
			orgRef, numNotice,
		)

		if doc.Auteurs != nil {
			for _, a := range doc.Auteurs.Auteur {
				var actUID, orgUID, qual string
				if a.Acteur != nil {
					actUID = a.Acteur.ActeurRef.Str()
					qual = a.Acteur.Qualite.Str()
				}
				if a.Organe != nil {
					orgUID = a.Organe.OrganeRef.Str()
				}
				if actUID == "" && orgUID == "" {
					continue
				}
				batch.Queue(`
					INSERT INTO documents_auteurs (document_uid, acteur_uid, organe_uid, qualite)
					VALUES ($1,$2,$3,$4)
					ON CONFLICT DO NOTHING
				`, doc.UID.Str(), actUID, orgUID, qual)
			}
		}

		total++
		if batch.Len() >= batchSize {
			if err := flush(); err != nil {
				r.FailRun(ctx, dl.RunID, err)
				return fmt.Errorf("upsert documents: %w", err)
			}
		}
	}
	if err := flush(); err != nil {
		r.FailRun(ctx, dl.RunID, err)
		return fmt.Errorf("flush documents: %w", err)
	}

	r.FinishRun(ctx, dl.RunID, total)
	r.Logger.Info("dossiers sync complete", "items", total)
	return nil
}
