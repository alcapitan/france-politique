package an

// DossierEnvelope wraps dossierParlementaire JSON inside Dossiers_Legislatifs.json.zip.
type DossierEnvelope struct {
	Dossier DossierParlementaire `json:"dossierParlementaire"`
}

type DossierParlementaire struct {
	XsiType               String `json:"@xsi:type"`
	UID                   String `json:"uid"`
	Legislature           String `json:"legislature"`
	TitreDossier          struct {
		Titre       String `json:"titre"`
		TitreChemin String `json:"titreChemin"`
		SenatChemin String `json:"senatChemin"`
	} `json:"titreDossier"`
	ProcedureParlementaire struct {
		Code    String `json:"code"`
		Libelle String `json:"libelle"`
	} `json:"procedureParlementaire"`
	Initiateur *struct {
		Acteurs *struct {
			Acteur OneOrMany[struct {
				ActeurRef String `json:"acteurRef"`
				MandatRef String `json:"mandatRef"`
			}] `json:"acteur"`
		} `json:"acteurs"`
		Organes *struct {
			Organe OneOrMany[struct {
				OrganeRef struct {
					UID String `json:"uid"`
				} `json:"organeRef"`
			}] `json:"organe"`
		} `json:"organes"`
	} `json:"initiateur"`
	ActesLegislatifs *struct {
		ActeLegislatif OneOrMany[ActeLegislatif] `json:"acteLegislatif"`
	} `json:"actesLegislatifs"`
	FusionDossier *struct {
		DossierAbsorbantRef String `json:"dossierAbsorbantRef"`
	} `json:"fusionDossier"`
}

type ActeLegislatif struct {
	XsiType     String `json:"@xsi:type"`
	UID         String `json:"uid"`
	CodeActe    String `json:"codeActe"`
	LibelleActe struct {
		NomCanonique String `json:"nomCanonique"`
		LibelleCourt String `json:"libelleCourt"`
	} `json:"libelleActe"`
	OrganeRef        String `json:"organeRef"`
	DateActe         String `json:"dateActe"`
	TexteAssocie     String `json:"texteAssocie"`
	TexteAdopte      String `json:"texteAdopte"`
	ReunionRef       String `json:"reunionRef"`
	VoteRefs         *struct {
		VoteRef OneOrMany[String] `json:"voteRef"`
	} `json:"voteRefs"`
	ActesLegislatifs *struct {
		ActeLegislatif OneOrMany[ActeLegislatif] `json:"acteLegislatif"`
	} `json:"actesLegislatifs"`
}

// DocumentEnvelope wraps document JSON inside Dossiers_Legislatifs.json.zip.
type DocumentEnvelope struct {
	Document Document `json:"document"`
}

type Document struct {
	XsiType                  String `json:"@xsi:type"`
	UID                      String `json:"uid"`
	Legislature              String `json:"legislature"`
	DossierRef               String `json:"dossierRef"`
	DenominationStructurelle String `json:"denominationStructurelle"`
	Provenance               String `json:"provenance"`
	CycleDeVie               struct {
		Chrono struct {
			DateCreation       String `json:"dateCreation"`
			DateDepot          String `json:"dateDepot"`
			DatePublication    String `json:"datePublication"`
			DatePublicationWeb String `json:"datePublicationWeb"`
		} `json:"chrono"`
	} `json:"cycleDeVie"`
	Titres struct {
		TitrePrincipal      String `json:"titrePrincipal"`
		TitrePrincipalCourt String `json:"titrePrincipalCourt"`
	} `json:"titres"`
	Classification struct {
		Type struct {
			Code    String `json:"code"`
			Libelle String `json:"libelle"`
		} `json:"type"`
		StatutAdoption String `json:"statutAdoption"`
	} `json:"classification"`
	OrganesReferents *struct {
		OrganeRef OneOrMany[String] `json:"organeRef"`
	} `json:"organesReferents"`
	Notice *struct {
		NumNotice String `json:"numNotice"`
	} `json:"notice"`
	Auteurs *struct {
		Auteur OneOrMany[struct {
			Acteur *struct {
				ActeurRef String `json:"acteurRef"`
				Qualite   String `json:"qualite"`
			} `json:"acteur"`
			Organe *struct {
				OrganeRef String `json:"organeRef"`
			} `json:"organe"`
		}] `json:"auteur"`
	} `json:"auteurs"`
}
