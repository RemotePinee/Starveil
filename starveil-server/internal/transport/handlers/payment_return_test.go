package handlers

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestPaymentReturnIncludesDeepLinkAndEscapesXSS(t *testing.T) {
	h := NewPayment(nil)
	req := httptest.NewRequest(http.MethodGet, `/api/v1.Payment/return?out_trade_no=SP123<script>`, nil)
	rec := httptest.NewRecorder()
	h.paymentReturn(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d", rec.Code)
	}
	body := rec.Body.String()
	if !strings.Contains(body, "starveil://pay/return?order_code=SP123%3Cscript%3E") {
		t.Fatalf("expected escaped deep link in body, got: %s", body)
	}
	if strings.Contains(body, "<script>alert") || strings.Contains(body, "SP123<script>") {
		t.Fatalf("raw unescaped query param leaked into HTML: %s", body)
	}
}
