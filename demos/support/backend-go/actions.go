package support

// This file is the contract with the page: `voqalize types` reads it and writes
// frontend/src/actions.gen.ts. The generator copies a doc comment on an action, an event
// or a field into that file, so what is only for Go readers stands apart from the
// declaration, as here.
//
// Every action but SetPhotoCheck is also the arguments of the tool that sends it. A
// default says what the page is sent when the model leaves the field out; every field of
// an action is always sent.

// DiagnosticResult is how one check of the checklist went.
type DiagnosticResult string

const (
	OK    DiagnosticResult = "ok"
	Issue DiagnosticResult = "issue"
)

// JSONSchemaEnum lists the results, for the model.
func (DiagnosticResult) JSONSchemaEnum() []any { return []any{OK, Issue} }

// RefundMethod is where the money goes.
type RefundMethod string

const (
	OriginalPayment RefundMethod = "original_payment"
	StoreCredit     RefundMethod = "store_credit"
)

// JSONSchemaEnum lists the methods, for the model.
func (RefundMethod) JSONSchemaEnum() []any { return []any{OriginalPayment, StoreCredit} }

type OpenOrders struct{}

func (OpenOrders) ActionName() string { return "open_orders" }

type OpenOrder struct {
	OrderID string `json:"order_id"`
}

func (OpenOrder) ActionName() string { return "open_order" }

type HighlightItem struct {
	OrderID string `json:"order_id"`
	ItemID  string `json:"item_id"`
}

func (HighlightItem) ActionName() string { return "highlight_item" }

type StartDiagnostics struct {
	OrderID string   `json:"order_id"`
	ItemID  string   `json:"item_id"`
	Steps   []string `json:"steps"`
}

func (StartDiagnostics) ActionName() string { return "start_diagnostics" }

type RecordDiagnostic struct {
	Step    int              `json:"step"`
	Summary string           `json:"summary"`
	Result  DiagnosticResult `json:"result" default:"ok"`
}

func (RecordDiagnostic) ActionName() string { return "record_diagnostic" }

type CompleteDiagnostics struct {
	Resolved bool   `json:"resolved"`
	Reason   string `json:"reason" default:""`
}

func (CompleteDiagnostics) ActionName() string { return "complete_diagnostics" }

type StartReturn struct {
	OrderID string `json:"order_id"`
	ItemID  string `json:"item_id"`
	Reason  string `json:"reason"`
}

func (StartReturn) ActionName() string { return "start_return" }

type RequestPhoto struct{}

func (RequestPhoto) ActionName() string { return "request_photo" }

type SetPhotoCheck struct {
	Matches    bool   `json:"matches"`
	BoxPresent bool   `json:"box_present"`
	Passed     bool   `json:"passed"`
	Note       string `json:"note"`
}

func (SetPhotoCheck) ActionName() string { return "set_photo_check" }

type FillReturnForm struct {
	Reason       string       `json:"reason"`
	Condition    string       `json:"condition" default:"Opened — defective"`
	RefundMethod RefundMethod `json:"refund_method" default:"original_payment"`
	Notes        string       `json:"notes" default:""`
}

func (FillReturnForm) ActionName() string { return "fill_return_form" }

// What the shopper does on the page. Both events carry what they are about, which a
// gesture seldom should: a value in the context goes stale when the screen moves. These do
// not, and the page is the only place that has them.

// The shopper photographed the item they are returning.
type PhotoUploaded struct {
	ItemID string `json:"item_id" default:""`
	// A data: URL — the captured frame, base64 in its tail.
	Image string `json:"image" default:""`
}

// The shopper tapped submit, and the browser minted the confirmation number.
type ReturnSubmitted struct {
	OrderID string `json:"order_id" default:""`
	ItemID  string `json:"item_id" default:""`
	RMA     string `json:"rma" default:""`
}
