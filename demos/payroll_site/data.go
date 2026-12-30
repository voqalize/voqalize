// Package payrollsitedata is Paynora's facts and copy, embedded for the Go brain in
// backend-go. The Python brain and the page read the same files, so there is one source;
// go:embed cannot reach them from backend-go, which is why this file is here.
package payrollsitedata

import _ "embed"

// Persona is the character: its name, voices and languages.
//
//go:embed persona.json
var Persona []byte

// Product is the brand, the modules, the plans, the customers and the tax rules.
//
//go:embed data/product.json
var Product []byte

// TaxExample is the worked example on the tax page.
//
//go:embed data/tax_example.json
var TaxExample []byte

// Site is the page's copy, the lead card's words and the sales calendar.
//
//go:embed content/site.json
var Site []byte
