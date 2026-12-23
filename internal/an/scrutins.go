package an

// ScrutinEnvelope wraps scrutin JSON inside Scrutins.json.zip.
type ScrutinEnvelope struct {
	Scrutin Scrutin `json:"scrutin"`
}

type Scrutin struct {
	UID         String `json:"uid"`
	Numero      String `json:"numero"`
	OrganeRef   String `json:"organeRef"`
	Legislature String `json:"legislature"`
	SessionRef  String `json:"sessionRef"`
	SeanceRef   String `json:"seanceRef"`
	DateScrutin String `json:"dateScrutin"`
	TypeVote    struct {
		CodeTypeVote    String `json:"codeTypeVote"`
		LibelleTypeVote String `json:"libelleTypeVote"`
	} `json:"typeVote"`
	Sort struct {
		Code    String `json:"code"`
		Libelle String `json:"libelle"`
	} `json:"sort"`
	Titre     String `json:"titre"`
	Demandeur struct {
		Texte String `json:"texte"`
	} `json:"demandeur"`
	Objet struct {
		Libelle String `json:"libelle"`
	} `json:"objet"`
	SyntheseVote struct {
		NombreVotants      String `json:"nombreVotants"`
		SuffragesExprimes  String `json:"suffragesExprimes"`
		NbrSuffragesRequis String `json:"nbrSuffragesRequis"`
		Decompte           struct {
			NonVotants  String `json:"nonVotants"`
			Pour        String `json:"pour"`
			Contre      String `json:"contre"`
			Abstentions String `json:"abstentions"`
		} `json:"decompte"`
	} `json:"syntheseVote"`
	VentilationVotes struct {
		Organe struct {
			OrganeRef String `json:"organeRef"`
			Groupes   *struct {
				Groupe OneOrMany[ScrutinGroupe] `json:"groupe"`
			} `json:"groupes"`
		} `json:"organe"`
	} `json:"ventilationVotes"`
}

type ScrutinGroupe struct {
	OrganeRef String `json:"organeRef"`
	Vote      struct {
		PositionMajoritaire String `json:"positionMajoritaire"`
		DecompteNominatif   *struct {
			NonVotants  *VotantList `json:"nonVotants"`
			Pours       *VotantList `json:"pours"`
			Contres     *VotantList `json:"contres"`
			Abstentions *VotantList `json:"abstentions"`
		} `json:"decompteNominatif"`
	} `json:"vote"`
}

type VotantList struct {
	Votant OneOrMany[Votant] `json:"votant"`
}

type Votant struct {
	ActeurRef         String `json:"acteurRef"`
	MandatRef         String `json:"mandatRef"`
	ParDelegation     String `json:"parDelegation"`
	CausePositionVote String `json:"causePositionVote"`
}
