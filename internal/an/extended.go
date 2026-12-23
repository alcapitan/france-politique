package an

// ReunionEnvelope wraps reunion JSON inside Agenda.json.zip.
type ReunionEnvelope struct {
	Reunion Reunion `json:"reunion"`
}

type Reunion struct {
	XsiType        String `json:"@xsi:type"`
	UID            String `json:"uid"`
	TimestampDebut String `json:"timeStampDebut"`
	TimestampFin   String `json:"timeStampFin"`
	Lieu           *struct {
		LieuRef     String `json:"lieuRef"`
		LibelleLong String `json:"libelleLong"`
	} `json:"lieu"`
	CycleDeVie *struct {
		Etat String `json:"etat"`
	} `json:"cycleDeVie"`
	OrganeReuniRef String `json:"organeReuniRef"`
	SessionRef     String `json:"sessionRef"`
	CompteRenduRef String `json:"compteRenduRef"`
	ODJ            *struct {
		ConvocationODJ *struct {
			Item OneOrMany[String] `json:"item"`
		} `json:"convocationODJ"`
		ResumeODJ *struct {
			Item OneOrMany[String] `json:"item"`
		} `json:"resumeODJ"`
		PointsODJ *struct {
			PointODJ OneOrMany[struct {
				Objet                   String `json:"objet"`
				DossiersLegislatifsRefs *struct {
					DossierRef OneOrMany[String] `json:"dossierRef"`
				} `json:"dossiersLegislatifsRefs"`
			}] `json:"pointODJ"`
		} `json:"pointsODJ"`
	} `json:"ODJ"`
}

// QuestionEnvelope wraps question JSON inside Questions_*.json.zip.
type QuestionEnvelope struct {
	Question Question `json:"question"`
}

type Question struct {
	UID         String `json:"uid"`
	Type        String `json:"type"`
	Identifiant struct {
		Numero      String `json:"numero"`
		Legislature String `json:"legislature"`
	} `json:"identifiant"`
	IndexationAN *struct {
		Rubrique String `json:"rubrique"`
		Analyse  *struct {
			Analyse OneOrMany[String] `json:"analyse"`
		} `json:"analyse"`
	} `json:"indexationAN"`
	Auteur struct {
		Identite struct {
			ActeurRef String `json:"acteurRef"`
			MandatRef String `json:"mandatRef"`
		} `json:"identite"`
		Groupe struct {
			OrganeRef String `json:"organeRef"`
		} `json:"groupe"`
	} `json:"auteur"`
	MinInt *struct {
		OrganeRef String `json:"organeRef"`
		Abrege    String `json:"abrege"`
		Developpe String `json:"developpe"`
	} `json:"minInt"`
	TextesQuestion *struct {
		TexteQuestion OneOrMany[struct {
			InfoJO *struct {
				DateJO String `json:"dateJO"`
			} `json:"infoJO"`
			Texte String `json:"texte"`
		}] `json:"texteQuestion"`
	} `json:"textesQuestion"`
	TextesReponse *struct {
		TexteReponse OneOrMany[struct {
			InfoJO *struct {
				DateJO String `json:"dateJO"`
			} `json:"infoJO"`
			Texte String `json:"texte"`
		}] `json:"texteReponse"`
	} `json:"textesReponse"`
	Cloture *struct {
		CodeCloture    String `json:"codeCloture"`
		LibelleCloture String `json:"libelleCloture"`
		DateCloture    String `json:"dateCloture"`
	} `json:"cloture"`
}

// AmendementEnvelope wraps amendement JSON inside Amendements.json.zip.
// Note: on /dyn/opendata/<UID>.json, the Amendement object is at the root.
type AmendementEnvelope struct {
	Amendement *Amendement `json:"amendement"`
}

type Amendement struct {
	UID                String `json:"uid"`
	Legislature        String `json:"legislature"`
	ExamenRef          String `json:"examenRef"`
	TexteLegislatifRef String `json:"texteLegislatifRef"`
	AmendementParentRef String `json:"amendementParentRef"`
	SeanceDiscussionRef String `json:"seanceDiscussionRef"`
	Identification     struct {
		NumeroLong          String `json:"numeroLong"`
		PrefixeOrganeExamen String `json:"prefixeOrganeExamen"`
	} `json:"identification"`
	Signataires struct {
		Auteur struct {
			TypeAuteur       String `json:"typeAuteur"`
			GouvernementRef  String `json:"gouvernementRef"`
			ActeurRef        String `json:"acteurRef"`
			GroupePolitiqueRef String `json:"groupePolitiqueRef"`
		} `json:"auteur"`
		Cosignataires *struct {
			ActeurRef OneOrMany[String] `json:"acteurRef"`
		} `json:"cosignataires"`
	} `json:"signataires"`
	PointeurFragmentTexte *struct {
		Division *struct {
			ArticleDesignationCourte String `json:"articleDesignationCourte"`
			Titre                    String `json:"titre"`
		} `json:"division"`
	} `json:"pointeurFragmentTexte"`
	Corps *struct {
		ContenuAuteur *struct {
			Dispositif     String `json:"dispositif"`
			ExposeSommaire String `json:"exposeSommaire"`
		} `json:"contenuAuteur"`
	} `json:"corps"`
	CycleDeVie struct {
		DateDepot         String `json:"dateDepot"`
		DateSort          String `json:"dateSort"`
		EtatDesTraitements *struct {
			Etat *struct {
				Code    String `json:"code"`
				Libelle String `json:"libelle"`
			} `json:"etat"`
		} `json:"etatDesTraitements"`
		Sort String `json:"sort"`
	} `json:"cycleDeVie"`
	DiscussionCommune *struct {
		IDDiscussion String `json:"idDiscussion"`
	} `json:"discussionCommune"`
	DiscussionIdentique *struct {
		IDDiscussion String `json:"idDiscussion"`
	} `json:"discussionIdentique"`
}
