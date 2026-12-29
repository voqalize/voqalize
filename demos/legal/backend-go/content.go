package legal

// The matter: in-house counsel at Acme Robotics reviews an agreement with a cloud vendor
// before signing. All of it is made up. The clauses' text is also in
// frontend/src/content.ts: change both.
const (
	client        = "Acme Robotics, Inc."
	counterparty  = "Nimbus Cloud Systems, Inc."
	documentTitle = "Master Services Agreement"
	governingLaw  = "Delaware"
)

type clause struct {
	ID                    ClauseID
	Number, Heading, Text string
}

// document is one of the matter's other papers. Only what it is, not its text: enough to
// answer "search the data room" without a second contract.
type document struct{ ID, Name, Description string }

// deal is an earlier one, to compare termination rights with.
type deal struct{ Name, TerminationTerms string }

// rule is a position Acme's lawyers hold a vendor's paper to. Only the liability cap
// fails in this agreement, so that there is one real issue to catch and not a wall of
// nitpicks.
type rule struct {
	Name              string
	ClauseID          ClauseID
	Status, Rule, Why string
}

// findClause returns the clause with an id, and nil when the agreement has none.
func findClause(id ClauseID) *clause {
	for i := range clauses {
		if clauses[i].ID == id {
			return &clauses[i]
		}
	}
	return nil
}

var clauses = []clause{
	{
		ID: "c1", Number: "1", Heading: "Services",
		Text: "Nimbus Cloud Systems, Inc. (“Vendor”) shall provide Acme Robotics, Inc. (“Customer”) with access to Vendor's fleet-telemetry cloud platform (the “Services”) as described in each Order Form, including hosting, data ingestion, and analytics dashboards for Customer's robotics fleet. Vendor shall perform the Services in a professional and workmanlike manner consistent with generally accepted industry standards.",
	},
	{
		ID: "c2", Number: "2", Heading: "Term & Termination",
		Text: "This Agreement commences on the Effective Date and continues for an initial term of thirty-six (36) months, automatically renewing for successive twelve (12) month terms unless either party gives ninety (90) days' written notice of non-renewal. Either party may terminate for the other party's uncured material breach following thirty (30) days' written notice. Customer may terminate for convenience upon one hundred eighty (180) days' written notice, subject to payment of a wind-down fee equal to twenty-five percent (25%) of the remaining committed contract value.",
	},
	{
		ID: "c3", Number: "3", Heading: "Fees & Payment",
		Text: "Customer shall pay the fees set forth in each Order Form within thirty (30) days of invoice. Fees are non-refundable except as expressly stated herein. Vendor may increase fees upon renewal by no more than five percent (5%) annually over the prior term's fees, with sixty (60) days' advance notice. Late payments accrue interest at one and one-half percent (1.5%) per month or the maximum rate permitted by law, whichever is lower.",
	},
	{
		ID: "c4", Number: "4", Heading: "Confidentiality",
		Text: "Each party shall protect the other's Confidential Information using at least the same degree of care it uses for its own confidential information of similar importance, and in no event less than reasonable care. Confidentiality obligations survive termination for a period of five (5) years, except with respect to trade secrets, which shall be protected for as long as the information retains trade secret status under applicable law.",
	},
	{
		ID: "c5", Number: "5", Heading: "Data Protection",
		Text: "Vendor shall process Customer Personal Information solely as necessary to provide the Services and in accordance with the California Consumer Privacy Act, as amended by the California Privacy Rights Act (CCPA/CPRA), and other applicable US data-protection law. Vendor shall implement commercially reasonable administrative, technical, and physical safeguards designed to protect Customer Personal Information. Vendor shall notify Customer of a confirmed data breach affecting Customer Personal Information without undue delay, and in no event later than seventy-two (72) hours after Vendor becomes aware of the breach.",
	},
	{
		ID: "c6", Number: "6", Heading: "Intellectual Property",
		Text: "As between the parties, Customer retains all right, title, and interest in Customer Data and Customer's pre-existing intellectual property. Vendor retains all right, title, and interest in the Services, the underlying platform, and any general learnings, provided such learnings do not include and cannot be used to reconstruct Customer Data. Vendor grants Customer a non-exclusive, non-transferable license to use the Services during the term solely for Customer's internal business purposes.",
	},
	{
		ID: "c7", Number: "7", Heading: "Indemnification",
		Text: "Vendor shall defend, indemnify, and hold harmless Customer against any third-party claim alleging that the Services infringe a US patent, copyright, or trade secret, and shall indemnify Customer for breaches of Vendor's confidentiality and data-protection obligations under Sections 4 and 5. Customer shall indemnify Vendor against third-party claims arising from Customer's misuse of the Services in violation of this Agreement.",
	},
	{
		ID: "c8", Number: "8", Heading: "Limitation of Liability",
		Text: "EXCEPT FOR A PARTY'S INDEMNIFICATION OBLIGATIONS UNDER SECTION 7, NEITHER PARTY SHALL BE LIABLE FOR ANY INDIRECT, INCIDENTAL, SPECIAL, CONSEQUENTIAL, OR PUNITIVE DAMAGES. EACH PARTY'S TOTAL AGGREGATE LIABILITY ARISING OUT OF OR RELATED TO THIS AGREEMENT SHALL NOT EXCEED TWO HUNDRED FIFTY THOUSAND DOLLARS ($250,000), REGARDLESS OF THE THEORY OF LIABILITY, AND REGARDLESS OF WHETHER EITHER PARTY HAS BEEN ADVISED OF THE POSSIBILITY OF SUCH DAMAGES.",
	},
	{
		ID: "c9", Number: "9", Heading: "Insurance",
		Text: "Vendor shall maintain, at its own expense, commercial general liability insurance with limits of not less than $2,000,000 per occurrence, technology errors and omissions insurance with limits of not less than $3,000,000 per claim, and cyber liability insurance with limits of not less than $3,000,000 per claim, and shall provide Customer with certificates of insurance upon request.",
	},
	{
		ID: "c10", Number: "10", Heading: "Governing Law & Dispute Resolution",
		Text: "This Agreement shall be governed by the laws of the State of Delaware, without regard to its conflict-of-laws principles. Any dispute arising out of or relating to this Agreement shall be resolved by binding arbitration administered by the American Arbitration Association (AAA) under its Commercial Arbitration Rules, seated in Wilmington, Delaware, before a single arbitrator. Either party may seek injunctive relief in a court of competent jurisdiction to protect its intellectual property or Confidential Information.",
	},
}

var dataRoom = []document{
	{"d1", "Nimbus MSA — this draft", "The Master Services Agreement currently under review."},
	{"d2", "Nimbus MSA — Order Form No. 1", "Initial order form: fleet-telemetry platform scope, fees, and term."},
	{"d3", "Nimbus DPA Amendment (2024)", "Prior data-processing addendum amendment already on file for this vendor."},
	{"d4", "Nimbus litigation & background search", "External docket/records search on Nimbus Cloud Systems, Inc. and its principals."},
}

var priorDeals = []deal{
	{"TerraLogix DataWorks MSA (closed Q3 2025)", "180-day termination-for-convenience notice, 15% wind-down fee, 30-day cure period for material breach."},
	{"Meridian Robotics MSA (closed Q4 2025)", "120-day termination-for-convenience notice, no wind-down fee, 45-day cure period for material breach."},
}

var playbook = []rule{
	{
		Name: "liability_cap_floor", ClauseID: "c8", Status: "fails",
		Rule: "Aggregate liability cap must be no lower than $2,000,000 (or 12 months' fees, whichever is greater), and the cap must not apply to breaches of confidentiality or data-protection obligations, which should be uncapped or capped separately at a materially higher amount.",
		Why:  "Section 8 caps aggregate liability at a flat $250,000 with no carve-out for confidentiality or data-protection breaches — well below the $2,000,000 floor, and it would cap Vendor's exposure for a data breach at the same $250,000, which does not match the risk (Customer fleet telemetry plus any Personal Information Vendor processes).",
	},
	{
		Name: "termination_for_convenience", ClauseID: "c2", Status: "passes",
		Rule: "Customer must retain a termination-for-convenience right without an excessive wind-down penalty.",
		Why:  "Section 2 grants a 180-day termination-for-convenience right; the 25% wind-down fee is within Acme's tolerance.",
	},
	{
		Name: "data_breach_notice_window", ClauseID: "c5", Status: "passes",
		Rule: "Vendor must notify Customer of a confirmed data breach within 72 hours.",
		Why:  "Section 5 commits to 72-hour breach notification, matching Acme's standard.",
	},
}
