package model

import (
	"fmt"
	"net/mail"
	"strings"
	"unicode"
	"unicode/utf16"
	"unicode/utf8"
)

type Violation struct{ Field, Message string }

// blank matches String.isBlank as used by Jakarta validation in IssoraCore.
func blank(s *string) bool {
	return s == nil || strings.IndexFunc(*s, func(r rune) bool {
		switch r {
		case '\u0085', '\u00a0', '\u2007', '\u202f':
			return true
		default:
			return !unicode.IsSpace(r) && (r < '\x1c' || r > '\x1f')
		}
	}) == -1
}
func add(out []Violation, bad bool, field, message string) []Violation {
	if bad {
		return append(out, Violation{field, message})
	}
	return out
}
func checkID(out []Violation, u *UUID, field string) []Violation {
	if u == nil {
		return add(out, true, field, "must not be null")
	}
	return add(out, !u.Valid(), field, "invalid UUID")
}
func (r TransferRequest) Validate() []Violation {
	var out []Violation
	out = checkID(out, r.UserSenderID, "userSenderId")
	out = checkID(out, r.UserReceiverID, "userReceiverId")
	if r.UserSenderID != nil && r.UserReceiverID != nil && r.UserSenderID.Valid() && r.UserReceiverID.Valid() && strings.EqualFold(string(*r.UserSenderID), string(*r.UserReceiverID)) {
		out = add(out, true, "userReceiverId", "Sender and receiver must be different users")
	}
	if r.Amount == nil {
		return add(out, true, "amount", "must not be null")
	}
	sign, err := r.Amount.Sign()
	return add(out, err != nil || sign <= 0, "amount", "must be greater than 0")
}
func (r WalletAdjustmentRequest) Validate() []Violation {
	out := checkID(nil, r.UserID, "userId")
	if r.Amount == nil {
		out = add(out, true, "amount", "must not be null")
	} else {
		sign, err := r.Amount.Sign()
		out = add(out, err != nil || sign == 0, "amount", "Amount must be non-zero")
	}
	return add(out, blank(r.IdempotencyKey), "idempotencyKey", "must not be blank")
}
func (r DeviceRequest) Validate() []Violation {
	out := add(nil, blank(r.DeviceID), "deviceId", "must not be blank")
	if r.OSType == nil {
		return add(out, true, "osType", "must not be null")
	}
	return add(out, !r.OSType.Valid(), "osType", "invalid operating system")
}
func (r NotificationRequest) Validate() []Violation {
	out := add(nil, blank(r.Token), "token", "Token is required")
	return add(out, r.Token == nil, "token", "Token cannot be null")
}
func (r NotificationAnyRequest) Validate() []Violation {
	out := add(nil, len(r.Tokens) == 0, "tokens", "Token list is required")
	for i, token := range r.Tokens {
		out = add(out, blank(token), fmt.Sprintf("tokens[%d].<list element>", i), "must not be blank")
	}
	out = add(out, blank(r.Title), "title", "must not be blank")
	return add(out, blank(r.Body), "body", "must not be blank")
}
func (NotificationUsersRequest) Validate() []Violation { return nil }
func (r UserCreateRequest) Validate() []Violation {
	out := add(nil, blank(r.Name), "name", "must not be blank")
	out = add(out, blank(r.Email), "email", "must not be blank")
	if r.Email != nil && *r.Email != "" {
		out = add(out, !validEmail(*r.Email), "email", "must be a well-formed email address")
	}
	return out
}

func validEmail(value string) bool {
	at := strings.LastIndexByte(value, '@')
	if at < 0 {
		return false
	}
	local, domain := value[:at], value[at+1:]
	if len(utf16.Encode([]rune(local))) > 64 || !validEmailDomain(domain) {
		return false
	}
	address, err := mail.ParseAddress(value)
	if err != nil || address.Name != "" || strings.TrimSpace(value) != value {
		return false
	}
	if strings.HasPrefix(local, "\"") {
		// net/mail removes the quotes from a valid quoted local part.
		return strings.HasSuffix(local, "\"") && strings.HasSuffix(address.Address, "@"+domain)
	}
	return address.Address == value
}

// validEmailDomain applies label checks to named domains. net/mail validates
// address literals and the remaining address syntax.
func validEmailDomain(domain string) bool {
	if strings.HasPrefix(domain, "[") {
		return true
	}
	if len(domain) > 255 && strings.IndexFunc(domain, func(r rune) bool { return r >= utf8.RuneSelf }) == -1 {
		return false
	}
	for _, label := range strings.Split(domain, ".") {
		if label == "" || label[0] == '-' || label[len(label)-1] == '-' {
			return false
		}
		if len(label) > 63 && strings.IndexFunc(label, func(r rune) bool { return r >= utf8.RuneSelf }) == -1 {
			return false
		}
	}
	return true
}

func (UserPersonCreateRequest) Validate() []Violation { return nil }
func (UserUpdateRequest) Validate() []Violation       { return nil }

// ValidationDetails formats violations for a REST response in validation order.
// An object-level violation with no field is represented by its message.
func ValidationDetails(violations []Violation) []string {
	details := make([]string, len(violations))
	for i, violation := range violations {
		details[i] = violation.Message
		if violation.Field != "" {
			details[i] = violation.Field + ": " + violation.Message
		}
	}
	return details
}
