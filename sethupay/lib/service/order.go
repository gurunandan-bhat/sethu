package service

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"sethupay/lib/config"
	"sethupay/lib/model"
	"sethupay/lib/payment"
	"strings"

	"github.com/go-viper/mapstructure/v2"
	"github.com/google/uuid"
	"github.com/gorilla/schema"
	razorpay "github.com/razorpay/razorpay-go"
	"github.com/razorpay/razorpay-go/utils"
)

var decoder = schema.NewDecoder()

// This is called from JS so we output a JSON and return an error
func (s *Service) order(w http.ResponseWriter, r *http.Request) error {

	if err := r.ParseMultipartForm(10 * 1024); err != nil {
		s.Logger.Error("Validating form: ", "error", err.Error())
		errJSON := fmt.Sprintf(`{"error": "%s"}`, err.Error())
		s.renderJSON(w, []byte(errJSON), http.StatusBadRequest)
		return nil
	}
	defer r.Body.Close()

	var donate payment.Notes
	if err := decoder.Decode(&donate, r.Form); err != nil {
		multiErr, ok := err.(schema.MultiError)
		if ok {
			jsonBytes, err := json.Marshal(multiErr)
			if err != nil {
				s.Logger.Error("Unmarshaling schema error: ", "error", err.Error())
				errJSON := fmt.Sprintf(`{"error": "%s"}`, err.Error())
				s.renderJSON(w, []byte(errJSON), http.StatusBadRequest)
				return nil
			}
			s.Logger.Error("schema multi error: ", "error", multiErr)
			s.renderJSON(w, jsonBytes, http.StatusBadRequest)
			return nil
		}
		s.Logger.Error("Validating form: ", "error", err.Error())
		errJSON := fmt.Sprintf(`{"error": "%s"}`, err.Error())
		s.renderJSON(w, []byte(errJSON), http.StatusBadRequest)
		return nil
	}

	cfg := s.Config
	key := cfg.RazorPay.Test
	if cfg.InProduction {
		key = cfg.RazorPay.Live
	}
	keyID := key.KeyID
	keySecret := key.KeySecret

	client := razorpay.NewClient(keyID, keySecret)
	id := uuid.New()
	reciept := id.String()
	amountINR := int(100 * donate.AmountINR)

	var notes = new(map[string]any)
	if err := mapstructure.Decode(donate, notes); err != nil {
		s.Logger.Error("error converting struct to map: ", "error", err.Error())
		errJSON := fmt.Sprintf(`{"error": "%s"}`, err.Error())
		s.renderJSON(w, []byte(errJSON), http.StatusBadRequest)
		return nil
	}
	data := map[string]any{
		"amount":          amountINR,
		"currency":        "INR",
		"receipt":         reciept,
		"partial_payment": false,
		"notes":           *notes,
	}
	s.Logger.Info("Notes encoded to map: ", "data", data)

	body, err := client.Order.Create(data, nil)
	if err != nil {
		s.Logger.Error("error creating order: ", "error", err.Error())
		errJSON := fmt.Sprintf(`{"error": "%s"}`, err.Error())
		s.renderJSON(w, []byte(errJSON), http.StatusBadRequest)
		return nil
	}

	vRzpOrderID, ok := body["id"].(string)
	if !ok {
		s.Logger.Error("error - no razorpay id found: ", "error", "no field id in response body")
		errJSON := fmt.Sprintf(`{"error": "%s"}`, "no field id in response body")
		s.renderJSON(w, []byte(errJSON), http.StatusBadRequest)
		return nil
	}

	order := model.DBOrder{
		VRzpOrderID: vRzpOrderID,
		VRcptID:     reciept,
		VName:       donate.Name,
		VEmail:      donate.Email,
		IAmount:     amountINR,
		VProject:    donate.Project,
		VAddress1:   donate.Address1,
		VAddress2:   donate.Address2,
		VCity:       donate.City,
		VPin:        donate.Pin,
		VState:      donate.State,
		VPAN:        donate.PAN,
		VStatus:     "Created",
	}
	if err := s.Model.NewOrder(&order); err != nil {
		s.Logger.Error("error creating db order: ", "error", err.Error())
		errJSON := fmt.Sprintf(`{"error": "%s"}`, err.Error())
		s.renderJSON(w, []byte(errJSON), http.StatusBadRequest)
		return nil
	}

	order.VRzpKeyID = keyID
	jsonBytes, err := json.Marshal(order)
	if err != nil {
		s.Logger.Error("error marshaling order from response: ", "error", err.Error())
		errJSON := fmt.Sprintf(`{"error": "%s"}`, err.Error())
		s.renderJSON(w, []byte(errJSON), http.StatusBadRequest)
		return nil
	}

	return s.renderJSON(w, jsonBytes, http.StatusOK)
}

func (s *Service) paid(w http.ResponseWriter, r *http.Request) error {

	// A frontend opts in to a redirect by naming itself in the callback URL.
	target, hasTarget := s.frontendTarget(r)

	paymentResponse, payError := s.decodePaymentResponse(r)
	if payError != nil {
		if hasTarget && target.FailureURL != "" {
			s.Logger.Error("Payment failed: ", "error", payError.Error())
			return s.redirectToFrontend(w, r, target.FailureURL, "failed", paymentResponse.OrderID, "", "")
		}
		return payError
	}

	params := map[string]any{
		"razorpay_order_id":   paymentResponse.OrderID,
		"razorpay_payment_id": paymentResponse.PaymentID,
	}

	secret, err := s.RazorpaySecret()
	if err != nil {
		return err
	}

	matched := utils.VerifyPaymentSignature(params, paymentResponse.Signature, secret.KeySecret)
	if !matched {
		return errors.New("signature mismatch, aborting payment")
	}

	// Payment was successful. Handle success
	client := razorpay.NewClient(secret.KeyID, secret.KeySecret)
	details, err := client.Payment.Fetch(paymentResponse.PaymentID, nil, nil)
	if err != nil {
		return fmt.Errorf("error fetching payment details: %w", err)
	}
	if details["error_code"] != nil {
		return fmt.Errorf("error fetching payment details: %v", details["error_code"])
	}

	var paymentData payment.Payment
	if err := mapstructure.Decode(details, &paymentData); err != nil {
		// There was an error which could be due to decoding or a
		// payment error, which can checked with error_code. We
		// therefore need to do two things - Log the error and send
		// error apology page and the error email.
		return fmt.Errorf("error encoding response: %w", err)
	}

	if err := s.Model.LogPaymentStatus(paymentResponse, "Paid", fmt.Sprintf("%+v\n", details)); err != nil {
		return fmt.Errorf("error updating order after payment: %w", err)
	}

	// Convert paise to rupees and send success email
	paymentData.AmountINR = fmt.Sprintf("%.2f", (paymentData.Amount / 100.00))
	s.Logger.Info("Payment Data: ", "data", paymentData)

	emailTmpl := "default-success.go.html"
	if paymentData.Notes.Project == "Build our Bridge" {
		emailTmpl = "build-our-bridge-success.go.html"
	}

	if err := s.sendEmail(paymentData.Email, emailTmpl, paymentData); err != nil {
		s.Logger.Error("Error sending email: ", "smtp", err.Error())
		return fmt.Errorf("error sending email: %w", err)
	}

	if hasTarget && target.SuccessURL != "" {
		return s.redirectToFrontend(w, r, target.SuccessURL, "paid",
			paymentResponse.OrderID, paymentData.Notes.Project, paymentData.AmountINR)
	}
	return s.render(w, "thank-you.go.html", paymentData, http.StatusOK)
}

// frontendTarget returns the result pages of the frontend named by the
// ?frontend= parameter of the callback URL, if it is configured.
func (s *Service) frontendTarget(r *http.Request) (config.FrontendTarget, bool) {

	name := strings.ToLower(strings.TrimSpace(r.URL.Query().Get("frontend")))
	if name == "" {
		return config.FrontendTarget{}, false
	}
	target, ok := s.Config.Frontend.Targets[name]
	return target, ok
}

// redirectToFrontend sends the donor back to a page on the frontend site.
// Only non-personal details go in the query string.
func (s *Service) redirectToFrontend(w http.ResponseWriter, r *http.Request, target, status, orderID, project, amountINR string) error {

	u, err := url.Parse(target)
	if err != nil {
		return fmt.Errorf("invalid frontend redirect URL %q: %w", target, err)
	}
	q := u.Query()
	q.Set("status", status)
	if orderID != "" {
		q.Set("order_id", orderID)
	}
	if project != "" {
		q.Set("project", project)
	}
	if amountINR != "" {
		q.Set("amount", amountINR)
	}
	u.RawQuery = q.Encode()

	http.Redirect(w, r, u.String(), http.StatusSeeOther)
	return nil
}

func (s *Service) decodePaymentResponse(r *http.Request) (payment.PaymentResponse, error) {

	defer r.Body.Close()
	rsp := payment.PaymentResponse{}

	if err := r.ParseForm(); err != nil {
		return rsp, fmt.Errorf("error parsing form: %w", err)
	}
	data := r.PostForm
	// Check if the payment has failed
	if data.Has("error[code]") {
		// We have an error so we should parse it and return
		if data.Has("error[metadata]") {
			jsonBytes := []byte(data.Get("error[metadata]"))
			if err := json.Unmarshal(jsonBytes, &rsp); err != nil {
				return rsp, fmt.Errorf("error unmarshaling payment response: %w", err)
			}
		}
		err := payment.PaymentError{
			Code:        data.Get("error[code]"),
			Description: data.Get("error[description]"),
			Reason:      data.Get("error[reason]"),
			Source:      data.Get("error[source]"),
			Step:        data.Get("err"),
			Metadata:    rsp,
		}
		if err := s.Model.LogPaymentStatus(rsp, "Failed", fmt.Sprintf("%+v\n", data)); err != nil {
			return rsp, fmt.Errorf("error updating order after payment: %w", err)
		}

		return rsp, err
	}

	// No error so just decode the payment info
	if err := decoder.Decode(&rsp, data); err != nil {
		return rsp, fmt.Errorf("error decoding form values: %w", err)
	}

	return rsp, nil
}
