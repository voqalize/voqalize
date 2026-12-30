package support

import (
	"fmt"
	"strings"

	"github.com/voqalize/voqalize/go/brainkit/kit"
)

// The shopper's past orders. frontend/src/catalog.ts draws the same ones, and the ids have
// to agree: change both.

type itemKind string

const (
	phone     itemKind = "phone"
	accessory itemKind = "accessory"
)

type item struct {
	ID, Name string
	Price    int // US dollars
	Kind     itemKind
	// Description has the words a shopper might say for it, so that the model finds the
	// right line for "my bluetooth mic".
	Description string
}

type line struct {
	ItemID string
	Qty    int
}

type order struct {
	ID, PlacedOn, Status, DeliveredOn string
	Lines                             []line
}

// items are the line items of every order.
var items = []item{
	{
		ID: "bt-mic-pro", Name: "AudioPro Clip Wireless Lavalier Mic", Price: 79, Kind: accessory,
		Description: "Bluetooth wireless clip-on lavalier microphone for phones and cameras. Pairs over Bluetooth; has a small LED that blinks blue while pairing and turns solid when connected. Charges in its case.",
	},
	{
		ID: "buds-sonic", Name: "SonicBuds Pro Wireless Earbuds", Price: 129, Kind: accessory,
		Description: "Active-noise-cancelling Bluetooth in-ear earbuds with a charging case.",
	},
	{
		ID: "charger-65w", Name: "VoltEdge 65W USB-C Fast Charger", Price: 39, Kind: accessory,
		Description: "65W USB-C GaN wall charger / power adapter for fast charging phones and laptops.",
	},
	{
		ID: "pixel-8-pro", Name: "Google Pixel 8 Pro", Price: 999, Kind: phone,
		Description: "Google's flagship phone with the Tensor G3 chip and AI camera.",
	},
	{
		ID: "case-pixel8pro", Name: "Pixel 8 Pro Armor Case", Price: 29, Kind: accessory,
		Description: "Protective shockproof case / cover for the Pixel 8 Pro.",
	},
	{
		ID: "galaxy-a55", Name: "Samsung Galaxy A55", Price: 449, Kind: phone,
		Description: "Mid-range Samsung phone with a 120Hz AMOLED screen.",
	},
}

// orders are the shopper's, the newest first.
var orders = []order{
	{
		ID: "VQ-10588", PlacedOn: "May 28, 2026", Status: "Delivered", DeliveredOn: "May 31, 2026",
		Lines: []line{{"bt-mic-pro", 1}, {"buds-sonic", 1}, {"charger-65w", 1}},
	},
	{
		ID: "VQ-10432", PlacedOn: "May 12, 2026", Status: "Delivered", DeliveredOn: "May 15, 2026",
		Lines: []line{{"pixel-8-pro", 1}, {"case-pixel8pro", 1}},
	},
	{
		ID: "VQ-10301", PlacedOn: "April 21, 2026", Status: "Delivered", DeliveredOn: "April 24, 2026",
		Lines: []line{{"galaxy-a55", 1}},
	},
}

// findItem returns the item with an id, and nil when no order has it.
func findItem(id string) *item {
	for i := range items {
		if items[i].ID == id {
			return &items[i]
		}
	}
	return nil
}

// findOrder returns the order with an id, and nil when the shopper has none.
func findOrder(id string) *order {
	for i := range orders {
		if orders[i].ID == id {
			return &orders[i]
		}
	}
	return nil
}

// detail is an order as a tool returns it to the model.
func (o order) detail() kit.Dict {
	total := 0
	lines := make([]kit.Dict, len(o.Lines))
	for i, l := range o.Lines {
		it := findItem(l.ItemID)
		total += it.Price * l.Qty
		lines[i] = kit.Dict{{"id", it.ID}, {"name", it.Name}, {"price", it.Price}, {"kind", it.Kind}, {"qty", l.Qty}}
	}
	return kit.Dict{{"id", o.ID}, {"placed_on", o.PlacedOn}, {"status", o.Status},
		{"delivered_on", o.DeliveredOn}, {"total", total}, {"items", lines}}
}

// ordersForPrompt lists every order and its items, for the model to find the ids of what
// the shopper describes.
func ordersForPrompt() string {
	var lines []string
	for _, o := range orders {
		lines = append(lines, fmt.Sprintf("Order %s — placed %s, %s %s:", o.ID, o.PlacedOn, strings.ToLower(o.Status), o.DeliveredOn))
		for _, l := range o.Lines {
			it := findItem(l.ItemID)
			lines = append(lines, fmt.Sprintf("    - %s [%s] — $%d: %s", it.Name, it.ID, it.Price, it.Description))
		}
	}
	return strings.Join(lines, "\n")
}
