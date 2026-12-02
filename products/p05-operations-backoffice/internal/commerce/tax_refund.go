package commerce

import (
	"errors"
	"math/big"
	"net/http"
	"regexp"
	"strings"

	"github.com/0xmhha/nu-54v-dk-toy/packages/protocol/go/service"
)

const (
	// DefaultInstantRefundMinWon is the Korean decree minimum (15,000 KRW).
	DefaultInstantRefundMinWon = "15000"
	// DefaultInstantRefundMaxWon is the default single-checkout ceiling (1,000,000 KRW).
	DefaultInstantRefundMaxWon = "1000000"
	// MaxInstantRefundFeeBps caps the refund operator fee at 20%.
	MaxInstantRefundFeeBps = 2000
)

var (
	taxFreeShopPattern  = regexp.MustCompile(`^[0-9A-Za-z-]{4,40}$`)
	wholeWonPattern     = regexp.MustCompile(`^[1-9][0-9]{0,17}$`)
	isoCountryPattern   = regexp.MustCompile(`^[A-Z]{2}$`)
	passportHex32Regexp = regexp.MustCompile(`^0x[0-9a-f]{64}$`)

	tenBig        = big.NewInt(10)
	elevenBig     = big.NewInt(11)
	twentyBig     = big.NewInt(20)
	twentyTwoBig  = big.NewInt(22)
	bpsDenomBig   = big.NewInt(10000)
	defaultMinBig = big.NewInt(15000)

	ErrInvalidTaxInput = errors.New("invalid tax calculation input")
)

// InstantTaxRefundState is exposed on CustomerOrderState when a designated tax-free shop opts in.
type InstantTaxRefundState struct {
	Enabled bool   `json:"enabled"`
	MinWon  string `json:"minWon,omitempty"`
	MaxWon  string `json:"maxWon,omitempty"`
	FeeBps  int    `json:"feeBps,omitempty"`
}

// InstantTaxRefundPolicy configures instant VAT deduction bounds and fee for a branch.
type InstantTaxRefundPolicy struct {
	Enabled bool   `json:"enabled"`
	MinWon  string `json:"minWon,omitempty"`
	MaxWon  string `json:"maxWon,omitempty"`
	FeeBps  int    `json:"feeBps,omitempty"`
}

// TouristTaxDeclaration is the non-resident traveler declaration submitted at checkout.
// Raw passport numbers are never accepted or persisted — only a salted 32-byte SHA-256 digest.
type TouristTaxDeclaration struct {
	Eligible           bool   `json:"eligible"`
	CountryCode        string `json:"countryCode"`
	PassportDigest     string `json:"passportDigest"`
	ResidencyConfirmed *bool  `json:"residencyConfirmed,omitempty"`
}

// TaxLineInput describes one priced basket line in base units of the branch's token.
type TaxLineInput struct {
	SKU       string
	OptionKey string
	UnitPrice *big.Int
	Quantity  int64
	Tax       string // "vat10", "exempt", or ""
	TakeAway  bool
	TaxRefund bool
}

// TaxBreakdown holds exact integer amounts in token base units.
type TaxBreakdown struct {
	InstantRefundApplied bool
	GrossTotal           *big.Int
	EligibleGross        *big.Int
	SupplyAmount         *big.Int
	VatAmount            *big.Int
	FeeAmount            *big.Int
	TaxRefundDeduction   *big.Int
	NetPayable           *big.Int
}

// TaxBreakdownJSON is the wire JSON representation of TaxBreakdown (string decimal base units).
type TaxBreakdownJSON struct {
	SaleID               string `json:"saleId,omitempty"`
	InstantRefundApplied bool   `json:"instantRefundApplied"`
	TaxFreeShopCode      string `json:"taxFreeShopCode,omitempty"`
	GrossTotal           string `json:"grossTotal"`
	EligibleGross        string `json:"eligibleGross"`
	SupplyAmount         string `json:"supplyAmount"`
	VatAmount            string `json:"vatAmount"`
	FeeAmount            string `json:"feeAmount"`
	TaxRefundDeduction   string `json:"taxRefundDeduction"`
	NetPayable           string `json:"netPayable"`
	CountryCode          string `json:"countryCode,omitempty"`
	PassportDigest       string `json:"passportDigest,omitempty"`
	AuditStatus          string `json:"auditStatus,omitempty"`
}

// ToJSON converts TaxBreakdown to its canonical JSON string-unit view.
func (b *TaxBreakdown) ToJSON(taxFreeShopCode string, tourist *TouristTaxDeclaration) *TaxBreakdownJSON {
	if b == nil {
		return nil
	}
	out := &TaxBreakdownJSON{
		InstantRefundApplied: b.InstantRefundApplied,
		TaxFreeShopCode:      taxFreeShopCode,
		GrossTotal:           b.GrossTotal.String(),
		EligibleGross:        b.EligibleGross.String(),
		SupplyAmount:         b.SupplyAmount.String(),
		VatAmount:            b.VatAmount.String(),
		FeeAmount:            b.FeeAmount.String(),
		TaxRefundDeduction:   b.TaxRefundDeduction.String(),
		NetPayable:           b.NetPayable.String(),
	}
	if tourist != nil {
		out.CountryCode = tourist.CountryCode
		out.PassportDigest = strings.ToLower(tourist.PassportDigest)
	}
	if b.InstantRefundApplied {
		out.AuditStatus = "deducted"
	} else {
		out.AuditStatus = "none"
	}
	return out
}

// ValidateTouristTaxDeclaration strictly validates a checkout tourist declaration.
func ValidateTouristTaxDeclaration(d *TouristTaxDeclaration) error {
	if d == nil {
		return service.BadRequest
	}
	if !isoCountryPattern.MatchString(d.CountryCode) {
		return service.BadRequest
	}
	if !passportHex32Regexp.MatchString(strings.ToLower(d.PassportDigest)) {
		return service.BadRequest
	}
	return nil
}

// shownUnitForToken mirrors shownUnit() in packages/protocol/ts/src/commerce-tax.ts.
func shownUnitForToken(token Token) *big.Int {
	resolved := token.OrDollar()
	exp := int64(resolved.Decimals)
	if !resolved.won() {
		exp = max(0, exp-2)
	}
	return new(big.Int).Exp(tenBig, big.NewInt(exp), nil)
}

func parseWholeWonString(raw string, fallback *big.Int) (*big.Int, bool) {
	if raw == "" {
		return fallback, true
	}
	if !wholeWonPattern.MatchString(raw) {
		return nil, false
	}
	val, ok := new(big.Int).SetString(raw, 10)
	if !ok || val.Sign() <= 0 {
		return nil, false
	}
	return val, true
}

// vatFromInclusive computes half-up supply and VAT matching TS commerce-tax.ts and SQL 131:
//
//	supply = ((gross * 20 + 11 * unit) / (22 * unit)) * unit
//	vat    = gross - supply
func vatFromInclusive(gross, unit *big.Int) (supply, vat *big.Int) {
	num := new(big.Int).Mul(gross, twentyBig)
	num.Add(num, new(big.Int).Mul(elevenBig, unit))
	den := new(big.Int).Mul(twentyTwoBig, unit)
	supply = new(big.Int).Quo(num, den)
	supply.Mul(supply, unit)
	vat = new(big.Int).Sub(gross, supply)
	return supply, vat
}

// CalculateInstantTaxBreakdown implements the bit-exact integer VAT and instant tax-free
// deduction formula shared across TypeScript (`commerce-tax.ts`), Go (`tax_refund.go`),
// and PL/pgSQL (`ledger.calculate_instant_tax_refund` in migration 131).
func CalculateInstantTaxBreakdown(
	lines []TaxLineInput,
	token Token,
	taxFreeShop string,
	policy *InstantTaxRefundPolicy,
	tourist *TouristTaxDeclaration,
) (*TaxBreakdown, error) {
	if len(lines) == 0 {
		return nil, ErrInvalidTaxInput
	}
	grossTotal := new(big.Int)
	vat10Gross := new(big.Int)
	eligibleGross := new(big.Int)

	for _, line := range lines {
		if line.UnitPrice == nil || line.UnitPrice.Sign() <= 0 || line.Quantity < 1 {
			return nil, ErrInvalidTaxInput
		}
		lineTotal := new(big.Int).Mul(line.UnitPrice, big.NewInt(line.Quantity))
		grossTotal.Add(grossTotal, lineTotal)
		if line.Tax == "vat10" {
			vat10Gross.Add(vat10Gross, lineTotal)
			if line.TakeAway && line.TaxRefund {
				eligibleGross.Add(eligibleGross, lineTotal)
			}
		}
	}

	unit := shownUnitForToken(token)
	_, vatAmount := vatFromInclusive(vat10Gross, unit)
	supplyAmount := new(big.Int).Sub(grossTotal, vatAmount)

	feeAmount := new(big.Int)
	deduction := new(big.Int)
	applied := false

	resolved := token.OrDollar()
	touristEligible := tourist != nil && tourist.Eligible && (tourist.ResidencyConfirmed == nil || *tourist.ResidencyConfirmed)
	if resolved.won() && taxFreeShopPattern.MatchString(taxFreeShop) && policy != nil && policy.Enabled && touristEligible {
		minWon, minOK := parseWholeWonString(policy.MinWon, defaultMinBig)
		maxWon, maxOK := parseWholeWonString(policy.MaxWon, nil)
		boundsOK := minOK && maxOK && (maxWon == nil || maxWon.Cmp(minWon) >= 0)
		feeOK := policy.FeeBps >= 0 && policy.FeeBps <= MaxInstantRefundFeeBps

		if boundsOK && feeOK && eligibleGross.Sign() > 0 {
			minThreshold := new(big.Int).Mul(minWon, unit)
			aboveMin := eligibleGross.Cmp(minThreshold) >= 0
			belowMax := maxWon == nil || eligibleGross.Cmp(new(big.Int).Mul(maxWon, unit)) <= 0
			if aboveMin && belowMax {
				_, vatEligible := vatFromInclusive(eligibleGross, unit)
				if policy.FeeBps > 0 {
					// feeAmount = ((vatEligible * feeBps) / (10000 * unit)) * unit
					feeNum := new(big.Int).Mul(vatEligible, big.NewInt(int64(policy.FeeBps)))
					feeDen := new(big.Int).Mul(bpsDenomBig, unit)
					feeAmount = new(big.Int).Quo(feeNum, feeDen)
					feeAmount.Mul(feeAmount, unit)
				}
				deduction = new(big.Int).Sub(vatEligible, feeAmount)
				applied = deduction.Sign() > 0
			}
		}
	}

	return &TaxBreakdown{
		InstantRefundApplied: applied,
		GrossTotal:           grossTotal,
		EligibleGross:        eligibleGross,
		SupplyAmount:         supplyAmount,
		VatAmount:            vatAmount,
		FeeAmount:            feeAmount,
		TaxRefundDeduction:   deduction,
		NetPayable:           new(big.Int).Sub(grossTotal, deduction),
	}, nil
}

type taxPreviewLineRequest struct {
	SKU       string `json:"sku"`
	OptionKey string `json:"optionKey,omitempty"`
	UnitPrice string `json:"unitPrice"`
	Quantity  int64  `json:"quantity"`
	Tax       string `json:"tax,omitempty"`
	TakeAway  bool   `json:"takeAway,omitempty"`
	TaxRefund bool   `json:"taxRefund,omitempty"`
}

type taxPreviewRequest struct {
	TaxFreeShop      string                  `json:"taxFreeShop,omitempty"`
	Policy           *InstantTaxRefundPolicy `json:"policy,omitempty"`
	TouristTaxRefund *TouristTaxDeclaration  `json:"touristTaxRefund,omitempty"`
	Token            *Token                  `json:"token,omitempty"`
	Lines            []taxPreviewLineRequest `json:"lines"`
}

// HandleTaxPreview computes an instant tax-free breakdown preview without mutating state.
// Available for operator menu previews, kiosk checkouts, and customer pre-checkout calculations.
func (h HTTP) HandleTaxPreview(w http.ResponseWriter, r *http.Request) {
	branch := r.PathValue("branch")
	if !operatorRef.MatchString(branch) {
		http.NotFound(w, r)
		return
	}
	var req taxPreviewRequest
	if !decodeStrict(w, r, 16<<10, &req) || len(req.Lines) == 0 || len(req.Lines) > 50 {
		errorResponse(w, service.BadRequest, nil)
		return
	}
	token := Token{Name: "NU54 Test KRW", Symbol: "tKRW", Label: "tKRW", Decimals: 2}
	if profile, ok := h.Profiles[branch]; ok {
		token = profile.Token
	}
	if req.Token != nil && req.Token.Valid() {
		token = *req.Token
	}
	lines := make([]TaxLineInput, 0, len(req.Lines))
	for _, line := range req.Lines {
		price, ok := new(big.Int).SetString(line.UnitPrice, 10)
		if !ok || price.Sign() <= 0 || line.Quantity < 1 || line.Quantity > 1000 {
			errorResponse(w, service.BadRequest, nil)
			return
		}
		lines = append(lines, TaxLineInput{
			SKU:       line.SKU,
			OptionKey: line.OptionKey,
			UnitPrice: price,
			Quantity:  line.Quantity,
			Tax:       line.Tax,
			TakeAway:  line.TakeAway,
			TaxRefund: line.TaxRefund,
		})
	}
	breakdown, err := CalculateInstantTaxBreakdown(lines, token, req.TaxFreeShop, req.Policy, req.TouristTaxRefund)
	if err != nil {
		errorResponse(w, service.BadRequest, nil)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"status":       "ok",
		"taxBreakdown": breakdown.ToJSON(req.TaxFreeShop, req.TouristTaxRefund),
	})
}
