package cli

// The documentation points the regulatory dossier lists (P17, docs/plans/p17-regulatory-dossier-spec.md
// §1, §2.2, CLI-INV-204), in each law's own order. Asks is a summary in our words, never a quotation.
// Which controls give evidence toward a point comes from frameworkMap through Criteria, never from
// here (Law 2). Supply is what the maker must supply, also where Proofbound has evidence.

// lawsAsOf is the day a person last read the law texts below.
const lawsAsOf = "2026-12-15"

type dossierLaw struct {
	ID        string `json:"id"`        // the --for value
	Framework string `json:"framework"` // its name in frameworkMap
	Name      string `json:"name"`
	Who       string `json:"who"`
	Dates     string `json:"dates"`
	Keep      string `json:"keep"`
	Note      string `json:"note,omitempty"`
}

var dossierLaws = []dossierLaw{
	{ID: "cra", Framework: fwEUCRA, Name: "Cyber Resilience Act, Regulation (EU) 2024/2847",
		Who:   "Manufacturers of products with digital elements made available on the EU market.",
		Dates: "Applies from 11 December 2027; the Art. 14 reporting obligations have applied since 11 September 2026 (Art. 71(2)).",
		Keep:  "At least 10 years after the product is placed on the market, or for the support period, whichever is longer (Art. 13(13)).",
		Note:  "Annex VII, the content of the technical documentation (Art. 31). Microenterprises and small enterprises may give them on the Commission's simplified form once it is adopted (Art. 33(5))."},
	{ID: "ai-act", Framework: fwEUAIA, Name: "AI Act, Regulation (EU) 2024/1689, as amended by Regulation (EU) 2026/1744",
		Who:   "Only providers of a high-risk AI system, and not for a system that is high-risk only through a product under Annex I, Section B (machinery among them), to which almost none of the Act applies (Art. 2(2)). Using a coding agent to write software does not make that software a high-risk AI system.",
		Dates: "For high-risk AI systems: 2 December 2027 (Annex III) and 2 August 2028 (Annex I, Section A) (Art. 113).",
		Keep:  "The technical documentation and the quality system's documentation, for 10 years after the system is placed on the market or put into service (Art. 18(1)).",
		Note:  "Annex IV, the technical documentation (Art. 11), and Art. 17(1), the quality management system. SMEs, start-ups and small mid-caps may give the Annex IV points on the Commission's simplified form once it is established (Art. 11(1)), and some SMEs may keep a simplified quality management system (Art. 63(1))."},
}

type dossierPoint struct {
	Law, Ref, Asks string
	When           string // the law's own condition, where the point applies only sometimes
	Criteria       []string
	Supply         string
}

var dossierPoints = []dossierPoint{
	// Cyber Resilience Act, Annex VII.
	{"cra", "Annex VII(1)(a)", "the product's intended purpose", "", nil, "the intended purpose"},
	{"cra", "Annex VII(1)(b)", "the software versions that affect the cybersecurity requirements", "", nil, "the version list; the range's head commit can identify the source of one version"},
	{"cra", "Annex VII(1)(c)", "photographs or illustrations of the product", "the product is hardware", nil, "the pictures"},
	{"cra", "Annex VII(1)(d)", "the user information and instructions of Annex II", "", nil, "the user information and instructions"},
	{"cra", "Annex VII(2)(a)", "design and development information, including the system architecture", "", []string{"Annex VII(2)(a)"}, "the architecture description, and the specs themselves"},
	{"cra", "Annex VII(2)(b)", "the vulnerability handling processes: the software bill of materials, the disclosure policy, the contact address and how updates are distributed securely", "", nil, "all of it"},
	{"cra", "Annex VII(2)(c)", "the production and monitoring processes, and how they are validated", "", nil, "the description and validation of the processes; a gate on each change validates neither the production process nor the monitoring process"},
	{"cra", "Annex VII(3)", "the cybersecurity risk assessment (Art. 13) and how the Annex I Part I requirements apply", "", nil, "the risk assessment"},
	{"cra", "Annex VII(4)", "what was considered in setting the support period (Art. 13(8))", "", nil, "the reasons for the support period"},
	{"cra", "Annex VII(5)", "the harmonised standards, common specifications or certification schemes applied, or the solutions used instead", "", nil, "the list"},
	{"cra", "Annex VII(6)", "reports of the tests that verify the product and the vulnerability handling against Annex I", "", nil, "the security test reports; Proofbound records only whether tests notice undone code, not whether they test a cybersecurity requirement"},
	{"cra", "Annex VII(7)", "a copy of the EU declaration of conformity", "", nil, "the declaration"},
	{"cra", "Annex VII(8)", "the software bill of materials", "a market surveillance authority asks for it with reasons", nil, "the software bill of materials"},

	// AI Act, Annex IV.
	{"ai-act", "Annex IV(1)(a)", "the intended purpose, the provider and the version in relation to earlier ones", "", nil, "the description; the range's base and head can identify the source of two versions"},
	{"ai-act", "Annex IV(1)(b)", "how the system interacts with hardware or software that is not part of it", "", nil, "the description"},
	{"ai-act", "Annex IV(1)(c)", "the versions of relevant software or firmware and any update requirements", "", nil, "the versions"},
	{"ai-act", "Annex IV(1)(d)", "every form in which the system is placed on the market or put into service", "", nil, "the list"},
	{"ai-act", "Annex IV(1)(e)", "the hardware the system is meant to run on", "", nil, "the description"},
	{"ai-act", "Annex IV(1)(f)", "photographs or illustrations of the product", "the system is a component of a product", nil, "the pictures"},
	{"ai-act", "Annex IV(1)(g)", "a basic description of the user interface given to the deployer", "", nil, "the description"},
	{"ai-act", "Annex IV(1)(h)", "the instructions for use for the deployer", "", nil, "the instructions"},
	{"ai-act", "Annex IV(2)(a)", "the methods and steps of development, including third-party pre-trained systems and tools", "", []string{"Annex IV(2)(a)"}, "the description, including every coding agent, pre-trained system and tool used"},
	{"ai-act", "Annex IV(2)(b)", "the design specifications: general logic, key design choices, assumptions and trade-offs", "", nil, "the design specifications"},
	{"ai-act", "Annex IV(2)(c)", "the system architecture and the computing resources used", "", nil, "the architecture description"},
	{"ai-act", "Annex IV(2)(d)", "the data requirements: training data, its origin, selection, labelling and cleaning", "", nil, "the datasheets"},
	{"ai-act", "Annex IV(2)(e)", "an assessment of the human oversight measures needed (Art. 14)", "", nil, "the assessment; a review of the code is not human oversight of the running system"},
	{"ai-act", "Annex IV(2)(f)", "any pre-determined changes to the system and its performance", "changes to the system are pre-determined", nil, "the description"},
	{"ai-act", "Annex IV(2)(g)", "the validation and testing procedures, the data and metrics used, and dated, signed test logs and reports", "", []string{"Annex IV(2)(g)"}, "the validation of the system itself: data, metrics, accuracy and robustness, with its signed reports"},
	{"ai-act", "Annex IV(2)(h)", "the cybersecurity measures in place", "", nil, "the measures"},
	{"ai-act", "Annex IV(3)", "how the system is monitored and controlled: its capabilities, limits, accuracy and foreseeable risks", "", nil, "the description"},
	{"ai-act", "Annex IV(4)", "why the performance metrics suit the system", "", nil, "the reasons"},
	{"ai-act", "Annex IV(5)", "the risk management system (Art. 9)", "", nil, "the description"},
	{"ai-act", "Annex IV(6)", "the relevant changes made to the system through its lifecycle", "", []string{"Art. 11 and Annex IV(6)"}, "which changes are relevant, and the changes outside this range or this repository (data, models, configuration)"},
	{"ai-act", "Annex IV(7)", "the harmonised standards applied, or the solutions used instead", "", nil, "the list"},
	{"ai-act", "Annex IV(8)", "a copy of the EU declaration of conformity (Art. 47)", "", nil, "the declaration"},
	{"ai-act", "Annex IV(9)", "how performance is evaluated after the system is on the market, with the monitoring plan (Art. 72)", "", nil, "the plan"},

	// AI Act, Art. 17(1): the quality management system.
	{"ai-act", "Art. 17(1)(a)", "a strategy for regulatory compliance, including how modifications are managed", "", []string{"Art. 17(1)(a)"}, "the written strategy and procedures"},
	{"ai-act", "Art. 17(1)(b)", "how the system's design is made, controlled and verified", "", []string{"Art. 17(1)(b)"}, "the written procedures"},
	{"ai-act", "Art. 17(1)(c)", "how development, quality control and quality assurance are done", "", []string{"Art. 17(1)(c)"}, "the written procedures"},
	{"ai-act", "Art. 17(1)(d)", "the examination, test and validation done before, during and after development, and how often", "", []string{"Art. 17(1)(d)"}, "the written procedures, their frequency, and the tests of the system itself"},
	{"ai-act", "Art. 17(1)(e)", "the technical specifications and standards applied, and the means used where standards do not cover a requirement", "", nil, "the list and the means"},
	{"ai-act", "Art. 17(1)(f)", "how data is managed, from acquisition to retention", "", nil, "the procedures"},
	{"ai-act", "Art. 17(1)(g)", "the risk management system (Art. 9)", "", nil, "the system"},
	{"ai-act", "Art. 17(1)(h)", "the post-market monitoring system (Art. 72)", "", nil, "the system"},
	{"ai-act", "Art. 17(1)(i)", "how serious incidents are reported (Art. 73)", "", nil, "the procedures; Proofbound reports nothing to any authority"},
	{"ai-act", "Art. 17(1)(j)", "how communication with authorities, notified bodies, operators and customers is handled", "", nil, "the procedures"},
	{"ai-act", "Art. 17(1)(k)", "how all relevant documentation and information is kept", "", []string{"Art. 17(1)(k)"}, "the record-keeping procedures and the records outside this repository"},
	{"ai-act", "Art. 17(1)(l)", "how resources are managed, including security of supply", "", nil, "the measures"},
	{"ai-act", "Art. 17(1)(m)", "who in management and staff is accountable for each of these", "", nil, "the accountability framework"},
}
