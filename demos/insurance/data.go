// Package insurancedata is Chhatri Insurance's data and copy, embedded for the Go brain in
// backend-go. The Python brain and the page read the same files, so there is one source;
// go:embed cannot reach them from backend-go, which is why this file is here.
package insurancedata

import "embed"

// Persona is the character: its name, voices and languages.
//
//go:embed persona.json
var Persona []byte

// Customer is the signed-in customer, with their family, bank account and policies.
//
//go:embed data/customer.json
var Customer []byte

// Policies are the customer's policy documents, at data/policies/<policy id>.json.
//
//go:embed data/policies/*.json
var Policies embed.FS

// Network is the garages and hospitals.
//
//go:embed data/network.json
var Network []byte

// Products is the quote form of each product and the rating tables.
//
//go:embed data/products.json
var Products []byte

// QuoteCases are quotes worked out by the Python brain, which the page's tests check too.
//
//go:embed data/quote_cases.json
var QuoteCases []byte

// ClaimForm is the claim form: its sections, fields and documents.
//
//go:embed data/claim_form.json
var ClaimForm []byte

// ProductCopy is what the product pages say, the add-ons in plain words among it.
//
//go:embed content/products.json
var ProductCopy []byte

// ClaimsGuide is what happens after a claim is submitted.
//
//go:embed content/claims_guide.json
var ClaimsGuide []byte
