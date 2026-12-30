package contract

import (
	_ "embed"
	"strings"
)

// RetryText is the note Python sends on the one retry after a malformed
// function call: voqalize.sdk.voice._RETRY_TEXT. TestRetryText holds this
// copy to the value recorded in surface/python.json.
var RetryText = strings.TrimSuffix(retryText, "\n")

//go:embed retry.txt
var retryText string
