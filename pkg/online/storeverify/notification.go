package storeverify

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"slices"
	"strings"
	"time"
)

// App Store Server Notifications V2 notification types.
const (
	NotificationConsumptionRequest     = "CONSUMPTION_REQUEST"
	NotificationDidChangeRenewalPref   = "DID_CHANGE_RENEWAL_PREF"
	NotificationDidChangeRenewalStatus = "DID_CHANGE_RENEWAL_STATUS"
	NotificationDidFailToRenew         = "DID_FAIL_TO_RENEW"
	NotificationDidRenew               = "DID_RENEW"
	NotificationExpired                = "EXPIRED"
	NotificationExternalPurchaseToken  = "EXTERNAL_PURCHASE_TOKEN"
	NotificationGracePeriodExpired     = "GRACE_PERIOD_EXPIRED"
	NotificationOfferRedeemed          = "OFFER_REDEEMED"
	NotificationOneTimeCharge          = "ONE_TIME_CHARGE"
	NotificationPriceIncrease          = "PRICE_INCREASE"
	NotificationRefund                 = "REFUND"
	NotificationRefundDeclined         = "REFUND_DECLINED"
	NotificationRefundReversed         = "REFUND_REVERSED"
	NotificationRenewalExtended        = "RENEWAL_EXTENDED"
	NotificationRenewalExtension       = "RENEWAL_EXTENSION"
	NotificationRevoke                 = "REVOKE"
	NotificationSubscribed             = "SUBSCRIBED"
	NotificationTest                   = "TEST"
)

// Common App Store Server Notifications V2 subtypes.
const (
	SubtypeAccepted          = "ACCEPTED"
	SubtypeAutoRenewDisabled = "AUTO_RENEW_DISABLED"
	SubtypeAutoRenewEnabled  = "AUTO_RENEW_ENABLED"
	SubtypeBillingRecovery   = "BILLING_RECOVERY"
	SubtypeBillingRetry      = "BILLING_RETRY"
	SubtypeDowngrade         = "DOWNGRADE"
	SubtypeFailure           = "FAILURE"
	SubtypeGracePeriod       = "GRACE_PERIOD"
	SubtypeInitialBuy        = "INITIAL_BUY"
	SubtypePending           = "PENDING"
	SubtypePriceIncrease     = "PRICE_INCREASE"
	SubtypeProductNotForSale = "PRODUCT_NOT_FOR_SALE"
	SubtypeResubscribe       = "RESUBSCRIBE"
	SubtypeSummary           = "SUMMARY"
	SubtypeUpgrade           = "UPGRADE"
	SubtypeVoluntary         = "VOLUNTARY"
)

// NotificationSummary holds summary fields carried by bulk RENEWAL_EXTENSION / SUMMARY notifications.
type NotificationSummary struct {
	ProductID              string
	RequestIdentifier      string
	StorefrontCountryCodes []string
	SucceededCount         int64
	FailedCount            int64
}

// Notification is a verified App Store Server Notification V2 payload, together with its
// verified inner Transaction and RenewalInfo when present.
type Notification struct {
	NotificationType         string
	Subtype                  string
	NotificationUUID         string
	Version                  string
	SignedDate               time.Time
	Environment              Environment
	BundleID                 string
	BundleVersion            string
	AppAppleID               int64
	Status                   int
	ConsumptionRequestReason string
	// Transaction is the verified inner signedTransactionInfo, or nil when absent (such as TEST notifications).
	Transaction *Transaction
	// RenewalInfo is the verified inner signedRenewalInfo, or nil when absent.
	RenewalInfo *RenewalInfo
	// Summary is non-nil for RENEWAL_EXTENSION / SUMMARY notifications.
	Summary *NotificationSummary
}

type rawNotification struct {
	NotificationType string `json:"notificationType"`
	Subtype          string `json:"subtype"`
	NotificationUUID string `json:"notificationUUID"`
	Version          string `json:"version"`
	SignedDate       int64  `json:"signedDate"`
	Data             *struct {
		AppAppleID               int64  `json:"appAppleId"`
		BundleID                 string `json:"bundleId"`
		BundleVersion            string `json:"bundleVersion"`
		Environment              string `json:"environment"`
		SignedTransactionInfo    string `json:"signedTransactionInfo"`
		SignedRenewalInfo        string `json:"signedRenewalInfo"`
		Status                   int    `json:"status"`
		ConsumptionRequestReason string `json:"consumptionRequestReason"`
	} `json:"data"`
	Summary *struct {
		RequestIdentifier      string   `json:"requestIdentifier"`
		Environment            string   `json:"environment"`
		AppAppleID             int64    `json:"appAppleId"`
		BundleID               string   `json:"bundleId"`
		ProductID              string   `json:"productId"`
		StorefrontCountryCodes []string `json:"storefrontCountryCodes"`
		SucceededCount         int64    `json:"succeededCount"`
		FailedCount            int64    `json:"failedCount"`
	} `json:"summary"`
}

// VerifyNotification verifies an App Store Server Notification V2 signedPayload JWS,
// checks its bundle ID, environment and AppAppleID, and independently verifies any
// nested signedTransactionInfo and signedRenewalInfo JWS payloads.
func (a *AppStore) VerifyNotification(signedPayload string) (Notification, error) {
	if a == nil || strings.TrimSpace(a.BundleID) == "" {
		return Notification{}, fmt.Errorf("%w: BundleID is required", ErrInvalidConfig)
	}
	var raw rawNotification
	if err := a.verifyJWS(signedPayload, &raw, func() (Environment, int64) {
		switch {
		case raw.Data != nil:
			return Environment(raw.Data.Environment), raw.SignedDate
		case raw.Summary != nil:
			return Environment(raw.Summary.Environment), raw.SignedDate
		default:
			return "", raw.SignedDate
		}
	}); err != nil {
		return Notification{}, err
	}

	if raw.NotificationType == "" || raw.NotificationUUID == "" {
		return Notification{}, fmt.Errorf("%w: notification missing notificationType or notificationUUID", ErrInvalidJWS)
	}
	if raw.Version != "" && !strings.HasPrefix(raw.Version, "2.") {
		return Notification{}, fmt.Errorf("%w: unsupported notification version %q", ErrInvalidJWS, raw.Version)
	}

	n := Notification{
		NotificationType: raw.NotificationType,
		Subtype:          raw.Subtype,
		NotificationUUID: raw.NotificationUUID,
		Version:          raw.Version,
		SignedDate:       millisToTime(raw.SignedDate),
	}

	switch {
	case raw.Data != nil && raw.Summary != nil:
		return Notification{}, fmt.Errorf("%w: notification has both data and summary", ErrInvalidJWS)
	case raw.Data != nil:
		n.Environment = Environment(raw.Data.Environment)
		n.BundleID = raw.Data.BundleID
		n.BundleVersion = raw.Data.BundleVersion
		n.AppAppleID = raw.Data.AppAppleID
		n.Status = raw.Data.Status
		n.ConsumptionRequestReason = raw.Data.ConsumptionRequestReason
	case raw.Summary != nil:
		n.Environment = Environment(raw.Summary.Environment)
		n.BundleID = raw.Summary.BundleID
		n.AppAppleID = raw.Summary.AppAppleID
		n.Summary = &NotificationSummary{
			ProductID:              raw.Summary.ProductID,
			RequestIdentifier:      raw.Summary.RequestIdentifier,
			StorefrontCountryCodes: slices.Clone(raw.Summary.StorefrontCountryCodes),
			SucceededCount:         raw.Summary.SucceededCount,
			FailedCount:            raw.Summary.FailedCount,
		}
	default:
		return Notification{}, fmt.Errorf("%w: notification has neither data nor summary", ErrInvalidJWS)
	}

	if n.BundleID != a.BundleID {
		return Notification{}, fmt.Errorf("%w: got %q, want %q", ErrBundleMismatch, n.BundleID, a.BundleID)
	}
	if !a.allowsEnv(n.Environment) {
		return Notification{}, fmt.Errorf("%w: %q", ErrEnvironmentMismatch, n.Environment)
	}
	if n.Environment == EnvProduction {
		if a.AppAppleID == 0 {
			return Notification{}, fmt.Errorf("%w: AppAppleID is required for Production notifications", ErrInvalidConfig)
		}
		if n.AppAppleID != a.AppAppleID {
			return Notification{}, fmt.Errorf("%w: got %d, want %d", ErrAppAppleIDMismatch, n.AppAppleID, a.AppAppleID)
		}
	} else if a.AppAppleID != 0 && n.AppAppleID != 0 && n.AppAppleID != a.AppAppleID {
		return Notification{}, fmt.Errorf("%w: got %d, want %d", ErrAppAppleIDMismatch, n.AppAppleID, a.AppAppleID)
	}

	if raw.Data != nil && raw.Data.SignedTransactionInfo != "" {
		tx, err := a.VerifyTransaction(raw.Data.SignedTransactionInfo)
		if err != nil {
			return Notification{}, fmt.Errorf("storeverify: signedTransactionInfo: %w", err)
		}
		if tx.Environment != n.Environment {
			return Notification{}, fmt.Errorf("%w: inner transaction environment %q does not match notification %q", ErrEnvironmentMismatch, tx.Environment, n.Environment)
		}
		n.Transaction = &tx
	}
	if raw.Data != nil && raw.Data.SignedRenewalInfo != "" {
		ri, err := a.VerifyRenewalInfo(raw.Data.SignedRenewalInfo)
		if err != nil {
			return Notification{}, fmt.Errorf("storeverify: signedRenewalInfo: %w", err)
		}
		if ri.Environment != n.Environment {
			return Notification{}, fmt.Errorf("%w: inner renewal info environment %q does not match notification %q", ErrEnvironmentMismatch, ri.Environment, n.Environment)
		}
		n.RenewalInfo = &ri
	}

	return n, nil
}

const maxNotificationBodyBytes = 1 << 20

// NotificationHandler returns an http.Handler for Apple's App Store Server Notifications V2
// POST webhook ({"signedPayload":"<jws>"}).
//
// HTTP status semantics match Apple's delivery and retry contract:
//   - 200 OK: the notification verified and onNotification returned nil; Apple stops retrying.
//   - 400 Bad Request: malformed JSON, missing signedPayload, or JWS/chain/bundle/environment verification failure.
//   - 405 Method Not Allowed: non-POST request.
//   - 500 Internal Server Error: misconfigured AppStore, nil callback, or onNotification returned an error;
//     Apple retries Production notifications at 1, 12, 24, 48 and 72 hours.
//
// Callbacks must be idempotent on Notification.NotificationUUID because Apple can deliver the
// same notification more than once on retries or network timeouts.
func (a *AppStore) NotificationHandler(onNotification func(context.Context, Notification) error) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			w.Header().Set("Allow", http.MethodPost)
			http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
			return
		}
		if onNotification == nil {
			http.Error(w, "notification callback not configured", http.StatusInternalServerError)
			return
		}

		if r.Body == nil {
			http.Error(w, "missing request body", http.StatusBadRequest)
			return
		}

		body := http.MaxBytesReader(w, r.Body, maxNotificationBodyBytes)
		defer body.Close()

		var req struct {
			SignedPayload string `json:"signedPayload"`
		}
		dec := json.NewDecoder(body)
		dec.DisallowUnknownFields()
		if err := dec.Decode(&req); err != nil {
			var maxErr *http.MaxBytesError
			if errors.As(err, &maxErr) {
				http.Error(w, "request body too large", http.StatusRequestEntityTooLarge)
				return
			}
			http.Error(w, "invalid JSON body", http.StatusBadRequest)
			return
		}
		if err := dec.Decode(&struct{}{}); err != io.EOF {
			var maxErr *http.MaxBytesError
			if errors.As(err, &maxErr) {
				http.Error(w, "request body too large", http.StatusRequestEntityTooLarge)
				return
			}
			http.Error(w, "unexpected trailing data", http.StatusBadRequest)
			return
		}
		if req.SignedPayload == "" {
			http.Error(w, "missing signedPayload", http.StatusBadRequest)
			return
		}

		n, err := a.VerifyNotification(req.SignedPayload)
		if err != nil {
			if errors.Is(err, ErrInvalidConfig) {
				http.Error(w, "verifier misconfigured", http.StatusInternalServerError)
				return
			}
			http.Error(w, "invalid notification", http.StatusBadRequest)
			return
		}

		if err := onNotification(r.Context(), n); err != nil {
			http.Error(w, "notification processing failed", http.StatusInternalServerError)
			return
		}

		w.WriteHeader(http.StatusOK)
	})
}
