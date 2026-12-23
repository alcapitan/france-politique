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

func (r *Runner) SyncScrutins(ctx context.Context, legislature int16) error {
	url := fmt.Sprintf("https://data.assemblee-nationale.fr/static/openData/repository/%d/loi/scrutins/Scrutins.json.zip", legislature)
	sourceKey := fmt.Sprintf("scrutins_l%d", legislature)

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
		return fmt.Errorf("open scrutins zip: %w", err)
	}
	defer zr.Close()

	var files []*zip.File
	for _, f := range zr.File {
		if !f.FileInfo().IsDir() && strings.HasSuffix(f.Name, ".json") {
			files = append(files, f)
		}
	}
	r.Logger.Info("parsing Scrutins", "files", len(files))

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
	const batchSize = 1000

	for _, f := range files {
		raw, err := readZipFile(f)
		if err != nil {
			r.FailRun(ctx, dl.RunID, err)
			return err
		}
		var env an.ScrutinEnvelope
		if err := json.Unmarshal(raw, &env); err != nil {
			r.Logger.Warn("skipping invalid scrutin json", "file", f.Name, "err", err)
			continue
		}
		s := env.Scrutin
		if s.UID.Str() == "" {
			continue
		}
		dateScrutin := s.DateScrutin.DatePtr()
		if dateScrutin == nil {
			continue
		}
		leg := legislature
		if lp := s.Legislature.Int16Ptr(); lp != nil {
			leg = *lp
		}

		batch.Queue(`
			INSERT INTO scrutins (
				uid, legislature, numero, organe_uid, session_ref, seance_uid, date_scrutin,
				type_vote_code, type_vote_libelle, sort_code, sort_libelle,
				titre, demandeur, objet,
				nombre_votants, suffrages_exprimes, nbr_suffrages_requis,
				pour, contre, abstentions, non_votants, updated_at
			) VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13,$14,$15,$16,$17,$18,$19,$20,$21,NOW())
			ON CONFLICT (uid) DO UPDATE SET
				numero = EXCLUDED.numero,
				organe_uid = EXCLUDED.organe_uid,
				session_ref = EXCLUDED.session_ref,
				seance_uid = EXCLUDED.seance_uid,
				date_scrutin = EXCLUDED.date_scrutin,
				type_vote_code = EXCLUDED.type_vote_code,
				type_vote_libelle = EXCLUDED.type_vote_libelle,
				sort_code = EXCLUDED.sort_code,
				sort_libelle = EXCLUDED.sort_libelle,
				titre = EXCLUDED.titre,
				demandeur = EXCLUDED.demandeur,
				objet = EXCLUDED.objet,
				nombre_votants = EXCLUDED.nombre_votants,
				suffrages_exprimes = EXCLUDED.suffrages_exprimes,
				nbr_suffrages_requis = EXCLUDED.nbr_suffrages_requis,
				pour = EXCLUDED.pour,
				contre = EXCLUDED.contre,
				abstentions = EXCLUDED.abstentions,
				non_votants = EXCLUDED.non_votants,
				updated_at = NOW()
		`,
			s.UID.Str(), leg, s.Numero.Int32(), s.OrganeRef.Ptr(), s.SessionRef.Ptr(), s.SeanceRef.Ptr(), *dateScrutin,
			s.TypeVote.CodeTypeVote.Ptr(), s.TypeVote.LibelleTypeVote.Ptr(),
			s.Sort.Code.Ptr(), s.Sort.Libelle.Ptr(),
			s.Titre.Str(), s.Demandeur.Texte.Ptr(), s.Objet.Libelle.Ptr(),
			s.SyntheseVote.NombreVotants.Int32(), s.SyntheseVote.SuffragesExprimes.Int32(),
			s.SyntheseVote.NbrSuffragesRequis.Int32(),
			s.SyntheseVote.Decompte.Pour.Int32(), s.SyntheseVote.Decompte.Contre.Int32(),
			s.SyntheseVote.Decompte.Abstentions.Int32(), s.SyntheseVote.Decompte.NonVotants.Int32(),
		)

		if s.VentilationVotes.Organe.Groupes != nil {
			for _, g := range s.VentilationVotes.Organe.Groupes.Groupe {
				dn := g.Vote.DecompteNominatif
				if dn == nil {
					continue
				}
				groupeUID := g.OrganeRef.Ptr()
				posMaj := g.Vote.PositionMajoritaire.Ptr()

				queueVotants := func(list *an.VotantList, pos string) {
					if list == nil {
						return
					}
					for _, v := range list.Votant {
						if v.ActeurRef.Str() == "" {
							continue
						}
						parDeleg := false
						if b := v.ParDelegation.BoolPtr(); b != nil {
							parDeleg = *b
						}
						batch.Queue(`
							INSERT INTO votes (
								scrutin_uid, acteur_uid, mandat_uid, groupe_uid,
								position, cause_position_vote, par_delegation, groupe_position_maj
							) VALUES ($1,$2,$3,$4,$5,$6,$7,$8)
							ON CONFLICT (scrutin_uid, acteur_uid) DO UPDATE SET
								mandat_uid = EXCLUDED.mandat_uid,
								groupe_uid = EXCLUDED.groupe_uid,
								position = EXCLUDED.position,
								cause_position_vote = EXCLUDED.cause_position_vote,
								par_delegation = EXCLUDED.par_delegation,
								groupe_position_maj = EXCLUDED.groupe_position_maj
						`,
							s.UID.Str(), v.ActeurRef.Str(), v.MandatRef.Ptr(), groupeUID,
							pos, v.CausePositionVote.Ptr(), parDeleg, posMaj,
						)
					}
				}

				queueVotants(dn.Pours, "pour")
				queueVotants(dn.Contres, "contre")
				queueVotants(dn.Abstentions, "abstention")
				queueVotants(dn.NonVotants, "nonVotant")
			}
		}

		total++
		if batch.Len() >= batchSize {
			if err := flush(); err != nil {
				r.FailRun(ctx, dl.RunID, err)
				return fmt.Errorf("upsert scrutins/votes: %w", err)
			}
		}
	}
	if err := flush(); err != nil {
		r.FailRun(ctx, dl.RunID, err)
		return fmt.Errorf("flush scrutins/votes: %w", err)
	}

	r.FinishRun(ctx, dl.RunID, total)
	r.Logger.Info("scrutins sync complete", "items", total)
	return nil
}
