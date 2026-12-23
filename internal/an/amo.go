package an

// OrganeEnvelope wraps organe JSON inside AMO ZIP files.
type OrganeEnvelope struct {
	Organe Organe `json:"organe"`
}

type Organe struct {
	UID             String `json:"uid"`
	CodeType        String `json:"codeType"`
	Libelle         String `json:"libelle"`
	LibelleEdition  String `json:"libelleEdition"`
	LibelleAbrege   String `json:"libelleAbrege"`
	LibelleAbrev    String `json:"libelleAbrev"`
	ViMoDe          struct {
		DateDebut    String `json:"dateDebut"`
		DateAgrement String `json:"dateAgrement"`
		DateFin      String `json:"dateFin"`
	} `json:"viMoDe"`
	OrganeParent    String `json:"organeParent"`
	Chambre         String `json:"chambre"`
	Regime          String `json:"regime"`
	Legislature     String `json:"legislature"`
	CouleurAssociee String `json:"couleurAssociee"`
}

// ActeurEnvelope wraps acteur JSON inside AMO ZIP files.
type ActeurEnvelope struct {
	Acteur Acteur `json:"acteur"`
}

type Acteur struct {
	UID       String `json:"uid"`
	EtatCivil struct {
		Ident struct {
			Civ       String `json:"civ"`
			Prenom    String `json:"prenom"`
			Nom       String `json:"nom"`
			Alpha     String `json:"alpha"`
			Trigramme String `json:"trigramme"`
		} `json:"ident"`
		InfoNaissance struct {
			DateNais  String `json:"dateNais"`
			VilleNais String `json:"villeNais"`
			DepNais   String `json:"depNais"`
			PaysNais  String `json:"paysNais"`
		} `json:"infoNaissance"`
		DateDeces String `json:"dateDeces"`
	} `json:"etatCivil"`
	Profession struct {
		LibelleCourant String `json:"libelleCourant"`
		SocProcINSEE   struct {
			CatSocPro String `json:"catSocPro"`
			FamSocPro String `json:"famSocPro"`
		} `json:"socProcINSEE"`
	} `json:"profession"`
	URIHatvp String `json:"uri_hatvp"`
	Adresses *struct {
		Adresse OneOrMany[Adresse] `json:"adresse"`
	} `json:"adresses"`
	Mandats *struct {
		Mandat OneOrMany[Mandat] `json:"mandat"`
	} `json:"mandats"`
}

type Adresse struct {
	UID         String `json:"uid"`
	Type        String `json:"type"`
	TypeLibelle String `json:"typeLibelle"`
	ValElec     String `json:"valElec"`
	Intitule    String `json:"intitule"`
	NumeroRue   String `json:"numeroRue"`
	NomRue      String `json:"nomRue"`
	CodePostal  String `json:"codePostal"`
	Ville       String `json:"ville"`
}

type Mandat struct {
	UID             String `json:"uid"`
	ActeurRef       String `json:"acteurRef"`
	Legislature     String `json:"legislature"`
	TypeOrgane      String `json:"typeOrgane"`
	DateDebut       String `json:"dateDebut"`
	DatePublication String `json:"datePublication"`
	DateFin         String `json:"dateFin"`
	Preseance       String `json:"preseance"`
	NominPrincipale String `json:"nominPrincipale"`
	InfosQualite    struct {
		CodeQualite String `json:"codeQualite"`
		LibQualite  String `json:"libQualite"`
	} `json:"infosQualite"`
	Organes *struct {
		OrganeRef OneOrMany[String] `json:"organeRef"`
	} `json:"organes"`
	Election *struct {
		Lieu struct {
			Region         String `json:"region"`
			Departement    String `json:"departement"`
			NumDepartement String `json:"numDepartement"`
			NumCirco       String `json:"numCirco"`
		} `json:"lieu"`
		CauseMandat String `json:"causeMandat"`
	} `json:"election"`
	Mandature *struct {
		CauseFin          String `json:"causeFin"`
		PlaceHemicycle    String `json:"placeHemicycle"`
		MandatRemplaceRef String `json:"mandatRemplaceRef"`
	} `json:"mandature"`
}
